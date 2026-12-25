package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// newOfflineWeftTestApp seeds one machine (5), one chelle (21), a hall weft
// allocation of 20 kg for batch W1, warehouse weft supply, and a configured
// weft formula so both the online and offline roll paths can be exercised.
func newOfflineWeftTestApp(t *testing.T) (*app, *http.Cookie) {
	t.Helper()
	application := newBeamFormulaTestApp(t)
	for _, statement := range []string{
		`INSERT INTO kala_name(id_kala_name,name_kala_name) VALUES(12,'پارچه')`,
		`INSERT INTO mosh_name(name_mosh) VALUES('مالک')`,
		`INSERT INTO nakh_name(name_nakh_name) VALUES('نخ')`,
		`INSERT INTO chelle(id_chelle,tarikh_chelle,shom_chelle,w_chelle,hambaft_chelle,machin_chelle)
			VALUES (21,'1405/09/26','201',300,'تار','5')`,
		`INSERT INTO gere(id_gere,name_gere,shom_chelle_gere,machin_gere,tarikh_gere,chelle_id_gere)
			VALUES (1,'گره','201','5','1405/09/27',21)`,
		`INSERT INTO chelle_formul(chelle_id,machine,shom_chelle,kala_name,ham_chelle,ham_pod,tar_percent,pod_percent)
			VALUES (21,'5','201','پارچه','تار','W1',50,50)`,
		`INSERT INTO nakh_vor(id_nakh_vor,tarikh_nakh_vor,hambaft_nakh_vor,w_vor_nakh_vor,moshname_nakh_vor,nakh_name_nakh_vor)
			VALUES (1,'1405/09/20','W1',100,'مالک','نخ')`,
		`INSERT INTO nakh_salon(shom_machin_nakh_salon,ham_nakh_salon,w_nakh_salon,shom_chelle_nakh_salon,
			mosh_name_nakh_salon,vor_khor_nakh_salon,nakh_name_nakh_salon,chelle_id_nakh_salon)
			VALUES ('5','W1',20,'201','مالک','vorud','نخ',21)`,
	} {
		if _, err := application.exec(statement); err != nil {
			t.Fatalf("seed %q: %v", statement, err)
		}
	}
	session := httptest.NewRecorder()
	if err := application.createSession(session, httptest.NewRequest(http.MethodPost, "/api/login", nil),
		sessionInfo{UserID: 7, Username: "operator", Role: "manager"}); err != nil {
		t.Fatal(err)
	}
	return application, session.Result().Cookies()[0]
}

func reservationCall(t *testing.T, handler http.HandlerFunc, cookie *http.Cookie, method, path string, payload any) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	if payload != nil {
		if err := json.NewEncoder(&body).Encode(payload); err != nil {
			t.Fatal(err)
		}
	}
	request := httptest.NewRequest(method, path, &body)
	request.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		request.AddCookie(cookie)
	}
	response := httptest.NewRecorder()
	handler(response, request)
	return response
}

func requireErrorContains(t *testing.T, response *httptest.ResponseRecorder, status int, fragments ...string) {
	t.Helper()
	requireStatus(t, response, status)
	body := response.Body.String()
	for _, fragment := range fragments {
		if !strings.Contains(body, fragment) {
			t.Fatalf("response missing %q: %s", fragment, body)
		}
	}
}

func bootstrapWeftSnapshot(t *testing.T, application *app, cookie *http.Cookie, deviceID string) offlineSnapshot {
	t.Helper()
	response := reservationCall(t, application.offlineSalonBootstrap, cookie, http.MethodGet,
		"/api/offline-salon/bootstrap?device_id="+url.QueryEscape(deviceID), nil)
	requireStatus(t, response, http.StatusOK)
	var snapshot offlineSnapshot
	if err := json.Unmarshal(response.Body.Bytes(), &snapshot); err != nil {
		t.Fatalf("decode bootstrap: %v", err)
	}
	return snapshot
}

func snapshotChelleFor(snapshot offlineSnapshot, machine string, chelleID int64) (offlineChelleView, bool) {
	for _, item := range snapshot.Chelles {
		if item.Machine == machine && item.ChelleID == chelleID {
			return item, true
		}
	}
	return offlineChelleView{}, false
}

