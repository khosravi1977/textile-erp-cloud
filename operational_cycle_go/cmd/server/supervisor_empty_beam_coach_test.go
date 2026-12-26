package main

import (
	"encoding/json"
	"fmt"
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

func insertCoachEmptyBeamOut(t *testing.T, application *app, beam, warper, date string, chelleIDAtExit int64) int64 {
	t.Helper()
	result, err := application.exec(`INSERT INTO empty_beam_out
		(tarikh_empty_beam_out,kod_navard,chellepich_name,description,chelle_id_at_exit)
		VALUES (?,?,?,'خروج باز آزمایشی',?)`, date, beam, warper, chelleIDAtExit)
	if err != nil {
		t.Fatal(err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// coachEmptyBeamRowSnapshot captures every stored column of one exit row so an
// edit evaluation can be proven to leave the row byte-for-byte unchanged.
func coachEmptyBeamRowSnapshot(t *testing.T, application *app, id int64) string {
	t.Helper()
	var date, beam, warper, description, createdAt string
	var chelleIDAtExit int64
	if err := application.queryRow(`SELECT COALESCE(tarikh_empty_beam_out,''), COALESCE(kod_navard,''),
		COALESCE(chellepich_name,''), COALESCE(description,''), COALESCE(chelle_id_at_exit,0),
		COALESCE(created_at,'')
		FROM empty_beam_out WHERE id_empty_beam_out=?`, id).Scan(
		&date, &beam, &warper, &description, &chelleIDAtExit, &createdAt); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%q|%q|%q|%q|%d|%q", date, beam, warper, description, chelleIDAtExit, createdAt)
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
	raw := `{"id":11,"editing_id":12,"beam_id":13,"warper_id":14,"description":"خروج نورد خالی آزمایشی","delete":true}`
	if err := json.Unmarshal([]byte(raw), &draft); err != nil {
		t.Fatal(err)
	}
	if draft.ID != 11 || draft.EditingID != 12 || draft.BeamID != 13 || draft.WarperID != 14 ||
		draft.Description != "خروج نورد خالی آزمایشی" || !draft.Delete {
		t.Fatalf("draft JSON fields do not match the form names: %+v", draft)
	}
}

func TestSupervisorEmptyBeamReadyDraftAllowsWithoutWriting(t *testing.T) {
	application, draft, beamCode, warperName := newCoachEmptyBeamFixture(t)
	graph := coachEmptyBeamGraph(t)
	for _, ruleID := range []string{"B-001", "B-006", "B-007", "E-002", "G-002"} {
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

func TestSupervisorEmptyBeamEditAllowsExistingRowWithoutWriting(t *testing.T) {
	application, draft, beamCode, warperName := newCoachEmptyBeamFixture(t)
	graph := coachEmptyBeamGraph(t)
	rowID := insertCoachEmptyBeamOut(t, application, beamCode, warperName, "1405/10/01", 0)
	before := coachEmptyBeamRowCounts(t, application)
	beforeRow := coachEmptyBeamRowSnapshot(t, application, rowID)

	for _, tc := range []struct {
		name   string
		mutate func(*supervisorEmptyBeamDraft)
	}{
		{name: "id (direct evaluate draft shape)", mutate: func(d *supervisorEmptyBeamDraft) { d.ID = rowID }},
		{name: "editing_id (form bridge fallback)", mutate: func(d *supervisorEmptyBeamDraft) { d.EditingID = rowID }},
		{name: "id wins over a different editing_id like the handler", mutate: func(d *supervisorEmptyBeamDraft) { d.ID, d.EditingID = rowID, rowID+500 }},
	} {
		edit := draft
		tc.mutate(&edit)
		evaluation := evaluateCoachEmptyBeam(t, application, graph, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("%s: existing empty-beam edit should be ALLOW without findings: %+v", tc.name, evaluation)
		}
		if evaluation.Operation != "empty_beam_out.update" || evaluation.Surface != "empty-beam-out" ||
			evaluation.EvaluatorID != "evaluator:coach-empty-beam" || evaluation.WorkflowID != "W-B01" ||
			evaluation.GraphVersion != graph.GraphVersion || evaluation.RuleSetVersion != "jojo-coach-0.1.0" ||
			evaluation.Mode != "coach-readonly" {
			t.Fatalf("%s: empty-beam edit metadata is not graph-grounded: %+v", tc.name, evaluation)
		}
		if states := coachEmptyBeamStepStates(evaluation); states != "done,done,done,current" {
			t.Fatalf("%s: edit step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, fmt.Sprintf("edit_id=%d", rowID)) ||
			!strings.Contains(evidence, "exists=true") || !strings.Contains(evidence, "beam_id=") ||
			!strings.Contains(evidence, "warper_id=") {
			t.Fatalf("%s: draft_fields evidence should carry the verified edit target and validated fields: %q", tc.name, evidence)
		}
		if !strings.Contains(evaluation.Steps[1].Evidence, beamCode) || !strings.Contains(evaluation.Steps[1].Evidence, warperName) {
			t.Fatalf("%s: beam_available evidence should show the resolved names: %q", tc.name, evaluation.Steps[1].Evidence)
		}
		if !strings.Contains(evaluation.Steps[2].Evidence, "open_exits=0") {
			t.Fatalf("%s: duplicate_open evidence should show zero other open exits: %q", tc.name, evaluation.Steps[2].Evidence)
		}
		for _, ruleID := range []string{"E-002", "G-002", "B-001"} {
			if hasCoachRule(evaluation, ruleID) {
				t.Fatalf("%s: valid edit must not carry %s: %+v", tc.name, ruleID, evaluation.Findings)
			}
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("%s: empty-beam edit evaluation is not JSON-safe: %v", tc.name, err)
		}
	}

	// The description stays optional for an edit, exactly as for a create.
	optional := draft
	optional.EditingID = rowID
	optional.Description = "   "
	evaluation := evaluateCoachEmptyBeam(t, application, graph, optional)
	if evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "empty_beam_out.update" || len(evaluation.Findings) != 0 {
		t.Fatalf("description must stay optional for an edit: %+v", evaluation)
	}

	requireCoachEmptyBeamRowsUnchanged(t, application, before)
	if afterRow := coachEmptyBeamRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("empty-beam evaluator changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
	if count := rowCount(t, application, "empty_beam_out"); count != 1 {
		t.Fatalf("empty-beam evaluator wrote empty_beam_out rows during edit: count=%d", count)
	}
}

func TestSupervisorEmptyBeamEditCanReassignBeamAndWarper(t *testing.T) {
	application, draft, beamCode, warperName := newCoachEmptyBeamFixture(t)
	graph := coachEmptyBeamGraph(t)
	rowID := insertCoachEmptyBeamOut(t, application, beamCode, warperName, "1405/10/01", 0)
	beforeRow := coachEmptyBeamRowSnapshot(t, application, rowID)

	otherBeam := "N-JOJO-EMPTY-BEAM-EDIT-2"
	otherWarper := "چله‌پیچ دیگر-ویرایش نورد خالی"
	otherBeamID := insertCoachLookup(t, application, "kod_navard", "id_kod_navard", "kod_kod_navard", otherBeam)
	otherWarperID := insertCoachLookup(t, application, "chellepich", "id_chellepich", "name_chellepich", otherWarper)
	before := coachEmptyBeamRowCounts(t, application)

	edit := draft
	edit.EditingID = rowID
	edit.BeamID = otherBeamID
	edit.WarperID = otherWarperID
	evaluation := evaluateCoachEmptyBeam(t, application, graph, edit)
	if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "empty_beam_out.update" || len(evaluation.Findings) != 0 {
		t.Fatalf("reassigning the edited exit to another existing beam/warper should be ALLOW: %+v", evaluation)
	}
	if states := coachEmptyBeamStepStates(evaluation); states != "done,done,done,current" {
		t.Fatalf("reassigned edit step states=%s: %+v", states, evaluation.Steps)
	}
	if !strings.Contains(evaluation.Steps[1].Evidence, otherBeam) || !strings.Contains(evaluation.Steps[1].Evidence, otherWarper) {
		t.Fatalf("reassigned edit evidence should show the new resolved names: %q", evaluation.Steps[1].Evidence)
	}
	requireCoachEmptyBeamRowsUnchanged(t, application, before)
	if afterRow := coachEmptyBeamRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("reassigning empty-beam evaluator changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
}

func TestSupervisorEmptyBeamEditGuidesMissingRecord(t *testing.T) {
	application, draft, _, _ := newCoachEmptyBeamFixture(t)
	graph := coachEmptyBeamGraph(t)
	before := coachEmptyBeamRowCounts(t, application)

	for _, tc := range []struct {
		name   string
		wantID int64
		mutate func(*supervisorEmptyBeamDraft)
	}{
		{name: "editing_id", wantID: 4242, mutate: func(d *supervisorEmptyBeamDraft) { d.EditingID = 4242 }},
		{name: "id", wantID: 4243, mutate: func(d *supervisorEmptyBeamDraft) { d.ID = 4243 }},
		{name: "both", wantID: 4244, mutate: func(d *supervisorEmptyBeamDraft) { d.ID, d.EditingID = 4244, 4244 }},
		{name: "id wins over a different editing_id", wantID: 4245, mutate: func(d *supervisorEmptyBeamDraft) { d.ID, d.EditingID = 4245, 4246 }},
	} {
		edit := draft
		tc.mutate(&edit)
		evaluation := evaluateCoachEmptyBeam(t, application, graph, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" {
			t.Fatalf("%s: missing edit target status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		if evaluation.Operation != "empty_beam_out.update" {
			t.Fatalf("%s: missing edit target operation=%q", tc.name, evaluation.Operation)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("%s: missing edit target should only guide the missing row: %+v", tc.name, evaluation.Findings)
		}
		finding := requireCoachEmptyBeamFinding(t, graph, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "NOT_FOUND" || finding.NextAction == nil ||
			finding.NextAction.Tab != "empty-beam-out" || finding.NextAction.Field != "id" ||
			finding.Numbers["edit_id"] != float64(tc.wantID) ||
			!strings.Contains(finding.Message, fmt.Sprintf("%d", tc.wantID)) ||
			!strings.Contains(finding.Message, "پیدا نشد") || !strings.Contains(finding.Message, "ویرایش") {
			t.Fatalf("%s: missing edit target guidance=%+v", tc.name, finding)
		}
		if states := coachEmptyBeamStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("%s: missing edit target step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" {
				t.Fatalf("%s: missing edit target marked a step done: %+v", tc.name, evaluation.Steps)
			}
		}
	}

	// An edit draft with an empty form is still checked against the row it
	// names: the missing row is guided as E-002, not blanket UNKNOWN.
	emptyEdit := supervisorEmptyBeamDraft{EditingID: 7}
	evaluation := evaluateCoachEmptyBeam(t, application, graph, emptyEdit)
	if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "empty_beam_out.update" || hasCoachRule(evaluation, "PILOT-EDIT-001") {
		t.Fatalf("empty editing draft should guide the missing row, not PILOT-EDIT-001: %+v", evaluation)
	}
	finding := requireCoachEmptyBeamFinding(t, graph, evaluation, "E-002")
	if finding.ReasonCode != "NOT_FOUND" || finding.Numbers["edit_id"] != 7 {
		t.Fatalf("empty editing draft guidance=%+v", finding)
	}
	requireCoachEmptyBeamRowsUnchanged(t, application, before)

	t.Run("id wins over an existing editing_id target", func(t *testing.T) {
		application, draft, beamCode, warperName := newCoachEmptyBeamFixture(t)
		graph := coachEmptyBeamGraph(t)
		existingID := insertCoachEmptyBeamOut(t, application, beamCode, warperName, "1405/10/01", 0)
		before := coachEmptyBeamRowCounts(t, application)
		edit := draft
		edit.ID, edit.EditingID = 5151, existingID
		evaluation := evaluateCoachEmptyBeam(t, application, graph, edit)
		if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "empty_beam_out.update" {
			t.Fatalf("id must win over editing_id like the handler: status=%s operation=%q findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding := requireCoachEmptyBeamFinding(t, graph, evaluation, "E-002")
		if finding.ReasonCode != "NOT_FOUND" || finding.Numbers["edit_id"] != 5151 {
			t.Fatalf("id must win over editing_id like the handler: guidance=%+v", finding)
		}
		requireCoachEmptyBeamRowsUnchanged(t, application, before)
	})
}

func TestSupervisorEmptyBeamEditUsesCreateFieldRules(t *testing.T) {
	application, draft, beamCode, warperName := newCoachEmptyBeamFixture(t)
	graph := coachEmptyBeamGraph(t)
	rowID := insertCoachEmptyBeamOut(t, application, beamCode, warperName, "1405/10/01", 0)
	before := coachEmptyBeamRowCounts(t, application)
	beforeRow := coachEmptyBeamRowSnapshot(t, application, rowID)

	for _, tc := range []struct {
		name       string
		reason     string
		field      string
		wantStates string
		mutate     func(*supervisorEmptyBeamDraft)
	}{
		{name: "missing beam", reason: "DRAFT_INCOMPLETE", field: "form", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorEmptyBeamDraft) { d.BeamID = 0 }},
		{name: "missing warper", reason: "DRAFT_INCOMPLETE", field: "form", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorEmptyBeamDraft) { d.WarperID = 0 }},
		{name: "negative beam", reason: "DRAFT_INCOMPLETE", field: "form", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorEmptyBeamDraft) { d.BeamID = -5 }},
		{name: "invalid beam", reason: "INVALID_BEAM", field: "beam_id", wantStates: "done,current,remaining,remaining",
			mutate: func(d *supervisorEmptyBeamDraft) { d.BeamID = 987654 }},
		{name: "invalid warper", reason: "INVALID_WARPER", field: "warper_id", wantStates: "done,current,remaining,remaining",
			mutate: func(d *supervisorEmptyBeamDraft) { d.WarperID = 876543 }},
	} {
		edit := draft
		edit.EditingID = rowID
		tc.mutate(&edit)
		evaluation := evaluateCoachEmptyBeam(t, application, graph, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" {
			t.Fatalf("%s: invalid edit field status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		if evaluation.Operation != "empty_beam_out.update" {
			t.Fatalf("%s: invalid edit field operation=%q", tc.name, evaluation.Operation)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") || hasCoachRule(evaluation, "B-001") {
			t.Fatalf("%s: invalid edit field should be plain E-002 field guidance: %+v", tc.name, evaluation.Findings)
		}
		finding := requireCoachEmptyBeamFinding(t, graph, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != tc.reason ||
			finding.NextAction == nil || finding.NextAction.Tab != "empty-beam-out" || finding.NextAction.Field != tc.field {
			t.Fatalf("%s: invalid edit field guidance=%+v", tc.name, finding)
		}
		if states := coachEmptyBeamStepStates(evaluation); states != tc.wantStates {
			t.Fatalf("%s: invalid edit field step states=%s want=%s: %+v", tc.name, states, tc.wantStates, evaluation.Steps)
		}
	}

	// Missing required fields still win over invalid lookup values on an edit.
	both := draft
	both.ID = rowID
	both.BeamID = 0
	both.WarperID = 876543
	evaluation := evaluateCoachEmptyBeam(t, application, graph, both)
	finding := requireCoachEmptyBeamFinding(t, graph, evaluation, "E-002")
	if finding.ReasonCode != "DRAFT_INCOMPLETE" || !strings.Contains(finding.Message, "نورد") {
		t.Fatalf("edit missing beam should be reported before invalid warper: %+v", finding)
	}
	requireCoachEmptyBeamRowsUnchanged(t, application, before)
	if afterRow := coachEmptyBeamRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("invalid empty-beam edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
}

func TestSupervisorEmptyBeamEditMirrorsDuplicateOpenRules(t *testing.T) {
	t.Run("the edited row is excluded from its own open count", func(t *testing.T) {
		application, draft, beamCode, warperName := newCoachEmptyBeamFixture(t)
		graph := coachEmptyBeamGraph(t)
		rowID := insertCoachEmptyBeamOut(t, application, beamCode, warperName, "1405/10/01", 0)
		before := coachEmptyBeamRowCounts(t, application)
		beforeRow := coachEmptyBeamRowSnapshot(t, application, rowID)

		edit := draft
		edit.EditingID = rowID
		evaluation := evaluateCoachEmptyBeam(t, application, graph, edit)
		if evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "empty_beam_out.update" || len(evaluation.Findings) != 0 {
			t.Fatalf("editing the only open exit should be ALLOW with the row excluded from its own count: %+v", evaluation)
		}
		if states := coachEmptyBeamStepStates(evaluation); states != "done,done,done,current" {
			t.Fatalf("self-excluded edit step states=%s: %+v", states, evaluation.Steps)
		}
		requireCoachEmptyBeamRowsUnchanged(t, application, before)
		if afterRow := coachEmptyBeamRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("self-excluded edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("another open exit for the same beam blocks the edit", func(t *testing.T) {
		application, draft, beamCode, warperName := newCoachEmptyBeamFixture(t)
		graph := coachEmptyBeamGraph(t)
		rowID := insertCoachEmptyBeamOut(t, application, beamCode, warperName, "1405/10/01", 0)
		otherWarper := "چله‌پیچ دیگر-خروج باز هم‌نورد"
		insertCoachLookup(t, application, "chellepich", "id_chellepich", "name_chellepich", otherWarper)
		insertCoachEmptyBeamOut(t, application, beamCode, otherWarper, "1405/10/02", 0)
		before := coachEmptyBeamRowCounts(t, application)
		beforeRow := coachEmptyBeamRowSnapshot(t, application, rowID)

		edit := draft
		edit.ID = rowID
		evaluation := evaluateCoachEmptyBeam(t, application, graph, edit)
		if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success || evaluation.Operation != "empty_beam_out.update" {
			t.Fatalf("another open exit status=%s operation=%q findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") || hasCoachRule(evaluation, "E-002") {
			t.Fatalf("another open exit must only guide the duplicate: %+v", evaluation.Findings)
		}
		finding := requireCoachEmptyBeamFinding(t, graph, evaluation, "B-001")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "DUPLICATE_OPEN_BEAM" ||
			!strings.Contains(finding.Message, "خروج باز") || !strings.Contains(finding.Message, beamCode) ||
			finding.Numbers["open_exits"] != 1 ||
			finding.NextAction == nil || finding.NextAction.Tab != "empty-beam-out" || finding.NextAction.Field != "beam_id" {
			t.Fatalf("other open exit guidance=%+v", finding)
		}
		if states := coachEmptyBeamStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("other open exit step states=%s: %+v", states, evaluation.Steps)
		}
		requireCoachEmptyBeamRowsUnchanged(t, application, before)
		if afterRow := coachEmptyBeamRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("blocked edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("an open exit for the target beam blocks moving the edited row", func(t *testing.T) {
		application, draft, beamCode, warperName := newCoachEmptyBeamFixture(t)
		graph := coachEmptyBeamGraph(t)
		rowID := insertCoachEmptyBeamOut(t, application, beamCode, warperName, "1405/10/01", 0)
		targetBeam := "N-JOJO-EMPTY-BEAM-TARGET-OPEN"
		targetBeamID := insertCoachLookup(t, application, "kod_navard", "id_kod_navard", "kod_kod_navard", targetBeam)
		insertCoachEmptyBeamOut(t, application, targetBeam, warperName, "1405/10/02", 0)
		before := coachEmptyBeamRowCounts(t, application)

		edit := draft
		edit.EditingID = rowID
		edit.BeamID = targetBeamID
		evaluation := evaluateCoachEmptyBeam(t, application, graph, edit)
		if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "empty_beam_out.update" {
			t.Fatalf("moving to a beam with an open exit status=%s operation=%q findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding := requireCoachEmptyBeamFinding(t, graph, evaluation, "B-001")
		if finding.ReasonCode != "DUPLICATE_OPEN_BEAM" || finding.Numbers["open_exits"] != 1 ||
			!strings.Contains(finding.Message, targetBeam) {
			t.Fatalf("moving to a beam with an open exit guidance=%+v", finding)
		}
		if states := coachEmptyBeamStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("moving to an open beam step states=%s: %+v", states, evaluation.Steps)
		}
		requireCoachEmptyBeamRowsUnchanged(t, application, before)
	})

	t.Run("a returned exit of the target beam does not block moving the edited row", func(t *testing.T) {
		application, draft, beamCode, warperName := newCoachEmptyBeamFixture(t)
		graph := coachEmptyBeamGraph(t)
		rowID := insertCoachEmptyBeamOut(t, application, beamCode, warperName, "1405/10/01", 0)
		targetBeam := "N-JOJO-EMPTY-BEAM-TARGET-RETURNED"
		targetBeamID := insertCoachLookup(t, application, "kod_navard", "id_kod_navard", "kod_kod_navard", targetBeam)
		insertCoachEmptyBeamOut(t, application, targetBeam, warperName, "1405/10/01", 0)
		insertCoachEmptyBeamReturn(t, application, 501, "1405/10/02", "CH-EMPTY-BEAM-TARGET-RETURNED", targetBeam, warperName)
		before := coachEmptyBeamRowCounts(t, application)
		beforeRow := coachEmptyBeamRowSnapshot(t, application, rowID)

		edit := draft
		edit.EditingID = rowID
		edit.BeamID = targetBeamID
		evaluation := evaluateCoachEmptyBeam(t, application, graph, edit)
		if evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "empty_beam_out.update" || len(evaluation.Findings) != 0 {
			t.Fatalf("a returned target exit should not block an edit: %+v", evaluation)
		}
		if states := coachEmptyBeamStepStates(evaluation); states != "done,done,done,current" {
			t.Fatalf("returned target edit step states=%s: %+v", states, evaluation.Steps)
		}
		if !strings.Contains(evaluation.Steps[2].Evidence, "open_exits=0") {
			t.Fatalf("returned target edit duplicate_open evidence=%q", evaluation.Steps[2].Evidence)
		}
		requireCoachEmptyBeamRowsUnchanged(t, application, before)
		if afterRow := coachEmptyBeamRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("returned-target edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("editing a returned exit is allowed like the handler", func(t *testing.T) {
		application, draft, beamCode, warperName := newCoachEmptyBeamFixture(t)
		graph := coachEmptyBeamGraph(t)
		rowID := insertCoachEmptyBeamOut(t, application, beamCode, warperName, "1405/10/01", 0)
		insertCoachEmptyBeamReturn(t, application, 601, "1405/10/02", "CH-EMPTY-BEAM-RETURNED-EDIT", beamCode, warperName)
		before := coachEmptyBeamRowCounts(t, application)
		beforeRow := coachEmptyBeamRowSnapshot(t, application, rowID)

		edit := draft
		edit.ID = rowID
		evaluation := evaluateCoachEmptyBeam(t, application, graph, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "empty_beam_out.update" || len(evaluation.Findings) != 0 {
			t.Fatalf("the handler has no returned-row edit guard, so the edit should be ALLOW: %+v", evaluation)
		}
		if states := coachEmptyBeamStepStates(evaluation); states != "done,done,done,current" {
			t.Fatalf("returned exit edit step states=%s: %+v", states, evaluation.Steps)
		}
		if hasCoachRule(evaluation, "B-007") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("returned edit should not carry an invented restriction: %+v", evaluation.Findings)
		}
		requireCoachEmptyBeamRowsUnchanged(t, application, before)
		if afterRow := coachEmptyBeamRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("returned edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("editing a returned exit is still blocked by another open exit", func(t *testing.T) {
		application, draft, beamCode, warperName := newCoachEmptyBeamFixture(t)
		graph := coachEmptyBeamGraph(t)
		rowID := insertCoachEmptyBeamOut(t, application, beamCode, warperName, "1405/10/01", 0)
		insertCoachEmptyBeamReturn(t, application, 602, "1405/10/02", "CH-EMPTY-BEAM-RETURNED-STILL-OPEN", beamCode, warperName)
		otherWarper := "چله‌پیچ دیگر-خروج باز پس از برگشت"
		insertCoachLookup(t, application, "chellepich", "id_chellepich", "name_chellepich", otherWarper)
		insertCoachEmptyBeamOut(t, application, beamCode, otherWarper, "1405/10/05", 0)
		before := coachEmptyBeamRowCounts(t, application)
		beforeRow := coachEmptyBeamRowSnapshot(t, application, rowID)

		edit := draft
		edit.EditingID = rowID
		evaluation := evaluateCoachEmptyBeam(t, application, graph, edit)
		if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "empty_beam_out.update" {
			t.Fatalf("a returned exit edit with another open exit status=%s operation=%q findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding := requireCoachEmptyBeamFinding(t, graph, evaluation, "B-001")
		if finding.ReasonCode != "DUPLICATE_OPEN_BEAM" || finding.Numbers["open_exits"] != 1 {
			t.Fatalf("returned exit edit with another open exit guidance=%+v", finding)
		}
		if states := coachEmptyBeamStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("returned exit edit with another open exit step states=%s: %+v", states, evaluation.Steps)
		}
		requireCoachEmptyBeamRowsUnchanged(t, application, before)
		if afterRow := coachEmptyBeamRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("blocked returned edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
		}
	})
}

func TestSupervisorEmptyBeamEditReportsUnknownWhenFactsUnavailable(t *testing.T) {
	t.Run("closed database", func(t *testing.T) {
		application, draft, beamCode, warperName := newCoachEmptyBeamFixture(t)
		graph := coachEmptyBeamGraph(t)
		rowID := insertCoachEmptyBeamOut(t, application, beamCode, warperName, "1405/10/01", 0)
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		edit := draft
		edit.EditingID = rowID
		evaluation := evaluateCoachEmptyBeam(t, application, graph, edit)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success || evaluation.Operation != "empty_beam_out.update" {
			t.Fatalf("closed database edit status=%s operation=%q findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding := requireCoachEmptyBeamFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("closed database edit guidance=%+v", finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("closed database edit must be UNKNOWN G-002 only: %+v", evaluation.Findings)
		}
		if states := coachEmptyBeamStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("closed database edit step states=%s: %+v", states, evaluation.Steps)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" {
				t.Fatalf("closed database edit marked an unverified step done: %+v", evaluation.Steps)
			}
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("closed database edit evaluation is not JSON-safe: %v", err)
		}
	})

	for _, tc := range []struct {
		table  string
		states string
	}{
		{table: "empty_beam_out", states: "current,remaining,remaining,remaining"},
		{table: "kod_navard", states: "done,current,remaining,remaining"},
		{table: "chellepich", states: "done,current,remaining,remaining"},
		{table: "chelle", states: "done,done,current,remaining"},
	} {
		tc := tc
		t.Run("missing "+tc.table, func(t *testing.T) {
			application, draft, beamCode, warperName := newCoachEmptyBeamFixture(t)
			graph := coachEmptyBeamGraph(t)
			rowID := insertCoachEmptyBeamOut(t, application, beamCode, warperName, "1405/10/01", 0)
			before := coachEmptyBeamRowCounts(t, application)
			beforeRow := coachEmptyBeamRowSnapshot(t, application, rowID)
			if _, err := application.exec(`DROP TABLE ` + tc.table); err != nil {
				t.Fatal(err)
			}
			edit := draft
			edit.ID = rowID
			evaluation := evaluateCoachEmptyBeam(t, application, graph, edit)
			if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success || evaluation.Operation != "empty_beam_out.update" {
				t.Fatalf("missing %s edit status=%s operation=%q findings=%+v", tc.table, evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
			}
			finding := requireCoachEmptyBeamFinding(t, graph, evaluation, "G-002")
			if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
				t.Fatalf("missing %s edit guidance=%+v", tc.table, finding)
			}
			if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
				t.Fatalf("missing %s edit must be UNKNOWN G-002 only: %+v", tc.table, evaluation.Findings)
			}
			if states := coachEmptyBeamStepStates(evaluation); states != tc.states {
				t.Fatalf("missing %s edit step states=%s, want %s: %+v", tc.table, states, tc.states, evaluation.Steps)
			}
			// Same table order as coachEmptyBeamRowCounts.
			tables := []string{"empty_beam_out", "chelle", "kod_navard", "chellepich"}
			for i, table := range tables {
				if table == tc.table {
					continue
				}
				if after := rowCount(t, application, table); after != before[i] {
					t.Fatalf("missing %s edit wrote %s rows: before=%d after=%d", tc.table, table, before[i], after)
				}
			}
			if tc.table != "empty_beam_out" {
				if afterRow := coachEmptyBeamRowSnapshot(t, application, rowID); afterRow != beforeRow {
					t.Fatalf("missing %s edit changed the edited row: before=%q after=%q", tc.table, beforeRow, afterRow)
				}
			}
		})
	}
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

func TestSupervisorEmptyBeamDeleteAllowsOpenExitWithoutWriting(t *testing.T) {
	application, _, beamCode, warperName := newCoachEmptyBeamFixture(t)
	graph := coachEmptyBeamGraph(t)
	rowID := insertCoachEmptyBeamOut(t, application, beamCode, warperName, "1405/10/01", 0)
	before := coachEmptyBeamRowCounts(t, application)
	beforeRow := coachEmptyBeamRowSnapshot(t, application, rowID)

	for _, tc := range []struct {
		name   string
		mutate func(*supervisorEmptyBeamDraft)
	}{
		{name: "id (direct evaluate draft shape)", mutate: func(d *supervisorEmptyBeamDraft) { d.ID = rowID }},
		{name: "editing_id (form bridge fallback)", mutate: func(d *supervisorEmptyBeamDraft) { d.EditingID = rowID }},
		{name: "id wins over a different editing_id like the handler", mutate: func(d *supervisorEmptyBeamDraft) { d.ID, d.EditingID = rowID, rowID+500 }},
		{name: "delete ignores create/update form fields", mutate: func(d *supervisorEmptyBeamDraft) {
			d.ID = rowID
			d.BeamID = 0
			d.WarperID = -7
			d.Description = "   "
		}},
	} {
		del := supervisorEmptyBeamDraft{Delete: true}
		tc.mutate(&del)
		evaluation := evaluateCoachEmptyBeam(t, application, graph, del)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("%s: existing open empty-beam delete should be ALLOW without findings: %+v", tc.name, evaluation)
		}
		if evaluation.Operation != "empty_beam_out.delete" || evaluation.Surface != "empty-beam-out" ||
			evaluation.EvaluatorID != "evaluator:coach-empty-beam" || evaluation.WorkflowID != "W-B01" ||
			evaluation.GraphVersion != graph.GraphVersion || evaluation.RuleSetVersion != "jojo-coach-0.1.0" ||
			evaluation.Mode != "coach-readonly" {
			t.Fatalf("%s: empty-beam delete metadata is not graph-grounded: %+v", tc.name, evaluation)
		}
		if states := coachEmptyBeamStepStates(evaluation); states != "done,done,done,current" {
			t.Fatalf("%s: delete step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, "delete=true") ||
			!strings.Contains(evidence, "exists=true") || !strings.Contains(evidence, "handler=emptyBeamOutByID") ||
			!strings.Contains(evidence, fmt.Sprintf("edit_id=%d", rowID)) ||
			!strings.Contains(evidence, "beam="+beamCode) || !strings.Contains(evidence, "warper="+warperName) {
			t.Fatalf("%s: delete target evidence=%q", tc.name, evidence)
		}
		if evidence := evaluation.Steps[1].Evidence; !strings.Contains(evidence, "delete=true") ||
			!strings.Contains(evidence, "beam="+beamCode) || !strings.Contains(evidence, "warper="+warperName) {
			t.Fatalf("%s: delete beam/warper evidence=%q", tc.name, evidence)
		}
		if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "returned_chelles=0") ||
			!strings.Contains(evidence, "pending_open=true") || !strings.Contains(evidence, "other_open_exits=0") ||
			!strings.Contains(evidence, "handler_dependency_guard=none") {
			t.Fatalf("%s: delete dependency evidence=%q", tc.name, evidence)
		}
		if evidence := evaluation.Steps[3].Evidence; !strings.Contains(evidence, "final_delete=user_confirmed") ||
			!strings.Contains(evidence, "handler_final_check=emptyBeamOutByID") || !strings.Contains(evidence, "coach_deleted=false") {
			t.Fatalf("%s: delete ready evidence=%q", tc.name, evidence)
		}
		for _, want := range []string{"حذف", "تأیید", "handler", "emptyBeamOutByID", "empty_beam_out", "باز"} {
			if !strings.Contains(evaluation.Summary, want) {
				t.Fatalf("%s: delete summary=%q is missing %q", tc.name, evaluation.Summary, want)
			}
		}
		if strings.Contains(evaluation.Summary, "WARN") || strings.Contains(evaluation.Summary, "هشدار") {
			t.Fatalf("%s: an allowed open-exit delete must not carry warning wording: %q", tc.name, evaluation.Summary)
		}
		for _, rule := range []string{"E-002", "G-002", "B-001", "B-007", "PILOT-EDIT-001"} {
			if hasCoachRule(evaluation, rule) {
				t.Fatalf("%s: valid delete must not carry %s: %+v", tc.name, rule, evaluation.Findings)
			}
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("%s: delete evaluation is not JSON-safe: %v", tc.name, err)
		}
	}

	requireCoachEmptyBeamRowsUnchanged(t, application, before)
	if afterRow := coachEmptyBeamRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("empty-beam delete evaluator changed the target row: before=%q after=%q", beforeRow, afterRow)
	}
	if count := rowCount(t, application, "empty_beam_out"); count != 1 {
		t.Fatalf("empty-beam delete evaluator wrote empty_beam_out rows: count=%d", count)
	}
}

func TestSupervisorEmptyBeamDeleteGuidesMissingTarget(t *testing.T) {
	application, _, _, _ := newCoachEmptyBeamFixture(t)
	graph := coachEmptyBeamGraph(t)
	before := coachEmptyBeamRowCounts(t, application)

	for _, tc := range []struct {
		name   string
		wantID int64
		mutate func(*supervisorEmptyBeamDraft)
	}{
		{name: "editing_id", wantID: 4242, mutate: func(d *supervisorEmptyBeamDraft) { d.EditingID = 4242 }},
		{name: "id", wantID: 4243, mutate: func(d *supervisorEmptyBeamDraft) { d.ID = 4243 }},
		{name: "both", wantID: 4244, mutate: func(d *supervisorEmptyBeamDraft) { d.ID, d.EditingID = 4244, 4244 }},
		{name: "id wins over a different editing_id", wantID: 4245, mutate: func(d *supervisorEmptyBeamDraft) { d.ID, d.EditingID = 4245, 4246 }},
	} {
		del := supervisorEmptyBeamDraft{Delete: true}
		tc.mutate(&del)
		evaluation := evaluateCoachEmptyBeam(t, application, graph, del)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" {
			t.Fatalf("%s: missing delete target status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		if evaluation.Operation != "empty_beam_out.delete" {
			t.Fatalf("%s: missing delete target operation=%q", tc.name, evaluation.Operation)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "G-002") || hasCoachRule(evaluation, "B-001") ||
			hasCoachRule(evaluation, "B-007") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("%s: missing delete target should only guide the missing row: %+v", tc.name, evaluation.Findings)
		}
		finding := requireCoachEmptyBeamFinding(t, graph, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "NOT_FOUND" || finding.NextAction == nil ||
			finding.NextAction.Tab != "empty-beam-out" || finding.NextAction.Field != "id" ||
			finding.Numbers["edit_id"] != float64(tc.wantID) ||
			!strings.Contains(finding.Message, fmt.Sprintf("%d", tc.wantID)) ||
			!strings.Contains(finding.Message, "پیدا نشد") || !strings.Contains(finding.Message, "حذف") {
			t.Fatalf("%s: missing delete target guidance=%+v", tc.name, finding)
		}
		if states := coachEmptyBeamStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("%s: missing delete target step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" {
				t.Fatalf("%s: missing delete target marked a step done: %+v", tc.name, evaluation.Steps)
			}
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("%s: missing delete target evaluation is not JSON-safe: %v", tc.name, err)
		}
	}
	requireCoachEmptyBeamRowsUnchanged(t, application, before)

	// A delete draft with no target id at all is guided as E-002 too: the
	// create/update field checks never run on the delete path.
	for name, del := range map[string]supervisorEmptyBeamDraft{
		"delete without any id":  {Delete: true},
		"delete with empty form": {Delete: true, BeamID: 0, WarperID: 0, Description: ""},
	} {
		evaluation := evaluateCoachEmptyBeam(t, application, graph, del)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "empty_beam_out.delete" {
			t.Fatalf("%s: status=%s op=%s findings=%+v", name, evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "G-002") || hasCoachRule(evaluation, "B-001") {
			t.Fatalf("%s: delete without target must be one E-002 GUIDE: %+v", name, evaluation.Findings)
		}
		finding := requireCoachEmptyBeamFinding(t, graph, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "NOT_FOUND" || finding.NextAction == nil ||
			finding.NextAction.Tab != "empty-beam-out" || finding.NextAction.Field != "id" {
			t.Fatalf("%s: guidance=%+v", name, finding)
		}
		if states := coachEmptyBeamStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("%s: step states=%s: %+v", name, states, evaluation.Steps)
		}
	}
	requireCoachEmptyBeamRowsUnchanged(t, application, before)

	// A missing id must win over an existing editing_id, just like
	// emptyBeamOutByID() only ever receives the URL id; the row editing_id
	// points at stays untouched.
	rowID := insertCoachEmptyBeamOut(t, application, "N-JOJO-EMPTY-BEAM-MISSING-PREFERRED", "چله‌پیچ جوجو-حذف با شناسهٔ گم‌شده", "1405/10/01", 0)
	before = coachEmptyBeamRowCounts(t, application)
	beforeRow := coachEmptyBeamRowSnapshot(t, application, rowID)
	preferred := evaluateCoachEmptyBeam(t, application, graph, supervisorEmptyBeamDraft{ID: rowID + 900, EditingID: rowID, Delete: true})
	if preferred.GlobalStatus != "GUIDE" || preferred.Operation != "empty_beam_out.delete" {
		t.Fatalf("missing preferred id status=%s op=%s findings=%+v", preferred.GlobalStatus, preferred.Operation, preferred.Findings)
	}
	finding := requireCoachEmptyBeamFinding(t, graph, preferred, "E-002")
	if finding.ReasonCode != "NOT_FOUND" || finding.Numbers["edit_id"] != float64(rowID+900) {
		t.Fatalf("missing preferred id guidance=%+v", finding)
	}
	requireCoachEmptyBeamRowsUnchanged(t, application, before)
	if afterRow := coachEmptyBeamRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("missing preferred id changed the row editing_id points at: before=%q after=%q", beforeRow, afterRow)
	}
}

func TestSupervisorEmptyBeamDeleteWarnsWhenReturnedChelleDependsOnExit(t *testing.T) {
	t.Run("matching returned chelle yields one WARN B-007 and keeps rows", func(t *testing.T) {
		application, _, beamCode, warperName := newCoachEmptyBeamFixture(t)
		graph := coachEmptyBeamGraph(t)
		rowID := insertCoachEmptyBeamOut(t, application, beamCode, warperName, "1405/10/01", 0)
		insertCoachEmptyBeamReturn(t, application, 501, "1405/10/02", "CH-EMPTY-BEAM-DELETE-RETURNED", beamCode, warperName)
		before := coachEmptyBeamRowCounts(t, application)
		beforeRow := coachEmptyBeamRowSnapshot(t, application, rowID)

		evaluation := evaluateCoachEmptyBeam(t, application, graph, supervisorEmptyBeamDraft{ID: rowID, Delete: true})
		if !evaluation.Success || evaluation.GlobalStatus != "WARN" || evaluation.Operation != "empty_beam_out.delete" {
			t.Fatalf("returned empty-beam delete status=%s op=%q findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "G-002") ||
			hasCoachRule(evaluation, "B-001") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("returned empty-beam delete should carry only the B-007 warning: %+v", evaluation.Findings)
		}
		finding := requireCoachEmptyBeamFinding(t, graph, evaluation, "B-007")
		if finding.Decision != "WARN" || finding.ReasonCode != "RETURNED_CHELLE_HISTORY" ||
			finding.NextAction == nil || finding.NextAction.Tab != "empty-beam-out" || finding.NextAction.Field != "id" ||
			finding.Numbers["edit_id"] != float64(rowID) || finding.Numbers["returned_chelles"] != 1 ||
			finding.Numbers["other_open_exits"] != 0 ||
			!strings.Contains(finding.Message, "برگشتی") || !strings.Contains(finding.Message, "سابقه") ||
			!strings.Contains(finding.Message, "حذف") {
			t.Fatalf("returned empty-beam delete warning=%+v", finding)
		}
		if states := coachEmptyBeamStepStates(evaluation); states != "done,done,done,current" {
			t.Fatalf("returned empty-beam delete step states=%s: %+v", states, evaluation.Steps)
		}
		if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "returned_chelles=1") ||
			!strings.Contains(evidence, "pending_open=false") || !strings.Contains(evidence, "other_open_exits=0") ||
			!strings.Contains(evidence, "handler_dependency_guard=none") {
			t.Fatalf("returned empty-beam delete dependency evidence=%q", evidence)
		}
		for _, want := range []string{"حذف", "handler", "emptyBeamOutByID", "برگشتی", "سابقه", "WARN", "B-007", "تأیید", "جوجو"} {
			if !strings.Contains(evaluation.Summary, want) {
				t.Fatalf("returned empty-beam delete summary=%q is missing %q", evaluation.Summary, want)
			}
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("returned empty-beam delete evaluation is not JSON-safe: %v", err)
		}
		requireCoachEmptyBeamRowsUnchanged(t, application, before)
		if afterRow := coachEmptyBeamRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("empty-beam delete evaluator changed the returned target row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("all matching returned chelles are counted", func(t *testing.T) {
		application, _, beamCode, warperName := newCoachEmptyBeamFixture(t)
		graph := coachEmptyBeamGraph(t)
		rowID := insertCoachEmptyBeamOut(t, application, beamCode, warperName, "1405/10/01", 0)
		insertCoachEmptyBeamReturn(t, application, 511, "1405/10/02", "CH-EMPTY-BEAM-DELETE-RETURNED-1", beamCode, warperName)
		insertCoachEmptyBeamReturn(t, application, 512, "1405/10/03", "CH-EMPTY-BEAM-DELETE-RETURNED-2", beamCode, warperName)
		before := coachEmptyBeamRowCounts(t, application)

		evaluation := evaluateCoachEmptyBeam(t, application, graph, supervisorEmptyBeamDraft{EditingID: rowID, Delete: true})
		if evaluation.GlobalStatus != "WARN" || evaluation.Operation != "empty_beam_out.delete" || len(evaluation.Findings) != 1 {
			t.Fatalf("two returned chelles status=%s op=%q findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding := requireCoachEmptyBeamFinding(t, graph, evaluation, "B-007")
		if finding.Decision != "WARN" || finding.ReasonCode != "RETURNED_CHELLE_HISTORY" ||
			finding.Numbers["returned_chelles"] != 2 || !strings.Contains(finding.Message, "2 چله") {
			t.Fatalf("two returned chelles warning=%+v", finding)
		}
		if !strings.Contains(evaluation.Steps[2].Evidence, "returned_chelles=2") ||
			!strings.Contains(evaluation.Steps[2].Evidence, "pending_open=false") {
			t.Fatalf("two returned chelles dependency evidence=%q", evaluation.Steps[2].Evidence)
		}
		if !strings.Contains(evaluation.Summary, "2 چله") || !strings.Contains(evaluation.Summary, "B-007") {
			t.Fatalf("two returned chelles summary=%q", evaluation.Summary)
		}
		requireCoachEmptyBeamRowsUnchanged(t, application, before)
	})

	for _, tc := range []struct {
		name         string
		exitDate     string
		exitChelleID int64
		chelleID     int64
		chelleDate   string
		chelleBeam   string
		chelleWarper string
		wantChelles  int64
	}{
		{name: "chelle at or before chelle_id_at_exit does not count", exitDate: "1405/10/01", exitChelleID: 5000,
			chelleID: 4000, chelleDate: "1405/10/02"},
		{name: "chelle dated before the exit does not count", exitDate: "1405/10/05",
			chelleID: 6000, chelleDate: "1405/10/01"},
		{name: "chelle for another warper does not count", exitDate: "1405/10/01",
			chelleID: 7000, chelleDate: "1405/10/02", chelleWarper: "چله‌پیچ دیگر-حذف خروج نورد خالی"},
		{name: "chelle for another beam does not count", exitDate: "1405/10/01",
			chelleID: 8000, chelleDate: "1405/10/02", chelleBeam: "N-JOJO-EMPTY-BEAM-DELETE-OTHER"},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			application, _, beamCode, warperName := newCoachEmptyBeamFixture(t)
			graph := coachEmptyBeamGraph(t)
			rowID := insertCoachEmptyBeamOut(t, application, beamCode, warperName, tc.exitDate, tc.exitChelleID)
			chelleBeam, chelleWarper := beamCode, warperName
			if tc.chelleBeam != "" {
				chelleBeam = tc.chelleBeam
			}
			if tc.chelleWarper != "" {
				chelleWarper = tc.chelleWarper
			}
			insertCoachEmptyBeamReturn(t, application, tc.chelleID, tc.chelleDate, "CH-EMPTY-BEAM-DELETE-UNMATCHED-"+fmt.Sprintf("%d", tc.chelleID), chelleBeam, chelleWarper)
			before := coachEmptyBeamRowCounts(t, application)
			beforeRow := coachEmptyBeamRowSnapshot(t, application, rowID)

			evaluation := evaluateCoachEmptyBeam(t, application, graph, supervisorEmptyBeamDraft{ID: rowID, Delete: true})
			if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "empty_beam_out.delete" || len(evaluation.Findings) != 0 {
				t.Fatalf("unmatched chelle should leave the delete ALLOW: %+v", evaluation)
			}
			if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "returned_chelles=0") ||
				!strings.Contains(evidence, "pending_open=true") || !strings.Contains(evidence, "handler_dependency_guard=none") {
				t.Fatalf("unmatched chelle dependency evidence=%q", evidence)
			}
			if hasCoachRule(evaluation, "B-007") {
				t.Fatalf("unmatched chelle must not produce the B-007 warning: %+v", evaluation.Findings)
			}
			requireCoachEmptyBeamRowsUnchanged(t, application, before)
			if afterRow := coachEmptyBeamRowSnapshot(t, application, rowID); afterRow != beforeRow {
				t.Fatalf("unmatched chelle delete evaluator changed the target row: before=%q after=%q", beforeRow, afterRow)
			}
		})
	}

	t.Run("another open exit for the same beam is reported but not blocked", func(t *testing.T) {
		application, draft, beamCode, warperName := newCoachEmptyBeamFixture(t)
		graph := coachEmptyBeamGraph(t)
		rowID := insertCoachEmptyBeamOut(t, application, beamCode, warperName, "1405/10/01", 0)
		otherWarper := "چله‌پیچ دیگر-خروج باز هم‌نورد حذف"
		insertCoachLookup(t, application, "chellepich", "id_chellepich", "name_chellepich", otherWarper)
		insertCoachEmptyBeamOut(t, application, beamCode, otherWarper, "1405/10/02", 0)
		before := coachEmptyBeamRowCounts(t, application)
		beforeRow := coachEmptyBeamRowSnapshot(t, application, rowID)

		del := draft
		del.ID = rowID
		del.Delete = true
		evaluation := evaluateCoachEmptyBeam(t, application, graph, del)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "empty_beam_out.delete" || len(evaluation.Findings) != 0 {
			t.Fatalf("open delete with another open exit should be ALLOW: %+v", evaluation)
		}
		if states := coachEmptyBeamStepStates(evaluation); states != "done,done,done,current" {
			t.Fatalf("other open exit delete step states=%s: %+v", states, evaluation.Steps)
		}
		if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "returned_chelles=0") ||
			!strings.Contains(evidence, "pending_open=true") || !strings.Contains(evidence, "other_open_exits=1") ||
			!strings.Contains(evidence, "handler_dependency_guard=none") {
			t.Fatalf("other open exit delete dependency evidence=%q", evidence)
		}
		for _, want := range []string{"1 خروج باز دیگر", "همین نورد"} {
			if !strings.Contains(evaluation.Summary, want) {
				t.Fatalf("other open exit delete summary=%q is missing %q", evaluation.Summary, want)
			}
		}
		if hasCoachRule(evaluation, "B-001") || hasCoachRule(evaluation, "B-007") {
			t.Fatalf("delete must not reuse the create duplicate-open guard as a block: %+v", evaluation.Findings)
		}
		requireCoachEmptyBeamRowsUnchanged(t, application, before)
		if afterRow := coachEmptyBeamRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("other open exit delete evaluator changed the target row: before=%q after=%q", beforeRow, afterRow)
		}
	})
}

func TestSupervisorEmptyBeamDeleteReportsUnknownWhenFactsUnavailable(t *testing.T) {
	t.Run("closed database", func(t *testing.T) {
		application, _, beamCode, warperName := newCoachEmptyBeamFixture(t)
		graph := coachEmptyBeamGraph(t)
		rowID := insertCoachEmptyBeamOut(t, application, beamCode, warperName, "1405/10/01", 0)
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachEmptyBeam(t, application, graph, supervisorEmptyBeamDraft{ID: rowID, Delete: true})
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success || evaluation.Operation != "empty_beam_out.delete" {
			t.Fatalf("closed database delete status=%s op=%q findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding := requireCoachEmptyBeamFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("closed database delete guidance=%+v", finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "B-007") {
			t.Fatalf("closed database delete must be UNKNOWN G-002 only: %+v", evaluation.Findings)
		}
		if states := coachEmptyBeamStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("closed database delete step states=%s: %+v", states, evaluation.Steps)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" {
				t.Fatalf("closed database delete marked an unverified step done: %+v", evaluation.Steps)
			}
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("closed database delete evaluation is not JSON-safe: %v", err)
		}
	})

	t.Run("missing empty_beam_out table", func(t *testing.T) {
		application, _, beamCode, warperName := newCoachEmptyBeamFixture(t)
		graph := coachEmptyBeamGraph(t)
		rowID := insertCoachEmptyBeamOut(t, application, beamCode, warperName, "1405/10/01", 0)
		before := coachEmptyBeamRowCounts(t, application)
		if _, err := application.exec(`DROP TABLE empty_beam_out`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachEmptyBeam(t, application, graph, supervisorEmptyBeamDraft{ID: rowID, Delete: true})
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success || evaluation.Operation != "empty_beam_out.delete" {
			t.Fatalf("missing empty_beam_out delete status=%s op=%q findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding := requireCoachEmptyBeamFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" ||
			len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "B-007") {
			t.Fatalf("missing empty_beam_out delete guidance=%+v findings=%+v", finding, evaluation.Findings)
		}
		if states := coachEmptyBeamStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("missing empty_beam_out delete step states=%s: %+v", states, evaluation.Steps)
		}
		tables := []string{"empty_beam_out", "chelle", "kod_navard", "chellepich"}
		for i, table := range tables {
			if table == "empty_beam_out" {
				continue
			}
			if after := rowCount(t, application, table); after != before[i] {
				t.Fatalf("missing empty_beam_out delete wrote %s rows: before=%d after=%d", table, before[i], after)
			}
		}
	})

	t.Run("missing chelle table", func(t *testing.T) {
		application, _, beamCode, warperName := newCoachEmptyBeamFixture(t)
		graph := coachEmptyBeamGraph(t)
		rowID := insertCoachEmptyBeamOut(t, application, beamCode, warperName, "1405/10/01", 0)
		before := coachEmptyBeamRowCounts(t, application)
		beforeRow := coachEmptyBeamRowSnapshot(t, application, rowID)
		if _, err := application.exec(`DROP TABLE chelle`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachEmptyBeam(t, application, graph, supervisorEmptyBeamDraft{ID: rowID, Delete: true})
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success || evaluation.Operation != "empty_beam_out.delete" {
			t.Fatalf("missing chelle delete status=%s op=%q findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding := requireCoachEmptyBeamFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" ||
			len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "B-007") {
			t.Fatalf("missing chelle delete guidance=%+v findings=%+v", finding, evaluation.Findings)
		}
		if states := coachEmptyBeamStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("missing chelle delete step states=%s: %+v", states, evaluation.Steps)
		}
		tables := []string{"empty_beam_out", "chelle", "kod_navard", "chellepich"}
		for i, table := range tables {
			if table == "chelle" {
				continue
			}
			if after := rowCount(t, application, table); after != before[i] {
				t.Fatalf("missing chelle delete wrote %s rows: before=%d after=%d", table, before[i], after)
			}
		}
		if afterRow := coachEmptyBeamRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("missing chelle delete changed the target row: before=%q after=%q", beforeRow, afterRow)
		}
	})
}

func TestSupervisorEmptyBeamDeleteFlagKeepsCreateAndUpdatePaths(t *testing.T) {
	var decoded supervisorEmptyBeamDraft
	if err := json.Unmarshal([]byte(`{"id":5,"editing_id":6,"delete":true}`), &decoded); err != nil {
		t.Fatal(err)
	}
	if !decoded.Delete || decoded.ID != 5 || decoded.EditingID != 6 {
		t.Fatalf("empty-beam delete JSON flag did not decode: %+v", decoded)
	}

	application, draft, beamCode, warperName := newCoachEmptyBeamFixture(t)
	graph := coachEmptyBeamGraph(t)
	created := evaluateCoachEmptyBeam(t, application, graph, draft)
	if created.Operation != "empty_beam_out.create" || created.GlobalStatus != "ALLOW" || len(created.Findings) != 0 {
		t.Fatalf("create path changed: %+v", created)
	}

	rowID := insertCoachEmptyBeamOut(t, application, beamCode, warperName, "1405/10/01", 0)
	before := coachEmptyBeamRowCounts(t, application)
	beforeRow := coachEmptyBeamRowSnapshot(t, application, rowID)
	edit := draft
	edit.ID = rowID
	updated := evaluateCoachEmptyBeam(t, application, graph, edit)
	if updated.Operation != "empty_beam_out.update" || updated.GlobalStatus != "ALLOW" || len(updated.Findings) != 0 {
		t.Fatalf("update path changed: %+v", updated)
	}
	guided := evaluateCoachEmptyBeam(t, application, graph, supervisorEmptyBeamDraft{ID: rowID})
	if guided.Operation != "empty_beam_out.update" || guided.GlobalStatus != "GUIDE" {
		t.Fatalf("delete=false update validation changed: %+v", guided)
	}
	if finding := requireCoachEmptyBeamFinding(t, graph, guided, "E-002"); finding.ReasonCode != "DRAFT_INCOMPLETE" {
		t.Fatalf("delete=false update should still report missing fields: %+v", guided.Findings)
	}
	requireCoachEmptyBeamRowsUnchanged(t, application, before)
	if afterRow := coachEmptyBeamRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("create/update checks changed the row: before=%q after=%q", beforeRow, afterRow)
	}
}
