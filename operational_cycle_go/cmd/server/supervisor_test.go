package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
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
	values.Set("shom_chelle", "CH-JOJO-301")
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

func supervisorSalonStepStates(evaluation supervisorEvaluation) string {
	states := make([]string, 0, len(evaluation.Steps))
	for _, step := range evaluation.Steps {
		states = append(states, step.State)
	}
	return strings.Join(states, ",")
}

func supervisorSalonEditDraft(machine string, chelleID, kalaID int64, weight, tar, pod float64) supervisorSalonDraft {
	return supervisorSalonDraft{
		Machine: machine, ChelleID: chelleID, ShomChelle: "CH-JOJO-301",
		KalaID: kalaID, HamChelle: "هم‌بافت تار A", HamPod: "پود A",
		Weight: weight, Metr: 100, TarPercent: tar, PodPercent: pod, FormulaConfirmed: true,
	}
}

func insertSupervisorSalonRow(t *testing.T, application *app, id int64, weight float64, pod string) {
	t.Helper()
	if _, err := application.exec(`INSERT INTO salon
		(id_salon,metr_salon,w_salon,machin_salon,user_salon,tarikh_salon,kala_salon,ham_pod_salon,ham_chelle_salon,shom_chelle_salon,chelle_id_salon,tar_percent_salon,pod_percent_salon)
		VALUES (?,100,?,'5','admin','1405/10/01','پارچهٔ آزمایشی جوجو',?,'هم‌بافت تار A','CH-JOJO-301',301,50,50)`, id, weight, pod); err != nil {
		t.Fatal(err)
	}
}

func seedSupervisorSalonEditRow(t *testing.T, application *app, weight float64) int64 {
	t.Helper()
	const rowID = int64(501)
	insertSupervisorSalonRow(t, application, rowID, weight, "پود A")
	return rowID
}

func supervisorSalonRowSnapshot(t *testing.T, application *app, id int64) string {
	t.Helper()
	var metr, weight, tar, pod float64
	var chelleID int64
	var machine, user, tarikh, kala, hamPod, hamChelle, shom string
	if err := application.queryRow(`SELECT COALESCE(metr_salon,0),COALESCE(w_salon,0),COALESCE(machin_salon,''),
		COALESCE(user_salon,''),COALESCE(tarikh_salon,''),COALESCE(kala_salon,''),COALESCE(ham_pod_salon,''),
		COALESCE(ham_chelle_salon,''),COALESCE(shom_chelle_salon,''),COALESCE(chelle_id_salon,0),
		COALESCE(tar_percent_salon,0),COALESCE(pod_percent_salon,0)
		FROM salon WHERE id_salon=?`, id).
		Scan(&metr, &weight, &machine, &user, &tarikh, &kala, &hamPod, &hamChelle, &shom, &chelleID, &tar, &pod); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("metr=%v weight=%v machine=%s user=%s tarikh=%s kala=%s pod=%s hamchelle=%s shom=%s chelleID=%d tar=%v podpct=%v",
		metr, weight, machine, user, tarikh, kala, hamPod, hamChelle, shom, chelleID, tar, pod)
}

func supervisorSalonFixtureCounts(t *testing.T, application *app) string {
	t.Helper()
	parts := make([]string, 0, 5)
	for _, table := range []string{"salon", "machine_consumption", "chelle_formul", "nakh_salon", "offline_weft_reservations"} {
		var count int
		if err := application.queryRow(`SELECT COUNT(*) FROM ` + table).Scan(&count); err != nil {
			t.Fatal(err)
		}
		parts = append(parts, fmt.Sprintf("%s=%d", table, count))
	}
	return strings.Join(parts, ",")
}

