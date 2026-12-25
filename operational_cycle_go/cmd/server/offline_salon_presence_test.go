package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOfflineSessionControls(test *testing.T) {
	application, manager := newOfflineWeftTestApp(test)
	recorder := httptest.NewRecorder()
	if err := application.createSession(recorder, httptest.NewRequest(http.MethodPost, "/api/login", nil), sessionInfo{UserID: 9, Username: "other", Role: "viewer"}); err != nil {
		test.Fatal(err)
	}
	viewer := recorder.Result().Cookies()[0]
	const device = "device-presence-01"
	issueWeftLease(test, application, manager, device, 25)
	bootstrapWeftSnapshot(test, application, manager, device)
	call := func(cookie *http.Cookie, id, user, action string, expected int) bool {
		response := reservationCall(test, application.offlineSalonPresence, cookie, http.MethodPost, "/api/offline-salon/presence", record{"device_id": device, "session_id": id, "username": user, "action": action})
		requireStatus(test, response, expected)
		var output struct {
			Pause bool `json:"pause"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &output); err != nil {
			test.Fatal(err)
		}
		return output.Pause
	}
	check := func(cookie *http.Cookie, count, devices int) {
		response := reservationCall(test, application.offlineSalonSessions, cookie, http.MethodGet, "/api/offline-salon/sessions", nil)
		requireStatus(test, response, http.StatusOK)
		var report struct {
			Sessions []record `json:"sessions"`
			Devices  int      `json:"recent_devices"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &report); err != nil || len(report.Sessions) != count || report.Devices != devices {
			test.Fatalf("wrong session count: %s", response.Body.String())
		}
	}
	stop := func(cookie *http.Cookie, body record, status int) {
		requireStatus(test, reservationCall(test, application.offlineSalonSessions, cookie, http.MethodPost, "/api/offline-salon/sessions", body), status)
	}
	check(manager, 0, 0)
	const first = "session-00001"
	const second = "session-00002"
	call(manager, first, "operator", "heartbeat", 200)
	call(viewer, first, "operator", "heartbeat", 403)
	call(viewer, first, "other", "heartbeat", 403)
	call(viewer, second, "other", "heartbeat", 200)
	check(manager, 2, 1)
	check(viewer, 1, 1)
	stop(viewer, record{"action": "pause", "session_id": first}, 409)
	stop(viewer, record{"action": "pause_all"}, 200)
	if !call(viewer, second, "other", "heartbeat", 200) || call(manager, first, "operator", "heartbeat", 200) {
		test.Fatal("stop crossed user scope")
	}
	if _, err := application.exec("UPDATE offline_salon_sessions SET last_seen_at='2000-01-01T00:00:00Z'"); err != nil {
		test.Fatal(err)
	}
	check(manager, 1, 0)
	stop(manager, record{"action": "pause_all"}, 200)
	for attempt := 0; attempt < 2; attempt++ {
		if !call(manager, first, "operator", "heartbeat", 200) {
			test.Fatal("paused session resumed")
		}
	}
	check(manager, 0, 0)
	if call(manager, "reopened-01", "operator", "heartbeat", 200) {
		test.Fatal("explicit reopen blocked")
	}
	call(manager, "reopened-01", "operator", "close", 200)
	if !call(manager, "reopened-01", "operator", "heartbeat", 200) {
		test.Fatal("late heartbeat revived closed session")
	}
	check(manager, 0, 0)
	var leases int
	if err := application.queryRow("SELECT COUNT(*) FROM offline_code_leases WHERE status='active'").Scan(&leases); err != nil || leases != 1 || lockedWeftFor(test, application, device, "W1") != 20 {
		test.Fatal("session management changed reservations")
	}
}

