package main

import (
	"encoding/json"
	"fmt"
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

// insertCoachYarnInRow seeds one existing nakh_vor row so edit-draft tests
// have a real target for the UPDATE branch of nakhVor(). This is test fixture
// setup only; the evaluator itself only reads.
func insertCoachYarnInRow(t *testing.T, application *app, owner, yarn, hambaft string, weight float64) int64 {
	t.Helper()
	result, err := application.exec(`INSERT INTO nakh_vor
		(tarikh_nakh_vor,hambaft_nakh_vor,w_vor_nakh_vor,moshname_nakh_vor,nakh_name_nakh_vor)
		VALUES ('1405/10/01',?,?,?,?)`, hambaft, weight, owner, yarn)
	if err != nil {
		t.Fatal(err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// coachYarnInRowSnapshot returns every column nakhVor() writes for one row so
// edit tests can prove the evaluator left the target untouched.
func coachYarnInRowSnapshot(t *testing.T, application *app, id int64) string {
	t.Helper()
	var tarikh, hambaft, mosh, nakh string
	var weight float64
	err := application.queryRow(`SELECT COALESCE(tarikh_nakh_vor,''), COALESCE(hambaft_nakh_vor,''), COALESCE(w_vor_nakh_vor,0),
		COALESCE(moshname_nakh_vor,''), COALESCE(nakh_name_nakh_vor,'') FROM nakh_vor WHERE id_nakh_vor=?`, id).
		Scan(&tarikh, &hambaft, &weight, &mosh, &nakh)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%s|%s|%.3f|%s|%s", tarikh, hambaft, weight, mosh, nakh)
}

func TestSupervisorYarnInEditAllowsExistingRowWithoutWriting(t *testing.T) {
	application, draft, owner, yarn := newCoachYarnInFixture(t)
	graph := coachYarnInGraph(t)
	rowID := insertCoachYarnInRow(t, application, owner, yarn, draft.Hambaft, 100)
	before := coachYarnInRowCounts(t, application)
	beforeRow := coachYarnInRowSnapshot(t, application, rowID)

	for _, tc := range []struct {
		name   string
		mutate func(*supervisorYarnInDraft)
	}{
		{name: "id (direct evaluate draft shape)", mutate: func(d *supervisorYarnInDraft) { d.ID = rowID }},
		{name: "editing_id (form bridge fallback)", mutate: func(d *supervisorYarnInDraft) { d.EditingID = rowID }},
		{name: "id wins over a different editing_id like the handler", mutate: func(d *supervisorYarnInDraft) { d.ID, d.EditingID = rowID, rowID+500 }},
	} {
		edit := draft
		tc.mutate(&edit)
		evaluation := evaluateCoachYarnIn(t, application, graph, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("%s: existing yarn-in edit should be ALLOW without findings: %+v", tc.name, evaluation)
		}
		if evaluation.Operation != "yarn_in.update" || evaluation.Surface != "nakh-vor" ||
			evaluation.EvaluatorID != "evaluator:coach-yarn-in" || evaluation.WorkflowID != "W-A01" ||
			evaluation.GraphVersion != graph.GraphVersion || evaluation.RuleSetVersion != "jojo-coach-0.1.0" ||
			evaluation.Mode != "coach-readonly" {
			t.Fatalf("%s: yarn-in edit metadata is not graph-grounded: %+v", tc.name, evaluation)
		}
		if states := coachYarnInStepStates(evaluation); states != "done,done,done,current" {
			t.Fatalf("%s: edit step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, fmt.Sprintf("edit_id=%d", rowID)) ||
			!strings.Contains(evidence, "exists=true") || !strings.Contains(evidence, "weight=12.500") ||
			!strings.Contains(evidence, "old_weight=100.000") {
			t.Fatalf("%s: draft_fields evidence should carry the verified edit target and old weight: %q", tc.name, evidence)
		}
		if evidence := evaluation.Steps[1].Evidence; !strings.Contains(evidence, "same_key=true") {
			t.Fatalf("%s: owner_yarn evidence should say the bucket is unchanged: %q", tc.name, evidence)
		}
		// The seeded balance is 100. The guard removes the edited row's old
		// weight (100) and adds the new weight (12.5) because the key is the same.
		if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "stock_before=100.000") ||
			!strings.Contains(evidence, "stock_after=12.500") || !strings.Contains(evidence, "delta=-87.500") {
			t.Fatalf("%s: stock_effect evidence should show the edit balance: %q", tc.name, evidence)
		}
		for _, rule := range []string{"E-002", "G-002", "A-001", "A-003"} {
			if hasCoachRule(evaluation, rule) {
				t.Fatalf("%s: valid edit must not carry %s: %+v", tc.name, rule, evaluation.Findings)
			}
		}
	}

	requireCoachYarnInRowsUnchanged(t, application, before)
	if afterRow := coachYarnInRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("yarn-in evaluator changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
}

func TestSupervisorYarnInEditGuidesMissingRecord(t *testing.T) {
	application, draft, _, _ := newCoachYarnInFixture(t)
	graph := coachYarnInGraph(t)
	before := coachYarnInRowCounts(t, application)

	for _, tc := range []struct {
		name   string
		wantID int64
		mutate func(*supervisorYarnInDraft)
	}{
		{name: "editing_id", wantID: 4242, mutate: func(d *supervisorYarnInDraft) { d.EditingID = 4242 }},
		{name: "id", wantID: 4243, mutate: func(d *supervisorYarnInDraft) { d.ID = 4243 }},
		{name: "both", wantID: 4244, mutate: func(d *supervisorYarnInDraft) { d.ID, d.EditingID = 4244, 4244 }},
		{name: "id wins over a different editing_id", wantID: 4245, mutate: func(d *supervisorYarnInDraft) { d.ID, d.EditingID = 4245, 4246 }},
	} {
		edit := draft
		tc.mutate(&edit)
		evaluation := evaluateCoachYarnIn(t, application, graph, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" {
			t.Fatalf("%s: missing edit target status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		if evaluation.Operation != "yarn_in.update" {
			t.Fatalf("%s: missing edit target operation=%q", tc.name, evaluation.Operation)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("%s: missing edit target should only guide the missing row: %+v", tc.name, evaluation.Findings)
		}
		finding := requireCoachYarnInFinding(t, graph, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "NOT_FOUND" || finding.NextAction == nil ||
			finding.NextAction.Tab != "nakh-vor" || finding.NextAction.Field != "id" ||
			finding.Numbers["edit_id"] != float64(tc.wantID) ||
			!strings.Contains(finding.Message, fmt.Sprintf("%d", tc.wantID)) ||
			!strings.Contains(finding.Message, "پیدا نشد") {
			t.Fatalf("%s: missing edit target guidance=%+v", tc.name, finding)
		}
		if states := coachYarnInStepStates(evaluation); states != "current,remaining,remaining,remaining" {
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
	emptyEdit := supervisorYarnInDraft{EditingID: 7}
	evaluation := evaluateCoachYarnIn(t, application, graph, emptyEdit)
	if evaluation.GlobalStatus != "GUIDE" || hasCoachRule(evaluation, "PILOT-EDIT-001") ||
		hasCoachRule(evaluation, "A-001") {
		t.Fatalf("empty editing draft should guide the missing row, not PILOT-EDIT-001: %+v", evaluation)
	}
	finding := requireCoachYarnInFinding(t, graph, evaluation, "E-002")
	if finding.ReasonCode != "NOT_FOUND" {
		t.Fatalf("empty editing draft guidance=%+v", finding)
	}

	requireCoachYarnInRowsUnchanged(t, application, before)
}

func TestSupervisorYarnInEditUsesCreateFieldRules(t *testing.T) {
	application, draft, owner, yarn := newCoachYarnInFixture(t)
	graph := coachYarnInGraph(t)
	rowID := insertCoachYarnInRow(t, application, owner, yarn, draft.Hambaft, 100)
	before := coachYarnInRowCounts(t, application)
	beforeRow := coachYarnInRowSnapshot(t, application, rowID)

	for _, tc := range []struct {
		name       string
		reason     string
		field      string
		wantStates string
		mutate     func(*supervisorYarnInDraft)
	}{
		{name: "missing hambaft", reason: "DRAFT_INCOMPLETE", field: "form", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorYarnInDraft) { d.Hambaft = "   " }},
		{name: "missing weight", reason: "DRAFT_INCOMPLETE", field: "form", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorYarnInDraft) { d.Weight = 0 }},
		{name: "negative weight", reason: "INVALID_WEIGHT", field: "weight", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorYarnInDraft) { d.Weight = -5 }},
		{name: "nan weight", reason: "INVALID_WEIGHT", field: "weight", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorYarnInDraft) { d.Weight = math.NaN() }},
		{name: "infinite weight", reason: "INVALID_WEIGHT", field: "weight", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorYarnInDraft) { d.Weight = math.Inf(1) }},
		{name: "missing owner", reason: "DRAFT_INCOMPLETE", field: "form", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorYarnInDraft) { d.MoshID = 0 }},
		{name: "missing yarn", reason: "DRAFT_INCOMPLETE", field: "form", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorYarnInDraft) { d.NakhID = 0 }},
		{name: "unknown owner", reason: "INVALID_OWNER", field: "mosh_id", wantStates: "done,current,remaining,remaining",
			mutate: func(d *supervisorYarnInDraft) { d.MoshID = 999999 }},
		{name: "unknown yarn", reason: "INVALID_YARN", field: "nakh_id", wantStates: "done,current,remaining,remaining",
			mutate: func(d *supervisorYarnInDraft) { d.NakhID = 888888 }},
	} {
		edit := draft
		edit.EditingID = rowID
		tc.mutate(&edit)
		evaluation := evaluateCoachYarnIn(t, application, graph, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" {
			t.Fatalf("%s: invalid edit field status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		if evaluation.Operation != "yarn_in.update" {
			t.Fatalf("%s: invalid edit field operation=%q", tc.name, evaluation.Operation)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("%s: invalid edit field should be plain A-001 guidance: %+v", tc.name, evaluation.Findings)
		}
		finding := requireCoachYarnInFinding(t, graph, evaluation, "A-001")
		if finding.Decision != "GUIDE" || finding.ReasonCode != tc.reason ||
			finding.NextAction == nil || finding.NextAction.Tab != "nakh-vor" || finding.NextAction.Field != tc.field {
			t.Fatalf("%s: invalid edit field guidance=%+v", tc.name, finding)
		}
		if states := coachYarnInStepStates(evaluation); states != tc.wantStates {
			t.Fatalf("%s: invalid edit field step states=%s want=%s: %+v", tc.name, states, tc.wantStates, evaluation.Steps)
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("%s: invalid edit evaluation is not JSON-safe: %v", tc.name, err)
		}
	}

	requireCoachYarnInRowsUnchanged(t, application, before)
	if afterRow := coachYarnInRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("invalid yarn-in edit evaluation changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
}

func TestSupervisorYarnInEditMirrorsBalanceGuard(t *testing.T) {
	t.Run("same bucket reduction consumed by outbound and salon", func(t *testing.T) {
		application, draft, owner, yarn := newCoachYarnInFixture(t)
		graph := coachYarnInGraph(t)
		rowID := insertCoachYarnInRow(t, application, owner, yarn, draft.Hambaft, 100)
		if _, err := application.exec(`INSERT INTO nakh_khor
			(tarikh_nakh_khor,hambaft_nakh_khor,w_vor_nakh_khor,moshname_nakh_khor,nakh_name_nakh_khor,owner_mosh_nakh_khor,destination_type_nakh_khor)
			VALUES ('1405/10/02',?,-30,'مقصد خروج نخ',?,?,'warper')`, draft.Hambaft, yarn, owner); err != nil {
			t.Fatal(err)
		}
		if _, err := application.exec(`INSERT INTO nakh_salon
			(tarikh_nakh_salon,ham_nakh_salon,w_nakh_salon,mosh_name_nakh_salon,nakh_name_nakh_salon)
			VALUES ('1405/10/03',?,20,?,?)`, draft.Hambaft, owner, yarn); err != nil {
			t.Fatal(err)
		}
		before := coachYarnInRowCounts(t, application)
		beforeRow := coachYarnInRowSnapshot(t, application, rowID)

		// balance = 100 - 30 - 20 = 50; remaining = 50 - 100 + 10 = -40.
		edit := draft
		edit.EditingID = rowID
		edit.Weight = 10
		evaluation := evaluateCoachYarnIn(t, application, graph, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "yarn_in.update" {
			t.Fatalf("balance-blocked edit status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") ||
			hasCoachRule(evaluation, "G-002") || hasCoachRule(evaluation, "E-002") {
			t.Fatalf("balance-blocked edit should be one plain A-003 guide: %+v", evaluation.Findings)
		}
		finding := requireCoachYarnInFinding(t, graph, evaluation, "A-003")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "YARN_BALANCE_SHORTAGE" ||
			finding.NextAction == nil || finding.NextAction.Tab != "nakh-vor" || finding.NextAction.Field != "weight" {
			t.Fatalf("balance-blocked edit guidance=%+v", finding)
		}
		for key, want := range map[string]float64{
			"stock_before": 50, "old_weight": 100, "weight": 10, "balance_after": -40,
			"inbound": 100, "outbound": 30, "salon_net": 20,
		} {
			if got := finding.Numbers[key]; got != want {
				t.Fatalf("balance-blocked edit numbers[%s]=%v want %v: %+v", key, got, want, finding.Numbers)
			}
		}
		if !strings.Contains(finding.Message, "-40.000") || !strings.Contains(finding.Message, "منفی") {
			t.Fatalf("balance-blocked edit message should show the negative balance: %q", finding.Message)
		}
		if states := coachYarnInStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("balance-blocked edit step states=%s: %+v", states, evaluation.Steps)
		}
		requireCoachYarnInRowsUnchanged(t, application, before)
		if afterRow := coachYarnInRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("balance-blocked edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("changing the bucket cannot strand consumed inbound", func(t *testing.T) {
		application, draft, owner, yarn := newCoachYarnInFixture(t)
		graph := coachYarnInGraph(t)
		rowID := insertCoachYarnInRow(t, application, owner, yarn, draft.Hambaft, 100)
		if _, err := application.exec(`INSERT INTO nakh_khor
			(tarikh_nakh_khor,hambaft_nakh_khor,w_vor_nakh_khor,moshname_nakh_khor,nakh_name_nakh_khor,owner_mosh_nakh_khor,destination_type_nakh_khor)
			VALUES ('1405/10/02',?,-30,'مقصد خروج نخ',?,?,'warper')`, draft.Hambaft, yarn, owner); err != nil {
			t.Fatal(err)
		}
		if _, err := application.exec(`INSERT INTO nakh_salon
			(tarikh_nakh_salon,ham_nakh_salon,w_nakh_salon,mosh_name_nakh_salon,nakh_name_nakh_salon)
			VALUES ('1405/10/03',?,20,?,?)`, draft.Hambaft, owner, yarn); err != nil {
			t.Fatal(err)
		}
		before := coachYarnInRowCounts(t, application)
		beforeRow := coachYarnInRowSnapshot(t, application, rowID)

		// The old bucket is 50 and the row's old weight is 100, so moving the
		// row to any other key leaves -50 behind even when the weight is kept.
		edit := draft
		edit.ID = rowID
		edit.Hambaft = "هم‌بافت دیگر ورود نخ جوجو"
		evaluation := evaluateCoachYarnIn(t, application, graph, edit)
		if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "yarn_in.update" {
			t.Fatalf("bucket-change blocked status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding := requireCoachYarnInFinding(t, graph, evaluation, "A-003")
		if finding.ReasonCode != "YARN_BALANCE_SHORTAGE" ||
			finding.Numbers["balance_after"] != -50 || finding.Numbers["old_weight"] != 100 ||
			finding.Numbers["weight"] != draft.Weight || finding.Numbers["stock_before"] != 50 {
			t.Fatalf("bucket-change blocked guidance=%+v", finding)
		}
		if states := coachYarnInStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("bucket-change blocked step states=%s: %+v", states, evaluation.Steps)
		}
		requireCoachYarnInRowsUnchanged(t, application, before)
		if afterRow := coachYarnInRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("bucket-change blocked edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("another inbound covers a same-bucket reduction", func(t *testing.T) {
		application, draft, owner, yarn := newCoachYarnInFixture(t)
		graph := coachYarnInGraph(t)
		rowID := insertCoachYarnInRow(t, application, owner, yarn, draft.Hambaft, 100)
		insertCoachYarnInRow(t, application, owner, yarn, draft.Hambaft, 50)
		if _, err := application.exec(`INSERT INTO nakh_khor
			(tarikh_nakh_khor,hambaft_nakh_khor,w_vor_nakh_khor,moshname_nakh_khor,nakh_name_nakh_khor,owner_mosh_nakh_khor,destination_type_nakh_khor)
			VALUES ('1405/10/02',?,-30,'مقصد خروج نخ',?,?,'warper')`, draft.Hambaft, yarn, owner); err != nil {
			t.Fatal(err)
		}
		if _, err := application.exec(`INSERT INTO nakh_salon
			(tarikh_nakh_salon,ham_nakh_salon,w_nakh_salon,mosh_name_nakh_salon,nakh_name_nakh_salon)
			VALUES ('1405/10/03',?,20,?,?)`, draft.Hambaft, owner, yarn); err != nil {
			t.Fatal(err)
		}
		before := coachYarnInRowCounts(t, application)
		beforeRow := coachYarnInRowSnapshot(t, application, rowID)

		// balance = 100 + 50 - 30 - 20 = 100; remaining = 100 - 100 + 10 = 10.
		edit := draft
		edit.EditingID = rowID
		edit.Weight = 10
		evaluation := evaluateCoachYarnIn(t, application, graph, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("covered edit should be ALLOW: %+v", evaluation)
		}
		if evaluation.Operation != "yarn_in.update" {
			t.Fatalf("covered edit operation=%q", evaluation.Operation)
		}
		if states := coachYarnInStepStates(evaluation); states != "done,done,done,current" {
			t.Fatalf("covered edit step states=%s: %+v", states, evaluation.Steps)
		}
		evidence := evaluation.Steps[2].Evidence
		for _, want := range []string{
			"same_key=true", "stock_before=100.000", "stock_after=10.000", "delta=-90.000",
			"old_weight=100.000", "weight=10.000", "inbound=150.000", "outbound=30.000", "salon_net=20.000",
		} {
			if !strings.Contains(evidence, want) {
				t.Fatalf("covered edit evidence=%q does not contain %q", evidence, want)
			}
		}
		requireCoachYarnInRowsUnchanged(t, application, before)
		if afterRow := coachYarnInRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("covered edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("a key change is allowed when the old bucket stays non-negative", func(t *testing.T) {
		application, draft, owner, yarn := newCoachYarnInFixture(t)
		graph := coachYarnInGraph(t)
		rowID := insertCoachYarnInRow(t, application, owner, yarn, draft.Hambaft, 100)
		insertCoachYarnInRow(t, application, owner, yarn, draft.Hambaft, 50)
		if _, err := application.exec(`INSERT INTO nakh_khor
			(tarikh_nakh_khor,hambaft_nakh_khor,w_vor_nakh_khor,moshname_nakh_khor,nakh_name_nakh_khor,owner_mosh_nakh_khor,destination_type_nakh_khor)
			VALUES ('1405/10/02',?,-30,'مقصد خروج نخ',?,?,'warper')`, draft.Hambaft, yarn, owner); err != nil {
			t.Fatal(err)
		}
		before := coachYarnInRowCounts(t, application)
		beforeRow := coachYarnInRowSnapshot(t, application, rowID)

		// Old bucket = 100 + 50 - 30 = 120; remaining = 120 - 100 = 20.
		// The new bucket starts at 0 and gets the new weight (12.5).
		edit := draft
		edit.ID = rowID
		edit.Hambaft = "هم‌بافت تازه ورود نخ جوجو"
		evaluation := evaluateCoachYarnIn(t, application, graph, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("valid bucket-change edit should be ALLOW: %+v", evaluation)
		}
		if states := coachYarnInStepStates(evaluation); states != "done,done,done,current" {
			t.Fatalf("valid bucket-change edit step states=%s: %+v", states, evaluation.Steps)
		}
		if evidence := evaluation.Steps[1].Evidence; !strings.Contains(evidence, "same_key=false") {
			t.Fatalf("bucket-change edit owner_yarn evidence=%q should say same_key=false", evidence)
		}
		evidence := evaluation.Steps[2].Evidence
		for _, want := range []string{
			"same_key=false", "old_stock_before=120.000", "old_stock_after=20.000", "old_delta=-100.000",
			"new_stock_before=0.000", "new_stock_after=12.500", "new_delta=+12.500",
			"old_weight=100.000", "weight=12.500", "old_inbound=150.000", "old_outbound=30.000",
		} {
			if !strings.Contains(evidence, want) {
				t.Fatalf("valid bucket-change edit evidence=%q does not contain %q", evidence, want)
			}
		}
		requireCoachYarnInRowsUnchanged(t, application, before)
		if afterRow := coachYarnInRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("valid bucket-change edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("the same 0.001 tolerance as the handler applies", func(t *testing.T) {
		application, draft, owner, yarn := newCoachYarnInFixture(t)
		graph := coachYarnInGraph(t)
		rowID := insertCoachYarnInRow(t, application, owner, yarn, draft.Hambaft, 100)
		if _, err := application.exec(`INSERT INTO nakh_khor
			(tarikh_nakh_khor,hambaft_nakh_khor,w_vor_nakh_khor,moshname_nakh_khor,nakh_name_nakh_khor,owner_mosh_nakh_khor,destination_type_nakh_khor)
			VALUES ('1405/10/02',?,-100.0005,'مقصد خروج نخ',?,?,'warper')`, draft.Hambaft, yarn, owner); err != nil {
			t.Fatal(err)
		}
		before := coachYarnInRowCounts(t, application)

		// balance = 100 - 100.0005 = -0.0005; remaining is still above -0.001,
		// so nakhVor() would run the UPDATE and the coach allows it too.
		edit := draft
		edit.EditingID = rowID
		edit.Weight = 100
		evaluation := evaluateCoachYarnIn(t, application, graph, edit)
		if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("deficit inside tolerance should be ALLOW: %+v", evaluation.Findings)
		}
		requireCoachYarnInRowsUnchanged(t, application, before)

		// A deficit beyond the tolerance is blocked by the same handler guard.
		if _, err := application.exec(`UPDATE nakh_khor SET w_vor_nakh_khor=-100.01`); err != nil {
			t.Fatal(err)
		}
		evaluation = evaluateCoachYarnIn(t, application, graph, edit)
		if evaluation.GlobalStatus != "GUIDE" {
			t.Fatalf("deficit beyond tolerance should be GUIDE: %+v", evaluation)
		}
		finding := requireCoachYarnInFinding(t, graph, evaluation, "A-003")
		if finding.ReasonCode != "YARN_BALANCE_SHORTAGE" || finding.Numbers["balance_after"] >= -0.001 {
			t.Fatalf("deficit beyond tolerance guidance=%+v", finding)
		}
		if states := coachYarnInStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("deficit beyond tolerance step states=%s: %+v", states, evaluation.Steps)
		}
	})
}

func TestSupervisorYarnInEditReportsUnknownWhenFactsUnavailable(t *testing.T) {
	t.Run("closed database", func(t *testing.T) {
		application, draft, owner, yarn := newCoachYarnInFixture(t)
		graph := coachYarnInGraph(t)
		rowID := insertCoachYarnInRow(t, application, owner, yarn, draft.Hambaft, 100)
		edit := draft
		edit.EditingID = rowID
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachYarnIn(t, application, graph, edit)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("closed database edit status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachYarnInFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("closed database edit guidance=%+v", finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "A-001") ||
			hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("closed database edit must be UNKNOWN G-002 only: %+v", evaluation.Findings)
		}
		if evaluation.Operation != "yarn_in.update" {
			t.Fatalf("closed database edit operation=%q", evaluation.Operation)
		}
		if states := coachYarnInStepStates(evaluation); states != "current,remaining,remaining,remaining" {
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
		{table: "nakh_vor", wantStates: "current,remaining,remaining,remaining"},
		{table: "mosh_name", wantStates: "done,current,remaining,remaining"},
		{table: "nakh_name", wantStates: "done,current,remaining,remaining"},
		{table: "nakh_khor", wantStates: "done,done,current,remaining"},
		{table: "nakh_salon", wantStates: "done,done,current,remaining"},
	} {
		t.Run("missing "+tc.table, func(t *testing.T) {
			application, draft, owner, yarn := newCoachYarnInFixture(t)
			graph := coachYarnInGraph(t)
			rowID := insertCoachYarnInRow(t, application, owner, yarn, draft.Hambaft, 100)
			edit := draft
			edit.ID = rowID
			if _, err := application.exec(`DROP TABLE ` + tc.table); err != nil {
				t.Fatal(err)
			}
			evaluation := evaluateCoachYarnIn(t, application, graph, edit)
			if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
				t.Fatalf("missing %s edit status=%s findings=%+v", tc.table, evaluation.GlobalStatus, evaluation.Findings)
			}
			finding := requireCoachYarnInFinding(t, graph, evaluation, "G-002")
			if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
				t.Fatalf("missing %s edit guidance=%+v", tc.table, finding)
			}
			if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "A-001") ||
				hasCoachRule(evaluation, "PILOT-EDIT-001") {
				t.Fatalf("missing %s edit must be UNKNOWN G-002 only: %+v", tc.table, evaluation.Findings)
			}
			if evaluation.Operation != "yarn_in.update" {
				t.Fatalf("missing %s edit operation=%q", tc.table, evaluation.Operation)
			}
			if states := coachYarnInStepStates(evaluation); states != tc.wantStates {
				t.Fatalf("missing %s edit step states=%s want=%s: %+v", tc.table, states, tc.wantStates, evaluation.Steps)
			}
			if _, err := json.Marshal(evaluation); err != nil {
				t.Fatalf("missing %s edit evaluation is not JSON-safe: %v", tc.table, err)
			}
		})
	}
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

func TestSupervisorYarnInDeleteAllowsExistingRowWithoutWriting(t *testing.T) {
	application, draft, owner, yarn := newCoachYarnInFixture(t)
	graph := coachYarnInGraph(t)
	rowID := insertCoachYarnInRow(t, application, owner, yarn, draft.Hambaft, 100)
	before := coachYarnInRowCounts(t, application)
	beforeRow := coachYarnInRowSnapshot(t, application, rowID)

	for _, tc := range []struct {
		name   string
		mutate func(*supervisorYarnInDraft)
	}{
		{name: "id (direct evaluate draft shape)", mutate: func(d *supervisorYarnInDraft) { d.ID = rowID }},
		{name: "editing_id (form bridge fallback)", mutate: func(d *supervisorYarnInDraft) { d.EditingID = rowID }},
		{name: "id wins over a different editing_id like the handler", mutate: func(d *supervisorYarnInDraft) { d.ID, d.EditingID = rowID, rowID+500 }},
		{name: "delete ignores create/update form fields", mutate: func(d *supervisorYarnInDraft) {
			d.ID = rowID
			d.Hambaft = "   "
			d.Weight = -3
			d.MoshID, d.NakhID = 999999, 888888
		}},
	} {
		del := supervisorYarnInDraft{Delete: true}
		tc.mutate(&del)
		evaluation := evaluateCoachYarnIn(t, application, graph, del)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("%s: existing yarn-in delete should be ALLOW without findings: %+v", tc.name, evaluation)
		}
		if evaluation.Operation != "yarn_in.delete" || evaluation.Surface != "nakh-vor" ||
			evaluation.EvaluatorID != "evaluator:coach-yarn-in" || evaluation.WorkflowID != "W-A01" ||
			evaluation.GraphVersion != graph.GraphVersion || evaluation.RuleSetVersion != "jojo-coach-0.1.0" ||
			evaluation.Mode != "coach-readonly" {
			t.Fatalf("%s: yarn-in delete metadata is not graph-grounded: %+v", tc.name, evaluation)
		}
		if states := coachYarnInStepStates(evaluation); states != "done,done,done,current" {
			t.Fatalf("%s: delete step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, "delete=true") ||
			!strings.Contains(evidence, "exists=true") || !strings.Contains(evidence, "handler=nakhVorByID") ||
			!strings.Contains(evidence, fmt.Sprintf("edit_id=%d", rowID)) ||
			!strings.Contains(evidence, "old_weight=100.000") {
			t.Fatalf("%s: delete target evidence=%q", tc.name, evidence)
		}
		if evidence := evaluation.Steps[1].Evidence; !strings.Contains(evidence, "delete=true") ||
			!strings.Contains(evidence, "owner="+owner) || !strings.Contains(evidence, "yarn="+yarn) {
			t.Fatalf("%s: delete owner/yarn evidence=%q", tc.name, evidence)
		}
		if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "stock_before=100.000") ||
			!strings.Contains(evidence, "stock_after=0.000") || !strings.Contains(evidence, "delta=-100.000") ||
			!strings.Contains(evidence, "old_weight=100.000") || !strings.Contains(evidence, "inbound=100.000") {
			t.Fatalf("%s: delete stock effect evidence=%q", tc.name, evidence)
		}
		if evidence := evaluation.Steps[3].Evidence; !strings.Contains(evidence, "final_delete=user_confirmed") ||
			!strings.Contains(evidence, "handler_final_check=nakhVorByID") || !strings.Contains(evidence, "coach_deleted=false") {
			t.Fatalf("%s: delete ready evidence=%q", tc.name, evidence)
		}
		for _, want := range []string{"حذف", "تأیید", "handler", "nakhVorByID", "موجودی"} {
			if !strings.Contains(evaluation.Summary, want) {
				t.Fatalf("%s: delete summary=%q is missing %q", tc.name, evaluation.Summary, want)
			}
		}
		for _, rule := range []string{"E-002", "G-002", "A-001", "A-003"} {
			if hasCoachRule(evaluation, rule) {
				t.Fatalf("%s: valid delete must not carry %s: %+v", tc.name, rule, evaluation.Findings)
			}
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("%s: delete evaluation is not JSON-safe: %v", tc.name, err)
		}
	}

	requireCoachYarnInRowsUnchanged(t, application, before)
	if afterRow := coachYarnInRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("yarn-in delete evaluator changed the target row: before=%q after=%q", beforeRow, afterRow)
	}
	var count int
	var total float64
	if err := application.queryRow(`SELECT COUNT(*), COALESCE(SUM(w_vor_nakh_vor),0) FROM nakh_vor`).Scan(&count, &total); err != nil {
		t.Fatal(err)
	}
	if count != 1 || total != 100 {
		t.Fatalf("delete evaluator changed nakh_vor: count=%d total=%v, want the single seeded row of 100", count, total)
	}
}

func TestSupervisorYarnInDeleteFlagKeepsCreateAndUpdatePaths(t *testing.T) {
	var decoded supervisorYarnInDraft
	if err := json.Unmarshal([]byte(`{"id":5,"editing_id":6,"delete":true}`), &decoded); err != nil {
		t.Fatal(err)
	}
	if !decoded.Delete || decoded.ID != 5 || decoded.EditingID != 6 {
		t.Fatalf("yarn-in delete JSON flag did not decode: %+v", decoded)
	}

	application, draft, owner, yarn := newCoachYarnInFixture(t)
	graph := coachYarnInGraph(t)

	created := evaluateCoachYarnIn(t, application, graph, draft)
	if created.Operation != "yarn_in.create" || created.GlobalStatus != "ALLOW" || len(created.Findings) != 0 {
		t.Fatalf("create path changed: %+v", created)
	}

	rowID := insertCoachYarnInRow(t, application, owner, yarn, draft.Hambaft, 100)
	before := coachYarnInRowCounts(t, application)
	beforeRow := coachYarnInRowSnapshot(t, application, rowID)

	edit := draft
	edit.ID = rowID
	updated := evaluateCoachYarnIn(t, application, graph, edit)
	if updated.Operation != "yarn_in.update" || updated.GlobalStatus != "ALLOW" || len(updated.Findings) != 0 {
		t.Fatalf("update path changed: %+v", updated)
	}
	guided := evaluateCoachYarnIn(t, application, graph, supervisorYarnInDraft{ID: rowID})
	if guided.Operation != "yarn_in.update" || guided.GlobalStatus != "GUIDE" {
		t.Fatalf("delete=false update validation changed: %+v", guided)
	}
	if finding := requireCoachYarnInFinding(t, graph, guided, "A-001"); finding.ReasonCode != "DRAFT_INCOMPLETE" {
		t.Fatalf("delete=false update should still report missing fields: %+v", guided.Findings)
	}

	requireCoachYarnInRowsUnchanged(t, application, before)
	if afterRow := coachYarnInRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("create/update checks changed the row: before=%q after=%q", beforeRow, afterRow)
	}
}

func TestSupervisorYarnInDeleteGuidesMissingTarget(t *testing.T) {
	application, draft, owner, yarn := newCoachYarnInFixture(t)
	graph := coachYarnInGraph(t)
	before := coachYarnInRowCounts(t, application)

	for _, tc := range []struct {
		name   string
		wantID int64
		mutate func(*supervisorYarnInDraft)
	}{
		{name: "id", wantID: 4242, mutate: func(d *supervisorYarnInDraft) { d.ID = 4242 }},
		{name: "editing_id", wantID: 4243, mutate: func(d *supervisorYarnInDraft) { d.EditingID = 4243 }},
		{name: "both", wantID: 4244, mutate: func(d *supervisorYarnInDraft) { d.ID, d.EditingID = 4244, 4244 }},
		{name: "id wins over a different editing_id", wantID: 4245, mutate: func(d *supervisorYarnInDraft) { d.ID, d.EditingID = 4245, 4246 }},
	} {
		del := supervisorYarnInDraft{Delete: true}
		tc.mutate(&del)
		evaluation := evaluateCoachYarnIn(t, application, graph, del)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" {
			t.Fatalf("%s: missing delete target status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		if evaluation.Operation != "yarn_in.delete" {
			t.Fatalf("%s: missing delete target operation=%q", tc.name, evaluation.Operation)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "G-002") || hasCoachRule(evaluation, "A-001") ||
			hasCoachRule(evaluation, "A-003") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("%s: missing delete target should only guide the missing row: %+v", tc.name, evaluation.Findings)
		}
		finding := requireCoachYarnInFinding(t, graph, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "NOT_FOUND" || finding.NextAction == nil ||
			finding.NextAction.Tab != "nakh-vor" || finding.NextAction.Field != "id" ||
			finding.Numbers["edit_id"] != float64(tc.wantID) ||
			!strings.Contains(finding.Message, fmt.Sprintf("%d", tc.wantID)) ||
			!strings.Contains(finding.Message, "پیدا نشد") {
			t.Fatalf("%s: missing delete target guidance=%+v", tc.name, finding)
		}
		if states := coachYarnInStepStates(evaluation); states != "current,remaining,remaining,remaining" {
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

	// A delete draft with no target id at all is guided as E-002 too: the
	// create/update field checks never run on the delete path.
	for name, del := range map[string]supervisorYarnInDraft{
		"delete without any id":  {Delete: true},
		"delete with empty form": {Delete: true, Hambaft: "", Weight: 0, MoshID: 0, NakhID: 0},
	} {
		evaluation := evaluateCoachYarnIn(t, application, graph, del)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "yarn_in.delete" {
			t.Fatalf("%s: status=%s op=%s findings=%+v", name, evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "G-002") || hasCoachRule(evaluation, "A-001") {
			t.Fatalf("%s: delete without target must be one E-002 GUIDE: %+v", name, evaluation.Findings)
		}
		finding := requireCoachYarnInFinding(t, graph, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "NOT_FOUND" || finding.NextAction == nil ||
			finding.NextAction.Tab != "nakh-vor" || finding.NextAction.Field != "id" {
			t.Fatalf("%s: guidance=%+v", name, finding)
		}
		if states := coachYarnInStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("%s: step states=%s: %+v", name, states, evaluation.Steps)
		}
	}
	requireCoachYarnInRowsUnchanged(t, application, before)

	// A missing id must win over a valid editing_id, just like nakhVorByID()
	// only ever receives the URL id; the existing row stays untouched.
	rowID := insertCoachYarnInRow(t, application, owner, yarn, draft.Hambaft, 100)
	beforeRow := coachYarnInRowSnapshot(t, application, rowID)
	preferred := evaluateCoachYarnIn(t, application, graph, supervisorYarnInDraft{ID: rowID + 900, EditingID: rowID, Delete: true})
	if preferred.GlobalStatus != "GUIDE" || preferred.Operation != "yarn_in.delete" {
		t.Fatalf("missing preferred id status=%s op=%s findings=%+v", preferred.GlobalStatus, preferred.Operation, preferred.Findings)
	}
	finding := requireCoachYarnInFinding(t, graph, preferred, "E-002")
	if finding.ReasonCode != "NOT_FOUND" || finding.Numbers["edit_id"] != float64(rowID+900) {
		t.Fatalf("missing preferred id guidance=%+v", finding)
	}
	if afterRow := coachYarnInRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("missing preferred id changed the row editing_id points at: before=%q after=%q", beforeRow, afterRow)
	}
}

func TestSupervisorYarnInDeleteMirrorsBalanceGuard(t *testing.T) {
	t.Run("outbound and salon consumption blocks the delete", func(t *testing.T) {
		application, draft, owner, yarn := newCoachYarnInFixture(t)
		graph := coachYarnInGraph(t)
		rowID := insertCoachYarnInRow(t, application, owner, yarn, draft.Hambaft, 100)
		if _, err := application.exec(`INSERT INTO nakh_khor
			(tarikh_nakh_khor,hambaft_nakh_khor,w_vor_nakh_khor,moshname_nakh_khor,nakh_name_nakh_khor,owner_mosh_nakh_khor,destination_type_nakh_khor)
			VALUES ('1405/10/02',?,-30,'مقصد خروج نخ',?,?,'warper')`, draft.Hambaft, yarn, owner); err != nil {
			t.Fatal(err)
		}
		if _, err := application.exec(`INSERT INTO nakh_salon
			(tarikh_nakh_salon,ham_nakh_salon,w_nakh_salon,mosh_name_nakh_salon,nakh_name_nakh_salon)
			VALUES ('1405/10/03',?,20,?,?)`, draft.Hambaft, owner, yarn); err != nil {
			t.Fatal(err)
		}
		before := coachYarnInRowCounts(t, application)
		beforeRow := coachYarnInRowSnapshot(t, application, rowID)

		// balance = 100 - 30 - 20 = 50; remaining = 50 - 100 = -50.
		evaluation := evaluateCoachYarnIn(t, application, graph, supervisorYarnInDraft{ID: rowID, Delete: true})
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "yarn_in.delete" {
			t.Fatalf("balance-blocked delete status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") ||
			hasCoachRule(evaluation, "G-002") || hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "A-001") {
			t.Fatalf("balance-blocked delete should be one plain A-003 guide: %+v", evaluation.Findings)
		}
		finding := requireCoachYarnInFinding(t, graph, evaluation, "A-003")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "YARN_BALANCE_SHORTAGE" ||
			finding.NextAction == nil || finding.NextAction.Tab != "nakh-vor" || finding.NextAction.Field != "id" {
			t.Fatalf("balance-blocked delete guidance=%+v", finding)
		}
		for key, want := range map[string]float64{
			"edit_id": float64(rowID), "stock_before": 50, "old_weight": 100, "balance_after": -50,
			"inbound": 100, "outbound": 30, "salon_net": 20,
		} {
			if got := finding.Numbers[key]; got != want {
				t.Fatalf("balance-blocked delete numbers[%s]=%v want %v: %+v", key, got, want, finding.Numbers)
			}
		}
		if !strings.Contains(finding.Message, "-50.000") || !strings.Contains(finding.Message, "منفی") ||
			!strings.Contains(finding.Message, "حذف") {
			t.Fatalf("balance-blocked delete message should show the negative balance: %q", finding.Message)
		}
		if states := coachYarnInStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("balance-blocked delete step states=%s: %+v", states, evaluation.Steps)
		}
		if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "blocked=true") ||
			!strings.Contains(evidence, "balance_after=-50.000") {
			t.Fatalf("balance-blocked delete stock evidence=%q", evidence)
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("balance-blocked delete evaluation is not JSON-safe: %v", err)
		}
		requireCoachYarnInRowsUnchanged(t, application, before)
		if afterRow := coachYarnInRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("balance-blocked delete changed the target row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("another inbound covers the removed weight", func(t *testing.T) {
		application, draft, owner, yarn := newCoachYarnInFixture(t)
		graph := coachYarnInGraph(t)
		rowID := insertCoachYarnInRow(t, application, owner, yarn, draft.Hambaft, 100)
		insertCoachYarnInRow(t, application, owner, yarn, draft.Hambaft, 50)
		if _, err := application.exec(`INSERT INTO nakh_khor
			(tarikh_nakh_khor,hambaft_nakh_khor,w_vor_nakh_khor,moshname_nakh_khor,nakh_name_nakh_khor,owner_mosh_nakh_khor,destination_type_nakh_khor)
			VALUES ('1405/10/02',?,-30,'مقصد خروج نخ',?,?,'warper')`, draft.Hambaft, yarn, owner); err != nil {
			t.Fatal(err)
		}
		if _, err := application.exec(`INSERT INTO nakh_salon
			(tarikh_nakh_salon,ham_nakh_salon,w_nakh_salon,mosh_name_nakh_salon,nakh_name_nakh_salon)
			VALUES ('1405/10/03',?,20,?,?)`, draft.Hambaft, owner, yarn); err != nil {
			t.Fatal(err)
		}
		before := coachYarnInRowCounts(t, application)
		beforeRow := coachYarnInRowSnapshot(t, application, rowID)

		// balance = 100 + 50 - 30 - 20 = 100; remaining = 100 - 100 = 0, so
		// nakhVorByID() would run the DELETE and the coach allows it too.
		evaluation := evaluateCoachYarnIn(t, application, graph, supervisorYarnInDraft{EditingID: rowID, Delete: true})
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("covered delete should be ALLOW: %+v", evaluation)
		}
		if evaluation.Operation != "yarn_in.delete" {
			t.Fatalf("covered delete operation=%q", evaluation.Operation)
		}
		if states := coachYarnInStepStates(evaluation); states != "done,done,done,current" {
			t.Fatalf("covered delete step states=%s: %+v", states, evaluation.Steps)
		}
		evidence := evaluation.Steps[2].Evidence
		for _, want := range []string{
			"stock_before=100.000", "stock_after=0.000", "delta=-100.000", "old_weight=100.000",
			"inbound=150.000", "outbound=30.000", "salon_net=20.000",
		} {
			if !strings.Contains(evidence, want) {
				t.Fatalf("covered delete evidence=%q does not contain %q", evidence, want)
			}
		}
		requireCoachYarnInRowsUnchanged(t, application, before)
		if afterRow := coachYarnInRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("covered delete changed the target row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("outbound owner fallback is counted like the handler", func(t *testing.T) {
		application, draft, owner, yarn := newCoachYarnInFixture(t)
		graph := coachYarnInGraph(t)
		rowID := insertCoachYarnInRow(t, application, owner, yarn, draft.Hambaft, 100)
		// warehouseYarnBalance() resolves the outbound owner as
		// COALESCE(NULLIF(owner_mosh_nakh_khor,''),moshname_nakh_khor), so a
		// blank owner with moshname=owner still consumes this bucket.
		if _, err := application.exec(`INSERT INTO nakh_khor
			(tarikh_nakh_khor,hambaft_nakh_khor,w_vor_nakh_khor,moshname_nakh_khor,nakh_name_nakh_khor,owner_mosh_nakh_khor,destination_type_nakh_khor)
			VALUES ('1405/10/02',?,-30,?,?,'','warper')`, draft.Hambaft, owner, yarn); err != nil {
			t.Fatal(err)
		}
		before := coachYarnInRowCounts(t, application)
		beforeRow := coachYarnInRowSnapshot(t, application, rowID)

		// balance = 100 - 30 = 70; remaining = 70 - 100 = -30.
		evaluation := evaluateCoachYarnIn(t, application, graph, supervisorYarnInDraft{ID: rowID, Delete: true})
		if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "yarn_in.delete" {
			t.Fatalf("fallback-owner delete status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding := requireCoachYarnInFinding(t, graph, evaluation, "A-003")
		if finding.ReasonCode != "YARN_BALANCE_SHORTAGE" ||
			finding.Numbers["stock_before"] != 70 || finding.Numbers["balance_after"] != -30 ||
			finding.Numbers["outbound"] != 30 {
			t.Fatalf("fallback-owner delete guidance=%+v", finding)
		}
		requireCoachYarnInRowsUnchanged(t, application, before)
		if afterRow := coachYarnInRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("fallback-owner delete changed the target row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("the same 0.001 tolerance as the handler applies", func(t *testing.T) {
		application, draft, owner, yarn := newCoachYarnInFixture(t)
		graph := coachYarnInGraph(t)
		rowID := insertCoachYarnInRow(t, application, owner, yarn, draft.Hambaft, 100)
		if _, err := application.exec(`INSERT INTO nakh_khor
			(tarikh_nakh_khor,hambaft_nakh_khor,w_vor_nakh_khor,moshname_nakh_khor,nakh_name_nakh_khor,owner_mosh_nakh_khor,destination_type_nakh_khor)
			VALUES ('1405/10/02',?,-0.0005,'مقصد خروج نخ',?,?,'warper')`, draft.Hambaft, yarn, owner); err != nil {
			t.Fatal(err)
		}
		before := coachYarnInRowCounts(t, application)
		beforeRow := coachYarnInRowSnapshot(t, application, rowID)

		// balance = 100 - 0.0005 = 99.9995; remaining = -0.0005, still above
		// -0.001, so nakhVorByID() would run the DELETE and the coach allows it.
		del := supervisorYarnInDraft{ID: rowID, Delete: true}
		evaluation := evaluateCoachYarnIn(t, application, graph, del)
		if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("deficit inside tolerance should be ALLOW: %+v", evaluation.Findings)
		}
		requireCoachYarnInRowsUnchanged(t, application, before)
		if afterRow := coachYarnInRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("allowed delete inside tolerance changed the target row: before=%q after=%q", beforeRow, afterRow)
		}

		// A deficit beyond the tolerance is blocked by the same handler guard.
		if _, err := application.exec(`UPDATE nakh_khor SET w_vor_nakh_khor=-0.0015`); err != nil {
			t.Fatal(err)
		}
		evaluation = evaluateCoachYarnIn(t, application, graph, del)
		if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "yarn_in.delete" {
			t.Fatalf("deficit beyond tolerance should be GUIDE: %+v", evaluation)
		}
		finding := requireCoachYarnInFinding(t, graph, evaluation, "A-003")
		if finding.ReasonCode != "YARN_BALANCE_SHORTAGE" || finding.Numbers["balance_after"] >= -0.001 {
			t.Fatalf("deficit beyond tolerance guidance=%+v", finding)
		}
		if states := coachYarnInStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("deficit beyond tolerance step states=%s: %+v", states, evaluation.Steps)
		}
		requireCoachYarnInRowsUnchanged(t, application, before)
		if afterRow := coachYarnInRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("blocked delete beyond tolerance changed the target row: before=%q after=%q", beforeRow, afterRow)
		}
	})
}

func TestSupervisorYarnInDeleteReportsUnknownWhenFactsUnavailable(t *testing.T) {
	t.Run("closed database", func(t *testing.T) {
		application, draft, owner, yarn := newCoachYarnInFixture(t)
		graph := coachYarnInGraph(t)
		rowID := insertCoachYarnInRow(t, application, owner, yarn, draft.Hambaft, 100)
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachYarnIn(t, application, graph, supervisorYarnInDraft{ID: rowID, Delete: true})
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("closed database delete status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachYarnInFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("closed database delete guidance=%+v", finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "A-001") ||
			hasCoachRule(evaluation, "A-003") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("closed database delete must be UNKNOWN G-002 only: %+v", evaluation.Findings)
		}
		if evaluation.Operation != "yarn_in.delete" {
			t.Fatalf("closed database delete operation=%q", evaluation.Operation)
		}
		if states := coachYarnInStepStates(evaluation); states != "current,remaining,remaining,remaining" {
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
		{table: "nakh_vor", wantStates: "current,remaining,remaining,remaining"},
		{table: "nakh_khor", wantStates: "done,done,current,remaining"},
		{table: "nakh_salon", wantStates: "done,done,current,remaining"},
	} {
		t.Run("missing "+tc.table, func(t *testing.T) {
			application, draft, owner, yarn := newCoachYarnInFixture(t)
			graph := coachYarnInGraph(t)
			rowID := insertCoachYarnInRow(t, application, owner, yarn, draft.Hambaft, 100)
			otherTables := []string{"nakh_vor", "nakh_khor", "nakh_salon", "mosh_name", "nakh_name"}
			before := make(map[string]int, len(otherTables))
			for _, table := range otherTables {
				if table == tc.table {
					continue
				}
				before[table] = rowCount(t, application, table)
			}
			if _, err := application.exec(`DROP TABLE ` + tc.table); err != nil {
				t.Fatal(err)
			}
			evaluation := evaluateCoachYarnIn(t, application, graph, supervisorYarnInDraft{ID: rowID, Delete: true})
			if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
				t.Fatalf("missing %s delete status=%s findings=%+v", tc.table, evaluation.GlobalStatus, evaluation.Findings)
			}
			finding := requireCoachYarnInFinding(t, graph, evaluation, "G-002")
			if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
				t.Fatalf("missing %s delete guidance=%+v", tc.table, finding)
			}
			if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "A-001") ||
				hasCoachRule(evaluation, "A-003") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
				t.Fatalf("missing %s delete must be UNKNOWN G-002 only: %+v", tc.table, evaluation.Findings)
			}
			if evaluation.Operation != "yarn_in.delete" {
				t.Fatalf("missing %s delete operation=%q", tc.table, evaluation.Operation)
			}
			if states := coachYarnInStepStates(evaluation); states != tc.wantStates {
				t.Fatalf("missing %s delete step states=%s want=%s: %+v", tc.table, states, tc.wantStates, evaluation.Steps)
			}
			for table, want := range before {
				if after := rowCount(t, application, table); after != want {
					t.Fatalf("missing %s delete wrote %s rows: before=%d after=%d", tc.table, table, want, after)
				}
			}
			if _, err := json.Marshal(evaluation); err != nil {
				t.Fatalf("missing %s delete evaluation is not JSON-safe: %v", tc.table, err)
			}
		})
	}
}
