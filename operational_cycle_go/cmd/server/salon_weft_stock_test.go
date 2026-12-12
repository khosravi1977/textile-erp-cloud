package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSalonWeftStockFollowsRollsAndReturns(t *testing.T) {
	application := newBeamFormulaTestApp(t)
	for _, statement := range []string{
		`INSERT INTO kala_name(id_kala_name,name_kala_name) VALUES(1,'Fabric')`,
		`INSERT INTO chelle(id_chelle,shom_chelle,machin_chelle,hambaft_chelle,w_chelle) VALUES (1,'3709','13','warp',100),(2,'3709','','warp',100)`,
		`INSERT INTO nakh_salon(shom_machin_nakh_salon,ham_nakh_salon,w_nakh_salon,shom_chelle_nakh_salon,chelle_id_nakh_salon) VALUES
			('13','OTHER',5,'3709',1),('13.0','T00370',12,'3709',NULL),('13','T00370',-2,'3709',1),('13','EMPTY',5,'3709',1),
			('14','T00370',30,'3709',1),('13','T00370',30,'3709',2)`,
		`INSERT INTO salon(id_salon,w_salon,machin_salon,ham_pod_salon,shom_chelle_salon,chelle_id_salon,pod_percent_salon) VALUES
			(1,10,'13.0','T00370','3709',NULL,60),(2,10,'13','EMPTY','3709',1,50),
			(3,20,'14','T00370','3709',1,60),(4,20,'13','T00370','3709',2,60)`,
	} {
		if _, err := application.exec(statement); err != nil {
			t.Fatal(err)
		}
	}

	readOptions := func() map[string]float64 {
		t.Helper()
		response := httptest.NewRecorder()
		application.salonPodOptions(response, "13", 1)
		var payload struct {
			Items []struct {
				Hambaft string
				Balance float64
			}
		}
		if err := json.Unmarshal(response.Body.Bytes(), &payload); response.Code != http.StatusOK || err != nil {
			t.Fatalf("options returned %d: %s (%v)", response.Code, response.Body.String(), err)
		}
		options := make(map[string]float64, len(payload.Items))
		for _, item := range payload.Items {
			options[item.Hambaft] = item.Balance
		}
		return options
	}
	requireBalance := func(want float64) {
		t.Helper()
		options := readOptions()
		got, found := options["T00370"]
		wantOptions := 1
		if want > 0 {
			wantOptions++
		}
		if found != (want > 0) || math.Abs(got-want) > salonWeftEpsilon || len(options) != wantOptions || options["OTHER"] != 5 {
			t.Fatalf("expected T00370 balance %v alongside OTHER; got %v", want, options)
		}
	}
	requireBalance(4)

	session := httptest.NewRecorder()
	if err := application.createSession(session, httptest.NewRequest(http.MethodPost, "/api/login", nil), sessionInfo{UserID: 7, Username: "operator", Role: "manager"}); err != nil {
		t.Fatal(err)
	}
	post := func(id int64, code string, weight float64, status int) int64 {
		t.Helper()
		body := fmt.Appendf(nil, `{"id":%d,"metr":30,"weight":%g,"machine":"13","kala_id":1,
			"ham_pod":%q,"ham_chelle":"warp","shom_chelle":"3709","chelle_id":1,
			"tar_percent":50,"pod_percent":50,"formula_confirmed":true}`, id, weight, code)
		request := httptest.NewRequest(http.MethodPost, "/api/salon", bytes.NewReader(body))
		request.AddCookie(session.Result().Cookies()[0])
		response := httptest.NewRecorder()
		application.salon(response, request)
		requireStatus(t, response, status)
		var payload struct{ ID int64 }
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		return payload.ID
	}
	post(0, "T00370", 10, http.StatusConflict)
	post(0, "EMPTY", 1, http.StatusConflict)
	post(0, "UNASSIGNED", 1, http.StatusConflict)
	rollID := post(0, "T00370", 8, http.StatusOK)
	if rollID == 0 {
		t.Fatal("created roll ID is missing")
	}
	requireBalance(0)
	post(0, "T00370", 1, http.StatusConflict)
	post(rollID, "EMPTY", 8, http.StatusConflict)
	post(rollID, "T00370", 8, http.StatusOK)
	post(rollID, "T00370", 9, http.StatusConflict)
	post(rollID, "T00370", 6, http.StatusOK)
	requireBalance(1)

	deleted := httptest.NewRecorder()
	application.salonByPath(deleted, httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/salon/%d", rollID), nil))
	requireStatus(t, deleted, http.StatusOK)
	requireBalance(4)
}

func TestSalonRejectsExhaustedWarpBeforeSaving(t *testing.T) {
	application := newBeamFormulaTestApp(t)
	for _, statement := range []string{
		`INSERT INTO kala_name(id_kala_name,name_kala_name) VALUES(1,'Fabric')`,
		`INSERT INTO chelle(id_chelle,shom_chelle,machin_chelle,hambaft_chelle,w_chelle) VALUES (1,'3709','13','warp',10)`,
		`INSERT INTO nakh_salon(shom_machin_nakh_salon,ham_nakh_salon,w_nakh_salon,shom_chelle_nakh_salon,chelle_id_nakh_salon)
			VALUES ('13','WEFT',100,'3709',1)`,
		`INSERT INTO salon(id_salon,w_salon,machin_salon,ham_pod_salon,shom_chelle_salon,chelle_id_salon,tar_percent_salon,pod_percent_salon)
			VALUES (1,10,'12','WEFT','3709',1,50,50)`,
		`INSERT INTO production_waste(machine,shom_chelle,waste_type,weight,chelle_id_waste) VALUES ('13','3709','tar',2,1)`,
	} {
		if _, err := application.exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	session := httptest.NewRecorder()
	if err := application.createSession(session, httptest.NewRequest(http.MethodPost, "/api/login", nil), sessionInfo{UserID: 7, Username: "operator", Role: "manager"}); err != nil {
		t.Fatal(err)
	}
	post := func(id int64, weight float64, status int) {
		t.Helper()
		body := fmt.Appendf(nil, `{"id":%d,"metr":30,"weight":%g,"machine":"13","kala_id":1,
			"ham_pod":"WEFT","ham_chelle":"warp","shom_chelle":"3709","chelle_id":1,
			"tar_percent":50,"pod_percent":50,"formula_confirmed":true}`, id, weight)
		request := httptest.NewRequest(http.MethodPost, "/api/salon", bytes.NewReader(body))
		request.AddCookie(session.Result().Cookies()[0])
		response := httptest.NewRecorder()
		application.salon(response, request)
		requireStatus(t, response, status)
	}
	post(0, 6.1, http.StatusConflict)
	post(0, 6, http.StatusOK)
	post(0, 0.1, http.StatusConflict)
	post(2, 6.1, http.StatusConflict)
	post(2, 6, http.StatusOK)
	var count int
	var weight float64
	if err := application.queryRow(`SELECT COUNT(*),SUM(w_salon) FROM salon WHERE machin_salon='13'`).Scan(&count, &weight); err != nil || count != 1 || weight != 6 {
		t.Fatalf("rejected writes changed production: %d, %v (%v)", count, weight, err)
	}
}

func TestSalonReportAndCarryoverDoNotNetDifferentWeftCodes(t *testing.T) {
	application := newBeamFormulaTestApp(t)
	for _, statement := range []string{
		`INSERT INTO chelle(id_chelle,shom_chelle,machin_chelle,w_chelle,tarikh_chelle)
			VALUES (1,'OLD','15',400,'1405/01/01'),(2,'NEW','',400,'1405/01/02')`,
		`INSERT INTO nakh_salon(id_nakh_salon,shom_machin_nakh_salon,ham_nakh_salon,w_nakh_salon,shom_chelle_nakh_salon,chelle_id_nakh_salon,mosh_name_nakh_salon,nakh_name_nakh_salon) VALUES
			(1,'15','T00370',88.66,'OLD',1,'Owner','Yarn'),(2,'15','OTHER',120.18,'OLD',1,'Owner','Yarn'),
			(3,'15','THIRD',75.57,'OLD',1,'Owner','Yarn')`,
		`INSERT INTO salon(id_salon,w_salon,machin_salon,ham_pod_salon,shom_chelle_salon,chelle_id_salon,tar_percent_salon,pod_percent_salon)
			VALUES (1,251.9,'15','T00370','OLD',1,40,60)`,
	} {
		if _, err := application.exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	status, err := application.activeMachineStatus()
	if err != nil || len(status) != 1 {
		t.Fatalf("unexpected machine status: %v (%v)", status, err)
	}
	if math.Abs(status[0]["pod_remaining"].(float64)-195.75) > salonWeftEpsilon || math.Abs(status[0]["material_shortage"].(float64)-62.48) > salonWeftEpsilon {
		t.Fatalf("positive stock masked a different batch shortage: %v", status[0])
	}
	requireStatus(t, callOperationalJSON(t, application.nakhSalonByID, http.MethodDelete, "/api/nakh-salon/1", nil), http.StatusConflict)
	if _, err := application.exec(`UPDATE chelle SET machin_chelle=CASE WHEN id_chelle=1 THEN '' ELSE '15' END`); err != nil {
		t.Fatal(err)
	}
	params := map[string]any{"machine": "15", "old_chelle": "OLD", "new_chelle": "NEW", "action": "assign_new"}
	requireStatus(t, callOperationalJSON(t, application.podCarryover, http.MethodPost, "/api/salon/pod-carryover", params), http.StatusOK)
	requireStatus(t, callOperationalJSON(t, application.podCarryover, http.MethodPost, "/api/salon/pod-carryover", params), http.StatusOK)
	query, args := salonWeftBalances("15", 2, "NEW")
	var count int
	var weight float64
	if err := application.queryRow(query+`SELECT COUNT(*),SUM(balance) FROM balances`, args...).Scan(&count, &weight); err != nil || count != 2 || math.Abs(weight-195.75) > salonWeftEpsilon {
		t.Fatalf("carryover did not preserve the two remaining codes: %d, %v (%v)", count, weight, err)
	}
}

func TestHallReturnCannotUseConsumedWeft(t *testing.T) {
	fixture := newOperationalFixture(t)
	seedYarnInbound(t, fixture, fixture.yarnAID, 200)
	seedWarperExit(t, fixture, "نخ A", 100)
	chelleID := seedChelle(t, fixture, "CH-1", 80, fixture.beamID)
	assignChelle(t, fixture, chelleID, "M-1")
	saveYarn := func(id int, weight float64, direction string, status int) {
		t.Helper()
		requireStatus(t, callOperationalJSON(t, fixture.app.nakhSalon, http.MethodPost, "/api/nakh-salon", map[string]any{
			"id": id, "machine": "M-1", "ham_nakh": "HB-1", "weight": weight, "chelle_id": chelleID,
			"mosh_name": "مالک الف", "nakh_name": "نخ A", "vor_khor": direction,
		}), status)
	}
	saveYarn(0, 20, "vorud", http.StatusOK)
	if _, err := fixture.app.exec(`INSERT INTO salon(id_salon,w_salon,machin_salon,ham_pod_salon,shom_chelle_salon,chelle_id_salon,pod_percent_salon)
		VALUES (1,30,'M-1','HB-1','CH-1',?,50)`, chelleID); err != nil {
		t.Fatal(err)
	}
	saveYarn(0, 6, "khoroj", http.StatusConflict)
	saveYarn(1, 14, "vorud", http.StatusConflict)
	saveYarn(0, 5, "khoroj", http.StatusOK)
	saveYarn(0, 0.1, "khoroj", http.StatusConflict)
	requireStatus(t, callOperationalJSON(t, fixture.app.nakhSalonByID, http.MethodDelete, "/api/nakh-salon/1", nil), http.StatusConflict)
	var net float64
	if err := fixture.app.queryRow(`SELECT SUM(w_nakh_salon) FROM nakh_salon`).Scan(&net); err != nil || net != 15 {
		t.Fatalf("denied adjustments changed the ledger: %v (%v)", net, err)
	}
}

func TestHallAllocationCannotChangeOwnerOrYarnAfterSameHambaftWasConsumed(t *testing.T) {
	fixture := newOperationalFixture(t)
	seedYarnInbound(t, fixture, fixture.yarnAID, 200)
	seedWarperExit(t, fixture, "نخ A", 100)
	chelleID := seedChelle(t, fixture, "CH-OWNER-YARN", 80, fixture.beamID)
	assignChelle(t, fixture, chelleID, "M-1")

	const ownerB = "مالک ب"
	const yarnB = "نخ B"
	if _, err := fixture.app.exec(`INSERT INTO mosh_name(name_mosh) VALUES(?)`, ownerB); err != nil {
		t.Fatal(err)
	}
	for _, movement := range []struct {
		owner string
		yarn  string
	}{
		{owner: "مالک الف", yarn: "نخ A"},
		{owner: ownerB, yarn: yarnB},
	} {
		if _, err := fixture.app.exec(`INSERT INTO nakh_vor
			(tarikh_nakh_vor,hambaft_nakh_vor,w_vor_nakh_vor,moshname_nakh_vor,nakh_name_nakh_vor)
			VALUES(?,?,?,?,?)`, jalaliToday(), "HB-POD", 100, movement.owner, movement.yarn); err != nil {
			t.Fatal(err)
		}
	}

	created := callOperationalJSON(t, fixture.app.nakhSalon, http.MethodPost, "/api/nakh-salon", map[string]any{
		"machine": "M-1", "ham_nakh": "HB-POD", "weight": 100, "chelle_id": chelleID,
		"mosh_name": "مالک الف", "nakh_name": "نخ A", "vor_khor": "vorud",
	})
	requireStatus(t, created, http.StatusOK)
	var allocationID int64
	if err := fixture.app.queryRow(`SELECT MAX(id_nakh_salon) FROM nakh_salon`).Scan(&allocationID); err != nil {
		t.Fatal(err)
	}

	// 160 kg production at a 50% weft ratio consumes 80 kg from this
	// hambaft. Only 20 kg of the original 100 kg allocation remains.
	if _, err := fixture.app.exec(`INSERT INTO salon
		(id_salon,metr_salon,w_salon,machin_salon,user_salon,tarikh_salon,kala_salon,
		 ham_pod_salon,ham_chelle_salon,shom_chelle_salon,chelle_id_salon,tar_percent_salon,pod_percent_salon)
		VALUES (901,100,160,'M-1','operator',?,'Fabric','HB-POD','HB-1','CH-OWNER-YARN',?,50,50)`,
		jalaliToday(), chelleID); err != nil {
		t.Fatal(err)
	}

	// The hambaft, machine, and beam remain unchanged, but ownership and
	// yarn type are changed. This is a different inventory batch, not a
	// same-batch weight edit, and must not bypass the consumed-stock guard.
	edited := callOperationalJSON(t, fixture.app.nakhSalon, http.MethodPost, "/api/nakh-salon", map[string]any{
		"id": allocationID, "machine": "M-1", "ham_nakh": "HB-POD", "weight": 100,
		"chelle_id": chelleID, "mosh_name": ownerB, "nakh_name": yarnB,
		"vor_khor": "vorud", "allow_owner_mismatch": true,
	})
	requireStatus(t, edited, http.StatusConflict)

	var savedOwner, savedYarn string
	var savedWeight float64
	if err := fixture.app.queryRow(`SELECT mosh_name_nakh_salon,nakh_name_nakh_salon,w_nakh_salon
		FROM nakh_salon WHERE id_nakh_salon=?`, allocationID).Scan(&savedOwner, &savedYarn, &savedWeight); err != nil {
		t.Fatal(err)
	}
	if savedOwner != "مالک الف" || savedYarn != "نخ A" || math.Abs(savedWeight-100) > salonWeftEpsilon {
		t.Fatalf("rejected batch reassignment changed the stock ledger: owner=%q yarn=%q weight=%.3f", savedOwner, savedYarn, savedWeight)
	}
}

func TestCarryoverBlocksSharedHambaftWithMultipleOwnersOrYarnTypes(t *testing.T) {
	application := newBeamFormulaTestApp(t)
	for _, statement := range []string{
		`INSERT INTO chelle(id_chelle,shom_chelle,machin_chelle,w_chelle,tarikh_chelle)
			VALUES (11,'OLD-SHARED','15',400,'1405/01/01'),(12,'NEW-SHARED','15',400,'1405/01/02')`,
		`INSERT INTO nakh_salon(id_nakh_salon,shom_machin_nakh_salon,ham_nakh_salon,w_nakh_salon,
			shom_chelle_nakh_salon,chelle_id_nakh_salon,mosh_name_nakh_salon,nakh_name_nakh_salon)
			VALUES (1,'15','HB-SHARED',100,'OLD-SHARED',11,'مالک الف','نخ A'),
			       (2,'15','HB-SHARED',100,'OLD-SHARED',11,'مالک ب','نخ B')`,
	} {
		if _, err := application.exec(statement); err != nil {
			t.Fatal(err)
		}
	}

	query, args := salonWeftBalances("15", 11, "OLD-SHARED")
	var owner, yarn string
	var balance float64
	if err := application.queryRow(query+`SELECT owner,yarn,balance FROM balances WHERE hambaft='HB-SHARED'`, args...).Scan(&owner, &yarn, &balance); err != nil {
		t.Fatal(err)
	}
	if owner != "" || yarn != "" || math.Abs(balance-200) > salonWeftEpsilon {
		t.Fatalf("shared hambaft did not surface ambiguous ownership/type: owner=%q yarn=%q balance=%.3f", owner, yarn, balance)
	}

	response := callOperationalJSON(t, application.podCarryover, http.MethodPost, "/api/salon/pod-carryover", map[string]any{
		"machine": "15", "old_chelle": "OLD-SHARED", "new_chelle": "NEW-SHARED", "action": "assign_new",
	})
	requireStatus(t, response, http.StatusConflict)

	var count int
	var total float64
	if err := application.queryRow(`SELECT COUNT(*),COALESCE(SUM(w_nakh_salon),0) FROM nakh_salon`).Scan(&count, &total); err != nil {
		t.Fatal(err)
	}
	if count != 2 || math.Abs(total-200) > salonWeftEpsilon {
		t.Fatalf("ambiguous carryover changed the material ledger: count=%d total=%.3f", count, total)
	}
}

