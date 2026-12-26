package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func postSupervisorEvaluate(t *testing.T, mux *http.ServeMux, token, surface string, draft any) (*httptest.ResponseRecorder, supervisorEvaluation) {
	t.Helper()
	body, err := json.Marshal(map[string]any{"surface": surface, "draft": draft})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/operational-supervisor/evaluate", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.AddCookie(&http.Cookie{Name: "operational_session", Value: token})
	}
	record := httptest.NewRecorder()
	mux.ServeHTTP(record, request)
	var evaluation supervisorEvaluation
	if record.Body.Len() > 0 {
		_ = json.Unmarshal(record.Body.Bytes(), &evaluation)
	}
	return record, evaluation
}

func insertCoachLookup(t *testing.T, application *app, table, idCol, nameCol, name string) int64 {
	t.Helper()
	result, err := application.exec(fmt.Sprintf(`INSERT INTO %s (%s) VALUES (?)`, table, nameCol), name)
	if err != nil {
		t.Fatal(err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func requireCoachStatus(t *testing.T, record *httptest.ResponseRecorder, evaluation supervisorEvaluation, want string) {
	t.Helper()
	if record.Code != http.StatusOK || !evaluation.Success || evaluation.GlobalStatus != want {
		t.Fatalf("status=%s want=%s http=%d body=%s", evaluation.GlobalStatus, want, record.Code, record.Body.String())
	}
}

func coachFindingByRule(evaluation supervisorEvaluation, ruleID string) (supervisorSalonNumber, bool) {
	return supervisorFindingByRule(evaluation, ruleID)
}

func rowCount(t *testing.T, application *app, table string) int {
	t.Helper()
	var count int
	if err := application.queryRow(`SELECT COUNT(*) FROM ` + table).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func hasCoachRule(evaluation supervisorEvaluation, ruleID string) bool {
	_, ok := supervisorFindingByRule(evaluation, ruleID)
	return ok
}

func TestSupervisorEvaluatePermissionsMethodsAndValidation(t *testing.T) {
	application, mux, token := newSupervisorSalonTestApp(t)
	if _, err := application.exec(`INSERT INTO users(username,password_hash,role,is_active) VALUES ('coach-viewer','unused','viewer',1)`); err != nil {
		t.Fatal(err)
	}
	var viewerID int64
	if err := application.queryRow(`SELECT id_user FROM users WHERE username='coach-viewer'`).Scan(&viewerID); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO user_menu_access(user_id,menu_key,has_access) VALUES (?, 'chelle', 0)`, viewerID); err != nil {
		t.Fatal(err)
	}
	viewerToken := "coach-viewer-session"
	application.sessions[viewerToken] = sessionInfo{UserID: viewerID, Username: "coach-viewer", Role: "viewer"}

	record, _ := postSupervisorEvaluate(t, mux, "", "chelle", supervisorChelleDraft{})
	if record.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous evaluate = %d %s", record.Code, record.Body.String())
	}
	record, _ = postSupervisorEvaluate(t, mux, viewerToken, "chelle", supervisorChelleDraft{})
	if record.Code != http.StatusForbidden {
		t.Fatalf("forbidden evaluate = %d %s", record.Code, record.Body.String())
	}
	record, _ = postSupervisorEvaluate(t, mux, token, "dashboard", supervisorChelleDraft{})
	if record.Code != http.StatusNotFound {
		t.Fatalf("non-live surface = %d %s", record.Code, record.Body.String())
	}
	request := httptest.NewRequest(http.MethodGet, "/api/operational-supervisor/evaluate", nil)
	request.AddCookie(&http.Cookie{Name: "operational_session", Value: token})
	record = httptest.NewRecorder()
	mux.ServeHTTP(record, request)
	if record.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET evaluate = %d %s", record.Code, record.Body.String())
	}
	badBody := bytes.NewBufferString(`{"surface":"chelle","draft":{"weight":"bad"}}`)
	request = httptest.NewRequest(http.MethodPost, "/api/operational-supervisor/evaluate", badBody)
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: "operational_session", Value: token})
	record = httptest.NewRecorder()
	mux.ServeHTTP(record, request)
	if record.Code != http.StatusBadRequest {
		t.Fatalf("bad draft = %d %s", record.Code, record.Body.String())
	}
}

func TestSupervisorEvaluateSalonUsesGraphEndpoint(t *testing.T) {
	application, mux, token := newSupervisorSalonTestApp(t)
	kalaID := seedSupervisorSalonFixture(t, application)
	draft := supervisorSalonDraft{
		Machine: "5", ChelleID: 301, ShomChelle: "CH-JOJO-301", KalaID: kalaID,
		HamChelle: "هم‌بافت تار A", HamPod: "پود A", Weight: 10, Metr: 100,
		TarPercent: 50, PodPercent: 50, FormulaConfirmed: true,
	}
	record, evaluation := postSupervisorEvaluate(t, mux, token, "salon", draft)
	requireCoachStatus(t, record, evaluation, "ALLOW")
	if evaluation.GraphVersion != "0.16.0" || evaluation.WorkflowID != "W-E01" ||
		evaluation.EvaluatorID != "evaluator:salon-state" || evaluation.RuleSetVersion != supervisorGuideRuleSet {
		t.Fatalf("salon graph metadata missing: %+v", evaluation)
	}
}
