package main

import (
	"math"
	"strings"
	"testing"

	"textile-operational-cycle/internal/supervisorgraph"
)

func newCoachYarnOutFixture(t *testing.T) (*app, supervisorYarnOutDraft) {
	t.Helper()
	application, _, _ := newSupervisorSalonTestApp(t)
	owner := "مالک خروج نخ جوجو"
	warper := "چله‌پیچ خروج نخ جوجو"
	yarn := "نخ خروج جوجو"
	ham := "هم‌بافت خروج جوجو"
	insertCoachLookup(t, application, "mosh_name", "id_mosh_name", "name_mosh", owner)
	insertCoachLookup(t, application, "nakh_name", "id_nakh_name", "name_nakh_name", yarn)
	insertCoachLookup(t, application, "chellepich", "id_chellepich", "name_chellepich", warper)
	if _, err := application.exec(`INSERT INTO nakh_vor
		(tarikh_nakh_vor,hambaft_nakh_vor,w_vor_nakh_vor,moshname_nakh_vor,nakh_name_nakh_vor)
		VALUES ('1405/10/01',?,100,?,?)`, ham, owner, yarn); err != nil {
		t.Fatal(err)
	}
	draft := supervisorYarnOutDraft{
		Hambaft: ham, Weight: 30, OwnerMosh: owner, MoshName: warper,
		NakhName: yarn, DestinationType: "warper",
	}
	return application, draft
}

func coachYarnOutGraph(t *testing.T) *supervisorgraph.Graph {
	t.Helper()
	graph, err := supervisorgraph.Load()
	if err != nil {
		t.Fatal(err)
	}
	return graph
}

func evaluateCoachYarnOut(t *testing.T, application *app, draft supervisorYarnOutDraft) supervisorEvaluation {
	t.Helper()
	return application.evaluateSupervisorYarnOut(coachYarnOutGraph(t), draft)
}

func yarnOutCoachRowCounts(t *testing.T, application *app) []int {
	t.Helper()
	tables := []string{"nakh_khor", "nakh_vor", "nakh_salon", "chelle", "mosh_name", "nakh_name", "chellepich"}
	counts := make([]int, len(tables))
	for i, table := range tables {
		counts[i] = rowCount(t, application, table)
	}
	return counts
}

func requireYarnOutRowsUnchanged(t *testing.T, application *app, before []int) {
	t.Helper()
	after := yarnOutCoachRowCounts(t, application)
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("yarn-out evaluator wrote rows: before=%v after=%v", before, after)
		}
	}
}

func requireYarnOutFindingsActive(t *testing.T, evaluation supervisorEvaluation) {
	t.Helper()
	graph := coachYarnOutGraph(t)
	for _, finding := range evaluation.Findings {
		if !graph.HasActiveRule(evaluation.EvaluatorID, finding.RuleID) {
			t.Fatalf("finding uses a rule that is not active for %s: %+v", evaluation.EvaluatorID, finding)
		}
	}
}

func requireYarnOutFinding(t *testing.T, evaluation supervisorEvaluation, ruleID string) supervisorSalonNumber {
	t.Helper()
	finding, ok := coachFindingByRule(evaluation, ruleID)
	if !ok {
		t.Fatalf("missing finding %s: %+v", ruleID, evaluation.Findings)
	}
	requireYarnOutFindingsActive(t, evaluation)
	return finding
}

func yarnOutCoachStepStates(evaluation supervisorEvaluation) string {
	states := make([]string, 0, len(evaluation.Steps))
	for _, step := range evaluation.Steps {
		states = append(states, step.State)
	}
	return strings.Join(states, ",")
}

