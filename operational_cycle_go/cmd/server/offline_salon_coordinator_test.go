package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func seedCoordinatorCodes(test *testing.T, application *app, codes ...int64) {
	test.Helper()
	for _, code := range codes {
		if _, err := application.exec(`INSERT INTO salon(id_salon,metr_salon,w_salon) VALUES (?,0,0)`, code); err != nil {
			test.Fatal(err)
		}
	}
}

func openCoordinatorSession(test *testing.T, application *app, sessionID, state string) {
	test.Helper()
	if _, err := application.exec(`INSERT INTO offline_salon_sessions(session_id,device_id,username,last_seen_at,state)
		VALUES (?,?,?,?,?)`, sessionID, "coordinator-device-session", "operator", offlineNow(), state); err != nil {
		test.Fatal(err)
	}
}

func coordinatorLease(test *testing.T, application *app, cookie *http.Cookie, payload map[string]any) offlineLeaseRow {
	test.Helper()
	response := reservationCall(test, application.offlineSalonCodeLease, cookie, http.MethodPost, "/api/offline-salon/code-lease", payload)
	requireStatus(test, response, http.StatusOK)
	var result struct {
		Lease struct {
			LeaseID string `json:"lease_id"`
		} `json:"lease"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		test.Fatal(err)
	}
	lease, err := application.offlineSalonLeaseByID(nil, result.Lease.LeaseID)
	if err != nil {
		test.Fatal(err)
	}
	return lease
}

func approveCoordinatorGap(test *testing.T, application *app, cookie *http.Cookie, start, end int64) {
	test.Helper()
	requireStatus(test, reservationCall(test, application.offlineSalonCoordination, cookie, http.MethodPost, "/api/offline-salon/coordination", map[string]any{
		"start_code": start, "end_code": end,
	}), http.StatusOK)
}

func TestOfflineCoordinatorFillsOnlyTheFirstFreeGap(test *testing.T) {
	application, cookie := newOfflineWeftTestApp(test)
	seedCoordinatorCodes(test, application, 1001, 1004, 1007)
	approveCoordinatorGap(test, application, cookie, 1002, 1003)
	approveCoordinatorGap(test, application, cookie, 1005, 1006)
	first := coordinatorLease(test, application, cookie, map[string]any{
		"device_id": "coordinator-device-a", "entity_type": offlineEntityProductionRoll, "count": 25,
	})
	if first.StartCode != 1002 || first.EndCode != 1003 {
		test.Fatalf("first gap must stop before existing roll: %#v", first)
	}
	second := coordinatorLease(test, application, cookie, map[string]any{
		"device_id": "coordinator-device-b", "entity_type": offlineEntityProductionRoll, "count": 25,
	})
	if second.StartCode != 1005 || second.EndCode != 1006 {
		test.Fatalf("second gap overlaps an occupied code or skips a gap: %#v", second)
	}
	for _, code := range []int64{1001, 1004, 1007} {
		var weight float64
		if err := application.queryRow(`SELECT w_salon FROM salon WHERE id_salon=?`, code).Scan(&weight); err != nil || weight != 0 {
			test.Fatalf("incomplete production row %d was changed: %v", code, err)
		}
	}
}

func TestOfflineCoordinatorReusesRemainderAndLostResponse(test *testing.T) {
	application, cookie := newOfflineWeftTestApp(test)
	request := map[string]any{"device_id": "coordinator-retry-device", "entity_type": offlineEntityProductionRoll, "count": 25}
	first := coordinatorLease(test, application, cookie, request)
	retry := coordinatorLease(test, application, cookie, request)
	if retry.LeaseID != first.LeaseID {
		test.Fatal("retry without an existing lease ID created an orphaned block")
	}
	request["existing_lease_id"], request["client_next_code"], request["need"] = first.LeaseID, first.EndCode, "more"
	remaining := coordinatorLease(test, application, cookie, request)
	if remaining.LeaseID != first.LeaseID || remaining.remaining() != 1 {
		test.Fatalf("last unused code was abandoned: %#v", remaining)
	}
	request["client_next_code"] = first.StartCode
	monotonic := coordinatorLease(test, application, cookie, request)
	if monotonic.NextCode != first.EndCode {
		test.Fatalf("stale client rewound next code: %#v", monotonic)
	}
}

func TestOfflineCoordinatorDefaultsToOneAndRejectsUnboundedDemand(test *testing.T) {
	application, cookie := newOfflineWeftTestApp(test)
	response := reservationCall(test, application.offlineSalonCodeLease, cookie, http.MethodPost, "/api/offline-salon/code-lease", map[string]any{
		"device_id": "coordinator-default-device", "entity_type": offlineEntityProductionRoll,
	})
	requireStatus(test, response, http.StatusOK)
	var result struct {
		Lease struct {
			Start int64 `json:"start_code"`
			End   int64 `json:"end_code"`
		} `json:"lease"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		test.Fatal(err)
	}
	if result.Lease.End-result.Lease.Start+1 != 1 {
		test.Fatalf("default demand reserved %d codes, want 1", result.Lease.End-result.Lease.Start+1)
	}
	tooMany := reservationCall(test, application.offlineSalonCodeLease, cookie, http.MethodPost, "/api/offline-salon/code-lease", map[string]any{
		"device_id": "coordinator-bounded-device", "entity_type": offlineEntityProductionRoll, "count": offlineLeaseMaxCount + 1,
	})
	requireStatus(test, tooMany, http.StatusBadRequest)
	zero := reservationCall(test, application.offlineSalonCodeLease, cookie, http.MethodPost, "/api/offline-salon/code-lease", map[string]any{
		"device_id": "coordinator-zero-device", "entity_type": offlineEntityProductionRoll, "count": 0,
	})
	requireStatus(test, zero, http.StatusBadRequest)
}

