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
	for _, ruleID := range []string{"E-002", "G-002"} {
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

	// A supplied spare_part_id must exist. If the resolved spare_part already
	// owns an inventory row, the handler's create branch UPDATEs that row
	// instead of adding a new one: the coach must WARN about that behavior and
	// still write nothing.
	existingName := "بلبرینگ موجود جوجو-انبار قطعات"
	existingID := insertCoachLookup(t, application, "spare_part", "id_spare_part", "name_spare_part", existingName)
	existingResult, err := application.exec(`INSERT INTO spare_parts_inventory (spare_part_id, part_name, quantity, condition_status) VALUES (?,?,?,?)`,
		existingID, existingName, 9, "سالم")
	if err != nil {
		t.Fatal(err)
	}
	existingInventoryID, err := existingResult.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	before = coachSparePartRowCounts(t, application)

	withID := draft
	withID.SparePartID = existingID
	withID.PartName = existingName
	evaluation = evaluateCoachSparePart(t, application, graph, withID)
	if evaluation.GlobalStatus != "WARN" || len(evaluation.Findings) != 1 {
		t.Fatalf("existing spare_part_id with an inventory row should WARN: status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if states := coachSparePartStepStates(evaluation); states != "done,done,done,current" {
		t.Fatalf("existing spare_part_id step states=%s", states)
	}
	if !strings.Contains(evaluation.Steps[2].Evidence, "existing=true") ||
		!strings.Contains(evaluation.Steps[2].Evidence, fmt.Sprintf("spare_part_id=%d", existingID)) ||
		!strings.Contains(evaluation.Steps[2].Evidence, existingName) ||
		!strings.Contains(evaluation.Steps[2].Evidence, "will_update_existing_inventory=true") ||
		!strings.Contains(evaluation.Steps[2].Evidence, fmt.Sprintf("existing_inventory_id=%d", existingInventoryID)) {
		t.Fatalf("existing spare_part_id evidence=%q", evaluation.Steps[2].Evidence)
	}
	warned := requireCoachSparePartFinding(t, graph, evaluation, "E-002")
	if warned.Decision != "WARN" || warned.ReasonCode != "EXISTING_INVENTORY_WILL_UPDATE" ||
		warned.Numbers["spare_part_id"] != float64(existingID) ||
		warned.Numbers["inventory_id"] != float64(existingInventoryID) ||
		warned.Numbers["existing_inventory"] != float64(existingInventoryID) ||
		warned.Numbers["existing_quantity"] != 9 ||
		!strings.Contains(warned.Message, "UPDATE") || !strings.Contains(warned.Message, "به‌جای افزودن") ||
		!strings.Contains(warned.Message, "به‌روزرسانی") {
		t.Fatalf("existing inventory update warning=%+v", warned)
	}
	requireCoachSparePartRowsUnchanged(t, application, before)

	byName := draft
	byName.PartName = "  " + existingName + "  "
	evaluation = evaluateCoachSparePart(t, application, graph, byName)
	if evaluation.GlobalStatus != "WARN" || len(evaluation.Findings) != 1 {
		t.Fatalf("existing part name with an inventory row should WARN: status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if !strings.Contains(evaluation.Steps[2].Evidence, "existing=true") ||
		!strings.Contains(evaluation.Steps[2].Evidence, fmt.Sprintf("spare_part_id=%d", existingID)) ||
		!strings.Contains(evaluation.Steps[2].Evidence, "will_update_existing_inventory=true") {
		t.Fatalf("existing part name evidence=%q", evaluation.Steps[2].Evidence)
	}
	warned = requireCoachSparePartFinding(t, graph, evaluation, "E-002")
	if warned.Decision != "WARN" || warned.ReasonCode != "EXISTING_INVENTORY_WILL_UPDATE" ||
		warned.Numbers["inventory_id"] != float64(existingInventoryID) || warned.Numbers["existing_quantity"] != 9 {
		t.Fatalf("existing part name warning=%+v", warned)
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
	if !strings.Contains(finding.Message, "نام قطعه") {
		t.Fatalf("missing fields message=%q does not mention the part name", finding.Message)
	}
	if strings.Contains(finding.Message, "شماره قطعه") {
		t.Fatalf("part_number is optional in spareParts(); it must not be reported missing: %q", finding.Message)
	}
	if states := coachSparePartStepStates(evaluation); states != "current,remaining,remaining,remaining" {
		t.Fatalf("empty draft step states=%s: %+v", states, evaluation.Steps)
	}

	// spareParts() never checks part_number, so a blank number is ALLOW.
	noNumber := draft
	noNumber.PartNumber = "   "
	evaluation = evaluateCoachSparePart(t, application, graph, noNumber)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("blank part number should match the handler and ALLOW: status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if states := coachSparePartStepStates(evaluation); states != "done,done,done,current" {
		t.Fatalf("blank part number step states=%s", states)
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
	for _, ruleID := range []string{"E-002", "G-002"} {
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

	// spareParts() requires part_name only when spare_part_id==0 and never
	// requires part_number. With the linked id supplied, both text fields may
	// be blank and the save must still be ALLOW.
	withoutNames := draft
	withoutNames.PartName = "   "
	withoutNames.PartNumber = ""
	evaluation = evaluateCoachSparePart(t, application, graph, withoutNames)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("edit with a spare_part_id and blank name/number should ALLOW: status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if states := coachSparePartStepStates(evaluation); states != "done,done,done,current" {
		t.Fatalf("blank optional name/number step states=%s: %+v", states, evaluation.Steps)
	}
	requireCoachSparePartRowsUnchanged(t, application, before)
	if after := coachSparePartInventorySnapshot(t, application, inventoryID); after != beforeRow {
		t.Fatalf("blank-name evaluator changed the inventory row:\nbefore=%s\nafter=%s", beforeRow, after)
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

func TestSupervisorSparePartDeletePreflight(t *testing.T) {
	t.Run("valid inventory row is allowed without writing", func(t *testing.T) {
		application, graph, _, partID, inventoryID := newCoachSparePartEditFixture(t)
		before := coachSparePartRowCounts(t, application)
		beforeRow := coachSparePartInventorySnapshot(t, application, inventoryID)

		// A delete draft carries only the target id: create/update field checks
		// must not run on this path.
		evaluation := evaluateCoachSparePart(t, application, graph, supervisorSparePartDraft{ID: inventoryID, Delete: true})
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("valid spare-part delete should be ALLOW without findings: %+v", evaluation)
		}
		if evaluation.Operation != "spare_part.delete" || evaluation.Surface != "spare-parts" ||
			evaluation.EvaluatorID != "evaluator:coach-spare-part" || evaluation.WorkflowID != "W-S04" ||
			evaluation.GraphVersion != graph.GraphVersion || evaluation.Mode != "coach-readonly" {
			t.Fatalf("spare-part delete metadata: %+v", evaluation)
		}
		if states := coachSparePartStepStates(evaluation); states != "done,done,done,current" {
			t.Fatalf("spare-part delete step states=%s: %+v", states, evaluation.Steps)
		}
		if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, "delete=true") || !strings.Contains(evidence, "exists=true") || !strings.Contains(evidence, "sparePartByID") {
			t.Fatalf("spare-part delete target evidence=%q", evidence)
		}
		if evidence := evaluation.Steps[1].Evidence; !strings.Contains(evidence, "stock_quantity=5") || !strings.Contains(evidence, "stock_restored=false") {
			t.Fatalf("spare-part delete stock evidence=%q", evidence)
		}
		if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "spare_part_id=") || !strings.Contains(evidence, "machinery_service_refs=0") || !strings.Contains(evidence, "handler_dependency_guard=none") {
			t.Fatalf("spare-part delete part evidence=%q", evidence)
		}
		if evidence := evaluation.Steps[3].Evidence; !strings.Contains(evidence, "final_delete=user_confirmed") || !strings.Contains(evidence, "handler_final_check=sparePartByID") {
			t.Fatalf("spare-part delete ready evidence=%q", evidence)
		}
		for _, want := range []string{"حذف", "تأیید", "handler", "sparePartByID", "machinery_service", "موجودی"} {
			if !strings.Contains(evaluation.Summary, want) {
				t.Fatalf("spare-part delete summary=%q is missing %q", evaluation.Summary, want)
			}
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("spare-part delete evaluation is not JSON-safe: %v", err)
		}
		requireCoachSparePartRowsUnchanged(t, application, before)
		if after := coachSparePartInventorySnapshot(t, application, inventoryID); after != beforeRow {
			t.Fatalf("spare-part delete evaluator changed the inventory row: before=%s after=%s", beforeRow, after)
		}
		if count := rowCount(t, application, "machinery_service"); count != 0 {
			t.Fatalf("spare-part delete evaluator wrote machinery_service rows: %d", count)
		}
		if count := rowCount(t, application, "spare_part"); count != 1 {
			t.Fatalf("spare-part delete evaluator changed spare_part rows: %d", count)
		}

		// The handler's DELETE has no dependency guard: machinery_service rows
		// still reference spare_part_id after the inventory row is removed.
		var partIDStillLinked int
		if err := application.queryRow(`SELECT COUNT(*) FROM spare_part WHERE id_spare_part=?`, partID).Scan(&partIDStillLinked); err != nil {
			t.Fatal(err)
		}
		if partIDStillLinked != 1 {
			t.Fatalf("spare_part row should remain untouched by the evaluator: %d", partIDStillLinked)
		}
	})

	t.Run("machinery_service references and stock are reported but stay allowed", func(t *testing.T) {
		application, graph, _, partID, inventoryID := newCoachSparePartEditFixture(t)
		if _, err := application.exec(
			`INSERT INTO machinery_service (machinery_name, service_date, spare_part_id, quantity_spare) VALUES (?,?,?,?)`,
			"ماشین آزمایشی جوجو", "1405/10/01", partID, 2); err != nil {
			t.Fatal(err)
		}
		before := coachSparePartRowCounts(t, application)
		beforeRow := coachSparePartInventorySnapshot(t, application, inventoryID)

		evaluation := evaluateCoachSparePart(t, application, graph, supervisorSparePartDraft{ID: inventoryID, Delete: true})
		// sparePartByID() does not block a delete because of machinery_service
		// references or remaining stock, so mirroring it must stay ALLOW.
		if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("referenced spare-part delete should stay ALLOW: %+v", evaluation)
		}
		for _, want := range []string{"1 رکورد machinery_service", "sparePartByID", "برنمی‌گردد", "موجودی", "تأیید", "حذف نهایی"} {
			if !strings.Contains(evaluation.Summary, want) {
				t.Fatalf("referenced spare-part delete summary=%q is missing %q", evaluation.Summary, want)
			}
		}
		if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "machinery_service_refs=1") || !strings.Contains(evidence, "handler_dependency_guard=none") {
			t.Fatalf("referenced spare-part delete part evidence=%q", evidence)
		}
		if strings.Contains(evaluation.Summary, "هیچ رکورد machinery_service") {
			t.Fatalf("referenced spare-part delete summary wrongly says there are no references: %q", evaluation.Summary)
		}
		requireCoachSparePartRowsUnchanged(t, application, before)
		if after := coachSparePartInventorySnapshot(t, application, inventoryID); after != beforeRow {
			t.Fatalf("referenced spare-part delete evaluator changed the inventory row: before=%s after=%s", beforeRow, after)
		}
		var refs int
		if err := application.queryRow(`SELECT COUNT(*) FROM machinery_service WHERE spare_part_id=?`, partID).Scan(&refs); err != nil {
			t.Fatal(err)
		}
		if refs != 1 {
			t.Fatalf("referenced spare-part delete evaluator changed machinery_service rows: refs=%d", refs)
		}
	})

	t.Run("editing_id is the fallback target and id wins when both are set", func(t *testing.T) {
		application, graph, _, _, inventoryID := newCoachSparePartEditFixture(t)
		fallback := evaluateCoachSparePart(t, application, graph, supervisorSparePartDraft{EditingID: inventoryID, Delete: true})
		if fallback.GlobalStatus != "ALLOW" || fallback.Operation != "spare_part.delete" || len(fallback.Findings) != 0 {
			t.Fatalf("editing_id delete fallback should be ALLOW: %+v", fallback)
		}
		preferred := evaluateCoachSparePart(t, application, graph, supervisorSparePartDraft{ID: inventoryID, EditingID: 987654, Delete: true})
		if preferred.GlobalStatus != "ALLOW" || preferred.Operation != "spare_part.delete" || len(preferred.Findings) != 0 {
			t.Fatalf("id must take precedence over editing_id: %+v", preferred)
		}
		missingPreferred := evaluateCoachSparePart(t, application, graph, supervisorSparePartDraft{ID: 987654, EditingID: inventoryID, Delete: true})
		if missingPreferred.GlobalStatus != "GUIDE" || missingPreferred.Operation != "spare_part.delete" {
			t.Fatalf("missing id must win over a valid editing_id: %+v", missingPreferred)
		}
		finding := requireCoachSparePartFinding(t, graph, missingPreferred, "E-002")
		if finding.Decision != "GUIDE" || finding.NextAction == nil || finding.NextAction.Field != "id" {
			t.Fatalf("missing preferred inventory id guidance=%+v", finding)
		}
	})

	t.Run("missing inventory row is guided", func(t *testing.T) {
		application, graph, _, _, inventoryID := newCoachSparePartEditFixture(t)
		before := coachSparePartRowCounts(t, application)
		evaluation := evaluateCoachSparePart(t, application, graph, supervisorSparePartDraft{ID: inventoryID + 1000, Delete: true})
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "spare_part.delete" {
			t.Fatalf("missing spare-part delete target status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		if len(evaluation.Findings) != 1 {
			t.Fatalf("missing spare-part delete target should be one GUIDE: %+v", evaluation.Findings)
		}
		finding := requireCoachSparePartFinding(t, graph, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "INVALID_SPARE_PART" ||
			finding.NextAction == nil || finding.NextAction.Tab != "spare-parts" || finding.NextAction.Field != "id" ||
			finding.Numbers["inventory_id"] != float64(inventoryID+1000) {
			t.Fatalf("missing spare-part delete guidance=%+v", finding)
		}
		if states := coachSparePartStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("missing spare-part delete step states=%s: %+v", states, evaluation.Steps)
		}
		requireCoachSparePartRowsUnchanged(t, application, before)
	})

	t.Run("absent ids are guided", func(t *testing.T) {
		application, graph, _, _, _ := newCoachSparePartEditFixture(t)
		for name, draft := range map[string]supervisorSparePartDraft{
			"editing_id": {EditingID: 987654, Delete: true},
			"no id":      {Delete: true},
		} {
			evaluation := evaluateCoachSparePart(t, application, graph, draft)
			if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "spare_part.delete" {
				t.Fatalf("%s: status=%s findings=%+v", name, evaluation.GlobalStatus, evaluation.Findings)
			}
			finding := requireCoachSparePartFinding(t, graph, evaluation, "E-002")
			if finding.Decision != "GUIDE" || finding.NextAction == nil || finding.NextAction.Field != "id" {
				t.Fatalf("%s: guidance=%+v", name, finding)
			}
			if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "G-002") {
				t.Fatalf("%s: delete without target must be one E-002 GUIDE: %+v", name, evaluation.Findings)
			}
		}
	})

	t.Run("closed database is unknown", func(t *testing.T) {
		application, graph, _, _, inventoryID := newCoachSparePartEditFixture(t)
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachSparePart(t, application, graph, supervisorSparePartDraft{ID: inventoryID, Delete: true})
		if !evaluation.Success || evaluation.GlobalStatus != "UNKNOWN" || evaluation.Operation != "spare_part.delete" {
			t.Fatalf("closed database spare-part delete status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachSparePartFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("closed database spare-part delete guidance=%+v", finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") {
			t.Fatalf("closed database spare-part delete must be UNKNOWN G-002 only: %+v", evaluation.Findings)
		}
		if states := coachSparePartStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("closed database spare-part delete step states=%s: %+v", states, evaluation.Steps)
		}
	})

	t.Run("missing spare_parts_inventory table is unknown", func(t *testing.T) {
		application, graph, _, _, inventoryID := newCoachSparePartEditFixture(t)
		partRows := rowCount(t, application, "spare_part")
		if _, err := application.exec(`DROP TABLE spare_parts_inventory`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachSparePart(t, application, graph, supervisorSparePartDraft{ID: inventoryID, Delete: true})
		if evaluation.GlobalStatus != "UNKNOWN" || evaluation.Operation != "spare_part.delete" {
			t.Fatalf("missing spare_parts_inventory delete status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachSparePartFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("missing spare_parts_inventory delete guidance=%+v", finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") {
			t.Fatalf("missing spare_parts_inventory delete must be UNKNOWN G-002 only: %+v", evaluation.Findings)
		}
		if after := rowCount(t, application, "spare_part"); after != partRows {
			t.Fatalf("missing spare_parts_inventory delete changed spare_part rows: before=%d after=%d", partRows, after)
		}
	})

	t.Run("missing machinery_service table is unknown", func(t *testing.T) {
		application, graph, _, _, inventoryID := newCoachSparePartEditFixture(t)
		beforeRow := coachSparePartInventorySnapshot(t, application, inventoryID)
		if _, err := application.exec(`DROP TABLE machinery_service`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachSparePart(t, application, graph, supervisorSparePartDraft{ID: inventoryID, Delete: true})
		if evaluation.GlobalStatus != "UNKNOWN" || evaluation.Operation != "spare_part.delete" {
			t.Fatalf("missing machinery_service delete status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachSparePartFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("missing machinery_service delete guidance=%+v", finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") {
			t.Fatalf("missing machinery_service delete must be UNKNOWN G-002 only: %+v", evaluation.Findings)
		}
		if after := coachSparePartInventorySnapshot(t, application, inventoryID); after != beforeRow {
			t.Fatalf("missing machinery_service delete evaluator changed the inventory row: before=%s after=%s", beforeRow, after)
		}
	})

	t.Run("delete flag decodes and create/update paths are unchanged", func(t *testing.T) {
		var decoded supervisorSparePartDraft
		if err := json.Unmarshal([]byte(`{"id":11,"editing_id":12,"delete":true}`), &decoded); err != nil {
			t.Fatal(err)
		}
		if !decoded.Delete || decoded.ID != 11 || decoded.EditingID != 12 {
			t.Fatalf("spare-part delete JSON flag did not decode: %+v", decoded)
		}

		application, graph, draft, _, inventoryID := newCoachSparePartEditFixture(t)
		updated := evaluateCoachSparePart(t, application, graph, draft)
		if updated.Operation != "spare_part.update" || updated.GlobalStatus != "ALLOW" || len(updated.Findings) != 0 {
			t.Fatalf("update path changed: %+v", updated)
		}
		invalid := supervisorSparePartDraft{ID: inventoryID}
		guided := evaluateCoachSparePart(t, application, graph, invalid)
		if guided.Operation != "spare_part.update" || guided.GlobalStatus != "GUIDE" {
			t.Fatalf("delete=false update validation changed: %+v", guided)
		}
		if finding := requireCoachSparePartFinding(t, graph, guided, "E-002"); finding.ReasonCode != "DRAFT_INCOMPLETE" {
			t.Fatalf("delete=false update should still report missing fields: %+v", guided.Findings)
		}
		createApp, createDraft := newCoachSparePartFixture(t)
		// The fixture DB already holds the edit fixture's part and inventory
		// row, so use a distinct name to exercise the INSERT branch.
		createDraft.PartName = "بلبرینگ تازهٔ جوجو-مسیر ایجاد"
		created := evaluateCoachSparePart(t, createApp, graph, createDraft)
		if created.Operation != "spare_part.create" || created.GlobalStatus != "ALLOW" || len(created.Findings) != 0 {
			t.Fatalf("create path changed: %+v", created)
		}
	})
}
