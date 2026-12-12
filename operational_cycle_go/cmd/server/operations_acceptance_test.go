package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type operationalFixture struct {
	app      *app
	ownerID  int64
	yarnAID  int64
	yarnBID  int64
	warperID int64
	beamID   int64
	tierID   int64
	kalaID   int64
}

func newOperationalFixture(t *testing.T) operationalFixture {
	t.Helper()
	dsn := fmt.Sprintf("file:operations-acceptance-%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	a := &app{db: db, dialect: "sqlite", dbLabel: "test", sessions: map[string]sessionInfo{}}
	if err := a.migrate(); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`INSERT INTO mosh_name(name_mosh) VALUES('مالک الف')`,
		`INSERT INTO nakh_name(name_nakh_name) VALUES('نخ A'),('نخ B')`,
		`INSERT INTO chellepich(name_chellepich) VALUES('چله‌پیچ الف')`,
		`INSERT INTO kod_navard(kod_kod_navard) VALUES('نورد-۱'),('نورد-۲')`,
		`INSERT INTO gerezan(name_gerezan) VALUES('گره‌زن الف')`,
		`INSERT INTO kala_name(name_kala_name) VALUES('پارچه تست')`,
	} {
		if _, err := a.exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	var f operationalFixture
	f.app = a
	queries := []struct {
		target *int64
		query  string
	}{
		{&f.ownerID, `SELECT id_mosh_name FROM mosh_name WHERE name_mosh='مالک الف'`},
		{&f.yarnAID, `SELECT id_nakh_name FROM nakh_name WHERE name_nakh_name='نخ A'`},
		{&f.yarnBID, `SELECT id_nakh_name FROM nakh_name WHERE name_nakh_name='نخ B'`},
		{&f.warperID, `SELECT id_chellepich FROM chellepich WHERE name_chellepich='چله‌پیچ الف'`},
		{&f.beamID, `SELECT id_kod_navard FROM kod_navard WHERE kod_kod_navard='نورد-۱'`},
		{&f.tierID, `SELECT id_gerezan FROM gerezan WHERE name_gerezan='گره‌زن الف'`},
		{&f.kalaID, `SELECT id_kala_name FROM kala_name WHERE name_kala_name='پارچه تست'`},
	}
	for _, item := range queries {
		if err := a.queryRow(item.query).Scan(item.target); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func callOperationalJSON(t *testing.T, handler http.HandlerFunc, method, path string, payload any) *httptest.ResponseRecorder {
	t.Helper()
	body := bytes.NewBuffer(nil)
	if payload != nil {
		if err := json.NewEncoder(body).Encode(payload); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler(rec, req)
	return rec
}

func requireStatus(t *testing.T, response *httptest.ResponseRecorder, want int) {
	t.Helper()
	if response.Code != want {
		t.Fatalf("unexpected status: got %d want %d: %s", response.Code, want, response.Body.String())
	}
}

func seedYarnInbound(t *testing.T, f operationalFixture, yarnID int64, weight float64) {
	t.Helper()
	response := callOperationalJSON(t, f.app.nakhVor, http.MethodPost, "/api/nakh-vor", map[string]any{
		"hambaft": "HB-1", "weight": weight, "mosh_id": f.ownerID, "nakh_id": yarnID,
	})
	requireStatus(t, response, http.StatusOK)
}

func seedWarperExit(t *testing.T, f operationalFixture, yarn string, weight float64) {
	t.Helper()
	response := callOperationalJSON(t, f.app.nakhKhor, http.MethodPost, "/api/nakh-khor", map[string]any{
		"hambaft": "HB-1", "weight": weight, "mosh_name": "چله‌پیچ الف",
		"owner_mosh": "مالک الف", "nakh_name": yarn, "destination_type": "warper",
	})
	requireStatus(t, response, http.StatusOK)
}

func seedChelle(t *testing.T, f operationalFixture, number string, weight float64, beamID int64) int64 {
	t.Helper()
	seedBeamExit(t, f.app, beamID, f.warperID, "ارسال برای چله‌پیچی")
	response := callOperationalJSON(t, f.app.chelle, http.MethodPost, "/api/chelle", map[string]any{
		"shom_chelle": number, "nakh_id": f.yarnAID, "weight": weight,
		"pich_id": f.warperID, "mosh_id": f.ownerID, "hambaft": "HB-1", "kod_navard_id": beamID,
	})
	requireStatus(t, response, http.StatusOK)
	var id int64
	if err := f.app.queryRow(`SELECT id_chelle FROM chelle WHERE shom_chelle=? ORDER BY id_chelle DESC LIMIT 1`, number).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func seedBeamExit(t *testing.T, application *app, beamID, warperID int64, description string) int64 {
	t.Helper()
	response := callOperationalJSON(t, application.emptyBeamOut, http.MethodPost, "/api/empty-beam-out", map[string]any{
		"beam_id": beamID, "warper_id": warperID, "description": description,
	})
	requireStatus(t, response, http.StatusOK)
	var exitID int64
	if err := application.queryRow(`SELECT MAX(id_empty_beam_out) FROM empty_beam_out`).Scan(&exitID); err != nil {
		t.Fatal(err)
	}
	return exitID
}

func assignChelle(t *testing.T, f operationalFixture, chelleID int64, machine string) {
	t.Helper()
	response := callOperationalJSON(t, f.app.gere, http.MethodPost, "/api/gere", map[string]any{
		"gerezan_id": f.tierID, "chelle_id": chelleID, "machine": machine,
	})
	requireStatus(t, response, http.StatusOK)
}

func TestAcceptanceYarnInventoryUsesOwnerHambaftAndYarnType(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 40)
	seedYarnInbound(t, f, f.yarnBID, 60)
	inventory := f.app.yarnInventory()
	balances := map[string]float64{}
	for _, item := range inventory {
		if owner, _ := item["mosh"].(string); owner == "مالک الف" {
			balances[fmt.Sprint(item["yarn"])] = item["inventory"].(float64)
		}
	}
	if balances["نخ A"] != 40 || balances["نخ B"] != 60 {
		t.Fatalf("yarn types were mixed: %#v", balances)
	}
}

func TestAcceptanceYarnExitCannotExceedExactInventory(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 100)
	payload := map[string]any{"hambaft": "HB-1", "mosh_name": "مصرف دیگر", "owner_mosh": "مالک الف", "nakh_name": "نخ A", "destination_type": "other"}
	payload["weight"] = 101
	requireStatus(t, callOperationalJSON(t, f.app.nakhKhor, http.MethodPost, "/api/nakh-khor", payload), http.StatusBadRequest)
	payload["weight"] = 30
	requireStatus(t, callOperationalJSON(t, f.app.nakhKhor, http.MethodPost, "/api/nakh-khor", payload), http.StatusOK)
	if balance := f.app.warehouseYarnBalance("مالک الف", "HB-1", "نخ A", 0, 0); balance != 70 {
		t.Fatalf("unexpected balance: %.3f", balance)
	}
	payload["destination_type"] = "invalid"
	requireStatus(t, callOperationalJSON(t, f.app.nakhKhor, http.MethodPost, "/api/nakh-khor", payload), http.StatusBadRequest)
}

func TestAcceptanceWarperYarnAmountsAreScopedToOwner(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 40)

	if _, err := f.app.exec(`INSERT INTO mosh_name(name_mosh) VALUES('مالک ب')`); err != nil {
		t.Fatal(err)
	}
	var ownerBID int64
	if err := f.app.queryRow(`SELECT id_mosh_name FROM mosh_name WHERE name_mosh='مالک ب'`).Scan(&ownerBID); err != nil {
		t.Fatal(err)
	}
	if response := callOperationalJSON(t, f.app.nakhVor, http.MethodPost, "/api/nakh-vor", map[string]any{
		"hambaft": "HB-1", "weight": 60, "mosh_id": ownerBID, "nakh_id": f.yarnAID,
	}); response.Code != http.StatusOK {
		t.Fatalf("owner B inbound failed: %d %s", response.Code, response.Body.String())
	}

	seedWarperExit(t, f, "نخ A", 40)
	if response := callOperationalJSON(t, f.app.nakhKhor, http.MethodPost, "/api/nakh-khor", map[string]any{
		"hambaft": "HB-1", "weight": 60, "mosh_name": "چله‌پیچ الف",
		"owner_mosh": "مالک ب", "nakh_name": "نخ A", "destination_type": "warper",
	}); response.Code != http.StatusOK {
		t.Fatalf("owner B warper dispatch failed: %d %s", response.Code, response.Body.String())
	}

	tx, err := f.app.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	sentA, returnedA, err := f.app.warperYarnAmountsTx(tx, "چله‌پیچ الف", "مالک الف", "HB-1", "نخ A", 0)
	if err != nil {
		t.Fatal(err)
	}
	sentB, returnedB, err := f.app.warperYarnAmountsTx(tx, "چله‌پیچ الف", "مالک ب", "HB-1", "نخ A", 0)
	if err != nil {
		t.Fatal(err)
	}
	if sentA != 40 || sentB != 60 {
		t.Fatalf("warper dispatches were mixed across owners: owner A=%.3f owner B=%.3f; want 40 and 60", sentA, sentB)
	}
	if returnedA != 0 || returnedB != 0 {
		t.Fatalf("unexpected returned weights: owner A=%.3f owner B=%.3f", returnedA, returnedB)
	}
}

func TestAcceptanceOtherDestinationDoesNotIncreaseWarperBalance(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 100)
	payload := map[string]any{"hambaft": "HB-1", "weight": 20, "mosh_name": "چله‌پیچ الف", "owner_mosh": "مالک الف", "nakh_name": "نخ A", "destination_type": "other"}
	requireStatus(t, callOperationalJSON(t, f.app.nakhKhor, http.MethodPost, "/api/nakh-khor", payload), http.StatusOK)
	for _, row := range f.app.warperYarnBalances() {
		if row["warper"] == "چله‌پیچ الف" && row["sent_weight"].(float64) != 0 {
			t.Fatalf("non-warper yarn exit leaked into warper balance: %#v", row)
		}
	}
}

func TestAcceptanceSalonYarnRequiresActiveChelleOnSameMachineAndLimitsReturns(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 100)
	requireStatus(t, callOperationalJSON(t, f.app.nakhVor, http.MethodPost, "/api/nakh-vor", map[string]any{
		"hambaft": "HB-POD", "weight": 80, "mosh_id": f.ownerID, "nakh_id": f.yarnAID,
	}), http.StatusOK)
	seedWarperExit(t, f, "نخ A", 60)
	chelleID := seedChelle(t, f, "CH-1", 50, f.beamID)
	assignChelle(t, f, chelleID, "M-1")
	payload := map[string]any{"machine": "M-2", "ham_nakh": "HB-1", "weight": 40, "chelle_id": chelleID, "mosh_name": "مالک الف", "nakh_name": "نخ A", "vor_khor": "vorud"}
	requireStatus(t, callOperationalJSON(t, f.app.nakhSalon, http.MethodPost, "/api/nakh-salon", payload), http.StatusConflict)
	payload["machine"] = "M-1"
	payload["ham_nakh"] = "HB-POD"
	payload["mosh_name"] = "مالک نامعتبر"
	requireStatus(t, callOperationalJSON(t, f.app.nakhSalon, http.MethodPost, "/api/nakh-salon", payload), http.StatusConflict)
	payload["allow_owner_mismatch"] = true
	requireStatus(t, callOperationalJSON(t, f.app.nakhSalon, http.MethodPost, "/api/nakh-salon", payload), http.StatusBadRequest)
	delete(payload, "allow_owner_mismatch")
	payload["mosh_name"] = "مالک الف"
	payload["nakh_name"] = "نخ نامعتبر"
	requireStatus(t, callOperationalJSON(t, f.app.nakhSalon, http.MethodPost, "/api/nakh-salon", payload), http.StatusBadRequest)
	payload["nakh_name"] = "نخ A"
	requireStatus(t, callOperationalJSON(t, f.app.nakhSalon, http.MethodPost, "/api/nakh-salon", payload), http.StatusOK)
	var savedHambaft string
	if err := f.app.queryRow(`SELECT ham_nakh_salon FROM nakh_salon ORDER BY id_nakh_salon DESC LIMIT 1`).Scan(&savedHambaft); err != nil {
		t.Fatal(err)
	}
	if savedHambaft != "HB-POD" {
		t.Fatalf("weft hambaft was overwritten by the warp hambaft: %q", savedHambaft)
	}
	optionsResponse := httptest.NewRecorder()
	f.app.salonPodOptions(optionsResponse, "M-1", chelleID)
	requireStatus(t, optionsResponse, http.StatusOK)
	if !bytes.Contains(optionsResponse.Body.Bytes(), []byte(`"hambaft":"HB-POD"`)) {
		t.Fatalf("production pod options are not scoped to the selected chelle: %s", optionsResponse.Body.String())
	}
	payload["weight"] = 41
	payload["vor_khor"] = "khoroj"
	requireStatus(t, callOperationalJSON(t, f.app.nakhSalon, http.MethodPost, "/api/nakh-salon", payload), http.StatusBadRequest)
}

