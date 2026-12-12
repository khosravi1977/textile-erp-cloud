package main

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

func latestYarnReceiptID(t *testing.T, f operationalFixture) int64 {
	t.Helper()
	var id int64
	if err := f.app.queryRow("SELECT MAX(id_nakh_vor) FROM nakh_vor").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func latestYarnIssueID(t *testing.T, f operationalFixture) int64 {
	t.Helper()
	var id int64
	if err := f.app.queryRow("SELECT MAX(id_nakh_khor) FROM nakh_khor").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestNakhVorEditCannotReduceOrMoveConsumedReceipt(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 100)
	seedWarperExit(t, f, "نخ A", 60)
	id := latestYarnReceiptID(t, f)

	response := callOperationalJSON(t, f.app.nakhVor, http.MethodPost, "/api/nakh-vor", map[string]any{
		"id": id, "hambaft": "HB-1", "weight": 50, "mosh_id": f.ownerID, "nakh_id": f.yarnAID,
	})
	requireStatus(t, response, http.StatusConflict)

	var savedWeight float64
	if err := f.app.queryRow("SELECT w_vor_nakh_vor FROM nakh_vor WHERE id_nakh_vor=?", id).Scan(&savedWeight); err != nil {
		t.Fatal(err)
	}
	if savedWeight != 100 {
		t.Fatalf("blocked receipt edit changed its source row: weight=%.3f", savedWeight)
	}
	if got := f.app.warehouseYarnBalance("مالک الف", "HB-1", "نخ A", 0, 0); got != 40 {
		t.Fatalf("blocked receipt edit changed warehouse balance: got %.3f want 40", got)
	}

	response = callOperationalJSON(t, f.app.nakhVor, http.MethodPost, "/api/nakh-vor", map[string]any{
		"id": id, "hambaft": "HB-1", "weight": 100, "mosh_id": f.ownerID, "nakh_id": f.yarnBID,
	})
	requireStatus(t, response, http.StatusConflict)
	if got := f.app.warehouseYarnBalance("مالک الف", "HB-1", "نخ A", 0, 0); got != 40 {
		t.Fatalf("changing a consumed receipt's yarn key changed the original balance: %.3f", got)
	}
}

func TestNakhVorEditAllowsSafeUnusedReceiptCorrection(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 100)
	id := latestYarnReceiptID(t, f)
	response := callOperationalJSON(t, f.app.nakhVor, http.MethodPost, "/api/nakh-vor", map[string]any{
		"id": id, "hambaft": "HB-1", "weight": 80, "mosh_id": f.ownerID, "nakh_id": f.yarnAID,
	})
	requireStatus(t, response, http.StatusOK)
	if got := f.app.warehouseYarnBalance("مالک الف", "HB-1", "نخ A", 0, 0); got != 80 {
		t.Fatalf("safe receipt correction did not update the composite balance: got %.3f want 80", got)
	}
}

func TestNakhKhorEditPreservesReturnedChelleLineage(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 200)
	seedWarperExit(t, f, "نخ A", 100)
	seedChelle(t, f, "CH-EDIT-1", 80, f.beamID)
	id := latestYarnIssueID(t, f)

	payload := map[string]any{
		"id": id, "hambaft": "HB-1", "weight": 70, "mosh_name": "چله‌پیچ الف",
		"owner_mosh": "مالک الف", "nakh_name": "نخ A", "destination_type": "warper",
	}
	response := callOperationalJSON(t, f.app.nakhKhor, http.MethodPost, "/api/nakh-khor", payload)
	requireStatus(t, response, http.StatusConflict)

	var savedWeight float64
	if err := f.app.queryRow("SELECT ABS(w_vor_nakh_khor) FROM nakh_khor WHERE id_nakh_khor=?", id).Scan(&savedWeight); err != nil {
		t.Fatal(err)
	}
	if savedWeight != 100 {
		t.Fatalf("blocked issue edit changed its source row: weight=%.3f", savedWeight)
	}

	payload["weight"] = 90
	response = callOperationalJSON(t, f.app.nakhKhor, http.MethodPost, "/api/nakh-khor", payload)
	requireStatus(t, response, http.StatusOK)
	sent, returned := f.app.warperYarnAmounts("چله‌پیچ الف", "مالک الف", "HB-1", "نخ A", 0)
	if sent != 90 || returned != 80 {
		t.Fatalf("safe edit did not preserve returned-beam lineage: sent=%.3f returned=%.3f", sent, returned)
	}
}

