package main

import (
	"encoding/json"
	"strings"
	"testing"

	"textile-operational-cycle/internal/supervisorgraph"
)

func coachEmptyBeamGraph(t *testing.T) *supervisorgraph.Graph {
	t.Helper()
	graph, err := supervisorgraph.Load()
	if err != nil {
		t.Fatal(err)
	}
	return graph
}

func newCoachEmptyBeamFixture(t *testing.T) (application *app, draft supervisorEmptyBeamDraft, beamCode, warperName string) {
	t.Helper()
	application, _, _ = newSupervisorSalonTestApp(t)
	beamCode = "N-JOJO-EMPTY-BEAM"
	warperName = "چله‌پیچ جوجو-نورد خالی"
	beamID := insertCoachLookup(t, application, "kod_navard", "id_kod_navard", "kod_kod_navard", beamCode)
	warperID := insertCoachLookup(t, application, "chellepich", "id_chellepich", "name_chellepich", warperName)
	draft = supervisorEmptyBeamDraft{
		BeamID: beamID, WarperID: warperID, Description: "توضیح خروج نورد خالی",
	}
	return application, draft, beamCode, warperName
}

func coachEmptyBeamRowCounts(t *testing.T, application *app) []int {
	t.Helper()
	tables := []string{"empty_beam_out", "chelle", "kod_navard", "chellepich"}
	counts := make([]int, len(tables))
	for i, table := range tables {
		counts[i] = rowCount(t, application, table)
	}
	return counts
}

func requireCoachEmptyBeamRowsUnchanged(t *testing.T, application *app, before []int) {
	t.Helper()
	after := coachEmptyBeamRowCounts(t, application)
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("empty-beam evaluator wrote rows: before=%v after=%v", before, after)
		}
	}
}

func coachEmptyBeamStepStates(evaluation supervisorEvaluation) string {
	states := make([]string, 0, len(evaluation.Steps))
	for _, step := range evaluation.Steps {
		states = append(states, step.State)
	}
	return strings.Join(states, ",")
}

func requireCoachEmptyBeamFinding(t *testing.T, graph *supervisorgraph.Graph, evaluation supervisorEvaluation, ruleID string) supervisorSalonNumber {
	t.Helper()
	finding, ok := coachFindingByRule(evaluation, ruleID)
	if !ok {
		t.Fatalf("missing finding %s: %+v", ruleID, evaluation.Findings)
	}
	if !graph.HasActiveRule(evaluation.EvaluatorID, finding.RuleID) {
		t.Fatalf("finding uses a rule that is not active for %s: %+v", evaluation.EvaluatorID, finding)
	}
	return finding
}

func evaluateCoachEmptyBeam(t *testing.T, application *app, graph *supervisorgraph.Graph, draft supervisorEmptyBeamDraft) supervisorEvaluation {
	t.Helper()
	return application.evaluateSupervisorEmptyBeam(graph, draft)
}

func insertCoachEmptyBeamOut(t *testing.T, application *app, beam, warper, date string, chelleIDAtExit int64) {
	t.Helper()
	if _, err := application.exec(`INSERT INTO empty_beam_out
		(tarikh_empty_beam_out,kod_navard,chellepich_name,description,chelle_id_at_exit)
		VALUES (?,?,?,'خروج باز آزمایشی',?)`, date, beam, warper, chelleIDAtExit); err != nil {
		t.Fatal(err)
	}
}

func insertCoachEmptyBeamReturn(t *testing.T, application *app, chelleID int64, date, shom, beam, warper string) {
	t.Helper()
	if _, err := application.exec(`INSERT INTO chelle
		(id_chelle,tarikh_chelle,shom_chelle,pich_chelle,codnavard_chelle)
		VALUES (?,?,?,?,?)`, chelleID, date, shom, warper, beam); err != nil {
		t.Fatal(err)
	}
}

