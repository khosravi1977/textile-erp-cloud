package factorylease

import (
	"errors"
	"sync"
	"testing"
)

func mustBlock(t *testing.T, cloud *Cloud, tenant, site string, count int64) Block {
	t.Helper()
	block, err := cloud.ReserveBlock(tenant, site, count)
	if err != nil {
		t.Fatalf("reserve block: %v", err)
	}
	return block
}

func TestCloudAllocatesOutsideSiteBlockDuringOutage(t *testing.T) {
	cloud := NewCloud()
	block := mustBlock(t, cloud, "tenant-a", "site-1", 10)
	local, err := NewLocal(block)
	if err != nil {
		t.Fatal(err)
	}
	lease, err := local.IssueLease("lan-device-1", 3)
	if err != nil {
		t.Fatal(err)
	}
	if lease.StartCode != 1 || lease.EndCode != 3 {
		t.Fatalf("unexpected local lease: %#v", lease)
	}
	for i := 0; i < 25; i++ {
		code, err := cloud.AllocateExternal("tenant-a")
		if err != nil {
			t.Fatal(err)
		}
		if code >= block.StartCode && code <= block.EndCode {
			t.Fatalf("cloud allocated %d inside site block [%d,%d]", code, block.StartCode, block.EndCode)
		}
	}
	nextBlock := mustBlock(t, cloud, "tenant-a", "site-2", 5)
	if nextBlock.StartCode <= block.EndCode {
		t.Fatalf("new site block overlaps old block: %#v", nextBlock)
	}
}

func TestSubmitRollIsIdempotentAndRejectsDuplicateCodeByAnotherUUID(t *testing.T) {
	cloud := NewCloud()
	block := mustBlock(t, cloud, "tenant-a", "site-1", 10)
	first, err := cloud.SubmitRoll(block, "device-1", "receipt-1", 1)
	if err != nil || first.Status != "accepted" {
		t.Fatalf("first submit: %#v %v", first, err)
	}
	replay, err := cloud.SubmitRoll(block, "device-1", "receipt-1", 1)
	if err != nil || replay != first {
		t.Fatalf("replay must return original receipt: %#v vs %#v (%v)", replay, first, err)
	}
	conflict, err := cloud.SubmitRoll(block, "device-2", "receipt-2", 1)
	if err != nil || conflict.Status != "rejected" || conflict.Reason != "CODE_ALREADY_USED" || conflict.ServerID != 0 {
		t.Fatalf("duplicate code by other receipt: %#v %v", conflict, err)
	}
	replayConflict, err := cloud.SubmitRoll(block, "device-2", "receipt-2", 1)
	if err != nil || replayConflict != conflict {
		t.Fatalf("rejected receipt replay changed: %#v vs %#v (%v)", replayConflict, conflict, err)
	}
	sameUUIDNewPayload, err := cloud.SubmitRoll(block, "device-1", "receipt-1", 2)
	if err != nil || sameUUIDNewPayload.Status != "rejected" || sameUUIDNewPayload.Reason != "IDEMPOTENCY_CONFLICT" {
		t.Fatalf("idempotency conflict not rejected: %#v %v", sameUUIDNewPayload, err)
	}
}

func TestConcurrentReplayCreatesOneReceipt(t *testing.T) {
	cloud := NewCloud()
	block := mustBlock(t, cloud, "tenant-a", "site-1", 5)
	const workers = 64
	var wg sync.WaitGroup
	results := make(chan Receipt, workers)
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			receipt, err := cloud.SubmitRoll(block, "device-1", "same-uuid", 3)
			results <- receipt
			errs <- err
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent replay error: %v", err)
		}
	}
	first := <-results
	if first.Status != "accepted" || first.ServerID == 0 {
		t.Fatalf("expected accepted receipt: %#v", first)
	}
	for receipt := range results {
		if receipt != first {
			t.Fatalf("concurrent replay returned a different receipt: %#v vs %#v", receipt, first)
		}
	}
}

func TestFencingRejectsStaleLocalSnapshotAndKeepsOldRangeReserved(t *testing.T) {
	cloud := NewCloud()
	oldBlock := mustBlock(t, cloud, "tenant-a", "site-1", 10)
	oldLocal, err := NewLocal(oldBlock)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := oldLocal.IssueLease("device-1", 2); err != nil {
		t.Fatal(err)
	}
	snapshot, err := oldLocal.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	newBlock, err := cloud.RotateSiteBlock("tenant-a", "site-1", 4)
	if err != nil {
		t.Fatal(err)
	}
	if newBlock.Epoch != oldBlock.Epoch+1 || newBlock.StartCode <= oldBlock.EndCode {
		t.Fatalf("replacement block did not advance epoch/range: old=%#v new=%#v", oldBlock, newBlock)
	}
	staleLocal, err := RestoreLocal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cloud.SubmitRoll(staleLocal.Block(), "device-1", "stale-uuid", oldBlock.StartCode); !errors.Is(err, ErrStaleFence) {
		t.Fatalf("stale local was not fenced: %v", err)
	}
	newLocal, err := NewLocal(newBlock)
	if err != nil {
		t.Fatal(err)
	}
	lease, err := newLocal.IssueLease("device-2", 1)
	if err != nil {
		t.Fatal(err)
	}
	if lease.StartCode != newBlock.StartCode {
		t.Fatalf("new master did not start in its own block: %#v", lease)
	}
	if _, err := cloud.SubmitRoll(Block{TenantID: oldBlock.TenantID, SiteID: oldBlock.SiteID, AllocationID: oldBlock.AllocationID, Epoch: oldBlock.Epoch, Token: oldBlock.Token, StartCode: oldBlock.StartCode, EndCode: oldBlock.EndCode, Status: "active"}, "device-1", "old-block-after-rotate", oldBlock.StartCode); !errors.Is(err, ErrStaleFence) {
		t.Fatalf("old block after rotation was not rejected: %v", err)
	}
}

