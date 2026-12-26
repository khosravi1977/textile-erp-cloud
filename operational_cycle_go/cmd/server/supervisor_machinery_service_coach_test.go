package main

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"

	"textile-operational-cycle/internal/supervisorgraph"
)

func coachMachineryServiceGraph(t *testing.T) *supervisorgraph.Graph {
	t.Helper()
	graph, err := supervisorgraph.Load()
	if err != nil {
		t.Fatal(err)
	}
	return graph
}

type coachMachineryServiceFixture struct {
	application   *app
	draft         supervisorMachineryServiceDraft
	serviceTypeID int64
	operatorID    int64
	operatorName  string
	sparePartID   int64
	sparePartName string
	stock         int64
}

func newCoachMachineryServiceFixture(t *testing.T) *coachMachineryServiceFixture {
	t.Helper()
	application, _, _ := newSupervisorSalonTestApp(t)
	serviceTypeName := "سرویس دوره‌ای جوجو-خدمات ماشین"
	operatorName := "اپراتور جوجو-خدمات ماشین"
	sparePartName := "فیلتر روغن جوجو-خدمات ماشین"
	serviceTypeID := insertCoachLookup(t, application, "service_type", "id_service_type", "name_service_type", serviceTypeName)
	operatorID := insertCoachLookup(t, application, "operator_name", "id_operator", "name_operator", operatorName)
	sparePartID := insertCoachLookup(t, application, "spare_part", "id_spare_part", "name_spare_part", sparePartName)
	if _, err := application.exec(
		`INSERT INTO spare_parts_inventory (spare_part_id, part_name, part_number, quantity, condition_status) VALUES (?,?,?,?,?)`,
		sparePartID, sparePartName, "JOJO-MS-001", 10, "سالم"); err != nil {
		t.Fatal(err)
	}
	return &coachMachineryServiceFixture{
		application: application,
		draft: supervisorMachineryServiceDraft{
			MachineryName: "ماشین بافندگی جوجو-۱۰۱",
			ServiceDate:   "1405/10/10",
			ServiceTypeID: serviceTypeID,
			SparePartID:   sparePartID,
			Quantity:      3,
			Description:   "سرویس دوره‌ای آزمایشی جوجو",
			OperatorName:  operatorName,
		},
		serviceTypeID: serviceTypeID,
		operatorID:    operatorID,
		operatorName:  operatorName,
		sparePartID:   sparePartID,
		sparePartName: sparePartName,
		stock:         10,
	}
}

func coachMachineryServiceRowCounts(t *testing.T, application *app) []int {
	t.Helper()
	tables := []string{"machinery_service", "spare_parts_inventory", "spare_part", "service_type", "operator_name"}
	counts := make([]int, len(tables))
	for i, table := range tables {
		counts[i] = rowCount(t, application, table)
	}
	return counts
}

func requireCoachMachineryServiceRowsUnchanged(t *testing.T, application *app, before []int) {
	t.Helper()
	after := coachMachineryServiceRowCounts(t, application)
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("machinery-service evaluator wrote rows: before=%v after=%v", before, after)
		}
	}
}

func coachMachineryServiceInventory(t *testing.T, application *app, sparePartID int64) int64 {
	t.Helper()
	var quantity int64
	if err := application.queryRow(`SELECT COALESCE(quantity,0) FROM spare_parts_inventory WHERE spare_part_id=?`, sparePartID).Scan(&quantity); err != nil {
		t.Fatal(err)
	}
	return quantity
}

func coachMachineryServiceStepStates(evaluation supervisorEvaluation) string {
	states := make([]string, 0, len(evaluation.Steps))
	for _, step := range evaluation.Steps {
		states = append(states, step.State)
	}
	return strings.Join(states, ",")
}

