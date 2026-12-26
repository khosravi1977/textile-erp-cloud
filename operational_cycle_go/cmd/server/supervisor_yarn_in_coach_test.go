package main

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"textile-operational-cycle/internal/supervisorgraph"
)

func newCoachYarnInFixture(t *testing.T) (*app, supervisorYarnInDraft, string, string) {
	t.Helper()
	application, _, _ := newSupervisorSalonTestApp(t)
	owner := "مشتری ورود نخ جوجو"
	yarn := "نخ ورود نخ جوجو"
	moshID := insertCoachLookup(t, application, "mosh_name", "id_mosh_name", "name_mosh", owner)
	nakhID := insertCoachLookup(t, application, "nakh_name", "id_nakh_name", "name_nakh_name", yarn)
	draft := supervisorYarnInDraft{
		Hambaft: "هم‌بافت ورود نخ جوجو", Weight: 12.5, MoshID: moshID, NakhID: nakhID,
	}
	return application, draft, owner, yarn
}

func coachYarnInGraph(t *testing.T) *supervisorgraph.Graph {
	t.Helper()
	graph, err := supervisorgraph.Load()
	if err != nil {
		t.Fatal(err)
	}
	return graph
}

func evaluateCoachYarnIn(t *testing.T, application *app, graph *supervisorgraph.Graph, draft supervisorYarnInDraft) supervisorEvaluation {
	t.Helper()
	return application.evaluateSupervisorYarnIn(graph, draft)
}

func coachYarnInRowCounts(t *testing.T, application *app) []int {
	t.Helper()
	tables := []string{"nakh_vor", "nakh_khor", "nakh_salon", "mosh_name", "nakh_name"}
	counts := make([]int, len(tables))
	for i, table := range tables {
		counts[i] = rowCount(t, application, table)
	}
	return counts
}

func requireCoachYarnInRowsUnchanged(t *testing.T, application *app, before []int) {
	t.Helper()
	after := coachYarnInRowCounts(t, application)
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("yarn-in evaluator wrote rows: before=%v after=%v", before, after)
		}
	}
}

func coachYarnInStepStates(evaluation supervisorEvaluation) string {
	states := make([]string, 0, len(evaluation.Steps))
	for _, step := range evaluation.Steps {
		states = append(states, step.State)
	}
	return strings.Join(states, ",")
}

