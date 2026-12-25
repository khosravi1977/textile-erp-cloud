package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func newSupervisorSalonTestApp(t *testing.T) (*app, *http.ServeMux, string) {
	t.Helper()
	application := newBeamFormulaTestApp(t)
	var userID int64
	if err := application.queryRow(`SELECT id_user FROM users WHERE username='admin'`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	token := "supervisor-salOn-session"
	application.sessions[token] = sessionInfo{UserID: userID, Username: "admin", Role: "admin"}
	mux := http.NewServeMux()
	application.routes(mux)
	return application, mux, token
}

func seedSupervisorSalonFixture(t *testing.T, application *app) (kalaID int64) {
	t.Helper()
	if _, err := application.exec(`INSERT INTO kala_name (name_kala_name) VALUES ('پارچهٔ آزمایشی جوجو')`); err != nil {
		t.Fatal(err)
	}
	if err := application.queryRow(`SELECT id_kala_name FROM kala_name WHERE name_kala_name='پارچهٔ آزمایشی جوجو'`).Scan(&kalaID); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO chelle
		(id_chelle,tarikh_chelle,shom_chelle,nakh_chelle,w_chelle,pich_chelle,mosh_chelle,hambaft_chelle,machin_chelle)
		VALUES (301,'1405/10/01','CH-JOJO-301','نخ تار','200','چله‌پیچ آزمایشی','مشتری آزمایشی','هم‌بافت تار A','5')`); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO chelle_formul
		(chelle_id,machine,shom_chelle,kala_name,ham_chelle,ham_pod,tar_percent,pod_percent)
		VALUES (301,'5','CH-JOJO-301','پارچهٔ آزمایشی جوجو','هم‌بافت تار A','پود A',50,50)`); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO nakh_salon
		(tarikh_nakh_salon,shom_machin_nakh_salon,ham_nakh_salon,w_nakh_salon,shom_chelle_nakh_salon,mosh_name_nakh_salon,vor_khor_nakh_salon,nakh_name_nakh_salon,chelle_id_nakh_salon)
		VALUES ('1405/10/01','5','پود A',100,'CH-JOJO-301','مشتری آزمایشی','vorud','نخ پود A',301)`); err != nil {
		t.Fatal(err)
	}
	return kalaID
}

func supervisorSalonQuery(machine string, chelleID, kalaID int64, weight, tar, pod float64, confirmed bool) url.Values {
	values := url.Values{}
	values.Set("machine", machine)
	values.Set("chelle_id", strconv.FormatInt(chelleID, 10))
	values.Set("kala_id", strconv.FormatInt(kalaID, 10))
	values.Set("ham_chelle", "هم‌بافت تار A")
	values.Set("ham_pod", "پود A")
	values.Set("weight", strconv.FormatFloat(weight, 'f', -1, 64))
	values.Set("metr", "100")
	values.Set("tar_percent", strconv.FormatFloat(tar, 'f', -1, 64))
	values.Set("pod_percent", strconv.FormatFloat(pod, 'f', -1, 64))
	if confirmed {
		values.Set("formula_confirmed", "1")
	}
	return values
}

func getSupervisorSalonState(t *testing.T, mux *http.ServeMux, token string, values url.Values) (*httptest.ResponseRecorder, supervisorEvaluation) {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/api/operational-supervisor/salon-state?"+values.Encode(), nil)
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

func supervisorFindingByRule(evaluation supervisorEvaluation, ruleID string) (supervisorSalonNumber, bool) {
	for _, finding := range evaluation.Findings {
		if finding.RuleID == ruleID {
			return finding, true
		}
	}
	return supervisorSalonNumber{}, false
}

func TestSupervisorSalonStateAllowsReadyDraftWithoutWriting(t *testing.T) {
	application, mux, token := newSupervisorSalonTestApp(t)
	kalaID := seedSupervisorSalonFixture(t, application)
	var beforeSalon, beforeConsumption int
	if err := application.queryRow(`SELECT COUNT(*) FROM salon`).Scan(&beforeSalon); err != nil {
		t.Fatal(err)
	}
	if err := application.queryRow(`SELECT COUNT(*) FROM machine_consumption`).Scan(&beforeConsumption); err != nil {
		t.Fatal(err)
	}
	record, evaluation := getSupervisorSalonState(t, mux, token, supervisorSalonQuery("5", 301, kalaID, 10, 50, 50, true))
	if record.Code != http.StatusOK || !evaluation.Success {
		t.Fatalf("salon state failed: %d %s", record.Code, record.Body.String())
	}
	if evaluation.Mode != "guide" || evaluation.RuleSetVersion != supervisorGuideRuleSet || evaluation.Operation != "production_roll.create" {
		t.Fatalf("unexpected pilot metadata: %+v", evaluation)
	}
	if evaluation.GlobalStatus != "ALLOW" {
		t.Fatalf("ready draft status = %s, findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if len(evaluation.Steps) != 5 {
		t.Fatalf("expected 5 guide steps, got %d", len(evaluation.Steps))
	}
	if step := evaluation.Steps[supervisorStepIndex(evaluation.Steps, "ready")]; step.State != "current" {
		t.Fatalf("ready step = %+v", step)
	}
	if evaluation.AsOf == "" {
		t.Fatal("evaluation did not include as_of")
	}
	var afterSalon, afterConsumption int
	if err := application.queryRow(`SELECT COUNT(*) FROM salon`).Scan(&afterSalon); err != nil {
		t.Fatal(err)
	}
	if err := application.queryRow(`SELECT COUNT(*) FROM machine_consumption`).Scan(&afterConsumption); err != nil {
		t.Fatal(err)
	}
	if afterSalon != beforeSalon || afterConsumption != beforeConsumption {
		t.Fatalf("read-only evaluator changed rows: salon %d->%d, consumption %d->%d", beforeSalon, afterSalon, beforeConsumption, afterConsumption)
	}
}

func TestSupervisorSalonStateGuidesMaterialShortage(t *testing.T) {
	application, mux, token := newSupervisorSalonTestApp(t)
	kalaID := seedSupervisorSalonFixture(t, application)
	record, evaluation := getSupervisorSalonState(t, mux, token, supervisorSalonQuery("5", 301, kalaID, 500, 50, 50, true))
	if record.Code != http.StatusOK || evaluation.GlobalStatus != "GUIDE" {
		t.Fatalf("shortage status = %d %s", record.Code, record.Body.String())
	}
	warp, ok := supervisorFindingByRule(evaluation, "E-005")
	if !ok || warp.Decision != "GUIDE" || warp.Numbers["required"] != 250 || warp.Numbers["available"] != 200 || warp.Numbers["deficit"] != 50 {
		t.Fatalf("missing or wrong warp guidance: %+v", warp)
	}
	weft, ok := supervisorFindingByRule(evaluation, "E-006")
	if !ok || weft.NextAction == nil || weft.NextAction.Tab != "nakh-salon" || weft.Numbers["required"] != 250 || weft.Numbers["available"] != 100 {
		t.Fatalf("missing or wrong weft guidance: %+v", weft)
	}
}

func TestSupervisorSalonStateGuidesUnconfirmedFormula(t *testing.T) {
	application, mux, token := newSupervisorSalonTestApp(t)
	kalaID := seedSupervisorSalonFixture(t, application)
	record, evaluation := getSupervisorSalonState(t, mux, token, supervisorSalonQuery("5", 301, kalaID+999, 10, 50, 50, false))
	// The kala ID above is deliberately missing: the endpoint must not invent a formula for it.
	if record.Code != http.StatusOK || evaluation.GlobalStatus != "GUIDE" {
		t.Fatalf("invalid product status = %d %s", record.Code, record.Body.String())
	}
	if _, ok := supervisorFindingByRule(evaluation, "E-002"); !ok {
		t.Fatalf("invalid product did not produce E-002: %+v", evaluation.Findings)
	}

	record, evaluation = getSupervisorSalonState(t, mux, token, supervisorSalonQuery("5", 301, kalaID, 10, 50, 50, false))
	if record.Code != http.StatusOK || evaluation.GlobalStatus != "ALLOW" {
		t.Fatalf("saved configured formula should not require reconfirmation: %d %s findings=%+v", record.Code, record.Body.String(), evaluation.Findings)
	}
	if _, err := application.exec(`INSERT INTO kala_name (name_kala_name) VALUES ('پارچهٔ بی‌فرمول')`); err != nil {
		t.Fatal(err)
	}
	var newKalaID int64
	if err := application.queryRow(`SELECT id_kala_name FROM kala_name WHERE name_kala_name='پارچهٔ بی‌فرمول'`).Scan(&newKalaID); err != nil {
		t.Fatal(err)
	}
	record, evaluation = getSupervisorSalonState(t, mux, token, supervisorSalonQuery("5", 301, newKalaID, 10, 50, 50, false))
	if record.Code != http.StatusOK || evaluation.GlobalStatus != "GUIDE" {
		t.Fatalf("new formula status = %d %s", record.Code, record.Body.String())
	}
	if _, ok := supervisorFindingByRule(evaluation, "E-004"); !ok {
		t.Fatalf("new formula did not produce E-004: %+v", evaluation.Findings)
	}
}

func TestSupervisorSalonStateProtectsAccessAndMethod(t *testing.T) {
	application, mux, token := newSupervisorSalonTestApp(t)
	kalaID := seedSupervisorSalonFixture(t, application)
	values := supervisorSalonQuery("5", 301, kalaID, 10, 50, 50, true)

	record, _ := getSupervisorSalonState(t, mux, "", values)
	if record.Code != http.StatusUnauthorized {
		t.Fatalf("no-session status = %d %s", record.Code, record.Body.String())
	}
	if _, err := application.exec(`INSERT INTO users(username,password_hash,role,is_active) VALUES ('jojo-no-salon','unused','viewer',1)`); err != nil {
		t.Fatal(err)
	}
	var viewerID int64
	if err := application.queryRow(`SELECT id_user FROM users WHERE username='jojo-no-salon'`).Scan(&viewerID); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO user_menu_access(user_id,menu_key,has_access) VALUES (?, 'salon', 0)`, viewerID); err != nil {
		t.Fatal(err)
	}
	viewerToken := "supervisor-no-menu-session"
	application.sessions[viewerToken] = sessionInfo{UserID: viewerID, Username: "jojo-no-salon", Role: "viewer"}
	record, _ = getSupervisorSalonState(t, mux, viewerToken, values)
	if record.Code != http.StatusForbidden {
		t.Fatalf("viewer without salon access status = %d %s", record.Code, record.Body.String())
	}

	request := httptest.NewRequest(http.MethodPost, "/api/operational-supervisor/salon-state?"+values.Encode(), nil)
	request.AddCookie(&http.Cookie{Name: "operational_session", Value: token})
	methodRecord := httptest.NewRecorder()
	mux.ServeHTTP(methodRecord, request)
	if methodRecord.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST status = %d %s", methodRecord.Code, methodRecord.Body.String())
	}
}

