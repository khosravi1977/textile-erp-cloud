package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"testing"

	"textile-operational-cycle/internal/supervisorgraph"
)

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

func coachNakhSalonGraph(t *testing.T) *supervisorgraph.Graph {
	t.Helper()
	graph, err := supervisorgraph.Load()
	if err != nil {
		t.Fatal(err)
	}
	return graph
}

func evaluateCoachNakhSalon(t *testing.T, application *app, draft supervisorNakhSalonDraft) supervisorEvaluation {
	t.Helper()
	return application.evaluateSupervisorNakhSalon(context.Background(), coachNakhSalonGraph(t), draft)
}

func nakhSalonCoachRowCounts(t *testing.T, application *app) []int {
	t.Helper()
	tables := []string{"nakh_salon", "nakh_vor", "nakh_khor", "offline_weft_reservations",
		"chelle", "mosh_name", "nakh_name", "salon", "production_waste"}
	counts := make([]int, len(tables))
	for i, table := range tables {
		counts[i] = rowCount(t, application, table)
	}
	return counts
}

func requireNakhSalonRowsUnchanged(t *testing.T, application *app, before []int) {
	t.Helper()
	after := nakhSalonCoachRowCounts(t, application)
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("nakh-salon evaluator wrote rows: before=%v after=%v", before, after)
		}
	}
}

func requireNakhSalonFindingsActive(t *testing.T, evaluation supervisorEvaluation) {
	t.Helper()
	graph := coachNakhSalonGraph(t)
	for _, finding := range evaluation.Findings {
		if !graph.HasActiveRule(evaluation.EvaluatorID, finding.RuleID) {
			t.Fatalf("finding uses a rule that is not active for %s: %+v", evaluation.EvaluatorID, finding)
		}
	}
}

func requireNakhSalonFinding(t *testing.T, evaluation supervisorEvaluation, ruleID string) supervisorSalonNumber {
	t.Helper()
	finding, ok := coachFindingByRule(evaluation, ruleID)
	if !ok {
		t.Fatalf("missing finding %s: %+v", ruleID, evaluation.Findings)
	}
	requireNakhSalonFindingsActive(t, evaluation)
	return finding
}

func nakhSalonCoachStepStates(evaluation supervisorEvaluation) string {
	states := make([]string, 0, len(evaluation.Steps))
	for _, step := range evaluation.Steps {
		states = append(states, step.State)
	}
	return strings.Join(states, ",")
}

func requireNakhSalonMetadata(t *testing.T, evaluation supervisorEvaluation, graph *supervisorgraph.Graph, operation string) {
	t.Helper()
	if evaluation.Operation != operation || evaluation.Surface != "nakh-salon" ||
		evaluation.EvaluatorID != "evaluator:coach-weft" || evaluation.WorkflowID != "W-D01" ||
		evaluation.GraphVersion != graph.GraphVersion || evaluation.RuleSetVersion != "jojo-coach-0.1.0" ||
		evaluation.Mode != "coach-readonly" {
		t.Fatalf("nakh-salon metadata missing: %+v", evaluation)
	}
	if len(evaluation.Steps) != 5 {
		t.Fatalf("nakh-salon steps=%+v", evaluation.Steps)
	}
	for i, key := range []string{"draft_fields", "chelle_active", "owner_acceptance", "stock", "ready"} {
		if evaluation.Steps[i].Key != key {
			t.Fatalf("nakh-salon step %d=%+v want %s", i, evaluation.Steps[i], key)
		}
	}
}

