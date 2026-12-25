package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSalonDiscrepanciesRequiresManagerReadOnly(t *testing.T) {
	application, manager := newOfflineWeftTestApp(t)
	recorder := httptest.NewRecorder()
	application.salonDiscrepancies(recorder, httptest.NewRequest(http.MethodGet, "/api/offline-salon/discrepancies", nil))
	requireStatus(t, recorder, http.StatusUnauthorized)

	recorder = httptest.NewRecorder()
	if err := application.createSession(recorder, httptest.NewRequest(http.MethodPost, "/api/login", nil),
		sessionInfo{UserID: 4, Username: "viewer", Role: "viewer"}); err != nil {
		t.Fatal(err)
	}
	viewer := recorder.Result().Cookies()[0]
	requireStatus(t, reservationCall(t, application.salonDiscrepancies, viewer, http.MethodGet, "/api/offline-salon/discrepancies", nil), http.StatusForbidden)
	requireStatus(t, reservationCall(t, application.salonDiscrepancies, manager, http.MethodPost, "/api/offline-salon/discrepancies", record{}), http.StatusMethodNotAllowed)
	response := reservationCall(t, application.salonDiscrepancies, manager, http.MethodGet, "/api/offline-salon/discrepancies", nil)
	requireStatus(t, response, http.StatusOK)
	var empty struct {
		Version       int `json:"version"`
		RejectedCount int `json:"rejected_count"`
		BlockedCount  int `json:"queue_blocked_device_count"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &empty); err != nil {
		t.Fatal(err)
	}
	if empty.Version != 1 || empty.RejectedCount != 0 || empty.BlockedCount != 0 {
		t.Fatalf("unexpected empty discrepancy report: %s", response.Body.String())
	}
}

func TestSalonDiscrepanciesListsRejectedAndBlockedDevices(t *testing.T) {
	application, manager := newOfflineWeftTestApp(t)
	const device = "device-discrepancy-01"
	const clientUUID = "rejected-0001-aaaa"
	const now = "2026-12-25T09:00:00Z"
	if _, err := application.exec(`INSERT INTO offline_sync_receipts
		(client_uuid,entity_type,device_id,username,status,server_id,error_code,error_message,payload_hash,created_at,updated_at)
		VALUES (?,?,?,?,?,NULL,?,?,?,?,?)`,
		clientUUID, offlineEntityProductionRoll, device, "operator", "rejected",
		"DUPLICATE_CODE", "کد طاقه تکراری است", "hash-fixture", now, now); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, reservationCall(t, application.offlineSalonPresence, manager,
		http.MethodPost, "/api/offline-salon/presence", record{
			"device_id": device, "session_id": "discrepancy-0001", "username": "operator",
			"action": "heartbeat", "queue_pending": 2, "queue_sending": 1, "queue_rejected": 3,
		}), http.StatusOK)
	response := reservationCall(t, application.salonDiscrepancies, manager, http.MethodGet, "/api/offline-salon/discrepancies", nil)
	requireStatus(t, response, http.StatusOK)
	var report struct {
		Rejected []struct {
			ClientUUID   string `json:"client_uuid"`
			EntityType   string `json:"entity_type"`
			DeviceID     string `json:"device_id"`
			Username     string `json:"username"`
			ErrorCode    string `json:"error_code"`
			ErrorMessage string `json:"error_message"`
			CreatedAt    string `json:"created_at"`
		} `json:"rejected_receipts"`
		RejectedCount int `json:"rejected_count"`
		Blocked       []struct {
			DeviceID      string `json:"device_id"`
			QueuePending  int    `json:"queue_pending"`
			QueueSending  int    `json:"queue_sending"`
			QueueRejected int    `json:"queue_rejected"`
		} `json:"queue_blocked_devices"`
		BlockedCount int `json:"queue_blocked_device_count"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.RejectedCount != 1 || len(report.Rejected) != 1 || report.Rejected[0].ClientUUID != clientUUID ||
		report.Rejected[0].DeviceID != device || report.Rejected[0].ErrorCode != "DUPLICATE_CODE" ||
		report.Rejected[0].ErrorMessage == "" || report.Rejected[0].CreatedAt != now {
		t.Fatalf("rejected receipt missing from discrepancy report: %s", response.Body.String())
	}
	if report.BlockedCount != 1 || len(report.Blocked) != 1 || report.Blocked[0].DeviceID != device ||
		report.Blocked[0].QueuePending != 2 || report.Blocked[0].QueueSending != 1 || report.Blocked[0].QueueRejected != 3 {
		t.Fatalf("blocked device missing from discrepancy report: %s", response.Body.String())
	}
}

func TestFilterSalonStockDiscrepancies(t *testing.T) {
	stock := []record{
		{"machine": "5", "balanced": true},
		{"machine": "6", "balanced": false, "weft_shortage": 2.5},
		{"machine": "7", "issue": "چله تخصیص‌یافته پیدا نشد"},
	}
	issues := filterSalonStockDiscrepancies(stock)
	if len(issues) != 2 || issues[0]["machine"] != "6" || issues[1]["machine"] != "7" {
		t.Fatalf("unexpected stock discrepancy filter: %#v", issues)
	}
}

func TestFilterSalonRevokedLeaseDiscrepancies(t *testing.T) {
	leases := []record{
		{"lease_id": "active", "status": "active", "without_current_roll": int64(5)},
		{"lease_id": "revoked-empty", "status": "revoked", "without_current_roll": int64(0)},
		{"lease_id": "revoked-missing", "status": "revoked", "without_current_roll": int64(3)},
		{"lease_id": "exhausted", "status": "exhausted", "without_current_roll": int64(1)},
	}
	issues := filterSalonRevokedLeaseDiscrepancies(leases)
	if len(issues) != 1 || issues[0]["lease_id"] != "revoked-missing" {
		t.Fatalf("unexpected revoked lease filter: %#v", issues)
	}
}