func requireCoachMachineryServiceFinding(t *testing.T, graph *supervisorgraph.Graph, evaluation supervisorEvaluation, ruleID string) supervisorSalonNumber {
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

func evaluateCoachMachineryService(application *app, graph *supervisorgraph.Graph, draft supervisorMachineryServiceDraft) supervisorEvaluation {
	return application.evaluateSupervisorMachineryService(graph, draft)
}

func TestSupervisorMachineryServiceDraftJSONFieldNames(t *testing.T) {
	var draft supervisorMachineryServiceDraft
	raw := `{"id":11,"editing_id":12,"machinery_name":"ماشین آزمایشی","service_date":"1405/10/11","service_type_id":13,"spare_part_id":14,"quantity":15,"description":"توضیح آزمایشی","operator_name":"اپراتور آزمایشی"}`
	if err := json.Unmarshal([]byte(raw), &draft); err != nil {
		t.Fatal(err)
	}
	if draft.ID != 11 || draft.EditingID != 12 || draft.MachineryName != "ماشین آزمایشی" ||
		draft.ServiceDate != "1405/10/11" || draft.ServiceTypeID != 13 || draft.SparePartID != 14 ||
		draft.Quantity != 15 || draft.Description != "توضیح آزمایشی" || draft.OperatorName != "اپراتور آزمایشی" {
		t.Fatalf("draft JSON fields do not match the form names: %+v", draft)
	}
}

func TestSupervisorMachineryServiceReadyDraftAllowsWithoutWriting(t *testing.T) {
	fixture := newCoachMachineryServiceFixture(t)
	application, draft := fixture.application, fixture.draft
	graph := coachMachineryServiceGraph(t)
	for _, ruleID := range []string{"E-002", "G-002", "PILOT-EDIT-001"} {
		if !graph.HasActiveRule("evaluator:coach-machinery-service", ruleID) {
			t.Fatalf("machinery-service evaluator is missing active rule %s", ruleID)
		}
	}
	before := coachMachineryServiceRowCounts(t, application)
	stockBefore := coachMachineryServiceInventory(t, application, fixture.sparePartID)

	evaluation := evaluateCoachMachineryService(application, graph, draft)
	if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("ready machinery-service draft should be ALLOW without findings: %+v", evaluation)
	}
	if evaluation.Operation != "machinery_service.create" || evaluation.Surface != "machinery-services" ||
		evaluation.EvaluatorID != "evaluator:coach-machinery-service" || evaluation.WorkflowID != "W-S03" ||
		evaluation.GraphVersion != graph.GraphVersion || evaluation.RuleSetVersion != "jojo-coach-0.1.0" ||
		evaluation.Mode != "coach-readonly" {
		t.Fatalf("machinery-service coach metadata is not graph-grounded: %+v", evaluation)
	}
	graphSteps := graph.StepsForWorkflow("W-S03")
	if len(evaluation.Steps) != 4 || len(graphSteps) != 4 {
		t.Fatalf("machinery-service steps=%+v want the four graph steps=%+v", evaluation.Steps, graphSteps)
	}
	for i, step := range graphSteps {
		if evaluation.Steps[i].Key != step.Key || evaluation.Steps[i].Label != step.Label {
			t.Fatalf("step %d=%+v does not match graph step %+v", i, evaluation.Steps[i], step)
		}
	}
	if states := coachMachineryServiceStepStates(evaluation); states != "done,done,done,current" {
		t.Fatalf("ready machinery-service step states=%s, want done,done,done,current: %+v", states, evaluation.Steps)
	}
	for i := 0; i < 3; i++ {
		if evaluation.Steps[i].State != "done" || evaluation.Steps[i].Evidence == "" {
			t.Fatalf("machinery-service step %s should be done with evidence: %+v", evaluation.Steps[i].Key, evaluation.Steps[i])
		}
	}
	if !strings.Contains(evaluation.Steps[0].Evidence, "machinery_name=") ||
		!strings.Contains(evaluation.Steps[0].Evidence, "service_date=1405/10/10") ||
		!strings.Contains(evaluation.Steps[0].Evidence, fmt.Sprintf("service_type_id=%d", fixture.serviceTypeID)) {
		t.Fatalf("draft_fields evidence should name the validated fields: %q", evaluation.Steps[0].Evidence)
	}
	if !strings.Contains(evaluation.Steps[1].Evidence, fmt.Sprintf("operator_id=%d", fixture.operatorID)) ||
		!strings.Contains(evaluation.Steps[1].Evidence, "operator_name="+fixture.operatorName) ||
		!strings.Contains(evaluation.Steps[1].Evidence, "description=present") {
		t.Fatalf("service evidence should show the validated operator and description: %q", evaluation.Steps[1].Evidence)
	}
	if !strings.Contains(evaluation.Steps[2].Evidence, "stock_before=10") ||
		!strings.Contains(evaluation.Steps[2].Evidence, "quantity=3") ||
		!strings.Contains(evaluation.Steps[2].Evidence, "stock_after=7") ||
		!strings.Contains(evaluation.Steps[2].Evidence, fixture.sparePartName) {
		t.Fatalf("spare_parts evidence should show the stock check: %q", evaluation.Steps[2].Evidence)
	}
	if _, err := json.Marshal(evaluation); err != nil {
		t.Fatalf("ready machinery-service evaluation is not JSON-safe: %v", err)
	}
	requireCoachMachineryServiceRowsUnchanged(t, application, before)
	if got := coachMachineryServiceInventory(t, application, fixture.sparePartID); got != stockBefore || got != fixture.stock {
		t.Fatalf("evaluator changed inventory: got=%d want=%d", got, stockBefore)
	}
	if count := rowCount(t, application, "machinery_service"); count != 0 {
		t.Fatalf("evaluator wrote machinery_service rows: count=%d", count)
	}
}