// insertCoachNakhSalonRow seeds one existing nakh_salon row so edit-draft tests
// have a real target for the UPDATE branch of nakhSalon(). storedWeight is the
// signed w_nakh_salon value the handler would have saved (positive for vorud,
// negative for khoroj). This is fixture setup only; the evaluator only reads.
func insertCoachNakhSalonRow(t *testing.T, application *app, draft supervisorNakhSalonDraft, storedWeight float64) int64 {
	t.Helper()
	var shom string
	if err := application.queryRow(`SELECT shom_chelle FROM chelle WHERE id_chelle=?`, draft.ChelleID).Scan(&shom); err != nil {
		t.Fatal(err)
	}
	result, err := application.exec(`INSERT INTO nakh_salon
		(tarikh_nakh_salon,shom_machin_nakh_salon,ham_nakh_salon,w_nakh_salon,shom_chelle_nakh_salon,mosh_name_nakh_salon,vor_khor_nakh_salon,nakh_name_nakh_salon,chelle_id_nakh_salon)
		VALUES ('1405/10/01',?,?,?,?,?,?,?,?)`,
		normalizeStoredMachine(draft.Machine), strings.TrimSpace(draft.HamNakh), storedWeight, shom,
		draft.MoshName, draft.VorKhor, draft.NakhName, draft.ChelleID)
	if err != nil {
		t.Fatal(err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// coachNakhSalonRowSnapshot returns every column nakhSalon() writes for one row
// so edit tests can prove the evaluator left the target untouched.
func coachNakhSalonRowSnapshot(t *testing.T, application *app, id int64) string {
	t.Helper()
	var tarikh, machine, ham, shom, mosh, vorKhor, nakh string
	var weight float64
	var chelleID int64
	err := application.queryRow(`SELECT COALESCE(tarikh_nakh_salon,''),COALESCE(shom_machin_nakh_salon,''),
		COALESCE(ham_nakh_salon,''),COALESCE(w_nakh_salon,0),COALESCE(shom_chelle_nakh_salon,''),
		COALESCE(mosh_name_nakh_salon,''),COALESCE(vor_khor_nakh_salon,''),
		COALESCE(nakh_name_nakh_salon,''),COALESCE(chelle_id_nakh_salon,0)
		FROM nakh_salon WHERE id_nakh_salon=?`, id).
		Scan(&tarikh, &machine, &ham, &weight, &shom, &mosh, &vorKhor, &nakh, &chelleID)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%s|%s|%s|%.3f|%s|%s|%s|%s|%d",
		tarikh, machine, ham, weight, shom, mosh, vorKhor, nakh, chelleID)
}

func TestSupervisorNakhSalonReadyIsReadOnlyAndGuidesStockOwnerAndActiveChelle(t *testing.T) {
	application, mux, token, draft, _ := newCoachNakhSalonFixture(t)
	graph := coachNakhSalonGraph(t)
	before := nakhSalonCoachRowCounts(t, application)

	record, evaluation := postSupervisorEvaluate(t, mux, token, "nakh-salon", draft)
	requireCoachStatus(t, record, evaluation, "ALLOW")
	requireNakhSalonMetadata(t, evaluation, graph, "production_weft.create")
	if len(evaluation.Findings) != 0 {
		t.Fatalf("ready draft findings=%+v", evaluation.Findings)
	}
	if states := nakhSalonCoachStepStates(evaluation); states != "done,done,done,done,current" {
		t.Fatalf("weft steps=%s: %+v", states, evaluation.Steps)
	}
	for i := 0; i < 4; i++ {
		if evaluation.Steps[i].State != "done" || evaluation.Steps[i].Evidence == "" {
			t.Fatalf("weft step %d=%+v, want done with evidence", i, evaluation.Steps[i])
		}
	}
	requireNakhSalonRowsUnchanged(t, application, before)

	shortage := draft
	shortage.Weight = 1000
	_, evaluation = postSupervisorEvaluate(t, mux, token, "nakh-salon", shortage)
	finding := requireNakhSalonFinding(t, evaluation, "D-003")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "WAREHOUSE_SHORTAGE" ||
		finding.Numbers["available"] != 100 || finding.Numbers["required"] != 1000 {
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

	requireNakhSalonRowsUnchanged(t, application, before)
}

func TestSupervisorNakhSalonSeesOfflineReservationConflict(t *testing.T) {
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

func TestSupervisorNakhSalonEditAllowsExistingRowWithoutWriting(t *testing.T) {
	application, mux, token, draft, _ := newCoachNakhSalonFixture(t)
	rowID := insertCoachNakhSalonRow(t, application, draft, 90)
	graph := coachNakhSalonGraph(t)
	before := nakhSalonCoachRowCounts(t, application)
	beforeRow := coachNakhSalonRowSnapshot(t, application, rowID)

	// The old row (90 vorud) is excluded by the handler's warehouse guard, so
	// the whole 100 kg inbound becomes available to the edited row. The edit is
	// submitted through the HTTP endpoint to prove id/editing_id survive JSON.
	edit := draft
	edit.EditingID = rowID
	edit.Weight = 100
	record, evaluation := postSupervisorEvaluate(t, mux, token, "nakh-salon", edit)
	requireCoachStatus(t, record, evaluation, "ALLOW")
	requireNakhSalonMetadata(t, evaluation, graph, "production_weft.update")
	if len(evaluation.Findings) != 0 {
		t.Fatalf("valid edit findings=%+v", evaluation.Findings)
	}
	if states := nakhSalonCoachStepStates(evaluation); states != "done,done,done,done,current" {
		t.Fatalf("valid edit steps=%s: %+v", states, evaluation.Steps)
	}
	for _, forbidden := range []string{"E-002", "D-003", "G-002"} {
		if hasCoachRule(evaluation, forbidden) {
			t.Fatalf("valid edit must not carry %s: %+v", forbidden, evaluation.Findings)
		}
	}
	for _, want := range []string{
		fmt.Sprintf("edit_id=%d", rowID), "exists=true", "old_weight=90.000",
		"old_machine=5", "movement=vorud", "weight=100.000",
	} {
		if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, want) {
			t.Fatalf("edit draft_fields evidence=%q does not contain %q", evidence, want)
		}
	}
	for _, want := range []string{
		fmt.Sprintf("edit_id=%d", rowID), "old_weight=90.000", "movement=vorud", "weight=100.000",
		"inbound=100.000", "outbound=0.000", "salon_net=0.000", "available=100.000", "required=100.000",
	} {
		if evidence := evaluation.Steps[3].Evidence; !strings.Contains(evidence, want) {
			t.Fatalf("edit stock evidence=%q does not contain %q", evidence, want)
		}
	}
	requireNakhSalonRowsUnchanged(t, application, before)
	if afterRow := coachNakhSalonRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("nakh-salon evaluator changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}

	// editing_id alone is the draft-only fallback; id takes precedence when both
	// are present (the handler reads only id).
	for name, variant := range map[string]supervisorNakhSalonDraft{
		"editing_id fallback": func() supervisorNakhSalonDraft {
			d := draft
			d.EditingID, d.Weight = rowID, 50
			return d
		}(),
		"id wins over editing_id": func() supervisorNakhSalonDraft {
			d := draft
			d.ID, d.EditingID, d.Weight = rowID, 999999, 50
			return d
		}(),
		"id": func() supervisorNakhSalonDraft {
			d := draft
			d.ID, d.Weight = rowID, 50
			return d
		}(),
	} {
		got := evaluateCoachNakhSalon(t, application, variant)
		if !got.Success || got.GlobalStatus != "ALLOW" || got.Operation != "production_weft.update" || len(got.Findings) != 0 {
			t.Fatalf("%s: valid edit status=%s op=%s findings=%+v", name, got.GlobalStatus, got.Operation, got.Findings)
		}
	}
	requireNakhSalonRowsUnchanged(t, application, before)
	if afterRow := coachNakhSalonRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("nakh-salon evaluator changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
}

func TestSupervisorNakhSalonEditGuidesMissingRecord(t *testing.T) {
	application, _, _, draft, _ := newCoachNakhSalonFixture(t)
	before := nakhSalonCoachRowCounts(t, application)

	for _, tc := range []struct {
		name   string
		wantID int64
		mutate func(*supervisorNakhSalonDraft)
	}{
		{name: "editing_id", wantID: 4242, mutate: func(d *supervisorNakhSalonDraft) { d.EditingID = 4242 }},
		{name: "id", wantID: 4243, mutate: func(d *supervisorNakhSalonDraft) { d.ID = 4243 }},
		{name: "both", wantID: 4244, mutate: func(d *supervisorNakhSalonDraft) { d.ID, d.EditingID = 4244, 4244 }},
		{name: "id wins over a different editing_id", wantID: 4245, mutate: func(d *supervisorNakhSalonDraft) { d.ID, d.EditingID = 4245, 4246 }},
	} {
		edit := draft
		tc.mutate(&edit)
		evaluation := evaluateCoachNakhSalon(t, application, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "production_weft.update" {
			t.Fatalf("%s: missing edit target status=%s op=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("%s: missing edit target should only guide the missing row: %+v", tc.name, evaluation.Findings)
		}
		finding := requireNakhSalonFinding(t, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "NOT_FOUND" || finding.NextAction == nil ||
			finding.NextAction.Tab != "nakh-salon" || finding.NextAction.Field != "id" ||
			finding.Numbers["edit_id"] != float64(tc.wantID) ||
			!strings.Contains(finding.Message, fmt.Sprintf("%d", tc.wantID)) ||
			!strings.Contains(finding.Message, "پیدا نشد") {
			t.Fatalf("%s: missing edit target guidance=%+v", tc.name, finding)
		}
		if states := nakhSalonCoachStepStates(evaluation); states != "current,remaining,remaining,remaining,remaining" {
			t.Fatalf("%s: missing edit target step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" {
				t.Fatalf("%s: missing edit target marked a step done: %+v", tc.name, evaluation.Steps)
			}
		}
	}

	// An edit draft with an empty form is still checked against the row it
	// names: the missing row is guided as E-002, not the old blanket
	// PILOT-EDIT-001 UNKNOWN or a field-completeness guide.
	emptyEdit := supervisorNakhSalonDraft{EditingID: 7}
	evaluation := evaluateCoachNakhSalon(t, application, emptyEdit)
	if evaluation.GlobalStatus != "GUIDE" || hasCoachRule(evaluation, "PILOT-EDIT-001") ||
		hasCoachRule(evaluation, "G-002") {
		t.Fatalf("empty editing draft should guide the missing row, not PILOT-EDIT-001: %+v", evaluation)
	}
	finding := requireNakhSalonFinding(t, evaluation, "E-002")
	if finding.ReasonCode != "NOT_FOUND" || finding.NextAction == nil || finding.NextAction.Field != "id" {
		t.Fatalf("empty editing draft guidance=%+v", finding)
	}

	requireNakhSalonRowsUnchanged(t, application, before)
}

func TestSupervisorNakhSalonEditUsesCreateFieldRules(t *testing.T) {
	application, _, _, draft, _ := newCoachNakhSalonFixture(t)
	rowID := insertCoachNakhSalonRow(t, application, draft, 10)
	before := nakhSalonCoachRowCounts(t, application)
	beforeRow := coachNakhSalonRowSnapshot(t, application, rowID)

	const noSteps = "current,remaining,remaining,remaining,remaining"
	const fieldsDone = "done,current,remaining,remaining,remaining"
	const activeDone = "done,done,current,remaining,remaining"
	const ownerDone = "done,done,done,current,remaining"

	for _, tc := range []struct {
		name       string
		ruleID     string
		decision   string
		reason     string
		wantTab    string
		wantField  string
		wantStates string
		mutate     func(*supervisorNakhSalonDraft)
	}{
		{name: "missing machine", ruleID: "E-002", decision: "GUIDE", reason: "DRAFT_INCOMPLETE", wantTab: "nakh-salon", wantField: "form", wantStates: noSteps,
			mutate: func(d *supervisorNakhSalonDraft) { d.Machine = "   " }},
		{name: "missing hambaft", ruleID: "E-002", decision: "GUIDE", reason: "DRAFT_INCOMPLETE", wantTab: "nakh-salon", wantField: "form", wantStates: noSteps,
			mutate: func(d *supervisorNakhSalonDraft) { d.HamNakh = "   " }},
		{name: "zero weight", ruleID: "E-002", decision: "GUIDE", reason: "DRAFT_INCOMPLETE", wantTab: "nakh-salon", wantField: "form", wantStates: noSteps,
			mutate: func(d *supervisorNakhSalonDraft) { d.Weight = 0 }},
		{name: "negative weight", ruleID: "E-002", decision: "GUIDE", reason: "DRAFT_INCOMPLETE", wantTab: "nakh-salon", wantField: "form", wantStates: noSteps,
			mutate: func(d *supervisorNakhSalonDraft) { d.Weight = -1 }},
		{name: "nan weight", ruleID: "E-002", decision: "GUIDE", reason: "DRAFT_INCOMPLETE", wantTab: "nakh-salon", wantField: "form", wantStates: noSteps,
			mutate: func(d *supervisorNakhSalonDraft) { d.Weight = math.NaN() }},
		{name: "infinite weight", ruleID: "E-002", decision: "GUIDE", reason: "DRAFT_INCOMPLETE", wantTab: "nakh-salon", wantField: "form", wantStates: noSteps,
			mutate: func(d *supervisorNakhSalonDraft) { d.Weight = math.Inf(1) }},
		{name: "missing chelle", ruleID: "E-002", decision: "GUIDE", reason: "DRAFT_INCOMPLETE", wantTab: "nakh-salon", wantField: "form", wantStates: noSteps,
			mutate: func(d *supervisorNakhSalonDraft) { d.ChelleID = 0 }},
		{name: "missing owner", ruleID: "E-002", decision: "GUIDE", reason: "DRAFT_INCOMPLETE", wantTab: "nakh-salon", wantField: "form", wantStates: noSteps,
			mutate: func(d *supervisorNakhSalonDraft) { d.MoshName = "  " }},
		{name: "missing yarn", ruleID: "E-002", decision: "GUIDE", reason: "DRAFT_INCOMPLETE", wantTab: "nakh-salon", wantField: "form", wantStates: noSteps,
			mutate: func(d *supervisorNakhSalonDraft) { d.NakhName = " " }},
		{name: "invalid direction", ruleID: "E-002", decision: "GUIDE", reason: "DRAFT_INCOMPLETE", wantTab: "nakh-salon", wantField: "form", wantStates: noSteps,
			mutate: func(d *supervisorNakhSalonDraft) { d.VorKhor = "bazgasht" }},
		{name: "invalid machine", ruleID: "E-002", decision: "GUIDE", reason: "INVALID_MACHINE", wantTab: "nakh-salon", wantField: "chelle_id", wantStates: noSteps,
			mutate: func(d *supervisorNakhSalonDraft) { d.Machine = "5.5" }},
		{name: "unknown chelle id", ruleID: "D-001", decision: "GUIDE", reason: "CHELLE_NOT_ACTIVE", wantTab: "gere", wantStates: noSteps,
			mutate: func(d *supervisorNakhSalonDraft) { d.ChelleID = 999999 }},
		{name: "chelle active on another machine", ruleID: "D-001", decision: "GUIDE", reason: "CHELLE_NOT_ACTIVE", wantTab: "gere", wantStates: fieldsDone,
			mutate: func(d *supervisorNakhSalonDraft) { d.Machine = "6" }},
		{name: "owner mismatch without confirmation", ruleID: "D-002", decision: "WARN", reason: "OWNER_MISMATCH_CONFIRM_REQUIRED", wantStates: activeDone,
			mutate: func(d *supervisorNakhSalonDraft) { d.MoshName = "مالک دیگر پود جوجو" }},
		{name: "unknown owner with mismatch confirmed", ruleID: "D-008", decision: "GUIDE", reason: "INVALID_OWNER_OR_YARN", wantStates: ownerDone,
			mutate: func(d *supervisorNakhSalonDraft) {
				d.MoshName, d.AllowOwnerMismatch = "مالک ناموجود نخ سالن جوجو", true
			}},
		{name: "unknown yarn", ruleID: "D-008", decision: "GUIDE", reason: "INVALID_OWNER_OR_YARN", wantStates: ownerDone,
			mutate: func(d *supervisorNakhSalonDraft) { d.NakhName = "نخ ناموجود نخ سالن جوجو" }},
	} {
		edit := draft
		edit.ID = rowID
		tc.mutate(&edit)
		evaluation := evaluateCoachNakhSalon(t, application, edit)
		if !evaluation.Success || evaluation.GlobalStatus != tc.decision || evaluation.Operation != "production_weft.update" {
			t.Fatalf("%s: invalid edit field status=%s op=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") || hasCoachRule(evaluation, "G-002") {
			t.Fatalf("%s: invalid edit field should be one plain %s guide: %+v", tc.name, tc.ruleID, evaluation.Findings)
		}
		finding := requireNakhSalonFinding(t, evaluation, tc.ruleID)
		if finding.Decision != tc.decision || finding.ReasonCode != tc.reason {
			t.Fatalf("%s: invalid edit field guidance=%+v", tc.name, finding)
		}
		if tc.wantTab == "" {
			if finding.NextAction != nil {
				t.Fatalf("%s: unexpected next action=%+v", tc.name, finding.NextAction)
			}
		} else if finding.NextAction == nil || finding.NextAction.Tab != tc.wantTab || finding.NextAction.Field != tc.wantField {
			t.Fatalf("%s: invalid edit field next action=%+v want tab=%s field=%s", tc.name, finding.NextAction, tc.wantTab, tc.wantField)
		}
		if states := nakhSalonCoachStepStates(evaluation); states != tc.wantStates {
			t.Fatalf("%s: invalid edit field step states=%s want=%s: %+v", tc.name, states, tc.wantStates, evaluation.Steps)
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("%s: invalid edit evaluation is not JSON-safe: %v", tc.name, err)
		}
	}

	requireNakhSalonRowsUnchanged(t, application, before)
	if afterRow := coachNakhSalonRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("invalid nakh-salon edit evaluation changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
}

func TestSupervisorNakhSalonEditMirrorsWarehouseBalanceGuard(t *testing.T) {
	t.Run("same-key edit reverses the old row", func(t *testing.T) {
		application, _, _, draft, _ := newCoachNakhSalonFixture(t)
		rowID := insertCoachNakhSalonRow(t, application, draft, 90)
		before := nakhSalonCoachRowCounts(t, application)
		beforeRow := coachNakhSalonRowSnapshot(t, application, rowID)

		edit := draft
		edit.ID = rowID
		edit.Weight = 100
		evaluation := evaluateCoachNakhSalon(t, application, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "production_weft.update" || len(evaluation.Findings) != 0 {
			t.Fatalf("same-key edit using the reversed old weight should be ALLOW: status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		for _, want := range []string{
			fmt.Sprintf("edit_id=%d", rowID), "old_weight=90.000", "inbound=100.000", "outbound=0.000",
			"salon_net=0.000", "available=100.000", "required=100.000",
		} {
			if evidence := evaluation.Steps[3].Evidence; !strings.Contains(evidence, want) {
				t.Fatalf("same-key edit stock evidence=%q does not contain %q", evidence, want)
			}
		}
		requireNakhSalonRowsUnchanged(t, application, before)
		if afterRow := coachNakhSalonRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("same-key edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
		}

		// Same 0.001 kg tolerance as the handler: a deficit beyond it guides a
		// warehouse shortage and carries the reversed balance numbers.
		edit.Weight = 100.002
		evaluation = evaluateCoachNakhSalon(t, application, edit)
		if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "production_weft.update" ||
			len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("shortage edit should be one plain D-003 guide: %+v", evaluation)
		}
		finding := requireNakhSalonFinding(t, evaluation, "D-003")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "WAREHOUSE_SHORTAGE" ||
			finding.Numbers["available"] != 100 || finding.Numbers["required"] != 100.002 ||
			math.Abs(finding.Numbers["deficit"]-0.002) > 0.0000001 ||
			finding.Numbers["edit_id"] != float64(rowID) || finding.Numbers["old_weight"] != 90 {
			t.Fatalf("shortage edit guidance=%+v", finding)
		}
		if states := nakhSalonCoachStepStates(evaluation); states != "done,done,done,current,remaining" {
			t.Fatalf("shortage edit step states=%s: %+v", states, evaluation.Steps)
		}
		requireNakhSalonRowsUnchanged(t, application, before)
		if afterRow := coachNakhSalonRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("shortage edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
		}

		// Inside the tolerance stays ALLOW.
		edit.Weight = 100.0005
		if got := evaluateCoachNakhSalon(t, application, edit); got.GlobalStatus != "ALLOW" || len(got.Findings) != 0 {
			t.Fatalf("deficit inside the 0.001 tolerance should be ALLOW: %+v", got.Findings)
		}
	})

	t.Run("other outbound and salon rows reduce the available balance", func(t *testing.T) {
		application, _, _, draft, _ := newCoachNakhSalonFixture(t)
		rowID := insertCoachNakhSalonRow(t, application, draft, 90)
		other := draft
		other.Weight = 30
		insertCoachNakhSalonRow(t, application, other, 30)
		if _, err := application.exec(`INSERT INTO nakh_khor
			(tarikh_nakh_khor,hambaft_nakh_khor,w_vor_nakh_khor,moshname_nakh_khor,nakh_name_nakh_khor,owner_mosh_nakh_khor,destination_type_nakh_khor)
			VALUES ('1405/10/02',?, -20, ?, ?, ?, 'other')`,
			draft.HamNakh, "مصرف دیگر نخ سالن جوجو", draft.NakhName, draft.MoshName); err != nil {
			t.Fatal(err)
		}
		before := nakhSalonCoachRowCounts(t, application)
		beforeRow := coachNakhSalonRowSnapshot(t, application, rowID)

		// inbound 100 - outbound 20 - other salon 30 = 50 available once the
		// edited row (90) is excluded by id.
		edit := draft
		edit.ID = rowID
		edit.Weight = 50
		evaluation := evaluateCoachNakhSalon(t, application, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "production_weft.update" || len(evaluation.Findings) != 0 {
			t.Fatalf("covered edit status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		for _, want := range []string{
			"inbound=100.000", "outbound=20.000", "salon_net=30.000", "available=50.000", "required=50.000",
		} {
			if evidence := evaluation.Steps[3].Evidence; !strings.Contains(evidence, want) {
				t.Fatalf("covered edit stock evidence=%q does not contain %q", evidence, want)
			}
		}
		requireNakhSalonRowsUnchanged(t, application, before)
		if afterRow := coachNakhSalonRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("covered edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
		}

		edit.Weight = 60
		evaluation = evaluateCoachNakhSalon(t, application, edit)
		if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "production_weft.update" ||
			len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("shortage edit should be one plain D-003 guide: %+v", evaluation)
		}
		finding := requireNakhSalonFinding(t, evaluation, "D-003")
		if finding.ReasonCode != "WAREHOUSE_SHORTAGE" || finding.Numbers["available"] != 50 ||
			finding.Numbers["required"] != 60 || finding.Numbers["deficit"] != 10 ||
			finding.Numbers["edit_id"] != float64(rowID) || finding.Numbers["old_weight"] != 90 ||
			finding.Numbers["inbound"] != 100 || finding.Numbers["outbound"] != 20 || finding.Numbers["salon_net"] != 30 {
			t.Fatalf("shortage edit guidance=%+v", finding)
		}
		if states := nakhSalonCoachStepStates(evaluation); states != "done,done,done,current,remaining" {
			t.Fatalf("shortage edit step states=%s: %+v", states, evaluation.Steps)
		}
		requireNakhSalonRowsUnchanged(t, application, before)
		if afterRow := coachNakhSalonRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("shortage edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("a key change measures the new bucket without the old bucket stock", func(t *testing.T) {
		application, _, _, draft, _ := newCoachNakhSalonFixture(t)
		rowID := insertCoachNakhSalonRow(t, application, draft, 90)
		before := nakhSalonCoachRowCounts(t, application)
		beforeRow := coachNakhSalonRowSnapshot(t, application, rowID)
		newHam := "هم‌بافت تازهٔ ویرایش نخ سالن جوجو"
		edit := draft
		edit.ID = rowID
		edit.HamNakh = newHam
		edit.Weight = 10

		// The new (owner, hambaft, yarn) bucket has no inbound: the old bucket's
		// 100 kg must not cover the edit.
		evaluation := evaluateCoachNakhSalon(t, application, edit)
		finding := requireNakhSalonFinding(t, evaluation, "D-003")
		if evaluation.GlobalStatus != "GUIDE" || finding.ReasonCode != "WAREHOUSE_SHORTAGE" ||
			finding.Numbers["available"] != 0 || finding.Numbers["required"] != 10 ||
			finding.Numbers["deficit"] != 10 || finding.Numbers["inbound"] != 0 {
			t.Fatalf("empty new bucket edit should guide a zero balance: status=%s finding=%+v", evaluation.GlobalStatus, finding)
		}
		if states := nakhSalonCoachStepStates(evaluation); states != "done,done,done,current,remaining" {
			t.Fatalf("empty new bucket step states=%s: %+v", states, evaluation.Steps)
		}

		// Seed 25 kg inbound for the new bucket; an edit of exactly 25 is ALLOW.
		if _, err := application.exec(`INSERT INTO nakh_vor
			(tarikh_nakh_vor,hambaft_nakh_vor,w_vor_nakh_vor,moshname_nakh_vor,nakh_name_nakh_vor)
			VALUES ('1405/10/02',?,25,?,?)`, newHam, draft.MoshName, draft.NakhName); err != nil {
			t.Fatal(err)
		}
		before = nakhSalonCoachRowCounts(t, application)
		edit.Weight = 25
		evaluation = evaluateCoachNakhSalon(t, application, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("edit covered by the new bucket should be ALLOW: %+v", evaluation)
		}
		for _, want := range []string{
			"inbound=25.000", "available=25.000", "required=25.000", "salon_net=0.000",
		} {
			if evidence := evaluation.Steps[3].Evidence; !strings.Contains(evidence, want) {
				t.Fatalf("key change stock evidence=%q does not contain %q", evidence, want)
			}
		}
		requireNakhSalonRowsUnchanged(t, application, before)
		if afterRow := coachNakhSalonRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("key change edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
		}
	})
}

func TestSupervisorNakhSalonEditMirrorsMachineWeftBalanceGuard(t *testing.T) {
	application, _, _, draft, _ := newCoachNakhSalonFixture(t)
	// A 100 kg allocation plus two returns for the same machine/chelle/owner/
	// hambaft/yarn: the edited row is -10 and another return is -20.
	insertCoachNakhSalonRow(t, application, draft, 100)
	returnDraft := draft
	returnDraft.VorKhor, returnDraft.Weight = "khoroj", 10
	rowID := insertCoachNakhSalonRow(t, application, returnDraft, -10)
	other := returnDraft
	other.Weight = 20
	insertCoachNakhSalonRow(t, application, other, -20)
	before := nakhSalonCoachRowCounts(t, application)
	beforeRow := coachNakhSalonRowSnapshot(t, application, rowID)

	// Excluding the edited -10 leaves 100 - 20 = 80 kg assigned to the machine,
	// so the edit to 80 is accepted (and reversing is unnecessary here: the
	// positive allocation alone would only allow 70 without the exclusion).
	edit := returnDraft
	edit.ID = rowID
	edit.Weight = 80
	evaluation := evaluateCoachNakhSalon(t, application, edit)
	if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "production_weft.update" || len(evaluation.Findings) != 0 {
		t.Fatalf("khoroj edit within the machine balance should be ALLOW: status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	for _, want := range []string{
		"movement=khoroj", "weight=80.000", "assigned=80.000", "required=80.000",
		"old_weight=-10.000", fmt.Sprintf("edit_id=%d", rowID),
	} {
		if evidence := evaluation.Steps[3].Evidence; !strings.Contains(evidence, want) {
			t.Fatalf("khoroj edit stock evidence=%q does not contain %q", evidence, want)
		}
	}
	requireNakhSalonRowsUnchanged(t, application, before)
	if afterRow := coachNakhSalonRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("khoroj edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}

	edit.Weight = 80.002
	evaluation = evaluateCoachNakhSalon(t, application, edit)
	if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "production_weft.update" ||
		len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
		t.Fatalf("khoroj shortage edit should be one plain D-003 guide: %+v", evaluation)
	}
	finding := requireNakhSalonFinding(t, evaluation, "D-003")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "MACHINE_WEFT_SHORTAGE" ||
		finding.Numbers["available"] != 80 || finding.Numbers["required"] != 80.002 ||
		math.Abs(finding.Numbers["deficit"]-0.002) > 0.0000001 ||
		finding.Numbers["edit_id"] != float64(rowID) || finding.Numbers["old_weight"] != -10 {
		t.Fatalf("khoroj shortage edit guidance=%+v", finding)
	}
	if states := nakhSalonCoachStepStates(evaluation); states != "done,done,done,current,remaining" {
		t.Fatalf("khoroj shortage edit step states=%s: %+v", states, evaluation.Steps)
	}
	requireNakhSalonRowsUnchanged(t, application, before)
	if afterRow := coachNakhSalonRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("khoroj shortage edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
}

func TestSupervisorNakhSalonEditMirrorsHallStockAndReservationChecks(t *testing.T) {
	t.Run("reducing an old allocation below what weft production already wove is blocked", func(t *testing.T) {
		application, _, _, draft, chelleID := newCoachNakhSalonFixture(t)
		rowID := insertCoachNakhSalonRow(t, application, draft, 90)
		// 100 kg of roll at 50% weft consumes 50 kg of this hambaft's weft, so
		// the on-machine batch balance is 40 and only 40 kg can be reversed.
		if _, err := application.exec(`INSERT INTO salon
			(id_salon,w_salon,machin_salon,ham_pod_salon,shom_chelle_salon,chelle_id_salon,ham_chelle_salon,tar_percent_salon,pod_percent_salon)
			VALUES (7101,100,'5',?,'CH-JOJO-WEFT',?,'هم‌بافت تار جوجو',50,50)`, draft.HamNakh, chelleID); err != nil {
			t.Fatal(err)
		}
		before := nakhSalonCoachRowCounts(t, application)
		beforeRow := coachNakhSalonRowSnapshot(t, application, rowID)

		edit := draft
		edit.ID = rowID
		edit.Weight = 49
		evaluation := evaluateCoachNakhSalon(t, application, edit)
		if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "production_weft.update" ||
			len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("stock conflict edit should be one plain D-003 guide: %+v", evaluation)
		}
		finding := requireNakhSalonFinding(t, evaluation, "D-003")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "WEFT_STOCK_CONFLICT" ||
			!strings.Contains(finding.Message, "مانده قابل استفاده") || strings.Contains(finding.Message, "رزرو") ||
			finding.Numbers["edit_id"] != float64(rowID) || finding.Numbers["old_weight"] != 90 ||
			finding.Numbers["weight"] != 49 {
			t.Fatalf("stock conflict edit guidance=%+v", finding)
		}
		if states := nakhSalonCoachStepStates(evaluation); states != "done,done,done,current,remaining" {
			t.Fatalf("stock conflict edit step states=%s: %+v", states, evaluation.Steps)
		}
		requireNakhSalonRowsUnchanged(t, application, before)
		if afterRow := coachNakhSalonRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("stock conflict edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
		}

		// Reversing exactly the 40 kg still on the batch is accepted.
		edit.Weight = 50
		evaluation = evaluateCoachNakhSalon(t, application, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "production_weft.update" || len(evaluation.Findings) != 0 {
			t.Fatalf("edit reversing the remaining batch should be ALLOW: status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		requireNakhSalonRowsUnchanged(t, application, before)
		if afterRow := coachNakhSalonRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("allowed reduced edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("offline reservation blocks an edit that reduces weft under the lock", func(t *testing.T) {
		application, _, _, draft, chelleID := newCoachNakhSalonFixture(t)
		rowID := insertCoachNakhSalonRow(t, application, draft, 90)
		if _, err := application.exec(`INSERT INTO offline_weft_reservations
			(device_id,machine,chelle_id,shom_chelle,hambaft,locked_kg,created_at,updated_at)
			VALUES ('device-nakh-salon-edit','5',?,'CH-JOJO-WEFT',?,70,'2026-12-25T20:00:00Z','2026-12-25T20:00:00Z')`, chelleID, draft.HamNakh); err != nil {
			t.Fatal(err)
		}
		before := nakhSalonCoachRowCounts(t, application)
		beforeRow := coachNakhSalonRowSnapshot(t, application, rowID)

		// Reversing 70 kg (90 -> 20) crosses the 70 kg reservation: only 20 kg
		// of the batch is unreserved.
		edit := draft
		edit.ID = rowID
		edit.Weight = 20
		evaluation := evaluateCoachNakhSalon(t, application, edit)
		if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "production_weft.update" ||
			len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("reservation edit should be one plain D-004 guide: %+v", evaluation)
		}
		finding := requireNakhSalonFinding(t, evaluation, "D-004")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "OFFLINE_RESERVATION_CONFLICT" ||
			!strings.Contains(finding.Message, "رزرو") ||
			finding.Numbers["edit_id"] != float64(rowID) || finding.Numbers["old_weight"] != 90 ||
			finding.Numbers["weight"] != 20 {
			t.Fatalf("reservation edit guidance=%+v", finding)
		}
		if finding.NextAction == nil || finding.NextAction.Tab != "nakh-salon" {
			t.Fatalf("reservation edit next action=%+v", finding.NextAction)
		}
		if states := nakhSalonCoachStepStates(evaluation); states != "done,done,done,current,remaining" {
			t.Fatalf("reservation edit step states=%s: %+v", states, evaluation.Steps)
		}
		requireNakhSalonRowsUnchanged(t, application, before)
		if afterRow := coachNakhSalonRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("reservation edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
		}

		// Reversing exactly the unreserved 20 kg leaves 70 kg against the lock
		// and is accepted.
		edit.Weight = 70
		evaluation = evaluateCoachNakhSalon(t, application, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "production_weft.update" || len(evaluation.Findings) != 0 {
			t.Fatalf("edit leaving exactly the reserved weft should be ALLOW: status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		requireNakhSalonRowsUnchanged(t, application, before)
		if afterRow := coachNakhSalonRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("allowed reservation edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
		}
	})
}

func TestSupervisorNakhSalonEditOwnerMismatchWarningAndConfirmation(t *testing.T) {
	application, _, _, draft, _ := newCoachNakhSalonFixture(t)
	rowID := insertCoachNakhSalonRow(t, application, draft, 10)
	before := nakhSalonCoachRowCounts(t, application)
	beforeRow := coachNakhSalonRowSnapshot(t, application, rowID)
	otherOwner := "مالک دیگر پود جوجو"

	edit := draft
	edit.ID = rowID
	edit.MoshName = otherOwner
	evaluation := evaluateCoachNakhSalon(t, application, edit)
	if evaluation.GlobalStatus != "WARN" || evaluation.Operation != "production_weft.update" {
		t.Fatalf("edit owner mismatch should WARN: status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
	}
	finding := requireNakhSalonFinding(t, evaluation, "D-002")
	if finding.Decision != "WARN" || finding.ReasonCode != "OWNER_MISMATCH_CONFIRM_REQUIRED" ||
		!strings.Contains(finding.Message, otherOwner) {
		t.Fatalf("edit owner mismatch guidance=%+v", finding)
	}
	if states := nakhSalonCoachStepStates(evaluation); states != "done,done,current,remaining,remaining" {
		t.Fatalf("edit owner mismatch step states=%s: %+v", states, evaluation.Steps)
	}
	requireNakhSalonRowsUnchanged(t, application, before)

	// Confirming the mismatch lets the check continue, but the new owner has
	// no warehouse inbound yet: the guide must use the new owner's balance.
	edit.AllowOwnerMismatch = true
	evaluation = evaluateCoachNakhSalon(t, application, edit)
	finding = requireNakhSalonFinding(t, evaluation, "D-003")
	if evaluation.GlobalStatus != "GUIDE" || finding.ReasonCode != "WAREHOUSE_SHORTAGE" ||
		finding.Numbers["available"] != 0 || finding.Numbers["required"] != 10 {
		t.Fatalf("confirmed mismatch with empty new owner bucket guidance=%+v", finding)
	}
	requireNakhSalonRowsUnchanged(t, application, before)

	if _, err := application.exec(`INSERT INTO nakh_vor
		(tarikh_nakh_vor,hambaft_nakh_vor,w_vor_nakh_vor,moshname_nakh_vor,nakh_name_nakh_vor)
		VALUES ('1405/10/02',?,50,?,?)`, draft.HamNakh, otherOwner, draft.NakhName); err != nil {
		t.Fatal(err)
	}
	evaluation = evaluateCoachNakhSalon(t, application, edit)
	if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "production_weft.update" || len(evaluation.Findings) != 0 {
		t.Fatalf("confirmed owner mismatch edit with new owner stock should be ALLOW: status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if states := nakhSalonCoachStepStates(evaluation); states != "done,done,done,done,current" {
		t.Fatalf("confirmed owner mismatch edit step states=%s: %+v", states, evaluation.Steps)
	}
	if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "owner_mismatch=true") {
		t.Fatalf("confirmed owner mismatch evidence=%q", evidence)
	}
	for _, want := range []string{"inbound=50.000", "salon_net=0.000", "available=50.000", "required=10.000"} {
		if evidence := evaluation.Steps[3].Evidence; !strings.Contains(evidence, want) {
			t.Fatalf("confirmed owner mismatch stock evidence=%q does not contain %q", evidence, want)
		}
	}
	if afterRow := coachNakhSalonRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("owner change edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
}

func TestSupervisorNakhSalonEditReportsUnknownWhenFactsUnavailable(t *testing.T) {
	t.Run("closed database", func(t *testing.T) {
		application, _, _, draft, _ := newCoachNakhSalonFixture(t)
		rowID := insertCoachNakhSalonRow(t, application, draft, 10)
		edit := draft
		edit.ID, edit.Weight = rowID, 5
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachNakhSalon(t, application, edit)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success || evaluation.Operation != "production_weft.update" {
			t.Fatalf("closed database edit status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding := requireNakhSalonFinding(t, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("closed database edit guidance=%+v", finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") ||
			hasCoachRule(evaluation, "D-003") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("closed database edit must be UNKNOWN G-002 only: %+v", evaluation.Findings)
		}
		if states := nakhSalonCoachStepStates(evaluation); states != "current,remaining,remaining,remaining,remaining" {
			t.Fatalf("closed database edit step states=%s: %+v", states, evaluation.Steps)
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("closed database edit evaluation is not JSON-safe: %v", err)
		}
	})

	for _, tc := range []struct {
		table      string
		wantStates string
	}{
		{table: "nakh_salon", wantStates: "current,remaining,remaining,remaining,remaining"},
		{table: "chelle", wantStates: "current,remaining,remaining,remaining,remaining"},
		{table: "mosh_name", wantStates: "done,done,done,current,remaining"},
		{table: "nakh_name", wantStates: "done,done,done,current,remaining"},
		{table: "nakh_vor", wantStates: "done,done,done,current,remaining"},
		{table: "nakh_khor", wantStates: "done,done,done,current,remaining"},
		{table: "offline_weft_reservations", wantStates: "done,done,done,current,remaining"},
		{table: "salon", wantStates: "done,done,done,current,remaining"},
		{table: "production_waste", wantStates: "done,done,done,current,remaining"},
	} {
		t.Run("missing "+tc.table, func(t *testing.T) {
			application, _, _, draft, _ := newCoachNakhSalonFixture(t)
			rowID := insertCoachNakhSalonRow(t, application, draft, 90)
			edit := draft
			// A reduction from 90 to 50 makes hallChangeConflict read the batch,
			// material stock and offline locks, so missing stock tables surface.
			edit.ID, edit.Weight = rowID, 50
			if _, err := application.exec(`DROP TABLE ` + tc.table); err != nil {
				t.Fatal(err)
			}
			evaluation := evaluateCoachNakhSalon(t, application, edit)
			if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success || evaluation.Operation != "production_weft.update" {
				t.Fatalf("missing %s edit status=%s op=%s findings=%+v", tc.table, evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
			}
			finding := requireNakhSalonFinding(t, evaluation, "G-002")
			if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
				t.Fatalf("missing %s edit guidance=%+v", tc.table, finding)
			}
			if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") ||
				hasCoachRule(evaluation, "D-003") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
				t.Fatalf("missing %s edit must be UNKNOWN G-002 only: %+v", tc.table, evaluation.Findings)
			}
			if states := nakhSalonCoachStepStates(evaluation); states != tc.wantStates {
				t.Fatalf("missing %s edit step states=%s want=%s: %+v", tc.table, states, tc.wantStates, evaluation.Steps)
			}
			if _, err := json.Marshal(evaluation); err != nil {
				t.Fatalf("missing %s edit evaluation is not JSON-safe: %v", tc.table, err)
			}
		})
	}
}

func TestSupervisorNakhSalonReportsUnknownWhenFactsUnavailable(t *testing.T) {
	cases := []struct {
		name       string
		closeDB    bool
		dropTable  string
		wantStates string
	}{
		{"closed database", true, "", "current,remaining,remaining,remaining,remaining"},
		{"chelle table", false, "chelle", "current,remaining,remaining,remaining,remaining"},
		{"owner lookup table", false, "mosh_name", "done,done,done,current,remaining"},
		{"yarn lookup table", false, "nakh_name", "done,done,done,current,remaining"},
		{"warehouse inbound table", false, "nakh_vor", "done,done,done,current,remaining"},
		{"warehouse outbound table", false, "nakh_khor", "done,done,done,current,remaining"},
		{"salon consumption table", false, "nakh_salon", "done,done,done,current,remaining"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			application, _, _, draft, _ := newCoachNakhSalonFixture(t)
			if tc.closeDB {
				if err := application.db.Close(); err != nil {
					t.Fatal(err)
				}
			}
			if tc.dropTable != "" {
				if _, err := application.exec(`DROP TABLE ` + tc.dropTable); err != nil {
					t.Fatal(err)
				}
			}
			evaluation := evaluateCoachNakhSalon(t, application, draft)
			if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success || evaluation.Operation != "production_weft.create" {
				t.Fatalf("status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
			}
			finding := requireNakhSalonFinding(t, evaluation, "G-002")
			if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
				t.Fatalf("unknown guidance=%+v", finding)
			}
			if states := nakhSalonCoachStepStates(evaluation); states != tc.wantStates {
				t.Fatalf("steps=%s want %s", states, tc.wantStates)
			}
		})
	}
}

func requireSupervisorNakhSalonDeleteAllowed(t *testing.T, evaluation supervisorEvaluation, graph *supervisorgraph.Graph, rowID int64) {
	t.Helper()
	if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("valid nakh-salon delete should be ALLOW without findings: %+v", evaluation)
	}
	if evaluation.Operation != "production_weft.delete" || evaluation.Surface != "nakh-salon" ||
		evaluation.EvaluatorID != "evaluator:coach-weft" || evaluation.WorkflowID != "W-D01" ||
		evaluation.GraphVersion != graph.GraphVersion || evaluation.RuleSetVersion != "jojo-coach-0.1.0" ||
		evaluation.Mode != "coach-readonly" {
		t.Fatalf("nakh-salon delete metadata is not graph-grounded: %+v", evaluation)
	}
	if states := nakhSalonCoachStepStates(evaluation); states != "done,done,done,done,current" {
		t.Fatalf("nakh-salon delete step states=%s: %+v", states, evaluation.Steps)
	}
	for i := 0; i < 4; i++ {
		if evaluation.Steps[i].State != "done" || evaluation.Steps[i].Evidence == "" {
			t.Fatalf("nakh-salon delete step %d=%+v, want done with evidence", i, evaluation.Steps[i])
		}
	}
	if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, "delete=true") ||
		!strings.Contains(evidence, "exists=true") || !strings.Contains(evidence, "handler=nakhSalonByID") ||
		!strings.Contains(evidence, fmt.Sprintf("edit_id=%d", rowID)) {
		t.Fatalf("nakh-salon delete target evidence=%q", evidence)
	}
	if evidence := evaluation.Steps[4].Evidence; !strings.Contains(evidence, "final_delete=user_confirmed") ||
		!strings.Contains(evidence, "handler_final_check=nakhSalonByID") ||
		!strings.Contains(evidence, "awaits_handler=true") || !strings.Contains(evidence, "coach_deleted=false") {
		t.Fatalf("nakh-salon delete ready evidence=%q", evidence)
	}
	for _, want := range []string{"حذف", "تأیید", "nakhSalonByID", "نخ سالن", "چله", "رزرو", "جوجو"} {
		if !strings.Contains(evaluation.Summary, want) {
			t.Fatalf("nakh-salon delete summary=%q is missing %q", evaluation.Summary, want)
		}
	}
	if _, err := json.Marshal(evaluation); err != nil {
		t.Fatalf("nakh-salon delete evaluation is not JSON-safe: %v", err)
	}
}

func TestSupervisorNakhSalonDeleteAllowsExistingRowWithoutWriting(t *testing.T) {
	application, mux, token, draft, _ := newCoachNakhSalonFixture(t)
	rowID := insertCoachNakhSalonRow(t, application, draft, 100)
	graph := coachNakhSalonGraph(t)
	before := nakhSalonCoachRowCounts(t, application)
	beforeRow := coachNakhSalonRowSnapshot(t, application, rowID)

	// Delete is the only relevant flag: the rest of the form is ignored and
	// the target is taken from id. The HTTP endpoint proves the JSON flag
	// reaches the evaluator.
	record, evaluation := postSupervisorEvaluate(t, mux, token, "nakh-salon", supervisorNakhSalonDraft{ID: rowID, Delete: true})
	requireCoachStatus(t, record, evaluation, "ALLOW")
	requireSupervisorNakhSalonDeleteAllowed(t, evaluation, graph, rowID)
	if len(evaluation.Findings) != 0 {
		t.Fatalf("valid nakh-salon delete findings=%+v", evaluation.Findings)
	}
	for _, want := range []string{
		"delete=true", "exists=true", "handler=nakhSalonByID", fmt.Sprintf("edit_id=%d", rowID),
		"machine=5", "shom_chelle=CH-JOJO-WEFT", "ham_nakh=" + draft.HamNakh,
		"weight=100.000", "mosh=" + draft.MoshName, "nakh=" + draft.NakhName, "vor_khor=vorud",
	} {
		if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, want) {
			t.Fatalf("nakh-salon delete target evidence=%q does not contain %q", evidence, want)
		}
	}
	for _, want := range []string{
		"delete=true", fmt.Sprintf("edit_id=%d", rowID), "old_weight=100.000", "reduction=100.000",
		"batch=100.000", "weft_balance=100.000", "locked=0.000", "locked_batch=0.000",
		"available=100.000", "stock_guard=passed", "reservation_guard=passed",
		"dependency_guard=passed", "handler=nakhSalonByID", "handler_status=200",
	} {
		if evidence := evaluation.Steps[3].Evidence; !strings.Contains(evidence, want) {
			t.Fatalf("nakh-salon delete stock evidence=%q does not contain %q", evidence, want)
		}
	}
	for _, want := range []string{"100.000", "CH-JOJO-WEFT", draft.HamNakh, draft.MoshName, draft.NakhName, "vorud"} {
		if !strings.Contains(evaluation.Summary, want) {
			t.Fatalf("nakh-salon delete summary=%q does not contain %q", evaluation.Summary, want)
		}
	}
	requireNakhSalonFindingsActive(t, evaluation)
	requireNakhSalonRowsUnchanged(t, application, before)
	if afterRow := coachNakhSalonRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("nakh-salon delete evaluator changed the target row: before=%q after=%q", beforeRow, afterRow)
	}
}

func TestSupervisorNakhSalonDeleteUsesTargetIDAndIgnoresFormFields(t *testing.T) {
	application, _, _, draft, _ := newCoachNakhSalonFixture(t)
	rowID := insertCoachNakhSalonRow(t, application, draft, 100)
	graph := coachNakhSalonGraph(t)
	before := nakhSalonCoachRowCounts(t, application)
	beforeRow := coachNakhSalonRowSnapshot(t, application, rowID)

	for name, deleteDraft := range map[string]supervisorNakhSalonDraft{
		"editing_id fallback":           {EditingID: rowID, Delete: true},
		"both ids":                      {ID: rowID, EditingID: rowID, Delete: true},
		"id wins over other editing_id": {ID: rowID, EditingID: rowID + 500, Delete: true},
		"create/update fields ignored": {ID: rowID, Delete: true, Machine: "  ", HamNakh: " ", Weight: -5,
			ChelleID: 0, MoshName: " ", NakhName: " ", VorKhor: "نامعتبر", AllowOwnerMismatch: false},
	} {
		t.Run(name, func(t *testing.T) {
			evaluation := evaluateCoachNakhSalon(t, application, deleteDraft)
			requireSupervisorNakhSalonDeleteAllowed(t, evaluation, graph, rowID)
		})
	}

	// id is the handler's target: a missing id must not fall back to a valid
	// editing_id.
	missingPreferred := evaluateCoachNakhSalon(t, application,
		supervisorNakhSalonDraft{ID: rowID + 987654, EditingID: rowID, Delete: true})
	if missingPreferred.GlobalStatus != "GUIDE" || missingPreferred.Operation != "production_weft.delete" {
		t.Fatalf("missing id must win over a valid editing_id: %+v", missingPreferred)
	}
	if finding, ok := coachFindingByRule(missingPreferred, "E-002"); !ok || finding.ReasonCode != "NOT_FOUND" ||
		finding.Numbers["delete_id"] != float64(rowID+987654) {
		t.Fatalf("missing preferred id guidance=%+v", missingPreferred.Findings)
	}

	// delete=false keeps the create/update branches unchanged: the update
	// field checks still run and the operation is still an update.
	notDelete := draft
	notDelete.ID, notDelete.Machine, notDelete.Weight = rowID, " ", 0
	guided := evaluateCoachNakhSalon(t, application, notDelete)
	if guided.GlobalStatus != "GUIDE" || guided.Operation != "production_weft.update" ||
		!hasCoachRule(guided, "E-002") {
		t.Fatalf("delete=false update validation changed: %+v", guided)
	}
	notDelete = draft
	notDelete.Weight = 0
	guided = evaluateCoachNakhSalon(t, application, notDelete)
	if guided.GlobalStatus != "GUIDE" || guided.Operation != "production_weft.create" ||
		!hasCoachRule(guided, "E-002") {
		t.Fatalf("delete=false create validation changed: %+v", guided)
	}

	requireNakhSalonRowsUnchanged(t, application, before)
	if afterRow := coachNakhSalonRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("nakh-salon delete evaluator changed the target row: before=%q after=%q", beforeRow, afterRow)
	}
}

func TestSupervisorNakhSalonDeleteFlagDecodesFromJSON(t *testing.T) {
	var decoded supervisorNakhSalonDraft
	if err := json.Unmarshal([]byte(`{"id":7,"editing_id":8,"delete":true,"machine":"5","weight":12.5}`), &decoded); err != nil {
		t.Fatalf("nakh-salon delete draft JSON does not decode: %v", err)
	}
	if !decoded.Delete || decoded.ID != 7 || decoded.EditingID != 8 || decoded.Machine != "5" || decoded.Weight != 12.5 {
		t.Fatalf("nakh-salon delete flag did not decode: %+v", decoded)
	}
	var plain supervisorNakhSalonDraft
	if err := json.Unmarshal([]byte(`{"id":7,"editing_id":8}`), &plain); err != nil {
		t.Fatal(err)
	}
	if plain.Delete {
		t.Fatalf("absent delete flag should stay false: %+v", plain)
	}
}

func TestSupervisorNakhSalonDeleteGuidesMissingTarget(t *testing.T) {
	application, _, _, draft, _ := newCoachNakhSalonFixture(t)
	rowID := insertCoachNakhSalonRow(t, application, draft, 100)
	before := nakhSalonCoachRowCounts(t, application)
	beforeRow := coachNakhSalonRowSnapshot(t, application, rowID)

	for _, tc := range []struct {
		name   string
		draft  supervisorNakhSalonDraft
		wantID int64
	}{
		{name: "no target id", draft: supervisorNakhSalonDraft{Delete: true}},
		{name: "missing id", draft: supervisorNakhSalonDraft{ID: 4242, Delete: true}, wantID: 4242},
		{name: "missing editing_id", draft: supervisorNakhSalonDraft{EditingID: 4243, Delete: true}, wantID: 4243},
		{name: "both missing ids", draft: supervisorNakhSalonDraft{ID: 4244, EditingID: 4244, Delete: true}, wantID: 4244},
		{name: "id wins over a different editing_id", draft: supervisorNakhSalonDraft{ID: 4245, EditingID: 4246, Delete: true}, wantID: 4245},
		{name: "missing id with create/update fields", draft: supervisorNakhSalonDraft{ID: 4247, Delete: true, Machine: "5", Weight: -5}, wantID: 4247},
	} {
		evaluation := evaluateCoachNakhSalon(t, application, tc.draft)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "production_weft.delete" {
			t.Fatalf("%s: missing target status=%s op=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "G-002") ||
			hasCoachRule(evaluation, "D-003") || hasCoachRule(evaluation, "D-004") ||
			hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("%s: missing target should be one plain E-002 GUIDE: %+v", tc.name, evaluation.Findings)
		}
		finding := requireNakhSalonFinding(t, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "NOT_FOUND" || finding.NextAction == nil ||
			finding.NextAction.Tab != "nakh-salon" || finding.NextAction.Field != "id" {
			t.Fatalf("%s: missing target guidance=%+v", tc.name, finding)
		}
		if tc.wantID > 0 {
			if finding.Numbers["edit_id"] != float64(tc.wantID) ||
				finding.Numbers["delete_id"] != float64(tc.wantID) ||
				finding.Numbers["id"] != float64(tc.wantID) ||
				!strings.Contains(finding.Message, fmt.Sprintf("%d", tc.wantID)) ||
				!strings.Contains(finding.Message, "پیدا نشد") {
				t.Fatalf("%s: missing target guidance=%+v", tc.name, finding)
			}
		} else if !strings.Contains(finding.Message, "شناسهٔ نخ سالن") {
			t.Fatalf("%s: target-less draft message=%q", tc.name, finding.Message)
		}
		if states := nakhSalonCoachStepStates(evaluation); states != "current,remaining,remaining,remaining,remaining" {
			t.Fatalf("%s: missing target step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" {
				t.Fatalf("%s: missing target marked a step done: %+v", tc.name, evaluation.Steps)
			}
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("%s: missing target evaluation is not JSON-safe: %v", tc.name, err)
		}
	}

	requireNakhSalonRowsUnchanged(t, application, before)
	if afterRow := coachNakhSalonRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("missing-target delete evaluations changed the existing row: before=%q after=%q", beforeRow, afterRow)
	}
}

func TestSupervisorNakhSalonDeleteMirrorsSalonWeftConsumptionGuard(t *testing.T) {
	t.Run("salon consumption makes deleting the allocation exceed the usable batch", func(t *testing.T) {
		application, _, _, draft, chelleID := newCoachNakhSalonFixture(t)
		rowID := insertCoachNakhSalonRow(t, application, draft, 100)
		// 100 kg of roll at 50% weft consumes 50 kg of this hambaft's weft, so
		// only 50 kg of the 100 kg allocation can still be removed.
		if _, err := application.exec(`INSERT INTO salon
			(id_salon,w_salon,machin_salon,ham_pod_salon,shom_chelle_salon,chelle_id_salon,ham_chelle_salon,tar_percent_salon,pod_percent_salon)
			VALUES (7301,100,'5',?,'CH-JOJO-WEFT',?,'هم‌بافت تار جوجو',50,50)`, draft.HamNakh, chelleID); err != nil {
			t.Fatal(err)
		}
		before := nakhSalonCoachRowCounts(t, application)
		beforeRow := coachNakhSalonRowSnapshot(t, application, rowID)

		evaluation := evaluateCoachNakhSalon(t, application, supervisorNakhSalonDraft{ID: rowID, Delete: true})
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "production_weft.delete" {
			t.Fatalf("salon consumption delete status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "G-002") ||
			hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("salon consumption delete should be one plain D-003 guide: %+v", evaluation.Findings)
		}
		finding := requireNakhSalonFinding(t, evaluation, "D-003")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "WEFT_STOCK_CONFLICT" ||
			!strings.Contains(finding.Message, "مانده قابل استفاده") ||
			strings.Contains(finding.Message, "رزرو") ||
			!strings.Contains(finding.Message, "409") || !strings.Contains(finding.Message, "nakhSalonByID") {
			t.Fatalf("salon consumption delete guidance=%+v", finding)
		}
		if finding.Numbers["old_weight"] != 100 || finding.Numbers["weight"] != 100 ||
			finding.Numbers["edit_id"] != float64(rowID) || finding.Numbers["delete_id"] != float64(rowID) ||
			finding.Numbers["batch"] != 50 || finding.Numbers["weft_balance"] != 50 ||
			finding.Numbers["available"] != 50 || finding.Numbers["deficit"] != 50 {
			t.Fatalf("salon consumption delete numbers=%+v", finding.Numbers)
		}
		if finding.NextAction == nil || finding.NextAction.Tab != "nakh-salon" {
			t.Fatalf("salon consumption delete next action=%+v", finding.NextAction)
		}
		if states := nakhSalonCoachStepStates(evaluation); states != "done,done,done,current,remaining" {
			t.Fatalf("salon consumption delete step states=%s: %+v", states, evaluation.Steps)
		}
		for _, step := range evaluation.Steps {
			if step.Key == "ready" && step.State == "done" {
				t.Fatalf("blocked delete marked ready done: %+v", evaluation.Steps)
			}
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("salon consumption delete is not JSON-safe: %v", err)
		}
		requireNakhSalonRowsUnchanged(t, application, before)
		if afterRow := coachNakhSalonRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("salon consumption delete changed the target row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("another allocation leaves enough usable weft for the delete", func(t *testing.T) {
		application, _, _, draft, chelleID := newCoachNakhSalonFixture(t)
		rowID := insertCoachNakhSalonRow(t, application, draft, 100)
		if _, err := application.exec(`INSERT INTO salon
			(id_salon,w_salon,machin_salon,ham_pod_salon,shom_chelle_salon,chelle_id_salon,ham_chelle_salon,tar_percent_salon,pod_percent_salon)
			VALUES (7302,100,'5',?,'CH-JOJO-WEFT',?,'هم‌بافت تار جوجو',50,50)`, draft.HamNakh, chelleID); err != nil {
			t.Fatal(err)
		}
		insertCoachNakhSalonRow(t, application, draft, 60)
		before := nakhSalonCoachRowCounts(t, application)
		beforeRow := coachNakhSalonRowSnapshot(t, application, rowID)

		// 100 + 60 allocated - 50 woven = 110 available, enough to remove 100.
		evaluation := evaluateCoachNakhSalon(t, application, supervisorNakhSalonDraft{ID: rowID, Delete: true})
		requireSupervisorNakhSalonDeleteAllowed(t, evaluation, coachNakhSalonGraph(t), rowID)
		for _, want := range []string{
			"old_weight=100.000", "reduction=100.000", "batch=110.000",
			"weft_balance=110.000", "available=110.000",
		} {
			if evidence := evaluation.Steps[3].Evidence; !strings.Contains(evidence, want) {
				t.Fatalf("covered salon consumption delete evidence=%q does not contain %q", evidence, want)
			}
		}
		requireNakhSalonRowsUnchanged(t, application, before)
		if afterRow := coachNakhSalonRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("covered salon consumption delete changed the target row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("production waste reduces the usable weft", func(t *testing.T) {
		application, _, _, draft, chelleID := newCoachNakhSalonFixture(t)
		rowID := insertCoachNakhSalonRow(t, application, draft, 100)
		if _, err := application.exec(`INSERT INTO production_waste
			(waste_date,machine,shom_chelle,waste_type,weight,chelle_id_waste)
			VALUES ('1405/10/02','5','CH-JOJO-WEFT','pod',60,?)`, chelleID); err != nil {
			t.Fatal(err)
		}
		before := nakhSalonCoachRowCounts(t, application)
		beforeRow := coachNakhSalonRowSnapshot(t, application, rowID)

		evaluation := evaluateCoachNakhSalon(t, application, supervisorNakhSalonDraft{ID: rowID, Delete: true})
		finding := requireNakhSalonFinding(t, evaluation, "D-003")
		if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "production_weft.delete" ||
			finding.ReasonCode != "WEFT_STOCK_CONFLICT" {
			t.Fatalf("production waste delete guidance=%+v status=%s", finding, evaluation.GlobalStatus)
		}
		if finding.Numbers["batch"] != 100 || finding.Numbers["weft_balance"] != 40 ||
			finding.Numbers["available"] != 40 || finding.Numbers["deficit"] != 60 {
			t.Fatalf("production waste delete numbers=%+v", finding.Numbers)
		}
		if states := nakhSalonCoachStepStates(evaluation); states != "done,done,done,current,remaining" {
			t.Fatalf("production waste delete step states=%s: %+v", states, evaluation.Steps)
		}
		requireNakhSalonRowsUnchanged(t, application, before)
		if afterRow := coachNakhSalonRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("production waste delete changed the target row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("a khoroj return row is always removable", func(t *testing.T) {
		application, _, _, draft, chelleID := newCoachNakhSalonFixture(t)
		returnDraft := draft
		returnDraft.VorKhor, returnDraft.Weight = "khoroj", 10
		rowID := insertCoachNakhSalonRow(t, application, returnDraft, -100)
		if _, err := application.exec(`INSERT INTO salon
			(id_salon,w_salon,machin_salon,ham_pod_salon,shom_chelle_salon,chelle_id_salon,ham_chelle_salon,tar_percent_salon,pod_percent_salon)
			VALUES (7303,300,'5',?,'CH-JOJO-WEFT',?,'هم‌بافت تار جوجو',50,50)`, draft.HamNakh, chelleID); err != nil {
			t.Fatal(err)
		}
		before := nakhSalonCoachRowCounts(t, application)
		beforeRow := coachNakhSalonRowSnapshot(t, application, rowID)

		// A negative (return) row cannot be a reduction, so the handler's guard
		// allows its deletion even when the batch was fully consumed.
		evaluation := evaluateCoachNakhSalon(t, application, supervisorNakhSalonDraft{ID: rowID, Delete: true})
		requireSupervisorNakhSalonDeleteAllowed(t, evaluation, coachNakhSalonGraph(t), rowID)
		if !strings.Contains(evaluation.Steps[3].Evidence, "weight_within_tolerance=true") {
			t.Fatalf("khoroj delete stock evidence=%q", evaluation.Steps[3].Evidence)
		}
		requireNakhSalonRowsUnchanged(t, application, before)
		if afterRow := coachNakhSalonRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("khoroj delete changed the target row: before=%q after=%q", beforeRow, afterRow)
		}
	})
}

func TestSupervisorNakhSalonDeleteMirrorsOfflineWeftReservationGuard(t *testing.T) {
	t.Run("offline reservation blocks deleting the whole allocation", func(t *testing.T) {
		application, _, _, draft, chelleID := newCoachNakhSalonFixture(t)
		rowID := insertCoachNakhSalonRow(t, application, draft, 100)
		if _, err := application.exec(`INSERT INTO offline_weft_reservations
			(device_id,machine,chelle_id,shom_chelle,hambaft,locked_kg,created_at,updated_at)
			VALUES ('device-nakh-delete','5',?,'CH-JOJO-WEFT',?,70,'2026-12-26T10:00:00Z','2026-12-26T10:00:00Z')`, chelleID, draft.HamNakh); err != nil {
			t.Fatal(err)
		}
		before := nakhSalonCoachRowCounts(t, application)
		beforeRow := coachNakhSalonRowSnapshot(t, application, rowID)

		evaluation := evaluateCoachNakhSalon(t, application, supervisorNakhSalonDraft{ID: rowID, Delete: true})
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "production_weft.delete" {
			t.Fatalf("reservation delete status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "G-002") ||
			hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("reservation delete should be one plain D-004 guide: %+v", evaluation.Findings)
		}
		finding := requireNakhSalonFinding(t, evaluation, "D-004")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "OFFLINE_RESERVATION_CONFLICT" ||
			!strings.Contains(finding.Message, "رزرو") ||
			!strings.Contains(finding.Message, "409") || !strings.Contains(finding.Message, "nakhSalonByID") {
			t.Fatalf("reservation delete guidance=%+v", finding)
		}
		if finding.Numbers["old_weight"] != 100 || finding.Numbers["weight"] != 100 ||
			finding.Numbers["edit_id"] != float64(rowID) || finding.Numbers["delete_id"] != float64(rowID) ||
			finding.Numbers["batch"] != 100 || finding.Numbers["weft_balance"] != 100 ||
			finding.Numbers["locked"] != 70 || finding.Numbers["locked_total"] != 70 ||
			finding.Numbers["locked_batch"] != 70 || finding.Numbers["available"] != 30 ||
			finding.Numbers["deficit"] != 70 {
			t.Fatalf("reservation delete numbers=%+v", finding.Numbers)
		}
		if finding.NextAction == nil || finding.NextAction.Tab != "nakh-salon" {
			t.Fatalf("reservation delete next action=%+v", finding.NextAction)
		}
		if states := nakhSalonCoachStepStates(evaluation); states != "done,done,done,current,remaining" {
			t.Fatalf("reservation delete step states=%s: %+v", states, evaluation.Steps)
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("reservation delete is not JSON-safe: %v", err)
		}
		requireNakhSalonRowsUnchanged(t, application, before)
		if afterRow := coachNakhSalonRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("reservation delete changed the target row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("enough unreserved weft allows the delete with the reservation still held", func(t *testing.T) {
		application, _, _, draft, chelleID := newCoachNakhSalonFixture(t)
		rowID := insertCoachNakhSalonRow(t, application, draft, 100)
		insertCoachNakhSalonRow(t, application, draft, 80)
		if _, err := application.exec(`INSERT INTO offline_weft_reservations
			(device_id,machine,chelle_id,shom_chelle,hambaft,locked_kg,created_at,updated_at)
			VALUES ('device-nakh-delete','5',?,'CH-JOJO-WEFT',?,70,'2026-12-26T10:00:00Z','2026-12-26T10:00:00Z')`, chelleID, draft.HamNakh); err != nil {
			t.Fatal(err)
		}
		before := nakhSalonCoachRowCounts(t, application)
		beforeRow := coachNakhSalonRowSnapshot(t, application, rowID)

		// 100 + 80 allocated = 180; 70 is locked, leaving 110 usable for the
		// 100 kg row being removed.
		evaluation := evaluateCoachNakhSalon(t, application, supervisorNakhSalonDraft{ID: rowID, Delete: true})
		requireSupervisorNakhSalonDeleteAllowed(t, evaluation, coachNakhSalonGraph(t), rowID)
		for _, want := range []string{
			"batch=180.000", "weft_balance=180.000", "locked=70.000",
			"locked_batch=70.000", "available=110.000", "reservation_guard=passed",
		} {
			if evidence := evaluation.Steps[3].Evidence; !strings.Contains(evidence, want) {
				t.Fatalf("allowed reservation delete evidence=%q does not contain %q", evidence, want)
			}
		}
		if !strings.Contains(evaluation.Summary, "رزرو آفلاین 70.000") {
			t.Fatalf("allowed reservation delete summary=%q", evaluation.Summary)
		}
		requireNakhSalonRowsUnchanged(t, application, before)
		if afterRow := coachNakhSalonRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("allowed reservation delete changed the target row: before=%q after=%q", beforeRow, afterRow)
		}
	})
}

func TestSupervisorNakhSalonDeleteMirrorsChelleLinkAndIgnoresActiveChelle(t *testing.T) {
	t.Run("legacy chelle id is resolved from the chelle number", func(t *testing.T) {
		application, _, _, draft, chelleID := newCoachNakhSalonFixture(t)
		rowID := insertCoachNakhSalonRow(t, application, draft, 100)
		if _, err := application.exec(`UPDATE nakh_salon SET chelle_id_nakh_salon=0 WHERE id_nakh_salon=?`, rowID); err != nil {
			t.Fatal(err)
		}
		before := nakhSalonCoachRowCounts(t, application)
		beforeRow := coachNakhSalonRowSnapshot(t, application, rowID)

		evaluation := evaluateCoachNakhSalon(t, application, supervisorNakhSalonDraft{ID: rowID, Delete: true})
		requireSupervisorNakhSalonDeleteAllowed(t, evaluation, coachNakhSalonGraph(t), rowID)
		if evidence := evaluation.Steps[1].Evidence; !strings.Contains(evidence, fmt.Sprintf("chelle_id=%d", chelleID)) {
			t.Fatalf("legacy chelle fallback evidence=%q does not contain the resolved chelle id %d", evidence, chelleID)
		}
		requireNakhSalonRowsUnchanged(t, application, before)
		if afterRow := coachNakhSalonRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("legacy chelle fallback delete changed the target row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("a legacy row with no chelle link gets the handler's 409 message", func(t *testing.T) {
		application, _, _, draft, _ := newCoachNakhSalonFixture(t)
		rowID := insertCoachNakhSalonRow(t, application, draft, 100)
		if _, err := application.exec(`UPDATE nakh_salon SET chelle_id_nakh_salon=0, shom_chelle_nakh_salon='' WHERE id_nakh_salon=?`, rowID); err != nil {
			t.Fatal(err)
		}
		before := nakhSalonCoachRowCounts(t, application)
		beforeRow := coachNakhSalonRowSnapshot(t, application, rowID)

		evaluation := evaluateCoachNakhSalon(t, application, supervisorNakhSalonDraft{ID: rowID, Delete: true})
		if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "production_weft.delete" ||
			len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "G-002") || hasCoachRule(evaluation, "E-002") {
			t.Fatalf("invalid legacy link delete status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding := requireNakhSalonFinding(t, evaluation, "D-003")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "WEFT_STOCK_CONFLICT" ||
			!strings.Contains(finding.Message, "گردش قدیمی") || !strings.Contains(finding.Message, "409") ||
			!strings.Contains(finding.Message, "nakhSalonByID") {
			t.Fatalf("invalid legacy link guidance=%+v", finding)
		}
		if evidence := evaluation.Steps[1].Evidence; !strings.Contains(evidence, "chelle_link=invalid") ||
			!strings.Contains(evidence, "blocked=true") || !strings.Contains(evidence, "handler=nakhSalonByID") {
			t.Fatalf("invalid legacy link evidence=%q", evidence)
		}
		if states := nakhSalonCoachStepStates(evaluation); states != "done,current,remaining,remaining,remaining" {
			t.Fatalf("invalid legacy link step states=%s: %+v", states, evaluation.Steps)
		}
		requireNakhSalonRowsUnchanged(t, application, before)
		if afterRow := coachNakhSalonRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("invalid legacy link delete changed the target row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("an inactive chelle is still deleted by the handler", func(t *testing.T) {
		application, _, _, draft, chelleID := newCoachNakhSalonFixture(t)
		rowID := insertCoachNakhSalonRow(t, application, draft, 100)
		if _, err := application.exec(`UPDATE chelle SET machin_chelle='9' WHERE id_chelle=?`, chelleID); err != nil {
			t.Fatal(err)
		}
		before := nakhSalonCoachRowCounts(t, application)
		beforeRow := coachNakhSalonRowSnapshot(t, application, rowID)

		// nakhSalonByID() never re-checks chelle.machin_chelle: it only uses the
		// row's stored machine/chelle to measure stock, so deletion is allowed
		// and the inactivity is recorded as evidence only.
		evaluation := evaluateCoachNakhSalon(t, application, supervisorNakhSalonDraft{ID: rowID, Delete: true})
		requireSupervisorNakhSalonDeleteAllowed(t, evaluation, coachNakhSalonGraph(t), rowID)
		if evidence := evaluation.Steps[1].Evidence; !strings.Contains(evidence, "chelle_active_on_row_machine=false") ||
			!strings.Contains(evidence, "chelle_machine=9") {
			t.Fatalf("inactive chelle evidence=%q", evidence)
		}
		requireNakhSalonRowsUnchanged(t, application, before)
		if afterRow := coachNakhSalonRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("inactive chelle delete changed the target row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("a missing chelle row is an unknown read error like the handler", func(t *testing.T) {
		application, _, _, draft, _ := newCoachNakhSalonFixture(t)
		rowID := insertCoachNakhSalonRow(t, application, draft, 100)
		if _, err := application.exec(`UPDATE nakh_salon SET chelle_id_nakh_salon=999999 WHERE id_nakh_salon=?`, rowID); err != nil {
			t.Fatal(err)
		}
		before := nakhSalonCoachRowCounts(t, application)

		evaluation := evaluateCoachNakhSalon(t, application, supervisorNakhSalonDraft{ID: rowID, Delete: true})
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success || evaluation.Operation != "production_weft.delete" {
			t.Fatalf("missing chelle row delete status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") ||
			hasCoachRule(evaluation, "D-003") || hasCoachRule(evaluation, "D-004") {
			t.Fatalf("missing chelle row delete must be UNKNOWN G-002 only: %+v", evaluation.Findings)
		}
		finding := requireNakhSalonFinding(t, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("missing chelle row delete guidance=%+v", finding)
		}
		if states := nakhSalonCoachStepStates(evaluation); states != "done,current,remaining,remaining,remaining" {
			t.Fatalf("missing chelle row delete step states=%s: %+v", states, evaluation.Steps)
		}
		requireNakhSalonRowsUnchanged(t, application, before)
	})
}

func TestSupervisorNakhSalonDeleteReportsUnknownWhenFactsUnavailable(t *testing.T) {
	t.Run("closed database", func(t *testing.T) {
		application, _, _, draft, _ := newCoachNakhSalonFixture(t)
		rowID := insertCoachNakhSalonRow(t, application, draft, 100)
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachNakhSalon(t, application, supervisorNakhSalonDraft{ID: rowID, Delete: true})
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success || evaluation.Operation != "production_weft.delete" {
			t.Fatalf("closed database delete status=%s op=%q findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding := requireNakhSalonFinding(t, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("closed database delete guidance=%+v", finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") ||
			hasCoachRule(evaluation, "D-003") || hasCoachRule(evaluation, "D-004") ||
			hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("closed database delete must be UNKNOWN G-002 only: %+v", evaluation.Findings)
		}
		if states := nakhSalonCoachStepStates(evaluation); states != "current,remaining,remaining,remaining,remaining" {
			t.Fatalf("closed database delete step states=%s: %+v", states, evaluation.Steps)
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("closed database delete evaluation is not JSON-safe: %v", err)
		}
	})

	for _, tc := range []struct {
		table      string
		wantStates string
	}{
		{table: "nakh_salon", wantStates: "current,remaining,remaining,remaining,remaining"},
		{table: "chelle", wantStates: "done,current,remaining,remaining,remaining"},
		{table: "salon", wantStates: "done,done,done,current,remaining"},
		{table: "production_waste", wantStates: "done,done,done,current,remaining"},
		{table: "offline_weft_reservations", wantStates: "done,done,done,current,remaining"},
	} {
		t.Run("missing "+tc.table, func(t *testing.T) {
			application, _, _, draft, _ := newCoachNakhSalonFixture(t)
			rowID := insertCoachNakhSalonRow(t, application, draft, 100)
			if _, err := application.exec(`DROP TABLE ` + tc.table); err != nil {
				t.Fatal(err)
			}
			evaluation := evaluateCoachNakhSalon(t, application, supervisorNakhSalonDraft{ID: rowID, Delete: true})
			if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success || evaluation.Operation != "production_weft.delete" {
				t.Fatalf("missing %s delete status=%s op=%q findings=%+v", tc.table, evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
			}
			finding := requireNakhSalonFinding(t, evaluation, "G-002")
			if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
				t.Fatalf("missing %s delete guidance=%+v", tc.table, finding)
			}
			if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") ||
				hasCoachRule(evaluation, "D-003") || hasCoachRule(evaluation, "D-004") ||
				hasCoachRule(evaluation, "PILOT-EDIT-001") {
				t.Fatalf("missing %s delete must be UNKNOWN G-002 only: %+v", tc.table, evaluation.Findings)
			}
			if states := nakhSalonCoachStepStates(evaluation); states != tc.wantStates {
				t.Fatalf("missing %s delete step states=%s want=%s: %+v", tc.table, states, tc.wantStates, evaluation.Steps)
			}
			if _, err := json.Marshal(evaluation); err != nil {
				t.Fatalf("missing %s delete evaluation is not JSON-safe: %v", tc.table, err)
			}
		})
	}
}