// Sessions left open by a killed browser must not be advertised as active
// programs; the manager can close them explicitly without freeing reservations.
func TestOfflineStaleSessionsAreNotReportedAsActive(test *testing.T) {
	application, manager := newOfflineWeftTestApp(test)
	const device = "device-stale-01"
	issueWeftLease(test, application, manager, device, 25)
	bootstrapWeftSnapshot(test, application, manager, device)
	for _, session := range []string{"stale-000001", "stale-000002"} {
		requireStatus(test, reservationCall(test, application.offlineSalonPresence, manager,
			http.MethodPost, "/api/offline-salon/presence",
			record{"device_id": device, "session_id": session, "username": "operator", "action": "heartbeat"}), http.StatusOK)
	}
	if _, err := application.exec("UPDATE offline_salon_sessions SET last_seen_at='2000-01-01T00:00:00Z'"); err != nil {
		test.Fatal(err)
	}
	read := func() (stale int, active int) {
		response := reservationCall(test, application.offlineSalonSessions, manager,
			http.MethodGet, "/api/offline-salon/sessions", nil)
		requireStatus(test, response, http.StatusOK)
		var report struct {
			Sessions []struct {
				Active bool `json:"active"`
				Stale  bool `json:"stale"`
			} `json:"sessions"`
			StaleSessions int `json:"stale_sessions"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &report); err != nil {
			test.Fatal(err)
		}
		for _, session := range report.Sessions {
			if session.Active {
				active++
			}
		}
		return report.StaleSessions, active
	}
	stale, active := read()
	if stale != 2 || active != 0 {
		test.Fatalf("stale=%d active=%d, want two stale and no active program", stale, active)
	}
	requireStatus(test, reservationCall(test, application.offlineSalonSessions, manager,
		http.MethodPost, "/api/offline-salon/sessions", record{"action": "close_stale"}), http.StatusOK)
	if stale, active := read(); stale != 0 || active != 0 {
		test.Fatalf("after cleanup stale=%d active=%d", stale, active)
	}
	if locked := lockedWeftFor(test, application, device, "W1"); locked != 20 {
		test.Fatalf("closing stale sessions changed reservations: %v", locked)
	}
}

// End-of-shift settlement closes every open or paused session without
// touching the reserved codes or yarn allocations.
func TestOfflineShiftEndCloseAllSessions(test *testing.T) {
	application, manager := newOfflineWeftTestApp(test)
	const device = "device-shift-01"
	issueWeftLease(test, application, manager, device, 25)
	bootstrapWeftSnapshot(test, application, manager, device)
	for _, session := range []string{"shift-000001", "shift-000002"} {
		requireStatus(test, reservationCall(test, application.offlineSalonPresence, manager,
			http.MethodPost, "/api/offline-salon/presence",
			record{"device_id": device, "session_id": session, "username": "operator", "action": "heartbeat"}), http.StatusOK)
	}
	requireStatus(test, reservationCall(test, application.offlineSalonSessions, manager,
		http.MethodPost, "/api/offline-salon/sessions", record{"action": "close_all"}), http.StatusOK)
	response := reservationCall(test, application.offlineSalonSessions, manager,
		http.MethodGet, "/api/offline-salon/sessions", nil)
	requireStatus(test, response, http.StatusOK)
	var report struct {
		Sessions []record `json:"sessions"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &report); err != nil {
		test.Fatal(err)
	}
	if len(report.Sessions) != 0 {
		test.Fatalf("shift-end close_all left sessions listed: %s", response.Body.String())
	}
	var leases int
	if err := application.queryRow("SELECT COUNT(*) FROM offline_code_leases WHERE status='active'").Scan(&leases); err != nil || leases != 1 || lockedWeftFor(test, application, device, "W1") != 20 {
		test.Fatal("shift-end settlement changed reservations")
	}
}

func TestOfflineShiftEndBlockedByUnresolvedLocalQueue(test *testing.T) {
	application, manager := newOfflineWeftTestApp(test)
	const device = "device-queue-01"
	issueWeftLease(test, application, manager, device, 25)
	bootstrapWeftSnapshot(test, application, manager, device)
	presence := func(sessionID, action string, payload record) *httptest.ResponseRecorder {
		body := record{"device_id": device, "session_id": sessionID, "username": "operator", "action": action}
		for key, value := range payload {
			body[key] = value
		}
		return reservationCall(test, application.offlineSalonPresence, manager,
			http.MethodPost, "/api/offline-salon/presence", body)
	}
	requireStatus(test, presence("queue-000001", "heartbeat", record{"queue_pending": 2, "queue_sending": 1, "queue_rejected": 3}), http.StatusOK)

	type sessionReport struct {
		Sessions []struct {
			QueuePending  int  `json:"queue_pending"`
			QueueSending  int  `json:"queue_sending"`
			QueueRejected int  `json:"queue_rejected"`
			QueueBlocked  bool `json:"queue_blocked"`
		} `json:"sessions"`
		QueueBlockedSessions    int `json:"queue_blocked_sessions"`
		QueueBlockedDeviceCount int `json:"queue_blocked_device_count"`
		QueueBlockedDevices     []struct {
			DeviceID      string `json:"device_id"`
			QueuePending  int    `json:"queue_pending"`
			QueueSending  int    `json:"queue_sending"`
			QueueRejected int    `json:"queue_rejected"`
		} `json:"queue_blocked_devices"`
		QueuePendingTotal  int `json:"queue_pending_total"`
		QueueRejectedTotal int `json:"queue_rejected_total"`
	}
	read := func() (sessionReport, string) {
		response := reservationCall(test, application.offlineSalonSessions, manager,
			http.MethodGet, "/api/offline-salon/sessions", nil)
		requireStatus(test, response, http.StatusOK)
		var report sessionReport
		if err := json.Unmarshal(response.Body.Bytes(), &report); err != nil {
			test.Fatal(err)
		}
		return report, response.Body.String()
	}
	report, raw := read()
	if len(report.Sessions) != 1 || !report.Sessions[0].QueueBlocked || report.Sessions[0].QueuePending != 2 ||
		report.Sessions[0].QueueSending != 1 || report.Sessions[0].QueueRejected != 3 ||
		report.QueueBlockedSessions != 1 || report.QueueBlockedDeviceCount != 1 ||
		len(report.QueueBlockedDevices) != 1 || report.QueueBlockedDevices[0].DeviceID != device ||
		report.QueueBlockedDevices[0].QueueRejected != 3 ||
		report.QueuePendingTotal != 3 || report.QueueRejectedTotal != 3 {
		test.Fatalf("queue report not returned: %s", raw)
	}

	blocked := reservationCall(test, application.offlineSalonSessions, manager,
		http.MethodPost, "/api/offline-salon/sessions", record{"action": "close_all"})
	requireStatus(test, blocked, http.StatusConflict)
	var state string
	if err := application.queryRow("SELECT state FROM offline_salon_sessions WHERE session_id=?", "queue-000001").Scan(&state); err != nil || state != "open" {
		test.Fatalf("blocked settlement changed session state: %s %v", state, err)
	}
	if locked := lockedWeftFor(test, application, device, "W1"); locked != 20 {
		test.Fatalf("blocked settlement changed reservations: %v", locked)
	}

	// Closing the browser page must not erase the device's unresolved queue evidence.
	requireStatus(test, presence("queue-000001", "close", nil), http.StatusOK)
	report, raw = read()
	if len(report.Sessions) != 0 || report.QueueBlockedSessions != 0 || report.QueueBlockedDeviceCount != 1 ||
		len(report.QueueBlockedDevices) != 1 || report.QueueBlockedDevices[0].QueuePending != 2 {
		test.Fatalf("closed page hid unresolved device queue: %s", raw)
	}
	requireStatus(test, reservationCall(test, application.offlineSalonSessions, manager,
		http.MethodPost, "/api/offline-salon/sessions", record{"action": "close_all"}), http.StatusConflict)

	// A new session on the same device supersedes its snapshot; omitted fields
	// preserve the previous confirmed value instead of becoming a false zero.
	requireStatus(test, presence("queue-000002", "heartbeat", record{"queue_pending": 0}), http.StatusOK)
	report, raw = read()
	if len(report.Sessions) != 1 || report.QueueBlockedDeviceCount != 1 || report.QueueBlockedDevices[0].QueuePending != 0 ||
		report.QueueBlockedDevices[0].QueueSending != 1 || report.QueueBlockedDevices[0].QueueRejected != 3 {
		test.Fatalf("partial new-session report lost unresolved fields: %s", raw)
	}
	requireStatus(test, reservationCall(test, application.offlineSalonSessions, manager,
		http.MethodPost, "/api/offline-salon/sessions", record{"action": "close_all"}), http.StatusConflict)
	requireStatus(test, presence("queue-000002", "heartbeat", record{"queue_sending": 0, "queue_rejected": 0}), http.StatusOK)
	report, raw = read()
	if report.QueueBlockedDeviceCount != 0 || len(report.QueueBlockedDevices) != 0 {
		test.Fatalf("cleared device queue remained blocked: %s", raw)
	}
	requireStatus(test, reservationCall(test, application.offlineSalonSessions, manager,
		http.MethodPost, "/api/offline-salon/sessions", record{"action": "close_all"}), http.StatusOK)
	if err := application.queryRow("SELECT state FROM offline_salon_sessions WHERE session_id=?", "queue-000002").Scan(&state); err != nil || state != "closed" {
		test.Fatalf("cleared settlement did not close session: %s %v", state, err)
	}
	if locked := lockedWeftFor(test, application, device, "W1"); locked != 20 {
		test.Fatalf("successful settlement changed reservations: %v", locked)
	}
}

func TestOfflinePresenceRejectsInvalidQueueReports(test *testing.T) {
	application, manager := newOfflineWeftTestApp(test)
	base := record{"device_id": "device-queue-02", "session_id": "queue-000002", "username": "operator", "action": "heartbeat"}
	for _, invalid := range []any{-1, offlineQueueReportMaxCount + 1, "bad"} {
		payload := record{}
		for key, value := range base {
			payload[key] = value
		}
		payload["queue_pending"] = invalid
		requireStatus(test, reservationCall(test, application.offlineSalonPresence, manager,
			http.MethodPost, "/api/offline-salon/presence", payload), http.StatusBadRequest)
	}
	var count int
	if err := application.queryRow("SELECT COUNT(*) FROM offline_salon_device_queue_reports").Scan(&count); err != nil || count != 0 {
		test.Fatalf("invalid queue report was stored: %d %v", count, err)
	}
}

func TestOfflineQueueResolutionRequiresManagerAndIsAudited(test *testing.T) {
	application, manager := newOfflineWeftTestApp(test)
	recorder := httptest.NewRecorder()
	if err := application.createSession(recorder, httptest.NewRequest(http.MethodPost, "/api/login", nil),
		sessionInfo{UserID: 7, Username: "viewer", Role: "viewer"}); err != nil {
		test.Fatal(err)
	}
	viewer := recorder.Result().Cookies()[0]
	const device = "device-resolve-01"
	const sessionID = "resolve-00001"
	presence := func(action string, payload record) *httptest.ResponseRecorder {
		body := record{"device_id": device, "session_id": sessionID, "username": "operator", "action": action}
		for key, value := range payload {
			body[key] = value
		}
		return reservationCall(test, application.offlineSalonPresence, manager,
			http.MethodPost, "/api/offline-salon/presence", body)
	}
	requireStatus(test, presence("heartbeat", record{"queue_pending": 2, "queue_sending": 1, "queue_rejected": 4}), http.StatusOK)
	resolve := func(cookie *http.Cookie, payload record) *httptest.ResponseRecorder {
		body := record{"action": "resolve_queue"}
		for key, value := range payload {
			body[key] = value
		}
		return reservationCall(test, application.offlineSalonSessions, cookie,
			http.MethodPost, "/api/offline-salon/sessions", body)
	}
	requireStatus(test, resolve(viewer, record{"device_id": device, "note": "بررسی شد"}), http.StatusForbidden)
	requireStatus(test, resolve(manager, record{"device_id": device, "note": "  "}), http.StatusBadRequest)
	requireStatus(test, resolve(manager, record{"device_id": device, "note": "بررسی انبار و تأیید مسئول پیگیری"}), http.StatusOK)
	var count int
	if err := application.queryRow("SELECT COUNT(*) FROM offline_salon_device_queue_reports WHERE device_id=? AND pending=0 AND sending=0 AND rejected=0", device).Scan(&count); err != nil || count != 1 {
		test.Fatalf("resolved device report was not cleared: %d %v", count, err)
	}
	var pending, sending, rejected int
	var resolvedBy, note string
	if err := application.queryRow(`SELECT pending,sending,rejected,resolved_by,note FROM offline_salon_queue_exceptions WHERE device_id=? ORDER BY id DESC LIMIT 1`, device).
		Scan(&pending, &sending, &rejected, &resolvedBy, &note); err != nil || pending != 2 || sending != 1 || rejected != 4 ||
		resolvedBy == "" || note == "" {
		test.Fatalf("queue exception audit row missing: %d %d %d %q %q %v", pending, sending, rejected, resolvedBy, note, err)
	}
	requireStatus(test, reservationCall(test, application.offlineSalonSessions, manager,
		http.MethodPost, "/api/offline-salon/sessions", record{"action": "close_all"}), http.StatusOK)

	// The local queue is still on the device; a later still-pending heartbeat blocks settlement again.
	requireStatus(test, presence("heartbeat", record{"queue_pending": 1}), http.StatusOK)
	requireStatus(test, reservationCall(test, application.offlineSalonSessions, manager,
		http.MethodPost, "/api/offline-salon/sessions", record{"action": "close_all"}), http.StatusConflict)
}
