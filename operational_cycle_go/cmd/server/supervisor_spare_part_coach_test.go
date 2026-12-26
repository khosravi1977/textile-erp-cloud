package main

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"

	"textile-operational-cycle/internal/supervisorgraph"
)

func coachSparePartGraph(t *testing.T) *supervisorgraph.Graph {
	t.Helper()
	graph, err := supervisorgraph.Load()
	if err != nil {
		t.Fatal(err)
	}
	return graph
}

func newCoachSparePartFixture(t *testing.T) (*app, supervisorSparePartDraft) {
	t.Helper()
	application, _, _ := newSupervisorSalonTestApp(t)
	draft := supervisorSparePartDraft{
		PartName:        "بلبرینگ جوجو-انبار قطعات",
		PartNumber:      "JOJO-SP-6204",
		Quantity:        5,
		ConditionStatus: "سالم",
		VendorName:      "تأمین‌کنندهٔ آزمایشی جوجو",
		Description:     "توضیح آزمایشی قطعه",
	}
	return application, draft
}

func newCoachSparePartEditFixture(t *testing.T) (*app, *supervisorgraph.Graph, supervisorSparePartDraft, int64, int64) {
	t.Helper()
	application, draft := newCoachSparePartFixture(t)
	graph := coachSparePartGraph(t)
	partID := insertCoachLookup(t, application, "spare_part", "id_spare_part", "name_spare_part", draft.PartName)
	result, err := application.exec(
		`INSERT INTO spare_parts_inventory (spare_part_id, part_name, part_number, quantity, condition_status, vendor_name, description) VALUES (?,?,?,?,?,?,?)`,
		partID, draft.PartName, draft.PartNumber, int64(draft.Quantity), draft.ConditionStatus, draft.VendorName, draft.Description)
	if err != nil {
		t.Fatal(err)
	}
	inventoryID, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	draft.ID = inventoryID
	draft.SparePartID = partID
	return application, graph, draft, partID, inventoryID
}

func coachSparePartRowCounts(t *testing.T, application *app) []int {
	t.Helper()
	tables := []string{"spare_part", "spare_parts_inventory", "machinery_service"}
	counts := make([]int, len(tables))
	for i, table := range tables {
		counts[i] = rowCount(t, application, table)
	}
	return counts
}

func requireCoachSparePartRowsUnchanged(t *testing.T, application *app, before []int) {
	t.Helper()
	after := coachSparePartRowCounts(t, application)
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("spare-part evaluator wrote rows: before=%v after=%v", before, after)
		}
	}
}

func coachSparePartInventorySnapshot(t *testing.T, application *app, inventoryID int64) string {
	t.Helper()
	var partID, quantity int64
	var partName, partNumber, condition, vendor, description string
	err := application.queryRow(
		`SELECT COALESCE(spare_part_id,0), COALESCE(part_name,''), COALESCE(part_number,''), COALESCE(quantity,0), COALESCE(condition_status,''), COALESCE(vendor_name,''), COALESCE(description,'') FROM spare_parts_inventory WHERE id_spare_inventory=?`,
		inventoryID).Scan(&partID, &partName, &partNumber, &quantity, &condition, &vendor, &description)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("spare_part_id=%d part_name=%s part_number=%s quantity=%d condition_status=%s vendor_name=%s description=%s",
		partID, partName, partNumber, quantity, condition, vendor, description)
}

func coachSparePartStepStates(evaluation supervisorEvaluation) string {
	states := make([]string, 0, len(evaluation.Steps))
	for _, step := range evaluation.Steps {
		states = append(states, step.State)
	}
	return strings.Join(states, ",")
}