func TestOfflineCoordinatorRecoversOlderOwnedBlocksBeforeCreatingAnother(test *testing.T) {
	application, cookie := newOfflineWeftTestApp(test)
	older := coordinatorLease(test, application, cookie, map[string]any{
		"device_id": "coordinator-owner-device", "entity_type": offlineEntityProductionRoll, "count": 2,
	})
	if _, err := application.exec(`INSERT INTO offline_code_leases(lease_id,device_id,username,entity_type,start_code,end_code,next_code,status,created_at,updated_at)
		VALUES ('newer-owned-block','coordinator-owner-device','operator','production_roll',100,110,105,'active',?,?)`, offlineNow(), offlineNow()); err != nil {
		test.Fatal(err)
	}
	recovered := coordinatorLease(test, application, cookie, map[string]any{
		"device_id": older.DeviceID, "entity_type": offlineEntityProductionRoll, "existing_lease_id": "newer-owned-block", "client_next_code": 106, "need": "more",
	})
	if recovered.LeaseID != older.LeaseID {
		test.Fatalf("older remaining codes were not recovered: %#v", recovered)
	}
}

func TestOfflineCoordinatorNeverReassignsIssuedOrRevokedCodes(test *testing.T) {
	application, cookie := newOfflineWeftTestApp(test)
	seedCoordinatorCodes(test, application, 100, 120)
	for _, lease := range []struct {
		id, status string
		start, end int64
	}{
		{"revoked-block", "revoked", 101, 105}, {"exhausted-block", "exhausted", 104, 110},
	} {
		if _, err := application.exec(`INSERT INTO offline_code_leases(lease_id,device_id,username,start_code,end_code,next_code,status,created_at,updated_at)
			VALUES (?,'disconnected-device','other',?,?,?,?,?,?)`, lease.id, lease.start, lease.end, lease.end+1, lease.status, offlineNow(), offlineNow()); err != nil {
			test.Fatal(err)
		}
	}
	approveCoordinatorGap(test, application, cookie, 111, 119)
	lease := coordinatorLease(test, application, cookie, map[string]any{
		"device_id": "coordinator-safe-device", "entity_type": offlineEntityProductionRoll, "count": 25,
	})
	if lease.StartCode != 111 || lease.EndCode != 119 {
		test.Fatalf("reserved or overlapping old ranges were recycled: %#v", lease)
	}
}