func requireCoachYarnInFinding(t *testing.T, graph *supervisorgraph.Graph, evaluation supervisorEvaluation, ruleID string) supervisorSalonNumber {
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

func TestSupervisorYarnInReadyDraftAllowsWithoutWriting(t *testing.T) {
	application, draft, owner, yarn := newCoachYarnInFixture(t)
	graph := coachYarnInGraph(t)

	// nakhVor trims, converts Persian digits and then checks non-empty, so the
	// same normalised hambaft has to be used for the balance lookup.
	draft.Hambaft = " هم‌بافت ورود ۱۲ "
	ham := "هم‌بافت ورود 12"
	if _, err := application.exec(`INSERT INTO nakh_vor
		(tarikh_nakh_vor,hambaft_nakh_vor,w_vor_nakh_vor,moshname_nakh_vor,nakh_name_nakh_vor)
		VALUES ('1405/10/01',?,100,?,?)`, ham, owner, yarn); err != nil {
		t.Fatal(err)
	}
	before := coachYarnInRowCounts(t, application)

	evaluation := evaluateCoachYarnIn(t, application, graph, draft)
	if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("ready yarn-in draft should be ALLOW without findings: %+v", evaluation)
	}
	if evaluation.Operation != "yarn_in.create" || evaluation.Surface != "nakh-vor" ||
		evaluation.EvaluatorID != "evaluator:coach-yarn-in" || evaluation.WorkflowID != "W-A01" ||
		evaluation.GraphVersion != graph.GraphVersion || evaluation.RuleSetVersion != "jojo-coach-0.1.0" ||
		evaluation.Mode != "coach-readonly" {
		t.Fatalf("yarn-in coach metadata is not graph-grounded: %+v", evaluation)
	}
	graphSteps := graph.StepsForWorkflow("W-A01")
	if len(evaluation.Steps) != 4 || len(graphSteps) != 4 {
		t.Fatalf("yarn-in steps=%+v want the four graph steps=%+v", evaluation.Steps, graphSteps)
	}
	for i, step := range graphSteps {
		if evaluation.Steps[i].Key != step.Key || evaluation.Steps[i].Label != step.Label {
			t.Fatalf("step %d=%+v does not match graph step %+v", i, evaluation.Steps[i], step)
		}
	}
	if states := coachYarnInStepStates(evaluation); states != "done,done,done,current" {
		t.Fatalf("ready yarn-in step states=%s, want done,done,done,current: %+v", states, evaluation.Steps)
	}
	for i := 0; i < 3; i++ {
		if evaluation.Steps[i].State != "done" || evaluation.Steps[i].Evidence == "" {
			t.Fatalf("yarn-in step %s should be done with evidence: %+v", evaluation.Steps[i].Key, evaluation.Steps[i])
		}
	}
	if !strings.Contains(evaluation.Steps[0].Evidence, "weight=12.500") {
		t.Fatalf("draft_fields evidence should include the normalised weight: %q", evaluation.Steps[0].Evidence)
	}
	if !strings.Contains(evaluation.Steps[2].Evidence, "stock_before=100.000") ||
		!strings.Contains(evaluation.Steps[2].Evidence, "stock_after=112.500") {
		t.Fatalf("stock_effect evidence should show before/after numbers: %q", evaluation.Steps[2].Evidence)
	}

	requireCoachYarnInRowsUnchanged(t, application, before)
	var count int
	var total float64
	if err := application.queryRow(`SELECT COUNT(*), COALESCE(SUM(w_vor_nakh_vor),0) FROM nakh_vor`).Scan(&count, &total); err != nil {
		t.Fatal(err)
	}
	if count != 1 || total != 100 {
		t.Fatalf("ready evaluator changed nakh_vor: count=%d total=%v, want the single seeded row of 100", count, total)
	}
}