func requireCoachSparePartFinding(t *testing.T, graph *supervisorgraph.Graph, evaluation supervisorEvaluation, ruleID string) supervisorSalonNumber {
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

func evaluateCoachSparePart(t *testing.T, application *app, graph *supervisorgraph.Graph, draft supervisorSparePartDraft) supervisorEvaluation {
	t.Helper()
	return application.evaluateSupervisorSparePart(graph, draft)
}

func TestSupervisorSparePartDraftJSONFieldNames(t *testing.T) {
	var draft supervisorSparePartDraft
	raw := `{"id":11,"editing_id":12,"spare_part_id":13,"part_name":"بلبرینگ آزمایشی","part_number":"PN-14","quantity":15,"condition_status":"دست دوم","vendor_name":"تأمین‌کنندهٔ آزمایشی","description":"توضیح آزمایشی"}`
	if err := json.Unmarshal([]byte(raw), &draft); err != nil {
		t.Fatal(err)
	}
	if draft.ID != 11 || draft.EditingID != 12 || draft.SparePartID != 13 ||
		draft.PartName != "بلبرینگ آزمایشی" || draft.PartNumber != "PN-14" || draft.Quantity != 15 ||
		draft.ConditionStatus != "دست دوم" || draft.VendorName != "تأمین‌کنندهٔ آزمایشی" ||
		draft.Description != "توضیح آزمایشی" {
		t.Fatalf("draft JSON fields do not match the form names: %+v", draft)
	}
}

func TestSupervisorSparePartReadyDraftAllowsWithoutWriting(t *testing.T) {
	application, draft := newCoachSparePartFixture(t)
	graph := coachSparePartGraph(t)
	for _, ruleID := range []string{"E-002", "G-002", "PILOT-EDIT-001"} {
		if !graph.HasActiveRule("evaluator:coach-spare-part", ruleID) {
			t.Fatalf("spare-part evaluator is missing active rule %s", ruleID)
		}
	}
	before := coachSparePartRowCounts(t, application)

	evaluation := evaluateCoachSparePart(t, application, graph, draft)
	if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("ready spare-part draft should be ALLOW without findings: %+v", evaluation)
	}
	if evaluation.Operation != "spare_part.create" || evaluation.Surface != "spare-parts" ||
		evaluation.EvaluatorID != "evaluator:coach-spare-part" || evaluation.WorkflowID != "W-S04" ||
		evaluation.GraphVersion != graph.GraphVersion || evaluation.RuleSetVersion != "jojo-coach-0.1.0" ||
		evaluation.Mode != "coach-readonly" {
		t.Fatalf("spare-part coach metadata is not graph-grounded: %+v", evaluation)
	}
	graphSteps := graph.StepsForWorkflow("W-S04")
	if len(evaluation.Steps) != 4 || len(graphSteps) != 4 {
		t.Fatalf("spare-part steps=%+v want the four graph steps=%+v", evaluation.Steps, graphSteps)
	}
	for i, step := range graphSteps {
		if evaluation.Steps[i].Key != step.Key || evaluation.Steps[i].Label != step.Label {
			t.Fatalf("step %d=%+v does not match graph step %+v", i, evaluation.Steps[i], step)
		}
	}
	if states := coachSparePartStepStates(evaluation); states != "done,done,done,current" {
		t.Fatalf("ready spare-part step states=%s, want done,done,done,current: %+v", states, evaluation.Steps)
	}
	for i := 0; i < 3; i++ {
		if evaluation.Steps[i].State != "done" || evaluation.Steps[i].Evidence == "" {
			t.Fatalf("spare-part step %s should be done with evidence: %+v", evaluation.Steps[i].Key, evaluation.Steps[i])
		}
	}
	if !strings.Contains(evaluation.Steps[0].Evidence, "part_name=") ||
		!strings.Contains(evaluation.Steps[0].Evidence, "part_number=") ||
		!strings.Contains(evaluation.Steps[0].Evidence, "condition_status=سالم") {
		t.Fatalf("draft_fields evidence should name the validated fields: %q", evaluation.Steps[0].Evidence)
	}
	if !strings.Contains(evaluation.Steps[1].Evidence, "quantity=5") {
		t.Fatalf("quantity evidence should show the validated quantity: %q", evaluation.Steps[1].Evidence)
	}
	if !strings.Contains(evaluation.Steps[2].Evidence, "existing=false") {
		t.Fatalf("part evidence should show that this is a new spare_part: %q", evaluation.Steps[2].Evidence)
	}
	if _, err := json.Marshal(evaluation); err != nil {
		t.Fatalf("ready spare-part evaluation is not JSON-safe: %v", err)
	}
	requireCoachSparePartRowsUnchanged(t, application, before)
	if count := rowCount(t, application, "spare_part"); count != 0 {
		t.Fatalf("evaluator wrote spare_part rows: count=%d", count)
	}
	if count := rowCount(t, application, "spare_parts_inventory"); count != 0 {
		t.Fatalf("evaluator wrote spare_parts_inventory rows: count=%d", count)
	}

	// condition_status is optional (blank defaults to سالم like the handler),
	// quantity may be zero (the handler rejects only negatives) and vendor and
	// description are optional.
	defaults := draft
	defaults.ConditionStatus = "   "
	defaults.Quantity = 0
	defaults.VendorName = ""
	defaults.Description = ""
	evaluation = evaluateCoachSparePart(t, application, graph, defaults)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("optional fields should stay optional: status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if !strings.Contains(evaluation.Steps[0].Evidence, "condition_status=سالم") {
		t.Fatalf("blank condition should default to سالم in evidence: %q", evaluation.Steps[0].Evidence)
	}
	if !strings.Contains(evaluation.Steps[1].Evidence, "quantity=0") {
		t.Fatalf("zero quantity should be shown as valid: %q", evaluation.Steps[1].Evidence)
	}
	requireCoachSparePartRowsUnchanged(t, application, before)

	for _, condition := range []string{"سالم", "دست دوم", "کارکرده", "مصرفی", "تعمیراتی", "اسقاط"} {
		withCondition := draft
		withCondition.ConditionStatus = condition
		evaluation := evaluateCoachSparePart(t, application, graph, withCondition)
		if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("UI condition %q should be accepted: status=%s findings=%+v", condition, evaluation.GlobalStatus, evaluation.Findings)
		}
	}
	requireCoachSparePartRowsUnchanged(t, application, before)

	// A supplied spare_part_id must exist and an existing part name resolves to
	// the existing spare_part. Both branches remain ALLOW and write nothing.
	existingName := "بلبرینگ موجود جوجو-انبار قطعات"
	existingID := insertCoachLookup(t, application, "spare_part", "id_spare_part", "name_spare_part", existingName)
	if _, err := application.exec(`INSERT INTO spare_parts_inventory (spare_part_id, part_name, quantity, condition_status) VALUES (?,?,?,?)`,
		existingID, existingName, 9, "سالم"); err != nil {
		t.Fatal(err)
	}
	before = coachSparePartRowCounts(t, application)

	withID := draft
	withID.SparePartID = existingID
	withID.PartName = existingName
	evaluation = evaluateCoachSparePart(t, application, graph, withID)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("existing spare_part_id should be allowed: status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if states := coachSparePartStepStates(evaluation); states != "done,done,done,current" {
		t.Fatalf("existing spare_part_id step states=%s", states)
	}
	if !strings.Contains(evaluation.Steps[2].Evidence, "existing=true") ||
		!strings.Contains(evaluation.Steps[2].Evidence, fmt.Sprintf("spare_part_id=%d", existingID)) ||
		!strings.Contains(evaluation.Steps[2].Evidence, existingName) {
		t.Fatalf("existing spare_part_id evidence=%q", evaluation.Steps[2].Evidence)
	}
	requireCoachSparePartRowsUnchanged(t, application, before)

	byName := draft
	byName.PartName = "  " + existingName + "  "
	evaluation = evaluateCoachSparePart(t, application, graph, byName)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("existing part name should resolve without writing: status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if !strings.Contains(evaluation.Steps[2].Evidence, "existing=true") ||
		!strings.Contains(evaluation.Steps[2].Evidence, fmt.Sprintf("spare_part_id=%d", existingID)) {
		t.Fatalf("existing part name evidence=%q", evaluation.Steps[2].Evidence)
	}
	requireCoachSparePartRowsUnchanged(t, application, before)
}

