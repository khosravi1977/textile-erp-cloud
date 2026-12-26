package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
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

func newCoachChelleFixture(t *testing.T) (*app, *http.ServeMux, string, supervisorChelleDraft, string, string, string) {
	t.Helper()
	application, mux, token := newSupervisorSalonTestApp(t)
	nakhName := "نخ تار جوجو-چله"
	warperName := "چله‌پیچ جوجو-چله"
	moshName := "مشتری جوجو-چله"
	beamCode := "N-JOJO-CHELLE"
	ham := "هم‌بافت تار جوجو-چله"
	nakhID := insertCoachLookup(t, application, "nakh_name", "id_nakh_name", "name_nakh_name", nakhName)
	pichID := insertCoachLookup(t, application, "chellepich", "id_chellepich", "name_chellepich", warperName)
	moshID := insertCoachLookup(t, application, "mosh_name", "id_mosh_name", "name_mosh", moshName)
	beamID := insertCoachLookup(t, application, "kod_navard", "id_kod_navard", "kod_kod_navard", beamCode)
	if _, err := application.exec(`INSERT INTO empty_beam_out
		(tarikh_empty_beam_out,kod_navard,chellepich_name,description,chelle_id_at_exit)
		VALUES ('1405/10/01',?,?, 'fixture',0)`, beamCode, warperName); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO nakh_khor
		(tarikh_nakh_khor,hambaft_nakh_khor,w_vor_nakh_khor,moshname_nakh_khor,nakh_name_nakh_khor,owner_mosh_nakh_khor,destination_type_nakh_khor)
		VALUES ('1405/10/01',?,?,?, ?,?, 'warper')`, ham, -100.0, warperName, nakhName, moshName); err != nil {
		t.Fatal(err)
	}
	draft := supervisorChelleDraft{
		ShomChelle: "CH-JOJO-COACH-1", NakhID: nakhID, Weight: 40,
		PichID: pichID, MoshID: moshID, Hambaft: ham, KodNavardID: beamID,
	}
	return application, mux, token, draft, nakhName, warperName, moshName
}

func rowCount(t *testing.T, application *app, table string) int {
	t.Helper()
	var count int
	if err := application.queryRow(`SELECT COUNT(*) FROM ` + table).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestSupervisorEvaluateChelleIsReadOnlyGraphGrounded(t *testing.T) {
	application, mux, token, draft, _, _, _ := newCoachChelleFixture(t)
	before := []int{rowCount(t, application, "chelle"), rowCount(t, application, "empty_beam_out"), rowCount(t, application, "nakh_khor")}
	record, evaluation := postSupervisorEvaluate(t, mux, token, "chelle", draft)
	requireCoachStatus(t, record, evaluation, "ALLOW")
	if evaluation.GraphVersion != "0.10.0" || evaluation.EvaluatorID != "evaluator:coach-chel" ||
		evaluation.WorkflowID != "W-B02" || evaluation.Mode != "coach-readonly" ||
		evaluation.RuleSetVersion != "jojo-coach-0.1.0" {
		t.Fatalf("graph metadata missing: %+v", evaluation)
	}
	if len(evaluation.Steps) != 4 || evaluation.Steps[3].Key != "ready" || evaluation.Steps[3].State != "current" {
		t.Fatalf("unexpected graph steps: %+v", evaluation.Steps)
	}
	after := []int{rowCount(t, application, "chelle"), rowCount(t, application, "empty_beam_out"), rowCount(t, application, "nakh_khor")}
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("evaluator wrote rows: before=%v after=%v", before, after)
		}
	}
}

func TestSupervisorEvaluateChelleGuidesOpenBeamYarnBalanceDuplicatesAndEdit(t *testing.T) {
	application, mux, token, draft, _, warperName, moshName := newCoachChelleFixture(t)
	if _, err := application.exec(`DELETE FROM empty_beam_out`); err != nil {
		t.Fatal(err)
	}
	record, evaluation := postSupervisorEvaluate(t, mux, token, "chelle", draft)
	requireCoachStatus(t, record, evaluation, "GUIDE")
	if finding, ok := coachFindingByRule(evaluation, "B-001"); !ok || finding.NextAction == nil || finding.NextAction.Tab != "empty-beam-out" {
		t.Fatalf("missing open-beam guidance: %+v", evaluation.Findings)
	}
	if _, err := application.exec(`INSERT INTO empty_beam_out (tarikh_empty_beam_out,kod_navard,chellepich_name,chelle_id_at_exit) VALUES ('1405/10/01','N-JOJO-CHELLE',?,0)`, warperName); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`UPDATE nakh_khor SET w_vor_nakh_khor=-20 WHERE moshname_nakh_khor=? AND owner_mosh_nakh_khor=?`, warperName, moshName); err != nil {
		t.Fatal(err)
	}
	record, evaluation = postSupervisorEvaluate(t, mux, token, "chelle", draft)
	requireCoachStatus(t, record, evaluation, "GUIDE")
	if finding, ok := coachFindingByRule(evaluation, "B-002"); !ok || finding.Numbers["available"] != 20 || finding.Numbers["requested"] != 40 {
		t.Fatalf("missing yarn balance guidance: %+v", evaluation.Findings)
	}
	if _, err := application.exec(`INSERT INTO chelle (shom_chelle,hambaft_chelle,machin_chelle,w_chelle) VALUES (?,?, '', 1)`, draft.ShomChelle, draft.Hambaft); err != nil {
		t.Fatal(err)
	}
	record, evaluation = postSupervisorEvaluate(t, mux, token, "chelle", draft)
	requireCoachStatus(t, record, evaluation, "GUIDE")
	if finding, ok := coachFindingByRule(evaluation, "B-003"); !ok || finding.ReasonCode != "DUPLICATE_CHELLE" {
		t.Fatalf("missing duplicate guidance: %+v", evaluation.Findings)
	}
	editDraft := draft
	editDraft.ID = 42
	_, evaluation = postSupervisorEvaluate(t, mux, token, "chelle", editDraft)
	if evaluation.GlobalStatus != "UNKNOWN" || !hasCoachRule(evaluation, "PILOT-EDIT-001") {
		t.Fatalf("edit should be explicit UNKNOWN: %+v", evaluation)
	}
}

func hasCoachRule(evaluation supervisorEvaluation, ruleID string) bool {
	_, ok := supervisorFindingByRule(evaluation, ruleID)
	return ok
}

func newCoachGereFixture(t *testing.T, machine string) (*app, *http.ServeMux, string, supervisorGereDraft) {
	t.Helper()
	application, mux, token := newSupervisorSalonTestApp(t)
	gerezanID := insertCoachLookup(t, application, "gerezan", "id_gerezan", "name_gerezan", "گره‌زن جوجو")
	result, err := application.exec(`INSERT INTO chelle (shom_chelle,hambaft_chelle,w_chelle,machin_chelle) VALUES ('CH-JOJO-GERE', 'هم‌بافت گره جوجو', 90, '')`)
	if err != nil {
		t.Fatal(err)
	}
	chelleID, _ := result.LastInsertId()
	return application, mux, token, supervisorGereDraft{GerezanID: gerezanID, ChelleID: chelleID, Machine: machine}
}

func TestSupervisorEvaluateGereGraphGroundedAndWarnDuplicate(t *testing.T) {
	application, mux, token, draft := newCoachGereFixture(t, "5")
	before := rowCount(t, application, "gere")
	record, evaluation := postSupervisorEvaluate(t, mux, token, "gere", draft)
	requireCoachStatus(t, record, evaluation, "ALLOW")
	if evaluation.GraphVersion != "0.10.0" || evaluation.EvaluatorID != "evaluator:coach-gere" || evaluation.WorkflowID != "W-C01" {
		t.Fatalf("gere graph metadata missing: %+v", evaluation)
	}
	if len(evaluation.Steps) != 4 || evaluation.Steps[3].State != "current" {
		t.Fatalf("gere steps = %+v", evaluation.Steps)
	}
	if rowCount(t, application, "gere") != before {
		t.Fatal("gere evaluator wrote rows")
	}
	if _, err := application.exec(`INSERT INTO gere (name_gere,shom_chelle_gere,machin_gere,chelle_id_gere) VALUES ('گره‌زن جوجو','CH-JOJO-GERE','5',?)`, draft.ChelleID); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`UPDATE chelle SET machin_chelle='5' WHERE id_chelle=?`, draft.ChelleID); err != nil {
		t.Fatal(err)
	}
	record, evaluation = postSupervisorEvaluate(t, mux, token, "gere", draft)
	requireCoachStatus(t, record, evaluation, "WARN")
	if finding, ok := coachFindingByRule(evaluation, "C-002"); !ok || finding.Decision != "WARN" {
		t.Fatalf("duplicate warning missing: %+v", evaluation.Findings)
	}
}

func TestSupervisorEvaluateGereDetectsOtherMachineHistoryAndEditing(t *testing.T) {
	application, mux, token, draft := newCoachGereFixture(t, "5")
	if _, err := application.exec(`INSERT INTO gere (name_gere,shom_chelle_gere,machin_gere,chelle_id_gere) VALUES ('گره‌زن جوجو','CH-JOJO-GERE','9',?)`, draft.ChelleID); err != nil {
		t.Fatal(err)
	}
	record, evaluation := postSupervisorEvaluate(t, mux, token, "gere", draft)
	requireCoachStatus(t, record, evaluation, "GUIDE")
	if finding, ok := coachFindingByRule(evaluation, "B-008"); !ok || finding.ReasonCode == "" {
		t.Fatalf("other-machine guidance missing: %+v", evaluation.Findings)
	}
	edit := draft
	edit.ID = 7
	_, evaluation = postSupervisorEvaluate(t, mux, token, "gere", edit)
	if evaluation.GlobalStatus != "UNKNOWN" || !hasCoachRule(evaluation, "PILOT-EDIT-001") {
		t.Fatalf("gere edit should be UNKNOWN: %+v", evaluation)
	}
}

func newCoachNakhSalonFixture(t *testing.T) (*app, *http.ServeMux, string, supervisorNakhSalonDraft, int64) {
	t.Helper()
	application, mux, token := newSupervisorSalonTestApp(t)
	owner := "مشتری پود جوجو"
	otherOwner := "مالک دیگر پود جوجو"
	ham := "هم‌بافت پود جوجو"
	nakh := "نخ پود جوجو"
	insertCoachLookup(t, application, "mosh_name", "id_mosh_name", "name_mosh", owner)
	insertCoachLookup(t, application, "mosh_name", "id_mosh_name", "name_mosh", otherOwner)
	insertCoachLookup(t, application, "nakh_name", "id_nakh_name", "name_nakh_name", nakh)
	if _, err := application.exec(`INSERT INTO nakh_vor
		(tarikh_nakh_vor,hambaft_nakh_vor,w_vor_nakh_vor,moshname_nakh_vor,nakh_name_nakh_vor)
		VALUES ('1405/10/01',?,100,?,?)`, ham, owner, nakh); err != nil {
		t.Fatal(err)
	}
	result, err := application.exec(`INSERT INTO chelle
		(shom_chelle,hambaft_chelle,w_chelle,machin_chelle,mosh_chelle,nakh_chelle)
		VALUES ('CH-JOJO-WEFT','هم‌بافت تار جوجو',200,'5',?,?)`, owner, nakh)
	if err != nil {
		t.Fatal(err)
	}
	chelleID, _ := result.LastInsertId()
	draft := supervisorNakhSalonDraft{
		Machine: "5", HamNakh: ham, Weight: 10, ChelleID: chelleID,
		MoshName: owner, NakhName: nakh, VorKhor: "vorud",
	}
	return application, mux, token, draft, chelleID
}

func TestSupervisorEvaluateNakhSalonIsReadOnlyAndGuidesStockOwnerAndActiveChelle(t *testing.T) {
	application, mux, token, draft, chelleID := newCoachNakhSalonFixture(t)
	before := []int{rowCount(t, application, "nakh_salon"), rowCount(t, application, "offline_weft_reservations")}
	record, evaluation := postSupervisorEvaluate(t, mux, token, "nakh-salon", draft)
	requireCoachStatus(t, record, evaluation, "ALLOW")
	if evaluation.GraphVersion != "0.10.0" || evaluation.EvaluatorID != "evaluator:coach-weft" ||
		evaluation.WorkflowID != "W-D01" || evaluation.RuleSetVersion != "jojo-coach-0.1.0" {
		t.Fatalf("weft graph metadata missing: %+v", evaluation)
	}
	if len(evaluation.Steps) != 5 || evaluation.Steps[4].State != "current" {
		t.Fatalf("weft steps = %+v", evaluation.Steps)
	}
	after := []int{rowCount(t, application, "nakh_salon"), rowCount(t, application, "offline_weft_reservations")}
	if before[0] != after[0] || before[1] != after[1] {
		t.Fatalf("weft evaluator wrote rows: before=%v after=%v", before, after)
	}
	shortage := draft
	shortage.Weight = 1000
	_, evaluation = postSupervisorEvaluate(t, mux, token, "nakh-salon", shortage)
	if finding, ok := coachFindingByRule(evaluation, "D-003"); !ok || finding.Numbers["available"] != 100 || finding.Numbers["required"] != 1000 {
		t.Fatalf("warehouse shortage guidance missing: %+v", evaluation.Findings)
	}
	owner := draft
	owner.MoshName = "مالک دیگر پود جوجو"
	_, evaluation = postSupervisorEvaluate(t, mux, token, "nakh-salon", owner)
	if evaluation.GlobalStatus != "WARN" || !hasCoachRule(evaluation, "D-002") {
		t.Fatalf("owner mismatch should be WARN: %+v", evaluation)
	}
	active := draft
	active.Machine = "6"
	_, evaluation = postSupervisorEvaluate(t, mux, token, "nakh-salon", active)
	if evaluation.GlobalStatus != "GUIDE" || !hasCoachRule(evaluation, "D-001") {
		t.Fatalf("wrong machine should be GUIDE: %+v", evaluation)
	}
	if _, err := application.exec(`SELECT ?`, chelleID); err != nil {
		t.Fatal(err)
	}
}

func TestSupervisorEvaluateNakhSalonSeesOfflineReservationConflict(t *testing.T) {
	application, mux, token, draft, chelleID := newCoachNakhSalonFixture(t)
	if _, err := application.exec(`INSERT INTO nakh_salon
		(tarikh_nakh_salon,shom_machin_nakh_salon,ham_nakh_salon,w_nakh_salon,shom_chelle_nakh_salon,mosh_name_nakh_salon,vor_khor_nakh_salon,nakh_name_nakh_salon,chelle_id_nakh_salon)
		VALUES ('1405/10/01','5',?,100,'CH-JOJO-WEFT',?,'vorud',?,?)`, draft.HamNakh, draft.MoshName, draft.NakhName, chelleID); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO offline_weft_reservations
		(device_id,machine,chelle_id,shom_chelle,hambaft,locked_kg,created_at,updated_at)
		VALUES ('device-coach','5',?,'CH-JOJO-WEFT',?,70,'2026-12-25T20:00:00Z','2026-12-25T20:00:00Z')`, chelleID, draft.HamNakh); err != nil {
		t.Fatal(err)
	}
	returnDraft := draft
	returnDraft.VorKhor = "khoroj"
	returnDraft.Weight = 60
	record, evaluation := postSupervisorEvaluate(t, mux, token, "nakh-salon", returnDraft)
	requireCoachStatus(t, record, evaluation, "GUIDE")
	if finding, ok := coachFindingByRule(evaluation, "D-004"); !ok || !strings.Contains(finding.Message, "رزرو") {
		t.Fatalf("offline reservation conflict missing: %+v", evaluation.Findings)
	}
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
	if evaluation.GraphVersion != "0.10.0" || evaluation.WorkflowID != "W-E01" ||
		evaluation.EvaluatorID != "evaluator:salon-state" || evaluation.RuleSetVersion != supervisorGuideRuleSet {
		t.Fatalf("salon graph metadata missing: %+v", evaluation)
	}
}
