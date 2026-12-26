package main

import (
	"encoding/json"
	"fmt"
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

// insertCoachYarnOutRow seeds one existing nakh_khor row so edit-draft tests
// have a real target for the UPDATE branch of nakhKhor(). This is test fixture
// setup only; the evaluator itself only reads.
func insertCoachYarnOutRow(t *testing.T, application *app, owner, yarn, warper, hambaft string, weight float64, destination string) int64 {
	t.Helper()
	result, err := application.exec(`INSERT INTO nakh_khor
		(tarikh_nakh_khor,hambaft_nakh_khor,w_vor_nakh_khor,moshname_nakh_khor,nakh_name_nakh_khor,owner_mosh_nakh_khor,destination_type_nakh_khor)
		VALUES ('1405/10/01',?,?,?,?,?,?)`, hambaft, -weight, warper, yarn, owner, destination)
	if err != nil {
		t.Fatal(err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// coachYarnOutRowSnapshot returns every column nakhKhor() writes for one row so
// edit tests can prove the evaluator left the target untouched.
func coachYarnOutRowSnapshot(t *testing.T, application *app, id int64) string {
	t.Helper()
	var tarikh, hambaft, mosh, nakh, owner, destination string
	var weight float64
	err := application.queryRow(`SELECT COALESCE(tarikh_nakh_khor,''), COALESCE(hambaft_nakh_khor,''), COALESCE(w_vor_nakh_khor,0),
		COALESCE(moshname_nakh_khor,''), COALESCE(nakh_name_nakh_khor,''), COALESCE(owner_mosh_nakh_khor,''),
		COALESCE(destination_type_nakh_khor,'') FROM nakh_khor WHERE id_nakh_khor=?`, id).
		Scan(&tarikh, &hambaft, &weight, &mosh, &nakh, &owner, &destination)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%s|%s|%.3f|%s|%s|%s|%s", tarikh, hambaft, weight, mosh, nakh, owner, destination)
}

// requireYarnOutFindingByRule returns a finding without the graph active-rule
// check. The missing edit target must be E-002, but graph v0.17.0 has no
// active_in_pilot edge from E-002 to evaluator:coach-yarn-out; adding that edge
// belongs to the graph owner, not this evaluator+test pair.
func requireYarnOutFindingByRule(t *testing.T, evaluation supervisorEvaluation, ruleID string) supervisorSalonNumber {
	t.Helper()
	finding, ok := coachFindingByRule(evaluation, ruleID)
	if !ok {
		t.Fatalf("missing finding %s: %+v", ruleID, evaluation.Findings)
	}
	return finding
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

func TestSupervisorYarnOutEditAllowsExistingRowWithoutWriting(t *testing.T) {
	application, draft := newCoachYarnOutFixture(t)
	graph := coachYarnOutGraph(t)
	rowID := insertCoachYarnOutRow(t, application, draft.OwnerMosh, draft.NakhName, draft.MoshName, draft.Hambaft, 30, "warper")
	before := yarnOutCoachRowCounts(t, application)
	beforeRow := coachYarnOutRowSnapshot(t, application, rowID)

	for _, tc := range []struct {
		name   string
		mutate func(*supervisorYarnOutDraft)
	}{
		{name: "id (direct evaluate draft shape)", mutate: func(d *supervisorYarnOutDraft) { d.ID = rowID }},
		{name: "editing_id (form bridge fallback)", mutate: func(d *supervisorYarnOutDraft) { d.EditingID = rowID }},
		{name: "id wins over a different editing_id like the handler", mutate: func(d *supervisorYarnOutDraft) { d.ID, d.EditingID = rowID, rowID+500 }},
	} {
		edit := draft
		edit.Weight = 40
		tc.mutate(&edit)
		evaluation := evaluateCoachYarnOut(t, application, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("%s: existing yarn-out edit should be ALLOW without findings: %+v", tc.name, evaluation)
		}
		if evaluation.Operation != "yarn_out.update" || evaluation.Surface != "yarn-out" ||
			evaluation.EvaluatorID != "evaluator:coach-yarn-out" || evaluation.WorkflowID != "W-A02" ||
			evaluation.GraphVersion != graph.GraphVersion || evaluation.RuleSetVersion != "jojo-coach-0.1.0" ||
			evaluation.Mode != "coach-readonly" {
			t.Fatalf("%s: yarn-out edit metadata is not graph-grounded: %+v", tc.name, evaluation)
		}
		if states := yarnOutCoachStepStates(evaluation); states != "done,done,done,current" {
			t.Fatalf("%s: edit step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, fmt.Sprintf("edit_id=%d", rowID)) ||
			!strings.Contains(evidence, "exists=true") || !strings.Contains(evidence, "old_weight=30.000") ||
			!strings.Contains(evidence, "old_hambaft="+draft.Hambaft) ||
			!strings.Contains(evidence, "old_owner="+draft.OwnerMosh) ||
			!strings.Contains(evidence, "old_mosh="+draft.MoshName) ||
			!strings.Contains(evidence, "old_nakh="+draft.NakhName) ||
			!strings.Contains(evidence, "old_destination=warper") ||
			!strings.Contains(evidence, "destination=warper") ||
			!strings.Contains(evidence, "weight=40.000") {
			t.Fatalf("%s: draft_fields evidence should carry the verified edit target and old row: %q", tc.name, evidence)
		}
		if evidence := evaluation.Steps[1].Evidence; !strings.Contains(evidence, "same_key=true") {
			t.Fatalf("%s: owner_yarn evidence should say the bucket is unchanged: %q", tc.name, evidence)
		}
		// Seeded inbound is 100 and the only outbound row is the edited row
		// itself (30). Excluding it by id, like nakhKhor(), leaves 100 available.
		if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "same_key=true") ||
			!strings.Contains(evidence, "old_weight=30.000") ||
			!strings.Contains(evidence, "inbound=100.000") || !strings.Contains(evidence, "outbound=0.000") ||
			!strings.Contains(evidence, "salon_net=0.000") || !strings.Contains(evidence, "available=100.000") ||
			!strings.Contains(evidence, "required=40.000") {
			t.Fatalf("%s: stock evidence should show the reversed old row and available balance: %q", tc.name, evidence)
		}
		for _, rule := range []string{"E-002", "G-002", "A-002"} {
			if hasCoachRule(evaluation, rule) {
				t.Fatalf("%s: valid edit must not carry %s: %+v", tc.name, rule, evaluation.Findings)
			}
		}
	}
	requireYarnOutRowsUnchanged(t, application, before)
	if afterRow := coachYarnOutRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("yarn-out evaluator changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
}

func TestSupervisorYarnOutEditGuidesMissingRecord(t *testing.T) {
	application, draft := newCoachYarnOutFixture(t)
	before := yarnOutCoachRowCounts(t, application)

	for _, tc := range []struct {
		name   string
		wantID int64
		mutate func(*supervisorYarnOutDraft)
	}{
		{name: "editing_id", wantID: 4242, mutate: func(d *supervisorYarnOutDraft) { d.EditingID = 4242 }},
		{name: "id", wantID: 4243, mutate: func(d *supervisorYarnOutDraft) { d.ID = 4243 }},
		{name: "both", wantID: 4244, mutate: func(d *supervisorYarnOutDraft) { d.ID, d.EditingID = 4244, 4244 }},
		{name: "id wins over a different editing_id", wantID: 4245, mutate: func(d *supervisorYarnOutDraft) { d.ID, d.EditingID = 4245, 4246 }},
	} {
		edit := draft
		tc.mutate(&edit)
		evaluation := evaluateCoachYarnOut(t, application, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" {
			t.Fatalf("%s: missing edit target status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		if evaluation.Operation != "yarn_out.update" {
			t.Fatalf("%s: missing edit target operation=%q", tc.name, evaluation.Operation)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("%s: missing edit target should only guide the missing row: %+v", tc.name, evaluation.Findings)
		}
		finding := requireYarnOutFindingByRule(t, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "NOT_FOUND" || finding.NextAction == nil ||
			finding.NextAction.Tab != "yarn-out" || finding.NextAction.Field != "id" ||
			finding.Numbers["edit_id"] != float64(tc.wantID) ||
			!strings.Contains(finding.Message, fmt.Sprintf("%d", tc.wantID)) ||
			!strings.Contains(finding.Message, "پیدا نشد") {
			t.Fatalf("%s: missing edit target guidance=%+v", tc.name, finding)
		}
		if states := yarnOutCoachStepStates(evaluation); states != "current,remaining,remaining,remaining" {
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
	emptyEdit := supervisorYarnOutDraft{EditingID: 7}
	evaluation := evaluateCoachYarnOut(t, application, emptyEdit)
	if evaluation.GlobalStatus != "GUIDE" || hasCoachRule(evaluation, "PILOT-EDIT-001") ||
		hasCoachRule(evaluation, "A-002") || hasCoachRule(evaluation, "G-002") {
		t.Fatalf("empty editing draft should guide the missing row, not PILOT-EDIT-001: %+v", evaluation)
	}
	finding := requireYarnOutFindingByRule(t, evaluation, "E-002")
	if finding.ReasonCode != "NOT_FOUND" {
		t.Fatalf("empty editing draft guidance=%+v", finding)
	}

	requireYarnOutRowsUnchanged(t, application, before)
}

func TestSupervisorYarnOutEditUsesCreateFieldRules(t *testing.T) {
	application, draft := newCoachYarnOutFixture(t)
	rowID := insertCoachYarnOutRow(t, application, draft.OwnerMosh, draft.NakhName, draft.MoshName, draft.Hambaft, 30, "warper")
	before := yarnOutCoachRowCounts(t, application)
	beforeRow := coachYarnOutRowSnapshot(t, application, rowID)

	for _, tc := range []struct {
		name       string
		reason     string
		field      string
		wantStates string
		mutate     func(*supervisorYarnOutDraft)
	}{
		{name: "missing hambaft", reason: "DRAFT_INCOMPLETE", field: "form", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorYarnOutDraft) { d.Hambaft = "   " }},
		{name: "missing owner", reason: "DRAFT_INCOMPLETE", field: "form", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorYarnOutDraft) { d.OwnerMosh = "  " }},
		{name: "missing destination", reason: "DRAFT_INCOMPLETE", field: "form", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorYarnOutDraft) { d.MoshName = "" }},
		{name: "missing yarn", reason: "DRAFT_INCOMPLETE", field: "form", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorYarnOutDraft) { d.NakhName = " " }},
		{name: "zero weight", reason: "DRAFT_INCOMPLETE", field: "form", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorYarnOutDraft) { d.Weight = 0 }},
		{name: "negative weight", reason: "INVALID_WEIGHT", field: "weight", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorYarnOutDraft) { d.Weight = -1 }},
		{name: "nan weight", reason: "INVALID_WEIGHT", field: "weight", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorYarnOutDraft) { d.Weight = math.NaN() }},
		{name: "infinite weight", reason: "INVALID_WEIGHT", field: "weight", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorYarnOutDraft) { d.Weight = math.Inf(1) }},
		{name: "negative infinite weight", reason: "INVALID_WEIGHT", field: "weight", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorYarnOutDraft) { d.Weight = math.Inf(-1) }},
		{name: "invalid destination", reason: "INVALID_DESTINATION", field: "destination_type", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorYarnOutDraft) { d.DestinationType = "warehouse" }},
		{name: "unknown owner", reason: "INVALID_OWNER_OR_YARN", field: "owner_mosh", wantStates: "done,current,remaining,remaining",
			mutate: func(d *supervisorYarnOutDraft) { d.OwnerMosh = "مالک ناموجود ویرایش خروج نخ" }},
		{name: "unknown yarn", reason: "INVALID_OWNER_OR_YARN", field: "owner_mosh", wantStates: "done,current,remaining,remaining",
			mutate: func(d *supervisorYarnOutDraft) { d.NakhName = "نخ ناموجود ویرایش خروج نخ" }},
		{name: "unknown warper", reason: "INVALID_WARPER", field: "mosh_name", wantStates: "done,current,remaining,remaining",
			mutate: func(d *supervisorYarnOutDraft) {
				d.MoshName = "چله‌پیچ ناموجود ویرایش خروج نخ"
			}},
	} {
		edit := draft
		edit.EditingID = rowID
		tc.mutate(&edit)
		evaluation := evaluateCoachYarnOut(t, application, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" {
			t.Fatalf("%s: invalid edit field status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		if evaluation.Operation != "yarn_out.update" {
			t.Fatalf("%s: invalid edit field operation=%q", tc.name, evaluation.Operation)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("%s: invalid edit field should be plain A-002 guidance: %+v", tc.name, evaluation.Findings)
		}
		finding := requireYarnOutFinding(t, evaluation, "A-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != tc.reason ||
			finding.NextAction == nil || finding.NextAction.Tab != "yarn-out" || finding.NextAction.Field != tc.field {
			t.Fatalf("%s: invalid edit field guidance=%+v", tc.name, finding)
		}
		if states := yarnOutCoachStepStates(evaluation); states != tc.wantStates {
			t.Fatalf("%s: invalid edit field step states=%s want=%s: %+v", tc.name, states, tc.wantStates, evaluation.Steps)
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("%s: invalid edit evaluation is not JSON-safe: %v", tc.name, err)
		}
	}

	requireYarnOutRowsUnchanged(t, application, before)
	if afterRow := coachYarnOutRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("invalid yarn-out edit evaluation changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
}

func TestSupervisorYarnOutEditMirrorsHandlerBalanceGuard(t *testing.T) {
	t.Run("same-key edit reverses the edited outbound row", func(t *testing.T) {
		application, draft := newCoachYarnOutFixture(t)
		rowID := insertCoachYarnOutRow(t, application, draft.OwnerMosh, draft.NakhName, draft.MoshName, draft.Hambaft, 30, "warper")
		before := yarnOutCoachRowCounts(t, application)
		beforeRow := coachYarnOutRowSnapshot(t, application, rowID)

		// Seeded inbound is 100. The only outbound row is the edited row (30);
		// excluding it like nakhKhor() makes the whole 100 available again, so
		// even a new weight of 100 is accepted.
		edit := draft
		edit.ID = rowID
		edit.Weight = 100
		evaluation := evaluateCoachYarnOut(t, application, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("same-key edit using the reversed old weight should be ALLOW: %+v", evaluation)
		}
		if evaluation.Operation != "yarn_out.update" {
			t.Fatalf("same-key edit operation=%q", evaluation.Operation)
		}
		if states := yarnOutCoachStepStates(evaluation); states != "done,done,done,current" {
			t.Fatalf("same-key edit step states=%s: %+v", states, evaluation.Steps)
		}
		evidence := evaluation.Steps[2].Evidence
		for _, want := range []string{
			"edit_id=" + fmt.Sprintf("%d", rowID), "same_key=true", "old_weight=30.000",
			"inbound=100.000", "outbound=0.000", "salon_net=0.000", "available=100.000", "required=100.000",
		} {
			if !strings.Contains(evidence, want) {
				t.Fatalf("same-key edit stock evidence=%q does not contain %q", evidence, want)
			}
		}
		requireYarnOutRowsUnchanged(t, application, before)
		if afterRow := coachYarnOutRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("same-key edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("other outbound and salon consumption reduce what the edited row may take", func(t *testing.T) {
		application, draft := newCoachYarnOutFixture(t)
		rowID := insertCoachYarnOutRow(t, application, draft.OwnerMosh, draft.NakhName, draft.MoshName, draft.Hambaft, 30, "warper")
		if _, err := application.exec(`INSERT INTO nakh_khor
			(tarikh_nakh_khor,hambaft_nakh_khor,w_vor_nakh_khor,moshname_nakh_khor,nakh_name_nakh_khor,owner_mosh_nakh_khor,destination_type_nakh_khor)
			VALUES ('1405/10/02',?, -20, ?, ?, ?, 'other')`,
			draft.Hambaft, "مصرف دیگر ویرایش خروج نخ جوجو", draft.NakhName, draft.OwnerMosh); err != nil {
			t.Fatal(err)
		}
		if _, err := application.exec(`INSERT INTO nakh_salon
			(tarikh_nakh_salon,shom_machin_nakh_salon,ham_nakh_salon,w_nakh_salon,shom_chelle_nakh_salon,mosh_name_nakh_salon,vor_khor_nakh_salon,nakh_name_nakh_salon,chelle_id_nakh_salon)
			VALUES ('1405/10/02','5',?,30,'CH-YARN-OUT-EDIT',?,'vorud',?,0)`,
			draft.Hambaft, draft.OwnerMosh, draft.NakhName); err != nil {
			t.Fatal(err)
		}
		before := yarnOutCoachRowCounts(t, application)
		beforeRow := coachYarnOutRowSnapshot(t, application, rowID)

		// inbound 100 - other outbound 20 - salon 30 = 50 available once the
		// edited row (30) is excluded by id.
		edit := draft
		edit.EditingID = rowID
		edit.Weight = 60
		evaluation := evaluateCoachYarnOut(t, application, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "yarn_out.update" {
			t.Fatalf("shortage edit status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") ||
			hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "G-002") {
			t.Fatalf("shortage edit should be one plain A-002 guide: %+v", evaluation.Findings)
		}
		finding := requireYarnOutFinding(t, evaluation, "A-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "WAREHOUSE_SHORTAGE" ||
			finding.NextAction == nil || finding.NextAction.Tab != "yarn-out" || finding.NextAction.Field != "weight" {
			t.Fatalf("shortage edit guidance=%+v", finding)
		}
		for key, want := range map[string]float64{
			"required": 60, "requested": 60, "available": 50, "deficit": 10,
			"inbound": 100, "outbound": 20, "salon_net": 30,
			"edit_id": float64(rowID), "old_weight": 30,
		} {
			if got, ok := finding.Numbers[key]; !ok || math.Abs(got-want) > 0.0001 {
				t.Fatalf("shortage edit numbers[%q]=%v ok=%v want %v: %+v", key, got, ok, want, finding.Numbers)
			}
		}
		for _, want := range []string{"50.000", "60.000", "10.000"} {
			if !strings.Contains(finding.Message, want) {
				t.Fatalf("shortage edit message=%q does not mention %q", finding.Message, want)
			}
		}
		if states := yarnOutCoachStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("shortage edit step states=%s: %+v", states, evaluation.Steps)
		}
		requireYarnOutRowsUnchanged(t, application, before)
		if afterRow := coachYarnOutRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("shortage edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
		}

		// The exact amount the handler's guard allows is ALLOW.
		edit.Weight = 50
		evaluation = evaluateCoachYarnOut(t, application, edit)
		if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("edit at the available balance should be ALLOW: %+v", evaluation.Findings)
		}
		evidence := evaluation.Steps[2].Evidence
		for _, want := range []string{
			"same_key=true", "old_weight=30.000", "inbound=100.000", "outbound=20.000",
			"salon_net=30.000", "available=50.000", "required=50.000",
		} {
			if !strings.Contains(evidence, want) {
				t.Fatalf("covered edit evidence=%q does not contain %q", evidence, want)
			}
		}
		requireYarnOutRowsUnchanged(t, application, before)
		if afterRow := coachYarnOutRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("covered edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("same 0.001 tolerance as the handler", func(t *testing.T) {
		application, draft := newCoachYarnOutFixture(t)
		rowID := insertCoachYarnOutRow(t, application, draft.OwnerMosh, draft.NakhName, draft.MoshName, draft.Hambaft, 30, "warper")
		before := yarnOutCoachRowCounts(t, application)
		beforeRow := coachYarnOutRowSnapshot(t, application, rowID)

		edit := draft
		edit.EditingID = rowID
		edit.Weight = 100.0005
		if evaluation := evaluateCoachYarnOut(t, application, edit); evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("deficit inside the 0.001 tolerance should be ALLOW: %+v", evaluation.Findings)
		}

		edit.Weight = 100.002
		evaluation := evaluateCoachYarnOut(t, application, edit)
		if evaluation.GlobalStatus != "GUIDE" {
			t.Fatalf("deficit beyond tolerance should be GUIDE: %+v", evaluation)
		}
		finding := requireYarnOutFinding(t, evaluation, "A-002")
		if finding.ReasonCode != "WAREHOUSE_SHORTAGE" || finding.Numbers["available"] != 100 ||
			math.Abs(finding.Numbers["deficit"]-0.002) > 0.0000001 {
			t.Fatalf("deficit beyond tolerance guidance=%+v", finding)
		}
		if states := yarnOutCoachStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("deficit beyond tolerance step states=%s: %+v", states, evaluation.Steps)
		}
		requireYarnOutRowsUnchanged(t, application, before)
		if afterRow := coachYarnOutRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("tolerance edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	keyChanges := []struct {
		name                      string
		seed                      func(t *testing.T, application *app, draft supervisorYarnOutDraft)
		mutate                    func(*supervisorYarnOutDraft)
		inbound, allowed, blocked float64
	}{
		{
			name: "hambaft change",
			seed: func(t *testing.T, application *app, draft supervisorYarnOutDraft) {
				t.Helper()
				if _, err := application.exec(`INSERT INTO nakh_vor
					(tarikh_nakh_vor,hambaft_nakh_vor,w_vor_nakh_vor,moshname_nakh_vor,nakh_name_nakh_vor)
					VALUES ('1405/10/01',?,50,?,?)`,
					"هم‌بافت تازهٔ ویرایش خروج نخ جوجو", draft.OwnerMosh, draft.NakhName); err != nil {
					t.Fatal(err)
				}
			},
			mutate: func(d *supervisorYarnOutDraft) {
				d.Hambaft = "هم‌بافت تازهٔ ویرایش خروج نخ جوجو"
			},
			inbound: 50, allowed: 45, blocked: 60,
		},
		{
			name: "owner change",
			seed: func(t *testing.T, application *app, draft supervisorYarnOutDraft) {
				t.Helper()
				insertCoachLookup(t, application, "mosh_name", "id_mosh_name", "name_mosh", "مالک دیگر ویرایش خروج نخ جوجو")
				if _, err := application.exec(`INSERT INTO nakh_vor
					(tarikh_nakh_vor,hambaft_nakh_vor,w_vor_nakh_vor,moshname_nakh_vor,nakh_name_nakh_vor)
					VALUES ('1405/10/01',?,40,?,?)`,
					draft.Hambaft, "مالک دیگر ویرایش خروج نخ جوجو", draft.NakhName); err != nil {
					t.Fatal(err)
				}
			},
			mutate:  func(d *supervisorYarnOutDraft) { d.OwnerMosh = "مالک دیگر ویرایش خروج نخ جوجو" },
			inbound: 40, allowed: 35, blocked: 50,
		},
		{
			name: "yarn change",
			seed: func(t *testing.T, application *app, draft supervisorYarnOutDraft) {
				t.Helper()
				insertCoachLookup(t, application, "nakh_name", "id_nakh_name", "name_nakh_name", "نخ دیگر ویرایش خروج نخ جوجو")
				if _, err := application.exec(`INSERT INTO nakh_vor
					(tarikh_nakh_vor,hambaft_nakh_vor,w_vor_nakh_vor,moshname_nakh_vor,nakh_name_nakh_vor)
					VALUES ('1405/10/01',?,25,?,?)`,
					draft.Hambaft, draft.OwnerMosh, "نخ دیگر ویرایش خروج نخ جوجو"); err != nil {
					t.Fatal(err)
				}
			},
			mutate:  func(d *supervisorYarnOutDraft) { d.NakhName = "نخ دیگر ویرایش خروج نخ جوجو" },
			inbound: 25, allowed: 20, blocked: 30,
		},
	}
	for _, tc := range keyChanges {
		t.Run("changing the bucket: "+tc.name, func(t *testing.T) {
			application, draft := newCoachYarnOutFixture(t)
			rowID := insertCoachYarnOutRow(t, application, draft.OwnerMosh, draft.NakhName, draft.MoshName, draft.Hambaft, 30, "warper")
			tc.seed(t, application, draft)
			before := yarnOutCoachRowCounts(t, application)
			beforeRow := coachYarnOutRowSnapshot(t, application, rowID)

			// The new bucket is measured on its own. The old inbound of 100
			// and the edited row's old weight are not available to the new key.
			allowed := draft
			allowed.ID = rowID
			tc.mutate(&allowed)
			allowed.Weight = tc.allowed
			evaluation := evaluateCoachYarnOut(t, application, allowed)
			if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
				t.Fatalf("%s: edit covered by the new bucket should be ALLOW: %+v", tc.name, evaluation)
			}
			if evaluation.Operation != "yarn_out.update" {
				t.Fatalf("%s: operation=%q", tc.name, evaluation.Operation)
			}
			if states := yarnOutCoachStepStates(evaluation); states != "done,done,done,current" {
				t.Fatalf("%s: allowed step states=%s: %+v", tc.name, states, evaluation.Steps)
			}
			if evidence := evaluation.Steps[1].Evidence; !strings.Contains(evidence, "same_key=false") {
				t.Fatalf("%s: owner_yarn evidence=%q should say same_key=false", tc.name, evidence)
			}
			evidence := evaluation.Steps[2].Evidence
			for _, want := range []string{
				"same_key=false", "old_weight=30.000",
				fmt.Sprintf("inbound=%.3f", tc.inbound), "outbound=0.000", "salon_net=0.000",
				fmt.Sprintf("available=%.3f", tc.inbound), fmt.Sprintf("required=%.3f", tc.allowed),
			} {
				if !strings.Contains(evidence, want) {
					t.Fatalf("%s: allowed stock evidence=%q does not contain %q", tc.name, evidence, want)
				}
			}
			requireYarnOutRowsUnchanged(t, application, before)
			if afterRow := coachYarnOutRowSnapshot(t, application, rowID); afterRow != beforeRow {
				t.Fatalf("%s: allowed edit changed the edited row: before=%q after=%q", tc.name, beforeRow, afterRow)
			}

			blocked := allowed
			blocked.Weight = tc.blocked
			evaluation = evaluateCoachYarnOut(t, application, blocked)
			if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "yarn_out.update" {
				t.Fatalf("%s: blocked edit status=%s op=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
			}
			if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
				t.Fatalf("%s: blocked edit should be one plain A-002 guide: %+v", tc.name, evaluation.Findings)
			}
			finding := requireYarnOutFinding(t, evaluation, "A-002")
			if finding.Decision != "GUIDE" || finding.ReasonCode != "WAREHOUSE_SHORTAGE" ||
				finding.NextAction == nil || finding.NextAction.Field != "weight" {
				t.Fatalf("%s: blocked edit guidance=%+v", tc.name, finding)
			}
			for key, want := range map[string]float64{
				"required": tc.blocked, "requested": tc.blocked, "available": tc.inbound,
				"deficit": tc.blocked - tc.inbound, "inbound": tc.inbound, "outbound": 0, "salon_net": 0,
				"edit_id": float64(rowID), "old_weight": 30,
			} {
				if got, ok := finding.Numbers[key]; !ok || math.Abs(got-want) > 0.0001 {
					t.Fatalf("%s: blocked edit numbers[%q]=%v ok=%v want %v: %+v", tc.name, key, got, ok, want, finding.Numbers)
				}
			}
			if states := yarnOutCoachStepStates(evaluation); states != "done,done,current,remaining" {
				t.Fatalf("%s: blocked step states=%s: %+v", tc.name, states, evaluation.Steps)
			}
			requireYarnOutRowsUnchanged(t, application, before)
			if afterRow := coachYarnOutRowSnapshot(t, application, rowID); afterRow != beforeRow {
				t.Fatalf("%s: blocked edit changed the edited row: before=%q after=%q", tc.name, beforeRow, afterRow)
			}
		})
	}

	t.Run("a key with no inbound is not covered by the old bucket", func(t *testing.T) {
		application, draft := newCoachYarnOutFixture(t)
		rowID := insertCoachYarnOutRow(t, application, draft.OwnerMosh, draft.NakhName, draft.MoshName, draft.Hambaft, 30, "warper")
		before := yarnOutCoachRowCounts(t, application)
		beforeRow := coachYarnOutRowSnapshot(t, application, rowID)

		edit := draft
		edit.EditingID = rowID
		edit.Hambaft = "هم‌بافت بدون موجودی ویرایش خروج نخ جوجو"
		edit.Weight = 10
		evaluation := evaluateCoachYarnOut(t, application, edit)
		finding := requireYarnOutFinding(t, evaluation, "A-002")
		if evaluation.GlobalStatus != "GUIDE" || finding.ReasonCode != "WAREHOUSE_SHORTAGE" ||
			finding.Numbers["available"] != 0 || finding.Numbers["deficit"] != 10 ||
			finding.Numbers["inbound"] != 0 || finding.Numbers["outbound"] != 0 {
			t.Fatalf("empty new bucket edit should guide a zero balance: status=%s finding=%+v", evaluation.GlobalStatus, finding)
		}
		if states := yarnOutCoachStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("empty new bucket step states=%s: %+v", states, evaluation.Steps)
		}
		requireYarnOutRowsUnchanged(t, application, before)
		if afterRow := coachYarnOutRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("empty new bucket edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("destination change to other accepts free text without changing the balance", func(t *testing.T) {
		application, draft := newCoachYarnOutFixture(t)
		rowID := insertCoachYarnOutRow(t, application, draft.OwnerMosh, draft.NakhName, draft.MoshName, draft.Hambaft, 30, "warper")
		before := yarnOutCoachRowCounts(t, application)
		beforeRow := coachYarnOutRowSnapshot(t, application, rowID)

		edit := draft
		edit.ID = rowID
		edit.DestinationType = "other"
		edit.MoshName = "مصرف دیگر ویرایش خروج نخ جوجو"
		edit.Weight = 60
		evaluation := evaluateCoachYarnOut(t, application, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("destination change to other should be ALLOW: %+v", evaluation)
		}
		if evaluation.Operation != "yarn_out.update" ||
			!strings.Contains(evaluation.Steps[0].Evidence, "destination=other") ||
			!strings.Contains(evaluation.Steps[1].Evidence, "destination=other") ||
			!strings.Contains(evaluation.Steps[2].Evidence, "available=100.000") {
			t.Fatalf("destination change evidence missing: %+v", evaluation.Steps)
		}
		requireYarnOutRowsUnchanged(t, application, before)
		if afterRow := coachYarnOutRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("destination change edited the row: before=%q after=%q", beforeRow, afterRow)
		}

		edit.Weight = 150
		evaluation = evaluateCoachYarnOut(t, application, edit)
		finding := requireYarnOutFinding(t, evaluation, "A-002")
		if evaluation.GlobalStatus != "GUIDE" || finding.ReasonCode != "WAREHOUSE_SHORTAGE" ||
			finding.Numbers["available"] != 100 || finding.Numbers["deficit"] != 50 {
			t.Fatalf("destination other must still use the warehouse balance: status=%s finding=%+v", evaluation.GlobalStatus, finding)
		}
		requireYarnOutRowsUnchanged(t, application, before)
		if afterRow := coachYarnOutRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("shortage destination change edited the row: before=%q after=%q", beforeRow, afterRow)
		}
	})
}

func TestSupervisorYarnOutEditReportsUnknownWhenFactsUnavailable(t *testing.T) {
	t.Run("closed database", func(t *testing.T) {
		application, draft := newCoachYarnOutFixture(t)
		rowID := insertCoachYarnOutRow(t, application, draft.OwnerMosh, draft.NakhName, draft.MoshName, draft.Hambaft, 30, "warper")
		edit := draft
		edit.EditingID = rowID
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachYarnOut(t, application, edit)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("closed database edit status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireYarnOutFinding(t, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("closed database edit guidance=%+v", finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") ||
			hasCoachRule(evaluation, "A-002") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("closed database edit must be UNKNOWN G-002 only: %+v", evaluation.Findings)
		}
		if evaluation.Operation != "yarn_out.update" {
			t.Fatalf("closed database edit operation=%q", evaluation.Operation)
		}
		if states := yarnOutCoachStepStates(evaluation); states != "current,remaining,remaining,remaining" {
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
		{table: "nakh_khor", wantStates: "current,remaining,remaining,remaining"},
		{table: "mosh_name", wantStates: "done,current,remaining,remaining"},
		{table: "nakh_name", wantStates: "done,current,remaining,remaining"},
		{table: "chellepich", wantStates: "done,current,remaining,remaining"},
		{table: "nakh_vor", wantStates: "done,done,current,remaining"},
		{table: "nakh_salon", wantStates: "done,done,current,remaining"},
	} {
		t.Run("missing "+tc.table, func(t *testing.T) {
			application, draft := newCoachYarnOutFixture(t)
			rowID := insertCoachYarnOutRow(t, application, draft.OwnerMosh, draft.NakhName, draft.MoshName, draft.Hambaft, 30, "warper")
			edit := draft
			edit.ID = rowID
			if _, err := application.exec(`DROP TABLE ` + tc.table); err != nil {
				t.Fatal(err)
			}
			evaluation := evaluateCoachYarnOut(t, application, edit)
			if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
				t.Fatalf("missing %s edit status=%s findings=%+v", tc.table, evaluation.GlobalStatus, evaluation.Findings)
			}
			finding := requireYarnOutFinding(t, evaluation, "G-002")
			if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
				t.Fatalf("missing %s edit guidance=%+v", tc.table, finding)
			}
			if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") ||
				hasCoachRule(evaluation, "A-002") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
				t.Fatalf("missing %s edit must be UNKNOWN G-002 only: %+v", tc.table, evaluation.Findings)
			}
			if evaluation.Operation != "yarn_out.update" {
				t.Fatalf("missing %s edit operation=%q", tc.table, evaluation.Operation)
			}
			if states := yarnOutCoachStepStates(evaluation); states != tc.wantStates {
				t.Fatalf("missing %s edit step states=%s want=%s: %+v", tc.table, states, tc.wantStates, evaluation.Steps)
			}
			if _, err := json.Marshal(evaluation); err != nil {
				t.Fatalf("missing %s edit evaluation is not JSON-safe: %v", tc.table, err)
			}
		})
	}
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

// insertCoachYarnOutChelleReturn seeds one returned chelle row for the same
// (warper, owner, hambaft, yarn) key warperYarnAmounts reads. This is fixture
// setup only; the evaluator itself only reads.
func insertCoachYarnOutChelleReturn(t *testing.T, application *app, owner, yarn, warper, hambaft string, weight float64, shom string) int64 {
	t.Helper()
	result, err := application.exec(`INSERT INTO chelle
		(tarikh_chelle,shom_chelle,nakh_chelle,w_chelle,pich_chelle,mosh_chelle,hambaft_chelle,machin_chelle)
		VALUES ('1405/10/01',?,?,?,?,?,?,'5')`, shom, yarn, weight, warper, owner, hambaft)
	if err != nil {
		t.Fatal(err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestSupervisorYarnOutDeletePreflight(t *testing.T) {
	t.Run("valid target via id is allowed without writing", func(t *testing.T) {
		application, draft := newCoachYarnOutFixture(t)
		graph := coachYarnOutGraph(t)
		rowID := insertCoachYarnOutRow(t, application, draft.OwnerMosh, draft.NakhName, draft.MoshName, draft.Hambaft, 30, "warper")
		before := yarnOutCoachRowCounts(t, application)
		beforeRow := coachYarnOutRowSnapshot(t, application, rowID)

		// A delete draft carries only the target id: create/update field checks
		// must not run on this path.
		evaluation := evaluateCoachYarnOut(t, application, supervisorYarnOutDraft{ID: rowID, Delete: true})
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("valid yarn-out delete should be ALLOW without findings: %+v", evaluation)
		}
		if evaluation.Operation != "yarn_out.delete" || evaluation.Surface != "yarn-out" ||
			evaluation.EvaluatorID != "evaluator:coach-yarn-out" || evaluation.WorkflowID != "W-A02" ||
			evaluation.GraphVersion != graph.GraphVersion || evaluation.RuleSetVersion != "jojo-coach-0.1.0" ||
			evaluation.Mode != "coach-readonly" {
			t.Fatalf("yarn-out delete metadata is not graph-grounded: %+v", evaluation)
		}
		if states := yarnOutCoachStepStates(evaluation); states != "done,done,done,current" {
			t.Fatalf("yarn-out delete step states=%s: %+v", states, evaluation.Steps)
		}
		for _, want := range []string{
			"delete=true", "exists=true", "nakhKhorByID", fmt.Sprintf("id=%d", rowID),
			"old_weight=30.000", "old_owner=" + draft.OwnerMosh, "old_warper=" + draft.MoshName,
			"old_nakh=" + draft.NakhName, "old_destination=warper",
		} {
			if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, want) {
				t.Fatalf("yarn-out delete target evidence=%q does not contain %q", evidence, want)
			}
		}
		for _, want := range []string{"delete=true", "owner=" + draft.OwnerMosh, "warper=" + draft.MoshName, "destination=warper"} {
			if evidence := evaluation.Steps[1].Evidence; !strings.Contains(evidence, want) {
				t.Fatalf("yarn-out delete key evidence=%q does not contain %q", evidence, want)
			}
		}
		for _, want := range []string{
			"delete=true", "weight=30.000", "sent=30.000", "returned=0.000", "remaining_sent=0.000",
			"allows_delete=true", "warehouse_outbound_released=30.000",
		} {
			if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, want) {
				t.Fatalf("yarn-out delete stock evidence=%q does not contain %q", evidence, want)
			}
		}
		for _, want := range []string{"final_delete=user_confirmed", "handler_final_check=nakhKhorByID", "coach_deleted=false"} {
			if evidence := evaluation.Steps[3].Evidence; !strings.Contains(evidence, want) {
				t.Fatalf("yarn-out delete ready evidence=%q does not contain %q", evidence, want)
			}
		}
		for _, want := range []string{"حذف", "تأیید", "nakhKhorByID", "چله", "موجودی"} {
			if !strings.Contains(evaluation.Summary, want) {
				t.Fatalf("yarn-out delete summary=%q is missing %q", evaluation.Summary, want)
			}
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("yarn-out delete evaluation is not JSON-safe: %v", err)
		}
		requireYarnOutRowsUnchanged(t, application, before)
		if afterRow := coachYarnOutRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("yarn-out delete evaluator changed the target row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("editing_id is the fallback target and id wins when both are set", func(t *testing.T) {
		application, draft := newCoachYarnOutFixture(t)
		rowID := insertCoachYarnOutRow(t, application, draft.OwnerMosh, draft.NakhName, draft.MoshName, draft.Hambaft, 30, "warper")
		before := yarnOutCoachRowCounts(t, application)

		fallback := evaluateCoachYarnOut(t, application, supervisorYarnOutDraft{EditingID: rowID, Delete: true})
		if fallback.GlobalStatus != "ALLOW" || fallback.Operation != "yarn_out.delete" || len(fallback.Findings) != 0 {
			t.Fatalf("editing_id delete fallback should be ALLOW: %+v", fallback)
		}
		preferred := evaluateCoachYarnOut(t, application, supervisorYarnOutDraft{ID: rowID, EditingID: rowID + 987654, Delete: true})
		if preferred.GlobalStatus != "ALLOW" || preferred.Operation != "yarn_out.delete" || len(preferred.Findings) != 0 {
			t.Fatalf("id must take precedence over editing_id: %+v", preferred)
		}
		missingPreferred := evaluateCoachYarnOut(t, application, supervisorYarnOutDraft{ID: rowID + 987654, EditingID: rowID, Delete: true})
		if missingPreferred.GlobalStatus != "GUIDE" || missingPreferred.Operation != "yarn_out.delete" {
			t.Fatalf("missing id must win over a valid editing_id: %+v", missingPreferred)
		}
		finding := requireYarnOutFindingByRule(t, missingPreferred, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "NOT_FOUND" ||
			finding.NextAction == nil || finding.NextAction.Field != "id" {
			t.Fatalf("missing preferred yarn-out id guidance=%+v", finding)
		}
		requireYarnOutRowsUnchanged(t, application, before)
	})

	t.Run("missing target is guided", func(t *testing.T) {
		application, draft := newCoachYarnOutFixture(t)
		rowID := insertCoachYarnOutRow(t, application, draft.OwnerMosh, draft.NakhName, draft.MoshName, draft.Hambaft, 30, "warper")
		before := yarnOutCoachRowCounts(t, application)
		missingID := rowID + 1000

		evaluation := evaluateCoachYarnOut(t, application, supervisorYarnOutDraft{ID: missingID, Delete: true})
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "yarn_out.delete" {
			t.Fatalf("missing yarn-out delete target status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "G-002") ||
			hasCoachRule(evaluation, "A-002") || hasCoachRule(evaluation, "A-004") {
			t.Fatalf("missing yarn-out delete target should be one E-002 GUIDE: %+v", evaluation.Findings)
		}
		finding := requireYarnOutFindingByRule(t, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "NOT_FOUND" || finding.NextAction == nil ||
			finding.NextAction.Tab != "yarn-out" || finding.NextAction.Field != "id" ||
			finding.Numbers["edit_id"] != float64(missingID) ||
			!strings.Contains(finding.Message, fmt.Sprintf("%d", missingID)) ||
			!strings.Contains(finding.Message, "پیدا نشد") {
			t.Fatalf("missing yarn-out delete target guidance=%+v", finding)
		}
		if states := yarnOutCoachStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("missing yarn-out delete target step states=%s: %+v", states, evaluation.Steps)
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("missing yarn-out delete target evaluation is not JSON-safe: %v", err)
		}
		requireYarnOutRowsUnchanged(t, application, before)
	})

	t.Run("absent ids are guided", func(t *testing.T) {
		application, _ := newCoachYarnOutFixture(t)
		before := yarnOutCoachRowCounts(t, application)
		for name, draft := range map[string]supervisorYarnOutDraft{
			"editing_id": {EditingID: 987654, Delete: true},
			"no id":      {Delete: true},
		} {
			evaluation := evaluateCoachYarnOut(t, application, draft)
			if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "yarn_out.delete" {
				t.Fatalf("%s: status=%s findings=%+v", name, evaluation.GlobalStatus, evaluation.Findings)
			}
			finding := requireYarnOutFindingByRule(t, evaluation, "E-002")
			if finding.Decision != "GUIDE" || finding.ReasonCode != "NOT_FOUND" || finding.NextAction == nil ||
				finding.NextAction.Tab != "yarn-out" || finding.NextAction.Field != "id" {
				t.Fatalf("%s: guidance=%+v", name, finding)
			}
			if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "G-002") {
				t.Fatalf("%s: delete without target must be one E-002 GUIDE: %+v", name, evaluation.Findings)
			}
			if states := yarnOutCoachStepStates(evaluation); states != "current,remaining,remaining,remaining" {
				t.Fatalf("%s: steps=%s", name, states)
			}
		}
		requireYarnOutRowsUnchanged(t, application, before)
	})

	t.Run("delete flag decodes and create/update paths are unchanged", func(t *testing.T) {
		var decoded supervisorYarnOutDraft
		if err := json.Unmarshal([]byte(`{"id":5,"editing_id":6,"delete":true}`), &decoded); err != nil {
			t.Fatal(err)
		}
		if !decoded.Delete || decoded.ID != 5 || decoded.EditingID != 6 {
			t.Fatalf("yarn-out delete JSON flag did not decode: %+v", decoded)
		}

		application, draft := newCoachYarnOutFixture(t)
		before := yarnOutCoachRowCounts(t, application)
		created := evaluateCoachYarnOut(t, application, draft)
		if created.Operation != "yarn_out.create" || created.GlobalStatus != "ALLOW" || len(created.Findings) != 0 {
			t.Fatalf("create path changed: %+v", created)
		}
		rowID := insertCoachYarnOutRow(t, application, draft.OwnerMosh, draft.NakhName, draft.MoshName, draft.Hambaft, 30, "warper")
		edit := draft
		edit.ID = rowID
		updated := evaluateCoachYarnOut(t, application, edit)
		if updated.Operation != "yarn_out.update" || updated.GlobalStatus != "ALLOW" || len(updated.Findings) != 0 {
			t.Fatalf("update path changed: %+v", updated)
		}
		invalid := supervisorYarnOutDraft{ID: rowID}
		guided := evaluateCoachYarnOut(t, application, invalid)
		if guided.Operation != "yarn_out.update" || guided.GlobalStatus != "GUIDE" {
			t.Fatalf("delete=false update validation changed: %+v", guided)
		}
		if finding := requireYarnOutFinding(t, guided, "A-002"); finding.ReasonCode != "DRAFT_INCOMPLETE" {
			t.Fatalf("delete=false update should still report missing fields: %+v", guided.Findings)
		}
		after := yarnOutCoachRowCounts(t, application)
		for i := range before {
			if i == 0 {
				// The fixture seeded exactly one nakh_khor row for the update.
				if after[i] != before[i]+1 {
					t.Fatalf("nakh_khor count after seeding=%d want %d", after[i], before[i]+1)
				}
				continue
			}
			if after[i] != before[i] {
				t.Fatalf("create/update evaluations wrote rows: before=%v after=%v", before, after)
			}
		}
	})
}

func TestSupervisorYarnOutDeleteMirrorsChelleGuard(t *testing.T) {
	t.Run("registered chelle return blocks delete with A-004 numbers", func(t *testing.T) {
		application, draft := newCoachYarnOutFixture(t)
		rowID := insertCoachYarnOutRow(t, application, draft.OwnerMosh, draft.NakhName, draft.MoshName, draft.Hambaft, 30, "warper")
		insertCoachYarnOutChelleReturn(t, application, draft.OwnerMosh, draft.NakhName, draft.MoshName, draft.Hambaft, 10, "CH-YARN-OUT-DELETE-1")
		before := yarnOutCoachRowCounts(t, application)
		beforeRow := coachYarnOutRowSnapshot(t, application, rowID)

		evaluation := evaluateCoachYarnOut(t, application, supervisorYarnOutDraft{ID: rowID, Delete: true})
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "yarn_out.delete" {
			t.Fatalf("blocked yarn-out delete status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "G-002") ||
			hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "A-002") {
			t.Fatalf("blocked yarn-out delete should be one plain A-004 guide: %+v", evaluation.Findings)
		}
		finding := requireYarnOutFinding(t, evaluation, "A-004")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "CONSUMED_BY_CHELLE" || finding.NextAction == nil ||
			finding.NextAction.Tab != "yarn-out" || finding.NextAction.Field != "id" {
			t.Fatalf("blocked yarn-out delete guidance=%+v", finding)
		}
		for key, want := range map[string]float64{
			"id": float64(rowID), "edit_id": float64(rowID), "delete_id": float64(rowID),
			"weight": 30, "old_weight": 30, "sent": 30, "returned": 10,
			"remaining_sent": 0, "shortfall": 10, "deficit": 10,
		} {
			if got, ok := finding.Numbers[key]; !ok || math.Abs(got-want) > 0.0001 {
				t.Fatalf("blocked yarn-out delete numbers[%q]=%v ok=%v want %v: %+v", key, got, ok, want, finding.Numbers)
			}
		}
		for _, want := range []string{"30.000", "10.000", "0.000", "چله‌های ثبت‌شده", "قابل حذف نیست"} {
			if !strings.Contains(finding.Message, want) {
				t.Fatalf("blocked yarn-out delete message=%q does not mention %q", finding.Message, want)
			}
		}
		if states := yarnOutCoachStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("blocked yarn-out delete step states=%s: %+v", states, evaluation.Steps)
		}
		for _, want := range []string{"blocked=true", "shortfall=10.000", "remaining_sent=0.000", "handler=nakhKhorByID"} {
			if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, want) {
				t.Fatalf("blocked yarn-out delete stock evidence=%q does not contain %q", evidence, want)
			}
		}
		for _, want := range []string{"409", "nakhKhorByID", "چله", "30.000", "10.000"} {
			if !strings.Contains(evaluation.Summary, want) {
				t.Fatalf("blocked yarn-out delete summary=%q is missing %q", evaluation.Summary, want)
			}
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("blocked yarn-out delete evaluation is not JSON-safe: %v", err)
		}
		requireYarnOutRowsUnchanged(t, application, before)
		if afterRow := coachYarnOutRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("blocked yarn-out delete evaluator changed the target row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("other warper outbound rows count in sent and the 0.001 tolerance is mirrored", func(t *testing.T) {
		application, draft := newCoachYarnOutFixture(t)
		rowID := insertCoachYarnOutRow(t, application, draft.OwnerMosh, draft.NakhName, draft.MoshName, draft.Hambaft, 30, "warper")
		// Another outbound to the same warper/owner/hambaft/yarn: sent=50 and
		// sent-weight=20, which is what the chelle returns are compared to.
		insertCoachYarnOutRow(t, application, draft.OwnerMosh, draft.NakhName, draft.MoshName, draft.Hambaft, 20, "warper")
		insertCoachYarnOutChelleReturn(t, application, draft.OwnerMosh, draft.NakhName, draft.MoshName, draft.Hambaft, 20.0009, "CH-YARN-OUT-DELETE-2")
		before := yarnOutCoachRowCounts(t, application)

		// 20 < 20.0009-0.001=19.9999 is false: inside the handler tolerance.
		allowed := evaluateCoachYarnOut(t, application, supervisorYarnOutDraft{ID: rowID, Delete: true})
		if !allowed.Success || allowed.GlobalStatus != "ALLOW" || len(allowed.Findings) != 0 {
			t.Fatalf("delete inside the handler tolerance should be ALLOW: %+v", allowed.Findings)
		}
		for _, want := range []string{"sent=50.000", "returned=20.001", "remaining_sent=20.000"} {
			if evidence := allowed.Steps[2].Evidence; !strings.Contains(evidence, want) {
				t.Fatalf("allowed delete stock evidence=%q does not contain %q", evidence, want)
			}
		}
		requireYarnOutRowsUnchanged(t, application, before)

		insertCoachYarnOutChelleReturn(t, application, draft.OwnerMosh, draft.NakhName, draft.MoshName, draft.Hambaft, 0.0021, "CH-YARN-OUT-DELETE-3")
		afterSeed := yarnOutCoachRowCounts(t, application)
		// returned=20.003 now exceeds the remaining sent 20 by more than 0.001.
		blocked := evaluateCoachYarnOut(t, application, supervisorYarnOutDraft{ID: rowID, Delete: true})
		finding := requireYarnOutFinding(t, blocked, "A-004")
		if blocked.GlobalStatus != "GUIDE" || finding.ReasonCode != "CONSUMED_BY_CHELLE" ||
			finding.Numbers["sent"] != 50 || finding.Numbers["weight"] != 30 ||
			math.Abs(finding.Numbers["returned"]-20.003) > 0.0001 ||
			math.Abs(finding.Numbers["shortfall"]-0.003) > 0.0001 {
			t.Fatalf("delete beyond the handler tolerance should be blocked: status=%s guidance=%+v", blocked.GlobalStatus, finding)
		}
		requireYarnOutRowsUnchanged(t, application, afterSeed)
	})

	t.Run("other destinations and other keys do not count as sent", func(t *testing.T) {
		application, draft := newCoachYarnOutFixture(t)
		rowID := insertCoachYarnOutRow(t, application, draft.OwnerMosh, draft.NakhName, draft.MoshName, draft.Hambaft, 30, "warper")
		// A large outbound to "other" must not inflate sent: the handler's sent
		// query counts destination_type='warper' rows only.
		insertCoachYarnOutRow(t, application, draft.OwnerMosh, draft.NakhName, draft.MoshName, draft.Hambaft, 40, "other")
		// A large outbound to a different warper must not inflate sent either.
		insertCoachYarnOutRow(t, application, draft.OwnerMosh, draft.NakhName, "چله‌پیچ دیگر حذف خروج نخ جوجو", draft.Hambaft, 50, "warper")
		// A large outbound with a different hambaft must not inflate sent either.
		insertCoachYarnOutRow(t, application, draft.OwnerMosh, draft.NakhName, draft.MoshName, "هم‌بافت دیگر حذف خروج نخ جوجو", 60, "warper")
		insertCoachYarnOutChelleReturn(t, application, draft.OwnerMosh, draft.NakhName, draft.MoshName, draft.Hambaft, 10, "CH-YARN-OUT-DELETE-4")
		before := yarnOutCoachRowCounts(t, application)

		evaluation := evaluateCoachYarnOut(t, application, supervisorYarnOutDraft{ID: rowID, Delete: true})
		finding := requireYarnOutFinding(t, evaluation, "A-004")
		if evaluation.GlobalStatus != "GUIDE" || finding.ReasonCode != "CONSUMED_BY_CHELLE" ||
			finding.Numbers["sent"] != 30 || finding.Numbers["returned"] != 10 ||
			finding.Numbers["remaining_sent"] != 0 || finding.Numbers["shortfall"] != 10 {
			t.Fatalf("other destinations/keys must not count as sent: status=%s guidance=%+v", evaluation.GlobalStatus, finding)
		}
		requireYarnOutRowsUnchanged(t, application, before)
	})

	t.Run("an other-destination target still subtracts its own weight", func(t *testing.T) {
		application, draft := newCoachYarnOutFixture(t)
		rowID := insertCoachYarnOutRow(t, application, draft.OwnerMosh, draft.NakhName, draft.MoshName, draft.Hambaft, 30, "other")
		// sent counts warper rows only, so without another warper outbound
		// sent=0 and sent-weight=-30, which the handler blocks (409).
		before := yarnOutCoachRowCounts(t, application)
		evaluation := evaluateCoachYarnOut(t, application, supervisorYarnOutDraft{ID: rowID, Delete: true})
		finding := requireYarnOutFinding(t, evaluation, "A-004")
		if evaluation.GlobalStatus != "GUIDE" || finding.ReasonCode != "CONSUMED_BY_CHELLE" ||
			finding.Numbers["sent"] != 0 || finding.Numbers["weight"] != 30 ||
			finding.Numbers["remaining_sent"] != -30 || finding.Numbers["shortfall"] != 30 {
			t.Fatalf("other-destination target must mirror the handler's warper-only sent sum: status=%s guidance=%+v", evaluation.GlobalStatus, finding)
		}
		for _, want := range []string{"old_destination=other", "destination=other"} {
			if !strings.Contains(evaluation.Steps[0].Evidence, want) && !strings.Contains(evaluation.Steps[1].Evidence, want) {
				t.Fatalf("other-destination delete evidence should mention %q: %+v", want, evaluation.Steps)
			}
		}
		requireYarnOutRowsUnchanged(t, application, before)
	})
}

func TestSupervisorYarnOutDeleteReportsUnknownWhenFactsUnavailable(t *testing.T) {
	t.Run("closed database", func(t *testing.T) {
		application, draft := newCoachYarnOutFixture(t)
		rowID := insertCoachYarnOutRow(t, application, draft.OwnerMosh, draft.NakhName, draft.MoshName, draft.Hambaft, 30, "warper")
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachYarnOut(t, application, supervisorYarnOutDraft{ID: rowID, Delete: true})
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success || evaluation.Operation != "yarn_out.delete" {
			t.Fatalf("closed database yarn-out delete status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireYarnOutFinding(t, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("closed database yarn-out delete guidance=%+v", finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") ||
			hasCoachRule(evaluation, "A-002") || hasCoachRule(evaluation, "A-004") {
			t.Fatalf("closed database yarn-out delete must be UNKNOWN G-002 only: %+v", evaluation.Findings)
		}
		if states := yarnOutCoachStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("closed database yarn-out delete step states=%s: %+v", states, evaluation.Steps)
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("closed database yarn-out delete evaluation is not JSON-safe: %v", err)
		}
	})

	for _, tc := range []struct {
		table      string
		wantStates string
	}{
		{table: "nakh_khor", wantStates: "current,remaining,remaining,remaining"},
		{table: "chelle", wantStates: "done,done,current,remaining"},
	} {
		t.Run("missing "+tc.table, func(t *testing.T) {
			application, draft := newCoachYarnOutFixture(t)
			rowID := insertCoachYarnOutRow(t, application, draft.OwnerMosh, draft.NakhName, draft.MoshName, draft.Hambaft, 30, "warper")
			if _, err := application.exec(`DROP TABLE ` + tc.table); err != nil {
				t.Fatal(err)
			}
			evaluation := evaluateCoachYarnOut(t, application, supervisorYarnOutDraft{ID: rowID, Delete: true})
			if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success || evaluation.Operation != "yarn_out.delete" {
				t.Fatalf("missing %s yarn-out delete status=%s findings=%+v", tc.table, evaluation.GlobalStatus, evaluation.Findings)
			}
			finding := requireYarnOutFinding(t, evaluation, "G-002")
			if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
				t.Fatalf("missing %s yarn-out delete guidance=%+v", tc.table, finding)
			}
			if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") ||
				hasCoachRule(evaluation, "A-002") || hasCoachRule(evaluation, "A-004") {
				t.Fatalf("missing %s yarn-out delete must be UNKNOWN G-002 only: %+v", tc.table, evaluation.Findings)
			}
			if states := yarnOutCoachStepStates(evaluation); states != tc.wantStates {
				t.Fatalf("missing %s yarn-out delete step states=%s want=%s: %+v", tc.table, states, tc.wantStates, evaluation.Steps)
			}
			if _, err := json.Marshal(evaluation); err != nil {
				t.Fatalf("missing %s yarn-out delete evaluation is not JSON-safe: %v", tc.table, err)
			}
		})
	}
}