func TestAcceptanceFormulaMustEqualOneHundred(t *testing.T) {
	f := newOperationalFixture(t)
	requireStatus(t, callOperationalJSON(t, f.app.formulas, http.MethodPost, "/api/formulas", map[string]any{"machine": "M-1", "tar_percent": 70, "pod_percent": 40}), http.StatusBadRequest)
	requireStatus(t, callOperationalJSON(t, f.app.formulas, http.MethodPost, "/api/formulas", map[string]any{"machine": "M-1", "tar_percent": 60, "pod_percent": 40}), http.StatusOK)
}

func TestAcceptanceOnlyLatestChelleRemainsActiveOnMachine(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 200)
	seedWarperExit(t, f, "نخ A", 160)
	first := seedChelle(t, f, "CH-1", 70, f.beamID)
	second := seedChelle(t, f, "CH-2", 70, f.beamID)
	assignChelle(t, f, first, "M-1")
	assignChelle(t, f, second, "M-1")
	var latestLinkID int64
	if err := f.app.queryRow(`SELECT id_gere FROM gere WHERE chelle_id_gere=? ORDER BY id_gere DESC LIMIT 1`, second).Scan(&latestLinkID); err != nil {
		t.Fatal(err)
	}
	var firstMachine, secondMachine string
	_ = f.app.queryRow(`SELECT COALESCE(machin_chelle,'') FROM chelle WHERE id_chelle=?`, first).Scan(&firstMachine)
	_ = f.app.queryRow(`SELECT COALESCE(machin_chelle,'') FROM chelle WHERE id_chelle=?`, second).Scan(&secondMachine)
	if firstMachine != "" || secondMachine != "M-1" {
		t.Fatalf("active chelle invariant failed: first=%q second=%q", firstMachine, secondMachine)
	}
	requireStatus(t, callOperationalJSON(t, f.app.gereByID, http.MethodDelete, fmt.Sprintf("/api/gere/%d", latestLinkID), nil), http.StatusOK)
	_ = f.app.queryRow(`SELECT COALESCE(machin_chelle,'') FROM chelle WHERE id_chelle=?`, first).Scan(&firstMachine)
	_ = f.app.queryRow(`SELECT COALESCE(machin_chelle,'') FROM chelle WHERE id_chelle=?`, second).Scan(&secondMachine)
	if firstMachine != "M-1" || secondMachine != "" {
		t.Fatalf("previous chelle was not restored after deleting latest link: first=%q second=%q", firstMachine, secondMachine)
	}
}

