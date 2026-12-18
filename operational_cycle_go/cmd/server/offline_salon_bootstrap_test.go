package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func seedOfflineSalonFixture(t *testing.T, a *app) {
	t.Helper()
	statements := []string{
		`INSERT INTO kala_name (id_kala_name, name_kala_name) VALUES (12, 'پارچه')`,
		`INSERT INTO chelle (id_chelle, tarikh_chelle, shom_chelle, w_chelle, hambaft_chelle, machin_chelle)
			VALUES (20, '1405/09/20', '200', 310, 'تار قبلی', '5'),
			       (21, '1405/09/26', '201', 300, 'تار جدید', '5')`,
		`INSERT INTO gere (id_gere, name_gere, shom_chelle_gere, machin_gere, tarikh_gere, chelle_id_gere)
			VALUES (1, 'گره', '201', '5', '1405/09/27', 21)`,
		`INSERT INTO machine_formul (machine, tar_percent, pod_percent) VALUES ('5', 60, 40), ('6', 50, 50)`,
		`INSERT INTO chelle_formul (chelle_id, machine, shom_chelle, kala_name, ham_chelle, ham_pod, tar_percent, pod_percent)
			VALUES (20, '5', '200', 'پارچه', 'تار قبلی', 'پود قبلی', 65, 35)`,
		`INSERT INTO salon (id_salon, metr_salon, w_salon, machin_salon, user_salon, tarikh_salon, kala_salon,
			ham_pod_salon, ham_chelle_salon, shom_chelle_salon, chelle_id_salon, tar_percent_salon, pod_percent_salon)
			VALUES (501, 100, 50, '5', 'admin', '1405/09/20', 'پارچه', 'پود قدیمی', 'تار قدیمی', '200', 20, 55, 45)`,
		`INSERT INTO salon (id_salon, metr_salon, w_salon, machin_salon, user_salon, tarikh_salon, kala_salon,
			ham_pod_salon, ham_chelle_salon, shom_chelle_salon, chelle_id_salon, tar_percent_salon, pod_percent_salon)
			VALUES (502, 100, 50, '5', 'admin', '1405/09/27', 'پارچه', 'پود قبلی', 'تار قبلی', '200', 20, 65, 35)`,
	}
	for _, statement := range statements {
		if _, err := a.exec(statement); err != nil {
			t.Fatalf("seed %q: %v", statement, err)
		}
	}
}

func machineFromSnapshot(t *testing.T, snapshot offlineSnapshot, machine string) offlineMachineView {
	t.Helper()
	for _, item := range snapshot.Machines {
		if item.Machine == machine {
			return item
		}
	}
	t.Fatalf("machine %q missing from snapshot: %#v", machine, snapshot.Machines)
	return offlineMachineView{}
}