func TestOfflineCoordinatorHistoryProtectsDeletionAndReferencedRolls(test *testing.T) {
	application, cookie := newOfflineWeftTestApp(test)
	openCoordinatorSession(test, application, "coordinator-history-session", "open")
	seedCoordinatorCodes(test, application, 100, 103, 105)
	if _, err := application.exec(`INSERT INTO f_khor(taghe_cod_f_khor) VALUES ('۱۰۱')`); err != nil {
		test.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO loading_session_items(session_id,taghe_code,confirmed_by,confirmed_at) VALUES ('legacy-load','102',1,?)`, offlineNow()); err != nil {
		test.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO offline_sync_receipts(client_uuid,entity_type,device_id,username,status,server_id,payload_hash,created_at,updated_at)
		VALUES ('legacy-deleted-receipt','production_roll','legacy-device','operator','synced',106,'legacy',?,?)`, offlineNow(), offlineNow()); err != nil {
		test.Fatal(err)
	}
	if err := application.seedSalonCodeHistory(); err != nil {
		test.Fatal(err)
	}
	if err := application.seedSalonCodeHistory(); err != nil {
		test.Fatal(err)
	}
	tx, err := application.db.Begin()
	if err != nil {
		test.Fatal(err)
	}
	if err := application.deleteSalonRollTx(tx, 103); err != nil {
		_ = tx.Rollback()
		test.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		test.Fatal(err)
	}
	approveCoordinatorGap(test, application, cookie, 104, 104)
	next, err := application.nextSalonCode()
	if err != nil || next != 104 {
		test.Fatalf("referenced or deleted code reused: next=%d err=%v", next, err)
	}
	tx, err = application.db.Begin()
	if err != nil {
		test.Fatal(err)
	}
	allocated, err := nextSalonCodeTx(application, tx)
	if err != nil {
		_ = tx.Rollback()
		test.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		test.Fatal(err)
	}
	if allocated != 104 {
		test.Fatalf("online path skipped first safe gap: %d", allocated)
	}
	next, err = application.nextSalonCode()
	if err != nil || next != 107 {
		test.Fatalf("online issuance was not remembered: %d %v", next, err)
	}
}

func TestOnlineNextSalonCodeReturnsFirstEmptyWithoutOfflineSession(test *testing.T) {
	application, _ := newOfflineWeftTestApp(test)
	seedCoordinatorCodes(test, application, 100, 101, 104, 105)
	if _, err := application.exec(`INSERT INTO offline_code_leases(lease_id,device_id,username,start_code,end_code,next_code,status,created_at,updated_at)
		VALUES ('old-closed-session-lease','old-device','operator',102,103,102,'active',?,?)`, offlineNow(), offlineNow()); err != nil {
		test.Fatal(err)
	}
	openCoordinatorSession(test, application, "closed-coordinator-session", "closed")
	next, err := application.nextSalonCode()
	if err != nil || next != 102 {
		test.Fatalf("first empty code without offline session: %d %v", next, err)
	}
	for _, expected := range []int64{102, 103} {
		tx, err := application.db.Begin()
		if err != nil {
			test.Fatal(err)
		}
		allocated, err := nextSalonCodeTx(application, tx)
		if err != nil {
			_ = tx.Rollback()
			test.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			test.Fatal(err)
		}
		if allocated != expected {
			test.Fatalf("online allocation without offline session: got %d want %d", allocated, expected)
		}
		if _, err := application.exec(`INSERT INTO salon(id_salon,metr_salon,w_salon) VALUES (?,0,0)`, allocated); err != nil {
			test.Fatal(err)
		}
	}
	next, err = application.nextSalonCode()
	if err != nil || next != 106 {
		test.Fatalf("next code after filling all gaps: %d %v", next, err)
	}
}

func TestOnlineNextSalonCodeKeepsCoordinatorRulesWithOpenOfflineSession(test *testing.T) {
	application, _ := newOfflineWeftTestApp(test)
	openCoordinatorSession(test, application, "open-coordinator-session", "open")
	seedCoordinatorCodes(test, application, 100, 105)
	next, err := application.nextSalonCode()
	if err != nil || next != 106 {
		test.Fatalf("open offline session must preserve unreviewed gap protection: %d %v", next, err)
	}
	if _, err := application.exec(`UPDATE offline_salon_sessions SET state='paused', last_seen_at=? WHERE session_id='open-coordinator-session'`, offlineNow()); err != nil {
		test.Fatal(err)
	}
	next, err = application.nextSalonCode()
	if err != nil || next != 106 {
		test.Fatalf("live paused offline session must preserve unreviewed gap protection: %d %v", next, err)
	}
	if _, err := application.exec(`UPDATE offline_salon_sessions SET state='closed' WHERE session_id='open-coordinator-session'`); err != nil {
		test.Fatal(err)
	}
	next, err = application.nextSalonCode()
	if err != nil || next != 101 {
		test.Fatalf("closing offline session must expose first empty code: %d %v", next, err)
	}
}