func supervisorSalonFormulaSnapshot(t *testing.T, application *app, chelleID int64) string {
	t.Helper()
	var count int
	var tar, pod float64
	if err := application.queryRow(`SELECT COUNT(*),COALESCE(MAX(tar_percent),0),COALESCE(MAX(pod_percent),0)
		FROM chelle_formul WHERE chelle_id=?`, chelleID).Scan(&count, &tar, &pod); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("count=%d tar=%v pod=%v", count, tar, pod)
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

func TestSupervisorSalonEvaluateNormalizesMachineDigitsLikeSalon(t *testing.T) {
	application, mux, token := newSupervisorSalonTestApp(t)
	kalaID := seedSupervisorSalonFixture(t, application)
	rowID := seedSupervisorSalonEditRow(t, application, 10)
	beforeCounts := supervisorSalonFixtureCounts(t, application)

	// The JSON evaluate route skips parseSupervisorSalonDraft(), so the
	// evaluator itself must apply salon()'s machineDigits() to the three
	// chelle-related text fields before comparing or looking up a formula.
	for _, tc := range []struct {
		name   string
		shom   string
		editID int64
		op     string
	}{
		{"create with Persian digits", " CH-JOJO-۳۰۱ ", 0, "production_roll.create"},
		{"create with Arabic-Indic digits", "\tCH-JOJO-٣٠١\n", 0, "production_roll.create"},
		{"edit with Persian digits", " CH-JOJO-۳۰۱ ", rowID, "production_roll.update"},
		{"edit with Arabic-Indic digits", "\tCH-JOJO-٣٠١\n", rowID, "production_roll.update"},
	} {
		draft := supervisorSalonEditDraft("5", 301, kalaID, 10, 50, 50)
		draft.ID = tc.editID
		draft.ShomChelle = tc.shom
		draft.HamChelle = " هم‌بافت تار A "
		draft.HamPod = " پود A "
		record, evaluation := postSupervisorEvaluate(t, mux, token, "salon", draft)
		if record.Code != http.StatusOK || evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != tc.op {
			t.Fatalf("%s: should normalise digits and whitespace like salon(): %d %s findings=%+v",
				tc.name, record.Code, record.Body.String(), evaluation.Findings)
		}
	}

	if after := supervisorSalonFixtureCounts(t, application); after != beforeCounts {
		t.Fatalf("digit-normalising evaluations changed row counts: before=%s after=%s", beforeCounts, after)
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

func TestSupervisorSalonStateGuidesMissingEditAndUnknownFacts(t *testing.T) {
	application, mux, token := newSupervisorSalonTestApp(t)
	kalaID := seedSupervisorSalonFixture(t, application)
	values := supervisorSalonQuery("5", 301, kalaID, 10, 50, 50, true)
	values.Set("editing_id", "1")
	record, evaluation := getSupervisorSalonState(t, mux, token, values)
	if record.Code != http.StatusOK || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "production_roll.update" {
		t.Fatalf("missing edit status = %d %s", record.Code, record.Body.String())
	}
	if finding, ok := supervisorFindingByRule(evaluation, "E-002"); !ok || finding.Decision != "GUIDE" || finding.ReasonCode != "NOT_FOUND" {
		t.Fatalf("missing edit target was not guided: %+v", evaluation.Findings)
	}
	if _, ok := supervisorFindingByRule(evaluation, "PILOT-EDIT-001"); ok {
		t.Fatalf("edit-aware guide still carries the old edit limitation: %+v", evaluation.Findings)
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

func newSupervisorSalonEditFixture(t *testing.T) (*app, *http.ServeMux, string, int64, int64) {
	t.Helper()
	application, mux, token := newSupervisorSalonTestApp(t)
	kalaID := seedSupervisorSalonFixture(t, application)
	rowID := seedSupervisorSalonEditRow(t, application, 10)
	return application, mux, token, kalaID, rowID
}

func TestSupervisorSalonEditAllowsExistingRowWithoutWriting(t *testing.T) {
	application, mux, token := newSupervisorSalonTestApp(t)
	kalaID := seedSupervisorSalonFixture(t, application)
	rowID := seedSupervisorSalonEditRow(t, application, 10)
	beforeCounts := supervisorSalonFixtureCounts(t, application)
	beforeRow := supervisorSalonRowSnapshot(t, application, rowID)
	beforeFormula := supervisorSalonFormulaSnapshot(t, application, 301)

	// A provided valid formula would be upserted by salon() on a real edit.
	// The evaluator must leave chelle_formul and every stock source untouched.
	values := supervisorSalonQuery("5", 301, kalaID, 12, 60, 40, true)
	values.Set("editing_id", strconv.FormatInt(rowID, 10))
	record, evaluation := getSupervisorSalonState(t, mux, token, values)
	if record.Code != http.StatusOK || !evaluation.Success || evaluation.GlobalStatus != "ALLOW" ||
		evaluation.Operation != "production_roll.update" {
		t.Fatalf("edit state: %d %s", record.Code, record.Body.String())
	}
	if len(evaluation.Findings) != 0 {
		t.Fatalf("valid edit findings=%+v", evaluation.Findings)
	}
	if states := supervisorSalonStepStates(evaluation); states != "done,done,done,done,current" {
		t.Fatalf("valid edit steps=%s: %+v", states, evaluation.Steps)
	}
	for _, forbidden := range []string{"PILOT-EDIT-001", "E-002", "E-003", "E-005", "E-006", "G-002"} {
		if _, ok := supervisorFindingByRule(evaluation, forbidden); ok {
			t.Fatalf("valid edit must not carry %s: %+v", forbidden, evaluation.Findings)
		}
	}
	if evidence := evaluation.Steps[supervisorStepIndex(evaluation.Steps, "chelle_eligible")].Evidence; !strings.Contains(evidence, fmt.Sprintf("edit_id=%d", rowID)) {
		t.Fatalf("edit evidence=%q does not name the row", evidence)
	}

	// The GET query accepts the same two target shapes as the evaluate draft:
	// id wins over a stale editing_id.
	values = supervisorSalonQuery("5", 301, kalaID, 10, 50, 50, true)
	values.Set("id", strconv.FormatInt(rowID, 10))
	values.Set("editing_id", "999999")
	record, evaluation = getSupervisorSalonState(t, mux, token, values)
	if record.Code != http.StatusOK || evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "production_roll.update" {
		t.Fatalf("GET edit id should win: %d %s", record.Code, record.Body.String())
	}

	// The form bridge sends editing_id in the evaluate JSON draft. A direct
	// caller may instead send id; both select edit mode and id takes precedence.
	base := supervisorSalonEditDraft("5", 301, kalaID, 10, 50, 50)
	fallback := base
	fallback.EditingID = rowID
	record, evaluation = postSupervisorEvaluate(t, mux, token, "salon", fallback)
	if record.Code != http.StatusOK || evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "production_roll.update" {
		t.Fatalf("editing_id fallback: %d %s", record.Code, record.Body.String())
	}
	wins := base
	wins.ID, wins.EditingID = rowID, 999999
	record, evaluation = postSupervisorEvaluate(t, mux, token, "salon", wins)
	if record.Code != http.StatusOK || evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "production_roll.update" {
		t.Fatalf("evaluate id should win: %d %s", record.Code, record.Body.String())
	}

	// An edit that only sends the chelle number (chelle_id zero) is still a
	// valid edit: salon() resolves it through productionChelleInfo by shom.
	noChelleID := base
	noChelleID.ID, noChelleID.ChelleID = rowID, 0
	record, evaluation = postSupervisorEvaluate(t, mux, token, "salon", noChelleID)
	if record.Code != http.StatusOK || evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "production_roll.update" {
		t.Fatalf("edit with chelle number only: %d %s", record.Code, record.Body.String())
	}

	if after := supervisorSalonFixtureCounts(t, application); after != beforeCounts {
		t.Fatalf("edit evaluator changed row counts: before=%s after=%s", beforeCounts, after)
	}
	if after := supervisorSalonRowSnapshot(t, application, rowID); after != beforeRow {
		t.Fatalf("edit evaluator changed the edited row: before=%s after=%s", beforeRow, after)
	}
	if after := supervisorSalonFormulaSnapshot(t, application, 301); after != beforeFormula {
		t.Fatalf("edit evaluator changed the stored formula: before=%s after=%s", beforeFormula, after)
	}
}

func TestSupervisorSalonEditGuidesMissingRecord(t *testing.T) {
	application, mux, token := newSupervisorSalonTestApp(t)
	_ = seedSupervisorSalonFixture(t, application)
	beforeCounts := supervisorSalonFixtureCounts(t, application)

	for _, tc := range []struct {
		name   string
		draft  supervisorSalonDraft
		wantID int64
	}{
		{"editing_id", supervisorSalonDraft{EditingID: 4242}, 4242},
		{"id", supervisorSalonDraft{ID: 4243}, 4243},
		{"both", supervisorSalonDraft{ID: 4244, EditingID: 4244}, 4244},
		{"id wins over a different editing_id", supervisorSalonDraft{ID: 4245, EditingID: 4246}, 4245},
	} {
		record, evaluation := postSupervisorEvaluate(t, mux, token, "salon", tc.draft)
		if record.Code != http.StatusOK || !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "production_roll.update" {
			t.Fatalf("%s: missing edit target status=%d %s", tc.name, record.Code, record.Body.String())
		}
		if len(evaluation.Findings) != 1 {
			t.Fatalf("%s: missing edit target should have one finding: %+v", tc.name, evaluation.Findings)
		}
		finding, ok := supervisorFindingByRule(evaluation, "E-002")
		if !ok || finding.Decision != "GUIDE" || finding.ReasonCode != "NOT_FOUND" || finding.NextAction == nil ||
			finding.NextAction.Tab != "salon" || finding.NextAction.Field != "id" ||
			finding.Numbers["edit_id"] != float64(tc.wantID) ||
			!strings.Contains(finding.Message, fmt.Sprint(tc.wantID)) || !strings.Contains(finding.Message, "پیدا نشد") {
			t.Fatalf("%s: missing edit target guidance=%+v", tc.name, finding)
		}
		if _, ok := supervisorFindingByRule(evaluation, "PILOT-EDIT-001"); ok {
			t.Fatalf("%s: missing edit target must not use the old UNKNOWN: %+v", tc.name, evaluation.Findings)
		}
		if states := supervisorSalonStepStates(evaluation); states != "current,remaining,remaining,remaining,remaining" {
			t.Fatalf("%s: missing edit target steps=%s", tc.name, states)
		}
	}

	// An empty form still checks the named row first: the stale edit target
	// is the actionable problem, not field completeness.
	record, evaluation := getSupervisorSalonState(t, mux, token, url.Values{"editing_id": {"4247"}})
	if record.Code != http.StatusOK || evaluation.GlobalStatus != "GUIDE" {
		t.Fatalf("empty missing edit=%d %s", record.Code, record.Body.String())
	}
	if finding, ok := supervisorFindingByRule(evaluation, "E-002"); !ok || finding.ReasonCode != "NOT_FOUND" {
		t.Fatalf("empty missing edit guidance=%+v", evaluation.Findings)
	}
	if after := supervisorSalonFixtureCounts(t, application); after != beforeCounts {
		t.Fatalf("missing edit evaluation changed counts: before=%s after=%s", beforeCounts, after)
	}
}

func TestSupervisorSalonEditUsesCreateFieldRules(t *testing.T) {
	application, mux, token := newSupervisorSalonTestApp(t)
	kalaID := seedSupervisorSalonFixture(t, application)
	rowID := seedSupervisorSalonEditRow(t, application, 10)
	beforeCounts := supervisorSalonFixtureCounts(t, application)
	beforeRow := supervisorSalonRowSnapshot(t, application, rowID)
	base := supervisorSalonEditDraft("5", 301, kalaID, 10, 50, 50)
	base.ID = rowID

	for _, tc := range []struct {
		name, rule, reason string
		mutate             func(*supervisorSalonDraft)
	}{
		{"missing machine", "E-002", "DRAFT_INCOMPLETE", func(d *supervisorSalonDraft) { d.Machine = "   " }},
		{"invalid machine", "E-002", "INVALID_MACHINE", func(d *supervisorSalonDraft) { d.Machine = "5.5" }},
		{"zero weight", "E-002", "DRAFT_INCOMPLETE", func(d *supervisorSalonDraft) { d.Weight = 0 }},
		{"negative metr", "E-002", "DRAFT_INCOMPLETE", func(d *supervisorSalonDraft) { d.Metr = -1 }},
		{"missing pod", "E-002", "DRAFT_INCOMPLETE", func(d *supervisorSalonDraft) { d.HamPod = "" }},
		{"missing chelle number", "E-002", "DRAFT_INCOMPLETE", func(d *supervisorSalonDraft) { d.ShomChelle = "" }},
		{"missing warp batch", "E-002", "DRAFT_INCOMPLETE", func(d *supervisorSalonDraft) { d.HamChelle = "" }},
		{"unknown product", "E-002", "INVALID_PRODUCT", func(d *supervisorSalonDraft) { d.KalaID = kalaID + 999 }},
		{"wrong chelle number", "E-001", "CHELLE_NUMBER_MISMATCH", func(d *supervisorSalonDraft) { d.ShomChelle = "CH-OTHER" }},
		{"wrong warp batch", "E-001", "WARP_BATCH_MISMATCH", func(d *supervisorSalonDraft) { d.HamChelle = "هم‌بافت دیگر" }},
		{"unknown chelle", "E-001", "CHELLE_NOT_ELIGIBLE", func(d *supervisorSalonDraft) { d.ChelleID = 999999 }},
	} {
		edit := base
		tc.mutate(&edit)
		record, evaluation := postSupervisorEvaluate(t, mux, token, "salon", edit)
		if record.Code != http.StatusOK || !evaluation.Success || evaluation.GlobalStatus != "GUIDE" ||
			evaluation.Operation != "production_roll.update" {
			t.Fatalf("%s: invalid edit=%d %s", tc.name, record.Code, record.Body.String())
		}
		if len(evaluation.Findings) != 1 {
			t.Fatalf("%s: invalid edit should have one finding: %+v", tc.name, evaluation.Findings)
		}
		finding, ok := supervisorFindingByRule(evaluation, tc.rule)
		if !ok || finding.Decision != "GUIDE" || finding.ReasonCode != tc.reason {
			t.Fatalf("%s: invalid edit guidance=%+v want %s/%s", tc.name, evaluation.Findings, tc.rule, tc.reason)
		}
		for _, forbidden := range []string{"PILOT-EDIT-001", "G-002"} {
			if _, ok := supervisorFindingByRule(evaluation, forbidden); ok {
				t.Fatalf("%s: invalid edit should not carry %s: %+v", tc.name, forbidden, evaluation.Findings)
			}
		}
	}

	if after := supervisorSalonFixtureCounts(t, application); after != beforeCounts {
		t.Fatalf("invalid edit evaluations changed counts: before=%s after=%s", beforeCounts, after)
	}
	if after := supervisorSalonRowSnapshot(t, application, rowID); after != beforeRow {
		t.Fatalf("invalid edit evaluations changed the row: before=%s after=%s", beforeRow, after)
	}
}

func TestSupervisorSalonEditMirrorsFormulaRules(t *testing.T) {
	application, mux, token := newSupervisorSalonTestApp(t)
	kalaID := seedSupervisorSalonFixture(t, application)
	rowID := seedSupervisorSalonEditRow(t, application, 10)
	beforeCounts := supervisorSalonFixtureCounts(t, application)
	beforeRow := supervisorSalonRowSnapshot(t, application, rowID)
	beforeFormula := supervisorSalonFormulaSnapshot(t, application, 301)
	base := supervisorSalonEditDraft("5", 301, kalaID, 10, 50, 50)
	base.ID = rowID

	for _, tc := range []struct {
		name, rule, reason string
		mutate             func(*supervisorSalonDraft)
	}{
		{"sum not 100", "E-003", "FORMULA_INVALID", func(d *supervisorSalonDraft) { d.TarPercent, d.PodPercent = 60, 50 }},
		{"zero pod", "E-003", "FORMULA_INVALID", func(d *supervisorSalonDraft) { d.TarPercent, d.PodPercent = 100, 0 }},
		{"negative tar", "E-003", "FORMULA_INVALID", func(d *supervisorSalonDraft) { d.TarPercent, d.PodPercent = -10, 110 }},
	} {
		edit := base
		tc.mutate(&edit)
		record, evaluation := postSupervisorEvaluate(t, mux, token, "salon", edit)
		if record.Code != http.StatusOK || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "production_roll.update" {
			t.Fatalf("%s: invalid formula=%d %s", tc.name, record.Code, record.Body.String())
		}
		finding, ok := supervisorFindingByRule(evaluation, tc.rule)
		if !ok || finding.Decision != "GUIDE" || finding.ReasonCode != tc.reason {
			t.Fatalf("%s: formula guidance=%+v", tc.name, evaluation.Findings)
		}
	}

	// An empty formula is not invalid for an edit: salon() falls back to the
	// saved roll snapshot (and then to the known formula). The fixture's saved
	// snapshot is 50/50, so this valid edit must be ALLOW without confirmation.
	omitted := base
	omitted.TarPercent, omitted.PodPercent = 0, 0
	omitted.FormulaConfirmed = false
	record, evaluation := postSupervisorEvaluate(t, mux, token, "salon", omitted)
	if record.Code != http.StatusOK || evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "production_roll.update" {
		t.Fatalf("omitted formula should use the saved snapshot: %d %s", record.Code, record.Body.String())
	}

	// A new kala/hambaft combination with no configured formula must still be
	// explicitly confirmed, exactly like the handler's FORMULA_REQUIRED.
	if _, err := application.exec(`INSERT INTO kala_name (name_kala_name) VALUES ('پارچهٔ بی‌فرمول ویرایش')`); err != nil {
		t.Fatal(err)
	}
	var bareKalaID int64
	if err := application.queryRow(`SELECT id_kala_name FROM kala_name WHERE name_kala_name='پارچهٔ بی‌فرمول ویرایش'`).Scan(&bareKalaID); err != nil {
		t.Fatal(err)
	}
	unconfirmed := base
	unconfirmed.KalaID = bareKalaID
	unconfirmed.FormulaConfirmed = false
	record, evaluation = postSupervisorEvaluate(t, mux, token, "salon", unconfirmed)
	if record.Code != http.StatusOK || evaluation.GlobalStatus != "GUIDE" {
		t.Fatalf("unconfirmed new formula=%d %s", record.Code, record.Body.String())
	}
	if finding, ok := supervisorFindingByRule(evaluation, "E-004"); !ok || finding.Decision != "GUIDE" || finding.ReasonCode != "FORMULA_CONFIRMATION_REQUIRED" {
		t.Fatalf("unconfirmed new formula guidance=%+v", evaluation.Findings)
	}
	confirmed := unconfirmed
	confirmed.FormulaConfirmed = true
	record, evaluation = postSupervisorEvaluate(t, mux, token, "salon", confirmed)
	if record.Code != http.StatusOK || evaluation.GlobalStatus != "ALLOW" {
		t.Fatalf("confirmed new formula should pass: %d %s", record.Code, record.Body.String())
	}

	if after := supervisorSalonFixtureCounts(t, application); after != beforeCounts {
		t.Fatalf("formula edit evaluations changed counts: before=%s after=%s", beforeCounts, after)
	}
	if after := supervisorSalonRowSnapshot(t, application, rowID); after != beforeRow {
		t.Fatalf("formula edit evaluations changed the row: before=%s after=%s", beforeRow, after)
	}
	if after := supervisorSalonFormulaSnapshot(t, application, 301); after != beforeFormula {
		t.Fatalf("formula edit evaluations changed the stored formula: before=%s after=%s", beforeFormula, after)
	}
}

func TestSupervisorSalonEditMirrorsHistoricalBeamRules(t *testing.T) {
	application, mux, token := newSupervisorSalonTestApp(t)
	kalaID := seedSupervisorSalonFixture(t, application)
	rowID := seedSupervisorSalonEditRow(t, application, 10)
	beforeCounts := supervisorSalonFixtureCounts(t, application)
	beforeRow := supervisorSalonRowSnapshot(t, application, rowID)

	// The chelle is no longer active on machine 5. The saved row still matches
	// its recorded machine/chelle/hambaft, so salon()'s historicalBeam branch
	// allows editing it in place with its snapshot formula.
	if _, err := application.exec(`UPDATE chelle SET machin_chelle='6' WHERE id_chelle=301`); err != nil {
		t.Fatal(err)
	}
	historical := supervisorSalonEditDraft("5", 301, kalaID, 12, 0, 0)
	historical.ID = rowID
	historical.FormulaConfirmed = false
	record, evaluation := postSupervisorEvaluate(t, mux, token, "salon", historical)
	if record.Code != http.StatusOK || evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "production_roll.update" {
		t.Fatalf("historical beam edit should be allowed: %d %s", record.Code, record.Body.String())
	}
	if evidence := evaluation.Steps[supervisorStepIndex(evaluation.Steps, "chelle_eligible")].Evidence; !strings.Contains(evidence, "historical=true") {
		t.Fatalf("historical beam evidence=%q", evidence)
	}

	// Changing any of the recorded keys loses the historical exemption and
	// falls back to the normal active-cheLLE eligibility check.
	for name, mutate := range map[string]func(*supervisorSalonDraft){
		"different hambaft": func(d *supervisorSalonDraft) { d.HamChelle = "هم‌بافت دیگر" },
		"different shom":    func(d *supervisorSalonDraft) { d.ShomChelle = "CH-OTHER" },
		"different chelle":  func(d *supervisorSalonDraft) { d.ChelleID = 999999 },
	} {
		edit := historical
		mutate(&edit)
		record, evaluation := postSupervisorEvaluate(t, mux, token, "salon", edit)
		finding, ok := supervisorFindingByRule(evaluation, "E-001")
		if record.Code != http.StatusOK || evaluation.GlobalStatus != "GUIDE" || !ok || finding.ReasonCode != "CHELLE_NOT_ELIGIBLE" {
			t.Fatalf("%s: lost historical exemption guidance=%+v HTTP=%d %s", name, evaluation.Findings, record.Code, record.Body.String())
		}
	}

	if after := supervisorSalonFixtureCounts(t, application); after != beforeCounts {
		t.Fatalf("historical edit evaluations changed counts: before=%s after=%s", beforeCounts, after)
	}
	if after := supervisorSalonRowSnapshot(t, application, rowID); after != beforeRow {
		t.Fatalf("historical edit evaluations changed the row: before=%s after=%s", beforeRow, after)
	}
}

func TestSupervisorSalonEditMirrorsStockGuards(t *testing.T) {
	t.Run("pre-update weft shortage", func(t *testing.T) {
		application, mux, token, kalaID, rowID := newSupervisorSalonEditFixture(t)
		beforeCounts := supervisorSalonFixtureCounts(t, application)
		beforeRow := supervisorSalonRowSnapshot(t, application, rowID)
		edit := supervisorSalonEditDraft("5", 301, kalaID, 250, 50, 50)
		edit.ID = rowID
		record, evaluation := postSupervisorEvaluate(t, mux, token, "salon", edit)
		if record.Code != http.StatusOK || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "production_roll.update" {
			t.Fatalf("weft shortage=%d %s", record.Code, record.Body.String())
		}
		finding, ok := supervisorFindingByRule(evaluation, "E-006")
		if !ok || finding.Decision != "GUIDE" || finding.ReasonCode != "WEFT_SHORTAGE" ||
			finding.Numbers["required"] != 125 || finding.Numbers["available"] != 100 || finding.Numbers["locked"] != 0 {
			t.Fatalf("weft shortage guidance=%+v", evaluation.Findings)
		}
		if after := supervisorSalonFixtureCounts(t, application); after != beforeCounts {
			t.Fatalf("weft shortage evaluation changed counts: before=%s after=%s", beforeCounts, after)
		}
		if after := supervisorSalonRowSnapshot(t, application, rowID); after != beforeRow {
			t.Fatalf("weft shortage evaluation changed the row: before=%s after=%s", beforeRow, after)
		}
	})

	t.Run("same-batch edit reverses previous usage", func(t *testing.T) {
		application, mux, token, kalaID, rowID := newSupervisorSalonEditFixture(t)
		beforeCounts := supervisorSalonFixtureCounts(t, application)
		// Before this edit the pod-A balance is 95 and the edited row used 5.
		// The handler adds back the row's own usage, so a 200 kg roll needing
		// 100 kg is allowed (without the reversal it would be short by 5).
		edit := supervisorSalonEditDraft("5", 301, kalaID, 200, 50, 50)
		edit.ID = rowID
		record, evaluation := postSupervisorEvaluate(t, mux, token, "salon", edit)
		if record.Code != http.StatusOK || evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "production_roll.update" || len(evaluation.Findings) != 0 {
			t.Fatalf("same-batch edit should use the reversal: %d %s", record.Code, record.Body.String())
		}
		if after := supervisorSalonFixtureCounts(t, application); after != beforeCounts {
			t.Fatalf("same-batch edit evaluation changed counts: before=%s after=%s", beforeCounts, after)
		}
	})

	t.Run("post-update warp conflict", func(t *testing.T) {
		application, mux, token, kalaID, rowID := newSupervisorSalonEditFixture(t)
		if _, err := application.exec(`UPDATE chelle SET w_chelle=20 WHERE id_chelle=301`); err != nil {
			t.Fatal(err)
		}
		beforeCounts := supervisorSalonFixtureCounts(t, application)
		beforeRow := supervisorSalonRowSnapshot(t, application, rowID)
		// before warp balance is 20 - 5 = 15; the edit raises warp use to 25,
		// leaving -5. The weft guard passes, then rollConflict() rejects warp.
		edit := supervisorSalonEditDraft("5", 301, kalaID, 50, 50, 50)
		edit.ID = rowID
		record, evaluation := postSupervisorEvaluate(t, mux, token, "salon", edit)
		if record.Code != http.StatusOK || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "production_roll.update" {
			t.Fatalf("post-update warp conflict=%d %s", record.Code, record.Body.String())
		}
		finding, ok := supervisorFindingByRule(evaluation, "E-005")
		if !ok || finding.Decision != "GUIDE" || finding.ReasonCode != "WARP_SHORTAGE" ||
			math.Abs(finding.Numbers["before_balance"]-15) > 0.001 ||
			math.Abs(finding.Numbers["after_balance"]-(-5)) > 0.001 ||
			finding.Numbers["required"] != 25 || finding.Numbers["available"] != 15 {
			t.Fatalf("post-update warp guidance=%+v", evaluation.Findings)
		}
		if after := supervisorSalonFixtureCounts(t, application); after != beforeCounts {
			t.Fatalf("warp conflict evaluation changed counts: before=%s after=%s", beforeCounts, after)
		}
		if after := supervisorSalonRowSnapshot(t, application, rowID); after != beforeRow {
			t.Fatalf("warp conflict evaluation changed the row: before=%s after=%s", beforeRow, after)
		}
	})

	t.Run("post-update weft conflict across batches", func(t *testing.T) {
		application, mux, token, kalaID, rowID := newSupervisorSalonEditFixture(t)
		// A second batch is short: allocated 1 kg, woven 95 kg -> -94 kg.
		insertSupervisorSalonRow(t, application, 502, 190, "پود B")
		if _, err := application.exec(`INSERT INTO nakh_salon
			(tarikh_nakh_salon,shom_machin_nakh_salon,ham_nakh_salon,w_nakh_salon,shom_chelle_nakh_salon,mosh_name_nakh_salon,vor_khor_nakh_salon,nakh_name_nakh_salon,chelle_id_nakh_salon)
			VALUES ('1405/10/01','5','پود B',1,'CH-JOJO-301','مشتری آزمایشی','vorud','نخ پود B',301)`); err != nil {
			t.Fatal(err)
		}
		// Recorded weft waste makes weftBalance() = positive - waste = 95 - 50.
		// The handler's weft guard uses this value, not the sum of shortages.
		if _, err := application.exec(`INSERT INTO production_waste
			(machine,shom_chelle,waste_type,weight,chelle_id_waste)
			VALUES ('5','CH-JOJO-301','pod',50,301)`); err != nil {
			t.Fatal(err)
		}
		beforeCounts := supervisorSalonFixtureCounts(t, application)
		beforeRow := supervisorSalonRowSnapshot(t, application, rowID)
		// Before: pod A balance 95 minus 50 kg waste = 45 kg. The new roll's
		// 90 kg and the reversal pass the online weft guard. After the edit:
		// pod A positive balance drops to 10, so weftBalance() = 10 - 50 = -40
		// and rollConflict() rejects it after the UPDATE.
		edit := supervisorSalonEditDraft("5", 301, kalaID, 180, 50, 50)
		edit.ID = rowID
		record, evaluation := postSupervisorEvaluate(t, mux, token, "salon", edit)
		if record.Code != http.StatusOK || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "production_roll.update" {
			t.Fatalf("post-update weft conflict=%d %s", record.Code, record.Body.String())
		}
		finding, ok := supervisorFindingByRule(evaluation, "E-006")
		if !ok || finding.Decision != "GUIDE" || finding.ReasonCode != "WEFT_SHORTAGE" ||
			math.Abs(finding.Numbers["before_balance"]-45) > 0.001 ||
			math.Abs(finding.Numbers["after_balance"]-(-40)) > 0.001 ||
			finding.Numbers["required"] != 90 {
			t.Fatalf("post-update weft guidance=%+v", evaluation.Findings)
		}
		if after := supervisorSalonFixtureCounts(t, application); after != beforeCounts {
			t.Fatalf("weft conflict evaluation changed counts: before=%s after=%s", beforeCounts, after)
		}
		if after := supervisorSalonRowSnapshot(t, application, rowID); after != beforeRow {
			t.Fatalf("weft conflict evaluation changed the row: before=%s after=%s", beforeRow, after)
		}
	})

	t.Run("move edit to another active chelle", func(t *testing.T) {
		application, mux, token, kalaID, rowID := newSupervisorSalonEditFixture(t)
		if _, err := application.exec(`INSERT INTO chelle
			(id_chelle,tarikh_chelle,shom_chelle,nakh_chelle,w_chelle,pich_chelle,mosh_chelle,hambaft_chelle,machin_chelle)
			VALUES (302,'1405/10/02','CH-JOJO-302','نخ تار','200','چله‌پیچ آزمایشی','مشتری آزمایشی','هم‌بافت تار B','5')`); err != nil {
			t.Fatal(err)
		}
		if _, err := application.exec(`INSERT INTO chelle_formul
			(chelle_id,machine,shom_chelle,kala_name,ham_chelle,ham_pod,tar_percent,pod_percent)
			VALUES (302,'5','CH-JOJO-302','پارچهٔ آزمایشی جوجو','هم‌بافت تار B','پود B',50,50)`); err != nil {
			t.Fatal(err)
		}
		if _, err := application.exec(`INSERT INTO nakh_salon
			(tarikh_nakh_salon,shom_machin_nakh_salon,ham_nakh_salon,w_nakh_salon,shom_chelle_nakh_salon,mosh_name_nakh_salon,vor_khor_nakh_salon,nakh_name_nakh_salon,chelle_id_nakh_salon)
			VALUES ('1405/10/01','5','پود B',100,'CH-JOJO-302','مشتری آزمایشی','vorud','نخ پود B',302)`); err != nil {
			t.Fatal(err)
		}
		beforeCounts := supervisorSalonFixtureCounts(t, application)
		beforeRow := supervisorSalonRowSnapshot(t, application, rowID)
		edit := supervisorSalonEditDraft("5", 302, kalaID, 12, 50, 50)
		edit.ID = rowID
		edit.ShomChelle, edit.HamChelle, edit.HamPod = "CH-JOJO-302", "هم‌بافت تار B", "پود B"
		record, evaluation := postSupervisorEvaluate(t, mux, token, "salon", edit)
		if record.Code != http.StatusOK || evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "production_roll.update" || len(evaluation.Findings) != 0 {
			t.Fatalf("move to another active chelle should be allowed: %d %s", record.Code, record.Body.String())
		}
		if after := supervisorSalonFixtureCounts(t, application); after != beforeCounts {
			t.Fatalf("chelle move evaluation changed counts: before=%s after=%s", beforeCounts, after)
		}
		if after := supervisorSalonRowSnapshot(t, application, rowID); after != beforeRow {
			t.Fatalf("chelle move evaluation changed the row: before=%s after=%s", beforeRow, after)
		}
	})

	t.Run("change weft batch in place", func(t *testing.T) {
		application, mux, token, kalaID, rowID := newSupervisorSalonEditFixture(t)
		if _, err := application.exec(`INSERT INTO nakh_salon
			(tarikh_nakh_salon,shom_machin_nakh_salon,ham_nakh_salon,w_nakh_salon,shom_chelle_nakh_salon,mosh_name_nakh_salon,vor_khor_nakh_salon,nakh_name_nakh_salon,chelle_id_nakh_salon)
			VALUES ('1405/10/01','5','پود B',100,'CH-JOJO-301','مشتری آزمایشی','vorud','نخ پود B',301)`); err != nil {
			t.Fatal(err)
		}
		beforeCounts := supervisorSalonFixtureCounts(t, application)
		beforeRow := supervisorSalonRowSnapshot(t, application, rowID)
		// Moving the edited roll from pod A to pod B removes its 5 kg from A
		// and adds 5 kg to B: both balances must be adjusted read-only.
		edit := supervisorSalonEditDraft("5", 301, kalaID, 10, 50, 50)
		edit.ID = rowID
		edit.HamPod = "پود B"
		record, evaluation := postSupervisorEvaluate(t, mux, token, "salon", edit)
		if record.Code != http.StatusOK || evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "production_roll.update" || len(evaluation.Findings) != 0 {
			t.Fatalf("in-place weft batch change should be allowed: %d %s", record.Code, record.Body.String())
		}
		if after := supervisorSalonFixtureCounts(t, application); after != beforeCounts {
			t.Fatalf("pod change evaluation changed counts: before=%s after=%s", beforeCounts, after)
		}
		if after := supervisorSalonRowSnapshot(t, application, rowID); after != beforeRow {
			t.Fatalf("pod change evaluation changed the row: before=%s after=%s", beforeRow, after)
		}
	})
}

func TestSupervisorSalonEditReportsUnknownWhenFactsUnavailable(t *testing.T) {
	requireUnknown := func(t *testing.T, evaluation supervisorEvaluation) {
		t.Helper()
		if !evaluation.Success || evaluation.GlobalStatus != "UNKNOWN" || evaluation.Operation != "production_roll.update" {
			t.Fatalf("expected UNKNOWN edit evaluation: %+v", evaluation)
		}
		finding, ok := supervisorFindingByRule(evaluation, "G-002")
		if !ok || finding.Decision != "UNKNOWN" {
			t.Fatalf("missing G-002 unknown finding: %+v", evaluation.Findings)
		}
	}

	t.Run("closed database", func(t *testing.T) {
		application, _, _, kalaID, rowID := newSupervisorSalonEditFixture(t)
		edit := supervisorSalonEditDraft("5", 301, kalaID, 10, 50, 50)
		edit.ID = rowID
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		requireUnknown(t, application.evaluateSupervisorSalonSalon(context.Background(), edit))
	})

	t.Run("unreadable salon row source", func(t *testing.T) {
		application, _, _, kalaID, rowID := newSupervisorSalonEditFixture(t)
		if _, err := application.exec(`DROP TABLE salon`); err != nil {
			t.Fatal(err)
		}
		edit := supervisorSalonEditDraft("5", 301, kalaID, 10, 50, 50)
		edit.ID = rowID
		evaluation := application.evaluateSupervisorSalonSalon(context.Background(), edit)
		requireUnknown(t, evaluation)
		if _, ok := supervisorFindingByRule(evaluation, "E-002"); ok {
			t.Fatalf("a read error must not become NOT_FOUND: %+v", evaluation.Findings)
		}
	})

	t.Run("unreadable chelle source", func(t *testing.T) {
		application, _, _, kalaID, rowID := newSupervisorSalonEditFixture(t)
		if _, err := application.exec(`DROP TABLE chelle`); err != nil {
			t.Fatal(err)
		}
		edit := supervisorSalonEditDraft("5", 301, kalaID, 10, 50, 50)
		edit.ID = rowID
		requireUnknown(t, application.evaluateSupervisorSalonSalon(context.Background(), edit))
	})

	t.Run("unreadable stock source", func(t *testing.T) {
		application, _, _, kalaID, rowID := newSupervisorSalonEditFixture(t)
		if _, err := application.exec(`DROP TABLE nakh_salon`); err != nil {
			t.Fatal(err)
		}
		edit := supervisorSalonEditDraft("5", 301, kalaID, 10, 50, 50)
		edit.ID = rowID
		requireUnknown(t, application.evaluateSupervisorSalonSalon(context.Background(), edit))
	})
}

// supervisorSalonDeleteCounts covers every table the delete preflight reads
// plus the two tables the real DELETE handler would write (salon and the
// rebuilt machine_consumption snapshot, salon_code_history).
func supervisorSalonDeleteCounts(t *testing.T, application *app) string {
	t.Helper()
	parts := make([]string, 0, 8)
	for _, table := range []string{"salon", "machine_consumption", "chelle_formul", "nakh_salon", "salon_code_history", "f_khor", "loading_reservations", "offline_weft_reservations"} {
		var count int
		if err := application.queryRow(`SELECT COUNT(*) FROM ` + table).Scan(&count); err != nil {
			t.Fatal(err)
		}
		parts = append(parts, fmt.Sprintf("%s=%d", table, count))
	}
	return strings.Join(parts, ",")
}

func TestSupervisorSalonDeleteAllowsExistingRowWithoutWriting(t *testing.T) {
	application, mux, token := newSupervisorSalonTestApp(t)
	_ = seedSupervisorSalonFixture(t, application)
	rowID := seedSupervisorSalonEditRow(t, application, 10)
	beforeCounts := supervisorSalonDeleteCounts(t, application)
	beforeRow := supervisorSalonRowSnapshot(t, application, rowID)
	beforeFormula := supervisorSalonFormulaSnapshot(t, application, 301)

	// GET form: delete=true and id only. The handler's DELETE branch reads no
	// other salon field.
	values := url.Values{"delete": {"true"}, "id": {strconv.FormatInt(rowID, 10)}}
	record, evaluation := getSupervisorSalonState(t, mux, token, values)
	if record.Code != http.StatusOK || !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "production_roll.delete" {
		t.Fatalf("delete state: %d %s", record.Code, record.Body.String())
	}
	if evaluation.Mode != "guide" || evaluation.RuleSetVersion != supervisorGuideRuleSet || evaluation.AsOf == "" {
		t.Fatalf("unexpected delete metadata: %+v", evaluation)
	}
	if len(evaluation.Findings) != 0 {
		t.Fatalf("valid delete findings=%+v", evaluation.Findings)
	}
	if len(evaluation.Steps) != 5 {
		t.Fatalf("expected 5 guide steps, got %d", len(evaluation.Steps))
	}
	if states := supervisorSalonStepStates(evaluation); states != "done,done,done,done,current" {
		t.Fatalf("valid delete steps=%s: %+v", states, evaluation.Steps)
	}
	for _, tc := range []struct {
		index int
		wants []string
	}{
		{0, []string{"delete=true", fmt.Sprintf("edit_id=%d", rowID), "exists=true", "handler=salonByPath", "machine=5", "shom_chelle=CH-JOJO-301", "chelle_id=301", "weight=10.000"}},
		{1, []string{"delete=true", "dependency_guard=passed", "invoice_refs=0", "loading_refs=0"}},
		{2, []string{"delete=true", "stock_guard=none", "rebuild_consumption=handler", "warp_balance_before=195.000", "warp_balance_after=200.000", "freed_warp=5.000"}},
		{3, []string{"delete=true", "stock_guard=none", "rebuild_consumption=handler", "weft_balance_before=95.000", "weft_balance_after=100.000", "freed_weft=5.000"}},
		{4, []string{"delete=true", fmt.Sprintf("edit_id=%d", rowID), "final_delete=user_confirmed", "awaits_handler=true", "coach_deleted=false"}},
	} {
		for _, want := range tc.wants {
			if !strings.Contains(evaluation.Steps[tc.index].Evidence, want) {
				t.Fatalf("delete step %d evidence=%q does not contain %q", tc.index, evaluation.Steps[tc.index].Evidence, want)
			}
		}
	}
	for _, want := range []string{"حذف", strconv.FormatInt(rowID, 10), "CH-JOJO-301", "195.000", "200.000", "95.000", "100.000", "بازسازی", "تأیید"} {
		if !strings.Contains(evaluation.Summary, want) {
			t.Fatalf("delete summary=%q does not contain %q", evaluation.Summary, want)
		}
	}
	if _, err := json.Marshal(evaluation); err != nil {
		t.Fatalf("delete evaluation is not JSON-safe: %v", err)
	}

	// JSON draft: delete is the only relevant flag; id is the target.
	record, evaluation = postSupervisorEvaluate(t, mux, token, "salon", supervisorSalonDraft{ID: rowID, Delete: true})
	requireCoachStatus(t, record, evaluation, "ALLOW")
	if evaluation.Operation != "production_roll.delete" || len(evaluation.Findings) != 0 {
		t.Fatalf("JSON delete evaluation: %+v", evaluation)
	}

	// Read-only proof: every table and the target row/formula are untouched.
	if after := supervisorSalonDeleteCounts(t, application); after != beforeCounts {
		t.Fatalf("delete evaluator changed row counts: before=%s after=%s", beforeCounts, after)
	}
	if after := supervisorSalonRowSnapshot(t, application, rowID); after != beforeRow {
		t.Fatalf("delete evaluator changed the target row: before=%q after=%q", beforeRow, after)
	}
	if after := supervisorSalonFormulaSnapshot(t, application, 301); after != beforeFormula {
		t.Fatalf("delete evaluator changed the stored formula: before=%s after=%s", beforeFormula, after)
	}
	stock, err := application.readSalonMaterialStock(nil, "5", 301, "CH-JOJO-301")
	if err != nil {
		t.Fatal(err)
	}
	if stock.warpBalance != 195 || stock.weftBalance() != 95 {
		t.Fatalf("delete evaluator changed the derived stock: warp=%v weft=%v", stock.warpBalance, stock.weftBalance())
	}
}

func TestSupervisorSalonDeleteTargetSelectionAndIgnoresFormFields(t *testing.T) {
	application, mux, token := newSupervisorSalonTestApp(t)
	kalaID := seedSupervisorSalonFixture(t, application)
	rowID := seedSupervisorSalonEditRow(t, application, 10)
	beforeCounts := supervisorSalonDeleteCounts(t, application)
	beforeRow := supervisorSalonRowSnapshot(t, application, rowID)

	for name, deleteDraft := range map[string]supervisorSalonDraft{
		"editing_id fallback":           {EditingID: rowID, Delete: true},
		"both ids":                      {ID: rowID, EditingID: rowID, Delete: true},
		"id wins over other editing_id": {ID: rowID, EditingID: rowID + 500, Delete: true},
		"create/update fields ignored": {ID: rowID, Delete: true, Machine: " ", Metr: -1, Weight: -5,
			KalaID: 0, ChelleID: 0, HamPod: " ", HamChelle: " ", ShomChelle: " ", TarPercent: 999, PodPercent: -5},
	} {
		evaluation := application.evaluateSupervisorSalonSalon(context.Background(), deleteDraft)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "production_roll.delete" || len(evaluation.Findings) != 0 {
			t.Fatalf("%s: delete evaluation = %+v", name, evaluation)
		}
	}

	// id is the handler's target: a missing id must not fall back to a valid
	// editing_id.
	missingPreferred := application.evaluateSupervisorSalonSalon(context.Background(),
		supervisorSalonDraft{ID: rowID + 987654, EditingID: rowID, Delete: true})
	if missingPreferred.GlobalStatus != "GUIDE" || missingPreferred.Operation != "production_roll.delete" {
		t.Fatalf("missing id must win over a valid editing_id: %+v", missingPreferred)
	}
	if finding, ok := supervisorFindingByRule(missingPreferred, "E-002"); !ok || finding.ReasonCode != "NOT_FOUND" ||
		finding.Numbers["delete_id"] != float64(rowID+987654) ||
		!strings.Contains(finding.Message, fmt.Sprint(rowID+987654)) || !strings.Contains(finding.Message, "پیدا نشد") {
		t.Fatalf("missing preferred id guidance=%+v", missingPreferred.Findings)
	}

	// delete=false keeps the update branch and its field checks unchanged.
	edit := supervisorSalonEditDraft("5", 301, kalaID, 10, 50, 50)
	edit.ID, edit.Machine, edit.Weight = rowID, " ", 0
	guided := application.evaluateSupervisorSalonSalon(context.Background(), edit)
	if guided.GlobalStatus != "GUIDE" || guided.Operation != "production_roll.update" || !hasCoachRule(guided, "E-002") {
		t.Fatalf("delete=false update validation changed: %+v", guided)
	}
	// delete=false keeps the create branch and its field checks unchanged.
	create := supervisorSalonEditDraft("5", 301, kalaID, 0, 50, 50)
	guided = application.evaluateSupervisorSalonSalon(context.Background(), create)
	if guided.GlobalStatus != "GUIDE" || guided.Operation != "production_roll.create" || !hasCoachRule(guided, "E-002") {
		t.Fatalf("delete=false create validation changed: %+v", guided)
	}

	// The JSON field decodes both explicitly true and explicitly false.
	var decoded supervisorSalonDraft
	if err := json.Unmarshal([]byte(`{"id":7,"editing_id":8,"delete":true}`), &decoded); err != nil {
		t.Fatalf("salon delete draft JSON does not decode: %v", err)
	}
	if !decoded.Delete || decoded.ID != 7 || decoded.EditingID != 8 {
		t.Fatalf("salon delete flag did not decode: %+v", decoded)
	}
	var plain supervisorSalonDraft
	if err := json.Unmarshal([]byte(`{"id":7,"editing_id":8}`), &plain); err != nil {
		t.Fatal(err)
	}
	if plain.Delete {
		t.Fatalf("absent delete flag should stay false: %+v", plain)
	}
	var explicitFalse supervisorSalonDraft
	if err := json.Unmarshal([]byte(`{"id":7,"editing_id":8,"delete":false}`), &explicitFalse); err != nil {
		t.Fatal(err)
	}
	if explicitFalse.Delete {
		t.Fatalf("explicit delete=false should stay false: %+v", explicitFalse)
	}

	// The GET query form reads delete=1/true too. Malformed salon form fields
	// are irrelevant to a delete and must not turn it into a 400.
	record, evaluation := getSupervisorSalonState(t, mux, token, url.Values{
		"delete": {"1"}, "id": {strconv.FormatInt(rowID, 10)}, "weight": {"not-a-number"},
	})
	if record.Code != http.StatusOK || evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "production_roll.delete" {
		t.Fatalf("GET delete=1 should ignore other fields: %d %s", record.Code, record.Body.String())
	}
	// delete=false in the GET query still reaches the create path.
	record, evaluation = getSupervisorSalonState(t, mux, token, url.Values{"delete": {"false"}})
	if record.Code != http.StatusOK || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "production_roll.create" {
		t.Fatalf("GET delete=false should keep create path: %d %s", record.Code, record.Body.String())
	}

	if after := supervisorSalonDeleteCounts(t, application); after != beforeCounts {
		t.Fatalf("delete target selection wrote rows: before=%s after=%s", beforeCounts, after)
	}
	if after := supervisorSalonRowSnapshot(t, application, rowID); after != beforeRow {
		t.Fatalf("delete target selection changed the row: before=%q after=%q", beforeRow, after)
	}
}

func TestSupervisorSalonDeleteGuidesInvoiceAndLoadingUsage(t *testing.T) {
	t.Run("out-invoice reference blocks the handler", func(t *testing.T) {
		application, mux, token := newSupervisorSalonTestApp(t)
		_ = seedSupervisorSalonFixture(t, application)
		rowID := seedSupervisorSalonEditRow(t, application, 10)
		code := strconv.FormatInt(rowID, 10)
		if _, err := application.exec(`INSERT INTO f_khor
			(tarikh_f_khor,shom_f_khor,taghe_cod_f_khor,mosh_f_khor,shomare_sanad,kala_name_f_khor)
			VALUES ('1405/10/01','INV-JOJO-9001',?,'مشتری آزمایشی','SANAD-1','پارچهٔ آزمایشی جوجو')`, code); err != nil {
			t.Fatal(err)
		}
		beforeCounts := supervisorSalonDeleteCounts(t, application)
		beforeRow := supervisorSalonRowSnapshot(t, application, rowID)

		record, evaluation := getSupervisorSalonState(t, mux, token,
			url.Values{"delete": {"true"}, "id": {code}})
		if record.Code != http.StatusOK || !evaluation.Success || evaluation.GlobalStatus != "GUIDE" ||
			evaluation.Operation != "production_roll.delete" {
			t.Fatalf("invoice-referenced delete: %d %s", record.Code, record.Body.String())
		}
		if len(evaluation.Findings) != 1 {
			t.Fatalf("invoice-referenced delete should have one finding: %+v", evaluation.Findings)
		}
		finding, ok := supervisorFindingByRule(evaluation, "E-007")
		if !ok || finding.Decision != "GUIDE" || finding.ReasonCode != "ROLL_IN_USE" {
			t.Fatalf("invoice-referenced delete guidance=%+v", evaluation.Findings)
		}
		if finding.Numbers["invoice_refs"] != 1 || finding.Numbers["loading_refs"] != 0 ||
			finding.Numbers["id"] != float64(rowID) || finding.Numbers["delete_id"] != float64(rowID) {
			t.Fatalf("invoice-referenced delete numbers=%+v", finding.Numbers)
		}
		for _, want := range []string{"INV-JOJO-9001", "فاکتور خروج یا بارگیری", "قابل حذف نیست", "409", "salonByPath"} {
			if !strings.Contains(finding.Message, want) {
				t.Fatalf("invoice-referenced delete message=%q does not contain %q", finding.Message, want)
			}
		}
		if finding.NextAction == nil || finding.NextAction.Tab != "out-invoice" {
			t.Fatalf("invoice-referenced delete next action=%+v", finding.NextAction)
		}
		if states := supervisorSalonStepStates(evaluation); states != "done,current,remaining,remaining,remaining" {
			t.Fatalf("invoice-referenced delete steps=%s: %+v", states, evaluation.Steps)
		}
		if evidence := evaluation.Steps[1].Evidence; !strings.Contains(evidence, "dependency_guard=blocked") ||
			!strings.Contains(evidence, "handler_status=409") || !strings.Contains(evidence, "invoice_refs=1") ||
			!strings.Contains(evidence, "loading_refs=0") {
			t.Fatalf("invoice-referenced delete evidence=%q", evidence)
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("invoice-referenced delete is not JSON-safe: %v", err)
		}
		if after := supervisorSalonDeleteCounts(t, application); after != beforeCounts {
			t.Fatalf("invoice-referenced evaluation wrote rows: before=%s after=%s", beforeCounts, after)
		}
		if after := supervisorSalonRowSnapshot(t, application, rowID); after != beforeRow {
			t.Fatalf("invoice-referenced evaluation changed the row: before=%q after=%q", beforeRow, after)
		}
	})

	t.Run("loading reservation reference blocks the handler", func(t *testing.T) {
		application, _, _ := newSupervisorSalonTestApp(t)
		_ = seedSupervisorSalonFixture(t, application)
		rowID := seedSupervisorSalonEditRow(t, application, 10)
		code := strconv.FormatInt(rowID, 10)
		if _, err := application.exec(`INSERT INTO loading_reservations (taghe_code,session_id,reserved_at)
			VALUES (?,'LOAD-JOJO-9002','1405-10-01T00:00:00Z')`, code); err != nil {
			t.Fatal(err)
		}
		beforeCounts := supervisorSalonDeleteCounts(t, application)

		evaluation := application.evaluateSupervisorSalonSalon(context.Background(), supervisorSalonDraft{ID: rowID, Delete: true})
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "production_roll.delete" {
			t.Fatalf("loading-referenced delete status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		if len(evaluation.Findings) != 1 {
			t.Fatalf("loading-referenced delete should have one finding: %+v", evaluation.Findings)
		}
		finding, ok := supervisorFindingByRule(evaluation, "E-007")
		if !ok || finding.Decision != "GUIDE" || finding.ReasonCode != "ROLL_IN_USE" ||
			finding.Numbers["invoice_refs"] != 0 || finding.Numbers["loading_refs"] != 1 {
			t.Fatalf("loading-referenced delete guidance=%+v", evaluation.Findings)
		}
		for _, want := range []string{"LOAD-JOJO-9002", "رزرو بارگیری", "409"} {
			if !strings.Contains(finding.Message, want) {
				t.Fatalf("loading-referenced delete message=%q does not contain %q", finding.Message, want)
			}
		}
		if states := supervisorSalonStepStates(evaluation); states != "done,current,remaining,remaining,remaining" {
			t.Fatalf("loading-referenced delete steps=%s", states)
		}
		if after := supervisorSalonDeleteCounts(t, application); after != beforeCounts {
			t.Fatalf("loading-referenced evaluation wrote rows: before=%s after=%s", beforeCounts, after)
		}
	})

	t.Run("both references are reported together", func(t *testing.T) {
		application, _, _ := newSupervisorSalonTestApp(t)
		_ = seedSupervisorSalonFixture(t, application)
		rowID := seedSupervisorSalonEditRow(t, application, 10)
		code := strconv.FormatInt(rowID, 10)
		if _, err := application.exec(`INSERT INTO f_khor
			(tarikh_f_khor,shom_f_khor,taghe_cod_f_khor,mosh_f_khor,shomare_sanad,kala_name_f_khor)
			VALUES ('1405/10/01','INV-JOJO-9003',?,'مشتری آزمایشی','SANAD-2','پارچهٔ آزمایشی جوجو')`, code); err != nil {
			t.Fatal(err)
		}
		if _, err := application.exec(`INSERT INTO loading_reservations (taghe_code,session_id,reserved_at)
			VALUES (?,'LOAD-JOJO-9003','1405-10-01T00:00:00Z')`, code); err != nil {
			t.Fatal(err)
		}
		evaluation := application.evaluateSupervisorSalonSalon(context.Background(), supervisorSalonDraft{ID: rowID, Delete: true})
		finding, ok := supervisorFindingByRule(evaluation, "E-007")
		if !ok || finding.Numbers["invoice_refs"] != 1 || finding.Numbers["loading_refs"] != 1 {
			t.Fatalf("both-referenced delete guidance=%+v", evaluation.Findings)
		}
		for _, want := range []string{"INV-JOJO-9003", "LOAD-JOJO-9003"} {
			if !strings.Contains(finding.Message, want) {
				t.Fatalf("both-referenced delete message=%q does not contain %q", finding.Message, want)
			}
		}
	})

	t.Run("references to another roll do not block", func(t *testing.T) {
		application, _, _ := newSupervisorSalonTestApp(t)
		_ = seedSupervisorSalonFixture(t, application)
		rowID := seedSupervisorSalonEditRow(t, application, 10)
		otherCode := strconv.FormatInt(rowID+1, 10)
		if _, err := application.exec(`INSERT INTO f_khor
			(tarikh_f_khor,shom_f_khor,taghe_cod_f_khor,mosh_f_khor,shomare_sanad,kala_name_f_khor)
			VALUES ('1405/10/01','INV-JOJO-OTHER',?,'مشتری آزمایشی','SANAD-3','پارچهٔ آزمایشی جوجو')`, otherCode); err != nil {
			t.Fatal(err)
		}
		if _, err := application.exec(`INSERT INTO loading_reservations (taghe_code,session_id,reserved_at)
			VALUES (?,'LOAD-JOJO-OTHER','1405-10-01T00:00:00Z')`, otherCode); err != nil {
			t.Fatal(err)
		}
		evaluation := application.evaluateSupervisorSalonSalon(context.Background(), supervisorSalonDraft{ID: rowID, Delete: true})
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "production_roll.delete" || len(evaluation.Findings) != 0 {
			t.Fatalf("another roll's references must not block this delete: %+v", evaluation)
		}
	})
}

func TestSupervisorSalonDeleteReportsUnknownWhenFactsUnavailable(t *testing.T) {
	requireUnknown := func(t *testing.T, evaluation supervisorEvaluation) {
		t.Helper()
		if !evaluation.Success || evaluation.GlobalStatus != "UNKNOWN" || evaluation.Operation != "production_roll.delete" {
			t.Fatalf("expected UNKNOWN delete evaluation: %+v", evaluation)
		}
		if len(evaluation.Findings) != 1 {
			t.Fatalf("expected one G-002 UNKNOWN finding: %+v", evaluation.Findings)
		}
		finding, ok := supervisorFindingByRule(evaluation, "G-002")
		if !ok || finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" || strings.TrimSpace(finding.Message) == "" {
			t.Fatalf("missing G-002 unknown finding: %+v", evaluation.Findings)
		}
		if _, ok := supervisorFindingByRule(evaluation, "E-002"); ok {
			t.Fatalf("a read error must not become NOT_FOUND: %+v", evaluation.Findings)
		}
		if ready := evaluation.Steps[supervisorStepIndex(evaluation.Steps, "ready")]; ready.State != "remaining" {
			t.Fatalf("unknown delete should leave ready remaining: %+v", ready)
		}
	}
	newFixture := func(t *testing.T) (*app, int64) {
		t.Helper()
		application, _, _ := newSupervisorSalonTestApp(t)
		_ = seedSupervisorSalonFixture(t, application)
		return application, seedSupervisorSalonEditRow(t, application, 10)
	}

	t.Run("closed database", func(t *testing.T) {
		application, rowID := newFixture(t)
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		requireUnknown(t, application.evaluateSupervisorSalonSalon(context.Background(), supervisorSalonDraft{ID: rowID, Delete: true}))
	})
	for _, table := range []string{"salon", "f_khor", "loading_reservations", "chelle", "nakh_salon", "production_waste"} {
		t.Run("unreadable "+table, func(t *testing.T) {
			application, rowID := newFixture(t)
			if _, err := application.exec(`DROP TABLE ` + table); err != nil {
				t.Fatal(err)
			}
			evaluation := application.evaluateSupervisorSalonSalon(context.Background(), supervisorSalonDraft{ID: rowID, Delete: true})
			requireUnknown(t, evaluation)
		})
	}
}

// salonByPath() has no stock guard on DELETE: it removes the row and then
// rebuilds the consumption snapshot. A missing chelle row therefore only makes
// the read-only preview unavailable; it must not turn into a fake shortage
// block.
func TestSupervisorSalonDeleteDoesNotInventStockGuard(t *testing.T) {
	application, mux, token := newSupervisorSalonTestApp(t)
	_ = seedSupervisorSalonFixture(t, application)
	rowID := seedSupervisorSalonEditRow(t, application, 10)
	if _, err := application.exec(`DELETE FROM chelle WHERE id_chelle=301`); err != nil {
		t.Fatal(err)
	}
	record, evaluation := getSupervisorSalonState(t, mux, token,
		url.Values{"delete": {"true"}, "id": {strconv.FormatInt(rowID, 10)}})
	if record.Code != http.StatusOK || !evaluation.Success || evaluation.GlobalStatus != "ALLOW" ||
		evaluation.Operation != "production_roll.delete" || len(evaluation.Findings) != 0 {
		t.Fatalf("handler has no stock guard, so delete should stay ALLOW: %d %s", record.Code, record.Body.String())
	}
	if states := supervisorSalonStepStates(evaluation); states != "done,done,done,done,current" {
		t.Fatalf("preview-unavailable delete steps=%s: %+v", states, evaluation.Steps)
	}
	evidence := evaluation.Steps[supervisorStepIndex(evaluation.Steps, "warp_stock")].Evidence
	if !strings.Contains(evidence, "stock_preview=unavailable") || !strings.Contains(evidence, "stock_guard=none") {
		t.Fatalf("preview-unavailable delete evidence=%q", evidence)
	}
	if !strings.Contains(evaluation.Summary, "حذف") || !strings.Contains(evaluation.Summary, "در دسترس نبود") {
		t.Fatalf("preview-unavailable delete summary=%q", evaluation.Summary)
	}
}