func TestAcceptanceProductionEditDeleteRebuildsConsumptionAndUsesSession(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 200)
	seedWarperExit(t, f, "نخ A", 100)
	chelleID := seedChelle(t, f, "CH-1", 80, f.beamID)
	assignChelle(t, f, chelleID, "M-1")
	requireStatus(t, callOperationalJSON(t, f.app.nakhSalon, http.MethodPost, "/api/nakh-salon", map[string]any{
		"machine": "M-1", "ham_nakh": "HB-1", "weight": 20, "chelle_id": chelleID,
		"mosh_name": "مالک الف", "nakh_name": "نخ A", "vor_khor": "vorud",
	}), http.StatusOK)
	requireStatus(t, callOperationalJSON(t, f.app.formulas, http.MethodPost, "/api/formulas", map[string]any{"machine": "M-1", "tar_percent": 60, "pod_percent": 40}), http.StatusOK)

	sessionResponse := httptest.NewRecorder()
	if err := f.app.createSession(sessionResponse, httptest.NewRequest(http.MethodPost, "/api/login", nil), sessionInfo{UserID: 9, Username: "operator-real", Role: "manager"}); err != nil {
		t.Fatal(err)
	}
	cookie := sessionResponse.Result().Cookies()[0]
	postProduction := func(id int64, weight float64) *httptest.ResponseRecorder {
		payload := map[string]any{
			"id": id, "metr": 50, "weight": weight, "machine": "M-1", "kala_id": f.kalaID,
			"ham_pod": "HB-1", "ham_chelle": "HB-1", "shom_chelle": "CH-1", "chelle_id": chelleID,
			"tar_percent": 60, "pod_percent": 40, "formula_confirmed": true, "user": "spoofed",
		}
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/api/salon", bytes.NewReader(body))
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		f.app.salon(rec, req)
		return rec
	}
	created := postProduction(0, 20)
	requireStatus(t, created, http.StatusOK)
	var payload struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &payload); err != nil || payload.ID == 0 {
		t.Fatalf("production id missing: %v %s", err, created.Body.String())
	}
	requireStatus(t, postProduction(payload.ID, 10), http.StatusOK)
	var total, tar, pod float64
	if err := f.app.queryRow(`SELECT total_weight,tar_used,pod_used FROM machine_consumption WHERE machine='M-1' AND shom_chelle='CH-1'`).Scan(&total, &tar, &pod); err != nil {
		t.Fatal(err)
	}
	if total != 10 || tar != 6 || pod != 4 {
		t.Fatalf("consumption was incremented instead of rebuilt: total=%v tar=%v pod=%v", total, tar, pod)
	}
	var savedUser string
	_ = f.app.queryRow(`SELECT user_salon FROM salon WHERE id_salon=?`, payload.ID).Scan(&savedUser)
	if savedUser != "operator-real" {
		t.Fatalf("production user was not taken from session: %q", savedUser)
	}
	var savedChelleID int64
	if err := f.app.queryRow(`SELECT COALESCE(chelle_id_salon,0) FROM salon WHERE id_salon=?`, payload.ID).Scan(&savedChelleID); err != nil || savedChelleID != chelleID {
		t.Fatalf("production did not retain the internal chelle id: id=%d err=%v", savedChelleID, err)
	}
	rollCode := fmt.Sprint(payload.ID)
	if _, err := f.app.exec(`INSERT INTO f_khor(taghe_cod_f_khor,shom_f_khor) VALUES(?,?)`, rollCode, "INV-TEST"); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, callOperationalJSON(t, f.app.salonByPath, http.MethodDelete, fmt.Sprintf("/api/salon/%d", payload.ID), nil), http.StatusConflict)
	var retained int
	if err := f.app.queryRow(`SELECT COUNT(*) FROM salon WHERE id_salon=?`, payload.ID).Scan(&retained); err != nil || retained != 1 {
		t.Fatalf("invoiced roll was removed: count=%d err=%v", retained, err)
	}
	if _, err := f.app.exec(`DELETE FROM f_khor WHERE taghe_cod_f_khor=?`, rollCode); err != nil {
		t.Fatal(err)
	}
	if _, err := f.app.exec(`INSERT INTO loading_session_items(session_id,taghe_code,confirmed_by,confirmed_at) VALUES('session-test',?,9,'2026-12-12T10:00:00Z')`, rollCode); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, callOperationalJSON(t, f.app.salonByPath, http.MethodDelete, fmt.Sprintf("/api/salon/%d", payload.ID), nil), http.StatusConflict)
	if _, err := f.app.exec(`DELETE FROM loading_session_items WHERE taghe_code=?`, rollCode); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, callOperationalJSON(t, f.app.salonByPath, http.MethodDelete, "/api/salon/not-a-number", nil), http.StatusBadRequest)
	requireStatus(t, callOperationalJSON(t, f.app.salonByPath, http.MethodDelete, "/api/salon/999999", nil), http.StatusNotFound)
	requireStatus(t, callOperationalJSON(t, f.app.salonByPath, http.MethodDelete, fmt.Sprintf("/api/salon/%d", payload.ID), nil), http.StatusOK)
	_ = f.app.queryRow(`SELECT total_weight FROM machine_consumption WHERE machine='M-1' AND shom_chelle='CH-1'`).Scan(&total)
	if total != 0 {
		t.Fatalf("consumption was not rebuilt after delete: %v", total)
	}
}

