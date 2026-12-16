package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func postMachineFormula(t *testing.T, application *app, body string) (int, map[string]any) {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/api/formulas", bytes.NewBufferString(body))
	response := httptest.NewRecorder()
	application.formulas(response, request)
	payload := map[string]any{}
	_ = json.Unmarshal(response.Body.Bytes(), &payload)
	return response.Code, payload
}

func seedMachineFormulaFixture(t *testing.T, application *app) {
	t.Helper()
	statements := []string{
		`INSERT INTO machine_formul (machine,tar_percent,pod_percent) VALUES ('5',50,50)`,
		`INSERT INTO chelle (id_chelle,tarikh_chelle,shom_chelle,w_chelle,hambaft_chelle,machin_chelle)
			VALUES (1,'1405/05/01','100',200,'همبافت الف','5'),(2,'1405/05/02','101',200,'همبافت ب','5')`,
		`INSERT INTO chelle_formul (chelle_id,machine,shom_chelle,kala_name,ham_chelle,ham_pod,tar_percent,pod_percent)
			VALUES (1,'5','100','مازراتی','همبافت الف','پود الف',50,50)`,
		`INSERT INTO chelle_formul (chelle_id,machine,shom_chelle,kala_name,ham_chelle,ham_pod,tar_percent,pod_percent)
			VALUES (2,'5','101','روسری','همبافت ب','پود ب',60,40)`,
		`INSERT INTO salon (id_salon,metr_salon,w_salon,machin_salon,tarikh_salon,shom_chelle_salon,chelle_id_salon,tar_percent_salon,pod_percent_salon)
			VALUES (1,300,100,'5','1405/05/03','100',1,50,50)`,
		`INSERT INTO salon (id_salon,metr_salon,w_salon,machin_salon,tarikh_salon,shom_chelle_salon,chelle_id_salon,tar_percent_salon,pod_percent_salon)
			VALUES (2,300,100,'5','1405/05/04','101',2,60,40)`,
	}
	for _, statement := range statements {
		if _, err := application.exec(statement); err != nil {
			t.Fatal(err)
		}
	}
}

func beamFormulaPercent(t *testing.T, application *app, chelleID int64) (float64, float64) {
	t.Helper()
	var tar, pod float64
	if err := application.queryRow(`SELECT tar_percent,pod_percent FROM chelle_formul WHERE chelle_id=?`, chelleID).Scan(&tar, &pod); err != nil {
		t.Fatal(err)
	}
	return tar, pod
}

func salonFormulaPercent(t *testing.T, application *app, salonID int64) (float64, float64) {
	t.Helper()
	var tar, pod float64
	if err := application.queryRow(`SELECT COALESCE(tar_percent_salon,50),COALESCE(pod_percent_salon,50) FROM salon WHERE id_salon=?`, salonID).Scan(&tar, &pod); err != nil {
		t.Fatal(err)
	}
	return tar, pod
}

