package main

import (
	"encoding/json"
	"math"
	"net/http"
	"strings"
	"testing"
)

func TestOfflineFormulaAndBatchMatchOnlineInputRules(test *testing.T) {
	for _, scenario := range []struct {
		name, batch, beam, status string
		tar, pod                  float64
	}{
		{"invalid explicit formula", "W1", "201", "rejected", 55, 50},
		{"omitted known formula", "W1", "201", "synced", 0, 0},
		{"localized digits", "W۱", "٢٠١", "synced", 50, 50},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			application, cookie := newOfflineWeftTestApp(test)
			const deviceID = "device-formula-parity"
			leaseID, code := issueWeftLease(test, application, cookie, deviceID, 1)
			payload, err := json.Marshal(offlineProductionPayload{
				Metr: 100, Weight: 20, Machine: "5", KalaID: 12, HamPod: scenario.batch,
				HamChelle: "تار", ShomChelle: scenario.beam, ChelleID: 21, TarPercent: scenario.tar,
				PodPercent: scenario.pod, FormulaConfirmed: true, FormulaSource: "beam",
			})
			if err != nil {
				test.Fatal(err)
			}
			ctx := offlineEntityContext{DeviceID: deviceID, Session: sessionInfo{Username: "operator"}}
			record := offlineSyncRecord{EntityType: offlineEntityProductionRoll, ClientUUID: "record-parity-0001",
				RollCode: code, LeaseID: leaseID, Payload: payload}
			outcome, err := applyOfflineProductionRoll(application, ctx, record, strings.Repeat("a", 64))
			if err != nil || outcome.Status != scenario.status || (scenario.status == "rejected" && outcome.ErrorCode != "VALIDATION_FAILED") {
				test.Fatalf("unexpected sync result: %+v, %v", outcome, err)
			}
			expectedWeft := 20.0
			if scenario.status == "synced" {
				expectedWeft = 10
			}
			stock, err := application.readSalonMaterialStock(nil, "5", 21, "201")
			if err != nil || stock.weftBalance() != expectedWeft || stock.weftShortage != 0 {
				test.Fatalf("wrong stock: %+v, %v", stock, err)
			}
		})
	}
}

func TestOfflineSnapshotKeepsWeftPerMachineForTransferredBeam(t *testing.T) {
	application, cookie := newOfflineWeftTestApp(t)
	for _, statement := range []string{
		`INSERT INTO gere(id_gere,name_gere,shom_chelle_gere,machin_gere,tarikh_gere,chelle_id_gere)
			VALUES (2,'گره','201','6','1405/09/28',21)`,
		`INSERT INTO nakh_salon(shom_machin_nakh_salon,ham_nakh_salon,w_nakh_salon,shom_chelle_nakh_salon,
			mosh_name_nakh_salon,vor_khor_nakh_salon,nakh_name_nakh_salon,chelle_id_nakh_salon)
			VALUES ('6','W2',12,'201','مالک','vorud','نخ',21)`,
	} {
		if _, err := application.exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	snapshot := bootstrapWeftSnapshot(t, application, cookie, "device-beam-transfer")
	for _, want := range []struct {
		machine, batch string
		kg             float64
	}{{"5", "W1", 20}, {"6", "W2", 12}} {
		beam, found := snapshotChelleFor(snapshot, want.machine, 21)
		if !found || beam.WeftBalance != want.kg || len(beam.PodOptions) != 1 ||
			beam.PodOptions[0].Hambaft != want.batch || beam.PodOptions[0].Available != want.kg {
			t.Fatalf("wrong beam stock for machine %s: %+v", want.machine, snapshot.Chelles)
		}
	}
}

func TestOfflineReservationRefreshesBothBalancesAfterOnlineRoll(t *testing.T) {
	application, cookie := newOfflineWeftTestApp(t)
	const deviceID = "device-racing-snapshot"
	snapshot, err := application.buildOfflineSalonSnapshot(deviceID)
	if err != nil {
		t.Fatal(err)
	}
	requireStatus(t, postOnlineRoll(t, application, cookie, 20), http.StatusOK)
	if err := application.offlineReserveWeftSnapshot(&snapshot, deviceID); err != nil {
		t.Fatal(err)
	}
	beam, found := snapshotChelleFor(snapshot, "5", 21)
	if !found || beam.WarpBalance != 290 || beam.WeftBalance != 10 {
		t.Fatalf("inconsistent snapshot after online roll: %+v", beam)
	}
}

func TestOfflineInsufficientWarpMatchesOnlineAndPreservesStock(t *testing.T) {
	application, cookie := newOfflineWeftTestApp(t)
	if _, err := application.exec(`UPDATE chelle SET w_chelle=6.13 WHERE id_chelle=21`); err != nil {
		t.Fatal(err)
	}
	requireErrorContains(t, postOnlineRoll(t, application, cookie, 20), http.StatusConflict, "تار", "6.130")
	const deviceID = "device-low-warp"
	bootstrapWeftSnapshot(t, application, cookie, deviceID)
	leaseID, code := issueWeftLease(t, application, cookie, deviceID, 1)
	for _, uuid := range []string{"record-low-warp-1", "record-low-warp-1", "record-low-warp-2"} {
		result := syncOfflineRoll(t, application, cookie, deviceID, uuid, leaseID, code, 20)
		if result.Status != "rejected" || result.ErrorCode != "STOCK_INSUFFICIENT" ||
			!strings.Contains(result.ErrorMessage, "6.130") {
			t.Fatalf("incorrect warp rejection: %+v", result)
		}
	}
	stock, err := application.readSalonMaterialStock(nil, "5", 21, "201")
	if err != nil || math.Abs(stock.warpBalance-6.13) > salonWeftEpsilon ||
		stock.weftBalance() != 20 || lockedWeftFor(t, application, deviceID, "W1") != 20 {
		t.Fatalf("rejected attempts changed stock: %+v, %v", stock, err)
	}
}
