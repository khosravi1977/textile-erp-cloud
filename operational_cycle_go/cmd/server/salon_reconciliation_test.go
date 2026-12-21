package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func reconciliationRequest(t *testing.T, a *app, role string, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	var cookie *http.Cookie
	if role != "" {
		rec := httptest.NewRecorder()
		if err := a.createSession(rec, httptest.NewRequest(http.MethodPost, "/api/login", nil), sessionInfo{UserID: 91, Username: "ledger-test", Role: role}); err != nil {
			t.Fatal(err)
		}
		cookie = rec.Result().Cookies()[0]
	}
	req := httptest.NewRequest(method, path, nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	res := httptest.NewRecorder()
	a.salonReconciliation(res, req)
	return res
}

func reconciliationInsert(t *testing.T, a *app, statement string, args ...any) {
	t.Helper()
	if _, err := a.exec(statement, args...); err != nil {
		t.Fatalf("seed reconciliation row: %v", err)
	}
}

func reconciliationGroupFor(groups []salonLedgerGroup, level, owner, yarn, batch, warper, machine string, beam int64) (salonLedgerGroup, bool) {
	for _, group := range groups {
		if group.Level == level && group.Owner == owner && group.Yarn == yarn && group.Batch == batch && group.Warper == warper && group.Machine == machine && group.Beam == beam {
			return group, true
		}
	}
	return salonLedgerGroup{}, false
}

func TestSalonReconciliationAPIRequiresManagerRoleAndValidQuery(t *testing.T) {
	a := newBeamFormulaTestApp(t)
	if got := reconciliationRequest(t, a, "", http.MethodGet, "/api/offline-salon/reconciliation").Code; got != http.StatusUnauthorized {
		t.Fatalf("anonymous status = %d", got)
	}
	if got := reconciliationRequest(t, a, "operator", http.MethodGet, "/api/offline-salon/reconciliation").Code; got != http.StatusForbidden {
		t.Fatalf("operator status = %d", got)
	}
	for _, path := range []string{"/api/offline-salon/reconciliation?roll=0", "/api/offline-salon/reconciliation?roll=2&extra=1", "/api/offline-salon/reconciliation?roll=1&roll=2"} {
		if got := reconciliationRequest(t, a, "manager", http.MethodGet, path).Code; got != http.StatusBadRequest {
			t.Errorf("%s status = %d", path, got)
		}
	}
	if got := reconciliationRequest(t, a, "manager", http.MethodPost, "/api/offline-salon/reconciliation").Code; got != http.StatusMethodNotAllowed {
		t.Fatalf("POST status = %d", got)
	}
}

func TestSalonReconciliationAPIReportsSignedOwnerWarperMachineAndDailyLedger(t *testing.T) {
	a := newBeamFormulaTestApp(t)
	// Two owners share the same yarn and batch; the ledger must keep their stock separate.
	reconciliationInsert(t, a, `INSERT INTO nakh_vor(id_nakh_vor,tarikh_nakh_vor,hambaft_nakh_vor,w_vor_nakh_vor,moshname_nakh_vor,nakh_name_nakh_vor) VALUES
		(1,'1405/01/01','B1',10,'Owner-A','Yarn-X'), (2,'1405/01/01','B1',3,'Owner-B','Yarn-X')`)
	reconciliationInsert(t, a, `INSERT INTO nakh_khor(id_nakh_khor,tarikh_nakh_khor,hambaft_nakh_khor,w_vor_nakh_khor,moshname_nakh_khor,nakh_name_nakh_khor,owner_mosh_nakh_khor,destination_type_nakh_khor) VALUES
		(1,'1405/01/02','B1',-12,'Warp-Co','Yarn-X','Owner-A','warper'), (2,'1405/01/03','B1',-4,'Warp-Co','Yarn-X','Owner-B','warper')`)
	reconciliationInsert(t, a, `INSERT INTO chelle(id_chelle,tarikh_chelle,shom_chelle,w_chelle,pich_chelle,mosh_chelle,nakh_chelle,hambaft_chelle) VALUES (21,'1405/01/04','201',20,'Warp-Co','Owner-A','Yarn-X','B1')`)
	// One beam has production on two machines, each consuming both components.
	reconciliationInsert(t, a, `INSERT INTO salon(id_salon,tarikh_salon,w_salon,machin_salon,ham_chelle_salon,ham_pod_salon,shom_chelle_salon,chelle_id_salon,tar_percent_salon,pod_percent_salon) VALUES
		(1,'1405/01/05',10,'5','B1','B1','201',21,50,50), (2,'1405/01/06',8,'6','B1','B1','201',21,50,50)`)
	// Extra signed allocation drives only the weft group negative after the two rolls.
	reconciliationInsert(t, a, `INSERT INTO nakh_salon(tarikh_nakh_salon,shom_machin_nakh_salon,ham_nakh_salon,w_nakh_salon,shom_chelle_nakh_salon,mosh_name_nakh_salon,vor_khor_nakh_salon,nakh_name_nakh_salon,chelle_id_nakh_salon) VALUES ('1405/01/02','5','B1',2,'201','Owner-A','vorud','Yarn-X',21)`)
	reconciliationInsert(t, a, `INSERT INTO production_waste(waste_date,machine,shom_chelle,waste_type,weight,chelle_id_waste) VALUES ('1405/01/07','5','201','tar',25,21)`)
	// A dated but incomplete record must surface as uncertain with an unclosed balance.
	reconciliationInsert(t, a, `INSERT INTO nakh_vor(id_nakh_vor,tarikh_nakh_vor,hambaft_nakh_vor,w_vor_nakh_vor,moshname_nakh_vor,nakh_name_nakh_vor) VALUES (3,'bad-date','B2',5,'Owner-C','Yarn-Z')`)

	response := reconciliationRequest(t, a, "manager", http.MethodGet, "/api/offline-salon/reconciliation")
	if response.Code != http.StatusOK {
		t.Fatalf("GET status = %d: %s", response.Code, response.Body.String())
	}
	var payload struct {
		Groups    []salonLedgerGroup `json:"groups"`
		Checked   int                `json:"checked"`
		Negative  int                `json:"negative"`
		Uncertain int                `json:"uncertain"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Checked < 6 {
		t.Fatalf("checked = %d, want warehouse, warper, warp and per-machine weft ledgers", payload.Checked)
	}
	if payload.Negative < 2 {
		t.Fatalf("negative = %d, want at least owner-A warehouse and beam component deficit", payload.Negative)
	}
	if payload.Uncertain < 1 {
		t.Fatalf("uncertain = %d, want invalid-date receipt", payload.Uncertain)
	}
	warehouseA, ok := reconciliationGroupFor(payload.Groups, "warehouse", "Owner-A", "Yarn-X", "B1", "", "", 0)
	if !ok || warehouseA.Balance == nil || *warehouseA.Balance != -4 || warehouseA.FirstNegative != "1405/01/02" {
		t.Fatalf("owner A warehouse group = %#v, found=%v", warehouseA, ok)
	}
	warehouseB, ok := reconciliationGroupFor(payload.Groups, "warehouse", "Owner-B", "Yarn-X", "B1", "", "", 0)
	if !ok || warehouseB.Balance == nil || *warehouseB.Balance != -1 {
		t.Fatalf("owner B warehouse group = %#v, found=%v", warehouseB, ok)
	}
	warper, ok := reconciliationGroupFor(payload.Groups, "warper", "Owner-A", "Yarn-X", "B1", "Warp-Co", "", 0)
	if !ok || warper.Balance == nil || *warper.Balance != -8 {
		t.Fatalf("warper group = %#v, found=%v", warper, ok)
	}
	if len(warehouseA.Days) != 2 || warehouseA.Days[1].Before == nil || *warehouseA.Days[1].Before != 10 || warehouseA.Days[1].After == nil || *warehouseA.Days[1].After != -4 {
		t.Fatalf("daily deficit trail = %#v", warehouseA.Days)
	}
	if len(warehouseA.Days[1].Movements) != 2 {
		t.Fatalf("signed dispatch = %#v", warehouseA.Days[1].Movements)
	}
	changes := map[string]float64{}
	for _, movement := range warehouseA.Days[1].Movements {
		if movement.Change != nil {
			changes[movement.Source] = *movement.Change
		}
	}
	if changes["dispatch"] != -12 || changes["allocation"] != -2 {
		t.Fatalf("signed dispatch and issue = %#v", changes)
	}
	if _, found := reconciliationGroupFor(payload.Groups, "weft", "", "", "B1", "", "5", 21); !found {
		t.Fatal("expected an independently keyed machine 5 weft deficit")
	}
	if _, found := reconciliationGroupFor(payload.Groups, "weft", "", "", "B1", "", "6", 21); !found {
		t.Fatal("expected an independently keyed machine 6 weft group")
	}
	invalid, found := reconciliationGroupFor(payload.Groups, "warehouse", "Owner-C", "Yarn-Z", "B2", "", "", 0)
	if !found || !invalid.Uncertain || invalid.Balance != nil {
		t.Fatalf("invalid-date group = %#v, found=%v", invalid, found)
	}
}
