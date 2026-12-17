package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
)

const offlineSyncMaxRecords = 50

var (
	offlineClientUUIDRe  = regexp.MustCompile(`^[A-Za-z0-9-]{8,64}$`)
	offlinePayloadHashRe = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

type offlineSyncRecord struct {
	ClientUUID  string          `json:"client_uuid"`
	EntityType  string          `json:"entity_type"`
	ClientSeq   int64           `json:"client_seq"`
	CapturedAt  string          `json:"captured_at"`
	LeaseID     string          `json:"lease_id"`
	RollCode    int64           `json:"roll_code"`
	PayloadHash string          `json:"payload_hash"`
	Payload     json.RawMessage `json:"payload"`
}

type offlineSyncEnvelope struct {
	DeviceID   string              `json:"device_id"`
	AppVersion string              `json:"app_version"`
	BatchID    string              `json:"batch_id"`
	Records    []offlineSyncRecord `json:"records"`
}

type offlineSyncResult struct {
	ClientUUID   string `json:"client_uuid"`
	EntityType   string `json:"entity_type"`
	Status       string `json:"status"`
	ServerID     *int64 `json:"server_id,omitempty"`
	RollCode     *int64 `json:"roll_code,omitempty"`
	ErrorCode    string `json:"error_code,omitempty"`
	ErrorMessage string `json:"error_message,omitempty"`
	Idempotent   bool   `json:"idempotent"`
}

type offlineReceiptRow struct {
	Status       string
	ServerID     sql.NullInt64
	ErrorCode    sql.NullString
	ErrorMessage sql.NullString
	PayloadHash  string
}

type offlineRecordOutcome struct {
	Status       string
	ServerID     int64
	RollCode     int64
	ErrorCode    string
	ErrorMessage string
	Idempotent   bool
}

type offlineEntityContext struct {
	Session    sessionInfo
	DeviceID   string
	AppVersion string
	BatchID    string
}

// offlineEntityHandler returns a deterministic synced or rejected outcome.
// A non-nil error means a transient server failure: the record's transaction
// is rolled back and the whole batch is aborted without a receipt so the
// client can retry.
type offlineEntityHandler func(a *app, ctx offlineEntityContext, rec offlineSyncRecord, payloadHash string) (offlineRecordOutcome, error)

// offlineEntityHandlers is the phase-2 extension point for further offline
// entities (for example exit_invoice).
var offlineEntityHandlers = map[string]offlineEntityHandler{
	offlineEntityProductionRoll: applyOfflineProductionRoll,
}

func (a *app) offlineSalonSync(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		fail(w, http.StatusMethodNotAllowed, "این روش درخواست پشتیبانی نمی‌شود")
		return
	}
	var env offlineSyncEnvelope
	if !decode(w, r, &env) {
		return
	}
	env.DeviceID = strings.TrimSpace(env.DeviceID)
	if !offlineValidDeviceID(env.DeviceID) {
		fail(w, http.StatusBadRequest, "شناسه دستگاه معتبر نیست")
		return
	}
	if len(env.Records) == 0 {
		fail(w, http.StatusBadRequest, "صف ارسال خالی است")
		return
	}
	if len(env.Records) > offlineSyncMaxRecords {
		fail(w, http.StatusBadRequest, "تعداد رکوردهای یک درخواست بیش از حد مجاز است")
		return
	}
	session, ok := a.currentSession(r)
	if !ok || strings.TrimSpace(session.Username) == "" {
		fail(w, http.StatusUnauthorized, "نشست شما معتبر نیست. دوباره وارد شوید.")
		return
	}
	appVersion := strings.TrimSpace(env.AppVersion)
	if err := a.offlineSalonDeviceTouch(env.DeviceID, session.Username, "", appVersion); err != nil {
		offlineSyncAbort(w)
		return
	}
	ctx := offlineEntityContext{Session: session, DeviceID: env.DeviceID, AppVersion: appVersion, BatchID: env.BatchID}
	results := make([]offlineSyncResult, 0, len(env.Records))
	seen := map[string]bool{}
	for _, rec := range env.Records {
		result, err := a.offlineProcessSyncRecord(ctx, rec, seen)
		if err != nil {
			offlineSyncAbort(w)
			return
		}
		results = append(results, result)
	}
	if err := a.offlineSalonDeviceMarkSynced(env.DeviceID); err != nil {
		offlineSyncAbort(w)
		return
	}
	writeJSON(w, record{
		"success":          true,
		"contract_version": offlineContractVersion,
		"batch_id":         env.BatchID,
		"server_time":      offlineNow(),
		"results":          results,
	})
}

func offlineSyncAbort(w http.ResponseWriter) {
	fail(w, http.StatusInternalServerError, "ثبت اطلاعات در سرور انجام نشد؛ دوباره تلاش کنید")
}

func (a *app) offlineSalonDeviceMarkSynced(deviceID string) error {
	now := offlineNow()
	_, err := a.exec(`UPDATE offline_devices SET last_sync_at=?, last_seen_at=? WHERE device_id=?`, now, now, deviceID)
	return err
}