func TestNewMachineFormulaCanUpdateBeamsStillOnTheOldDefault(t *testing.T) {
	application := newBeamFormulaTestApp(t)
	// The machine has produced with the implicit 50/50 default and has no saved
	// row yet; saving 65/35 must still be able to correct those beams once the
	// user confirms the scope.
	for _, statement := range []string{
		`INSERT INTO chelle (id_chelle,tarikh_chelle,shom_chelle,w_chelle,hambaft_chelle,machin_chelle)
			VALUES (7,'1405/05/01','700',200,'همبافت الف','رکردی')`,
		`INSERT INTO chelle_formul (chelle_id,machine,shom_chelle,kala_name,ham_chelle,ham_pod,tar_percent,pod_percent)
			VALUES (7,'رکردی','700','مازراتی','همبافت الف','پود الف',50,50)`,
		`INSERT INTO salon (id_salon,metr_salon,w_salon,machin_salon,tarikh_salon,shom_chelle_salon,chelle_id_salon,tar_percent_salon,pod_percent_salon)
			VALUES (7,300,100,'رکردی','1405/05/03','700',7,50,50)`,
	} {
		if _, err := application.exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	code, payload := postMachineFormula(t, application, `{"machine":"رکردی","tar_percent":65,"pod_percent":35,"apply_existing":"matching"}`)
	if code != http.StatusOK {
		t.Fatalf("first formula save failed: %d %v", code, payload)
	}
	if tar, pod := beamFormulaPercent(t, application, 7); tar != 65 || pod != 35 {
		t.Fatalf("beam on the old default was not corrected: %v/%v", tar, pod)
	}
	if tar, pod := salonFormulaPercent(t, application, 7); tar != 65 || pod != 35 {
		t.Fatalf("roll on the old default was not corrected: %v/%v", tar, pod)
	}
}

func TestMachineFormulaSaveKeepsExistingProductsUnlessConfirmed(t *testing.T) {
	application := newBeamFormulaTestApp(t)
	seedMachineFormulaFixture(t, application)

	code, payload := postMachineFormula(t, application, `{"machine":"5","tar_percent":65,"pod_percent":35}`)
	if code != http.StatusOK {
		t.Fatalf("plain save failed: %d %v", code, payload)
	}
	if tar, pod := beamFormulaPercent(t, application, 1); tar != 50 || pod != 50 {
		t.Fatalf("unconfirmed save rewrote the beam formula: %v/%v", tar, pod)
	}
	if tar, pod := salonFormulaPercent(t, application, 1); tar != 50 || pod != 50 {
		t.Fatalf("unconfirmed save rewrote the production snapshot: %v/%v", tar, pod)
	}
	if message, _ := payload["message"].(string); !strings.Contains(message, "ذخیره شد") {
		t.Fatalf("unexpected save message: %v", payload["message"])
	}

	// "matching" only rewrites the beam and roll that still carry the previous
	// machine default, so the fabric with its own confirmed formula survives.
	// The plain save above stored 65/35 without touching products, so the stored
	// default is restored first to model the same correction being confirmed.
	if _, err := application.exec(`UPDATE machine_formul SET tar_percent=50,pod_percent=50 WHERE machine='5'`); err != nil {
		t.Fatal(err)
	}
	code, payload = postMachineFormula(t, application, `{"machine":"5","tar_percent":65,"pod_percent":35,"apply_existing":"matching"}`)
	if code != http.StatusOK {
		t.Fatalf("confirmed save failed: %d %v", code, payload)
	}
	if tar, pod := beamFormulaPercent(t, application, 1); tar != 65 || pod != 35 {
		t.Fatalf("matching scope did not update the default beam: %v/%v", tar, pod)
	}
	if tar, pod := beamFormulaPercent(t, application, 2); tar != 60 || pod != 40 {
		t.Fatalf("matching scope overwrote a custom beam formula: %v/%v", tar, pod)
	}
	if tar, pod := salonFormulaPercent(t, application, 1); tar != 65 || pod != 35 {
		t.Fatalf("matching scope did not update the roll snapshot: %v/%v", tar, pod)
	}
	if tar, pod := salonFormulaPercent(t, application, 2); tar != 60 || pod != 40 {
		t.Fatalf("matching scope overwrote a custom roll snapshot: %v/%v", tar, pod)
	}

	var tarUsed, podUsed float64
	if err := application.queryRow(`SELECT tar_used,pod_used FROM machine_consumption WHERE machine='5' AND shom_chelle='100'`).Scan(&tarUsed, &podUsed); err != nil {
		t.Fatal(err)
	}
	requirePercent(t, tarUsed, 65, "rebuilt warp consumption")
	requirePercent(t, podUsed, 35, "rebuilt weft consumption")

	// "all" is the explicit request to move every recorded product of the
	// machine to the new ratio.
	code, payload = postMachineFormula(t, application, `{"machine":"5","tar_percent":70,"pod_percent":30,"apply_existing":"all"}`)
	if code != http.StatusOK {
		t.Fatalf("all scope save failed: %d %v", code, payload)
	}
	if tar, pod := beamFormulaPercent(t, application, 2); tar != 70 || pod != 30 {
		t.Fatalf("all scope skipped a beam: %v/%v", tar, pod)
	}
	if tar, pod := salonFormulaPercent(t, application, 2); tar != 70 || pod != 30 {
		t.Fatalf("all scope skipped a roll: %v/%v", tar, pod)
	}
}

func TestFormulaListReturnsNamedMachinesWithProductCounts(t *testing.T) {
	application := newBeamFormulaTestApp(t)
	seedMachineFormulaFixture(t, application)
	if _, err := application.exec(`INSERT INTO machine_formul (machine,tar_percent,pod_percent) VALUES ('M-1',60,40)`); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/api/formulas", nil)
	response := httptest.NewRecorder()
	application.formulas(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("formula list failed: %d %s", response.Code, response.Body.String())
	}
	var rows []map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected both machines in the list, got %d", len(rows))
	}
	for _, row := range rows {
		if _, ok := row["beams"]; !ok {
			t.Fatalf("beam count missing from list payload: %v", row)
		}
		if _, ok := row["rolls"]; !ok {
			t.Fatalf("roll count missing from list payload: %v", row)
		}
	}
}

func TestMachineOrderKeepsNamedMachinesSafeOnPostgres(t *testing.T) {
	postgres := machineOrder("postgres", "mf.machine")
	if strings.Contains(postgres, "AS REAL") || !strings.Contains(postgres, "NULLS LAST") {
		t.Fatalf("postgres machine ordering would fail on named machines: %s", postgres)
	}
	sqlite := machineOrder("sqlite", "machine")
	if !strings.Contains(sqlite, "CAST(machine AS REAL)") {
		t.Fatalf("sqlite ordering changed unexpectedly: %s", sqlite)
	}
}