func TestOnlineNextSalonCodeIgnoresStaleOfflineSession(test *testing.T) {
	application, _ := newOfflineWeftTestApp(test)
	seedCoordinatorCodes(test, application, 100, 105)
	openCoordinatorSession(test, application, "stale-coordinator-session", "open")
	if _, err := application.exec(`UPDATE offline_salon_sessions SET last_seen_at='2000-01-01T00:00:00Z' WHERE session_id='stale-coordinator-session'`); err != nil {
		test.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO offline_code_leases(lease_id,device_id,username,start_code,end_code,next_code,status,created_at,updated_at)
		VALUES ('stale-session-lease','old-device','operator',101,104,101,'active',?,?)`, offlineNow(), offlineNow()); err != nil {
		test.Fatal(err)
	}
	next, err := application.nextSalonCode()
	if err != nil || next != 101 {
		test.Fatalf("stale offline session must expose first empty code: %d %v", next, err)
	}
	if _, err := application.exec(`UPDATE offline_salon_sessions SET state='paused' WHERE session_id='stale-coordinator-session'`); err != nil {
		test.Fatal(err)
	}
	next, err = application.nextSalonCode()
	if err != nil || next != 101 {
		test.Fatalf("stale paused session must expose first empty code: %d %v", next, err)
	}
	tx, err := application.db.Begin()
	if err != nil {
		test.Fatal(err)
	}
	allocated, err := nextSalonCodeTx(application, tx)
	if err != nil {
		_ = tx.Rollback()
		test.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		test.Fatal(err)
	}
	if allocated != 101 {
		test.Fatalf("online allocation with stale offline session: got %d want 101", allocated)
	}
}

func TestOfflineCoordinatorConcurrentRetriesIssueOneBlock(test *testing.T) {
	application, cookie := newOfflineWeftTestApp(test)
	responses := make(chan *httptest.ResponseRecorder, 4)
	var group sync.WaitGroup
	for index := 0; index < 4; index++ {
		group.Add(1)
		go func() {
			defer group.Done()
			responses <- reservationCall(test, application.offlineSalonCodeLease, cookie, http.MethodPost, "/api/offline-salon/code-lease", map[string]any{
				"device_id": "coordinator-parallel-device", "entity_type": offlineEntityProductionRoll, "count": 25,
			})
		}()
	}
	group.Wait()
	close(responses)
	for response := range responses {
		requireStatus(test, response, http.StatusOK)
	}
	var count int
	if err := application.queryRow(`SELECT COUNT(*) FROM offline_code_leases`).Scan(&count); err != nil || count != 1 {
		test.Fatalf("parallel retries reserved %d blocks: %v", count, err)
	}
}

func TestOfflineCoordinatorRequiresApprovalAndRejectsOccupiedRanges(test *testing.T) {
	application, cookie := newOfflineWeftTestApp(test)
	seedCoordinatorCodes(test, application, 100, 105)
	lease := coordinatorLease(test, application, cookie, map[string]any{
		"device_id": "unreviewed-gap-device", "entity_type": offlineEntityProductionRoll, "count": 1,
	})
	if lease.StartCode != 106 {
		test.Fatalf("unreviewed historical code was silently reused: %#v", lease)
	}
	for _, bounds := range [][2]int64{{0, 1}, {104, 103}, {101, 105}, {106, 106}} {
		response := reservationCall(test, application.offlineSalonCoordination, cookie, http.MethodPost, "/api/offline-salon/coordination", map[string]any{
			"start_code": bounds[0], "end_code": bounds[1],
		})
		if response.Code != http.StatusBadRequest && response.Code != http.StatusConflict {
			test.Fatalf("invalid or occupied range %v approved: %s", bounds, response.Body.String())
		}
	}
	approveCoordinatorGap(test, application, cookie, 101, 104)
	var approvedBy string
	if err := application.queryRow(`SELECT approved_by FROM salon_code_gap_approvals WHERE start_code=101 AND end_code=104`).Scan(&approvedBy); err != nil || approvedBy != "operator" {
		test.Fatalf("approval was not attributed: %s %v", approvedBy, err)
	}
	coordinatorLease(test, application, cookie, map[string]any{"device_id": "approved-gap-device", "entity_type": offlineEntityProductionRoll, "count": 2})
	requireStatus(test, reservationCall(test, application.offlineSalonCoordination, cookie, http.MethodPost, "/api/offline-salon/coordination", map[string]any{
		"start_code": 101, "end_code": 104,
	}), http.StatusConflict)
}

func TestOfflineCoordinatorFourBranchesGetDistinctOrderedRanges(test *testing.T) {
	application, cookie := newOfflineWeftTestApp(test)
	seedCoordinatorCodes(test, application, 100, 109)
	approveCoordinatorGap(test, application, cookie, 101, 108)
	responses := make(chan *httptest.ResponseRecorder, 4)
	var group sync.WaitGroup
	for _, device := range []string{"branch-one", "branch-two", "branch-three", "branch-four"} {
		group.Add(1)
		go func(deviceID string) {
			defer group.Done()
			responses <- reservationCall(test, application.offlineSalonCodeLease, cookie, http.MethodPost, "/api/offline-salon/code-lease", map[string]any{
				"device_id": deviceID, "entity_type": offlineEntityProductionRoll, "count": 2,
			})
		}(device)
	}
	group.Wait()
	close(responses)
	for response := range responses {
		requireStatus(test, response, http.StatusOK)
	}
	rows, err := application.query(`SELECT start_code,end_code FROM offline_code_leases ORDER BY start_code`)
	if err != nil {
		test.Fatal(err)
	}
	defer rows.Close()
	var count int
	for rows.Next() {
		var start, end int64
		if err := rows.Scan(&start, &end); err != nil {
			test.Fatal(err)
		}
		expected := int64(101 + count*2)
		if start != expected || end != expected+1 {
			test.Fatalf("overlapping or skipped branch range: %d..%d", start, end)
		}
		count++
	}
	if err := rows.Err(); err != nil {
		test.Fatal(err)
	}
	if count != 4 {
		test.Fatalf("expected four reservations, got %d", count)
	}
}

func TestOfflineCoordinatorDetectsShortageWithoutOfflineReservation(test *testing.T) {
	application, cookie := newOfflineWeftTestApp(test)
	for _, statement := range []string{
		`INSERT INTO salon(id_salon,machin_salon,chelle_id_salon,shom_chelle_salon,w_salon,tar_percent_salon,pod_percent_salon,ham_pod_salon) VALUES (1,'5',21,'201',60,50,50,'W1')`,
		`INSERT INTO nakh_salon(shom_machin_nakh_salon,ham_nakh_salon,w_nakh_salon) VALUES ('7','OLD',3)`,
	} {
		if _, err := application.exec(statement); err != nil {
			test.Fatal(err)
		}
	}
	response := reservationCall(test, application.offlineSalonCoordination, cookie, http.MethodGet, "/api/offline-salon/coordination", nil)
	requireStatus(test, response, http.StatusOK)
	var report struct {
		Stock []struct {
			Machine  string   `json:"machine"`
			Balanced bool     `json:"balanced"`
			Shortage float64  `json:"weft_shortage"`
			Batches  []record `json:"batch_shortages"`
			Issue    string   `json:"issue"`
		} `json:"stock"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &report); err != nil {
		test.Fatal(err)
	}
	if len(report.Stock) != 2 || report.Stock[0].Machine != "5" || report.Stock[0].Balanced || report.Stock[0].Shortage != 10 || report.Stock[1].Issue == "" {
		test.Fatalf("shortage or unmapped allocation hidden: %s", response.Body.String())
	}
	if batches := report.Stock[0].Batches; len(batches) != 1 || batches[0]["hambaft"] != "W1" || batches[0]["kg"] != float64(10) {
		test.Fatalf("missing shortage by batch: %#v", batches)
	}
}

