package main

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"textile-operational-cycle/internal/supervisorgraph"
)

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
	if evaluation.GraphVersion != "0.12.0" || evaluation.EvaluatorID != "evaluator:coach-gere" || evaluation.WorkflowID != "W-C01" {
		t.Fatalf("gere graph metadata missing: %+v", evaluation)
	}
	if evaluation.Operation != "production_gere.create" {
		t.Fatalf("gere create operation=%q", evaluation.Operation)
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

func TestSupervisorEvaluateGereDetectsOtherMachineHistory(t *testing.T) {
	application, mux, token, draft := newCoachGereFixture(t, "5")
	if _, err := application.exec(`INSERT INTO gere (name_gere,shom_chelle_gere,machin_gere,chelle_id_gere) VALUES ('گره‌زن جوجو','CH-JOJO-GERE','9',?)`, draft.ChelleID); err != nil {
		t.Fatal(err)
	}
	record, evaluation := postSupervisorEvaluate(t, mux, token, "gere", draft)
	requireCoachStatus(t, record, evaluation, "GUIDE")
	if finding, ok := coachFindingByRule(evaluation, "B-008"); !ok || finding.ReasonCode != "CHELLE_HISTORICAL_OTHER_MACHINE" {
		t.Fatalf("other-machine guidance missing: %+v", evaluation.Findings)
	}
}

func coachGereGraph(t *testing.T) *supervisorgraph.Graph {
	t.Helper()
	graph, err := supervisorgraph.Load()
	if err != nil {
		t.Fatal(err)
	}
	return graph
}

func evaluateCoachGere(t *testing.T, application *app, graph *supervisorgraph.Graph, draft supervisorGereDraft) supervisorEvaluation {
	t.Helper()
	return application.evaluateSupervisorGere(graph, draft)
}

func coachGereStepStates(evaluation supervisorEvaluation) string {
	states := make([]string, 0, len(evaluation.Steps))
	for _, step := range evaluation.Steps {
		states = append(states, step.State)
	}
	return strings.Join(states, ",")
}

// insertCoachGereRow seeds one existing gere row so edit-draft tests have a
// real target for the UPDATE branch of gere(). This is test fixture setup only;
// the evaluator itself only reads.
func insertCoachGereRow(t *testing.T, application *app, name, shom, machine string, chelleID int64) int64 {
	t.Helper()
	result, err := application.exec(`INSERT INTO gere (name_gere,shom_chelle_gere,machin_gere,chelle_id_gere) VALUES (?,?,?,?)`, name, shom, machine, chelleID)
	if err != nil {
		t.Fatal(err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// coachGereRowSnapshot returns every column gere() writes for one row so edit
// tests can prove the evaluator left the target untouched.
func coachGereRowSnapshot(t *testing.T, application *app, id int64) string {
	t.Helper()
	var name, shom, machine, tarikh string
	var chelleID int64
	if err := application.queryRow(`SELECT COALESCE(name_gere,''), COALESCE(shom_chelle_gere,''), COALESCE(machin_gere,''),
		COALESCE(tarikh_gere,''), COALESCE(chelle_id_gere,0) FROM gere WHERE id_gere=?`, id).
		Scan(&name, &shom, &machine, &tarikh, &chelleID); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%s|%s|%s|%s|%d", name, shom, machine, tarikh, chelleID)
}

func coachGereCounts(t *testing.T, application *app) []int {
	t.Helper()
	tables := []string{"gere", "chelle", "chelle_formul", "gerezan"}
	counts := make([]int, len(tables))
	for i, table := range tables {
		counts[i] = rowCount(t, application, table)
	}
	return counts
}

func requireCoachGereCountsUnchanged(t *testing.T, application *app, before []int) {
	t.Helper()
	after := coachGereCounts(t, application)
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("gere evaluator wrote rows: before=%v after=%v", before, after)
		}
	}
}

func TestSupervisorGereEditAllowsExistingRowWithoutWriting(t *testing.T) {
	application, _, _, draft := newCoachGereFixture(t, "5")
	graph := coachGereGraph(t)
	rowID := insertCoachGereRow(t, application, "گره‌زن جوجو", "CH-JOJO-GERE", "5", draft.ChelleID)
	before := coachGereCounts(t, application)
	beforeRow := coachGereRowSnapshot(t, application, rowID)

	for _, tc := range []struct {
		name   string
		mutate func(*supervisorGereDraft)
	}{
		{name: "id", mutate: func(d *supervisorGereDraft) { d.ID = rowID }},
		{name: "editing_id fallback", mutate: func(d *supervisorGereDraft) { d.EditingID = rowID }},
		{name: "id wins over a different editing_id like the handler", mutate: func(d *supervisorGereDraft) { d.ID, d.EditingID = rowID, rowID+500 }},
	} {
		edit := draft
		tc.mutate(&edit)
		evaluation := evaluateCoachGere(t, application, graph, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("%s: existing gere edit should be ALLOW without findings: %+v", tc.name, evaluation)
		}
		if evaluation.Operation != "production_gere.update" || evaluation.Surface != "gere" ||
			evaluation.EvaluatorID != "evaluator:coach-gere" || evaluation.WorkflowID != "W-C01" ||
			evaluation.GraphVersion != graph.GraphVersion || evaluation.RuleSetVersion != "jojo-coach-0.1.0" ||
			evaluation.Mode != "coach-readonly" {
			t.Fatalf("%s: gere edit metadata is not graph-grounded: %+v", tc.name, evaluation)
		}
		if states := coachGereStepStates(evaluation); states != "done,done,done,current" {
			t.Fatalf("%s: edit step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, fmt.Sprintf("edit_id=%d", rowID)) ||
			!strings.Contains(evidence, "exists=true") || !strings.Contains(evidence, "old_machine=5") {
			t.Fatalf("%s: draft_fields evidence should carry the verified edit target: %q", tc.name, evidence)
		}
		for _, rule := range []string{"PILOT-EDIT-001", "E-002", "G-002", "C-001", "B-008", "C-002"} {
			if hasCoachRule(evaluation, rule) {
				t.Fatalf("%s: valid edit must not carry %s: %+v", tc.name, rule, evaluation.Findings)
			}
		}
	}
	requireCoachGereCountsUnchanged(t, application, before)
	if afterRow := coachGereRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("gere evaluator changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
}

// A reassignment is allowed by gere() when the target chelle is free and has
// no conflicting history. The evaluator mirrors that and still writes nothing.
func TestSupervisorGereEditAllowsCheckedReassignment(t *testing.T) {
	application, _, _, draft := newCoachGereFixture(t, "5")
	graph := coachGereGraph(t)
	rowID := insertCoachGereRow(t, application, "گره‌زن جوجو", "CH-JOJO-GERE", "5", draft.ChelleID)
	result, err := application.exec(`INSERT INTO chelle (shom_chelle,hambaft_chelle,w_chelle,machin_chelle) VALUES ('CH-JOJO-GERE-2','هم‌بافت گره جوجو',90,'')`)
	if err != nil {
		t.Fatal(err)
	}
	otherChelleID, _ := result.LastInsertId()
	before := coachGereCounts(t, application)
	beforeRow := coachGereRowSnapshot(t, application, rowID)

	reassigned := draft
	reassigned.ID = rowID
	reassigned.ChelleID = otherChelleID
	reassigned.Machine = "7"
	evaluation := evaluateCoachGere(t, application, graph, reassigned)
	if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("checked gere reassignment should be ALLOW: %+v", evaluation)
	}
	if evaluation.Operation != "production_gere.update" {
		t.Fatalf("reassignment operation=%q", evaluation.Operation)
	}
	requireCoachGereCountsUnchanged(t, application, before)
	if afterRow := coachGereRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("gere evaluator changed the reassigned row: before=%q after=%q", beforeRow, afterRow)
	}
}

func TestSupervisorGereEditGuidesMissingRecord(t *testing.T) {
	application, _, _, draft := newCoachGereFixture(t, "5")
	graph := coachGereGraph(t)
	before := coachGereCounts(t, application)

	for _, tc := range []struct {
		name   string
		wantID int64
		mutate func(*supervisorGereDraft)
	}{
		{name: "editing_id", wantID: 4242, mutate: func(d *supervisorGereDraft) { d.EditingID = 4242 }},
		{name: "id", wantID: 4243, mutate: func(d *supervisorGereDraft) { d.ID = 4243 }},
		{name: "both", wantID: 4244, mutate: func(d *supervisorGereDraft) { d.ID, d.EditingID = 4244, 4244 }},
		{name: "id wins over a different editing_id", wantID: 4245, mutate: func(d *supervisorGereDraft) { d.ID, d.EditingID = 4245, 4246 }},
	} {
		edit := draft
		tc.mutate(&edit)
		evaluation := evaluateCoachGere(t, application, graph, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" {
			t.Fatalf("%s: missing edit target status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		if evaluation.Operation != "production_gere.update" {
			t.Fatalf("%s: missing edit target operation=%q", tc.name, evaluation.Operation)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("%s: missing edit target should only guide the missing row: %+v", tc.name, evaluation.Findings)
		}
		finding := requireCoachGereFinding(t, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "NOT_FOUND" || finding.NextAction == nil ||
			finding.NextAction.Tab != "gere" || finding.NextAction.Field != "id" ||
			finding.Numbers["edit_id"] != float64(tc.wantID) ||
			!strings.Contains(finding.Message, fmt.Sprintf("%d", tc.wantID)) ||
			!strings.Contains(finding.Message, "پیدا نشد") {
			t.Fatalf("%s: missing edit target guidance=%+v", tc.name, finding)
		}
		if states := coachGereStepStates(evaluation); states != "current,remaining,remaining,remaining" {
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
	// PILOT-EDIT-001 UNKNOWN.
	emptyEdit := supervisorGereDraft{EditingID: 7}
	evaluation := evaluateCoachGere(t, application, graph, emptyEdit)
	if evaluation.GlobalStatus != "GUIDE" || hasCoachRule(evaluation, "PILOT-EDIT-001") || !hasCoachRule(evaluation, "E-002") {
		t.Fatalf("empty editing draft should guide the missing row, not PILOT-EDIT-001: %+v", evaluation)
	}
	finding := requireCoachGereFinding(t, evaluation, "E-002")
	if finding.ReasonCode != "NOT_FOUND" || finding.Numbers["edit_id"] != 7 {
		t.Fatalf("empty editing draft guidance=%+v", finding)
	}
	requireCoachGereCountsUnchanged(t, application, before)
}

func requireCoachGereFinding(t *testing.T, evaluation supervisorEvaluation, ruleID string) supervisorSalonNumber {
	t.Helper()
	finding, ok := coachFindingByRule(evaluation, ruleID)
	if !ok {
		t.Fatalf("finding %s missing: %+v", ruleID, evaluation.Findings)
	}
	return finding
}

func TestSupervisorGereEditUsesCreateFieldRules(t *testing.T) {
	application, _, _, draft := newCoachGereFixture(t, "5")
	graph := coachGereGraph(t)
	rowID := insertCoachGereRow(t, application, "گره‌زن جوجو", "CH-JOJO-GERE", "5", draft.ChelleID)
	before := coachGereCounts(t, application)
	beforeRow := coachGereRowSnapshot(t, application, rowID)

	for _, tc := range []struct {
		name       string
		reason     string
		mutate     func(*supervisorGereDraft)
		wantStates string
	}{
		{name: "all fields missing", reason: "DRAFT_INCOMPLETE", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorGereDraft) { d.GerezanID, d.ChelleID, d.Machine = 0, 0, "" }},
		{name: "machine missing", reason: "DRAFT_INCOMPLETE", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorGereDraft) { d.Machine = "  " }},
		// canonicalMachineNumber() returns an empty canonical value for
		// non-positive or fractional numeric machine numbers, so the create
		// path already reports them as a missing machine. Mirror that.
		{name: "machine not positive", reason: "DRAFT_INCOMPLETE", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorGereDraft) { d.Machine = "0" }},
		{name: "machine fractional", reason: "DRAFT_INCOMPLETE", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorGereDraft) { d.Machine = "1.5" }},
		{name: "unknown gerezan", reason: "INVALID_GEREZAN", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorGereDraft) { d.GerezanID = 999999 }},
		{name: "unknown chelle", reason: "INVALID_CHELLE", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorGereDraft) { d.ChelleID = 999999 }},
	} {
		edit := draft
		edit.EditingID = rowID
		tc.mutate(&edit)
		evaluation := evaluateCoachGere(t, application, graph, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" {
			t.Fatalf("%s: invalid edit field status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		if evaluation.Operation != "production_gere.update" {
			t.Fatalf("%s: invalid edit field operation=%q", tc.name, evaluation.Operation)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("%s: invalid edit field should be plain E-002 guidance: %+v", tc.name, evaluation.Findings)
		}
		finding := requireCoachGereFinding(t, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != tc.reason || strings.TrimSpace(finding.Message) == "" {
			t.Fatalf("%s: invalid edit field guidance=%+v", tc.name, finding)
		}
		if tc.reason == "DRAFT_INCOMPLETE" && (finding.NextAction == nil || finding.NextAction.Tab != "gere") {
			t.Fatalf("%s: incomplete edit field should guide the gere form: %+v", tc.name, finding)
		}
		if states := coachGereStepStates(evaluation); states != tc.wantStates {
			t.Fatalf("%s: invalid edit field step states=%s want=%s: %+v", tc.name, states, tc.wantStates, evaluation.Steps)
		}
	}

	if afterRow := coachGereRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("invalid gere edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
	requireCoachGereCountsUnchanged(t, application, before)
}

// validateGereAssignmentTx exempts other-machine history only for an in-place
// edit that keeps both chelle and machine at their old values. The coach
// mirrors that exemption and loses it as soon as either one changes.
func TestSupervisorGereEditMirrorsLegacyHistoryExemption(t *testing.T) {
	application, _, _, draft := newCoachGereFixture(t, "5")
	graph := coachGereGraph(t)
	editRow := insertCoachGereRow(t, application, "گره‌زن جوجو", "CH-JOJO-GERE", "5", draft.ChelleID)
	insertCoachGereRow(t, application, "گره‌زن جوجو", "CH-JOJO-GERE", "9", draft.ChelleID)

	edit := draft
	edit.ID = editRow
	evaluation := evaluateCoachGere(t, application, graph, edit)
	if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("in-place legacy edit should be ALLOW like the handler: %+v", evaluation)
	}
	if states := coachGereStepStates(evaluation); states != "done,done,done,current" {
		t.Fatalf("in-place legacy edit step states=%s: %+v", states, evaluation.Steps)
	}

	moved := edit
	moved.Machine = "6"
	evaluation = evaluateCoachGere(t, application, graph, moved)
	if evaluation.GlobalStatus != "GUIDE" {
		t.Fatalf("machine-changing edit with other-machine history status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding := requireCoachGereFinding(t, evaluation, "B-008")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "CHELLE_HISTORICAL_OTHER_MACHINE" {
		t.Fatalf("machine-changing edit should lose legacy exemption: %+v", finding)
	}
	if states := coachGereStepStates(evaluation); states != "done,current,remaining,remaining" {
		t.Fatalf("machine-changing edit step states=%s: %+v", states, evaluation.Steps)
	}

	result, err := application.exec(`INSERT INTO chelle (shom_chelle,hambaft_chelle,w_chelle,machin_chelle) VALUES ('CH-JOJO-GERE-2','هم‌بافت گره جوجو',90,'')`)
	if err != nil {
		t.Fatal(err)
	}
	otherChelleID, _ := result.LastInsertId()
	insertCoachGereRow(t, application, "گره‌زن جوجو", "CH-JOJO-GERE-2", "9", otherChelleID)
	reassigned := edit
	reassigned.ChelleID = otherChelleID
	evaluation = evaluateCoachGere(t, application, graph, reassigned)
	if evaluation.GlobalStatus != "GUIDE" {
		t.Fatalf("chelle-changing edit with other-machine history status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding = requireCoachGereFinding(t, evaluation, "B-008")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "CHELLE_HISTORICAL_OTHER_MACHINE" {
		t.Fatalf("chelle-changing edit should lose legacy exemption: %+v", finding)
	}
}

// The duplicate warning counts the other same-machine rows for an edit: the
// edited row is excluded, exactly as the handler's history query excludes it.
func TestSupervisorGereEditExcludesItselfFromDuplicateWarning(t *testing.T) {
	application, _, _, draft := newCoachGereFixture(t, "5")
	graph := coachGereGraph(t)
	editRow := insertCoachGereRow(t, application, "گره‌زن جوجو", "CH-JOJO-GERE", "5", draft.ChelleID)
	otherRow := insertCoachGereRow(t, application, "گره‌زن جوجو", "CH-JOJO-GERE", "5", draft.ChelleID)
	beforeRow := coachGereRowSnapshot(t, application, editRow)

	edit := draft
	edit.ID = editRow
	evaluation := evaluateCoachGere(t, application, graph, edit)
	if !evaluation.Success || evaluation.GlobalStatus != "WARN" {
		t.Fatalf("edit with another same-machine row status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if evaluation.Operation != "production_gere.update" {
		t.Fatalf("duplicate edit operation=%q", evaluation.Operation)
	}
	if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
		t.Fatalf("duplicate edit should only warn: %+v", evaluation.Findings)
	}
	finding := requireCoachGereFinding(t, evaluation, "C-002")
	if finding.Decision != "WARN" || finding.ReasonCode != "DUPLICATE_SAME_MACHINE" ||
		!strings.Contains(finding.Message, "از قبل 1 رکورد") {
		t.Fatalf("duplicate edit warning=%+v", finding)
	}
	if states := coachGereStepStates(evaluation); states != "done,done,current,remaining" {
		t.Fatalf("duplicate edit step states=%s: %+v", states, evaluation.Steps)
	}

	if _, err := application.exec(`DELETE FROM gere WHERE id_gere=?`, otherRow); err != nil {
		t.Fatal(err)
	}
	evaluation = evaluateCoachGere(t, application, graph, edit)
	if evaluation.GlobalStatus != "ALLOW" || hasCoachRule(evaluation, "C-002") || len(evaluation.Findings) != 0 {
		t.Fatalf("editing the only same-machine row must not warn: %+v", evaluation)
	}
	if afterRow := coachGereRowSnapshot(t, application, editRow); afterRow != beforeRow {
		t.Fatalf("gere evaluator changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
}

// gere() skips the active-machine conflict only for the row that already
// references the requested chelle (oldChelleID == chelleID). Reassigning a
// row onto a chelle active on another machine is still blocked.
func TestSupervisorGereEditMirrorsActiveMachineExemption(t *testing.T) {
	application, _, _, draft := newCoachGereFixture(t, "5")
	graph := coachGereGraph(t)
	if _, err := application.exec(`UPDATE chelle SET machin_chelle='9' WHERE id_chelle=?`, draft.ChelleID); err != nil {
		t.Fatal(err)
	}

	evaluation := evaluateCoachGere(t, application, graph, draft)
	if evaluation.GlobalStatus != "GUIDE" {
		t.Fatalf("create on a chelle active on another machine status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding := requireCoachGereFinding(t, evaluation, "C-001")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "CHELLE_ACTIVE_ON_ANOTHER_MACHINE" {
		t.Fatalf("create active-machine guidance=%+v", finding)
	}

	editRow := insertCoachGereRow(t, application, "گره‌زن جوجو", "CH-JOJO-GERE", "5", draft.ChelleID)
	edit := draft
	edit.ID = editRow
	evaluation = evaluateCoachGere(t, application, graph, edit)
	if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("in-place edit of the row already on the chelle should be ALLOW like the handler: %+v", evaluation)
	}

	result, err := application.exec(`INSERT INTO chelle (shom_chelle,hambaft_chelle,w_chelle,machin_chelle) VALUES ('CH-JOJO-GERE-ACTIVE','هم‌بافت گره جوجو',90,'9')`)
	if err != nil {
		t.Fatal(err)
	}
	activeChelleID, _ := result.LastInsertId()
	reassigned := draft
	reassigned.ID = editRow
	reassigned.ChelleID = activeChelleID
	evaluation = evaluateCoachGere(t, application, graph, reassigned)
	if evaluation.GlobalStatus != "GUIDE" {
		t.Fatalf("reassignment onto an active-other-machine chelle status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding = requireCoachGereFinding(t, evaluation, "C-001")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "CHELLE_ACTIVE_ON_ANOTHER_MACHINE" {
		t.Fatalf("reassignment active-machine guidance=%+v", finding)
	}
	if states := coachGereStepStates(evaluation); states != "done,current,remaining,remaining" {
		t.Fatalf("reassignment active-machine step states=%s: %+v", states, evaluation.Steps)
	}

	legacyRow := insertCoachGereRow(t, application, "گره‌زن جوجو", "CH-JOJO-GERE", "5", 0)
	legacyEdit := draft
	legacyEdit.ID = legacyRow
	evaluation = evaluateCoachGere(t, application, graph, legacyEdit)
	if evaluation.GlobalStatus != "GUIDE" {
		t.Fatalf("legacy edit without an old chelle id status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding = requireCoachGereFinding(t, evaluation, "C-001")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "CHELLE_ACTIVE_ON_ANOTHER_MACHINE" {
		t.Fatalf("legacy edit active-machine guidance=%+v", finding)
	}
}

func TestSupervisorGereEditDatabaseErrorsAreUnknown(t *testing.T) {
	for _, tc := range []struct {
		name    string
		arrange func(t *testing.T, application *app)
	}{
		{name: "edit target read", arrange: func(t *testing.T, application *app) {
			if err := application.db.Close(); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "gerezan read", arrange: func(t *testing.T, application *app) {
			if _, err := application.exec(`DROP TABLE gerezan`); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "chelle read", arrange: func(t *testing.T, application *app) {
			if _, err := application.exec(`DROP TABLE chelle`); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			application, _, _, draft := newCoachGereFixture(t, "5")
			graph := coachGereGraph(t)
			rowID := insertCoachGereRow(t, application, "گره‌زن جوجو", "CH-JOJO-GERE", "5", draft.ChelleID)
			edit := draft
			edit.ID = rowID
			tc.arrange(t, application)

			evaluation := evaluateCoachGere(t, application, graph, edit)
			if !evaluation.Success || evaluation.GlobalStatus != "UNKNOWN" {
				t.Fatalf("%s: database error status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
			}
			if evaluation.Operation != "production_gere.update" {
				t.Fatalf("%s: database error operation=%q", tc.name, evaluation.Operation)
			}
			if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
				t.Fatalf("%s: database error should be one UNKNOWN finding: %+v", tc.name, evaluation.Findings)
			}
			finding := requireCoachGereFinding(t, evaluation, "G-002")
			if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" || strings.TrimSpace(finding.Message) == "" {
				t.Fatalf("%s: database error guidance=%+v", tc.name, finding)
			}
			if states := coachGereStepStates(evaluation); states != "current,remaining,remaining,remaining" {
				t.Fatalf("%s: database error step states=%s: %+v", tc.name, states, evaluation.Steps)
			}
		})
	}
}