func TestFormulaApplyScopeIsHonoredEvenWhenPercentagesAlreadySaved(t *testing.T) {
	application := newBeamFormulaTestApp(t)
	seedMachineFormulaFixture(t, application)
	// First save stores the new percentages but, as often happens in practice,
	// the roll-out confirmation only comes with a second save.
	code, payload := postMachineFormula(t, application, `{"machine":"5","tar_percent":38,"pod_percent":62}`)
	if code != http.StatusOK {
		t.Fatalf("plain save failed: %d %v", code, payload)
	}
	if tar, pod := salonFormulaPercent(t, application, 1); tar != 50 || pod != 50 {
		t.Fatalf("plain save unexpectedly rewrote the roll: %v/%v", tar, pod)
	}
	// The second save re-submits the same percentages with the confirmed scope
	// (the production incident: percentages unchanged, scope "all").
	var formulaID int64
	if err := application.queryRow(`SELECT id_formul FROM machine_formul WHERE machine='5'`).Scan(&formulaID); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"id":%d,"machine":"5","tar_percent":38,"pod_percent":62,"apply_existing":"all"}`, formulaID)
	code, payload = postMachineFormula(t, application, body)
	if code != http.StatusOK {
		t.Fatalf("confirmed re-save failed: %d %v", code, payload)
	}
	if tar, pod := beamFormulaPercent(t, application, 1); tar != 38 || pod != 62 {
		t.Fatalf("confirmed re-save did not update the beam: %v/%v", tar, pod)
	}
	if tar, pod := beamFormulaPercent(t, application, 2); tar != 38 || pod != 62 {
		t.Fatalf("all scope skipped a beam: %v/%v", tar, pod)
	}
	if tar, pod := salonFormulaPercent(t, application, 1); tar != 38 || pod != 62 {
		t.Fatalf("confirmed re-save did not update the roll: %v/%v", tar, pod)
	}
	if tar, pod := salonFormulaPercent(t, application, 2); tar != 38 || pod != 62 {
		t.Fatalf("all scope skipped a roll: %v/%v", tar, pod)
	}
	if message, _ := payload["message"].(string); !strings.Contains(message, "اعمال شد") {
		t.Fatalf("save message hid the apply result: %v", payload["message"])
	}
}

func TestMachineFormulaChellesListsMachineChelles(t *testing.T) {
	application := newBeamFormulaTestApp(t)
	seedMachineFormulaFixture(t, application)
	response := httptest.NewRecorder()
	application.formulaByID(response, httptest.NewRequest(http.MethodGet, "/api/formulas/machine-chelles?machine=5", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("machine chelles failed: %d %s", response.Code, response.Body.String())
	}
	var rows []struct {
		ShomChelle string `json:"shom_chelle"`
		ChelleID   int64  `json:"chelle_id"`
		Rolls      int64  `json:"rolls"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	counts := map[string]int64{}
	for _, row := range rows {
		counts[row.ShomChelle] = row.Rolls
	}
	if len(rows) != 2 || counts["100"] != 1 || counts["101"] != 1 {
		t.Fatalf("unexpected machine chelles: %#v", rows)
	}
}

func TestMachineFormulaChelleScopeUpdatesOnlyThatChelle(t *testing.T) {
	application := newBeamFormulaTestApp(t)
	seedMachineFormulaFixture(t, application)
	code, payload := postMachineFormula(t, application, `{"machine":"5","tar_percent":70,"pod_percent":30,"apply_existing":"chelle:100"}`)
	if code != http.StatusOK {
		t.Fatalf("chelle apply failed: %d %v", code, payload)
	}
	if tar, pod := beamFormulaPercent(t, application, 1); tar != 70 || pod != 30 {
		t.Fatalf("selected chelle beam not updated: %v/%v", tar, pod)
	}
	if tar, pod := salonFormulaPercent(t, application, 1); tar != 70 || pod != 30 {
		t.Fatalf("selected chelle roll not updated: %v/%v", tar, pod)
	}
	if tar, pod := beamFormulaPercent(t, application, 2); tar != 60 || pod != 40 {
		t.Fatalf("other chelle beam changed: %v/%v", tar, pod)
	}
	if tar, pod := salonFormulaPercent(t, application, 2); tar != 60 || pod != 40 {
		t.Fatalf("other chelle roll changed: %v/%v", tar, pod)
	}
	if message, _ := payload["message"].(string); !strings.Contains(message, "چله 100") {
		t.Fatalf("save message did not mention the chelle: %v", payload["message"])
	}
}
