package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func newLoadingTestApp(t *testing.T) (*app, *http.ServeMux, string) {
	t.Helper()
	t.Setenv("OPERATIONAL_ADMIN_PASSWORD", "test-admin-password")
	t.Setenv("LOADING_PUBLIC_BASE", "")
	db, err := sql.Open("sqlite", "file:loading-test-"+strings.ReplaceAll(t.Name(), "/", "-")+"?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	a := &app{db: db, dialect: "sqlite", dbLabel: "test", sessions: map[string]sessionInfo{}}
	if err := a.migrate(); err != nil {
		t.Fatal(err)
	}
	var userID int64
	if err := a.queryRow(`SELECT id_user FROM users WHERE username='admin'`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	sessionToken := "employee-session"
	a.sessions[sessionToken] = sessionInfo{UserID: userID, Username: "admin", Role: "admin"}
	if _, err := a.exec(`INSERT INTO salon (id_salon,metr_salon,w_salon,machin_salon,user_salon,tarikh_salon,kala_salon,ham_pod_salon,ham_chelle_salon,shom_chelle_salon) VALUES (101,52.5,18.2,'M-1','operator','1405/04/23','پارچه تست','پود 1','تار 1','CH-7')`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.exec(`INSERT INTO salon (id_salon,metr_salon,w_salon,machin_salon,user_salon,tarikh_salon,kala_salon,ham_pod_salon,ham_chelle_salon,shom_chelle_salon) VALUES (102,48,17.1,'M-2','operator','1405/04/23','کالای دیگر','پود 2','تار 2','CH-8')`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.exec(`INSERT INTO salon (id_salon,metr_salon,w_salon,machin_salon,user_salon,tarikh_salon,kala_salon,ham_pod_salon,ham_chelle_salon,shom_chelle_salon) VALUES (103,44,16.4,'M-3','operator','1405/04/23','پارچه تست','پود 3','تار 3','CH-9')`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.exec(`INSERT INTO f_khor (tarikh_f_khor,shom_f_khor,taghe_cod_f_khor,mosh_f_khor,shomare_sanad,kala_name_f_khor) VALUES ('1405/04/23','OUT-OLD','103','مشتری قبلی','000000','پارچه تست')`); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	a.routes(mux)
	return a, mux, sessionToken
}

func loadingRequest(t *testing.T, mux http.Handler, method, path, sessionToken string, payload any) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	if payload != nil {
		if err := json.NewEncoder(&body).Encode(payload); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &body)
	req.Host = "192.168.10.20:8091"
	req.Header.Set("Content-Type", "application/json")
	if sessionToken != "" {
		req.AddCookie(&http.Cookie{Name: "operational_session", Value: sessionToken})
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func decodeLoadingResponse(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	data := map[string]any{}
	if err := json.Unmarshal(rec.Body.Bytes(), &data); err != nil {
		t.Fatalf("decode response %d %q: %v", rec.Code, rec.Body.String(), err)
	}
	return data
}

func TestLoadingSessionScanConfirmAndFinalize(t *testing.T) {
	a, mux, employeeSession := newLoadingTestApp(t)
	createdRec := loadingRequest(t, mux, http.MethodPost, "/api/out-invoice/loading", employeeSession, map[string]any{
		"invoice_no": "OUT-100", "sanad_no": "000001", "customer": "مشتری تست", "kala": "پارچه تست",
	})
	if createdRec.Code != http.StatusOK {
		t.Fatalf("create session: %d %s", createdRec.Code, createdRec.Body.String())
	}
	created := decodeLoadingResponse(t, createdRec)
	token, _ := created["token"].(string)
	if token == "" {
		t.Fatal("expected loading token")
	}
	if got := created["url"]; got != "http://192.168.10.20:8091/module-login?module=operational&next="+url.QueryEscape("/operational/loading/"+token) {
		t.Fatalf("unexpected local loading URL: %v", got)
	}

	scanRec := loadingRequest(t, mux, http.MethodPost, "/api/loading/"+token+"/scan", employeeSession, map[string]string{"code": "101"})
	if scanRec.Code != http.StatusOK {
		t.Fatalf("scan: %d %s", scanRec.Code, scanRec.Body.String())
	}
	scan := decodeLoadingResponse(t, scanRec)
	item := scan["item"].(map[string]any)
	if item["matches"] != true || item["kala"] != "پارچه تست" {
		t.Fatalf("unexpected scan item: %#v", item)
	}

	mismatchRec := loadingRequest(t, mux, http.MethodPost, "/api/loading/"+token+"/scan", employeeSession, map[string]string{"code": "102"})
	mismatch := decodeLoadingResponse(t, mismatchRec)["item"].(map[string]any)
	if mismatch["matches"] != false {
		t.Fatalf("expected mismatch: %#v", mismatch)
	}
	mismatchConfirm := loadingRequest(t, mux, http.MethodPost, "/api/loading/"+token+"/confirm", employeeSession, map[string]string{"code": "102"})
	if mismatchConfirm.Code != http.StatusConflict {
		t.Fatalf("mismatched taghe must not confirm: %d %s", mismatchConfirm.Code, mismatchConfirm.Body.String())
	}

	confirmRec := loadingRequest(t, mux, http.MethodPost, "/api/loading/"+token+"/confirm", employeeSession, map[string]string{"code": "101"})
	if confirmRec.Code != http.StatusOK {
		t.Fatalf("confirm: %d %s", confirmRec.Code, confirmRec.Body.String())
	}
	repeatScan := loadingRequest(t, mux, http.MethodPost, "/api/loading/"+token+"/scan", employeeSession, map[string]string{"code": "101"})
	if repeatScan.Code != http.StatusConflict {
		t.Fatalf("duplicate scan in same invoice must be rejected: %d %s", repeatScan.Code, repeatScan.Body.String())
	}
	repeatConfirm := loadingRequest(t, mux, http.MethodPost, "/api/loading/"+token+"/confirm", employeeSession, map[string]string{"code": "101"})
	if repeatConfirm.Code != http.StatusConflict {
		t.Fatalf("duplicate confirm in same invoice must be rejected: %d %s", repeatConfirm.Code, repeatConfirm.Body.String())
	}
	oldInvoiceScan := loadingRequest(t, mux, http.MethodPost, "/api/loading/"+token+"/scan", employeeSession, map[string]string{"code": "103"})
	if oldInvoiceScan.Code != http.StatusConflict || !strings.Contains(oldInvoiceScan.Body.String(), "OUT-OLD") {
		t.Fatalf("taghe from another invoice must be rejected with invoice number: %d %s", oldInvoiceScan.Code, oldInvoiceScan.Body.String())
	}
	stateRec := loadingRequest(t, mux, http.MethodGet, "/api/loading/"+token, employeeSession, nil)
	state := decodeLoadingResponse(t, stateRec)
	if state["totals"].(map[string]any)["count"] != float64(1) {
		t.Fatalf("unexpected state: %#v", state)
	}

	finalRec := loadingRequest(t, mux, http.MethodPost, "/api/out-invoice", employeeSession, map[string]any{
		"invoice_no": "OUT-100", "sanad_no": "000001", "customer": "مشتری تست", "kala": "پارچه تست",
		"items": []string{"101"}, "loading_session_token": token,
	})
	if finalRec.Code != http.StatusOK {
		t.Fatalf("finalize invoice: %d %s", finalRec.Code, finalRec.Body.String())
	}
	var invoiceNo string
	if err := a.queryRow(`SELECT shom_f_khor FROM f_khor WHERE taghe_cod_f_khor='101'`).Scan(&invoiceNo); err != nil || invoiceNo != "OUT-100" {
		t.Fatalf("invoice not persisted: %q %v", invoiceNo, err)
	}
	closedRec := loadingRequest(t, mux, http.MethodGet, "/api/loading/"+token, employeeSession, nil)
	if closedRec.Code != http.StatusGone {
		t.Fatalf("completed session must be closed: %d %s", closedRec.Code, closedRec.Body.String())
	}
}

func TestLoadingPublicURLUsesPortalRootForLegacyConfiguredAPIBase(t *testing.T) {
	t.Setenv("LOADING_PUBLIC_BASE", "https://textile.62.60.204.237.nip.io/api/operational")
	req := httptest.NewRequest(http.MethodGet, "http://internal:8091/api/loading/test-token", nil)
	got := loadingPublicURL(req, "test-token")
	want := "https://textile.62.60.204.237.nip.io/module-login?module=operational&next=" +
		url.QueryEscape("/operational/loading/test-token")
	if got != want {
		t.Fatalf("unexpected public URL: got %q want %q", got, want)
	}
}

func TestLoadingPublicURLIgnoresInternalForwardedPrefix(t *testing.T) {
	t.Setenv("LOADING_PUBLIC_BASE", "")
	req := httptest.NewRequest(http.MethodGet, "http://internal:8091/api/loading/test-token", nil)
	req.Host = "textile.vioraapps.com"
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set("X-Forwarded-Prefix", "/api/operational")
	got := loadingPublicURL(req, "test-token")
	want := "https://textile.vioraapps.com/module-login?module=operational&next=" +
		url.QueryEscape("/operational/loading/test-token")
	if got != want {
		t.Fatalf("unexpected public URL: got %q want %q", got, want)
	}
}

func TestLoadingSessionRequiresEmployeeLogin(t *testing.T) {
	_, mux, employeeSession := newLoadingTestApp(t)
	createdRec := loadingRequest(t, mux, http.MethodPost, "/api/out-invoice/loading", employeeSession, map[string]any{
		"invoice_no": "OUT-101", "customer": "مشتری تست", "kala": "پارچه تست",
	})
	token := decodeLoadingResponse(t, createdRec)["token"].(string)
	unauthorized := loadingRequest(t, mux, http.MethodGet, "/api/loading/"+token, "", nil)
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("expected employee authentication, got %d", unauthorized.Code)
	}
}

func TestLoadingSessionRejectsItemsAlreadyInDesktopInvoice(t *testing.T) {
	_, mux, employeeSession := newLoadingTestApp(t)
	createdRec := loadingRequest(t, mux, http.MethodPost, "/api/out-invoice/loading", employeeSession, map[string]any{
		"invoice_no": "OUT-MANUAL", "sanad_no": "000002", "customer": "مشتری تست", "kala": "پارچه تست", "items": []string{"101"},
	})
	if createdRec.Code != http.StatusOK {
		t.Fatalf("create session with desktop item: %d %s", createdRec.Code, createdRec.Body.String())
	}
	token := decodeLoadingResponse(t, createdRec)["token"].(string)

	duplicateScan := loadingRequest(t, mux, http.MethodPost, "/api/loading/"+token+"/scan", employeeSession, map[string]string{"code": "101"})
	if duplicateScan.Code != http.StatusConflict {
		t.Fatalf("mobile must reject item already added on desktop: %d %s", duplicateScan.Code, duplicateScan.Body.String())
	}

	finalRec := loadingRequest(t, mux, http.MethodPost, "/api/out-invoice", employeeSession, map[string]any{
		"invoice_no": "OUT-MANUAL", "sanad_no": "000002", "customer": "مشتری تست", "kala": "پارچه تست",
		"items": []string{"101"}, "loading_session_token": token,
	})
	if finalRec.Code != http.StatusOK {
		t.Fatalf("desktop item reserved by loading session must finalize: %d %s", finalRec.Code, finalRec.Body.String())
	}
}


func TestLoadingSessionCancellationReleasesReservationAndRejectsLateConfirmation(t *testing.T) {
	a, mux, employeeSession := newLoadingTestApp(t)
	createdRec := loadingRequest(t, mux, http.MethodPost, "/api/out-invoice/loading", employeeSession, map[string]any{
		"invoice_no": "OUT-CANCEL-100", "sanad_no": "000010", "customer": "مشتری تست", "kala": "پارچه تست",
	})
	if createdRec.Code != http.StatusOK {
		t.Fatalf("create loading session: %d %s", createdRec.Code, createdRec.Body.String())
	}
	token := decodeLoadingResponse(t, createdRec)["token"].(string)

	confirmRec := loadingRequest(t, mux, http.MethodPost, "/api/loading/"+token+"/confirm", employeeSession, map[string]string{"code": "101"})
	if confirmRec.Code != http.StatusOK {
		t.Fatalf("confirm roll before cancellation: %d %s", confirmRec.Code, confirmRec.Body.String())
	}
	var reservations int
	if err := a.queryRow(`SELECT COUNT(*) FROM loading_reservations WHERE taghe_code='101'`).Scan(&reservations); err != nil || reservations != 1 {
		t.Fatalf("expected one active reservation before cancellation, count=%d err=%v", reservations, err)
	}

	cancelRec := loadingRequest(t, mux, http.MethodDelete, "/api/out-invoice/loading/"+token, employeeSession, nil)
	if cancelRec.Code != http.StatusOK {
		t.Fatalf("cancel loading session: %d %s", cancelRec.Code, cancelRec.Body.String())
	}
	var status string
	if err := a.queryRow(`SELECT status FROM loading_sessions WHERE token_hash=?`, loadingTokenHash(token)).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "cancelled" {
		t.Fatalf("loading session status after cancellation is %q, want cancelled", status)
	}
	if err := a.queryRow(`SELECT COUNT(*) FROM loading_reservations WHERE session_id=(SELECT id FROM loading_sessions WHERE token_hash=?)`, loadingTokenHash(token)).Scan(&reservations); err != nil || reservations != 0 {
		t.Fatalf("cancellation did not release all session reservations: count=%d err=%v", reservations, err)
	}

	lateConfirm := loadingRequest(t, mux, http.MethodPost, "/api/loading/"+token+"/confirm", employeeSession, map[string]string{"code": "101"})
	if lateConfirm.Code != http.StatusGone {
		t.Fatalf("confirmation after cancellation must return 410, got %d %s", lateConfirm.Code, lateConfirm.Body.String())
	}
	var invoiceRows int
	if err := a.queryRow(`SELECT COUNT(*) FROM f_khor WHERE taghe_cod_f_khor='101'`).Scan(&invoiceRows); err != nil {
		t.Fatal(err)
	}
	if invoiceRows != 0 {
		t.Fatalf("cancelled loading session unexpectedly created %d outgoing invoice rows", invoiceRows)
	}
}

func TestActiveLoadingSessionBlocksInvoiceDeletionUntilCancellation(t *testing.T) {
	a, mux, employeeSession := newLoadingTestApp(t)
	createdRec := loadingRequest(t, mux, http.MethodPost, "/api/out-invoice/loading", employeeSession, map[string]any{
		"invoice_no": "OUT-OLD", "sanad_no": "000010", "customer": "مشتری قبلی", "kala": "پارچه تست",
		"items": []string{"103"}, "old_invoice_no": "OUT-OLD",
	})
	if createdRec.Code != http.StatusOK {
		t.Fatalf("create loading session for existing invoice: %d %s", createdRec.Code, createdRec.Body.String())
	}
	token := decodeLoadingResponse(t, createdRec)["token"].(string)

	blockedDelete := loadingRequest(t, mux, http.MethodDelete, "/api/out-invoice/OUT-OLD", employeeSession, nil)
	if blockedDelete.Code != http.StatusConflict {
		t.Fatalf("active loading session must block invoice deletion: %d %s", blockedDelete.Code, blockedDelete.Body.String())
	}
	var invoiceRows int
	if err := a.queryRow(`SELECT COUNT(*) FROM f_khor WHERE shom_f_khor='OUT-OLD' AND taghe_cod_f_khor='103'`).Scan(&invoiceRows); err != nil || invoiceRows != 1 {
		t.Fatalf("blocked delete changed invoice rows: count=%d err=%v", invoiceRows, err)
	}

	cancelled := loadingRequest(t, mux, http.MethodDelete, "/api/out-invoice/loading/"+token, employeeSession, nil)
	if cancelled.Code != http.StatusOK {
		t.Fatalf("cancel active loading session: %d %s", cancelled.Code, cancelled.Body.String())
	}
	allowedDelete := loadingRequest(t, mux, http.MethodDelete, "/api/out-invoice/OUT-OLD", employeeSession, nil)
	if allowedDelete.Code != http.StatusOK {
		t.Fatalf("invoice deletion should be allowed after session cancellation: %d %s", allowedDelete.Code, allowedDelete.Body.String())
	}
	if err := a.queryRow(`SELECT COUNT(*) FROM f_khor WHERE shom_f_khor='OUT-OLD'`).Scan(&invoiceRows); err != nil || invoiceRows != 0 {
		t.Fatalf("cancelled invoice rows were not deleted: count=%d err=%v", invoiceRows, err)
	}
	stockRec := loadingRequest(t, mux, http.MethodGet, "/api/out-invoice/stock", employeeSession, nil)
	var stock []map[string]any
	if err := json.Unmarshal(stockRec.Body.Bytes(), &stock); stockRec.Code != http.StatusOK || err != nil {
		t.Fatalf("read stock after cancellation and delete: %d %s (%v)", stockRec.Code, stockRec.Body.String(), err)
	}
	found := false
	for _, item := range stock {
		if id, ok := item["id"].(float64); ok && id == 103 {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("roll 103 did not return to available stock after cancelled loading and invoice deletion")
	}
}

func TestCompletedLoadingInvoiceCannotBeEditedOrDeleted(t *testing.T) {
	a, mux, employeeSession := newLoadingTestApp(t)
	createdRec := loadingRequest(t, mux, http.MethodPost, "/api/out-invoice/loading", employeeSession, map[string]any{
		"invoice_no": "OUT-PHYSICAL-201", "sanad_no": "000020", "customer": "مشتری ارسال", "kala": "پارچه تست",
	})
	if createdRec.Code != http.StatusOK {
		t.Fatalf("create physical loading session: %d %s", createdRec.Code, createdRec.Body.String())
	}
	token := decodeLoadingResponse(t, createdRec)["token"].(string)
	confirmed := loadingRequest(t, mux, http.MethodPost, "/api/loading/"+token+"/confirm", employeeSession, map[string]string{"code": "101"})
	if confirmed.Code != http.StatusOK {
		t.Fatalf("confirm physically loaded roll: %d %s", confirmed.Code, confirmed.Body.String())
	}
	finalized := loadingRequest(t, mux, http.MethodPost, "/api/out-invoice", employeeSession, map[string]any{
		"invoice_no": "OUT-PHYSICAL-201", "sanad_no": "000020", "customer": "مشتری ارسال", "kala": "پارچه تست",
		"items": []string{"101"}, "loading_session_token": token,
	})
	if finalized.Code != http.StatusOK {
		t.Fatalf("finalize physical loading invoice: %d %s", finalized.Code, finalized.Body.String())
	}

	editRec := loadingRequest(t, mux, http.MethodPost, "/api/out-invoice", employeeSession, map[string]any{
		"invoice_no": "OUT-PHYSICAL-202", "old_invoice_no": "OUT-PHYSICAL-201",
		"sanad_no": "000021", "customer": "مشتری اصلاحی", "kala": "پارچه تست", "items": []string{"101"},
	})
	if editRec.Code != http.StatusConflict {
		t.Fatalf("completed physical-loading invoice must not be edited through ordinary invoice API: %d %s", editRec.Code, editRec.Body.String())
	}
	deleteRec := loadingRequest(t, mux, http.MethodDelete, "/api/out-invoice/OUT-PHYSICAL-201", employeeSession, nil)
	if deleteRec.Code != http.StatusConflict {
		t.Fatalf("completed physical-loading invoice must not be deleted: %d %s", deleteRec.Code, deleteRec.Body.String())
	}

	var invoiceRows, completedSessions int
	if err := a.queryRow(`SELECT COUNT(*) FROM f_khor WHERE shom_f_khor='OUT-PHYSICAL-201' AND taghe_cod_f_khor='101'`).Scan(&invoiceRows); err != nil || invoiceRows != 1 {
		t.Fatalf("physical dispatch invoice was changed by rejected mutations: rows=%d err=%v", invoiceRows, err)
	}
	if err := a.queryRow(`SELECT COUNT(*) FROM loading_sessions WHERE invoice_no='OUT-PHYSICAL-201' AND status='completed'`).Scan(&completedSessions); err != nil || completedSessions != 1 {
		t.Fatalf("completed loading history was not preserved: sessions=%d err=%v", completedSessions, err)
	}
	stockRec := loadingRequest(t, mux, http.MethodGet, "/api/out-invoice/stock", employeeSession, nil)
	var stock []map[string]any
	if err := json.Unmarshal(stockRec.Body.Bytes(), &stock); stockRec.Code != http.StatusOK || err != nil {
		t.Fatalf("read stock after rejected physical invoice mutations: %d %s (%v)", stockRec.Code, stockRec.Body.String(), err)
	}
	for _, item := range stock {
		if id, ok := item["id"].(float64); ok && id == 101 {
			t.Fatal("physically loaded roll 101 reappeared in saleable stock after rejected invoice mutations")
		}
	}
}

