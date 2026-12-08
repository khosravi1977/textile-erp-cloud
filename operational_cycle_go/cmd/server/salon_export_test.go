package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestSalonExportIncludesRecordsBeyondListLimit(t *testing.T) {
	a, _, _ := newLoadingTestApp(t)
	if _, err := a.exec(`DELETE FROM salon`); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 205; i++ {
		if _, err := a.exec(`INSERT INTO salon (id_salon, machin_salon) VALUES (?, ?)`, i, fmt.Sprint(i)); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		path  string
		want  int
		first float64
		last  float64
	}{{"/api/salon", 200, 205, 6}, {"/api/salon?all=1", 205, 1, 205}} {
		w := httptest.NewRecorder()
		a.salon(w, httptest.NewRequest("GET", tc.path, nil))
		if w.Code != 200 {
			t.Fatalf("%s: status %d: %s", tc.path, w.Code, w.Body.String())
		}
		var rows []map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &rows); err != nil {
			t.Fatal(err)
		}
		if len(rows) != tc.want {
			t.Fatalf("%s: got %d rows, want %d", tc.path, len(rows), tc.want)
		}
		if rows[0]["id"] != tc.first || rows[len(rows)-1]["id"] != tc.last {
			t.Fatalf("%s: unexpected first and last IDs: %v, %v", tc.path, rows[0]["id"], rows[len(rows)-1]["id"])
		}
	}
	for _, test := range []struct {
		code   string
		status int
		ids    []int64
	}{
		{"1", http.StatusOK, []int64{1}},
		{" ۰۰۱ ", http.StatusOK, []int64{1}},
		{"٢", http.StatusOK, []int64{2}},
		{"999", http.StatusOK, nil},
		{"1 OR 1=1", http.StatusBadRequest, nil},
		{"", http.StatusBadRequest, nil},
	} {
		path := "/api/salon?all=1&roll_code=" + url.QueryEscape(test.code)
		response := httptest.NewRecorder()
		a.salon(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != test.status {
			t.Fatalf("%q: got status %d: %s", test.code, response.Code, response.Body.String())
		}
		if test.status != http.StatusOK {
			continue
		}
		var rows []struct{ ID int64 }
		if err := json.Unmarshal(response.Body.Bytes(), &rows); err != nil {
			t.Fatal(err)
		}
		if len(rows) != len(test.ids) || (len(rows) > 0 && rows[0].ID != test.ids[0]) {
			t.Fatalf("%q: got rows %+v, want IDs %v", test.code, rows, test.ids)
		}
	}
}

func TestSalonEditOfHistoricalRollUpdatesOutInvoice(t *testing.T) {
	application := newBeamFormulaTestApp(t)
	for _, query := range []string{
		`INSERT INTO kala_name (id_kala_name,name_kala_name) VALUES (1,'Fabric')`,
		`INSERT INTO chelle (id_chelle,shom_chelle,machin_chelle,hambaft_chelle,w_chelle) VALUES (1,'OLD','9','warp',50)`,
		`INSERT INTO salon (id_salon,tarikh_salon,metr_salon,w_salon,machin_salon,kala_salon,ham_pod_salon,ham_chelle_salon,shom_chelle_salon,chelle_id_salon,tar_percent_salon,pod_percent_salon) VALUES (1,'1405/01/01',30,10,'7','Fabric','weft','warp','OLD',1,62,38)`,
		`INSERT INTO f_khor (shom_f_khor,taghe_cod_f_khor) VALUES ('OUT-1','1')`,
		`INSERT INTO nakh_salon (shom_machin_nakh_salon,ham_nakh_salon,w_nakh_salon,shom_chelle_nakh_salon,chelle_id_nakh_salon) VALUES ('7','weft',10,'OLD',1)`,
	} {
		if _, err := application.exec(query); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, _, err := application.productionChelleInfo("7", 1, "OLD"); err == nil {
		t.Fatal("fixture must use a roll whose beam cannot be selected for new production")
	}
	lookup := httptest.NewRecorder()
	application.salonByPath(lookup, httptest.NewRequest(http.MethodGet, "/api/salon/pod-options/7/1?roll_id=1", nil))
	var pods struct{ Items []struct{ Hambaft string } }
	if err := json.Unmarshal(lookup.Body.Bytes(), &pods); lookup.Code != http.StatusOK || err != nil || len(pods.Items) != 1 || pods.Items[0].Hambaft != "weft" {
		t.Fatalf("historical weft options: %d %s", lookup.Code, lookup.Body.String())
	}
	session := httptest.NewRecorder()
	if err := application.createSession(session, httptest.NewRequest(http.MethodPost, "/api/login", nil), sessionInfo{UserID: 7, Username: "operator", Role: "manager"}); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		id      int64
		machine string
		status  int
	}{
		{1, "8", http.StatusBadRequest},
		{0, "7", http.StatusBadRequest},
		{999, "7", http.StatusNotFound},
		{1, "7", http.StatusOK},
	} {
		body := fmt.Appendf(nil, `{"id":%d,"metr":31,"weight":11.5,"machine":%q,"kala_id":1,"ham_pod":"weft","ham_chelle":"warp","shom_chelle":"OLD","chelle_id":1}`, test.id, test.machine)
		request := httptest.NewRequest(http.MethodPost, "/api/salon", bytes.NewReader(body))
		request.AddCookie(session.Result().Cookies()[0])
		response := httptest.NewRecorder()
		application.salon(response, request)
		if response.Code != test.status {
			t.Fatalf("roll %d / machine %s: status %d: %s", test.id, test.machine, response.Code, response.Body.String())
		}
	}
	items, _ := application.outInvoiceDetails("OUT-1")["items"].([]record)
	if len(items) != 1 || items[0]["metr"] != 31.0 || items[0]["weight"] != 11.5 || items[0]["shom_chelle"] != "OLD" {
		t.Fatalf("unexpected reloaded invoice items: %+v", items)
	}
	var tar, pod float64
	if err := application.queryRow(`SELECT tar_percent_salon,pod_percent_salon FROM salon WHERE id_salon=1`).Scan(&tar, &pod); err != nil || tar != 62 || pod != 38 {
		t.Fatalf("historical percentages changed: %v/%v (%v)", tar, pod, err)
	}
}