func TestAcceptanceWasteIsSeparateFromMaterialRemaining(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 200)
	seedWarperExit(t, f, "نخ A", 100)
	chelleID := seedChelle(t, f, "CH-1", 80, f.beamID)
	assignChelle(t, f, chelleID, "M-1")
	response := callOperationalJSON(t, f.app.productionWaste, http.MethodPost, "/api/production-waste", map[string]any{
		"machine": "M-1", "chelle_id": chelleID, "shom_chelle": "CH-1", "waste_type": "tar", "weight": 2, "reason": "پارگی تار", "corrective_action": "تنظیم کشش",
	})
	requireStatus(t, response, http.StatusOK)
	var savedChelleID int64
	var correctiveAction string
	if err := f.app.queryRow(`SELECT COALESCE(chelle_id_waste,0),COALESCE(corrective_action,'') FROM production_waste ORDER BY id_waste DESC LIMIT 1`).Scan(&savedChelleID, &correctiveAction); err != nil || savedChelleID != chelleID || correctiveAction != "تنظیم کشش" {
		t.Fatalf("waste ledger lost chelle identity or corrective action: id=%d action=%q err=%v", savedChelleID, correctiveAction, err)
	}
	status, err := f.app.activeMachineStatus()
	if err != nil || len(status) != 1 {
		t.Fatalf("machine status failed: %v %#v", err, status)
	}
	if status[0]["actual_waste"].(float64) != 2 || status[0]["remaining"].(float64) == 2 {
		t.Fatalf("waste and remaining were mixed: %#v", status[0])
	}
}

func TestAcceptanceChelleCannotExceedSentYarnOrDuplicateNumber(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 100)
	seedWarperExit(t, f, "نخ A", 30)
	tooHeavy := callOperationalJSON(t, f.app.chelle, http.MethodPost, "/api/chelle", map[string]any{
		"shom_chelle": "CH-X", "nakh_id": f.yarnAID, "weight": 31,
		"pich_id": f.warperID, "mosh_id": f.ownerID, "hambaft": "HB-1", "kod_navard_id": f.beamID,
	})
	requireStatus(t, tooHeavy, http.StatusBadRequest)
	seedChelle(t, f, "CH-1", 20, f.beamID)
	duplicate := callOperationalJSON(t, f.app.chelle, http.MethodPost, "/api/chelle", map[string]any{
		"shom_chelle": "CH-1", "nakh_id": f.yarnAID, "weight": 5,
		"pich_id": f.warperID, "mosh_id": f.ownerID, "hambaft": "HB-1", "kod_navard_id": f.beamID,
	})
	requireStatus(t, duplicate, http.StatusBadRequest)
}