func TestSupervisorYarnInStockEffectMatchesWarehouseBalance(t *testing.T) {
	application, draft, owner, yarn := newCoachYarnInFixture(t)
	graph := coachYarnInGraph(t)
	ham := draft.Hambaft

	if _, err := application.exec(`INSERT INTO nakh_vor
		(tarikh_nakh_vor,hambaft_nakh_vor,w_vor_nakh_vor,moshname_nakh_vor,nakh_name_nakh_vor)
		VALUES ('1405/10/01',?,100,?,?)`, ham, owner, yarn); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO nakh_khor
		(tarikh_nakh_khor,hambaft_nakh_khor,w_vor_nakh_khor,moshname_nakh_khor,nakh_name_nakh_khor,owner_mosh_nakh_khor,destination_type_nakh_khor)
		VALUES ('1405/10/02',?,-30,'مقصد خروج نخ',?,?,'warper')`, ham, yarn, owner); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO nakh_salon
		(tarikh_nakh_salon,ham_nakh_salon,w_nakh_salon,mosh_name_nakh_salon,nakh_name_nakh_salon)
		VALUES ('1405/10/03',?,20,?,?)`, ham, owner, yarn); err != nil {
		t.Fatal(err)
	}
	before := coachYarnInRowCounts(t, application)
	helperBalance := application.warehouseYarnBalance(owner, ham, yarn, 0, 0)
	if helperBalance != 50 {
		t.Fatalf("fixture helper balance=%v want 50", helperBalance)
	}

	evaluation := evaluateCoachYarnIn(t, application, graph, draft)
	if evaluation.GlobalStatus != "ALLOW" {
		t.Fatalf("stock effect draft status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	evidence := evaluation.Steps[2].Evidence
	for _, want := range []string{
		"stock_before=50.000", "stock_after=62.500", "inbound=100.000",
		"outbound=30.000", "salon_net=20.000",
	} {
		if !strings.Contains(evidence, want) {
			t.Fatalf("stock_effect evidence=%q does not contain %q", evidence, want)
		}
	}
	requireCoachYarnInRowsUnchanged(t, application, before)
}

func TestSupervisorYarnInGuidesMissingAndInvalidFields(t *testing.T) {
	application, draft, _, _ := newCoachYarnInFixture(t)
	graph := coachYarnInGraph(t)
	before := coachYarnInRowCounts(t, application)

	evaluation := evaluateCoachYarnIn(t, application, graph, supervisorYarnInDraft{})
	if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
		t.Fatalf("empty draft status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding := requireCoachYarnInFinding(t, graph, evaluation, "A-001")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "DRAFT_INCOMPLETE" ||
		finding.NextAction == nil || finding.NextAction.Tab != "nakh-vor" || finding.NextAction.Field != "form" {
		t.Fatalf("missing fields guidance=%+v", finding)
	}
	for _, want := range []string{"هم‌بافت", "وزن", "مشتری", "نوع نخ"} {
		if !strings.Contains(finding.Message, want) {
			t.Fatalf("missing fields message=%q does not mention %q", finding.Message, want)
		}
	}
	if states := coachYarnInStepStates(evaluation); states != "current,remaining,remaining,remaining" {
		t.Fatalf("empty draft step states=%s: %+v", states, evaluation.Steps)
	}

	missingHambaft := draft
	missingHambaft.Hambaft = "   "
	evaluation = evaluateCoachYarnIn(t, application, graph, missingHambaft)
	finding = requireCoachYarnInFinding(t, graph, evaluation, "A-001")
	if finding.ReasonCode != "DRAFT_INCOMPLETE" || !strings.Contains(finding.Message, "هم‌بافت") {
		t.Fatalf("missing hambaft guidance=%+v", finding)
	}
	if states := coachYarnInStepStates(evaluation); states != "current,remaining,remaining,remaining" {
		t.Fatalf("missing hambaft step states=%s", states)
	}

	missingWeight := draft
	missingWeight.Weight = 0
	evaluation = evaluateCoachYarnIn(t, application, graph, missingWeight)
	finding = requireCoachYarnInFinding(t, graph, evaluation, "A-001")
	if finding.ReasonCode != "DRAFT_INCOMPLETE" || !strings.Contains(finding.Message, "وزن") {
		t.Fatalf("missing weight guidance=%+v", finding)
	}

	missingOwner := draft
	missingOwner.MoshID = 0
	evaluation = evaluateCoachYarnIn(t, application, graph, missingOwner)
	finding = requireCoachYarnInFinding(t, graph, evaluation, "A-001")
	if finding.ReasonCode != "DRAFT_INCOMPLETE" || !strings.Contains(finding.Message, "مشتری") {
		t.Fatalf("missing owner guidance=%+v", finding)
	}

	missingYarn := draft
	missingYarn.NakhID = 0
	evaluation = evaluateCoachYarnIn(t, application, graph, missingYarn)
	finding = requireCoachYarnInFinding(t, graph, evaluation, "A-001")
	if finding.ReasonCode != "DRAFT_INCOMPLETE" || !strings.Contains(finding.Message, "نوع نخ") {
		t.Fatalf("missing yarn guidance=%+v", finding)
	}

	for _, tc := range []struct {
		name   string
		weight float64
	}{
		{name: "negative", weight: -5},
		{name: "nan", weight: math.NaN()},
		{name: "positive infinity", weight: math.Inf(1)},
		{name: "negative infinity", weight: math.Inf(-1)},
	} {
		invalid := draft
		invalid.Weight = tc.weight
		evaluation = evaluateCoachYarnIn(t, application, graph, invalid)
		if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
			t.Fatalf("%s weight status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		finding = requireCoachYarnInFinding(t, graph, evaluation, "A-001")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "INVALID_WEIGHT" ||
			finding.NextAction == nil || finding.NextAction.Field != "weight" {
			t.Fatalf("%s weight guidance=%+v", tc.name, finding)
		}
		if states := coachYarnInStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("%s weight step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" {
				t.Fatalf("%s weight marked a step done: %+v", tc.name, evaluation.Steps)
			}
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("%s weight evaluation is not JSON-safe: %v", tc.name, err)
		}
	}

	requireCoachYarnInRowsUnchanged(t, application, before)
}

func TestSupervisorYarnInGuidesInvalidOwnerAndYarnIDs(t *testing.T) {
	application, draft, _, _ := newCoachYarnInFixture(t)
	graph := coachYarnInGraph(t)
	before := coachYarnInRowCounts(t, application)

	missingOwner := draft
	missingOwner.MoshID = 999999
	evaluation := evaluateCoachYarnIn(t, application, graph, missingOwner)
	if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
		t.Fatalf("invalid owner status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding := requireCoachYarnInFinding(t, graph, evaluation, "A-001")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "INVALID_OWNER" ||
		finding.NextAction == nil || finding.NextAction.Field != "mosh_id" ||
		!strings.Contains(finding.Message, "مشتری") || !strings.Contains(finding.Message, "999999") ||
		finding.Numbers["mosh_id"] != 999999 || finding.Numbers["nakh_id"] != float64(draft.NakhID) {
		t.Fatalf("invalid owner guidance=%+v", finding)
	}
	if states := coachYarnInStepStates(evaluation); states != "done,current,remaining,remaining" {
		t.Fatalf("invalid owner step states=%s: %+v", states, evaluation.Steps)
	}

	missingYarn := draft
	missingYarn.NakhID = 888888
	evaluation = evaluateCoachYarnIn(t, application, graph, missingYarn)
	finding = requireCoachYarnInFinding(t, graph, evaluation, "A-001")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "INVALID_YARN" ||
		finding.NextAction == nil || finding.NextAction.Field != "nakh_id" ||
		!strings.Contains(finding.Message, "نوع نخ") || !strings.Contains(finding.Message, "888888") {
		t.Fatalf("invalid yarn guidance=%+v", finding)
	}
	if states := coachYarnInStepStates(evaluation); states != "done,current,remaining,remaining" {
		t.Fatalf("invalid yarn step states=%s: %+v", states, evaluation.Steps)
	}

	missingBoth := draft
	missingBoth.MoshID, missingBoth.NakhID = 999999, 888888
	evaluation = evaluateCoachYarnIn(t, application, graph, missingBoth)
	finding = requireCoachYarnInFinding(t, graph, evaluation, "A-001")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "INVALID_OWNER_OR_YARN" ||
		!strings.Contains(finding.Message, "999999") || !strings.Contains(finding.Message, "888888") ||
		finding.NextAction == nil || finding.NextAction.Field != "owner_yarn" {
		t.Fatalf("invalid owner/yarn guidance=%+v", finding)
	}
	if states := coachYarnInStepStates(evaluation); states != "done,current,remaining,remaining" {
		t.Fatalf("invalid owner/yarn step states=%s: %+v", states, evaluation.Steps)
	}

	requireCoachYarnInRowsUnchanged(t, application, before)
}

func TestSupervisorYarnInTreatsEditingAsUnknown(t *testing.T) {
	application, draft, _, _ := newCoachYarnInFixture(t)
	graph := coachYarnInGraph(t)
	before := coachYarnInRowCounts(t, application)

	for name, mutate := range map[string]func(*supervisorYarnInDraft){
		"id":         func(d *supervisorYarnInDraft) { d.ID = 42 },
		"editing_id": func(d *supervisorYarnInDraft) { d.EditingID = 43 },
	} {
		editing := draft
		mutate(&editing)
		evaluation := evaluateCoachYarnIn(t, application, graph, editing)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("%s: edit draft status=%s findings=%+v", name, evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachYarnInFinding(t, graph, evaluation, "PILOT-EDIT-001")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "EDIT_NOT_SUPPORTED" {
			t.Fatalf("%s: edit guidance=%+v", name, finding)
		}
		if !strings.Contains(finding.Message, "ویرایش") || !strings.Contains(finding.Message, "ورود نخ جدید") {
			t.Fatalf("%s: edit message should explain this is only for a new yarn-in: %q", name, finding.Message)
		}
		if hasCoachRule(evaluation, "A-001") {
			t.Fatalf("%s: edit must not fall through to new-record field guidance: %+v", name, evaluation.Findings)
		}
		if states := coachYarnInStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("%s: edit step states=%s: %+v", name, states, evaluation.Steps)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" {
				t.Fatalf("%s: edit marked a step done: %+v", name, evaluation.Steps)
			}
		}
	}

	// Editing takes precedence even when the rest of the draft would also be
	// incomplete: nothing about the existing row can be verified read-only.
	emptyEdit := supervisorYarnInDraft{EditingID: 7}
	evaluation := evaluateCoachYarnIn(t, application, graph, emptyEdit)
	if evaluation.GlobalStatus != "UNKNOWN" || !hasCoachRule(evaluation, "PILOT-EDIT-001") ||
		hasCoachRule(evaluation, "A-001") {
		t.Fatalf("empty editing draft should be UNKNOWN PILOT-EDIT-001 only: %+v", evaluation)
	}

	requireCoachYarnInRowsUnchanged(t, application, before)
}

func TestSupervisorYarnInReportsUnknownWhenFactsUnavailable(t *testing.T) {
	t.Run("closed database", func(t *testing.T) {
		application, draft, _, _ := newCoachYarnInFixture(t)
		graph := coachYarnInGraph(t)
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachYarnIn(t, application, graph, draft)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("closed database status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachYarnInFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("closed database guidance=%+v", finding)
		}
		if states := coachYarnInStepStates(evaluation); states != "done,current,remaining,remaining" {
			t.Fatalf("closed database step states=%s: %+v", states, evaluation.Steps)
		}
	})

	for _, table := range []string{"mosh_name", "nakh_name"} {
		t.Run("missing "+table, func(t *testing.T) {
			application, draft, _, _ := newCoachYarnInFixture(t)
			graph := coachYarnInGraph(t)
			if _, err := application.exec(`DROP TABLE ` + table); err != nil {
				t.Fatal(err)
			}
			evaluation := evaluateCoachYarnIn(t, application, graph, draft)
			if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
				t.Fatalf("missing %s status=%s findings=%+v", table, evaluation.GlobalStatus, evaluation.Findings)
			}
			finding := requireCoachYarnInFinding(t, graph, evaluation, "G-002")
			if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
				t.Fatalf("missing %s guidance=%+v", table, finding)
			}
			if states := coachYarnInStepStates(evaluation); states != "done,current,remaining,remaining" {
				t.Fatalf("missing %s step states=%s: %+v", table, states, evaluation.Steps)
			}
		})
	}

	for _, table := range []string{"nakh_vor", "nakh_khor", "nakh_salon"} {
		t.Run("missing "+table, func(t *testing.T) {
			application, draft, _, _ := newCoachYarnInFixture(t)
			graph := coachYarnInGraph(t)
			if _, err := application.exec(`DROP TABLE ` + table); err != nil {
				t.Fatal(err)
			}
			evaluation := evaluateCoachYarnIn(t, application, graph, draft)
			if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
				t.Fatalf("missing %s status=%s findings=%+v", table, evaluation.GlobalStatus, evaluation.Findings)
			}
			finding := requireCoachYarnInFinding(t, graph, evaluation, "G-002")
			if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
				t.Fatalf("missing %s guidance=%+v", table, finding)
			}
			if states := coachYarnInStepStates(evaluation); states != "done,done,current,remaining" {
				t.Fatalf("missing %s step states=%s: %+v", table, states, evaluation.Steps)
			}
		})
	}
}