func TestSupervisorSalonStateIsExplicitAboutUnsupportedEditAndUnknownFacts(t *testing.T) {
	application, mux, token := newSupervisorSalonTestApp(t)
	kalaID := seedSupervisorSalonFixture(t, application)
	values := supervisorSalonQuery("5", 301, kalaID, 10, 50, 50, true)
	values.Set("editing_id", "1")
	_, evaluation := getSupervisorSalonState(t, mux, token, values)
	if evaluation.GlobalStatus != "UNKNOWN" {
		t.Fatalf("edit status = %s, want UNKNOWN", evaluation.GlobalStatus)
	}
	if finding, ok := supervisorFindingByRule(evaluation, "PILOT-EDIT-001"); !ok || finding.Decision != "UNKNOWN" {
		t.Fatalf("missing explicit edit limitation: %+v", evaluation.Findings)
	}

	// A closed test database is a deterministic way to prove that a missing fact
	// does not become zero/ALLOW in the pure evaluator.
	if err := application.db.Close(); err != nil {
		t.Fatal(err)
	}
	draft, err := parseSupervisorSalonDraft(supervisorSalonQuery("5", 301, kalaID, 10, 50, 50, true))
	if err != nil {
		t.Fatal(err)
	}
	direct := application.evaluateSupervisorSalonSalon(context.Background(), draft)
	if direct.GlobalStatus != "UNKNOWN" {
		t.Fatalf("closed database status = %s, expected UNKNOWN; findings=%+v", direct.GlobalStatus, direct.Findings)
	}
}

func TestSupervisorSalonStateRefusesMalformedNumbers(t *testing.T) {
	_, mux, token := newSupervisorSalonTestApp(t)
	values := url.Values{"machine": {"5"}, "weight": {"not-a-number"}}
	record, _ := getSupervisorSalonState(t, mux, token, values)
	if record.Code != http.StatusBadRequest {
		t.Fatalf("malformed numeric status = %d %s", record.Code, record.Body.String())
	}
	if !strings.Contains(record.Body.String(), "معتبر نیست") {
		t.Fatalf("malformed numeric error was not explicit: %s", record.Body.String())
	}
}