func TestAcceptanceReportsRespondAndUnauthorizedRequestsAreRejected(t *testing.T) {
	f := newOperationalFixture(t)
	response := callOperationalJSON(t, f.app.managementReport, http.MethodGet, "/api/management-report", nil)
	requireStatus(t, response, http.StatusOK)
	var report map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"today", "month", "yarn_inventory", "warper_balances", "machines", "waste", "notifications", "data_quality", "out_invoices"} {
		if _, ok := report[key]; !ok {
			t.Fatalf("management report is missing %q", key)
		}
	}
	mux := http.NewServeMux()
	f.app.routes(mux)
	unauthorized := httptest.NewRecorder()
	mux.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodGet, "/api/management-report", nil))
	requireStatus(t, unauthorized, http.StatusUnauthorized)
}


func TestAcceptanceNakhSalonUsesCurrentLockedWarehouseBalance(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 100)
	seedWarperExit(t, f, "نخ A", 60)
	chelleID := seedChelle(t, f, "CH-LOCK", 40, f.beamID)
	assignChelle(t, f, chelleID, "M-1")

	post := func(weight float64, status int) {
		t.Helper()
		response := callOperationalJSON(t, f.app.nakhSalon, http.MethodPost, "/api/nakh-salon", map[string]any{
			"machine": "M-1", "ham_nakh": "HB-1", "weight": weight, "chelle_id": chelleID,
			"mosh_name": "مالک الف", "nakh_name": "نخ A", "vor_khor": "vorud",
		})
		requireStatus(t, response, status)
	}
	post(30, http.StatusOK)
	post(20, http.StatusBadRequest)

	balance := f.app.warehouseYarnBalance("مالک الف", "HB-1", "نخ A", 0, 0)
	if balance < 9.999 || balance > 10.001 {
		t.Fatalf("warehouse balance did not reflect the committed hall allocation: %.3f", balance)
	}
}

func TestAcceptanceYarnReceiptCannotBeEditedBelowAlreadyAllocatedStock(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 100)
	seedWarperExit(t, f, "نخ A", 60)
	var receiptID int64
	if err := f.app.queryRow(`SELECT MAX(id_nakh_vor) FROM nakh_vor`).Scan(&receiptID); err != nil {
		t.Fatal(err)
	}
	response := callOperationalJSON(t, f.app.nakhVor, http.MethodPost, "/api/nakh-vor", map[string]any{
		"id": receiptID, "hambaft": "HB-1", "weight": 50, "mosh_id": f.ownerID, "nakh_id": f.yarnAID,
	})
	requireStatus(t, response, http.StatusConflict)
	var retained float64
	if err := f.app.queryRow(`SELECT w_vor_nakh_vor FROM nakh_vor WHERE id_nakh_vor=?`, receiptID).Scan(&retained); err != nil || retained != 100 {
		t.Fatalf("rejected receipt edit changed stock: weight=%.3f err=%v", retained, err)
	}
}

func TestAcceptanceResetCycleIsDisabledAndPreservesOperationalData(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 100)
	if _, err := f.app.exec(`INSERT INTO nakh_salon
		(tarikh_nakh_salon,shom_machin_nakh_salon,ham_nakh_salon,w_nakh_salon,shom_chelle_nakh_salon,mosh_name_nakh_salon,vor_khor_nakh_salon,nakh_name_nakh_salon)
		VALUES ('1405/09/21','M-1','HB-POD',25,'CH-RESET-TEST','مالک الف','vorud','نخ A')`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.app.exec(`INSERT INTO salon
		(id_salon,metr_salon,w_salon,machin_salon,user_salon,tarikh_salon,kala_salon,ham_pod_salon,ham_chelle_salon,shom_chelle_salon)
		VALUES (901,10,5,'M-1','admin','1405/09/21','پارچه تست','HB-POD','HB-TAR','CH-RESET-TEST')`); err != nil {
		t.Fatal(err)
	}

	callAs := func(role string) *httptest.ResponseRecorder {
		t.Helper()
		login := httptest.NewRecorder()
		if err := f.app.createSession(login, httptest.NewRequest(http.MethodPost, "/api/login", nil), sessionInfo{
			UserID: 9, Username: "reset-test", Role: role,
		}); err != nil {
			t.Fatal(err)
		}
		body := bytes.NewBufferString(`{"confirm":"پاک شود"}`)
		request := httptest.NewRequest(http.MethodPost, "/api/reset-cycle", body)
		request.AddCookie(login.Result().Cookies()[0])
		response := httptest.NewRecorder()
		f.app.resetCycle(response, request)
		return response
	}

	assertRetained := func() {
		t.Helper()
		for _, table := range []string{"nakh_vor", "nakh_salon", "salon"} {
			var count int
			if err := f.app.queryRow("SELECT COUNT(*) FROM "+table).Scan(&count); err != nil {
				t.Fatalf("count %s: %v", table, err)
			}
			if count != 1 {
				t.Fatalf("disabled reset changed %s: got %d rows, want 1", table, count)
			}
		}
	}

	requireStatus(t, callAs("manager"), http.StatusForbidden)
	assertRetained()

	// Admin privileges no longer make an incomplete multi-table reset safe.
	requireStatus(t, callAs("admin"), http.StatusGone)
	assertRetained()
}

func TestAcceptanceYarnReceiptDeleteCannotRemoveAlreadyAllocatedQuantity(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 100)
	seedWarperExit(t, f, "نخ A", 60)
	var receiptID int64
	if err := f.app.queryRow(`SELECT MAX(id_nakh_vor) FROM nakh_vor`).Scan(&receiptID); err != nil {
		t.Fatal(err)
	}
	response := callOperationalJSON(t, f.app.nakhVorByID, http.MethodDelete, fmt.Sprintf("/api/nakh-vor/%d", receiptID), nil)
	requireStatus(t, response, http.StatusConflict)
	var count int
	if err := f.app.queryRow(`SELECT COUNT(*) FROM nakh_vor WHERE id_nakh_vor=?`, receiptID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("allocated yarn receipt was deleted: count=%d err=%v", count, err)
	}
}