func TestOfflineSalonBootstrapIncludesMachineLastRoll(t *testing.T) {
	a, mux, sessionToken := newLoadingTestApp(t)
	seedOfflineSalonFixture(t, a)

	rec := loadingRequest(t, mux, http.MethodGet, "/api/offline-salon/bootstrap", sessionToken, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("bootstrap status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var snapshot offlineSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &snapshot); err != nil {
		t.Fatalf("decode bootstrap: %v", err)
	}
	if !snapshot.Success || snapshot.ContractVersion != offlineContractVersion {
		t.Fatalf("unexpected bootstrap envelope: success=%v contract=%d", snapshot.Success, snapshot.ContractVersion)
	}

	machine5 := machineFromSnapshot(t, snapshot, "5")
	if machine5.LastRoll == nil {
		t.Fatal("machine 5 snapshot is missing last_roll")
	}
	lastRoll := machine5.LastRoll
	if lastRoll.RollCode != 502 || lastRoll.Tarikh != "1405/09/27" {
		t.Fatalf("latest salon roll was not selected: %#v", lastRoll)
	}
	if lastRoll.KalaID != 12 || lastRoll.Kala != "پارچه" {
		t.Fatalf("unexpected last roll product: %#v", lastRoll)
	}
	if lastRoll.ChelleID != 20 || lastRoll.ShomChelle != "200" || lastRoll.HamChelle != "تار قبلی" {
		t.Fatalf("unexpected last roll chelle fields: %#v", lastRoll)
	}
	if lastRoll.HamPod != "پود قبلی" || lastRoll.TarPercent != 65 || lastRoll.PodPercent != 35 {
		t.Fatalf("unexpected last roll weft/formula fields: %#v", lastRoll)
	}

	if machine6 := machineFromSnapshot(t, snapshot, "6"); machine6.LastRoll != nil {
		t.Fatalf("machine without salon rolls must have nil last_roll: %#v", machine6.LastRoll)
	}

	foundChelle := false
	for _, chelle := range snapshot.Chelles {
		if chelle.ChelleID == 20 && chelle.Machine == "5" {
			foundChelle = chelle.ShomChelle == "200" && chelle.Hambaft == "تار قبلی"
		}
	}
	if !foundChelle {
		t.Fatalf("last roll chelle is missing from snapshot.Chelles: %#v", snapshot.Chelles)
	}

	foundChelleFormula := false
	for _, formula := range snapshot.Formulas.ChelleFormulas {
		if formula.ChelleID == 20 && formula.HamPod == "پود قبلی" && formula.TarPercent == 65 && formula.PodPercent == 35 {
			foundChelleFormula = true
		}
	}
	if !foundChelleFormula {
		t.Fatalf("last roll chelle formula is missing from snapshot: %#v", snapshot.Formulas.ChelleFormulas)
	}

	foundProduct := false
	for _, product := range snapshot.Products {
		if product.ID == 12 && product.Name == "پارچه" {
			foundProduct = true
		}
	}
	if !foundProduct {
		t.Fatalf("product list is missing the last roll product: %#v", snapshot.Products)
	}

	hashOf := func(version string) string {
		index := strings.LastIndex(version, "-")
		if index < 0 {
			t.Fatalf("snapshot version has no digest suffix: %q", version)
		}
		return version[index+1:]
	}
	beforeDigest := hashOf(snapshot.SnapshotVersion)

	if _, err := a.exec(`INSERT INTO salon (id_salon, metr_salon, w_salon, machin_salon, user_salon, tarikh_salon, kala_salon,
		ham_pod_salon, ham_chelle_salon, shom_chelle_salon, chelle_id_salon, tar_percent_salon, pod_percent_salon)
		VALUES (503, 100, 50, '5', 'admin', '1405/09/28', 'پارچه', 'پود تازه', 'تار قبلی', '200', 20, 70, 30)`); err != nil {
		t.Fatalf("insert newer salon roll: %v", err)
	}
	nextRec := loadingRequest(t, mux, http.MethodGet, "/api/offline-salon/bootstrap", sessionToken, nil)
	if nextRec.Code != http.StatusOK {
		t.Fatalf("second bootstrap status = %d, body = %s", nextRec.Code, nextRec.Body.String())
	}
	var next offlineSnapshot
	if err := json.Unmarshal(nextRec.Body.Bytes(), &next); err != nil {
		t.Fatalf("decode second bootstrap: %v", err)
	}
	if hashOf(next.SnapshotVersion) == beforeDigest {
		t.Fatalf("snapshot digest did not change when last_roll changed: %q", next.SnapshotVersion)
	}
	updatedRoll := machineFromSnapshot(t, next, "5").LastRoll
	if updatedRoll == nil || updatedRoll.RollCode != 503 || updatedRoll.HamPod != "پود تازه" ||
		updatedRoll.TarPercent != 70 || updatedRoll.PodPercent != 30 {
		t.Fatalf("bootstrap did not pick up the newer last roll: %#v", updatedRoll)
	}
}

func TestOfflineSalonLastRollFallsBackToChelleFields(t *testing.T) {
	a, mux, sessionToken := newLoadingTestApp(t)
	seedOfflineSalonFixture(t, a)
	if _, err := a.exec(`INSERT INTO machine_formul (machine, tar_percent, pod_percent) VALUES ('7', 50, 50)`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.exec(`INSERT INTO chelle (id_chelle, tarikh_chelle, shom_chelle, w_chelle, hambaft_chelle, machin_chelle)
		VALUES (30, '1405/09/20', '300', 250, 'تار هفت', '7')`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.exec(`INSERT INTO salon (id_salon, metr_salon, w_salon, machin_salon, user_salon, tarikh_salon, kala_salon,
		ham_pod_salon, ham_chelle_salon, shom_chelle_salon, chelle_id_salon)
		VALUES (504, 80, 40, '7', 'admin', '1405/09/21', 'پارچه', 'پود هفت', '', '', 30)`); err != nil {
		t.Fatal(err)
	}

	rec := loadingRequest(t, mux, http.MethodGet, "/api/offline-salon/bootstrap", sessionToken, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("bootstrap status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var snapshot offlineSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &snapshot); err != nil {
		t.Fatalf("decode bootstrap: %v", err)
	}
	lastRoll := machineFromSnapshot(t, snapshot, "7").LastRoll
	if lastRoll == nil {
		t.Fatal("machine 7 snapshot is missing last_roll")
	}
	if lastRoll.ChelleID != 30 || lastRoll.ShomChelle != "300" || lastRoll.HamChelle != "تار هفت" {
		t.Fatalf("last roll did not fall back to linked chelle fields: %#v", lastRoll)
	}
	if lastRoll.TarPercent != 50 || lastRoll.PodPercent != 50 {
		t.Fatalf("null percentages must default to 50/50: %#v", lastRoll)
	}
}