func TestOfflineCoordinatorSharedDeviceKeepsUserOwnership(test *testing.T) {
	application, cookie := newOfflineWeftTestApp(test)
	first := coordinatorLease(test, application, cookie, map[string]any{
		"device_id": "shared-coordinator-device", "entity_type": offlineEntityProductionRoll, "count": 3,
	})
	response := httptest.NewRecorder()
	if err := application.createSession(response, httptest.NewRequest(http.MethodPost, "/api/login", nil), sessionInfo{UserID: 9, Username: "second-manager", Role: "manager"}); err != nil {
		test.Fatal(err)
	}
	otherCookie := response.Result().Cookies()[0]
	snapshot := bootstrapWeftSnapshot(test, application, otherCookie, first.DeviceID)
	if len(snapshot.Leases) != 0 {
		test.Fatalf("bootstrap exposed the previous user's codes: %#v", snapshot.Leases)
	}
	second := coordinatorLease(test, application, otherCookie, map[string]any{
		"device_id": first.DeviceID, "entity_type": offlineEntityProductionRoll, "count": 3,
		"existing_lease_id": first.LeaseID, "client_next_code": first.EndCode + 1,
	})
	if second.Username != "second-manager" || second.StartCode <= first.EndCode {
		test.Fatalf("shared-device ownership or ranges mixed: %#v", second)
	}
	previous, err := application.offlineSalonLeaseByID(nil, first.LeaseID)
	if err != nil || previous.NextCode != first.NextCode || previous.Status != "active" {
		test.Fatalf("other user changed an existing reservation: %#v %v", previous, err)
	}
	if _, err := application.exec(`UPDATE offline_code_leases SET next_code=end_code+1,status='exhausted' WHERE lease_id=?`, first.LeaseID); err != nil {
		test.Fatal(err)
	}
	ownerSnapshot := bootstrapWeftSnapshot(test, application, cookie, first.DeviceID)
	if len(ownerSnapshot.Leases) != 1 || ownerSnapshot.Leases[0].Username != first.Username || ownerSnapshot.Leases[0].Status != "exhausted" {
		test.Fatalf("exhausted reservation cannot restore ownership of its pending records: %#v", ownerSnapshot.Leases)
	}
}