func TestAcceptanceWarperYarnExitCannotBeRemovedOrReducedAfterChelleReturn(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 100)
	seedWarperExit(t, f, "نخ A", 60)
	chelleID := seedChelle(t, f, "CH-WARPER-LOCK", 50, f.beamID)

	var exitID int64
	if err := f.app.queryRow(`SELECT MAX(id_nakh_khor) FROM nakh_khor`).Scan(&exitID); err != nil {
		t.Fatal(err)
	}
	deleteExit := callOperationalJSON(t, f.app.nakhKhorByID, http.MethodDelete, fmt.Sprintf("/api/nakh-khor/%d", exitID), nil)
	requireStatus(t, deleteExit, http.StatusConflict)

	edit := func(weight float64, destination string, status int) {
		t.Helper()
		response := callOperationalJSON(t, f.app.nakhKhor, http.MethodPost, "/api/nakh-khor", map[string]any{
			"id": exitID, "hambaft": "HB-1", "weight": weight,
			"mosh_name": "چله‌پیچ الف", "owner_mosh": "مالک الف",
			"nakh_name": "نخ A", "destination_type": destination,
		})
		requireStatus(t, response, status)
	}
	edit(40, "warper", http.StatusConflict)
	edit(55, "warper", http.StatusOK)
	edit(55, "other", http.StatusConflict)

	var savedWeight float64
	var savedDestination string
	if err := f.app.queryRow(`SELECT w_vor_nakh_khor,COALESCE(destination_type_nakh_khor,'warper') FROM nakh_khor WHERE id_nakh_khor=?`, exitID).Scan(&savedWeight, &savedDestination); err != nil {
		t.Fatal(err)
	}
	if savedWeight != -55 || savedDestination != "warper" {
		t.Fatalf("rejected yarn exit edits changed the material ledger: weight=%v destination=%q", savedWeight, savedDestination)
	}
	_ = chelleID
}

func TestAcceptanceChelleDeleteRequiresValidUnreferencedRecord(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 100)
	seedWarperExit(t, f, "نخ A", 60)
	chelleID := seedChelle(t, f, "CH-DELETE-GUARD", 30, f.beamID)
	assignChelle(t, f, chelleID, "M-1")

	requireStatus(t, callOperationalJSON(t, f.app.chelleByID, http.MethodDelete, "/api/chelle/not-a-number", nil), http.StatusBadRequest)
	requireStatus(t, callOperationalJSON(t, f.app.chelleByID, http.MethodDelete, "/api/chelle/999999", nil), http.StatusNotFound)
	requireStatus(t, callOperationalJSON(t, f.app.chelleByID, http.MethodDelete, fmt.Sprintf("/api/chelle/%d", chelleID), nil), http.StatusConflict)

	var retained int
	if err := f.app.queryRow(`SELECT COUNT(*) FROM chelle WHERE id_chelle=?`, chelleID).Scan(&retained); err != nil || retained != 1 {
		t.Fatalf("referenced chelle was deleted: count=%d err=%v", retained, err)
	}
}

func TestAcceptanceGereDeleteBlockedWhenChelleHasMaterialHistory(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 100)
	seedWarperExit(t, f, "نخ A", 60)
	chelleID := seedChelle(t, f, "CH-GERE-LOCK", 30, f.beamID)
	assignChelle(t, f, chelleID, "M-1")
	if _, err := f.app.exec(`INSERT INTO nakh_salon (tarikh_nakh_salon,shom_machin_nakh_salon,ham_nakh_salon,w_nakh_salon,shom_chelle_nakh_salon,mosh_name_nakh_salon,vor_khor_nakh_salon,nakh_name_nakh_salon,chelle_id_nakh_salon) VALUES (?,?,?,?,?,?,?,?,?)`,
		"1405/09/21", "M-1", "HB-POD", 10, "CH-GERE-LOCK", "مالک الف", "vorud", "نخ A", chelleID); err != nil {
		t.Fatal(err)
	}
	var gereID int64
	if err := f.app.queryRow(`SELECT MAX(id_gere) FROM gere WHERE chelle_id_gere=?`, chelleID).Scan(&gereID); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, callOperationalJSON(t, f.app.gereByID, http.MethodDelete, fmt.Sprintf("/api/gere/%d", gereID), nil), http.StatusConflict)
	var retained int
	if err := f.app.queryRow(`SELECT COUNT(*) FROM gere WHERE id_gere=?`, gereID).Scan(&retained); err != nil || retained != 1 {
		t.Fatalf("gere assignment was deleted despite material history: count=%d err=%v", retained, err)
	}
	requireStatus(t, callOperationalJSON(t, f.app.gereByID, http.MethodDelete, "/api/gere/not-a-number", nil), http.StatusBadRequest)
	requireStatus(t, callOperationalJSON(t, f.app.gereByID, http.MethodDelete, "/api/gere/999999", nil), http.StatusNotFound)
}

func TestAcceptanceEmptyBeamDeleteBlockedAfterReturnAndRejectsBadIDs(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 100)
	seedWarperExit(t, f, "نخ A", 60)
	seedChelle(t, f, "CH-EMPTY-BEAM-RETURN", 30, f.beamID)
	var exitID int64
	if err := f.app.queryRow(`SELECT MAX(id_empty_beam_out) FROM empty_beam_out`).Scan(&exitID); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, callOperationalJSON(t, f.app.emptyBeamOutByID, http.MethodDelete, "/api/empty-beam-out/not-a-number", nil), http.StatusBadRequest)
	requireStatus(t, callOperationalJSON(t, f.app.emptyBeamOutByID, http.MethodDelete, "/api/empty-beam-out/999999", nil), http.StatusNotFound)
	requireStatus(t, callOperationalJSON(t, f.app.emptyBeamOutByID, http.MethodDelete, fmt.Sprintf("/api/empty-beam-out/%d", exitID), nil), http.StatusConflict)
	var retained int
	if err := f.app.queryRow(`SELECT COUNT(*) FROM empty_beam_out WHERE id_empty_beam_out=?`, exitID).Scan(&retained); err != nil || retained != 1 {
		t.Fatalf("completed empty-beam history was deleted: count=%d err=%v", retained, err)
	}
}