func lockedWeftFor(t *testing.T, application *app, deviceID, hambaft string) float64 {
	t.Helper()
	var kg float64
	err := application.queryRow(`SELECT COALESCE(SUM(locked_kg),0) FROM offline_weft_reservations
		WHERE device_id=? AND TRIM(hambaft)=?`, deviceID, hambaft).Scan(&kg)
	if err != nil {
		t.Fatal(err)
	}
	return kg
}

func countWeftReservations(t *testing.T, application *app, deviceID string) int {
	t.Helper()
	var count int
	if err := application.queryRow(`SELECT COUNT(*) FROM offline_weft_reservations WHERE device_id=?`, deviceID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func readOnlinePodOptions(t *testing.T, application *app) (items []map[string]any, payload map[string]any) {
	t.Helper()
	response := httptest.NewRecorder()
	application.salonPodOptions(response, "5", 21)
	requireStatus(t, response, http.StatusOK)
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode pod options: %v (%s)", err, response.Body.String())
	}
	rawItems, _ := payload["items"].([]any)
	for _, raw := range rawItems {
		if item, ok := raw.(map[string]any); ok {
			items = append(items, item)
		}
	}
	return items, payload
}

func postOnlineRoll(t *testing.T, application *app, cookie *http.Cookie, weight float64) *httptest.ResponseRecorder {
	t.Helper()
	return reservationCall(t, application.salon, cookie, http.MethodPost, "/api/salon", map[string]any{
		"id": 0, "metr": 100, "weight": weight, "machine": "5", "kala_id": 12,
		"ham_pod": "W1", "ham_chelle": "تار", "shom_chelle": "201", "chelle_id": 21,
		"tar_percent": 50, "pod_percent": 50, "formula_confirmed": true,
	})
}

func postOnlineWeft(application *app, weight float64, direction string) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	payload := map[string]any{
		"machine": "5", "ham_nakh": "W1", "weight": weight, "chelle_id": 21,
		"mosh_name": "مالک", "nakh_name": "نخ", "vor_khor": direction,
	}
	body, _ := json.Marshal(payload)
	request := httptest.NewRequest(http.MethodPost, "/api/nakh-salon", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	application.nakhSalon(response, request)
	return response
}

func issueWeftLease(t *testing.T, application *app, cookie *http.Cookie, deviceID string, count int) (string, int64) {
	t.Helper()
	response := reservationCall(t, application.offlineSalonCodeLease, cookie, http.MethodPost, "/api/offline-salon/code-lease", map[string]any{
		"device_id": deviceID, "entity_type": offlineEntityProductionRoll, "need": "more", "count": count,
	})
	requireStatus(t, response, http.StatusOK)
	var payload struct {
		Lease struct {
			LeaseID   string `json:"lease_id"`
			StartCode int64  `json:"start_code"`
		} `json:"lease"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode lease: %v", err)
	}
	if payload.Lease.LeaseID == "" || payload.Lease.StartCode <= 0 {
		t.Fatalf("invalid lease response: %s", response.Body.String())
	}
	return payload.Lease.LeaseID, payload.Lease.StartCode
}

func syncOfflineRoll(t *testing.T, application *app, cookie *http.Cookie, deviceID, uuid, leaseID string, rollCode int64, weight float64) offlineSyncResult {
	t.Helper()
	payload := map[string]any{
		"metr": 100, "weight": weight, "machine": "5", "kala_id": 12, "kala": "پارچه",
		"ham_pod": "W1", "ham_chelle": "تار", "shom_chelle": "201", "chelle_id": 21,
		"tar_percent": 50, "pod_percent": 50, "formula_confirmed": true,
		"formula_source": "beam", "tarikh": "1405/09/28",
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	envelope := map[string]any{
		"device_id": deviceID, "app_version": "test", "batch_id": "batch-" + uuid,
		"records": []map[string]any{{
			"client_uuid": uuid, "entity_type": offlineEntityProductionRoll, "client_seq": rollCode,
			"captured_at": "2026-12-19T10:00:00Z", "lease_id": leaseID, "roll_code": rollCode,
			"payload_hash": hex.EncodeToString(sum[:]), "payload": json.RawMessage(raw),
		}},
	}
	response := reservationCall(t, application.offlineSalonSync, cookie, http.MethodPost, "/api/offline-salon/sync", envelope)
	requireStatus(t, response, http.StatusOK)
	var out struct {
		Success bool                `json:"success"`
		Results []offlineSyncResult `json:"results"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode sync: %v (%s)", err, response.Body.String())
	}
	if !out.Success || len(out.Results) != 1 {
		t.Fatalf("unexpected sync response: %s", response.Body.String())
	}
	return out.Results[0]
}

func TestOfflineBootstrapReservesWeftAndBlocksOnlineUse(t *testing.T) {
	application, cookie := newOfflineWeftTestApp(t)
	const deviceID = "device-aaaa-0001"

	snapshot := bootstrapWeftSnapshot(t, application, cookie, deviceID)
	chelle, found := snapshotChelleFor(snapshot, "5", 21)
	if !found {
		t.Fatalf("bootstrap snapshot missing chelle 21: %#v", snapshot.Chelles)
	}
	if chelle.WeftBalance != 20 || len(chelle.PodOptions) != 1 ||
		chelle.PodOptions[0].Hambaft != "W1" || chelle.PodOptions[0].Available != 20 ||
		chelle.PodOptions[0].Balance != 20 || !chelle.PodOptions[0].Selectable {
		t.Fatalf("snapshot did not expose the reserved weft as available offline: %#v", chelle)
	}
	if locked := lockedWeftFor(t, application, deviceID, "W1"); math.Abs(locked-20) > salonWeftEpsilon {
		t.Fatalf("reservation locked %.3f kg, want 20", locked)
	}

	items, payload := readOnlinePodOptions(t, application)
	if len(items) != 1 || items[0]["selectable"] == true || items[0]["available"] != float64(0) || items[0]["locked"] != float64(20) {
		t.Fatalf("online pod options did not hide the reserved weft: %#v", items)
	}
	if payload["weft_locked"] != float64(20) || payload["weft_unreserved"] != float64(0) || payload["weft_balance"] != float64(20) {
		t.Fatalf("online pod summary is wrong: %#v", payload)
	}

	requireErrorContains(t, postOnlineRoll(t, application, cookie, 10), http.StatusConflict, "ورود نخ سالن", "قفل شده")

	// Online entries must allocate more weft yarn before they can produce.
	requireStatus(t, postOnlineWeft(application, 10, "vorud"), http.StatusOK)
	items, payload = readOnlinePodOptions(t, application)
	if len(items) != 1 || items[0]["available"] != float64(10) || items[0]["locked"] != float64(20) || items[0]["selectable"] != true {
		t.Fatalf("extra weft did not become available online: %#v", items)
	}
	if payload["weft_unreserved"] != float64(10) {
		t.Fatalf("unreserved weft was not updated: %#v", payload)
	}

	requireStatus(t, postOnlineRoll(t, application, cookie, 20), http.StatusOK)
	requireErrorContains(t, postOnlineRoll(t, application, cookie, 2), http.StatusConflict, "ورود نخ سالن")
	if locked := lockedWeftFor(t, application, deviceID, "W1"); math.Abs(locked-20) > salonWeftEpsilon {
		t.Fatalf("online production changed the offline reservation: %.3f", locked)
	}
}

func TestOfflineSyncConsumesOwnReservationAndIsIdempotent(t *testing.T) {
	application, cookie := newOfflineWeftTestApp(t)
	const deviceID = "device-aaaa-0002"

	// Online production consumes 10 kg of the 20 kg allocated before any
	// offline device is bootstrapped.
	requireStatus(t, postOnlineRoll(t, application, cookie, 20), http.StatusOK)

	snapshot := bootstrapWeftSnapshot(t, application, cookie, deviceID)
	chelle, found := snapshotChelleFor(snapshot, "5", 21)
	if !found || math.Abs(chelle.WeftBalance-10) > salonWeftEpsilon {
		t.Fatalf("snapshot reservation should be the remaining 10 kg: %#v", chelle)
	}
	requireErrorContains(t, postOnlineRoll(t, application, cookie, 2), http.StatusConflict, "ورود نخ سالن")

	leaseID, startCode := issueWeftLease(t, application, cookie, deviceID, 5)

	first := syncOfflineRoll(t, application, cookie, deviceID, "record-0001-aaaa", leaseID, startCode, 16)
	if first.Status != "synced" {
		t.Fatalf("first offline roll was not synced: %#v", first)
	}
	if locked := lockedWeftFor(t, application, deviceID, "W1"); math.Abs(locked-2) > salonWeftEpsilon {
		t.Fatalf("reservation after first sync = %.3f, want 2", locked)
	}

	// Replaying the same idempotency key must not decrement the lock again.
	replay := syncOfflineRoll(t, application, cookie, deviceID, "record-0001-aaaa", leaseID, startCode, 16)
	if replay.Status != "synced" || !replay.Idempotent {
		t.Fatalf("replayed offline roll was not idempotent: %#v", replay)
	}
	if locked := lockedWeftFor(t, application, deviceID, "W1"); math.Abs(locked-2) > salonWeftEpsilon {
		t.Fatalf("idempotent replay changed the reservation to %.3f", locked)
	}

	second := syncOfflineRoll(t, application, cookie, deviceID, "record-0002-bbbb", leaseID, startCode+1, 4)
	if second.Status != "synced" {
		t.Fatalf("second offline roll was not synced: %#v", second)
	}
	if locked := lockedWeftFor(t, application, deviceID, "W1"); locked > salonWeftEpsilon {
		t.Fatalf("reservation should be released after consuming it, got %.3f", locked)
	}
	if count := countWeftReservations(t, application, deviceID); count != 0 {
		t.Fatalf("exhausted reservation row was not removed: %d", count)
	}
	var usedRolls int
	if err := application.queryRow(`SELECT COUNT(*) FROM salon WHERE machin_salon='5'`).Scan(&usedRolls); err != nil || usedRolls != 3 {
		t.Fatalf("expected two offline rolls plus one online roll, got %d (%v)", usedRolls, err)
	}

	third := syncOfflineRoll(t, application, cookie, deviceID, "record-0003-cccc", leaseID, startCode+2, 2)
	if third.Status != "rejected" || third.ErrorCode != "STOCK_INSUFFICIENT" {
		t.Fatalf("offline roll beyond stock was not rejected: %#v", third)
	}
}

func TestOfflineSyncReplayOneHundredTimesIsIdempotent(t *testing.T) {
	application, cookie := newOfflineWeftTestApp(t)
	const deviceID = "device-replay-0100"
	const clientUUID = "record-replay-0100"
	bootstrapWeftSnapshot(t, application, cookie, deviceID)
	leaseID, startCode := issueWeftLease(t, application, cookie, deviceID, 3)

	first := syncOfflineRoll(t, application, cookie, deviceID, clientUUID, leaseID, startCode, 16)
	if first.Status != "synced" {
		t.Fatalf("first offline roll was not synced: %#v", first)
	}
	var rolls, receipts int
	if err := application.queryRow(`SELECT COUNT(*) FROM salon WHERE machin_salon='5'`).Scan(&rolls); err != nil {
		t.Fatal(err)
	}
	if err := application.queryRow(`SELECT COUNT(*) FROM offline_sync_receipts WHERE client_uuid=?`, clientUUID).Scan(&receipts); err != nil {
		t.Fatal(err)
	}
	locked := lockedWeftFor(t, application, deviceID, "W1")
	if rolls != 1 || receipts != 1 || math.Abs(locked-12) > salonWeftEpsilon {
		t.Fatalf("unexpected first state rolls=%d receipts=%d locked=%.3f", rolls, receipts, locked)
	}

	for attempt := 0; attempt < 100; attempt++ {
		replay := syncOfflineRoll(t, application, cookie, deviceID, clientUUID, leaseID, startCode, 16)
		if replay.Status != "synced" || !replay.Idempotent {
			t.Fatalf("replay %d was not idempotent: %#v", attempt+1, replay)
		}
	}
	var rollsAfter, receiptsAfter int
	if err := application.queryRow(`SELECT COUNT(*) FROM salon WHERE machin_salon='5'`).Scan(&rollsAfter); err != nil {
		t.Fatal(err)
	}
	if err := application.queryRow(`SELECT COUNT(*) FROM offline_sync_receipts WHERE client_uuid=?`, clientUUID).Scan(&receiptsAfter); err != nil {
		t.Fatal(err)
	}
	if rollsAfter != rolls || receiptsAfter != receipts {
		t.Fatalf("replays duplicated records: rolls %d->%d receipts %d->%d", rolls, rollsAfter, receipts, receiptsAfter)
	}
	if after := lockedWeftFor(t, application, deviceID, "W1"); math.Abs(after-locked) > salonWeftEpsilon {
		t.Fatalf("replays changed weft reservation %.3f->%.3f", locked, after)
	}
}

func TestOfflineWeftReservationsRespectOtherDevicesAndRefresh(t *testing.T) {
	application, cookie := newOfflineWeftTestApp(t)
	const deviceA = "device-aaaa-0003"
	const deviceB = "device-bbbb-0004"

	bootstrapWeftSnapshot(t, application, cookie, deviceA)
	if locked := lockedWeftFor(t, application, deviceA, "W1"); math.Abs(locked-20) > salonWeftEpsilon {
		t.Fatalf("device A lock = %.3f, want 20", locked)
	}

	// Device B sees no available weft while device A owns the whole balance.
	snapshotB := bootstrapWeftSnapshot(t, application, cookie, deviceB)
	chelleB, found := snapshotChelleFor(snapshotB, "5", 21)
	if !found || chelleB.WeftBalance != 0 || len(chelleB.PodOptions) != 1 || chelleB.PodOptions[0].Available != 0 || chelleB.PodOptions[0].Selectable {
		t.Fatalf("device B should see zero available weft: %#v", chelleB)
	}
	if count := countWeftReservations(t, application, deviceB); count != 0 {
		t.Fatalf("device B should not create a zero reservation: %d", count)
	}
	leaseB, startB := issueWeftLease(t, application, cookie, deviceB, 3)
	denied := syncOfflineRoll(t, application, cookie, deviceB, "record-b001-aaaa", leaseB, startB, 2)
	if denied.Status != "rejected" || denied.ErrorCode != "STOCK_INSUFFICIENT" {
		t.Fatalf("device B consumed another device's reservation: %#v", denied)
	}

	// Refreshing device A replaces its hold instead of doubling it.
	bootstrapWeftSnapshot(t, application, cookie, deviceA)
	if count := countWeftReservations(t, application, deviceA); count != 1 {
		t.Fatalf("refresh duplicated device A reservations: %d", count)
	}
	if locked := lockedWeftFor(t, application, deviceA, "W1"); math.Abs(locked-20) > salonWeftEpsilon {
		t.Fatalf("refresh changed device A lock to %.3f", locked)
	}

	// New hall weft unblocks online use and device B's reservation.
	requireStatus(t, postOnlineWeft(application, 10, "vorud"), http.StatusOK)
	snapshotB = bootstrapWeftSnapshot(t, application, cookie, deviceB)
	chelleB, found = snapshotChelleFor(snapshotB, "5", 21)
	if !found || math.Abs(chelleB.WeftBalance-10) > salonWeftEpsilon {
		t.Fatalf("device B reservation should be 10 kg: %#v", chelleB)
	}

	leaseA, startA := issueWeftLease(t, application, cookie, deviceA, 3)
	firstA := syncOfflineRoll(t, application, cookie, deviceA, "record-a001-aaaa", leaseA, startA, 16)
	if firstA.Status != "synced" {
		t.Fatalf("device A roll failed: %#v", firstA)
	}
	firstB := syncOfflineRoll(t, application, cookie, deviceB, "record-b002-bbbb", leaseB, startB, 12)
	if firstB.Status != "synced" {
		t.Fatalf("device B roll failed: %#v", firstB)
	}
	if locked := lockedWeftFor(t, application, deviceA, "W1"); math.Abs(locked-12) > salonWeftEpsilon {
		t.Fatalf("device A lock = %.3f, want 12", locked)
	}
	if locked := lockedWeftFor(t, application, deviceB, "W1"); math.Abs(locked-4) > salonWeftEpsilon {
		t.Fatalf("device B lock = %.3f, want 4", locked)
	}
}

func TestOnlineWeftMutationsRespectOfflineReservation(t *testing.T) {
	application, cookie := newOfflineWeftTestApp(t)
	const deviceID = "device-aaaa-0005"
	bootstrapWeftSnapshot(t, application, cookie, deviceID)

	// Adding hall weft is always allowed; reducing it is not.
	requireStatus(t, postOnlineWeft(application, 5, "vorud"), http.StatusOK)

	requireErrorContains(t, postOnlineWeft(application, 6, "khoroj"), http.StatusConflict, "رزروشده")

	deleted := httptest.NewRecorder()
	application.nakhSalonByID(deleted, httptest.NewRequest(http.MethodDelete, "/api/nakh-salon/1", nil))
	requireErrorContains(t, deleted, http.StatusConflict, "رزروشده")

	// The original 20 kg remains intact; the +5 kg addition is still available.
	items, payload := readOnlinePodOptions(t, application)
	if payload["weft_locked"] != float64(20) || payload["weft_unreserved"] != float64(5) || len(items) != 1 || items[0]["available"] != float64(5) {
		t.Fatalf("denied online adjustments changed the ledger: %#v %#v", items, payload)
	}

	// Production waste can only consume the unreserved 5 kg.
	waste := func(weight float64) *httptest.ResponseRecorder {
		return reservationCall(t, application.productionWaste, cookie, http.MethodPost, "/api/production-waste", map[string]any{
			"machine": "5", "shom_chelle": "201", "chelle_id": 21,
			"waste_type": "pod", "weight": weight, "reason": "تست",
		})
	}
	requireErrorContains(t, waste(6), http.StatusConflict, "ورود نخ سالن")
	requireStatus(t, waste(5), http.StatusOK)
	if locked := lockedWeftFor(t, application, deviceID, "W1"); math.Abs(locked-20) > salonWeftEpsilon {
		t.Fatalf("online waste changed the offline lock: %.3f", locked)
	}

	// Carryover only moves truly unreserved weft; nothing is left to move.
	info := httptest.NewRecorder()
	application.podCarryoverInfo(info, "5", "201")
	requireStatus(t, info, http.StatusOK)
	var infoPayload struct {
		LeftoverPod float64 `json:"leftover_pod"`
	}
	if err := json.Unmarshal(info.Body.Bytes(), &infoPayload); err != nil || infoPayload.LeftoverPod != 0 {
		t.Fatalf("carryover info leaked reserved weft: %s (%v)", info.Body.String(), err)
	}

	if _, err := application.exec(`INSERT INTO chelle(id_chelle,tarikh_chelle,shom_chelle,w_chelle,hambaft_chelle,machin_chelle)
		VALUES (22,'1405/09/28','202',300,'تار۲','5')`); err != nil {
		t.Fatal(err)
	}
	carry := reservationCall(t, application.podCarryover, nil, http.MethodPost, "/api/salon/pod-carryover", map[string]any{
		"machine": "5", "old_chelle": "201", "new_chelle": "202", "action": "assign_new",
	})
	requireStatus(t, carry, http.StatusOK)
	var carryPayload struct {
		LeftoverPod float64 `json:"leftover_pod"`
	}
	if err := json.Unmarshal(carry.Body.Bytes(), &carryPayload); err != nil || carryPayload.LeftoverPod != 0 {
		t.Fatalf("carryover moved reserved weft: %s (%v)", carry.Body.String(), err)
	}
}

func TestMachineFormulaCannotConsumeOfflineReservation(t *testing.T) {
	application, cookie := newOfflineWeftTestApp(t)
	// Existing roll uses 10 kg of the 20 kg allocated weft, leaving 10 kg.
	if _, err := application.exec(`INSERT INTO salon(id_salon,metr_salon,w_salon,machin_salon,tarikh_salon,shom_chelle_salon,
		chelle_id_salon,ham_pod_salon,tar_percent_salon,pod_percent_salon,kala_salon,ham_chelle_salon)
		VALUES (1,100,20,'5','1405/09/26','201',21,'W1',50,50,'پارچه','تار')`); err != nil {
		t.Fatal(err)
	}
	const deviceID = "device-aaaa-0006"
	snapshot := bootstrapWeftSnapshot(t, application, cookie, deviceID)
	chelle, found := snapshotChelleFor(snapshot, "5", 21)
	if !found || math.Abs(chelle.WeftBalance-10) > salonWeftEpsilon {
		t.Fatalf("bootstrap should reserve the remaining 10 kg: %#v", chelle)
	}

	// Raising the weft percentage would consume 12 kg overall and eat into the
	// 10 kg reserved for offline rolls.
	code, payload := postMachineFormula(t, application, `{"machine":"5","tar_percent":40,"pod_percent":60,"apply_existing":"matching"}`)
	if code != http.StatusConflict || !strings.Contains(payload["error"].(string), "ورود نخ سالن") {
		t.Fatalf("formula reapply was not blocked by the offline reservation: %d %v", code, payload)
	}
	var pod float64
	if err := application.queryRow(`SELECT pod_percent_salon FROM salon WHERE id_salon=1`).Scan(&pod); err != nil || pod != 50 {
		t.Fatalf("rejected formula changed the existing roll: %v (%v)", pod, err)
	}
	if locked := lockedWeftFor(t, application, deviceID, "W1"); math.Abs(locked-10) > salonWeftEpsilon {
		t.Fatalf("rejected formula changed the offline lock: %.3f", locked)
	}
}
