// Package factorylease is an isolated, in-memory prototype of the phase-6
// factory-local roll-code allocation model. It is not wired into the server
// or any production deployment.
package factorylease

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
)

var (
	ErrNoBlockForSite = errors.New("no active block for site")
	ErrSiteBusy       = errors.New("site already has an active block")
	ErrInvalidBlock   = errors.New("invalid block or range")
	ErrStaleFence     = errors.New("stale or revoked site block")
	ErrRangeExhausted = errors.New("local block range exhausted")
)

type interval struct{ start, end int64 }

type Block struct {
	TenantID     string `json:"tenant_id"`
	SiteID       string `json:"site_id"`
	AllocationID string `json:"allocation_id"`
	Epoch        int64  `json:"epoch"`
	Token        string `json:"token,omitempty"`
	StartCode    int64  `json:"start_code"`
	EndCode      int64  `json:"end_code"`
	Status       string `json:"status"`
}

type Receipt struct {
	ClientUUID string `json:"client_uuid"`
	Status     string `json:"status"`
	RollCode   int64  `json:"roll_code"`
	ServerID   int64  `json:"server_id,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

type storedBlock struct {
	block     Block
	tokenHash [32]byte
}

type Cloud struct {
	mu           sync.Mutex
	occupied     map[string][]interval
	blocks       map[string]*storedBlock
	siteEpoch    map[string]int64
	receipts     map[string]Receipt
	usedCodes    map[string]map[int64]string
	nextServerID int64
	nextBlockSeq int64
}

func NewCloud() *Cloud {
	return &Cloud{
		occupied:  map[string][]interval{},
		blocks:    map[string]*storedBlock{},
		siteEpoch: map[string]int64{},
		receipts:  map[string]Receipt{},
		usedCodes: map[string]map[int64]string{},
	}
}

func siteKey(tenant, site string) string    { return tenant + "\x00" + site }
func receiptKey(tenant, uuid string) string { return tenant + "\x00" + uuid }

func newToken() (string, error) {
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf[:]), nil
}

func normalizeOccupied(items []interval) []interval {
	sort.Slice(items, func(i, j int) bool {
		if items[i].start == items[j].start {
			return items[i].end < items[j].end
		}
		return items[i].start < items[j].start
	})
	out := make([]interval, 0, len(items))
	for _, current := range items {
		if len(out) == 0 || current.start > out[len(out)-1].end+1 {
			out = append(out, current)
			continue
		}
		if current.end > out[len(out)-1].end {
			out[len(out)-1].end = current.end
		}
	}
	return out
}

func firstFree(items []interval) int64 {
	candidate := int64(1)
	for _, item := range normalizeOccupied(items) {
		if candidate < item.start {
			return candidate
		}
		if candidate <= item.end {
			candidate = item.end + 1
		}
	}
	return candidate
}

func maxEnd(items []interval) int64 {
	var result int64
	for _, item := range items {
		if item.end > result {
			result = item.end
		}
	}
	return result
}

func hasSiteBlock(blocks map[string]*storedBlock, tenant, site string) bool {
	for _, entry := range blocks {
		b := entry.block
		if b.TenantID == tenant && b.SiteID == site && (b.Status == "active" || b.Status == "draining") {
			return true
		}
	}
	return false
}

func (c *Cloud) reserveLocked(tenant, site string, count int64) (Block, error) {
	if tenant == "" || site == "" || count <= 0 {
		return Block{}, ErrInvalidBlock
	}
	key := siteKey(tenant, site)
	c.nextBlockSeq++
	epoch := c.siteEpoch[key] + 1
	token, err := newToken()
	if err != nil {
		return Block{}, err
	}
	start := maxEnd(c.occupied[tenant]) + 1
	block := Block{
		TenantID: tenant, SiteID: site,
		AllocationID: fmt.Sprintf("block-%d", c.nextBlockSeq),
		Epoch:        epoch, Token: token, StartCode: start, EndCode: start + count - 1, Status: "active",
	}
	c.siteEpoch[key] = epoch
	c.blocks[block.AllocationID] = &storedBlock{block: block, tokenHash: sha256.Sum256([]byte(token))}
	c.occupied[tenant] = append(c.occupied[tenant], interval{start: block.StartCode, end: block.EndCode})
	return block, nil
}

// ReserveBlock permanently reserves a contiguous site block in the cloud
// ledger. A site may have only one active/draining master block at a time.
func (c *Cloud) ReserveBlock(tenant, site string, count int64) (Block, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if hasSiteBlock(c.blocks, tenant, site) {
		return Block{}, ErrSiteBusy
	}
	return c.reserveLocked(tenant, site, count)
}

// RotateSiteBlock is the deliberate, operator-driven fencing action. All old
// blocks for the site become revoked forever, their ranges remain occupied,
// and only the returned epoch/token can submit a new range.
func (c *Cloud) RotateSiteBlock(tenant, site string, count int64) (Block, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if tenant == "" || site == "" || count <= 0 {
		return Block{}, ErrInvalidBlock
	}
	for _, entry := range c.blocks {
		b := &entry.block
		if b.TenantID == tenant && b.SiteID == site && (b.Status == "active" || b.Status == "draining") {
			b.Status = "revoked"
		}
	}
	return c.reserveLocked(tenant, site, count)
}

func (c *Cloud) DrainBlock(tenant, allocationID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.blocks[allocationID]
	if !ok || entry.block.TenantID != tenant || entry.block.Status != "active" {
		return ErrNoBlockForSite
	}
	entry.block.Status = "draining"
	return nil
}

// AllocateExternal simulates an ordinary online roll allocation. It skips all
// site blocks permanently, including draining and revoked blocks.
func (c *Cloud) AllocateExternal(tenant string) (int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if tenant == "" {
		return 0, ErrInvalidBlock
	}
	code := firstFree(c.occupied[tenant])
	c.occupied[tenant] = append(c.occupied[tenant], interval{start: code, end: code})
	return code, nil
}

// SubmitRoll applies an authenticated offline receipt to the cloud ledger.
// Replaying the same tenant + client UUID returns the original receipt.
func (c *Cloud) SubmitRoll(block Block, deviceID, clientUUID string, rollCode int64) (Receipt, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if block.AllocationID == "" || block.Token == "" || deviceID == "" || clientUUID == "" {
		return Receipt{}, ErrInvalidBlock
	}
	entry, ok := c.blocks[block.AllocationID]
	if !ok || entry.block.TenantID != block.TenantID || entry.block.SiteID != block.SiteID ||
		entry.block.Epoch != block.Epoch {
		return Receipt{}, ErrStaleFence
	}
	supplied := sha256.Sum256([]byte(block.Token))
	if subtle.ConstantTimeCompare(supplied[:], entry.tokenHash[:]) != 1 {
		return Receipt{}, ErrStaleFence
	}
	if entry.block.Status != "active" && entry.block.Status != "draining" {
		return Receipt{}, ErrStaleFence
	}
	if rollCode < entry.block.StartCode || rollCode > entry.block.EndCode {
		return Receipt{}, ErrInvalidBlock
	}
	key := receiptKey(block.TenantID, clientUUID)
	if existing, ok := c.receipts[key]; ok {
		if existing.RollCode != rollCode || existing.Reason == "IDEMPOTENCY_CONFLICT" {
			return Receipt{ClientUUID: clientUUID, Status: "rejected", RollCode: rollCode, Reason: "IDEMPOTENCY_CONFLICT"}, nil
		}
		return existing, nil
	}
	used := c.usedCodes[block.TenantID]
	if used == nil {
		used = map[int64]string{}
		c.usedCodes[block.TenantID] = used
	}
	receipt := Receipt{ClientUUID: clientUUID, RollCode: rollCode}
	if owner, exists := used[rollCode]; exists && owner != clientUUID {
		receipt.Status, receipt.Reason = "rejected", "CODE_ALREADY_USED"
	} else {
		c.nextServerID++
		receipt.Status, receipt.ServerID = "accepted", c.nextServerID
		used[rollCode] = clientUUID
	}
	c.receipts[key] = receipt
	return receipt, nil
}

type Local struct {
	mu       sync.Mutex
	block    Block
	nextCode int64
	leaseSeq int64
}

type localSnapshot struct {
	Block    Block `json:"block"`
	NextCode int64 `json:"next_code"`
	LeaseSeq int64 `json:"lease_seq"`
}

func NewLocal(block Block) (*Local, error) {
	if block.AllocationID == "" || block.TenantID == "" || block.SiteID == "" ||
		block.Token == "" || block.Epoch < 1 || block.StartCode < 1 ||
		block.EndCode < block.StartCode || block.Status != "active" {
		return nil, ErrInvalidBlock
	}
	return &Local{block: block, nextCode: block.StartCode}, nil
}

// IssueLease allocates the next permanent sub-range to a LAN device. The
// cursor advances before returning; a durable caller must fsync Snapshot
// before acknowledging the lease.
func (l *Local) IssueLease(deviceID string, count int64) (Block, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if deviceID == "" || count <= 0 || l.nextCode+count-1 > l.block.EndCode {
		return Block{}, ErrRangeExhausted
	}
	l.leaseSeq++
	start := l.nextCode
	l.nextCode += count
	return Block{
		TenantID: l.block.TenantID, SiteID: l.block.SiteID,
		AllocationID: fmt.Sprintf("%s/lease-%d", l.block.AllocationID, l.leaseSeq),
		Epoch:        l.block.Epoch, StartCode: start, EndCode: start + count - 1, Status: "active",
	}, nil
}

func (l *Local) Snapshot() ([]byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return json.Marshal(localSnapshot{Block: l.block, NextCode: l.nextCode, LeaseSeq: l.leaseSeq})
}

func RestoreLocal(data []byte) (*Local, error) {
	var snapshot localSnapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return nil, err
	}
	if snapshot.NextCode < snapshot.Block.StartCode || snapshot.NextCode > snapshot.Block.EndCode+1 || snapshot.LeaseSeq < 0 {
		return nil, ErrInvalidBlock
	}
	if _, err := NewLocal(snapshot.Block); err != nil {
		return nil, err
	}
	return &Local{block: snapshot.Block, nextCode: snapshot.NextCode, leaseSeq: snapshot.LeaseSeq}, nil
}

// Block returns a value copy for authenticated sync calls.
func (l *Local) Block() Block {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.block
}
