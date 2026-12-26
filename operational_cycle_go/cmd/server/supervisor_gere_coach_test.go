package main

import (
	"encoding/json"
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
	if evaluation.GraphVersion != "0.16.0" || evaluation.EvaluatorID != "evaluator:coach-gere" || evaluation.WorkflowID != "W-C01" {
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
		for _, rule := range []string{"E-002", "G-002", "C-001", "B-008", "C-002"} {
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

// coachGereChelleMachine reads the stored active machine of one chelle so
// delete-preflight tests can prove the evaluator did not apply the handler's
// assignment recalculation.
func coachGereChelleMachine(t *testing.T, application *app, id int64) string {
	t.Helper()
	var machine string
	if err := application.queryRow(`SELECT COALESCE(machin_chelle,'') FROM chelle WHERE id_chelle=?`, id).Scan(&machine); err != nil {
		t.Fatal(err)
	}
	return machine
}

func TestSupervisorGereDeleteAllowsExistingRowWithoutWriting(t *testing.T) {
	application, mux, token, draft := newCoachGereFixture(t, "5")
	graph := coachGereGraph(t)
	rowID := insertCoachGereRow(t, application, "گره‌زن جوجو", "CH-JOJO-GERE", "5", draft.ChelleID)
	if _, err := application.exec(`UPDATE chelle SET machin_chelle='5' WHERE id_chelle=?`, draft.ChelleID); err != nil {
		t.Fatal(err)
	}
	before := coachGereCounts(t, application)
	beforeRow := coachGereRowSnapshot(t, application, rowID)
	beforeMachine := coachGereChelleMachine(t, application, draft.ChelleID)

	// A delete draft carries only the target id: the create/update field
	// checks must not run on this path.
	evaluation := evaluateCoachGere(t, application, graph, supervisorGereDraft{ID: rowID, Delete: true})
	if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("valid gere delete should be ALLOW without findings: %+v", evaluation)
	}
	if evaluation.Operation != "production_gere.delete" || evaluation.Surface != "gere" ||
		evaluation.EvaluatorID != "evaluator:coach-gere" || evaluation.WorkflowID != "W-C01" ||
		evaluation.GraphVersion != graph.GraphVersion || evaluation.RuleSetVersion != "jojo-coach-0.1.0" ||
		evaluation.Mode != "coach-readonly" {
		t.Fatalf("gere delete metadata is not graph-grounded: %+v", evaluation)
	}
	if states := coachGereStepStates(evaluation); states != "done,done,done,current" {
		t.Fatalf("gere delete step states=%s: %+v", states, evaluation.Steps)
	}
	if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, "delete=true") ||
		!strings.Contains(evidence, "exists=true") || !strings.Contains(evidence, "gereByID") ||
		!strings.Contains(evidence, "machine=5") {
		t.Fatalf("gere delete target evidence=%q", evidence)
	}
	// The deleted row was the only gere for machine 5, so the handler's
	// recalculation leaves that machine without an active chelle.
	if evidence := evaluation.Steps[1].Evidence; !strings.Contains(evidence, "handler_dependency_guard=none") ||
		!strings.Contains(evidence, "active_chelle_after=none") {
		t.Fatalf("gere delete assignment evidence=%q", evidence)
	}
	if evidence := evaluation.Steps[3].Evidence; !strings.Contains(evidence, "final_delete=user_confirmed") ||
		!strings.Contains(evidence, "handler_final_check=gereByID") || !strings.Contains(evidence, "coach_deleted=false") {
		t.Fatalf("gere delete ready evidence=%q", evidence)
	}
	for _, want := range []string{"حذف", "gereByID", "تأیید", "فعال", "چیزی حذف نمی‌کند"} {
		if !strings.Contains(evaluation.Summary, want) {
			t.Fatalf("gere delete summary=%q is missing %q", evaluation.Summary, want)
		}
	}
	if _, err := json.Marshal(evaluation); err != nil {
		t.Fatalf("gere delete evaluation is not JSON-safe: %v", err)
	}
	requireCoachGereCountsUnchanged(t, application, before)
	if after := coachGereRowSnapshot(t, application, rowID); after != beforeRow {
		t.Fatalf("gere evaluator changed the delete target row: before=%q after=%q", beforeRow, after)
	}
	if after := coachGereChelleMachine(t, application, draft.ChelleID); after != beforeMachine {
		t.Fatalf("gere evaluator changed the chelle active machine: before=%q after=%q", beforeMachine, after)
	}

	// The same draft through the live HTTP route must decode "delete":true and
	// stay read-only.
	record, delivered := postSupervisorEvaluate(t, mux, token, "gere", map[string]any{"id": rowID, "delete": true})
	requireCoachStatus(t, record, delivered, "ALLOW")
	if delivered.Operation != "production_gere.delete" || len(delivered.Findings) != 0 {
		t.Fatalf("gere delete HTTP evaluation: %+v", delivered)
	}
	requireCoachGereCountsUnchanged(t, application, before)
	if after := coachGereRowSnapshot(t, application, rowID); after != beforeRow {
		t.Fatalf("gere HTTP evaluator changed the delete target row: before=%q after=%q", beforeRow, after)
	}
	if after := coachGereChelleMachine(t, application, draft.ChelleID); after != beforeMachine {
		t.Fatalf("gere HTTP evaluator changed the chelle active machine: before=%q after=%q", beforeMachine, after)
	}
}

func TestSupervisorGereDeleteTargetSelection(t *testing.T) {
	application, _, _, draft := newCoachGereFixture(t, "5")
	graph := coachGereGraph(t)
	rowID := insertCoachGereRow(t, application, "گره‌زن جوجو", "CH-JOJO-GERE", "5", draft.ChelleID)
	before := coachGereCounts(t, application)

	for _, tc := range []struct {
		name       string
		draft      supervisorGereDraft
		wantStatus string
	}{
		{name: "editing_id fallback", draft: supervisorGereDraft{EditingID: rowID, Delete: true}, wantStatus: "ALLOW"},
		{name: "id wins over a different editing_id", draft: supervisorGereDraft{ID: rowID, EditingID: 987654, Delete: true}, wantStatus: "ALLOW"},
		{name: "missing id wins over a valid editing_id", draft: supervisorGereDraft{ID: 987654, EditingID: rowID, Delete: true}, wantStatus: "GUIDE"},
		{name: "complete form fields do not override delete", draft: supervisorGereDraft{ID: rowID, EditingID: rowID, GerezanID: draft.GerezanID, ChelleID: draft.ChelleID, Machine: "5", Delete: true}, wantStatus: "ALLOW"},
		{name: "invalid create fields are ignored for delete", draft: supervisorGereDraft{ID: rowID, GerezanID: 999999, ChelleID: 999999, Machine: "not-a-machine", Delete: true}, wantStatus: "ALLOW"},
	} {
		evaluation := evaluateCoachGere(t, application, graph, tc.draft)
		if !evaluation.Success || evaluation.GlobalStatus != tc.wantStatus || evaluation.Operation != "production_gere.delete" {
			t.Fatalf("%s: status=%s op=%q findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if tc.wantStatus == "GUIDE" {
			if len(evaluation.Findings) != 1 {
				t.Fatalf("%s: missing target should be one GUIDE: %+v", tc.name, evaluation.Findings)
			}
			finding := requireCoachGereFinding(t, evaluation, "E-002")
			if finding.Decision != "GUIDE" || finding.ReasonCode != "NOT_FOUND" ||
				finding.Numbers["id"] != 987654 || finding.Numbers["edit_id"] != 987654 ||
				finding.NextAction == nil || finding.NextAction.Tab != "gere" || finding.NextAction.Field != "id" {
				t.Fatalf("%s: missing target guidance=%+v", tc.name, finding)
			}
		} else if len(evaluation.Findings) != 0 {
			t.Fatalf("%s: valid delete should have no findings: %+v", tc.name, evaluation.Findings)
		}
	}
	requireCoachGereCountsUnchanged(t, application, before)
}

func TestSupervisorGereDeleteGuidesMissingTarget(t *testing.T) {
	application, _, _, draft := newCoachGereFixture(t, "5")
	graph := coachGereGraph(t)
	// Seed one live row so a missing target is distinguishable from an empty
	// table.
	insertCoachGereRow(t, application, "گره‌زن جوجو", "CH-JOJO-GERE", "5", draft.ChelleID)
	before := coachGereCounts(t, application)

	for _, tc := range []struct {
		name       string
		draft      supervisorGereDraft
		wantNumber float64
	}{
		{name: "no id", draft: supervisorGereDraft{Delete: true}},
		{name: "unknown editing_id", draft: supervisorGereDraft{EditingID: 987654, Delete: true}, wantNumber: 987654},
		{name: "unknown id", draft: supervisorGereDraft{ID: 987655, Delete: true}, wantNumber: 987655},
	} {
		evaluation := evaluateCoachGere(t, application, graph, tc.draft)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "production_gere.delete" {
			t.Fatalf("%s: status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "G-002") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("%s: missing delete target should be one E-002 GUIDE: %+v", tc.name, evaluation.Findings)
		}
		finding := requireCoachGereFinding(t, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "NOT_FOUND" || finding.NextAction == nil ||
			finding.NextAction.Tab != "gere" || finding.NextAction.Field != "id" ||
			strings.TrimSpace(finding.Message) == "" {
			t.Fatalf("%s: missing delete target guidance=%+v", tc.name, finding)
		}
		if tc.wantNumber > 0 {
			if finding.Numbers["id"] != tc.wantNumber || finding.Numbers["edit_id"] != tc.wantNumber ||
				!strings.Contains(finding.Message, fmt.Sprintf("%d", int64(tc.wantNumber))) ||
				!strings.Contains(finding.Message, "پیدا نشد") {
				t.Fatalf("%s: missing delete target guidance=%+v", tc.name, finding)
			}
		}
		if states := coachGereStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("%s: missing delete target step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" {
				t.Fatalf("%s: missing delete target marked a step done: %+v", tc.name, evaluation.Steps)
			}
		}
	}
	requireCoachGereCountsUnchanged(t, application, before)
}

func TestSupervisorGereDeleteReportsUnknownWhenFactsUnavailable(t *testing.T) {
	for _, tc := range []struct {
		name        string
		arrange     func(t *testing.T, application *app)
		wantStates  string
		checkTables []string
	}{
		{name: "closed database", wantStates: "current,remaining,remaining,remaining",
			arrange: func(t *testing.T, application *app) {
				if err := application.db.Close(); err != nil {
					t.Fatal(err)
				}
			}},
		{name: "gere read", wantStates: "current,remaining,remaining,remaining",
			checkTables: []string{"chelle", "chelle_formul", "gerezan"},
			arrange: func(t *testing.T, application *app) {
				if _, err := application.exec(`DROP TABLE gere`); err != nil {
					t.Fatal(err)
				}
			}},
		{name: "replacement chelle read", wantStates: "done,current,remaining,remaining",
			checkTables: []string{"gere", "chelle_formul", "gerezan"},
			arrange: func(t *testing.T, application *app) {
				if _, err := application.exec(`DROP TABLE chelle`); err != nil {
					t.Fatal(err)
				}
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			application, _, _, draft := newCoachGereFixture(t, "5")
			graph := coachGereGraph(t)
			rowID := insertCoachGereRow(t, application, "گره‌زن جوجو", "CH-JOJO-GERE", "5", draft.ChelleID)
			before := make(map[string]int, len(tc.checkTables))
			for _, table := range tc.checkTables {
				before[table] = rowCount(t, application, table)
			}
			tc.arrange(t, application)

			evaluation := evaluateCoachGere(t, application, graph, supervisorGereDraft{ID: rowID, Delete: true})
			if !evaluation.Success || evaluation.GlobalStatus != "UNKNOWN" || evaluation.Operation != "production_gere.delete" {
				t.Fatalf("%s: database error status=%s op=%q findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
			}
			if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
				t.Fatalf("%s: database error should be one UNKNOWN G-002 finding: %+v", tc.name, evaluation.Findings)
			}
			finding := requireCoachGereFinding(t, evaluation, "G-002")
			if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" || strings.TrimSpace(finding.Message) == "" {
				t.Fatalf("%s: database error guidance=%+v", tc.name, finding)
			}
			if states := coachGereStepStates(evaluation); states != tc.wantStates {
				t.Fatalf("%s: database error step states=%s want=%s: %+v", tc.name, states, tc.wantStates, evaluation.Steps)
			}
			for table, want := range before {
				if after := rowCount(t, application, table); after != want {
					t.Fatalf("%s: database error evaluation wrote %s rows: before=%d after=%d", tc.name, table, want, after)
				}
			}
		})
	}
}

// gereByID() does not check salon, nakh_salon or chelle rows before deleting
// a gere record: it only removes the gere row and recalculates the active
// chelle of its machine. The coach mirrors that and never blocks the delete
// because of such references.
func TestSupervisorGereDeleteDoesNotBlockOnSalonReferences(t *testing.T) {
	application, _, _, draft := newCoachGereFixture(t, "5")
	graph := coachGereGraph(t)
	rowID := insertCoachGereRow(t, application, "گره‌زن جوجو", "CH-JOJO-GERE", "5", draft.ChelleID)
	if _, err := application.exec(`UPDATE chelle SET machin_chelle='5' WHERE id_chelle=?`, draft.ChelleID); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO salon (id_salon, metr_salon, w_salon, machin_salon, user_salon, tarikh_salon, kala_salon, ham_pod_salon, ham_chelle_salon, shom_chelle_salon, chelle_id_salon)
		VALUES (901, 12, 3, '5', 'کاربر آزمایشی', '1405/10/01', 'پارچهٔ آزمایشی جوجو', 'پود A', 'هم‌بافت گره جوجو', 'CH-JOJO-GERE', ?)`, draft.ChelleID); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO nakh_salon (tarikh_nakh_salon, shom_machin_nakh_salon, ham_nakh_salon, w_nakh_salon, shom_chelle_nakh_salon, mosh_name_nakh_salon, vor_khor_nakh_salon, nakh_name_nakh_salon, chelle_id_nakh_salon)
		VALUES ('1405/10/01', '5', 'پود A', 100, 'CH-JOJO-GERE', 'مشتری آزمایشی', 'vorud', 'نخ پود A', ?)`, draft.ChelleID); err != nil {
		t.Fatal(err)
	}
	before := coachGereCounts(t, application)
	salonBefore := rowCount(t, application, "salon")
	nakhBefore := rowCount(t, application, "nakh_salon")
	beforeRow := coachGereRowSnapshot(t, application, rowID)
	beforeMachine := coachGereChelleMachine(t, application, draft.ChelleID)

	evaluation := evaluateCoachGere(t, application, graph, supervisorGereDraft{ID: rowID, Delete: true})
	if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("gere delete with salon/nakh_salon references should still be ALLOW like gereByID: %+v", evaluation)
	}
	if evaluation.Operation != "production_gere.delete" {
		t.Fatalf("gere delete with references operation=%q", evaluation.Operation)
	}
	requireCoachGereCountsUnchanged(t, application, before)
	if after := rowCount(t, application, "salon"); after != salonBefore {
		t.Fatalf("gere delete evaluator wrote salon rows: before=%d after=%d", salonBefore, after)
	}
	if after := rowCount(t, application, "nakh_salon"); after != nakhBefore {
		t.Fatalf("gere delete evaluator wrote nakh_salon rows: before=%d after=%d", nakhBefore, after)
	}
	if after := coachGereRowSnapshot(t, application, rowID); after != beforeRow {
		t.Fatalf("gere delete evaluator changed the target row: before=%q after=%q", beforeRow, after)
	}
	if after := coachGereChelleMachine(t, application, draft.ChelleID); after != beforeMachine {
		t.Fatalf("gere delete evaluator changed the chelle active machine: before=%q after=%q", beforeMachine, after)
	}
}

// After DELETE FROM gere the handler calls
// activateLatestChelleForMachineTx(tx, machine, 0): it clears the machine's
// active chelle and reactivates the latest remaining gere of that machine
// whose chelle is free or already on the machine. The evaluator predicts that
// choice read-only.
func TestSupervisorGereDeleteMirrorsHandlerReactivation(t *testing.T) {
	application, _, _, draft := newCoachGereFixture(t, "5")
	graph := coachGereGraph(t)
	firstChelle := draft.ChelleID
	result, err := application.exec(`INSERT INTO chelle (shom_chelle,hambaft_chelle,w_chelle,machin_chelle) VALUES ('CH-JOJO-GERE-2','هم‌بافت گره جوجو',90,'')`)
	if err != nil {
		t.Fatal(err)
	}
	secondChelle, _ := result.LastInsertId()
	if _, err := application.exec(`UPDATE chelle SET machin_chelle='5' WHERE id_chelle IN (?,?)`, firstChelle, secondChelle); err != nil {
		t.Fatal(err)
	}
	firstRow := insertCoachGereRow(t, application, "گره‌زن جوجو", "CH-JOJO-GERE", "5", firstChelle)
	secondRow := insertCoachGereRow(t, application, "گره‌زن جوجو", "CH-JOJO-GERE-2", "5", secondChelle)
	before := coachGereCounts(t, application)
	beforeFirst := coachGereRowSnapshot(t, application, firstRow)
	beforeSecond := coachGereRowSnapshot(t, application, secondRow)

	// Deleting the newest row falls back to the older remaining assignment of
	// the same machine.
	evaluation := evaluateCoachGere(t, application, graph, supervisorGereDraft{ID: secondRow, Delete: true})
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("gere delete with a remaining assignment status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if evidence := evaluation.Steps[1].Evidence; !strings.Contains(evidence, fmt.Sprintf("active_chelle_after=%d", firstChelle)) ||
		!strings.Contains(evidence, "shom_chelle=CH-JOJO-GERE") {
		t.Fatalf("gere delete should predict the older remaining chelle: %q", evidence)
	}
	if !strings.Contains(evaluation.Summary, "CH-JOJO-GERE") || !strings.Contains(evaluation.Summary, "فعال خواهد شد") {
		t.Fatalf("gere delete summary should name the reactivated chelle: %q", evaluation.Summary)
	}
	requireCoachGereCountsUnchanged(t, application, before)

	// Deleting the older row reactivates the newer remaining row instead.
	evaluation = evaluateCoachGere(t, application, graph, supervisorGereDraft{ID: firstRow, Delete: true})
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("gere delete of the older assignment status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if evidence := evaluation.Steps[1].Evidence; !strings.Contains(evidence, fmt.Sprintf("active_chelle_after=%d", secondChelle)) ||
		!strings.Contains(evidence, "shom_chelle=CH-JOJO-GERE-2") {
		t.Fatalf("gere delete should predict the newer remaining chelle: %q", evidence)
	}
	if !strings.Contains(evaluation.Summary, "CH-JOJO-GERE-2") {
		t.Fatalf("gere delete summary should name the reactivated chelle: %q", evaluation.Summary)
	}
	requireCoachGereCountsUnchanged(t, application, before)

	// A candidate chelle active on another machine is not eligible, exactly
	// like the handler's machin_chelle IN ('', machine) filter.
	if _, err := application.exec(`UPDATE chelle SET machin_chelle='9' WHERE id_chelle=?`, secondChelle); err != nil {
		t.Fatal(err)
	}
	evaluation = evaluateCoachGere(t, application, graph, supervisorGereDraft{ID: firstRow, Delete: true})
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("gere delete with only an other-machine candidate status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if evidence := evaluation.Steps[1].Evidence; !strings.Contains(evidence, "active_chelle_after=none") {
		t.Fatalf("gere delete should ignore a chelle active on another machine: %q", evidence)
	}
	if !strings.Contains(evaluation.Summary, "فعال نمی‌ماند") {
		t.Fatalf("gere delete summary should say no chelle stays active: %q", evaluation.Summary)
	}
	requireCoachGereCountsUnchanged(t, application, before)

	// Legacy gere rows without a chelle id are not candidates: the handler's
	// recalculation query requires chelle_id_gere > 0.
	insertCoachGereRow(t, application, "گره‌زن جوجو", "CH-JOJO-GERE-2", "5", 0)
	afterLegacy := coachGereCounts(t, application)
	evaluation = evaluateCoachGere(t, application, graph, supervisorGereDraft{ID: firstRow, Delete: true})
	if evidence := evaluation.Steps[1].Evidence; !strings.Contains(evidence, "active_chelle_after=none") {
		t.Fatalf("gere delete should ignore legacy rows without chelle id: %q", evidence)
	}
	requireCoachGereCountsUnchanged(t, application, afterLegacy)

	// A chelle already on this same machine stays eligible.
	if _, err := application.exec(`UPDATE chelle SET machin_chelle='5' WHERE id_chelle=?`, secondChelle); err != nil {
		t.Fatal(err)
	}
	evaluation = evaluateCoachGere(t, application, graph, supervisorGereDraft{ID: firstRow, Delete: true})
	if evidence := evaluation.Steps[1].Evidence; !strings.Contains(evidence, fmt.Sprintf("active_chelle_after=%d", secondChelle)) {
		t.Fatalf("gere delete should accept a same-machine candidate: %q", evidence)
	}

	requireCoachGereCountsUnchanged(t, application, afterLegacy)
	if after := coachGereRowSnapshot(t, application, firstRow); after != beforeFirst {
		t.Fatalf("gere delete evaluator changed the first row: before=%q after=%q", beforeFirst, after)
	}
	if after := coachGereRowSnapshot(t, application, secondRow); after != beforeSecond {
		t.Fatalf("gere delete evaluator changed the second row: before=%q after=%q", beforeSecond, after)
	}
	if got := coachGereChelleMachine(t, application, secondChelle); got != "5" {
		t.Fatalf("gere delete evaluator applied the reactivation: second chelle machine=%q", got)
	}
}

func TestSupervisorGereDeleteFlagKeepsCreateAndUpdatePaths(t *testing.T) {
	var decoded supervisorGereDraft
	if err := json.Unmarshal([]byte(`{"id":5,"editing_id":6,"delete":true}`), &decoded); err != nil {
		t.Fatal(err)
	}
	if !decoded.Delete || decoded.ID != 5 || decoded.EditingID != 6 {
		t.Fatalf("gere delete JSON flag did not decode: %+v", decoded)
	}

	application, _, _, draft := newCoachGereFixture(t, "5")
	graph := coachGereGraph(t)
	created := evaluateCoachGere(t, application, graph, draft)
	if created.Operation != "production_gere.create" || created.GlobalStatus != "ALLOW" || len(created.Findings) != 0 {
		t.Fatalf("gere create path changed: %+v", created)
	}
	rowID := insertCoachGereRow(t, application, "گره‌زن جوجو", "CH-JOJO-GERE", "5", draft.ChelleID)
	edit := draft
	edit.ID = rowID
	updated := evaluateCoachGere(t, application, graph, edit)
	if updated.Operation != "production_gere.update" || updated.GlobalStatus != "ALLOW" || len(updated.Findings) != 0 {
		t.Fatalf("gere update path changed: %+v", updated)
	}
	invalid := supervisorGereDraft{ID: rowID}
	guided := evaluateCoachGere(t, application, graph, invalid)
	if guided.Operation != "production_gere.update" || guided.GlobalStatus != "GUIDE" {
		t.Fatalf("delete=false update validation changed: %+v", guided)
	}
	if finding := requireCoachGereFinding(t, guided, "E-002"); finding.ReasonCode != "DRAFT_INCOMPLETE" {
		t.Fatalf("delete=false update should still report missing fields: %+v", guided.Findings)
	}
}
