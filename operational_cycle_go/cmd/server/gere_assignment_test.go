package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func decodeRecordList(t *testing.T, body []byte) []map[string]any {
	t.Helper()
	var rows []map[string]any
	if err := json.Unmarshal(body, &rows); err != nil {
		t.Fatalf("invalid list response: %v: %s", err, string(body))
	}
	return rows
}

func recordIDs(rows []map[string]any) map[int64]bool {
	ids := map[int64]bool{}
	for _, row := range rows {
		if value, ok := row["id"].(float64); ok {
			ids[int64(value)] = true
		}
	}
	return ids
}

func TestGereRejectsAlreadyKnottedChelleOnAnotherMachine(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 400)
	seedWarperExit(t, f, "نخ A", 350)
	first := seedChelle(t, f, "CH-1", 50, f.beamID)
	second := seedChelle(t, f, "CH-2", 50, f.beamID)
	third := seedChelle(t, f, "CH-3", 50, f.beamID)

	assignChelle(t, f, first, "15")
	assignChelle(t, f, second, "15")

	var active string
	if err := f.app.queryRow(`SELECT COALESCE(machin_chelle,'') FROM chelle WHERE id_chelle=?`, first).Scan(&active); err != nil || active != "" {
		t.Fatalf("first chelle should be inactive after newer knot on same machine: active=%q err=%v", active, err)
	}

	availableResponse := callOperationalJSON(t, f.app.gere, http.MethodGet, "/api/gere?available=1", nil)
	requireStatus(t, availableResponse, http.StatusOK)
	available := recordIDs(decodeRecordList(t, availableResponse.Body.Bytes()))
	if available[first] || available[second] {
		t.Fatalf("already knotted chelles must not be offered again: first=%v second=%v", available[first], available[second])
	}
	if !available[third] {
		t.Fatal("never-knotted chelle must remain available")
	}

	rejected := callOperationalJSON(t, f.app.gere, http.MethodPost, "/api/gere", map[string]any{
		"gerezan_id": f.tierID, "chelle_id": first, "machine": "13",
	})
	requireStatus(t, rejected, http.StatusBadRequest)
	if !strings.Contains(rejected.Body.String(), "قبلاً روی ماشین 15") {
		t.Fatalf("unexpected rejection message: %s", rejected.Body.String())
	}
	var firstLinks, machine13Links int
	if err := f.app.queryRow(`SELECT COUNT(*) FROM gere WHERE chelle_id_gere=?`, first).Scan(&firstLinks); err != nil || firstLinks != 1 {
		t.Fatalf("conflicting knot was persisted: count=%d err=%v", firstLinks, err)
	}
	if err := f.app.queryRow(`SELECT COUNT(*) FROM gere WHERE machin_gere='13'`).Scan(&machine13Links); err != nil || machine13Links != 0 {
		t.Fatalf("rejected machine received a knot record: count=%d err=%v", machine13Links, err)
	}
}