func TestLocalSnapshotNeverReusesCodesAfterRestart(t *testing.T) {
	cloud := NewCloud()
	block := mustBlock(t, cloud, "tenant-a", "site-1", 8)
	local, err := NewLocal(block)
	if err != nil {
		t.Fatal(err)
	}
	first, err := local.IssueLease("device-1", 2)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := local.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	restored, err := RestoreLocal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	next, err := restored.IssueLease("device-1", 2)
	if err != nil {
		t.Fatal(err)
	}
	if next.StartCode != first.EndCode+1 {
		t.Fatalf("restarted local reused or skipped code: first=%#v next=%#v", first, next)
	}
	if _, err := restored.IssueLease("device-2", 100); !errors.Is(err, ErrRangeExhausted) {
		t.Fatalf("expected exhaustion, got %v", err)
	}
	if _, err := RestoreLocal([]byte(`{"block":{},"next_code":1}`)); err == nil {
		t.Fatal("invalid snapshot must be rejected")
	}
}

func TestDrainingAcceptsPendingSyncAndStillBlocksCloudReuse(t *testing.T) {
	cloud := NewCloud()
	block := mustBlock(t, cloud, "tenant-a", "site-1", 3)
	if err := cloud.DrainBlock("tenant-a", block.AllocationID); err != nil {
		t.Fatal(err)
	}
	if _, err := cloud.ReserveBlock("tenant-a", "site-1", 2); !errors.Is(err, ErrSiteBusy) {
		t.Fatalf("expected busy site while draining: %v", err)
	}
	receipt, err := cloud.SubmitRoll(block, "device-1", "pending-uuid", 2)
	if err != nil || receipt.Status != "accepted" {
		t.Fatalf("pending sync during drain failed: %#v %v", receipt, err)
	}
	code, err := cloud.AllocateExternal("tenant-a")
	if err != nil {
		t.Fatal(err)
	}
	if code >= block.StartCode && code <= block.EndCode {
		t.Fatalf("draining range was reused by cloud: %d", code)
	}
}

func TestTenantIsolationRejectsCrossTenantBlock(t *testing.T) {
	cloud := NewCloud()
	blockA := mustBlock(t, cloud, "tenant-a", "site-1", 5)
	blockB := mustBlock(t, cloud, "tenant-b", "site-1", 5)
	if blockA.StartCode != 1 || blockB.StartCode != 1 {
		t.Fatalf("tenant code spaces should be independent: %#v %#v", blockA, blockB)
	}
	cross := blockA
	cross.TenantID = "tenant-b"
	if _, err := cloud.SubmitRoll(cross, "device-1", "cross-uuid", 1); !errors.Is(err, ErrStaleFence) {
		t.Fatalf("cross-tenant block was not rejected: %v", err)
	}
}

func TestOutageReconnectReplayAndCrashSequence(t *testing.T) {
	cloud := NewCloud()
	block := mustBlock(t, cloud, "tenant-a", "site-1", 20)
	local, err := NewLocal(block)
	if err != nil {
		t.Fatal(err)
	}
	lease, err := local.IssueLease("device-1", 3)
	if err != nil {
		t.Fatal(err)
	}
	code := lease.StartCode
	if _, err := cloud.AllocateExternal("tenant-a"); err != nil {
		t.Fatal(err)
	}
	first, err := cloud.SubmitRoll(local.Block(), "device-1", "durable-uuid", code)
	if err != nil || first.Status != "accepted" {
		t.Fatalf("offline receipt rejected: %#v %v", first, err)
	}
	live, err := RestoreLocal(mustSnapshot(t, local))
	if err != nil {
		t.Fatal(err)
	}
	replay, err := cloud.SubmitRoll(live.Block(), "device-1", "durable-uuid", code)
	if err != nil || replay != first {
		t.Fatalf("post-crash replay was not idempotent: %#v vs %#v (%v)", replay, first, err)
	}
	next, err := live.IssueLease("device-1", 1)
	if err != nil || next.StartCode != code+3 {
		t.Fatalf("post-crash local cursor went backwards: %#v %v", next, err)
	}
}

func mustSnapshot(t *testing.T, local *Local) []byte {
	t.Helper()
	data, err := local.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	return data
}