func TestSupervisorSparePartGuidesMissingAndInvalidFields(t *testing.T) {
	application, draft := newCoachSparePartFixture(t)
	graph := coachSparePartGraph(t)
	before := coachSparePartRowCounts(t, application)

	evaluation := evaluateCoachSparePart(t, application, graph, supervisorSparePartDraft{})
	if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
		t.Fatalf("empty draft status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding := requireCoachSparePartFinding(t, graph, evaluation, "E-002")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "DRAFT_INCOMPLETE" ||
		finding.NextAction == nil || finding.NextAction.Tab != "spare-parts" || finding.NextAction.Field != "form" {
		t.Fatalf("missing fields guidance=%+v", finding)
	}
	for _, want := range []string{"نام قطعه", "شماره قطعه"} {
		if !strings.Contains(finding.Message, want) {
			t.Fatalf("missing fields message=%q does not mention %q", finding.Message, want)
		}
	}
	if states := coachSparePartStepStates(evaluation); states != "current,remaining,remaining,remaining" {
		t.Fatalf("empty draft step states=%s: %+v", states, evaluation.Steps)
	}

	noNumber := draft
	noNumber.PartNumber = "   "
	evaluation = evaluateCoachSparePart(t, application, graph, noNumber)
	finding = requireCoachSparePartFinding(t, graph, evaluation, "E-002")
	if finding.ReasonCode != "DRAFT_INCOMPLETE" || !strings.Contains(finding.Message, "شماره قطعه") ||
		strings.Contains(finding.Message, "نام قطعه") {
		t.Fatalf("missing part number guidance=%+v", finding)
	}
	if states := coachSparePartStepStates(evaluation); states != "current,remaining,remaining,remaining" {
		t.Fatalf("missing part number step states=%s", states)
	}

	noName := draft
	noName.PartName = "  "
	evaluation = evaluateCoachSparePart(t, application, graph, noName)
	finding = requireCoachSparePartFinding(t, graph, evaluation, "E-002")
	if finding.ReasonCode != "DRAFT_INCOMPLETE" || !strings.Contains(finding.Message, "نام قطعه") ||
		strings.Contains(finding.Message, "شماره قطعه") {
		t.Fatalf("missing part name guidance=%+v", finding)
	}

	badCondition := draft
	badCondition.ConditionStatus = "نامعتبر"
	evaluation = evaluateCoachSparePart(t, application, graph, badCondition)
	if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
		t.Fatalf("bad condition status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding = requireCoachSparePartFinding(t, graph, evaluation, "E-002")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "INVALID_CONDITION_STATUS" ||
		finding.NextAction == nil || finding.NextAction.Tab != "spare-parts" || finding.NextAction.Field != "condition_status" ||
		!strings.Contains(finding.Message, "وضعیت") {
		t.Fatalf("bad condition guidance=%+v", finding)
	}
	if len(evaluation.Findings) != 1 {
		t.Fatalf("bad condition should produce one E-002 finding: %+v", evaluation.Findings)
	}
	if states := coachSparePartStepStates(evaluation); states != "current,remaining,remaining,remaining" {
		t.Fatalf("bad condition step states=%s: %+v", states, evaluation.Steps)
	}
	for _, step := range evaluation.Steps {
		if step.State == "done" {
			t.Fatalf("bad condition marked a step done: %+v", evaluation.Steps)
		}
	}

	negative := draft
	negative.Quantity = -3
	evaluation = evaluateCoachSparePart(t, application, graph, negative)
	if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
		t.Fatalf("negative quantity status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding = requireCoachSparePartFinding(t, graph, evaluation, "E-002")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "INVALID_QUANTITY" ||
		finding.NextAction == nil || finding.NextAction.Tab != "spare-parts" || finding.NextAction.Field != "quantity" ||
		!strings.Contains(finding.Message, "موجودی") || finding.Numbers["quantity"] != -3 {
		t.Fatalf("negative quantity guidance=%+v", finding)
	}
	if states := coachSparePartStepStates(evaluation); states != "done,current,remaining,remaining" {
		t.Fatalf("negative quantity step states=%s: %+v", states, evaluation.Steps)
	}
	if _, err := json.Marshal(evaluation); err != nil {
		t.Fatalf("negative quantity evaluation is not JSON-safe: %v", err)
	}

	for _, tc := range []struct {
		name          string
		quantity      float64
		echoesNumber  bool
		wantInMessage string
	}{
		{name: "NaN", quantity: math.NaN()},
		{name: "positive infinity", quantity: math.Inf(1)},
		{name: "negative infinity", quantity: math.Inf(-1)},
		{name: "fraction", quantity: 1.5, echoesNumber: true},
	} {
		invalid := draft
		invalid.Quantity = tc.quantity
		evaluation := evaluateCoachSparePart(t, application, graph, invalid)
		if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
			t.Fatalf("%s quantity status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachSparePartFinding(t, graph, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "INVALID_QUANTITY" ||
			finding.NextAction == nil || finding.NextAction.Field != "quantity" {
			t.Fatalf("%s quantity guidance=%+v", tc.name, finding)
		}
		if tc.echoesNumber {
			if finding.Numbers["quantity"] != tc.quantity {
				t.Fatalf("%s quantity should echo the submitted number: %+v", tc.name, finding.Numbers)
			}
		} else if _, echoed := finding.Numbers["quantity"]; echoed {
			t.Fatalf("%s quantity must not echo a non-finite number: %+v", tc.name, finding.Numbers)
		}
		if states := coachSparePartStepStates(evaluation); states != "done,current,remaining,remaining" {
			t.Fatalf("%s quantity step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("%s quantity evaluation is not JSON-safe: %v", tc.name, err)
		}
	}

	// Missing fields take precedence over the other draft problems.
	both := draft
	both.PartName = ""
	both.Quantity = -1
	evaluation = evaluateCoachSparePart(t, application, graph, both)
	finding = requireCoachSparePartFinding(t, graph, evaluation, "E-002")
	if finding.ReasonCode != "DRAFT_INCOMPLETE" {
		t.Fatalf("missing name should be reported before quantity: %+v", finding)
	}
	if states := coachSparePartStepStates(evaluation); states != "current,remaining,remaining,remaining" {
		t.Fatalf("missing name with bad quantity step states=%s", states)
	}

	requireCoachSparePartRowsUnchanged(t, application, before)
}

func TestSupervisorSparePartValidatesSparePartID(t *testing.T) {
	application, draft := newCoachSparePartFixture(t)
	graph := coachSparePartGraph(t)
	before := coachSparePartRowCounts(t, application)

	unknownID := draft
	unknownID.SparePartID = 987654
	evaluation := evaluateCoachSparePart(t, application, graph, unknownID)
	if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
		t.Fatalf("unknown spare_part_id status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding := requireCoachSparePartFinding(t, graph, evaluation, "E-002")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "INVALID_SPARE_PART" ||
		finding.NextAction == nil || finding.NextAction.Tab != "spare-parts" || finding.NextAction.Field != "spare_part_id" ||
		!strings.Contains(finding.Message, "987654") || !strings.Contains(finding.Message, "قطعه") ||
		finding.Numbers["spare_part_id"] != 987654 {
		t.Fatalf("unknown spare_part_id guidance=%+v", finding)
	}
	if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
		t.Fatalf("unknown spare_part_id must be a plain guide: %+v", evaluation.Findings)
	}
	if states := coachSparePartStepStates(evaluation); states != "done,done,current,remaining" {
		t.Fatalf("unknown spare_part_id step states=%s: %+v", states, evaluation.Steps)
	}

	negativeID := draft
	negativeID.SparePartID = -5
	evaluation = evaluateCoachSparePart(t, application, graph, negativeID)
	if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
		t.Fatalf("negative spare_part_id status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding = requireCoachSparePartFinding(t, graph, evaluation, "E-002")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "INVALID_SPARE_PART" ||
		finding.NextAction == nil || finding.NextAction.Field != "spare_part_id" {
		t.Fatalf("negative spare_part_id guidance=%+v", finding)
	}
	if states := coachSparePartStepStates(evaluation); states != "done,done,current,remaining" {
		t.Fatalf("negative spare_part_id step states=%s: %+v", states, evaluation.Steps)
	}
	requireCoachSparePartRowsUnchanged(t, application, before)

	partName := "بلبرینگ موجود جوجو-تست شناسه"
	partID := insertCoachLookup(t, application, "spare_part", "id_spare_part", "name_spare_part", partName)
	before = coachSparePartRowCounts(t, application)

	existing := draft
	existing.SparePartID = partID
	existing.PartName = partName
	evaluation = evaluateCoachSparePart(t, application, graph, existing)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("existing spare_part_id should be ALLOW: status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if states := coachSparePartStepStates(evaluation); states != "done,done,done,current" {
		t.Fatalf("existing spare_part_id step states=%s: %+v", states, evaluation.Steps)
	}
	if !strings.Contains(evaluation.Steps[2].Evidence, "existing=true") ||
		!strings.Contains(evaluation.Steps[2].Evidence, partName) {
		t.Fatalf("existing spare_part_id evidence=%q", evaluation.Steps[2].Evidence)
	}
	requireCoachSparePartRowsUnchanged(t, application, before)
}

func TestSupervisorSparePartEditingAllowsWithoutWriting(t *testing.T) {
	application, graph, draft, _, inventoryID := newCoachSparePartEditFixture(t)
	before := coachSparePartRowCounts(t, application)
	beforeRow := coachSparePartInventorySnapshot(t, application, inventoryID)

	changed := draft
	changed.PartNumber = "JOJO-SP-6204-EDIT"
	changed.Quantity = 12
	changed.ConditionStatus = "دست دوم"
	changed.VendorName = "تأمین‌کنندهٔ ویرایش‌شده"
	changed.Description = "توضیح ویرایشی قطعه"
	evaluation := evaluateCoachSparePart(t, application, graph, changed)
	if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("valid edit draft should be ALLOW without findings: %+v", evaluation)
	}
	if evaluation.Operation != "spare_part.update" || evaluation.Surface != "spare-parts" ||
		evaluation.EvaluatorID != "evaluator:coach-spare-part" || evaluation.WorkflowID != "W-S04" {
		t.Fatalf("valid edit draft should use the graph-grounded update operation: %+v", evaluation)
	}
	for _, ruleID := range []string{"PILOT-EDIT-001", "E-002", "G-002"} {
		if hasCoachRule(evaluation, ruleID) {
			t.Fatalf("valid edit draft must not use %s: %+v", ruleID, evaluation.Findings)
		}
	}
	if states := coachSparePartStepStates(evaluation); states != "done,done,done,current" {
		t.Fatalf("valid edit step states=%s: %+v", states, evaluation.Steps)
	}
	for i := 0; i < 3; i++ {
		if evaluation.Steps[i].State != "done" || evaluation.Steps[i].Evidence == "" {
			t.Fatalf("valid edit step %s should be done with evidence: %+v", evaluation.Steps[i].Key, evaluation.Steps[i])
		}
	}
	evidence := evaluation.Steps[2].Evidence
	if !strings.Contains(evidence, "editing=true") ||
		!strings.Contains(evidence, fmt.Sprintf("inventory_id=%d", inventoryID)) ||
		!strings.Contains(evidence, "existing=true") {
		t.Fatalf("edit evidence should name the target inventory row and linked part: %q", evidence)
	}
	if _, err := json.Marshal(evaluation); err != nil {
		t.Fatalf("valid edit evaluation is not JSON-safe: %v", err)
	}
	requireCoachSparePartRowsUnchanged(t, application, before)
	if after := coachSparePartInventorySnapshot(t, application, inventoryID); after != beforeRow {
		t.Fatalf("evaluator changed an edited inventory row:\nbefore=%s\nafter=%s", beforeRow, after)
	}

	// The UI draft carries editing_id while the form is open. It is the same
	// inventory row and must get the same read-only guidance as id.
	byEditingID := draft
	byEditingID.ID = 0
	byEditingID.EditingID = inventoryID
	evaluation = evaluateCoachSparePart(t, application, graph, byEditingID)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("editing_id should target the existing row: status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if evaluation.Operation != "spare_part.update" {
		t.Fatalf("editing_id should also produce spare_part.update: %+v", evaluation)
	}
	if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "editing=true") ||
		!strings.Contains(evidence, fmt.Sprintf("inventory_id=%d", inventoryID)) {
		t.Fatalf("editing_id evidence=%q", evidence)
	}
	requireCoachSparePartRowsUnchanged(t, application, before)

	// When both markers are present, id is the handler's update key and wins
	// over a stale editing_id.
	idWins := draft
	idWins.EditingID = inventoryID + 500
	evaluation = evaluateCoachSparePart(t, application, graph, idWins)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("id should win over a different editing_id: status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, fmt.Sprintf("inventory_id=%d", inventoryID)) {
		t.Fatalf("id-wins evidence=%q", evidence)
	}
	requireCoachSparePartRowsUnchanged(t, application, before)

	// With spare_part_id=0 the handler resolves the name and creates the
	// spare_part when it is new before updating the edited inventory row.
	reassigned := draft
	reassigned.SparePartID = 0
	reassigned.PartName = "بلبرینگ ویرایش‌شدهٔ جوجو-انبار قطعات"
	evaluation = evaluateCoachSparePart(t, application, graph, reassigned)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("an edit resolved by a new part name should stay ALLOW: status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	evidence = evaluation.Steps[2].Evidence
	if !strings.Contains(evidence, "editing=true") || !strings.Contains(evidence, "existing=false") ||
		!strings.Contains(evidence, "new_spare_part=true") {
		t.Fatalf("name-resolved edit evidence=%q", evidence)
	}
	requireCoachSparePartRowsUnchanged(t, application, before)
	if after := coachSparePartInventorySnapshot(t, application, inventoryID); after != beforeRow {
		t.Fatalf("name-resolved evaluator changed the inventory row:\nbefore=%s\nafter=%s", beforeRow, after)
	}
}

func TestSupervisorSparePartEditingGuidesMissingInventoryRow(t *testing.T) {
	application, graph, draft, _, _ := newCoachSparePartEditFixture(t)
	before := coachSparePartRowCounts(t, application)

	for name, mutate := range map[string]func(*supervisorSparePartDraft){
		"id":         func(d *supervisorSparePartDraft) { d.ID, d.EditingID = 987654, 0 },
		"editing_id": func(d *supervisorSparePartDraft) { d.ID, d.EditingID = 0, 987654 },
		"both":       func(d *supervisorSparePartDraft) { d.ID, d.EditingID = 987654, 987654 },
	} {
		editing := draft
		mutate(&editing)
		evaluation := evaluateCoachSparePart(t, application, graph, editing)
		if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
			t.Fatalf("%s: missing edit target status=%s findings=%+v", name, evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachSparePartFinding(t, graph, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "INVALID_SPARE_PART" ||
			finding.NextAction == nil || finding.NextAction.Tab != "spare-parts" || finding.NextAction.Field != "id" ||
			!strings.Contains(finding.Message, "987654") || !strings.Contains(finding.Message, "ردیف موجودی") ||
			finding.Numbers["id"] != 987654 || finding.Numbers["inventory_id"] != 987654 {
			t.Fatalf("%s: missing edit target guidance=%+v", name, finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") || hasCoachRule(evaluation, "G-002") {
			t.Fatalf("%s: missing edit target must be one plain E-002 guide: %+v", name, evaluation.Findings)
		}
		if states := coachSparePartStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("%s: missing edit target step states=%s: %+v", name, states, evaluation.Steps)
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("%s: missing edit target evaluation is not JSON-safe: %v", name, err)
		}
	}
	requireCoachSparePartRowsUnchanged(t, application, before)
}

func TestSupervisorSparePartEditingGuidesInvalidFields(t *testing.T) {
	application, graph, draft, _, inventoryID := newCoachSparePartEditFixture(t)
	before := coachSparePartRowCounts(t, application)
	beforeRow := coachSparePartInventorySnapshot(t, application, inventoryID)

	for _, tc := range []struct {
		name          string
		mutate        func(*supervisorSparePartDraft)
		reasonCode    string
		field         string
		messagePart   string
		wantStates    string
		echoesInvalid bool
	}{
		{name: "blank part name", mutate: func(d *supervisorSparePartDraft) { d.PartName = "   " },
			reasonCode: "DRAFT_INCOMPLETE", field: "form", messagePart: "نام قطعه", wantStates: "current,remaining,remaining,remaining"},
		{name: "blank part number", mutate: func(d *supervisorSparePartDraft) { d.PartNumber = "   " },
			reasonCode: "DRAFT_INCOMPLETE", field: "form", messagePart: "شماره قطعه", wantStates: "current,remaining,remaining,remaining"},
		{name: "bad condition status", mutate: func(d *supervisorSparePartDraft) { d.ConditionStatus = "نامعتبر" },
			reasonCode: "INVALID_CONDITION_STATUS", field: "condition_status", messagePart: "وضعیت", wantStates: "current,remaining,remaining,remaining"},
		{name: "negative quantity", mutate: func(d *supervisorSparePartDraft) { d.Quantity = -3 },
			reasonCode: "INVALID_QUANTITY", field: "quantity", messagePart: "موجودی", wantStates: "done,current,remaining,remaining", echoesInvalid: true},
		{name: "fractional quantity", mutate: func(d *supervisorSparePartDraft) { d.Quantity = 1.5 },
			reasonCode: "INVALID_QUANTITY", field: "quantity", messagePart: "موجودی", wantStates: "done,current,remaining,remaining", echoesInvalid: true},
		{name: "non-finite quantity", mutate: func(d *supervisorSparePartDraft) { d.Quantity = math.NaN() },
			reasonCode: "INVALID_QUANTITY", field: "quantity", messagePart: "موجودی", wantStates: "done,current,remaining,remaining"},
		{name: "unknown spare part id", mutate: func(d *supervisorSparePartDraft) { d.SparePartID = 987654 },
			reasonCode: "INVALID_SPARE_PART", field: "spare_part_id", messagePart: "987654", wantStates: "done,done,current,remaining"},
		{name: "negative spare part id", mutate: func(d *supervisorSparePartDraft) { d.SparePartID = -5 },
			reasonCode: "INVALID_SPARE_PART", field: "spare_part_id", messagePart: "نامعتبر", wantStates: "done,done,current,remaining"},
		{name: "part name differs from linked spare part", mutate: func(d *supervisorSparePartDraft) { d.PartName = "نام ویرایشی نامعتبر جوجو" },
			reasonCode: "INVALID_SPARE_PART", field: "part_name", messagePart: "نام قطعه", wantStates: "done,done,current,remaining"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			invalid := draft
			tc.mutate(&invalid)
			evaluation := evaluateCoachSparePart(t, application, graph, invalid)
			if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
				t.Fatalf("invalid edit status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
			}
			finding := requireCoachSparePartFinding(t, graph, evaluation, "E-002")
			if finding.Decision != "GUIDE" || finding.ReasonCode != tc.reasonCode ||
				finding.NextAction == nil || finding.NextAction.Tab != "spare-parts" || finding.NextAction.Field != tc.field ||
				!strings.Contains(finding.Message, tc.messagePart) {
				t.Fatalf("invalid edit guidance=%+v", finding)
			}
			if tc.echoesInvalid {
				if finding.Numbers["quantity"] != invalid.Quantity {
					t.Fatalf("invalid edit should echo the submitted quantity: %+v", finding.Numbers)
				}
			} else if _, echoed := finding.Numbers["quantity"]; echoed {
				t.Fatalf("invalid edit must not echo a non-finite quantity: %+v", finding.Numbers)
			}
			if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") || hasCoachRule(evaluation, "G-002") {
				t.Fatalf("invalid edit must be one E-002 guide, not UNKNOWN: %+v", evaluation.Findings)
			}
			if states := coachSparePartStepStates(evaluation); states != tc.wantStates {
				t.Fatalf("invalid edit step states=%s: %+v", states, evaluation.Steps)
			}
			if _, err := json.Marshal(evaluation); err != nil {
				t.Fatalf("invalid edit evaluation is not JSON-safe: %v", err)
			}
		})
	}
	requireCoachSparePartRowsUnchanged(t, application, before)
	if after := coachSparePartInventorySnapshot(t, application, inventoryID); after != beforeRow {
		t.Fatalf("invalid edit evaluation changed the inventory row:\nbefore=%s\nafter=%s", beforeRow, after)
	}
}

func TestSupervisorSparePartEditingGuidesHandlerLimits(t *testing.T) {
	application, graph, draft, _, inventoryID := newCoachSparePartEditFixture(t)
	before := coachSparePartRowCounts(t, application)
	beforeRow := coachSparePartInventorySnapshot(t, application, inventoryID)

	// spareParts() writes inventory.part_name but not spare_part.name_spare_part,
	// while GET reads the linked spare_part's name first. A renamed linked part
	// would silently keep its old displayed name after save.
	renamed := draft
	renamed.PartName = "بلبرینگ با نام ویرایشی متفاوت جوجو"
	evaluation := evaluateCoachSparePart(t, application, graph, renamed)
	if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
		t.Fatalf("renamed linked part status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding := requireCoachSparePartFinding(t, graph, evaluation, "E-002")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "INVALID_SPARE_PART" ||
		finding.NextAction == nil || finding.NextAction.Tab != "spare-parts" || finding.NextAction.Field != "part_name" ||
		!strings.Contains(finding.Message, "نام قطعه") || !strings.Contains(finding.Message, "به‌روز") ||
		!strings.Contains(finding.Message, "اطلاعات اصلی") {
		t.Fatalf("renamed linked part guidance=%+v", finding)
	}
	if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") || hasCoachRule(evaluation, "G-002") {
		t.Fatalf("renamed linked part must be one plain E-002 guide: %+v", evaluation.Findings)
	}
	if states := coachSparePartStepStates(evaluation); states != "done,done,current,remaining" {
		t.Fatalf("renamed linked part step states=%s: %+v", states, evaluation.Steps)
	}
	requireCoachSparePartRowsUnchanged(t, application, before)
	if after := coachSparePartInventorySnapshot(t, application, inventoryID); after != beforeRow {
		t.Fatalf("renamed linked part evaluation changed the inventory row:\nbefore=%s\nafter=%s", beforeRow, after)
	}

	otherName := "بلبرینگ دوم جوجو-انبار قطعات"
	otherPartID := insertCoachLookup(t, application, "spare_part", "id_spare_part", "name_spare_part", otherName)
	result, err := application.exec(
		`INSERT INTO spare_parts_inventory (spare_part_id, part_name, part_number, quantity, condition_status) VALUES (?,?,?,?,?)`,
		otherPartID, otherName, "JOJO-SP-OTHER", 3, "سالم")
	if err != nil {
		t.Fatal(err)
	}
	otherInventoryID, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	before = coachSparePartRowCounts(t, application)

	// Moving an edited row to a spare_part that already owns another inventory
	// row would hit the UNIQUE(spare_part_id) constraint in the handler.
	conflict := draft
	conflict.SparePartID = otherPartID
	conflict.PartName = otherName
	evaluation = evaluateCoachSparePart(t, application, graph, conflict)
	if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
		t.Fatalf("duplicate spare-part association status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding = requireCoachSparePartFinding(t, graph, evaluation, "E-002")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "INVALID_SPARE_PART" ||
		finding.NextAction == nil || finding.NextAction.Tab != "spare-parts" || finding.NextAction.Field != "spare_part_id" ||
		!strings.Contains(finding.Message, "متصل") || !strings.Contains(finding.Message, fmt.Sprintf("%d", otherInventoryID)) ||
		finding.Numbers["spare_part_id"] != float64(otherPartID) || finding.Numbers["inventory_id"] != float64(otherInventoryID) {
		t.Fatalf("duplicate spare-part association guidance=%+v", finding)
	}
	if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") || hasCoachRule(evaluation, "G-002") {
		t.Fatalf("duplicate spare-part association must be one plain E-002 guide: %+v", evaluation.Findings)
	}
	if states := coachSparePartStepStates(evaluation); states != "done,done,current,remaining" {
		t.Fatalf("duplicate spare-part association step states=%s: %+v", states, evaluation.Steps)
	}
	requireCoachSparePartRowsUnchanged(t, application, before)
	if after := coachSparePartInventorySnapshot(t, application, inventoryID); after != beforeRow {
		t.Fatalf("duplicate spare-part evaluation changed the edited inventory row:\nbefore=%s\nafter=%s", beforeRow, after)
	}
}

func TestSupervisorSparePartEditingReadErrorsBecomeUnknownG002(t *testing.T) {
	t.Run("closed database", func(t *testing.T) {
		application, graph, draft, _, _ := newCoachSparePartEditFixture(t)
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachSparePart(t, application, graph, draft)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("edit with closed database status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachSparePartFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("edit with closed database guidance=%+v", finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("edit with closed database must be UNKNOWN G-002 only: %+v", evaluation.Findings)
		}
		if states := coachSparePartStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("edit with closed database step states=%s: %+v", states, evaluation.Steps)
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("edit with closed database evaluation is not JSON-safe: %v", err)
		}
	})

	t.Run("missing spare_parts_inventory table", func(t *testing.T) {
		application, graph, draft, _, _ := newCoachSparePartEditFixture(t)
		partRows := rowCount(t, application, "spare_part")
		if _, err := application.exec(`DROP TABLE spare_parts_inventory`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachSparePart(t, application, graph, draft)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("edit with missing inventory table status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachSparePartFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("edit with missing inventory table guidance=%+v", finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("edit with missing inventory table must be UNKNOWN G-002 only: %+v", evaluation.Findings)
		}
		if states := coachSparePartStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("edit with missing inventory table step states=%s: %+v", states, evaluation.Steps)
		}
		if after := rowCount(t, application, "spare_part"); after != partRows {
			t.Fatalf("edit with missing inventory table changed spare_part rows: before=%d after=%d", partRows, after)
		}
	})

	t.Run("missing spare_part table", func(t *testing.T) {
		application, graph, draft, _, inventoryID := newCoachSparePartEditFixture(t)
		beforeRow := coachSparePartInventorySnapshot(t, application, inventoryID)
		if _, err := application.exec(`DROP TABLE spare_part`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachSparePart(t, application, graph, draft)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("edit with missing spare_part table status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachSparePartFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("edit with missing spare_part table guidance=%+v", finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("edit with missing spare_part table must be UNKNOWN G-002 only: %+v", evaluation.Findings)
		}
		if states := coachSparePartStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("edit with missing spare_part table step states=%s: %+v", states, evaluation.Steps)
		}
		if after := coachSparePartInventorySnapshot(t, application, inventoryID); after != beforeRow {
			t.Fatalf("edit with missing spare_part table changed the inventory row:\nbefore=%s\nafter=%s", beforeRow, after)
		}
	})
}

func TestSupervisorSparePartReportsUnknownWhenFactsUnavailable(t *testing.T) {
	t.Run("closed database", func(t *testing.T) {
		application, draft := newCoachSparePartFixture(t)
		graph := coachSparePartGraph(t)
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachSparePart(t, application, graph, draft)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("closed database status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachSparePartFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("closed database guidance=%+v", finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("closed database must be UNKNOWN G-002 only: %+v", evaluation.Findings)
		}
		if states := coachSparePartStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("closed database step states=%s: %+v", states, evaluation.Steps)
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("closed database evaluation is not JSON-safe: %v", err)
		}
	})

	t.Run("missing spare_part table", func(t *testing.T) {
		application, draft := newCoachSparePartFixture(t)
		graph := coachSparePartGraph(t)
		if _, err := application.exec(`DROP TABLE spare_part`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachSparePart(t, application, graph, draft)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("missing spare_part status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachSparePartFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("missing spare_part guidance=%+v", finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("missing spare_part must be UNKNOWN G-002 only: %+v", evaluation.Findings)
		}
		if states := coachSparePartStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("missing spare_part step states=%s: %+v", states, evaluation.Steps)
		}
		if count := rowCount(t, application, "spare_parts_inventory"); count != 0 {
			t.Fatalf("missing spare_part evaluation wrote inventory rows: count=%d", count)
		}
	})

	t.Run("missing spare_part table with a supplied spare_part_id", func(t *testing.T) {
		application, draft := newCoachSparePartFixture(t)
		graph := coachSparePartGraph(t)
		if _, err := application.exec(`DROP TABLE spare_part`); err != nil {
			t.Fatal(err)
		}
		withID := draft
		withID.SparePartID = 77
		evaluation := evaluateCoachSparePart(t, application, graph, withID)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("missing spare_part by id status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachSparePartFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("missing spare_part by id guidance=%+v", finding)
		}
		if states := coachSparePartStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("missing spare_part by id step states=%s: %+v", states, evaluation.Steps)
		}
	})
}