func TestSupervisorEmptyBeamDraftJSONFieldNames(t *testing.T) {
	var draft supervisorEmptyBeamDraft
	raw := `{"id":11,"editing_id":12,"beam_id":13,"warper_id":14,"description":"خروج نورد خالی آزمایشی"}`
	if err := json.Unmarshal([]byte(raw), &draft); err != nil {
		t.Fatal(err)
	}
	if draft.ID != 11 || draft.EditingID != 12 || draft.BeamID != 13 || draft.WarperID != 14 ||
		draft.Description != "خروج نورد خالی آزمایشی" {
		t.Fatalf("draft JSON fields do not match the form names: %+v", draft)
	}
}

func TestSupervisorEmptyBeamReadyDraftAllowsWithoutWriting(t *testing.T) {
	application, draft, beamCode, warperName := newCoachEmptyBeamFixture(t)
	graph := coachEmptyBeamGraph(t)
	for _, ruleID := range []string{"B-001", "B-006", "B-007", "E-002", "G-002", "PILOT-EDIT-001"} {
		if !graph.HasActiveRule("evaluator:coach-empty-beam", ruleID) {
			t.Fatalf("empty-beam evaluator is missing active rule %s", ruleID)
		}
	}
	before := coachEmptyBeamRowCounts(t, application)

	evaluation := evaluateCoachEmptyBeam(t, application, graph, draft)
	if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("ready empty-beam draft should be ALLOW without findings: %+v", evaluation)
	}
	if evaluation.Operation != "empty_beam_out.create" || evaluation.Surface != "empty-beam-out" ||
		evaluation.EvaluatorID != "evaluator:coach-empty-beam" || evaluation.WorkflowID != "W-B01" ||
		evaluation.GraphVersion != graph.GraphVersion || evaluation.RuleSetVersion != "jojo-coach-0.1.0" ||
		evaluation.Mode != "coach-readonly" {
		t.Fatalf("empty-beam coach metadata is not graph-grounded: %+v", evaluation)
	}
	graphSteps := graph.StepsForWorkflow("W-B01")
	if len(evaluation.Steps) != 4 || len(graphSteps) != 4 {
		t.Fatalf("empty-beam steps=%+v want the four graph steps=%+v", evaluation.Steps, graphSteps)
	}
	for i, step := range graphSteps {
		if evaluation.Steps[i].Key != step.Key || evaluation.Steps[i].Label != step.Label {
			t.Fatalf("step %d=%+v does not match graph step %+v", i, evaluation.Steps[i], step)
		}
	}
	if states := coachEmptyBeamStepStates(evaluation); states != "done,done,done,current" {
		t.Fatalf("ready empty-beam step states=%s, want done,done,done,current: %+v", states, evaluation.Steps)
	}
	for i := 0; i < 3; i++ {
		if evaluation.Steps[i].State != "done" || evaluation.Steps[i].Evidence == "" {
			t.Fatalf("empty-beam step %s should be done with evidence: %+v", evaluation.Steps[i].Key, evaluation.Steps[i])
		}
	}
	if !strings.Contains(evaluation.Steps[0].Evidence, "beam_id=") || !strings.Contains(evaluation.Steps[0].Evidence, "warper_id=") {
		t.Fatalf("draft_fields evidence should name both selected IDs: %q", evaluation.Steps[0].Evidence)
	}
	if !strings.Contains(evaluation.Steps[1].Evidence, beamCode) || !strings.Contains(evaluation.Steps[1].Evidence, warperName) {
		t.Fatalf("beam_available evidence should show the resolved names: %q", evaluation.Steps[1].Evidence)
	}
	if !strings.Contains(evaluation.Steps[2].Evidence, "open_exits=0") {
		t.Fatalf("duplicate_open evidence should show zero open exits: %q", evaluation.Steps[2].Evidence)
	}
	if _, err := json.Marshal(evaluation); err != nil {
		t.Fatalf("ready empty-beam evaluation is not JSON-safe: %v", err)
	}
	requireCoachEmptyBeamRowsUnchanged(t, application, before)

	// The description is optional: an omitted or blank description is still a
	// complete new-record draft, and neither evaluation writes any row.
	withoutDescription := draft
	withoutDescription.Description = "   "
	evaluation = evaluateCoachEmptyBeam(t, application, graph, withoutDescription)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("description must stay optional: status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	requireCoachEmptyBeamRowsUnchanged(t, application, before)
	var count int
	if err := application.queryRow(`SELECT COUNT(*) FROM empty_beam_out`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("evaluator wrote empty_beam_out rows: count=%d", count)
	}
}