func (a *app) offlineProcessSyncRecord(ctx offlineEntityContext, rec offlineSyncRecord, seen map[string]bool) (offlineSyncResult, error) {
	rejected := func(code, msg string) (offlineSyncResult, error) {
		return a.offlinePersistRejected(ctx, rec, rec.PayloadHash, code, msg)
	}
	if !offlineClientUUIDRe.MatchString(rec.ClientUUID) {
		// Without a usable idempotency key no receipt can be stored.
		return offlineOutcomeResult(rec, offlineRecordOutcome{
			Status: "rejected", ErrorCode: "VALIDATION_FAILED", ErrorMessage: "شناسه یکتای رکورد معتبر نیست",
		}), nil
	}
	if seen[rec.ClientUUID] {
		return offlineOutcomeResult(rec, offlineRecordOutcome{
			Status: "rejected", ErrorCode: "DUPLICATE_IN_BATCH", ErrorMessage: "شناسه رکورد در این درخواست تکراری است",
		}), nil
	}
	seen[rec.ClientUUID] = true

	if !offlinePayloadHashRe.MatchString(rec.PayloadHash) {
		return rejected("VALIDATION_FAILED", "چکیده اطلاعات رکورد معتبر نیست")
	}
	payload := bytes.TrimSpace(rec.Payload)
	if len(payload) == 0 || payload[0] != '{' || !json.Valid(payload) {
		return rejected("VALIDATION_FAILED", "داده ارسالی معتبر نیست")
	}

	receipt, found, err := a.offlineReceiptBy(rec.ClientUUID, nil)
	if err != nil {
		return offlineSyncResult{}, err
	}
	if found {
		return offlineOutcomeResult(rec, offlineOutcomeFromReceipt(rec, receipt, rec.PayloadHash)), nil
	}

	handler, ok := offlineEntityHandlers[rec.EntityType]
	if !ok {
		return rejected("UNSUPPORTED_ENTITY", "نوع موجودیت پشتیبانی نمی‌شود")
	}
	outcome, err := handler(a, ctx, rec, rec.PayloadHash)
	if err != nil {
		return offlineSyncResult{}, err
	}
	if outcome.Idempotent {
		return offlineOutcomeResult(rec, outcome), nil
	}
	if outcome.Status == "synced" {
		// The entity handler committed the synced receipt in its transaction.
		return offlineOutcomeResult(rec, outcome), nil
	}
	if outcome.ErrorCode == "" {
		outcome.ErrorCode = "VALIDATION_FAILED"
	}
	return a.offlinePersistRejected(ctx, rec, rec.PayloadHash, outcome.ErrorCode, outcome.ErrorMessage)
}

func (a *app) offlineReceiptBy(clientUUID string, tx *sql.Tx) (offlineReceiptRow, bool, error) {
	query := `SELECT status, server_id, error_code, error_message, payload_hash
		FROM offline_sync_receipts WHERE client_uuid=?`
	var row *sql.Row
	if tx != nil {
		row = txQueryRow(a.dialect, tx, query, clientUUID)
	} else {
		row = a.queryRow(query, clientUUID)
	}
	var receipt offlineReceiptRow
	err := row.Scan(&receipt.Status, &receipt.ServerID, &receipt.ErrorCode, &receipt.ErrorMessage, &receipt.PayloadHash)
	if errors.Is(err, sql.ErrNoRows) {
		return receipt, false, nil
	}
	if err != nil {
		return receipt, false, err
	}
	return receipt, true, nil
}

func offlineOutcomeFromReceipt(rec offlineSyncRecord, receipt offlineReceiptRow, suppliedHash string) offlineRecordOutcome {
	if receipt.PayloadHash != suppliedHash {
		return offlineRecordOutcome{
			Status: "rejected", ErrorCode: "IDEMPOTENCY_KEY_REUSED",
			ErrorMessage: "این شناسه ارسال قبلاً با اطلاعات دیگری ثبت شده است", Idempotent: true,
		}
	}
	outcome := offlineRecordOutcome{Status: receipt.Status, Idempotent: true}
	if receipt.Status == "synced" {
		if receipt.ServerID.Valid {
			outcome.ServerID = receipt.ServerID.Int64
			if rec.EntityType == offlineEntityProductionRoll {
				outcome.RollCode = outcome.ServerID
			}
		}
	} else {
		outcome.ErrorCode = receipt.ErrorCode.String
		outcome.ErrorMessage = receipt.ErrorMessage.String
	}
	return outcome
}

func offlineOutcomeResult(rec offlineSyncRecord, outcome offlineRecordOutcome) offlineSyncResult {
	result := offlineSyncResult{
		ClientUUID: rec.ClientUUID, EntityType: rec.EntityType,
		Status: outcome.Status, Idempotent: outcome.Idempotent,
	}
	if outcome.Status == "synced" {
		serverID := outcome.ServerID
		result.ServerID = &serverID
		if rec.EntityType == offlineEntityProductionRoll {
			rollCode := outcome.RollCode
			if rollCode == 0 {
				rollCode = serverID
			}
			result.RollCode = &rollCode
		}
	} else {
		result.ErrorCode = outcome.ErrorCode
		result.ErrorMessage = outcome.ErrorMessage
	}
	return result
}

func (a *app) offlinePersistRejected(ctx offlineEntityContext, rec offlineSyncRecord, payloadHash, code, msg string) (offlineSyncResult, error) {
	now := offlineNow()
	_, err := a.exec(`INSERT INTO offline_sync_receipts
		(client_uuid, entity_type, device_id, username, status, server_id, error_code, error_message, payload_hash, created_at, updated_at)
		VALUES (?,?,?,?, 'rejected', NULL, ?, ?, ?, ?, ?)`,
		rec.ClientUUID, rec.EntityType, ctx.DeviceID, ctx.Session.Username, code, msg, payloadHash, now, now)
	if err == nil {
		return offlineOutcomeResult(rec, offlineRecordOutcome{Status: "rejected", ErrorCode: code, ErrorMessage: msg}), nil
	}
	// A concurrent request may have stored this idempotency key first.
	receipt, found, lookupErr := a.offlineReceiptBy(rec.ClientUUID, nil)
	if lookupErr == nil && found {
		return offlineOutcomeResult(rec, offlineOutcomeFromReceipt(rec, receipt, payloadHash)), nil
	}
	return offlineSyncResult{}, err
}
