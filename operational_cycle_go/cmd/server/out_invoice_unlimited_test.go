package main

import (
	"fmt"
	"net/http"
	"testing"
)

func seedOutInvoiceTags(t *testing.T, a *app, kala string, start, count int) []string {
	t.Helper()
	codes := make([]string, 0, count)
	for i := 0; i < count; i++ {
		id := start + i
		if _, err := a.exec(`INSERT INTO salon (id_salon,metr_salon,w_salon,machin_salon,user_salon,tarikh_salon,kala_salon,ham_pod_salon,ham_chelle_salon,shom_chelle_salon) VALUES (?,?,?,?,?,?,?,?,?,?)`, id, 25.5, 7.2, "M-1", "operator", "1405/09/25", kala, "پود", "تار", "CH-TEST"); err != nil {
			t.Fatalf("seed salon %d: %v", id, err)
		}
		codes = append(codes, fmt.Sprintf("%d", id))
	}
	return codes
}

func TestOutInvoiceDirectAndEditMoreThan55Items(t *testing.T) {
	a, mux, employee := newLoadingTestApp(t)
	all := seedOutInvoiceTags(t, a, "پارچه تست", 1000, 130)
	first := all[:120]
	rec := loadingRequest(t, mux, http.MethodPost, "/api/out-invoice", employee, map[string]any{
		"invoice_no": "OUT-130", "sanad_no": "000130", "customer": "مشتری تست", "kala": "پارچه تست", "items": first,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("save 120 items: %d %s", rec.Code, rec.Body.String())
	}
	countInvoice := func(want int) {
		t.Helper()
		var count int
		if err := a.queryRow(`SELECT COUNT(*) FROM f_khor WHERE shom_f_khor=?`, "OUT-130").Scan(&count); err != nil || count != want {
			t.Fatalf("invoice rows: got %d want %d err=%v", count, want, err)
		}
	}
	countInvoice(120)

	rec = loadingRequest(t, mux, http.MethodPost, "/api/out-invoice", employee, map[string]any{
		"invoice_no": "OUT-130", "sanad_no": "000130", "customer": "مشتری تست", "kala": "پارچه تست", "items": all, "old_invoice_no": "OUT-130",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("edit to 130 items: %d %s", rec.Code, rec.Body.String())
	}
	countInvoice(130)
	var total int
	if err := a.queryRow(`SELECT COUNT(*) FROM f_khor`).Scan(&total); err != nil || total != 131 {
		t.Fatalf("unexpected total invoice rows: got %d want 131 err=%v", total, err)
	}
}

func TestOutInvoiceLoadingFinalizeMoreThan55Items(t *testing.T) {
	a, mux, employee := newLoadingTestApp(t)
	codes := seedOutInvoiceTags(t, a, "پارچه تست", 2000, 120)
	createdRec := loadingRequest(t, mux, http.MethodPost, "/api/out-invoice/loading", employee, map[string]any{
		"invoice_no": "OUT-200", "sanad_no": "000200", "customer": "مشتری تست", "kala": "پارچه تست",
	})
	if createdRec.Code != http.StatusOK {
		t.Fatalf("create loading session: %d %s", createdRec.Code, createdRec.Body.String())
	}
	token, _ := decodeLoadingResponse(t, createdRec)["token"].(string)
	if token == "" {
		t.Fatal("expected loading token")
	}
	for _, code := range codes {
		rec := loadingRequest(t, mux, http.MethodPost, "/api/loading/"+token+"/confirm", employee, map[string]string{"code": code})
		if rec.Code != http.StatusOK {
			t.Fatalf("confirm %s: %d %s", code, rec.Code, rec.Body.String())
		}
	}
	state := decodeLoadingResponse(t, loadingRequest(t, mux, http.MethodGet, "/api/loading/"+token, employee, nil))
	if state["totals"].(map[string]any)["count"] != float64(len(codes)) {
		t.Fatalf("unexpected loading totals: %#v", state)
	}
	finalRec := loadingRequest(t, mux, http.MethodPost, "/api/out-invoice", employee, map[string]any{
		"invoice_no": "OUT-200", "sanad_no": "000200", "customer": "مشتری تست", "kala": "پارچه تست",
		"items": codes, "loading_session_token": token,
	})
	if finalRec.Code != http.StatusOK {
		t.Fatalf("finalize 120 items: %d %s", finalRec.Code, finalRec.Body.String())
	}
	var count int
	if err := a.queryRow(`SELECT COUNT(*) FROM f_khor WHERE shom_f_khor=?`, "OUT-200").Scan(&count); err != nil || count != len(codes) {
		t.Fatalf("invoice rows: got %d want %d err=%v", count, len(codes), err)
	}
	closedRec := loadingRequest(t, mux, http.MethodGet, "/api/loading/"+token, employee, nil)
	if closedRec.Code != http.StatusGone {
		t.Fatalf("completed loading session must be closed: %d %s", closedRec.Code, closedRec.Body.String())
	}
}