func TestAcceptanceOutgoingInvoiceDeleteIsTransactionalAndNotFoundIsExplicit(t *testing.T) {
	f := newOperationalFixture(t)
	if _, err := f.app.exec(`INSERT INTO f_khor(tarikh_f_khor,shom_f_khor,taghe_cod_f_khor,mosh_f_khor) VALUES('1405/09/21','INV-DELETE-1','123','مشتری الف')`); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, callOperationalJSON(t, f.app.outInvoiceByPath, http.MethodDelete, "/api/out-invoice/INV-DELETE-1", nil), http.StatusOK)
	requireStatus(t, callOperationalJSON(t, f.app.outInvoiceByPath, http.MethodDelete, "/api/out-invoice/INV-DELETE-1", nil), http.StatusNotFound)
	requireStatus(t, callOperationalJSON(t, f.app.outInvoiceByPath, http.MethodDelete, "/api/out-invoice/", nil), http.StatusBadRequest)
}


func TestAcceptanceWasteDeleteUsesStockLockAndExplicitIDs(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 100)
	seedWarperExit(t, f, "نخ A", 60)
	chelleID := seedChelle(t, f, "CH-WASTE-DELETE", 30, f.beamID)
	assignChelle(t, f, chelleID, "M-1")
	if _, err := f.app.exec(`INSERT INTO production_waste(waste_date,machine,shom_chelle,waste_type,weight,reason,chelle_id_waste) VALUES(?,?,?,?,?,?,?)`,
		"1405/09/21", "M-1", "CH-WASTE-DELETE", "tar", 2, "پارگی تار", chelleID); err != nil {
		t.Fatal(err)
	}
	var wasteID int64
	if err := f.app.queryRow(`SELECT MAX(id_waste) FROM production_waste`).Scan(&wasteID); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, callOperationalJSON(t, f.app.productionWasteByID, http.MethodDelete, "/api/production-waste/not-a-number", nil), http.StatusBadRequest)
	requireStatus(t, callOperationalJSON(t, f.app.productionWasteByID, http.MethodDelete, "/api/production-waste/999999", nil), http.StatusNotFound)
	requireStatus(t, callOperationalJSON(t, f.app.productionWasteByID, http.MethodDelete, fmt.Sprintf("/api/production-waste/%d", wasteID), nil), http.StatusOK)
	var retained int
	if err := f.app.queryRow(`SELECT COUNT(*) FROM production_waste WHERE id_waste=?`, wasteID).Scan(&retained); err != nil || retained != 0 {
		t.Fatalf("waste record remains after successful delete: count=%d err=%v", retained, err)
	}
}

func TestAcceptanceFormulaDeleteUsesStockLockAndExplicitIDs(t *testing.T) {
	f := newOperationalFixture(t)
	requireStatus(t, callOperationalJSON(t, f.app.formulas, http.MethodPost, "/api/formulas", map[string]any{
		"machine": "M-1", "tar_percent": 60, "pod_percent": 40,
	}), http.StatusOK)
	var formulaID int64
	if err := f.app.queryRow(`SELECT MAX(id_formul) FROM machine_formul WHERE machine=?`, "M-1").Scan(&formulaID); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, callOperationalJSON(t, f.app.formulaByID, http.MethodDelete, "/api/formulas/not-a-number", nil), http.StatusBadRequest)
	requireStatus(t, callOperationalJSON(t, f.app.formulaByID, http.MethodDelete, "/api/formulas/999999", nil), http.StatusNotFound)
	requireStatus(t, callOperationalJSON(t, f.app.formulaByID, http.MethodDelete, fmt.Sprintf("/api/formulas/%d", formulaID), nil), http.StatusOK)
	var retained int
	if err := f.app.queryRow(`SELECT COUNT(*) FROM machine_formul WHERE id_formul=?`, formulaID).Scan(&retained); err != nil || retained != 0 {
		t.Fatalf("formula remains after successful delete: count=%d err=%v", retained, err)
	}
}


func TestAcceptanceEmptyBeamEditRequiresExistingPendingExit(t *testing.T) {
	pending := newOperationalFixture(t)
	exitID := seedBeamExit(t, pending.app, pending.beamID, pending.warperID, "خروج اولیه")
	requireStatus(t, callOperationalJSON(t, pending.app.emptyBeamOut, http.MethodPost, "/api/empty-beam-out", map[string]any{
		"id": exitID, "beam_id": pending.beamID, "warper_id": pending.warperID, "description": "اصلاح توضیح خروج",
	}), http.StatusOK)
	var description string
	if err := pending.app.queryRow(`SELECT description FROM empty_beam_out WHERE id_empty_beam_out=?`, exitID).Scan(&description); err != nil || description != "اصلاح توضیح خروج" {
		t.Fatalf("pending empty-beam exit was not updated: description=%q err=%v", description, err)
	}
	requireStatus(t, callOperationalJSON(t, pending.app.emptyBeamOut, http.MethodPost, "/api/empty-beam-out", map[string]any{
		"id": 999999, "beam_id": pending.beamID, "warper_id": pending.warperID, "description": "نباید ساخته شود",
	}), http.StatusNotFound)
	requireStatus(t, callOperationalJSON(t, pending.app.emptyBeamOut, http.MethodPost, "/api/empty-beam-out", map[string]any{
		"id": -1, "beam_id": pending.beamID, "warper_id": pending.warperID, "description": "شناسه منفی",
	}), http.StatusBadRequest)

	completed := newOperationalFixture(t)
	seedYarnInbound(t, completed, completed.yarnAID, 100)
	seedWarperExit(t, completed, "نخ A", 60)
	seedChelle(t, completed, "CH-EMPTY-BEAM-EDIT", 30, completed.beamID)
	var completedExitID int64
	if err := completed.app.queryRow(`SELECT MAX(id_empty_beam_out) FROM empty_beam_out`).Scan(&completedExitID); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, callOperationalJSON(t, completed.app.emptyBeamOut, http.MethodPost, "/api/empty-beam-out", map[string]any{
		"id": completedExitID, "beam_id": completed.beamID, "warper_id": completed.warperID, "description": "ویرایش سابقه برگشت‌شده",
	}), http.StatusConflict)
	if err := completed.app.queryRow(`SELECT description FROM empty_beam_out WHERE id_empty_beam_out=?`, completedExitID).Scan(&description); err != nil {
		t.Fatal(err)
	}
	if description != "ارسال برای چله‌پیچی" {
		t.Fatalf("completed empty-beam history was modified: %q", description)
	}
}