func TestSupervisorYarnOutReadyIsReadOnlyAndGraphGrounded(t *testing.T) {
	application, draft := newCoachYarnOutFixture(t)
	graph := coachYarnOutGraph(t)
	before := yarnOutCoachRowCounts(t, application)

	evaluation := evaluateCoachYarnOut(t, application, draft)
	if evaluation.GlobalStatus != "ALLOW" || !evaluation.Success {
		t.Fatalf("ready draft status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if len(evaluation.Findings) != 0 {
		t.Fatalf("ready draft findings=%+v", evaluation.Findings)
	}
	if evaluation.Operation != "yarn_out.create" || evaluation.Surface != "yarn-out" ||
		evaluation.EvaluatorID != "evaluator:coach-yarn-out" || evaluation.WorkflowID != "W-A02" ||
		evaluation.GraphVersion != graph.GraphVersion || evaluation.RuleSetVersion != "jojo-coach-0.1.0" ||
		evaluation.Mode != "coach-readonly" {
		t.Fatalf("yarn-out graph metadata missing: %+v", evaluation)
	}
	if len(evaluation.Steps) != 4 {
		t.Fatalf("yarn-out steps=%+v", evaluation.Steps)
	}
	for i, key := range []string{"draft_fields", "owner_yarn", "stock"} {
		step := evaluation.Steps[i]
		if step.Key != key || step.State != "done" || step.Evidence == "" {
			t.Fatalf("yarn-out step %d=%+v, want done %s with evidence", i, step, key)
		}
	}
	if evaluation.Steps[3].Key != "ready" || evaluation.Steps[3].State != "current" {
		t.Fatalf("yarn-out ready step=%+v", evaluation.Steps[3])
	}
	if states := yarnOutCoachStepStates(evaluation); states != "done,done,done,current" {
		t.Fatalf("ready steps=%s", states)
	}

	// An omitted destination defaults to "warper" just like nakhKhor. For
	// "other" the recipient is free text in the form (a customer, another
	// warper or any consumer), so it must not be forced into a lookup.
	variants := []struct {
		name, destination, recipient, evidence string
	}{
		{"omitted destination defaults to warper", "", draft.MoshName, "destination=warper"},
		{"other destination accepts free text", "other", "مصرف دیگر خروج نخ جوجو", "destination=other"},
	}
	for _, variant := range variants {
		changed := draft
		changed.DestinationType, changed.MoshName = variant.destination, variant.recipient
		got := evaluateCoachYarnOut(t, application, changed)
		if got.GlobalStatus != "ALLOW" {
			t.Fatalf("%s: status=%s findings=%+v", variant.name, got.GlobalStatus, got.Findings)
		}
		if !strings.Contains(got.Steps[0].Evidence, variant.evidence) ||
			!strings.Contains(got.Steps[1].Evidence, variant.evidence) {
			t.Fatalf("%s: destination evidence missing: %+v", variant.name, got.Steps)
		}
	}

	// Using the whole warehouse balance (within the same 0.001 kg tolerance as
	// the write handler) is still allowed.
	exact := draft
	exact.Weight = 100
	if got := evaluateCoachYarnOut(t, application, exact); got.GlobalStatus != "ALLOW" {
		t.Fatalf("exact-balance draft status=%s findings=%+v", got.GlobalStatus, got.Findings)
	}
	requireYarnOutRowsUnchanged(t, application, before)
}

func TestSupervisorYarnOutGuidesMissingAndInvalidFields(t *testing.T) {
	application, draft := newCoachYarnOutFixture(t)
	before := yarnOutCoachRowCounts(t, application)

	evaluation := evaluateCoachYarnOut(t, application, supervisorYarnOutDraft{})
	if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
		t.Fatalf("empty draft status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if len(evaluation.Findings) != 1 {
		t.Fatalf("empty draft findings=%+v", evaluation.Findings)
	}
	finding := requireYarnOutFinding(t, evaluation, "A-002")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "DRAFT_INCOMPLETE" || finding.NextAction == nil ||
		finding.NextAction.Tab != "yarn-out" || finding.NextAction.Field != "form" {
		t.Fatalf("missing fields guidance=%+v", finding)
	}
	for _, want := range []string{"هم‌بافت", "مالک", "مقصد", "نوع نخ", "وزن"} {
		if !strings.Contains(finding.Message, want) {
			t.Fatalf("missing fields message=%q does not mention %q", finding.Message, want)
		}
	}
	if states := yarnOutCoachStepStates(evaluation); states != "current,remaining,remaining,remaining" {
		t.Fatalf("missing fields steps=%s", states)
	}

	missingCases := []struct {
		name   string
		mutate func(*supervisorYarnOutDraft)
		want   string
	}{
		{"blank hambaft", func(d *supervisorYarnOutDraft) { d.Hambaft = "   " }, "هم‌بافت"},
		{"missing owner", func(d *supervisorYarnOutDraft) { d.OwnerMosh = "  " }, "مالک"},
		{"missing destination", func(d *supervisorYarnOutDraft) { d.MoshName = "" }, "مقصد"},
		{"missing yarn", func(d *supervisorYarnOutDraft) { d.NakhName = " " }, "نوع نخ"},
		{"zero weight", func(d *supervisorYarnOutDraft) { d.Weight = 0 }, "وزن"},
	}
	for _, tc := range missingCases {
		changed := draft
		tc.mutate(&changed)
		got := evaluateCoachYarnOut(t, application, changed)
		fields := requireYarnOutFinding(t, got, "A-002")
		if got.GlobalStatus != "GUIDE" || fields.ReasonCode != "DRAFT_INCOMPLETE" ||
			!strings.Contains(fields.Message, tc.want) || fields.NextAction == nil {
			t.Fatalf("%s: status=%s guidance=%+v", tc.name, got.GlobalStatus, fields)
		}
		if strings.Contains(yarnOutCoachStepStates(got), "done") {
			t.Fatalf("%s: incomplete draft marked a step done: %+v", tc.name, got.Steps)
		}
	}

	for _, weight := range []float64{-1, math.NaN(), math.Inf(1), math.Inf(-1)} {
		badWeight := draft
		badWeight.Weight = weight
		got := evaluateCoachYarnOut(t, application, badWeight)
		fields := requireYarnOutFinding(t, got, "A-002")
		if got.GlobalStatus != "GUIDE" || fields.ReasonCode != "INVALID_WEIGHT" || fields.NextAction == nil ||
			fields.NextAction.Field != "weight" || strings.Contains(yarnOutCoachStepStates(got), "done") {
			t.Fatalf("weight %v: status=%s guidance=%+v steps=%+v", weight, got.GlobalStatus, fields, got.Steps)
		}
	}

	badDestination := draft
	badDestination.DestinationType = "warehouse"
	evaluation = evaluateCoachYarnOut(t, application, badDestination)
	finding = requireYarnOutFinding(t, evaluation, "A-002")
	if evaluation.GlobalStatus != "GUIDE" || finding.ReasonCode != "INVALID_DESTINATION" ||
		finding.NextAction == nil || finding.NextAction.Field != "destination_type" ||
		!strings.Contains(finding.Message, "چله‌پیچ") {
		t.Fatalf("invalid destination guidance=%+v status=%s", finding, evaluation.GlobalStatus)
	}
	if states := yarnOutCoachStepStates(evaluation); states != "current,remaining,remaining,remaining" {
		t.Fatalf("invalid destination steps=%s", states)
	}

	lookupCases := []struct {
		name     string
		owner    string
		yarn     string
		warper   string
		wantCode string
		wantText string
	}{
		{"unknown owner", "مالک ناموجود خروج نخ", draft.NakhName, draft.MoshName, "INVALID_OWNER_OR_YARN", "مالک"},
		{"unknown yarn", draft.OwnerMosh, "نخ ناموجود خروج نخ", draft.MoshName, "INVALID_OWNER_OR_YARN", "نوع نخ"},
		{"unknown warper", draft.OwnerMosh, draft.NakhName, "چله‌پیچ ناموجود خروج نخ", "INVALID_WARPER", "چله‌پیچ"},
	}
	for _, tc := range lookupCases {
		changed := draft
		changed.OwnerMosh, changed.NakhName, changed.MoshName = tc.owner, tc.yarn, tc.warper
		got := evaluateCoachYarnOut(t, application, changed)
		fields := requireYarnOutFinding(t, got, "A-002")
		if got.GlobalStatus != "GUIDE" || fields.Decision != "GUIDE" || fields.ReasonCode != tc.wantCode ||
			!strings.Contains(fields.Message, tc.wantText) || fields.NextAction == nil {
			t.Fatalf("%s: status=%s guidance=%+v", tc.name, got.GlobalStatus, fields)
		}
		if states := yarnOutCoachStepStates(got); states != "done,current,remaining,remaining" {
			t.Fatalf("%s: steps=%s", tc.name, states)
		}
	}
	requireYarnOutRowsUnchanged(t, application, before)
}

func TestSupervisorYarnOutGuidesInsufficientWarehouseBalanceWithNumbers(t *testing.T) {
	application, draft := newCoachYarnOutFixture(t)
	before := yarnOutCoachRowCounts(t, application)

	shortage := draft
	shortage.Weight = 150
	evaluation := evaluateCoachYarnOut(t, application, shortage)
	if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
		t.Fatalf("shortage status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding := requireYarnOutFinding(t, evaluation, "A-002")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "WAREHOUSE_SHORTAGE" ||
		finding.NextAction == nil || finding.NextAction.Tab != "yarn-out" || finding.NextAction.Field != "weight" {
		t.Fatalf("shortage guidance=%+v", finding)
	}
	for key, want := range map[string]float64{
		"required": 150, "requested": 150, "available": 100, "deficit": 50,
		"inbound": 100, "outbound": 0, "salon_net": 0,
	} {
		got, ok := finding.Numbers[key]
		if !ok || math.Abs(got-want) > 0.0001 {
			t.Fatalf("shortage numbers[%q]=%v ok=%v want %v: %+v", key, got, ok, want, finding.Numbers)
		}
	}
	for _, want := range []string{"100.000", "150.000", "50.000"} {
		if !strings.Contains(finding.Message, want) {
			t.Fatalf("shortage message=%q does not mention %q", finding.Message, want)
		}
	}
	if states := yarnOutCoachStepStates(evaluation); states != "done,done,current,remaining" {
		t.Fatalf("shortage steps=%s", states)
	}
	requireYarnOutRowsUnchanged(t, application, before)

	// The balance is scoped to (owner_mosh, hambaft, nakh_name): previous
	// outbound rows and salon allocation consume it, while another yarn type
	// (even with the same owner and hambaft) has its own balance.
	if _, err := application.exec(`INSERT INTO nakh_khor
		(tarikh_nakh_khor,hambaft_nakh_khor,w_vor_nakh_khor,moshname_nakh_khor,nakh_name_nakh_khor,owner_mosh_nakh_khor,destination_type_nakh_khor)
		VALUES ('1405/10/01',?, -20, ?, ?, ?, 'other')`,
		draft.Hambaft, "مصرف دیگر خروج نخ جوجو", draft.NakhName, draft.OwnerMosh); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO nakh_salon
		(tarikh_nakh_salon,shom_machin_nakh_salon,ham_nakh_salon,w_nakh_salon,shom_chelle_nakh_salon,mosh_name_nakh_salon,vor_khor_nakh_salon,nakh_name_nakh_salon,chelle_id_nakh_salon)
		VALUES ('1405/10/01','5',?,30,'CH-YARN-OUT-COACH',?,'vorud',?,0)`,
		draft.Hambaft, draft.OwnerMosh, draft.NakhName); err != nil {
		t.Fatal(err)
	}
	otherYarn := "نخ دیگر خروج نخ جوجو"
	insertCoachLookup(t, application, "nakh_name", "id_nakh_name", "name_nakh_name", otherYarn)
	afterSeed := yarnOutCoachRowCounts(t, application)

	consumed := draft
	consumed.Weight = 60
	evaluation = evaluateCoachYarnOut(t, application, consumed)
	finding = requireYarnOutFinding(t, evaluation, "A-002")
	if evaluation.GlobalStatus != "GUIDE" || finding.ReasonCode != "WAREHOUSE_SHORTAGE" {
		t.Fatalf("consumed balance status=%s guidance=%+v", evaluation.GlobalStatus, finding)
	}
	for key, want := range map[string]float64{
		"required": 60, "available": 50, "deficit": 10, "inbound": 100, "outbound": 20, "salon_net": 30,
	} {
		if got := finding.Numbers[key]; math.Abs(got-want) > 0.0001 {
			t.Fatalf("consumed numbers[%q]=%v want %v: %+v", key, got, want, finding.Numbers)
		}
	}
	if states := yarnOutCoachStepStates(evaluation); states != "done,done,current,remaining" {
		t.Fatalf("consumed balance steps=%s", states)
	}

	separate := draft
	separate.NakhName = otherYarn
	separate.Weight = 5
	evaluation = evaluateCoachYarnOut(t, application, separate)
	finding = requireYarnOutFinding(t, evaluation, "A-002")
	if finding.ReasonCode != "WAREHOUSE_SHORTAGE" || finding.Numbers["available"] != 0 || finding.Numbers["deficit"] != 5 {
		t.Fatalf("other yarn must have its own zero balance: %+v", finding)
	}
	requireYarnOutRowsUnchanged(t, application, afterSeed)
}

func TestSupervisorYarnOutTreatsEditingAsUnknown(t *testing.T) {
	application, draft := newCoachYarnOutFixture(t)
	before := yarnOutCoachRowCounts(t, application)

	edits := []struct {
		name   string
		mutate func(*supervisorYarnOutDraft)
	}{
		{"id", func(d *supervisorYarnOutDraft) { d.ID = 42 }},
		{"editing_id", func(d *supervisorYarnOutDraft) { d.EditingID = 9 }},
		{"id wins over incomplete fields", func(d *supervisorYarnOutDraft) { *d = supervisorYarnOutDraft{ID: 42} }},
	}
	for _, tc := range edits {
		editing := draft
		tc.mutate(&editing)
		evaluation := evaluateCoachYarnOut(t, application, editing)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("%s: status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		if len(evaluation.Findings) != 1 {
			t.Fatalf("%s: findings=%+v", tc.name, evaluation.Findings)
		}
		finding := requireYarnOutFinding(t, evaluation, "PILOT-EDIT-001")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "EDIT_NOT_SUPPORTED" {
			t.Fatalf("%s: edit guidance=%+v", tc.name, finding)
		}
		if states := yarnOutCoachStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("%s: edit steps=%s", tc.name, states)
		}
	}
	requireYarnOutRowsUnchanged(t, application, before)
}

func TestSupervisorYarnOutReportsUnknownWhenFactsUnavailable(t *testing.T) {
	cases := []struct {
		name       string
		closeDB    bool
		dropTable  string
		wantStates string
	}{
		{"closed database", true, "", "done,current,remaining,remaining"},
		{"owner lookup table", false, "mosh_name", "done,current,remaining,remaining"},
		{"yarn lookup table", false, "nakh_name", "done,current,remaining,remaining"},
		{"warper lookup table", false, "chellepich", "done,current,remaining,remaining"},
		{"warehouse inbound table", false, "nakh_vor", "done,done,current,remaining"},
		{"warehouse outbound table", false, "nakh_khor", "done,done,current,remaining"},
		{"salon consumption table", false, "nakh_salon", "done,done,current,remaining"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			application, draft := newCoachYarnOutFixture(t)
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
			evaluation := evaluateCoachYarnOut(t, application, draft)
			if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
				t.Fatalf("status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
			}
			finding := requireYarnOutFinding(t, evaluation, "G-002")
			if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
				t.Fatalf("unknown guidance=%+v", finding)
			}
			if states := yarnOutCoachStepStates(evaluation); states != tc.wantStates {
				t.Fatalf("steps=%s want %s", states, tc.wantStates)
			}
		})
	}
}