func TestNakhKhorEditCannotChangeDestinationAfterChelleReturn(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 200)
	seedWarperExit(t, f, "نخ A", 100)
	seedChelle(t, f, "CH-EDIT-2", 80, f.beamID)
	id := latestYarnIssueID(t, f)
	response := callOperationalJSON(t, f.app.nakhKhor, http.MethodPost, "/api/nakh-khor", map[string]any{
		"id": id, "hambaft": "HB-1", "weight": 100, "mosh_name": "مصرف دیگر",
		"owner_mosh": "مالک الف", "nakh_name": "نخ A", "destination_type": "other",
	})
	requireStatus(t, response, http.StatusConflict)
	var destination string
	if err := f.app.queryRow("SELECT destination_type_nakh_khor FROM nakh_khor WHERE id_nakh_khor=?", id).Scan(&destination); err != nil {
		t.Fatal(err)
	}
	if destination != "warper" {
		t.Fatalf("blocked destination edit changed its source row: destination=%q", destination)
	}
}

func TestEmptyBeamDeleteValidatesIDAndAllowsUnreturnedExit(t *testing.T) {
	f := newOperationalFixture(t)
	exitID := seedBeamExit(t, f.app, f.beamID, f.warperID, "نورد آزمایشی")
	requireStatus(t, callOperationalJSON(t, f.app.emptyBeamOutByID, http.MethodDelete, "/api/empty-beam-out/not-a-number", nil), http.StatusBadRequest)
	requireStatus(t, callOperationalJSON(t, f.app.emptyBeamOutByID, http.MethodDelete, "/api/empty-beam-out/987654", nil), http.StatusNotFound)
	requireStatus(t, callOperationalJSON(t, f.app.emptyBeamOutByID, http.MethodDelete, fmt.Sprintf("/api/empty-beam-out/%d", exitID), nil), http.StatusOK)
	var rows int
	if err := f.app.queryRow("SELECT COUNT(*) FROM empty_beam_out WHERE id_empty_beam_out=?", exitID).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("unreturned outbound beam was not deleted: rows=%d err=%v", rows, err)
	}
}

func TestEmptyBeamDeleteAndRekeyAreBlockedAfterReturn(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 200)
	seedWarperExit(t, f, "نخ A", 100)
	seedChelle(t, f, "CH-BEAM-HISTORY", 80, f.beamID)
	var exitID int64
	if err := f.app.queryRow("SELECT MAX(id_empty_beam_out) FROM empty_beam_out").Scan(&exitID); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, callOperationalJSON(t, f.app.emptyBeamOutByID, http.MethodDelete, fmt.Sprintf("/api/empty-beam-out/%d", exitID), nil), http.StatusConflict)

	var otherBeamID int64
	if err := f.app.queryRow("SELECT id_kod_navard FROM kod_navard WHERE kod_kod_navard='نورد-۲'").Scan(&otherBeamID); err != nil {
		t.Fatal(err)
	}
	response := callOperationalJSON(t, f.app.emptyBeamOut, http.MethodPost, "/api/empty-beam-out", map[string]any{
		"id": exitID, "beam_id": otherBeamID, "warper_id": f.warperID, "description": "تغییر نورد پس از برگشت",
	})
	requireStatus(t, response, http.StatusConflict)

	response = callOperationalJSON(t, f.app.emptyBeamOut, http.MethodPost, "/api/empty-beam-out", map[string]any{
		"id": exitID, "beam_id": f.beamID, "warper_id": f.warperID, "description": "اصلاح توضیحات بدون تغییر مرجع",
	})
	requireStatus(t, response, http.StatusOK)
	var savedBeam string
	if err := f.app.queryRow("SELECT kod_navard FROM empty_beam_out WHERE id_empty_beam_out=?", exitID).Scan(&savedBeam); err != nil {
		t.Fatal(err)
	}
	if savedBeam != "نورد-۱" {
		t.Fatalf("blocked beam re-key changed historical reference: %q", savedBeam)
	}
}