func TestAcceptanceChelleEditCannotRenameAfterMachineAssignment(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 100)
	seedWarperExit(t, f, "نخ A", 60)
	chelleID := seedChelle(t, f, "CH-IMMUTABLE", 30, f.beamID)
	assignChelle(t, f, chelleID, "M-1")

	response := callOperationalJSON(t, f.app.chelle, http.MethodPost, "/api/chelle", map[string]any{
		"id": chelleID, "shom_chelle": "CH-RENAMED", "nakh_id": f.yarnAID, "weight": 30,
		"pich_id": f.warperID, "mosh_id": f.ownerID, "hambaft": "HB-1", "kod_navard_id": f.beamID,
	})
	requireStatus(t, response, http.StatusConflict)

	var saved string
	if err := f.app.queryRow(`SELECT shom_chelle FROM chelle WHERE id_chelle=?`, chelleID).Scan(&saved); err != nil || saved != "CH-IMMUTABLE" {
		t.Fatalf("referenced chelle identity was changed: shom=%q err=%v", saved, err)
	}
}

func TestAcceptanceChelleEditRejectsDuplicateNumberInsideTransaction(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 100)
	seedWarperExit(t, f, "نخ A", 60)
	warper, err := f.app.nameByID("chellepich", "id_chellepich", "name_chellepich", f.warperID)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := f.app.nameByID("mosh_name", "id_mosh_name", "name_mosh", f.ownerID)
	if err != nil {
		t.Fatal(err)
	}
	beam, err := f.app.nameByID("kod_navard", "id_kod_navard", "kod_kod_navard", f.beamID)
	if err != nil {
		t.Fatal(err)
	}
	for _, number := range []string{"CH-DUP-A", "CH-DUP-B"} {
		if _, err := f.app.exec(`INSERT INTO chelle(tarikh_chelle,shom_chelle,nakh_chelle,w_chelle,pich_chelle,mosh_chelle,hambaft_chelle,codnavard_chelle,machin_chelle) VALUES(?,?,?,?,?,?,?,?,?)`,
			"1405/09/21", number, "نخ A", 20, warper, owner, "HB-1", beam, ""); err != nil {
			t.Fatal(err)
		}
	}
	var firstID int64
	if err := f.app.queryRow(`SELECT MIN(id_chelle) FROM chelle WHERE shom_chelle='CH-DUP-A'`).Scan(&firstID); err != nil {
		t.Fatal(err)
	}
	response := callOperationalJSON(t, f.app.chelle, http.MethodPost, "/api/chelle", map[string]any{
		"id": firstID, "shom_chelle": "CH-DUP-B", "nakh_id": f.yarnAID, "weight": 20,
		"pich_id": f.warperID, "mosh_id": f.ownerID, "hambaft": "HB-1", "kod_navard_id": f.beamID,
	})
	requireStatus(t, response, http.StatusBadRequest)
	var saved string
	if err := f.app.queryRow(`SELECT shom_chelle FROM chelle WHERE id_chelle=?`, firstID).Scan(&saved); err != nil || saved != "CH-DUP-A" {
		t.Fatalf("rejected duplicate chelle edit changed the row: shom=%q err=%v", saved, err)
	}
}


func TestAcceptanceGereCannotMoveUsedChelleToAnotherMachine(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 100)
	seedWarperExit(t, f, "نخ A", 60)
	chelleID := seedChelle(t, f, "CH-GERE-IMMUTABLE", 30, f.beamID)
	assignChelle(t, f, chelleID, "M-1")

	// A hall-yarn movement makes the current machine/beam assignment part of
	// the operational history; moving the same beam would detach that history.
	requireStatus(t, callOperationalJSON(t, f.app.nakhSalon, http.MethodPost, "/api/nakh-salon", map[string]any{
		"machine": "M-1", "ham_nakh": "HB-1", "weight": 10,
		"chelle_id": chelleID, "mosh_name": "مالک الف", "nakh_name": "نخ A",
		"vor_khor": "vorud",
	}), http.StatusOK)

	var gereID int64
	if err := f.app.queryRow(`SELECT MAX(id_gere) FROM gere WHERE chelle_id_gere=?`, chelleID).Scan(&gereID); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, callOperationalJSON(t, f.app.gere, http.MethodPost, "/api/gere", map[string]any{
		"id": gereID, "gerezan_id": f.tierID, "chelle_id": chelleID, "machine": "M-2",
	}), http.StatusConflict)

	var beamMachine, assignedMachine string
	if err := f.app.queryRow(`SELECT COALESCE(machin_chelle,'') FROM chelle WHERE id_chelle=?`, chelleID).Scan(&beamMachine); err != nil {
		t.Fatal(err)
	}
	if err := f.app.queryRow(`SELECT COALESCE(machin_gere,'') FROM gere WHERE id_gere=?`, gereID).Scan(&assignedMachine); err != nil {
		t.Fatal(err)
	}
	if normalizeStoredMachine(beamMachine) != "M-1" || normalizeStoredMachine(assignedMachine) != "M-1" {
		t.Fatalf("used beam assignment changed after rejected edit: chelle=%q gere=%q", beamMachine, assignedMachine)
	}
	var movements int
	if err := f.app.queryRow(`SELECT COUNT(*) FROM nakh_salon WHERE chelle_id_nakh_salon=?`, chelleID).Scan(&movements); err != nil {
		t.Fatal(err)
	}
	if movements != 1 {
		t.Fatalf("expected the original hall-yarn movement to remain, got %d", movements)
	}
}