func TestSupervisorEmptyBeamGuidesMissingAndInvalidIDs(t *testing.T) {
	application, draft, _, _ := newCoachEmptyBeamFixture(t)
	graph := coachEmptyBeamGraph(t)
	before := coachEmptyBeamRowCounts(t, application)

	evaluation := evaluateCoachEmptyBeam(t, application, graph, supervisorEmptyBeamDraft{})
	if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
		t.Fatalf("empty draft status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding := requireCoachEmptyBeamFinding(t, graph, evaluation, "E-002")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "DRAFT_INCOMPLETE" ||
		finding.NextAction == nil || finding.NextAction.Tab != "empty-beam-out" || finding.NextAction.Field != "form" {
		t.Fatalf("missing fields guidance=%+v", finding)
	}
	for _, want := range []string{"نورد", "چله‌پیچ"} {
		if !strings.Contains(finding.Message, want) {
			t.Fatalf("missing fields message=%q does not mention %q", finding.Message, want)
		}
	}
	if states := coachEmptyBeamStepStates(evaluation); states != "current,remaining,remaining,remaining" {
		t.Fatalf("empty draft step states=%s: %+v", states, evaluation.Steps)
	}

	missingBeam := draft
	missingBeam.BeamID = 0
	evaluation = evaluateCoachEmptyBeam(t, application, graph, missingBeam)
	finding = requireCoachEmptyBeamFinding(t, graph, evaluation, "E-002")
	if finding.ReasonCode != "DRAFT_INCOMPLETE" || !strings.Contains(finding.Message, "نورد") {
		t.Fatalf("missing beam guidance=%+v", finding)
	}
	if states := coachEmptyBeamStepStates(evaluation); states != "current,remaining,remaining,remaining" {
		t.Fatalf("missing beam step states=%s", states)
	}

	missingWarper := draft
	missingWarper.WarperID = 0
	evaluation = evaluateCoachEmptyBeam(t, application, graph, missingWarper)
	finding = requireCoachEmptyBeamFinding(t, graph, evaluation, "E-002")
	if finding.ReasonCode != "DRAFT_INCOMPLETE" || !strings.Contains(finding.Message, "چله‌پیچ") {
		t.Fatalf("missing warper guidance=%+v", finding)
	}

	negative := supervisorEmptyBeamDraft{BeamID: -5, WarperID: -7}
	evaluation = evaluateCoachEmptyBeam(t, application, graph, negative)
	if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
		t.Fatalf("negative ids status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding = requireCoachEmptyBeamFinding(t, graph, evaluation, "E-002")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "DRAFT_INCOMPLETE" {
		t.Fatalf("negative ids should be incomplete, not edit or invalid lookup: %+v", finding)
	}
	if states := coachEmptyBeamStepStates(evaluation); states != "current,remaining,remaining,remaining" {
		t.Fatalf("negative ids step states=%s", states)
	}

	invalidBeam := draft
	invalidBeam.BeamID = 987654
	evaluation = evaluateCoachEmptyBeam(t, application, graph, invalidBeam)
	if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
		t.Fatalf("invalid beam status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding = requireCoachEmptyBeamFinding(t, graph, evaluation, "E-002")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "INVALID_BEAM" ||
		finding.NextAction == nil || finding.NextAction.Field != "beam_id" ||
		!strings.Contains(finding.Message, "987654") || !strings.Contains(finding.Message, "نورد") ||
		finding.Numbers["beam_id"] != 987654 {
		t.Fatalf("invalid beam guidance=%+v", finding)
	}
	if states := coachEmptyBeamStepStates(evaluation); states != "done,current,remaining,remaining" {
		t.Fatalf("invalid beam step states=%s: %+v", states, evaluation.Steps)
	}

	invalidWarper := draft
	invalidWarper.WarperID = 876543
	evaluation = evaluateCoachEmptyBeam(t, application, graph, invalidWarper)
	if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
		t.Fatalf("invalid warper status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding = requireCoachEmptyBeamFinding(t, graph, evaluation, "E-002")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "INVALID_WARPER" ||
		finding.NextAction == nil || finding.NextAction.Field != "warper_id" ||
		!strings.Contains(finding.Message, "876543") || !strings.Contains(finding.Message, "چله‌پیچ") ||
		finding.Numbers["warper_id"] != 876543 {
		t.Fatalf("invalid warper guidance=%+v", finding)
	}
	if states := coachEmptyBeamStepStates(evaluation); states != "done,current,remaining,remaining" {
		t.Fatalf("invalid warper step states=%s: %+v", states, evaluation.Steps)
	}
	if hasCoachRule(evaluation, "B-001") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
		t.Fatalf("invalid warper must not fall through to duplicate or edit findings: %+v", evaluation.Findings)
	}

	requireCoachEmptyBeamRowsUnchanged(t, application, before)
}

func TestSupervisorEmptyBeamGuidesDuplicateOpenBeamAndMirrorsReturnRule(t *testing.T) {
	t.Run("same beam with another warper still blocks", func(t *testing.T) {
		application, draft, beamCode, _ := newCoachEmptyBeamFixture(t)
		graph := coachEmptyBeamGraph(t)
		otherWarper := "چله‌پیچ دیگر-نورد خالی"
		insertCoachLookup(t, application, "chellepich", "id_chellepich", "name_chellepich", otherWarper)
		insertCoachEmptyBeamOut(t, application, beamCode, otherWarper, "1405/10/01", 0)
		before := coachEmptyBeamRowCounts(t, application)

		evaluation := evaluateCoachEmptyBeam(t, application, graph, draft)
		if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
			t.Fatalf("duplicate open beam status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachEmptyBeamFinding(t, graph, evaluation, "B-001")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "DUPLICATE_OPEN_BEAM" ||
			!strings.Contains(finding.Message, "خروج باز") || !strings.Contains(finding.Message, beamCode) ||
			finding.Numbers["open_exits"] != 1 ||
			finding.NextAction == nil || finding.NextAction.Tab != "empty-beam-out" || finding.NextAction.Field != "beam_id" {
			t.Fatalf("duplicate open beam guidance=%+v", finding)
		}
		if states := coachEmptyBeamStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("duplicate open beam step states=%s: %+v", states, evaluation.Steps)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" && step.Key != "draft_fields" && step.Key != "beam_available" {
				t.Fatalf("only the verified draft_fields and beam_available steps may be done: %+v", evaluation.Steps)
			}
		}
		requireCoachEmptyBeamRowsUnchanged(t, application, before)
	})

	t.Run("returned chelle releases the beam", func(t *testing.T) {
		application, draft, beamCode, warperName := newCoachEmptyBeamFixture(t)
		graph := coachEmptyBeamGraph(t)
		insertCoachEmptyBeamOut(t, application, beamCode, warperName, "1405/10/01", 0)
		insertCoachEmptyBeamReturn(t, application, 501, "1405/10/02", "CH-EMPTY-BEAM-RETURNED", beamCode, warperName)
		before := coachEmptyBeamRowCounts(t, application)

		evaluation := evaluateCoachEmptyBeam(t, application, graph, draft)
		if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("returned beam should allow a new exit: status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		if states := coachEmptyBeamStepStates(evaluation); states != "done,done,done,current" {
			t.Fatalf("returned beam step states=%s: %+v", states, evaluation.Steps)
		}
		if !strings.Contains(evaluation.Steps[2].Evidence, "open_exits=0") {
			t.Fatalf("returned beam duplicate_open evidence=%q", evaluation.Steps[2].Evidence)
		}
		requireCoachEmptyBeamRowsUnchanged(t, application, before)
	})

	t.Run("chelle at or before chelle_id_at_exit does not release the beam", func(t *testing.T) {
		application, draft, beamCode, warperName := newCoachEmptyBeamFixture(t)
		graph := coachEmptyBeamGraph(t)
		insertCoachEmptyBeamOut(t, application, beamCode, warperName, "1405/10/01", 5000)
		insertCoachEmptyBeamReturn(t, application, 4000, "1405/10/02", "CH-EMPTY-BEAM-OLD-ID", beamCode, warperName)

		evaluation := evaluateCoachEmptyBeam(t, application, graph, draft)
		if evaluation.GlobalStatus != "GUIDE" {
			t.Fatalf("chelle id at/before chelle_id_at_exit must not count as a return: status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachEmptyBeamFinding(t, graph, evaluation, "B-001")
		if finding.ReasonCode != "DUPLICATE_OPEN_BEAM" {
			t.Fatalf("old-id chelle still duplicate guidance=%+v", finding)
		}
		if states := coachEmptyBeamStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("old-id chelle step states=%s", states)
		}
	})

	t.Run("chelle dated before the exit does not release the beam", func(t *testing.T) {
		application, draft, beamCode, warperName := newCoachEmptyBeamFixture(t)
		graph := coachEmptyBeamGraph(t)
		insertCoachEmptyBeamOut(t, application, beamCode, warperName, "1405/10/05", 0)
		insertCoachEmptyBeamReturn(t, application, 6000, "1405/10/01", "CH-EMPTY-BEAM-OLD-DATE", beamCode, warperName)

		evaluation := evaluateCoachEmptyBeam(t, application, graph, draft)
		if evaluation.GlobalStatus != "GUIDE" {
			t.Fatalf("chelle dated before the exit must not count as a return: status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachEmptyBeamFinding(t, graph, evaluation, "B-001")
		if finding.ReasonCode != "DUPLICATE_OPEN_BEAM" {
			t.Fatalf("old-date chelle still duplicate guidance=%+v", finding)
		}
		if states := coachEmptyBeamStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("old-date chelle step states=%s", states)
		}
	})

	t.Run("chelle for another warper does not release the beam", func(t *testing.T) {
		application, draft, beamCode, warperName := newCoachEmptyBeamFixture(t)
		graph := coachEmptyBeamGraph(t)
		otherWarper := "چله‌پیچ دیگر-نورد خالی"
		insertCoachLookup(t, application, "chellepich", "id_chellepich", "name_chellepich", otherWarper)
		insertCoachEmptyBeamOut(t, application, beamCode, warperName, "1405/10/01", 0)
		insertCoachEmptyBeamReturn(t, application, 7000, "1405/10/02", "CH-EMPTY-BEAM-OTHER-WARPER", beamCode, otherWarper)

		evaluation := evaluateCoachEmptyBeam(t, application, graph, draft)
		if evaluation.GlobalStatus != "GUIDE" {
			t.Fatalf("chelle for another warper must not count as a return: status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachEmptyBeamFinding(t, graph, evaluation, "B-001")
		if finding.ReasonCode != "DUPLICATE_OPEN_BEAM" {
			t.Fatalf("other-warper chelle still duplicate guidance=%+v", finding)
		}
		if states := coachEmptyBeamStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("other-warper chelle step states=%s", states)
		}
	})
}

func TestSupervisorEmptyBeamTreatsEditingAsUnknown(t *testing.T) {
	application, draft, beamCode, warperName := newCoachEmptyBeamFixture(t)
	graph := coachEmptyBeamGraph(t)
	// Seed a duplicate open exit so editing precedence is also exercised: the
	// evaluator must never fall through to the new-record duplicate guidance.
	insertCoachEmptyBeamOut(t, application, beamCode, warperName, "1405/10/01", 0)
	before := coachEmptyBeamRowCounts(t, application)

	for name, mutate := range map[string]func(*supervisorEmptyBeamDraft){
		"id":         func(d *supervisorEmptyBeamDraft) { d.ID = 42 },
		"editing_id": func(d *supervisorEmptyBeamDraft) { d.EditingID = 43 },
	} {
		editing := draft
		mutate(&editing)
		evaluation := evaluateCoachEmptyBeam(t, application, graph, editing)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("%s: edit draft status=%s findings=%+v", name, evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachEmptyBeamFinding(t, graph, evaluation, "PILOT-EDIT-001")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "EDIT_NOT_SUPPORTED" {
			t.Fatalf("%s: edit guidance=%+v", name, finding)
		}
		if !strings.Contains(finding.Message, "ویرایش") || !strings.Contains(finding.Message, "خروج نورد خالی جدید") {
			t.Fatalf("%s: edit message should explain this is only for a new empty-beam exit: %q", name, finding.Message)
		}
		if len(evaluation.Findings) != 1 {
			t.Fatalf("%s: editing must not fall through to new-record guidance: %+v", name, evaluation.Findings)
		}
		if states := coachEmptyBeamStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("%s: edit step states=%s: %+v", name, states, evaluation.Steps)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" {
				t.Fatalf("%s: edit marked a step done: %+v", name, evaluation.Steps)
			}
		}
	}

	emptyEdit := supervisorEmptyBeamDraft{EditingID: 7}
	evaluation := evaluateCoachEmptyBeam(t, application, graph, emptyEdit)
	if evaluation.GlobalStatus != "UNKNOWN" || len(evaluation.Findings) != 1 || !hasCoachRule(evaluation, "PILOT-EDIT-001") {
		t.Fatalf("empty editing draft should be UNKNOWN PILOT-EDIT-001 only: %+v", evaluation)
	}

	requireCoachEmptyBeamRowsUnchanged(t, application, before)
}

func TestSupervisorEmptyBeamReportsUnknownWhenFactsUnavailable(t *testing.T) {
	t.Run("closed database", func(t *testing.T) {
		application, draft, _, _ := newCoachEmptyBeamFixture(t)
		graph := coachEmptyBeamGraph(t)
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachEmptyBeam(t, application, graph, draft)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("closed database status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachEmptyBeamFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("closed database guidance=%+v", finding)
		}
		if states := coachEmptyBeamStepStates(evaluation); states != "done,current,remaining,remaining" {
			t.Fatalf("closed database step states=%s: %+v", states, evaluation.Steps)
		}
	})

	for _, tc := range []struct {
		table  string
		states string
	}{
		{table: "kod_navard", states: "done,current,remaining,remaining"},
		{table: "chellepich", states: "done,current,remaining,remaining"},
		{table: "empty_beam_out", states: "done,done,current,remaining"},
		{table: "chelle", states: "done,done,current,remaining"},
	} {
		tc := tc
		t.Run("missing "+tc.table, func(t *testing.T) {
			application, draft, _, _ := newCoachEmptyBeamFixture(t)
			graph := coachEmptyBeamGraph(t)
			if _, err := application.exec(`DROP TABLE ` + tc.table); err != nil {
				t.Fatal(err)
			}
			evaluation := evaluateCoachEmptyBeam(t, application, graph, draft)
			if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
				t.Fatalf("missing %s status=%s findings=%+v", tc.table, evaluation.GlobalStatus, evaluation.Findings)
			}
			finding := requireCoachEmptyBeamFinding(t, graph, evaluation, "G-002")
			if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
				t.Fatalf("missing %s guidance=%+v", tc.table, finding)
			}
			if states := coachEmptyBeamStepStates(evaluation); states != tc.states {
				t.Fatalf("missing %s step states=%s, want %s: %+v", tc.table, states, tc.states, evaluation.Steps)
			}
			if hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "B-001") {
				t.Fatalf("missing %s must not be reported as a field or duplicate guide: %+v", tc.table, evaluation.Findings)
			}
		})
	}
}