func TestGereAllowsMovingCurrentRecordButNotReusingOldMachine(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 300)
	seedWarperExit(t, f, "نخ A", 250)
	chelleID := seedChelle(t, f, "CH-MOVE", 60, f.beamID)
	newer := seedChelle(t, f, "CH-NEWER", 60, f.beamID)

	assignChelle(t, f, chelleID, "15")
	var linkID int64
	if err := f.app.queryRow(`SELECT id_gere FROM gere WHERE chelle_id_gere=? ORDER BY id_gere DESC LIMIT 1`, chelleID).Scan(&linkID); err != nil {
		t.Fatal(err)
	}
	response := callOperationalJSON(t, f.app.gere, http.MethodPost, "/api/gere", map[string]any{
		"id": linkID, "gerezan_id": f.tierID, "chelle_id": chelleID, "machine": "13",
	})
	requireStatus(t, response, http.StatusOK)
	var active13, active15 int
	_ = f.app.queryRow(`SELECT COUNT(*) FROM chelle WHERE id_chelle=? AND machin_chelle='13'`, chelleID).Scan(&active13)
	_ = f.app.queryRow(`SELECT COUNT(*) FROM chelle WHERE machin_chelle='15'`).Scan(&active15)
	if active13 != 1 || active15 != 0 {
		t.Fatalf("record move did not update active machine: active13=%d active15=%d", active13, active15)
	}

	assignChelle(t, f, newer, "13")
	rejected := callOperationalJSON(t, f.app.gere, http.MethodPost, "/api/gere", map[string]any{
		"gerezan_id": f.tierID, "chelle_id": chelleID, "machine": "15",
	})
	requireStatus(t, rejected, http.StatusBadRequest)
	if !strings.Contains(rejected.Body.String(), "قبلاً روی ماشین 13") {
		t.Fatalf("unexpected rejection message: %s", rejected.Body.String())
	}

	assignChelle(t, f, chelleID, "13")
	response = callOperationalJSON(t, f.app.gere, http.MethodPost, "/api/gere", map[string]any{
		"id": linkID, "gerezan_id": f.tierID, "chelle_id": chelleID, "machine": "13",
	})
	requireStatus(t, response, http.StatusOK)
	var sameMachineLinks int
	if err := f.app.queryRow(`SELECT COUNT(*) FROM gere WHERE chelle_id_gere=? AND machin_gere='13'`, chelleID).Scan(&sameMachineLinks); err != nil || sameMachineLinks != 2 {
		t.Fatalf("same-machine knots/edits were not preserved: count=%d err=%v", sameMachineLinks, err)
	}
	var oldMachineLinks int
	if err := f.app.queryRow(`SELECT COUNT(*) FROM gere WHERE chelle_id_gere=? AND machin_gere='15'`, chelleID).Scan(&oldMachineLinks); err != nil || oldMachineLinks != 0 {
		t.Fatalf("old machine record should be moved, not duplicated: count=%d err=%v", oldMachineLinks, err)
	}
}

func TestGereRejectsLegacyUnlinkedKnotByChelleNumber(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 200)
	seedWarperExit(t, f, "نخ A", 150)
	chelleID := seedChelle(t, f, "CH-LEGACY", 60, f.beamID)
	if _, err := f.app.exec(`INSERT INTO gere(name_gere,shom_chelle_gere,machin_gere,tarikh_gere) VALUES('legacy','CH-LEGACY','12','1405/09/14')`); err != nil {
		t.Fatal(err)
	}

	availableResponse := callOperationalJSON(t, f.app.gere, http.MethodGet, "/api/gere?available=1", nil)
	requireStatus(t, availableResponse, http.StatusOK)
	if recordIDs(decodeRecordList(t, availableResponse.Body.Bytes()))[chelleID] {
		t.Fatal("chelle with legacy unlinked gere record must not be offered as available")
	}

	rejected := callOperationalJSON(t, f.app.gere, http.MethodPost, "/api/gere", map[string]any{
		"gerezan_id": f.tierID, "chelle_id": chelleID, "machine": "14",
	})
	requireStatus(t, rejected, http.StatusBadRequest)
	if !strings.Contains(rejected.Body.String(), "قبلاً روی ماشین 12") {
		t.Fatalf("unexpected rejection message: %s", rejected.Body.String())
	}

	assignChelle(t, f, chelleID, "12")
}

func TestChelleListShowsLatestGereMachineForInactiveChelle(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 300)
	seedWarperExit(t, f, "نخ A", 250)
	first := seedChelle(t, f, "CH-OLD", 50, f.beamID)
	second := seedChelle(t, f, "CH-NEW", 50, f.beamID)
	assignChelle(t, f, first, "15")
	assignChelle(t, f, second, "15")

	var storedActive string
	if err := f.app.queryRow(`SELECT COALESCE(machin_chelle,'') FROM chelle WHERE id_chelle=?`, first).Scan(&storedActive); err != nil || storedActive != "" {
		t.Fatalf("active machine column should stay empty for the replaced chelle: %q (%v)", storedActive, err)
	}

	response := callOperationalJSON(t, f.app.chelle, http.MethodGet, "/api/chelle", nil)
	requireStatus(t, response, http.StatusOK)
	machines := map[int64]string{}
	for _, row := range decodeRecordList(t, response.Body.Bytes()) {
		id, _ := row["id"].(float64)
		machine, _ := row["machine"].(string)
		machines[int64(id)] = machine
	}
	if machines[first] != "15" || machines[second] != "15" {
		t.Fatalf("chelle list should fall back to the latest knot machine: first=%q second=%q", machines[first], machines[second])
	}
}