func seedCompletedLoadingInvoice(t *testing.T, f operationalFixture, invoice string, rollID int64) {
	t.Helper()
	if _, err := f.app.exec(`INSERT INTO salon
		(id_salon,metr_salon,w_salon,machin_salon,user_salon,tarikh_salon,kala_salon,ham_pod_salon,ham_chelle_salon,shom_chelle_salon)
		VALUES (?,10,5,'M-1','admin','1405/01/01','پارچه تست','HB-1','HB-1','CH-1')`, rollID); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if _, err := f.app.exec(`INSERT INTO loading_sessions
		(id,token_hash,invoice_no,sanad_no,customer,kala,status,created_by,created_by_username,created_at,expires_at,completed_at)
		VALUES (?,?,?,'','مشتری الف','پارچه تست','completed',1,'admin',?,?,?)`,
		"completed-"+invoice, "hash-"+invoice, invoice,
		now.Format(time.RFC3339Nano), now.Add(time.Hour).Format(time.RFC3339Nano), now.Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.app.exec(`INSERT INTO loading_session_items(session_id,taghe_code,confirmed_by,confirmed_by_username,confirmed_at)
		VALUES (?,?,1,'admin',?)`, "completed-"+invoice, fmt.Sprint(rollID), now.Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.app.exec(`INSERT INTO f_khor(tarikh_f_khor,shom_f_khor,taghe_cod_f_khor,mosh_f_khor,kala_name_f_khor)
		VALUES ('1405/01/01',?,?, 'مشتری الف','پارچه تست')`, invoice, fmt.Sprint(rollID)); err != nil {
		t.Fatal(err)
	}
}

func TestCompletedLoadingHistoryBlocksInvoiceEditAndDelete(t *testing.T) {
	f := newOperationalFixture(t)
	seedCompletedLoadingInvoice(t, f, "INV-LOAD-HISTORY", 901)

	edit := callOperationalJSON(t, f.app.outInvoice, http.MethodPost, "/api/out-invoice", map[string]any{
		"invoice_no": "INV-LOAD-CHANGED", "old_invoice_no": "INV-LOAD-HISTORY",
		"sanad_no": "S-2", "customer": "مشتری الف", "kala": "پارچه تست", "items": []string{"901"},
	})
	requireStatus(t, edit, http.StatusConflict)

	deleted := callOperationalJSON(t, f.app.outInvoiceByPath, http.MethodDelete, "/api/out-invoice/INV-LOAD-HISTORY", nil)
	requireStatus(t, deleted, http.StatusConflict)
	requireStatus(t, callOperationalJSON(t, f.app.salonByPath, http.MethodDelete, "/api/salon/901", nil), http.StatusConflict)

	var invoiceRows, rollRows int
	if err := f.app.queryRow("SELECT COUNT(*) FROM f_khor WHERE shom_f_khor='INV-LOAD-HISTORY'").Scan(&invoiceRows); err != nil {
		t.Fatal(err)
	}
	if err := f.app.queryRow("SELECT COUNT(*) FROM salon WHERE id_salon=901").Scan(&rollRows); err != nil {
		t.Fatal(err)
	}
	if invoiceRows != 1 || rollRows != 1 {
		t.Fatalf("completed loading lineage changed: invoiceRows=%d rollRows=%d", invoiceRows, rollRows)
	}
}

func TestInvoiceWithoutCompletedLoadingHistoryCanBeDeleted(t *testing.T) {
	f := newOperationalFixture(t)
	if _, err := f.app.exec(`INSERT INTO salon
		(id_salon,metr_salon,w_salon,machin_salon,user_salon,tarikh_salon,kala_salon,ham_pod_salon,ham_chelle_salon,shom_chelle_salon)
		VALUES (902,10,5,'M-1','admin','1405/01/01','پارچه تست','HB-1','HB-1','CH-1')`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.app.exec(`INSERT INTO f_khor(tarikh_f_khor,shom_f_khor,taghe_cod_f_khor,mosh_f_khor,kala_name_f_khor)
		VALUES ('1405/01/01','INV-NO-LOAD','902','مشتری الف','پارچه تست')`); err != nil {
		t.Fatal(err)
	}
	requireStatus(t, callOperationalJSON(t, f.app.outInvoiceByPath, http.MethodDelete, "/api/out-invoice/INV-NO-LOAD", nil), http.StatusOK)
	var rows int
	if err := f.app.queryRow("SELECT COUNT(*) FROM f_khor WHERE shom_f_khor='INV-NO-LOAD'").Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("invoice without completed loading history was not deleted: rows=%d err=%v", rows, err)
	}
}

func TestChelleDeleteCannotEraseEmptyBeamReturnHistory(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 200)
	seedWarperExit(t, f, "نخ A", 100)
	chelleID := seedChelle(t, f, "CH-RETURN-LINK", 80, f.beamID)
	var exitID int64
	if err := f.app.queryRow("SELECT MAX(id_empty_beam_out) FROM empty_beam_out").Scan(&exitID); err != nil {
		t.Fatal(err)
	}

	requireStatus(t, callOperationalJSON(t, f.app.chelleByID, http.MethodDelete, fmt.Sprintf("/api/chelle/%d", chelleID), nil), http.StatusConflict)
	var chelleRows int
	if err := f.app.queryRow("SELECT COUNT(*) FROM chelle WHERE id_chelle=?", chelleID).Scan(&chelleRows); err != nil {
		t.Fatal(err)
	}
	if chelleRows != 1 {
		t.Fatalf("deleting the returned chelle removed the empty-beam history link: rows=%d", chelleRows)
	}
	tx, err := f.app.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	returned, err := f.app.emptyBeamHasReturn(tx, exitID)
	_ = tx.Rollback()
	if err != nil || !returned {
		t.Fatalf("returned empty-beam link was not preserved: returned=%v err=%v", returned, err)
	}
}

func TestCompletedLoadingHistoryStillBlocksRollDeleteAfterLegacyInvoiceDeletion(t *testing.T) {
	f := newOperationalFixture(t)
	seedCompletedLoadingInvoice(t, f, "INV-LEGACY-DELETED", 903)
	if _, err := f.app.exec("DELETE FROM f_khor WHERE shom_f_khor='INV-LEGACY-DELETED'"); err != nil {
		t.Fatal(err)
	}

	requireStatus(t, callOperationalJSON(t, f.app.salonByPath, http.MethodDelete, "/api/salon/903", nil), http.StatusConflict)

	var rollRows, invoiceRows, historyRows int
	if err := f.app.queryRow("SELECT COUNT(*) FROM salon WHERE id_salon=903").Scan(&rollRows); err != nil {
		t.Fatal(err)
	}
	if err := f.app.queryRow("SELECT COUNT(*) FROM f_khor WHERE shom_f_khor='INV-LEGACY-DELETED'").Scan(&invoiceRows); err != nil {
		t.Fatal(err)
	}
	if err := f.app.queryRow("SELECT COUNT(*) FROM loading_session_items WHERE session_id='completed-INV-LEGACY-DELETED'").Scan(&historyRows); err != nil {
		t.Fatal(err)
	}
	if rollRows != 1 || invoiceRows != 0 || historyRows != 1 {
		t.Fatalf("legacy completed-loading trace changed: rolls=%d invoices=%d history=%d", rollRows, invoiceRows, historyRows)
	}
}

func TestProductionWasteDeleteValidatesIDAndRebuildsMaterialConsumption(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 200)
	seedWarperExit(t, f, "نخ A", 100)
	chelleID := seedChelle(t, f, "CH-WASTE-DELETE", 80, f.beamID)
	assignChelle(t, f, chelleID, "M-1")
	requireStatus(t, callOperationalJSON(t, f.app.productionWaste, http.MethodPost, "/api/production-waste", map[string]any{
		"machine": "M-1", "chelle_id": chelleID, "shom_chelle": "CH-WASTE-DELETE",
		"waste_type": "tar", "weight": 2, "reason": "پارگی تار", "corrective_action": "تنظیم کشش",
	}), http.StatusOK)
	var wasteID int64
	if err := f.app.queryRow("SELECT MAX(id_waste) FROM production_waste").Scan(&wasteID); err != nil {
		t.Fatal(err)
	}

	requireStatus(t, callOperationalJSON(t, f.app.productionWasteByID, http.MethodDelete, "/api/production-waste/not-a-number", nil), http.StatusBadRequest)
	requireStatus(t, callOperationalJSON(t, f.app.productionWasteByID, http.MethodDelete, "/api/production-waste/987654", nil), http.StatusNotFound)
	requireStatus(t, callOperationalJSON(t, f.app.productionWasteByID, http.MethodDelete, fmt.Sprintf("/api/production-waste/%d", wasteID), nil), http.StatusOK)

	var rows int
	if err := f.app.queryRow("SELECT COUNT(*) FROM production_waste WHERE id_waste=?", wasteID).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("waste row was not deleted: rows=%d err=%v", rows, err)
	}
	status, err := f.app.activeMachineStatus()
	if err != nil || len(status) != 1 {
		t.Fatalf("machine status failed after waste delete: err=%v rows=%#v", err, status)
	}
	if status[0]["actual_waste"].(float64) != 0 {
		t.Fatalf("material consumption did not rebuild after waste deletion: %#v", status[0])
	}
}