func TestSupervisorMachineryServiceOptionalFieldsStayOptional(t *testing.T) {
	fixture := newCoachMachineryServiceFixture(t)
	application := fixture.application
	graph := coachMachineryServiceGraph(t)
	before := coachMachineryServiceRowCounts(t, application)
	stockBefore := coachMachineryServiceInventory(t, application, fixture.sparePartID)

	// The empty UI form defaults quantity to 1 and leaves the optional selects
	// blank. machineryServices() clears quantity when no part is selected, so
	// this minimal draft is valid.
	minimal := supervisorMachineryServiceDraft{MachineryName: "ماشین بدون قطعه", ServiceDate: "1405/10/10", Quantity: 1}
	evaluation := evaluateCoachMachineryService(application, graph, minimal)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("minimal machinery-service draft should be ALLOW: status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if states := coachMachineryServiceStepStates(evaluation); states != "done,done,done,current" {
		t.Fatalf("minimal machinery-service step states=%s: %+v", states, evaluation.Steps)
	}
	for i := 0; i < 3; i++ {
		if evaluation.Steps[i].State != "done" || evaluation.Steps[i].Evidence == "" {
			t.Fatalf("minimal step %s should be done with evidence: %+v", evaluation.Steps[i].Key, evaluation.Steps[i])
		}
	}
	if !strings.Contains(evaluation.Steps[0].Evidence, "service_type=not_set") {
		t.Fatalf("blank service type should be reported as not set: %q", evaluation.Steps[0].Evidence)
	}
	if !strings.Contains(evaluation.Steps[1].Evidence, "operator_name=not_set") ||
		!strings.Contains(evaluation.Steps[1].Evidence, "description=empty") {
		t.Fatalf("blank operator and description should be accepted: %q", evaluation.Steps[1].Evidence)
	}
	if !strings.Contains(evaluation.Steps[2].Evidence, "spare_part_id=0") ||
		!strings.Contains(evaluation.Steps[2].Evidence, "quantity=0") {
		t.Fatalf("blank spare part should be accepted with effective quantity 0: %q", evaluation.Steps[2].Evidence)
	}
	requireCoachMachineryServiceRowsUnchanged(t, application, before)
	if got := coachMachineryServiceInventory(t, application, fixture.sparePartID); got != stockBefore {
		t.Fatalf("minimal draft changed inventory: got=%d want=%d", got, stockBefore)
	}

	// Whitespace-only optional strings behave like blanks for the UI selects.
	spaces := fixture.draft
	spaces.ServiceTypeID = 0
	spaces.SparePartID = 0
	spaces.OperatorName = "   "
	spaces.Description = "   "
	spaces.Quantity = 0
	evaluation = evaluateCoachMachineryService(application, graph, spaces)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("whitespace optional fields should be ALLOW: status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if states := coachMachineryServiceStepStates(evaluation); states != "done,done,done,current" {
		t.Fatalf("whitespace optional fields step states=%s: %+v", states, evaluation.Steps)
	}

	// Selecting only a service type stays valid; operator and part are optional.
	serviceOnly := minimal
	serviceOnly.ServiceTypeID = fixture.serviceTypeID
	evaluation = evaluateCoachMachineryService(application, graph, serviceOnly)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("service-type-only draft should be ALLOW: status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	requireCoachMachineryServiceRowsUnchanged(t, application, before)
	if got := coachMachineryServiceInventory(t, application, fixture.sparePartID); got != stockBefore {
		t.Fatalf("optional-field evaluations changed inventory: got=%d want=%d", got, stockBefore)
	}
}

func TestSupervisorMachineryServiceGuidesMissingFields(t *testing.T) {
	fixture := newCoachMachineryServiceFixture(t)
	application := fixture.application
	graph := coachMachineryServiceGraph(t)
	before := coachMachineryServiceRowCounts(t, application)
	stockBefore := coachMachineryServiceInventory(t, application, fixture.sparePartID)

	evaluation := evaluateCoachMachineryService(application, graph, supervisorMachineryServiceDraft{})
	if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
		t.Fatalf("empty draft status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding := requireCoachMachineryServiceFinding(t, graph, evaluation, "E-002")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "DRAFT_INCOMPLETE" ||
		finding.NextAction == nil || finding.NextAction.Tab != "machinery-services" || finding.NextAction.Field != "form" {
		t.Fatalf("missing fields guidance=%+v", finding)
	}
	for _, want := range []string{"نام ماشین", "تاریخ سرویس"} {
		if !strings.Contains(finding.Message, want) {
			t.Fatalf("missing fields message=%q does not mention %q", finding.Message, want)
		}
	}
	if len(evaluation.Findings) != 1 {
		t.Fatalf("empty draft should produce one E-002 finding: %+v", evaluation.Findings)
	}
	if states := coachMachineryServiceStepStates(evaluation); states != "current,remaining,remaining,remaining" {
		t.Fatalf("empty draft step states=%s: %+v", states, evaluation.Steps)
	}
	for _, step := range evaluation.Steps {
		if step.State == "done" {
			t.Fatalf("empty draft marked a step done: %+v", evaluation.Steps)
		}
	}

	noMachine := fixture.draft
	noMachine.MachineryName = "   "
	evaluation = evaluateCoachMachineryService(application, graph, noMachine)
	finding = requireCoachMachineryServiceFinding(t, graph, evaluation, "E-002")
	if finding.ReasonCode != "DRAFT_INCOMPLETE" || !strings.Contains(finding.Message, "نام ماشین") ||
		strings.Contains(finding.Message, "تاریخ سرویس") {
		t.Fatalf("missing machinery name guidance=%+v", finding)
	}
	if states := coachMachineryServiceStepStates(evaluation); states != "current,remaining,remaining,remaining" {
		t.Fatalf("missing machinery name step states=%s", states)
	}

	noDate := fixture.draft
	noDate.ServiceDate = "   "
	evaluation = evaluateCoachMachineryService(application, graph, noDate)
	finding = requireCoachMachineryServiceFinding(t, graph, evaluation, "E-002")
	if finding.ReasonCode != "DRAFT_INCOMPLETE" || !strings.Contains(finding.Message, "تاریخ سرویس") ||
		strings.Contains(finding.Message, "نام ماشین") {
		t.Fatalf("missing service date guidance=%+v", finding)
	}
	if states := coachMachineryServiceStepStates(evaluation); states != "current,remaining,remaining,remaining" {
		t.Fatalf("missing service date step states=%s", states)
	}

	// Missing required fields win over problems in later optional selections.
	both := fixture.draft
	both.ServiceTypeID = 987654
	both.OperatorName = "اپراتور ناموجود جوجو"
	both.SparePartID = 0
	both.MachineryName = ""
	evaluation = evaluateCoachMachineryService(application, graph, both)
	finding = requireCoachMachineryServiceFinding(t, graph, evaluation, "E-002")
	if finding.ReasonCode != "DRAFT_INCOMPLETE" || len(evaluation.Findings) != 1 {
		t.Fatalf("missing machinery name should be reported before later fields: %+v", evaluation.Findings)
	}
	if states := coachMachineryServiceStepStates(evaluation); states != "current,remaining,remaining,remaining" {
		t.Fatalf("mixed invalid draft step states=%s: %+v", states, evaluation.Steps)
	}

	requireCoachMachineryServiceRowsUnchanged(t, application, before)
	if got := coachMachineryServiceInventory(t, application, fixture.sparePartID); got != stockBefore {
		t.Fatalf("missing-field evaluations changed inventory: got=%d want=%d", got, stockBefore)
	}
}

func TestSupervisorMachineryServiceGuidesInvalidFields(t *testing.T) {
	fixture := newCoachMachineryServiceFixture(t)
	application := fixture.application
	graph := coachMachineryServiceGraph(t)
	before := coachMachineryServiceRowCounts(t, application)
	stockBefore := coachMachineryServiceInventory(t, application, fixture.sparePartID)

	unknownServiceType := fixture.draft
	unknownServiceType.ServiceTypeID = 987654
	evaluation := evaluateCoachMachineryService(application, graph, unknownServiceType)
	if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
		t.Fatalf("unknown service_type_id status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding := requireCoachMachineryServiceFinding(t, graph, evaluation, "E-002")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "INVALID_SERVICE_TYPE" ||
		finding.NextAction == nil || finding.NextAction.Tab != "machinery-services" || finding.NextAction.Field != "service_type_id" ||
		!strings.Contains(finding.Message, "نوع سرویس") || !strings.Contains(finding.Message, "987654") ||
		finding.Numbers["service_type_id"] != 987654 {
		t.Fatalf("unknown service_type_id guidance=%+v", finding)
	}
	if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
		t.Fatalf("unknown service_type_id must be a plain guide: %+v", evaluation.Findings)
	}
	if states := coachMachineryServiceStepStates(evaluation); states != "current,remaining,remaining,remaining" {
		t.Fatalf("unknown service_type_id step states=%s: %+v", states, evaluation.Steps)
	}
	for _, step := range evaluation.Steps {
		if step.State == "done" {
			t.Fatalf("unknown service_type_id marked a step done: %+v", evaluation.Steps)
		}
	}
	if _, err := json.Marshal(evaluation); err != nil {
		t.Fatalf("unknown service_type_id evaluation is not JSON-safe: %v", err)
	}

	negativeServiceType := fixture.draft
	negativeServiceType.ServiceTypeID = -4
	evaluation = evaluateCoachMachineryService(application, graph, negativeServiceType)
	finding = requireCoachMachineryServiceFinding(t, graph, evaluation, "E-002")
	if evaluation.GlobalStatus != "GUIDE" || finding.ReasonCode != "INVALID_SERVICE_TYPE" ||
		finding.NextAction == nil || finding.NextAction.Field != "service_type_id" ||
		finding.Numbers["service_type_id"] != -4 {
		t.Fatalf("negative service_type_id guidance=%+v status=%s", finding, evaluation.GlobalStatus)
	}
	if states := coachMachineryServiceStepStates(evaluation); states != "current,remaining,remaining,remaining" {
		t.Fatalf("negative service_type_id step states=%s: %+v", states, evaluation.Steps)
	}

	// Inactive lookup rows are not offered by the select the form reads.
	inactiveServiceTypeID := insertCoachLookup(t, application, "service_type", "id_service_type", "name_service_type", "نوع سرویس غیرفعال جوجو-خدمات")
	if _, err := application.exec(`UPDATE service_type SET is_active=0 WHERE id_service_type=?`, inactiveServiceTypeID); err != nil {
		t.Fatal(err)
	}
	inactiveOperatorID := insertCoachLookup(t, application, "operator_name", "id_operator", "name_operator", "اپراتور غیرفعال جوجو-خدمات")
	if _, err := application.exec(`UPDATE operator_name SET is_active=0 WHERE id_operator=?`, inactiveOperatorID); err != nil {
		t.Fatal(err)
	}
	before = coachMachineryServiceRowCounts(t, application)

	inactiveServiceType := fixture.draft
	inactiveServiceType.ServiceTypeID = inactiveServiceTypeID
	evaluation = evaluateCoachMachineryService(application, graph, inactiveServiceType)
	finding = requireCoachMachineryServiceFinding(t, graph, evaluation, "E-002")
	if evaluation.GlobalStatus != "GUIDE" || finding.ReasonCode != "INVALID_SERVICE_TYPE" ||
		finding.NextAction == nil || finding.NextAction.Field != "service_type_id" ||
		finding.Numbers["service_type_id"] != float64(inactiveServiceTypeID) {
		t.Fatalf("inactive service_type_id guidance=%+v status=%s", finding, evaluation.GlobalStatus)
	}
	if states := coachMachineryServiceStepStates(evaluation); states != "current,remaining,remaining,remaining" {
		t.Fatalf("inactive service_type_id step states=%s: %+v", states, evaluation.Steps)
	}

	unknownOperator := fixture.draft
	unknownOperator.OperatorName = "اپراتور ناموجود جوجو-خدمات"
	evaluation = evaluateCoachMachineryService(application, graph, unknownOperator)
	if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
		t.Fatalf("unknown operator_name status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding = requireCoachMachineryServiceFinding(t, graph, evaluation, "E-002")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "INVALID_OPERATOR" ||
		finding.NextAction == nil || finding.NextAction.Tab != "machinery-services" || finding.NextAction.Field != "operator_name" ||
		!strings.Contains(finding.Message, "اپراتور") || !strings.Contains(finding.Message, unknownOperator.OperatorName) {
		t.Fatalf("unknown operator_name guidance=%+v", finding)
	}
	if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
		t.Fatalf("unknown operator_name must be a plain guide: %+v", evaluation.Findings)
	}
	if states := coachMachineryServiceStepStates(evaluation); states != "done,current,remaining,remaining" {
		t.Fatalf("unknown operator_name step states=%s: %+v", states, evaluation.Steps)
	}
	if evaluation.Steps[0].State != "done" || evaluation.Steps[1].State != "current" {
		t.Fatalf("unknown operator_name should only finish draft_fields: %+v", evaluation.Steps)
	}
	for _, step := range evaluation.Steps[2:] {
		if step.State == "done" {
			t.Fatalf("unknown operator_name marked a later step done: %+v", evaluation.Steps)
		}
	}
	if _, err := json.Marshal(evaluation); err != nil {
		t.Fatalf("unknown operator_name evaluation is not JSON-safe: %v", err)
	}

	inactiveOperator := fixture.draft
	inactiveOperator.OperatorName = "اپراتور غیرفعال جوجو-خدمات"
	evaluation = evaluateCoachMachineryService(application, graph, inactiveOperator)
	finding = requireCoachMachineryServiceFinding(t, graph, evaluation, "E-002")
	if evaluation.GlobalStatus != "GUIDE" || finding.ReasonCode != "INVALID_OPERATOR" ||
		finding.NextAction == nil || finding.NextAction.Field != "operator_name" {
		t.Fatalf("inactive operator_name guidance=%+v status=%s", finding, evaluation.GlobalStatus)
	}
	if states := coachMachineryServiceStepStates(evaluation); states != "done,current,remaining,remaining" {
		t.Fatalf("inactive operator_name step states=%s: %+v", states, evaluation.Steps)
	}

	requireCoachMachineryServiceRowsUnchanged(t, application, before)
	if got := coachMachineryServiceInventory(t, application, fixture.sparePartID); got != stockBefore {
		t.Fatalf("invalid-field evaluations changed inventory: got=%d want=%d", got, stockBefore)
	}
}

func TestSupervisorMachineryServiceValidatesSparePartSelection(t *testing.T) {
	fixture := newCoachMachineryServiceFixture(t)
	application := fixture.application
	graph := coachMachineryServiceGraph(t)
	before := coachMachineryServiceRowCounts(t, application)
	stockBefore := coachMachineryServiceInventory(t, application, fixture.sparePartID)

	for _, tc := range []struct {
		name       string
		sparePart  int64
		wantsInMsg string
	}{
		{name: "unknown spare_part_id", sparePart: 987654, wantsInMsg: "987654"},
		{name: "negative spare_part_id", sparePart: -5, wantsInMsg: "نامعتبر"},
	} {
		invalid := fixture.draft
		invalid.SparePartID = tc.sparePart
		evaluation := evaluateCoachMachineryService(application, graph, invalid)
		if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
			t.Fatalf("%s status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachMachineryServiceFinding(t, graph, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "INVALID_SPARE_PART" ||
			finding.NextAction == nil || finding.NextAction.Tab != "machinery-services" || finding.NextAction.Field != "spare_part_id" ||
			!strings.Contains(finding.Message, "قطعه") || !strings.Contains(finding.Message, tc.wantsInMsg) ||
			finding.Numbers["spare_part_id"] != float64(tc.sparePart) {
			t.Fatalf("%s guidance=%+v", tc.name, finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("%s must be a plain guide: %+v", tc.name, evaluation.Findings)
		}
		if states := coachMachineryServiceStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("%s step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		if evaluation.Steps[0].State != "done" || evaluation.Steps[1].State != "done" || evaluation.Steps[2].State != "current" {
			t.Fatalf("%s should only verify the earlier steps: %+v", tc.name, evaluation.Steps)
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("%s evaluation is not JSON-safe: %v", tc.name, err)
		}
	}

	// A spare_part row without spare_parts_inventory is not selectable: the
	// handler rejects any selected part without an inventory row.
	noInventoryName := "قطعهٔ بدون موجودی جوجو-خدمات"
	noInventoryID := insertCoachLookup(t, application, "spare_part", "id_spare_part", "name_spare_part", noInventoryName)
	before = coachMachineryServiceRowCounts(t, application)

	noInventory := fixture.draft
	noInventory.SparePartID = noInventoryID
	evaluation := evaluateCoachMachineryService(application, graph, noInventory)
	if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
		t.Fatalf("spare part without inventory status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding := requireCoachMachineryServiceFinding(t, graph, evaluation, "E-002")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "INVALID_SPARE_PART" ||
		finding.NextAction == nil || finding.NextAction.Field != "spare_part_id" ||
		!strings.Contains(finding.Message, "موجودی") || finding.Numbers["spare_part_id"] != float64(noInventoryID) {
		t.Fatalf("spare part without inventory guidance=%+v", finding)
	}
	if len(evaluation.Findings) != 1 {
		t.Fatalf("spare part without inventory should produce one E-002 finding: %+v", evaluation.Findings)
	}
	if states := coachMachineryServiceStepStates(evaluation); states != "done,done,current,remaining" {
		t.Fatalf("spare part without inventory step states=%s: %+v", states, evaluation.Steps)
	}
	if _, err := json.Marshal(evaluation); err != nil {
		t.Fatalf("spare part without inventory evaluation is not JSON-safe: %v", err)
	}

	requireCoachMachineryServiceRowsUnchanged(t, application, before)
	if got := coachMachineryServiceInventory(t, application, fixture.sparePartID); got != stockBefore {
		t.Fatalf("spare-part evaluations changed inventory: got=%d want=%d", got, stockBefore)
	}
}

func TestSupervisorMachineryServiceValidatesQuantityAndStock(t *testing.T) {
	fixture := newCoachMachineryServiceFixture(t)
	application := fixture.application
	graph := coachMachineryServiceGraph(t)
	before := coachMachineryServiceRowCounts(t, application)
	stockBefore := coachMachineryServiceInventory(t, application, fixture.sparePartID)

	for _, tc := range []struct {
		name         string
		quantity     float64
		echoesNumber bool
	}{
		{name: "zero", quantity: 0, echoesNumber: true},
		{name: "negative", quantity: -2, echoesNumber: true},
		{name: "fraction", quantity: 1.5, echoesNumber: true},
		{name: "NaN", quantity: math.NaN()},
		{name: "positive infinity", quantity: math.Inf(1)},
		{name: "negative infinity", quantity: math.Inf(-1)},
	} {
		invalid := fixture.draft
		invalid.Quantity = tc.quantity
		evaluation := evaluateCoachMachineryService(application, graph, invalid)
		if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
			t.Fatalf("%s quantity status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachMachineryServiceFinding(t, graph, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "INVALID_QUANTITY" ||
			finding.NextAction == nil || finding.NextAction.Tab != "machinery-services" || finding.NextAction.Field != "quantity" ||
			!strings.Contains(finding.Message, "تعداد") {
			t.Fatalf("%s quantity guidance=%+v", tc.name, finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("%s quantity must be a plain guide: %+v", tc.name, evaluation.Findings)
		}
		if tc.echoesNumber {
			if finding.Numbers["quantity"] != tc.quantity {
				t.Fatalf("%s quantity should echo the submitted number: %+v", tc.name, finding.Numbers)
			}
		} else if _, echoed := finding.Numbers["quantity"]; echoed {
			t.Fatalf("%s quantity must not echo a non-finite number: %+v", tc.name, finding.Numbers)
		}
		if states := coachMachineryServiceStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("%s quantity step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		if evaluation.Steps[2].State == "done" {
			t.Fatalf("%s quantity marked the spare_parts step done: %+v", tc.name, evaluation.Steps)
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("%s quantity evaluation is not JSON-safe: %v", tc.name, err)
		}
	}

	short := fixture.draft
	short.Quantity = float64(fixture.stock + 1)
	evaluation := evaluateCoachMachineryService(application, graph, short)
	if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
		t.Fatalf("insufficient stock status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding := requireCoachMachineryServiceFinding(t, graph, evaluation, "E-002")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "INSUFFICIENT_SPARE_PART_STOCK" ||
		finding.NextAction == nil || finding.NextAction.Tab != "machinery-services" || finding.NextAction.Field != "quantity" ||
		!strings.Contains(finding.Message, "موجودی") || !strings.Contains(finding.Message, fixture.sparePartName) {
		t.Fatalf("insufficient stock guidance=%+v", finding)
	}
	if finding.Numbers["available"] != float64(fixture.stock) ||
		finding.Numbers["requested"] != float64(fixture.stock+1) ||
		finding.Numbers["deficit"] != 1 {
		t.Fatalf("insufficient stock numbers=%+v", finding.Numbers)
	}
	if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
		t.Fatalf("insufficient stock must be a plain guide: %+v", evaluation.Findings)
	}
	if states := coachMachineryServiceStepStates(evaluation); states != "done,done,current,remaining" {
		t.Fatalf("insufficient stock step states=%s: %+v", states, evaluation.Steps)
	}
	if _, err := json.Marshal(evaluation); err != nil {
		t.Fatalf("insufficient stock evaluation is not JSON-safe: %v", err)
	}
	requireCoachMachineryServiceRowsUnchanged(t, application, before)
	if got := coachMachineryServiceInventory(t, application, fixture.sparePartID); got != stockBefore {
		t.Fatalf("insufficient-stock evaluation changed inventory: got=%d want=%d", got, stockBefore)
	}

	// Spending exactly the available stock is allowed; the coach only reports
	// that stock is enough and never subtracts it itself.
	exact := fixture.draft
	exact.Quantity = float64(fixture.stock)
	evaluation = evaluateCoachMachineryService(application, graph, exact)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 || !evaluation.Success {
		t.Fatalf("quantity equal to stock should be ALLOW: status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if states := coachMachineryServiceStepStates(evaluation); states != "done,done,done,current" {
		t.Fatalf("quantity equal to stock step states=%s: %+v", states, evaluation.Steps)
	}
	if !strings.Contains(evaluation.Steps[2].Evidence, "stock_before=10") ||
		!strings.Contains(evaluation.Steps[2].Evidence, "quantity=10") ||
		!strings.Contains(evaluation.Steps[2].Evidence, "stock_after=0") {
		t.Fatalf("exact-stock evidence=%q", evaluation.Steps[2].Evidence)
	}
	requireCoachMachineryServiceRowsUnchanged(t, application, before)
	if got := coachMachineryServiceInventory(t, application, fixture.sparePartID); got != stockBefore {
		t.Fatalf("exact-stock evaluation changed inventory: got=%d want=%d", got, stockBefore)
	}
}

func TestSupervisorMachineryServiceTreatsEditingAsUnknown(t *testing.T) {
	fixture := newCoachMachineryServiceFixture(t)
	application := fixture.application
	graph := coachMachineryServiceGraph(t)
	before := coachMachineryServiceRowCounts(t, application)
	stockBefore := coachMachineryServiceInventory(t, application, fixture.sparePartID)

	for name, mutate := range map[string]func(*supervisorMachineryServiceDraft){
		"id":         func(d *supervisorMachineryServiceDraft) { d.ID = 42 },
		"editing_id": func(d *supervisorMachineryServiceDraft) { d.EditingID = 43 },
	} {
		editing := fixture.draft
		mutate(&editing)
		evaluation := evaluateCoachMachineryService(application, graph, editing)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("%s: edit draft status=%s findings=%+v", name, evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachMachineryServiceFinding(t, graph, evaluation, "PILOT-EDIT-001")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "EDIT_NOT_SUPPORTED" {
			t.Fatalf("%s: edit guidance=%+v", name, finding)
		}
		if !strings.Contains(finding.Message, "ویرایش") || !strings.Contains(finding.Message, "ماشین‌آلات") {
			t.Fatalf("%s: edit message should explain this is only for a new machinery service: %q", name, finding.Message)
		}
		if len(evaluation.Findings) != 1 {
			t.Fatalf("%s: editing must not fall through to new-record guidance: %+v", name, evaluation.Findings)
		}
		if states := coachMachineryServiceStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("%s: edit step states=%s: %+v", name, states, evaluation.Steps)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" {
				t.Fatalf("%s: edit marked a step done: %+v", name, evaluation.Steps)
			}
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("%s: edit evaluation is not JSON-safe: %v", name, err)
		}
	}

	// Editing wins even when the rest of the draft would fail validation.
	emptyEdit := supervisorMachineryServiceDraft{EditingID: 7}
	evaluation := evaluateCoachMachineryService(application, graph, emptyEdit)
	if evaluation.GlobalStatus != "UNKNOWN" || len(evaluation.Findings) != 1 || !hasCoachRule(evaluation, "PILOT-EDIT-001") {
		t.Fatalf("empty editing draft should be UNKNOWN PILOT-EDIT-001 only: %+v", evaluation)
	}
	requireCoachMachineryServiceRowsUnchanged(t, application, before)
	if got := coachMachineryServiceInventory(t, application, fixture.sparePartID); got != stockBefore {
		t.Fatalf("edit evaluations changed inventory: got=%d want=%d", got, stockBefore)
	}

	// Editing needs no database read at all: the result must not change when
	// the database is unavailable.
	if err := application.db.Close(); err != nil {
		t.Fatal(err)
	}
	afterClose := fixture.draft
	afterClose.ID = 42
	evaluation = evaluateCoachMachineryService(application, graph, afterClose)
	if evaluation.GlobalStatus != "UNKNOWN" || len(evaluation.Findings) != 1 || !hasCoachRule(evaluation, "PILOT-EDIT-001") {
		t.Fatalf("edit with closed database should stay UNKNOWN PILOT-EDIT-001: %+v", evaluation)
	}
}

func TestSupervisorMachineryServiceReportsUnknownWhenFactsUnavailable(t *testing.T) {
	requireUnknown := func(t *testing.T, graph *supervisorgraph.Graph, evaluation supervisorEvaluation, wantStates string) {
		t.Helper()
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachMachineryServiceFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("unknown-facts guidance=%+v", finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("database failure must be UNKNOWN G-002 only: %+v", evaluation.Findings)
		}
		if states := coachMachineryServiceStepStates(evaluation); states != wantStates {
			t.Fatalf("database failure step states=%s, want %s: %+v", states, wantStates, evaluation.Steps)
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("database failure evaluation is not JSON-safe: %v", err)
		}
	}

	t.Run("closed database", func(t *testing.T) {
		fixture := newCoachMachineryServiceFixture(t)
		graph := coachMachineryServiceGraph(t)
		if err := fixture.application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachMachineryService(fixture.application, graph, fixture.draft)
		requireUnknown(t, graph, evaluation, "current,remaining,remaining,remaining")
	})

	t.Run("missing service_type table", func(t *testing.T) {
		fixture := newCoachMachineryServiceFixture(t)
		graph := coachMachineryServiceGraph(t)
		if _, err := fixture.application.exec(`DROP TABLE service_type`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachMachineryService(fixture.application, graph, fixture.draft)
		requireUnknown(t, graph, evaluation, "current,remaining,remaining,remaining")
		if count := rowCount(t, fixture.application, "machinery_service"); count != 0 {
			t.Fatalf("evaluation with missing service_type wrote machinery_service rows: count=%d", count)
		}
	})

	t.Run("missing operator_name table", func(t *testing.T) {
		fixture := newCoachMachineryServiceFixture(t)
		graph := coachMachineryServiceGraph(t)
		if _, err := fixture.application.exec(`DROP TABLE operator_name`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachMachineryService(fixture.application, graph, fixture.draft)
		requireUnknown(t, graph, evaluation, "done,current,remaining,remaining")
		if count := rowCount(t, fixture.application, "machinery_service"); count != 0 {
			t.Fatalf("evaluation with missing operator_name wrote machinery_service rows: count=%d", count)
		}
		if got := coachMachineryServiceInventory(t, fixture.application, fixture.sparePartID); got != fixture.stock {
			t.Fatalf("evaluation with missing operator_name changed inventory: got=%d want=%d", got, fixture.stock)
		}
	})

	t.Run("missing spare_parts_inventory table", func(t *testing.T) {
		fixture := newCoachMachineryServiceFixture(t)
		graph := coachMachineryServiceGraph(t)
		if _, err := fixture.application.exec(`DROP TABLE spare_parts_inventory`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachMachineryService(fixture.application, graph, fixture.draft)
		requireUnknown(t, graph, evaluation, "done,done,current,remaining")
		if count := rowCount(t, fixture.application, "machinery_service"); count != 0 {
			t.Fatalf("evaluation with missing spare_parts_inventory wrote machinery_service rows: count=%d", count)
		}
	})

	t.Run("missing spare_part table", func(t *testing.T) {
		fixture := newCoachMachineryServiceFixture(t)
		graph := coachMachineryServiceGraph(t)
		if _, err := fixture.application.exec(`DROP TABLE spare_part`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachMachineryService(fixture.application, graph, fixture.draft)
		requireUnknown(t, graph, evaluation, "done,done,current,remaining")
		if count := rowCount(t, fixture.application, "machinery_service"); count != 0 {
			t.Fatalf("evaluation with missing spare_part wrote machinery_service rows: count=%d", count)
		}
		if got := coachMachineryServiceInventory(t, fixture.application, fixture.sparePartID); got != fixture.stock {
			t.Fatalf("evaluation with missing spare_part changed inventory: got=%d want=%d", got, fixture.stock)
		}
	})
}