func TestOfflineCoordinatorReportsCodesAndWeftWithoutConsumingStock(test *testing.T) {
	application, cookie := newOfflineWeftTestApp(test)
	const deviceID = "coordinator-inventory-device"
	leaseID, start := issueWeftLease(test, application, cookie, deviceID, 2)
	bootstrapWeftSnapshot(test, application, cookie, deviceID)
	result := syncOfflineRoll(test, application, cookie, deviceID, "coordinator-stock-roll", leaseID, start, 4)
	if result.Status != "synced" {
		test.Fatalf("roll not accepted: %#v", result)
	}
	response := reservationCall(test, application.offlineSalonCoordination, cookie, http.MethodGet, "/api/offline-salon/coordination", nil)
	requireStatus(test, response, http.StatusOK)
	var report struct {
		Leases []struct {
			Registered int `json:"registered"`
			Missing    int `json:"without_current_roll"`
		} `json:"leases"`
		Stock []struct {
			Machine  string  `json:"machine"`
			Weft     float64 `json:"weft_balance"`
			Locked   float64 `json:"weft_locked"`
			Balanced bool    `json:"balanced"`
		} `json:"stock"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &report); err != nil {
		test.Fatal(err)
	}
	if len(report.Leases) != 1 || report.Leases[0].Registered != 1 || report.Leases[0].Missing != 1 {
		test.Fatalf("reserved and produced rolls confused: %s", response.Body.String())
	}
	if len(report.Stock) != 1 || report.Stock[0].Machine != "5" || report.Stock[0].Weft != 18 || report.Stock[0].Locked != 18 || !report.Stock[0].Balanced {
		test.Fatalf("machine inventory or reservation changed twice: %s", response.Body.String())
	}
	if lockedWeftFor(test, application, deviceID, "W1") != 18 {
		test.Fatal("report changed the reservation")
	}

	viewer := httptest.NewRecorder()
	if err := application.createSession(viewer, httptest.NewRequest(http.MethodPost, "/api/login", nil), sessionInfo{UserID: 8, Username: "viewer", Role: "viewer"}); err != nil {
		test.Fatal(err)
	}
	requireStatus(test, reservationCall(test, application.offlineSalonCoordination, viewer.Result().Cookies()[0], http.MethodGet, "/api/offline-salon/coordination", nil), http.StatusForbidden)
}