func TestGereDeleteValidatesIDAndRestoresMachineAssignment(t *testing.T) {
	f := newOperationalFixture(t)
	seedYarnInbound(t, f, f.yarnAID, 200)
	seedWarperExit(t, f, "نخ A", 100)
	chelleID := seedChelle(t, f, "CH-GERE-DELETE", 80, f.beamID)
	assignChelle(t, f, chelleID, "M-1")
	var gereID int64
	if err := f.app.queryRow("SELECT MAX(id_gere) FROM gere").Scan(&gereID); err != nil {
		t.Fatal(err)
	}

	requireStatus(t, callOperationalJSON(t, f.app.gereByID, http.MethodDelete, "/api/gere/not-a-number", nil), http.StatusBadRequest)
	requireStatus(t, callOperationalJSON(t, f.app.gereByID, http.MethodDelete, "/api/gere/987654", nil), http.StatusNotFound)
	requireStatus(t, callOperationalJSON(t, f.app.gere, http.MethodPost, "/api/gere", map[string]any{
		"id": 987654, "gerezan_id": f.tierID, "chelle_id": chelleID, "machine": "M-2",
	}), http.StatusNotFound)
	var machineAfterRejectedEdit string
	if err := f.app.queryRow("SELECT COALESCE(machin_chelle,'') FROM chelle WHERE id_chelle=?", chelleID).Scan(&machineAfterRejectedEdit); err != nil {
		t.Fatal(err)
	}
	if machineAfterRejectedEdit != "M-1" {
		t.Fatalf("missing gere edit mutated the current beam assignment: %q", machineAfterRejectedEdit)
	}
	requireStatus(t, callOperationalJSON(t, f.app.gereByID, http.MethodDelete, fmt.Sprintf("/api/gere/%d", gereID), nil), http.StatusOK)

	var gereRows int
	if err := f.app.queryRow("SELECT COUNT(*) FROM gere WHERE id_gere=?", gereID).Scan(&gereRows); err != nil || gereRows != 0 {
		t.Fatalf("gere assignment row was not deleted: rows=%d err=%v", gereRows, err)
	}
	var activeMachine string
	if err := f.app.queryRow("SELECT COALESCE(machin_chelle,'') FROM chelle WHERE id_chelle=?", chelleID).Scan(&activeMachine); err != nil {
		t.Fatal(err)
	}
	if activeMachine != "" {
		t.Fatalf("machine assignment was not recalculated after deleting its latest gere row: %q", activeMachine)
	}
}

