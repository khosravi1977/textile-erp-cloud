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
		`INSERT INTO chelle(id_chelle,shom_chelle,machin_chelle,hambaft_chelle) VALUES (1,'3709','13','warp'),(2,'3709','','warp')`,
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