func TestNewInvoiceCannotReuseNumberWithLegacyCompletedLoadingHistory(t *testing.T) {
	f := newOperationalFixture(t)
	seedCompletedLoadingInvoice(t, f, "INV-REUSE-LOAD-HISTORY", 905)
	if _, err := f.app.exec("DELETE FROM f_khor WHERE shom_f_khor='INV-REUSE-LOAD-HISTORY'"); err != nil {
		t.Fatal(err)
	}

	response := callOperationalJSON(t, f.app.outInvoice, http.MethodPost, "/api/out-invoice", map[string]any{
		"invoice_no": "INV-REUSE-LOAD-HISTORY", "sanad_no": "S-NEW",
		"customer": "مشتری الف", "kala": "پارچه تست", "items": []string{"905"},
	})
	requireStatus(t, response, http.StatusConflict)

	var invoiceRows, historyRows int
	if err := f.app.queryRow("SELECT COUNT(*) FROM f_khor WHERE shom_f_khor='INV-REUSE-LOAD-HISTORY'").Scan(&invoiceRows); err != nil {
		t.Fatal(err)
	}
	if err := f.app.queryRow("SELECT COUNT(*) FROM loading_session_items WHERE session_id='completed-INV-REUSE-LOAD-HISTORY'").Scan(&historyRows); err != nil {
		t.Fatal(err)
	}
	if invoiceRows != 0 || historyRows != 1 {
		t.Fatalf("attempt to reuse a historical invoice number changed records: invoices=%d history=%d", invoiceRows, historyRows)
	}
}
