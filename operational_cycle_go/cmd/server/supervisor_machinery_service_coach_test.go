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

// insertCoachMachineryServiceRow seeds one existing machinery_service row so
// the edit-draft tests have a real target for machineryServices()' UPDATE
// branch. This is test fixture setup only; the evaluator itself only reads.
func insertCoachMachineryServiceRow(t *testing.T, application *app, sparePartID int64, quantity float64) int64 {
	t.Helper()
	result, err := application.exec(
		`INSERT INTO machinery_service (machinery_name, service_date, spare_part_id, quantity_spare, description_service, operator_name) VALUES (?,?,?,?,?,?)`,
		"ماشین قبلی جوجو-خدمات ماشین", "1405/09/01", nullID(sparePartID), quantity, "رکورد قبلی آزمایشی", "اپراتور قبلی جوجو")
	if err != nil {
		t.Fatal(err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// coachMachineryServiceRowSnapshot returns every column machineryServices()
// writes for one row so the edit tests can prove the evaluator left the
// target untouched.
func coachMachineryServiceRowSnapshot(t *testing.T, application *app, id int64) string {
	t.Helper()
	var machineryName, serviceDate, description, operatorName string
	var serviceTypeID, sparePartID, quantity int64
	err := application.queryRow(`SELECT COALESCE(machinery_name,''), COALESCE(service_date,''), COALESCE(service_type_id,0),
		COALESCE(spare_part_id,0), COALESCE(quantity_spare,1), COALESCE(description_service,''), COALESCE(operator_name,'')
		FROM machinery_service WHERE id_machinery_service=?`, id).Scan(&machineryName, &serviceDate, &serviceTypeID, &sparePartID, &quantity, &description, &operatorName)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%s|%s|%d|%d|%d|%s|%s", machineryName, serviceDate, serviceTypeID, sparePartID, quantity, description, operatorName)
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
	raw := `{"id":11,"editing_id":12,"machinery_name":"ماشین آزمایشی","service_date":"1405/10/11","service_type_id":13,"spare_part_id":14,"quantity":15,"description":"توضیح آزمایشی","operator_name":"اپراتور آزمایشی","delete":true}`
	if err := json.Unmarshal([]byte(raw), &draft); err != nil {
		t.Fatal(err)
	}
	if draft.ID != 11 || draft.EditingID != 12 || draft.MachineryName != "ماشین آزمایشی" ||
		draft.ServiceDate != "1405/10/11" || draft.ServiceTypeID != 13 || draft.SparePartID != 14 ||
		draft.Quantity != 15 || draft.Description != "توضیح آزمایشی" || draft.OperatorName != "اپراتور آزمایشی" || !draft.Delete {
		t.Fatalf("draft JSON fields do not match the form names: %+v", draft)
	}
}

func TestSupervisorMachineryServiceReadyDraftAllowsWithoutWriting(t *testing.T) {
	fixture := newCoachMachineryServiceFixture(t)
	application, draft := fixture.application, fixture.draft
	graph := coachMachineryServiceGraph(t)
	for _, ruleID := range []string{"E-002", "G-002"} {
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

func TestSupervisorMachineryServiceEditAllowsWithoutWriting(t *testing.T) {
	fixture := newCoachMachineryServiceFixture(t)
	application := fixture.application
	graph := coachMachineryServiceGraph(t)
	rowID := insertCoachMachineryServiceRow(t, application, fixture.sparePartID, fixture.draft.Quantity)
	before := coachMachineryServiceRowCounts(t, application)
	beforeRow := coachMachineryServiceRowSnapshot(t, application, rowID)
	stockBefore := coachMachineryServiceInventory(t, application, fixture.sparePartID)

	for _, tc := range []struct {
		name   string
		mutate func(*supervisorMachineryServiceDraft)
	}{
		{name: "editing_id", mutate: func(d *supervisorMachineryServiceDraft) { d.EditingID = rowID }},
		{name: "id", mutate: func(d *supervisorMachineryServiceDraft) { d.ID = rowID }},
		{name: "both", mutate: func(d *supervisorMachineryServiceDraft) { d.ID, d.EditingID = rowID, rowID }},
		{name: "id wins over a different editing_id", mutate: func(d *supervisorMachineryServiceDraft) { d.ID, d.EditingID = rowID, rowID+500 }},
	} {
		edit := fixture.draft
		tc.mutate(&edit)
		evaluation := evaluateCoachMachineryService(application, graph, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("%s: valid machinery-service edit should be ALLOW without findings: %+v", tc.name, evaluation)
		}
		if evaluation.Operation != "machinery_service.update" || evaluation.Surface != "machinery-services" ||
			evaluation.EvaluatorID != "evaluator:coach-machinery-service" || evaluation.WorkflowID != "W-S03" {
			t.Fatalf("%s: edit metadata is wrong: %+v", tc.name, evaluation)
		}
		if states := coachMachineryServiceStepStates(evaluation); states != "done,done,done,current" {
			t.Fatalf("%s: edit step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, fmt.Sprintf("edit_id=%d exists=true", rowID)) {
			t.Fatalf("%s: draft_fields evidence should carry the verified edit target: %q", tc.name, evidence)
		}
		if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, fmt.Sprintf("old_spare_part_id=%d old_quantity=3", fixture.sparePartID)) ||
			!strings.Contains(evidence, "old_stock_before=10 restored_quantity=3 old_stock_after=13") ||
			!strings.Contains(evidence, "stock_before=10 restore_quantity=3 available_after_restore=13 quantity=3 stock_after=10") {
			t.Fatalf("%s: spare_parts evidence should show the old stock restored before the new quantity is checked: %q", tc.name, evidence)
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("%s: edit evaluation is not JSON-safe: %v", tc.name, err)
		}
	}

	requireCoachMachineryServiceRowsUnchanged(t, application, before)
	if afterRow := coachMachineryServiceRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("edit evaluator changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
	if got := coachMachineryServiceInventory(t, application, fixture.sparePartID); got != stockBefore || got != fixture.stock {
		t.Fatalf("edit evaluations changed inventory: got=%d want=%d", got, stockBefore)
	}

	// Optional fields stay optional on an edit, and clearing the part restores
	// the old quantity in the handler's stock accounting without any writes.
	optional := supervisorMachineryServiceDraft{
		MachineryName: "ماشین بدون قطعهٔ ویرایشی جوجو",
		ServiceDate:   "1405/10/11",
		EditingID:     rowID,
		Quantity:      1,
	}
	evaluation := evaluateCoachMachineryService(application, graph, optional)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 || evaluation.Operation != "machinery_service.update" {
		t.Fatalf("optional-field edit should be ALLOW: %+v", evaluation)
	}
	if states := coachMachineryServiceStepStates(evaluation); states != "done,done,done,current" {
		t.Fatalf("optional-field edit step states=%s: %+v", states, evaluation.Steps)
	}
	if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, fmt.Sprintf("old_spare_part_id=%d old_quantity=3", fixture.sparePartID)) ||
		!strings.Contains(evidence, "old_stock_before=10 restored_quantity=3 old_stock_after=13") ||
		!strings.Contains(evidence, "spare_part_id=0") || !strings.Contains(evidence, "quantity=0") {
		t.Fatalf("clearing the part should report the restored old stock: %q", evidence)
	}
	requireCoachMachineryServiceRowsUnchanged(t, application, before)
	if afterRow := coachMachineryServiceRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("optional-field edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
	if got := coachMachineryServiceInventory(t, application, fixture.sparePartID); got != stockBefore {
		t.Fatalf("optional-field edit changed inventory: got=%d want=%d", got, stockBefore)
	}
}

func TestSupervisorMachineryServiceEditGuidesMissingRow(t *testing.T) {
	fixture := newCoachMachineryServiceFixture(t)
	application := fixture.application
	graph := coachMachineryServiceGraph(t)
	before := coachMachineryServiceRowCounts(t, application)
	stockBefore := coachMachineryServiceInventory(t, application, fixture.sparePartID)

	for _, tc := range []struct {
		name   string
		wantID int64
		mutate func(*supervisorMachineryServiceDraft)
	}{
		{name: "editing_id", wantID: 4242, mutate: func(d *supervisorMachineryServiceDraft) { d.EditingID = 4242 }},
		{name: "id", wantID: 4243, mutate: func(d *supervisorMachineryServiceDraft) { d.ID = 4243 }},
		{name: "both", wantID: 4244, mutate: func(d *supervisorMachineryServiceDraft) { d.ID, d.EditingID = 4244, 4244 }},
		{name: "id wins over a different editing_id", wantID: 4245, mutate: func(d *supervisorMachineryServiceDraft) { d.ID, d.EditingID = 4245, 4246 }},
	} {
		edit := fixture.draft
		tc.mutate(&edit)
		evaluation := evaluateCoachMachineryService(application, graph, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" {
			t.Fatalf("%s: missing edit target status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		if evaluation.Operation != "machinery_service.update" {
			t.Fatalf("%s: missing edit target operation=%q", tc.name, evaluation.Operation)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("%s: missing edit target should only guide the missing row: %+v", tc.name, evaluation.Findings)
		}
		finding := requireCoachMachineryServiceFinding(t, graph, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "MACHINERY_SERVICE_NOT_FOUND" || finding.NextAction == nil ||
			finding.NextAction.Tab != "machinery-services" || finding.NextAction.Field != "id" ||
			finding.Numbers["edit_id"] != float64(tc.wantID) ||
			!strings.Contains(finding.Message, fmt.Sprintf("%d", tc.wantID)) || !strings.Contains(finding.Message, "پیدا نشد") {
			t.Fatalf("%s: missing edit target guidance=%+v", tc.name, finding)
		}
		if states := coachMachineryServiceStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("%s: missing edit target step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" {
				t.Fatalf("%s: missing edit target marked a step done: %+v", tc.name, evaluation.Steps)
			}
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("%s: missing edit evaluation is not JSON-safe: %v", tc.name, err)
		}
	}

	// An edit draft with an empty form is still checked against the row it
	// names: the missing row is guided as E-002, not the old blanket
	// PILOT-EDIT-001 UNKNOWN.
	emptyEdit := supervisorMachineryServiceDraft{EditingID: 7}
	evaluation := evaluateCoachMachineryService(application, graph, emptyEdit)
	if evaluation.GlobalStatus != "GUIDE" || hasCoachRule(evaluation, "PILOT-EDIT-001") {
		t.Fatalf("empty editing draft should guide the missing row, not PILOT-EDIT-001: %+v", evaluation)
	}
	finding := requireCoachMachineryServiceFinding(t, graph, evaluation, "E-002")
	if finding.ReasonCode != "MACHINERY_SERVICE_NOT_FOUND" || finding.Numbers["edit_id"] != 7 {
		t.Fatalf("empty editing draft guidance=%+v", finding)
	}
	requireCoachMachineryServiceRowsUnchanged(t, application, before)
	if got := coachMachineryServiceInventory(t, application, fixture.sparePartID); got != stockBefore {
		t.Fatalf("missing-row edit evaluations changed inventory: got=%d want=%d", got, stockBefore)
	}
}

func TestSupervisorMachineryServiceEditUsesCreateFieldRules(t *testing.T) {
	fixture := newCoachMachineryServiceFixture(t)
	application := fixture.application
	graph := coachMachineryServiceGraph(t)
	rowID := insertCoachMachineryServiceRow(t, application, fixture.sparePartID, fixture.draft.Quantity)
	before := coachMachineryServiceRowCounts(t, application)
	beforeRow := coachMachineryServiceRowSnapshot(t, application, rowID)
	stockBefore := coachMachineryServiceInventory(t, application, fixture.sparePartID)

	for _, tc := range []struct {
		name       string
		reason     string
		field      string
		wantStates string
		mutate     func(*supervisorMachineryServiceDraft)
	}{
		{name: "missing machinery_name", reason: "DRAFT_INCOMPLETE", field: "form", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorMachineryServiceDraft) { d.MachineryName = "   " }},
		{name: "missing service_date", reason: "DRAFT_INCOMPLETE", field: "form", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorMachineryServiceDraft) { d.ServiceDate = "\t" }},
		{name: "negative service_type_id", reason: "INVALID_SERVICE_TYPE", field: "service_type_id", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorMachineryServiceDraft) { d.ServiceTypeID = -4 }},
		{name: "unknown service_type_id", reason: "INVALID_SERVICE_TYPE", field: "service_type_id", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorMachineryServiceDraft) { d.ServiceTypeID = 987654 }},
		{name: "unknown operator_name", reason: "INVALID_OPERATOR", field: "operator_name", wantStates: "done,current,remaining,remaining",
			mutate: func(d *supervisorMachineryServiceDraft) {
				d.OperatorName = "اپراتور ناموجود جوجو-خدمات"
			}},
		{name: "negative spare_part_id", reason: "INVALID_SPARE_PART", field: "spare_part_id", wantStates: "done,done,current,remaining",
			mutate: func(d *supervisorMachineryServiceDraft) { d.SparePartID = -5 }},
		{name: "unknown spare_part_id", reason: "INVALID_SPARE_PART", field: "spare_part_id", wantStates: "done,done,current,remaining",
			mutate: func(d *supervisorMachineryServiceDraft) { d.SparePartID = 987654 }},
		{name: "invalid quantity", reason: "INVALID_QUANTITY", field: "quantity", wantStates: "done,done,current,remaining",
			mutate: func(d *supervisorMachineryServiceDraft) { d.Quantity = 0 }},
		{name: "quantity over restored stock", reason: "INSUFFICIENT_SPARE_PART_STOCK", field: "quantity", wantStates: "done,done,current,remaining",
			mutate: func(d *supervisorMachineryServiceDraft) { d.Quantity = 14 }},
	} {
		edit := fixture.draft
		edit.EditingID = rowID
		tc.mutate(&edit)
		evaluation := evaluateCoachMachineryService(application, graph, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" {
			t.Fatalf("%s: invalid edit field status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		if evaluation.Operation != "machinery_service.update" {
			t.Fatalf("%s: invalid edit field operation=%q", tc.name, evaluation.Operation)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("%s: invalid edit field should be plain E-002 field guidance: %+v", tc.name, evaluation.Findings)
		}
		finding := requireCoachMachineryServiceFinding(t, graph, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != tc.reason ||
			finding.NextAction == nil || finding.NextAction.Tab != "machinery-services" || finding.NextAction.Field != tc.field {
			t.Fatalf("%s: invalid edit field guidance=%+v", tc.name, finding)
		}
		if states := coachMachineryServiceStepStates(evaluation); states != tc.wantStates {
			t.Fatalf("%s: invalid edit field step states=%s want=%s: %+v", tc.name, states, tc.wantStates, evaluation.Steps)
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("%s: invalid edit evaluation is not JSON-safe: %v", tc.name, err)
		}
	}

	requireCoachMachineryServiceRowsUnchanged(t, application, before)
	if afterRow := coachMachineryServiceRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("invalid edit evaluations changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
	if got := coachMachineryServiceInventory(t, application, fixture.sparePartID); got != stockBefore {
		t.Fatalf("invalid edit evaluations changed inventory: got=%d want=%d", got, stockBefore)
	}
}

func TestSupervisorMachineryServiceEditMirrorsSparePartStock(t *testing.T) {
	fixture := newCoachMachineryServiceFixture(t)
	application := fixture.application
	graph := coachMachineryServiceGraph(t)

	secondPartName := "قطعهٔ دوم جوجو-خدمات ماشین"
	secondPartID := insertCoachLookup(t, application, "spare_part", "id_spare_part", "name_spare_part", secondPartName)
	if _, err := application.exec(
		`INSERT INTO spare_parts_inventory (spare_part_id, part_name, part_number, quantity, condition_status) VALUES (?,?,?,?,?)`,
		secondPartID, secondPartName, "JOJO-MS-002", 5, "سالم"); err != nil {
		t.Fatal(err)
	}
	rowID := insertCoachMachineryServiceRow(t, application, fixture.sparePartID, fixture.draft.Quantity)
	before := coachMachineryServiceRowCounts(t, application)
	beforeRow := coachMachineryServiceRowSnapshot(t, application, rowID)
	stockA := coachMachineryServiceInventory(t, application, fixture.sparePartID)
	stockB := coachMachineryServiceInventory(t, application, secondPartID)

	// Same part: current stock 10 plus the restored old quantity 3 makes 13
	// available to the new quantity (the handler restores before it consumes).
	atLimit := fixture.draft
	atLimit.EditingID = rowID
	atLimit.Quantity = 13
	evaluation := evaluateCoachMachineryService(application, graph, atLimit)
	if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("quantity equal to restored stock should be ALLOW: status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if evaluation.Operation != "machinery_service.update" {
		t.Fatalf("restored-stock edit operation=%q", evaluation.Operation)
	}
	if states := coachMachineryServiceStepStates(evaluation); states != "done,done,done,current" {
		t.Fatalf("restored-stock edit step states=%s: %+v", states, evaluation.Steps)
	}
	if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "available_after_restore=13 quantity=13 stock_after=0") {
		t.Fatalf("restored-stock evidence=%q", evidence)
	}
	requireCoachMachineryServiceRowsUnchanged(t, application, before)
	if afterRow := coachMachineryServiceRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("restored-stock edit changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
	if got := coachMachineryServiceInventory(t, application, fixture.sparePartID); got != stockA || got != fixture.stock {
		t.Fatalf("restored-stock edit changed inventory: got=%d want=%d", got, stockA)
	}

	overLimit := fixture.draft
	overLimit.EditingID = rowID
	overLimit.Quantity = 14
	evaluation = evaluateCoachMachineryService(application, graph, overLimit)
	if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
		t.Fatalf("quantity over restored stock status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
		t.Fatalf("quantity over restored stock should be plain E-002 guidance: %+v", evaluation.Findings)
	}
	finding := requireCoachMachineryServiceFinding(t, graph, evaluation, "E-002")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "INSUFFICIENT_SPARE_PART_STOCK" ||
		finding.NextAction == nil || finding.NextAction.Tab != "machinery-services" || finding.NextAction.Field != "quantity" ||
		finding.Numbers["available"] != 13 || finding.Numbers["requested"] != 14 || finding.Numbers["deficit"] != 1 ||
		!strings.Contains(finding.Message, fixture.sparePartName) || !strings.Contains(finding.Message, "13") ||
		!strings.Contains(finding.Message, "14") {
		t.Fatalf("quantity over restored stock guidance=%+v", finding)
	}
	if states := coachMachineryServiceStepStates(evaluation); states != "done,done,current,remaining" {
		t.Fatalf("quantity over restored stock step states=%s: %+v", states, evaluation.Steps)
	}
	if _, err := json.Marshal(evaluation); err != nil {
		t.Fatalf("quantity over restored stock evaluation is not JSON-safe: %v", err)
	}
	requireCoachMachineryServiceRowsUnchanged(t, application, before)

	// Different part: the old part is restored but its quantity is not
	// available to the new part; the new part is checked against its own 5.
	switchExact := fixture.draft
	switchExact.EditingID = rowID
	switchExact.SparePartID = secondPartID
	switchExact.Quantity = 5
	evaluation = evaluateCoachMachineryService(application, graph, switchExact)
	if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 || evaluation.Operation != "machinery_service.update" {
		t.Fatalf("switching part with exactly enough stock should be ALLOW: %+v", evaluation)
	}
	if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, fmt.Sprintf("old_spare_part_id=%d old_quantity=3", fixture.sparePartID)) ||
		!strings.Contains(evidence, "old_stock_before=10 restored_quantity=3 old_stock_after=13") ||
		!strings.Contains(evidence, fmt.Sprintf("spare_part_id=%d", secondPartID)) ||
		!strings.Contains(evidence, "stock_before=5 restore_quantity=0 available_after_restore=5 quantity=5 stock_after=0") {
		t.Fatalf("switching-part evidence=%q", evidence)
	}

	switchOver := switchExact
	switchOver.Quantity = 6
	evaluation = evaluateCoachMachineryService(application, graph, switchOver)
	if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
		t.Fatalf("switching part over stock status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding = requireCoachMachineryServiceFinding(t, graph, evaluation, "E-002")
	if finding.ReasonCode != "INSUFFICIENT_SPARE_PART_STOCK" || finding.Numbers["available"] != 5 ||
		finding.Numbers["requested"] != 6 || finding.Numbers["deficit"] != 1 || !strings.Contains(finding.Message, secondPartName) {
		t.Fatalf("switching part over stock guidance=%+v", finding)
	}
	if states := coachMachineryServiceStepStates(evaluation); states != "done,done,current,remaining" {
		t.Fatalf("switching part over stock step states=%s: %+v", states, evaluation.Steps)
	}
	requireCoachMachineryServiceRowsUnchanged(t, application, before)
	if afterRow := coachMachineryServiceRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("switching-part edits changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
	if got := coachMachineryServiceInventory(t, application, fixture.sparePartID); got != stockA {
		t.Fatalf("switching-part edits changed the old part stock: got=%d want=%d", got, stockA)
	}
	if got := coachMachineryServiceInventory(t, application, secondPartID); got != stockB {
		t.Fatalf("switching-part edits changed the new part stock: got=%d want=%d", got, stockB)
	}

	// A legacy NULL quantity_spare is restored as 1, exactly like the
	// handler's COALESCE(quantity_spare,1).
	legacyID := insertCoachMachineryServiceRow(t, application, fixture.sparePartID, 0)
	if _, err := application.exec(`UPDATE machinery_service SET quantity_spare=NULL WHERE id_machinery_service=?`, legacyID); err != nil {
		t.Fatal(err)
	}
	before = coachMachineryServiceRowCounts(t, application)
	legacy := fixture.draft
	legacy.EditingID = legacyID
	legacy.Quantity = 11
	evaluation = evaluateCoachMachineryService(application, graph, legacy)
	if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("legacy NULL old quantity at restored limit should be ALLOW: %+v", evaluation)
	}
	if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "old_quantity=1") ||
		!strings.Contains(evidence, "available_after_restore=11 quantity=11 stock_after=0") {
		t.Fatalf("legacy NULL old quantity evidence=%q", evidence)
	}
	legacyOver := legacy
	legacyOver.Quantity = 12
	evaluation = evaluateCoachMachineryService(application, graph, legacyOver)
	if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
		t.Fatalf("legacy NULL old quantity over limit status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding = requireCoachMachineryServiceFinding(t, graph, evaluation, "E-002")
	if finding.ReasonCode != "INSUFFICIENT_SPARE_PART_STOCK" || finding.Numbers["available"] != 11 ||
		finding.Numbers["requested"] != 12 || finding.Numbers["deficit"] != 1 {
		t.Fatalf("legacy NULL old quantity over limit guidance=%+v", finding)
	}
	requireCoachMachineryServiceRowsUnchanged(t, application, before)
	if afterRow := coachMachineryServiceRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("legacy-quantity edits changed the original edit row: before=%q after=%q", beforeRow, afterRow)
	}
	if got := coachMachineryServiceInventory(t, application, fixture.sparePartID); got != stockA {
		t.Fatalf("legacy-quantity edits changed inventory: got=%d want=%d", got, stockA)
	}
	if got := coachMachineryServiceInventory(t, application, secondPartID); got != stockB {
		t.Fatalf("legacy-quantity edits changed second part inventory: got=%d want=%d", got, stockB)
	}
}

func TestSupervisorMachineryServiceEditReportsUnknownWhenFactsUnavailable(t *testing.T) {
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
		if evaluation.Operation != "machinery_service.update" {
			t.Fatalf("database failure edit operation=%q", evaluation.Operation)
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
		rowID := insertCoachMachineryServiceRow(t, fixture.application, fixture.sparePartID, fixture.draft.Quantity)
		edit := fixture.draft
		edit.EditingID = rowID
		if err := fixture.application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachMachineryService(fixture.application, graph, edit)
		requireUnknown(t, graph, evaluation, "current,remaining,remaining,remaining")
	})

	t.Run("missing machinery_service table", func(t *testing.T) {
		fixture := newCoachMachineryServiceFixture(t)
		graph := coachMachineryServiceGraph(t)
		rowID := insertCoachMachineryServiceRow(t, fixture.application, fixture.sparePartID, fixture.draft.Quantity)
		edit := fixture.draft
		edit.EditingID = rowID
		if _, err := fixture.application.exec(`DROP TABLE machinery_service`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachMachineryService(fixture.application, graph, edit)
		requireUnknown(t, graph, evaluation, "current,remaining,remaining,remaining")
		if got := coachMachineryServiceInventory(t, fixture.application, fixture.sparePartID); got != fixture.stock {
			t.Fatalf("missing machinery_service edit changed inventory: got=%d want=%d", got, fixture.stock)
		}
	})

	t.Run("missing service_type table while editing", func(t *testing.T) {
		fixture := newCoachMachineryServiceFixture(t)
		graph := coachMachineryServiceGraph(t)
		rowID := insertCoachMachineryServiceRow(t, fixture.application, fixture.sparePartID, fixture.draft.Quantity)
		beforeRow := coachMachineryServiceRowSnapshot(t, fixture.application, rowID)
		edit := fixture.draft
		edit.EditingID = rowID
		if _, err := fixture.application.exec(`DROP TABLE service_type`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachMachineryService(fixture.application, graph, edit)
		requireUnknown(t, graph, evaluation, "current,remaining,remaining,remaining")
		if afterRow := coachMachineryServiceRowSnapshot(t, fixture.application, rowID); afterRow != beforeRow {
			t.Fatalf("service_type read failure changed the edited row: before=%q after=%q", beforeRow, afterRow)
		}
		if got := coachMachineryServiceInventory(t, fixture.application, fixture.sparePartID); got != fixture.stock {
			t.Fatalf("service_type read failure changed inventory: got=%d want=%d", got, fixture.stock)
		}
	})

	t.Run("missing spare_parts_inventory table while editing", func(t *testing.T) {
		fixture := newCoachMachineryServiceFixture(t)
		graph := coachMachineryServiceGraph(t)
		rowID := insertCoachMachineryServiceRow(t, fixture.application, fixture.sparePartID, fixture.draft.Quantity)
		beforeRow := coachMachineryServiceRowSnapshot(t, fixture.application, rowID)
		edit := fixture.draft
		edit.EditingID = rowID
		if _, err := fixture.application.exec(`DROP TABLE spare_parts_inventory`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachMachineryService(fixture.application, graph, edit)
		requireUnknown(t, graph, evaluation, "done,done,current,remaining")
		if afterRow := coachMachineryServiceRowSnapshot(t, fixture.application, rowID); afterRow != beforeRow {
			t.Fatalf("inventory read failure changed the edited row: before=%q after=%q", beforeRow, afterRow)
		}
	})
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

func TestSupervisorMachineryServiceDeleteAllowsWithoutWriting(t *testing.T) {
	fixture := newCoachMachineryServiceFixture(t)
	application := fixture.application
	graph := coachMachineryServiceGraph(t)
	rowID := insertCoachMachineryServiceRow(t, application, fixture.sparePartID, fixture.draft.Quantity)
	before := coachMachineryServiceRowCounts(t, application)
	beforeRow := coachMachineryServiceRowSnapshot(t, application, rowID)
	stockBefore := coachMachineryServiceInventory(t, application, fixture.sparePartID)

	for _, tc := range []struct {
		name  string
		draft supervisorMachineryServiceDraft
	}{
		{name: "id", draft: supervisorMachineryServiceDraft{ID: rowID, Delete: true}},
		{name: "editing_id", draft: supervisorMachineryServiceDraft{EditingID: rowID, Delete: true}},
		{name: "id wins over editing_id", draft: supervisorMachineryServiceDraft{ID: rowID, EditingID: rowID + 500, Delete: true}},
	} {
		evaluation := evaluateCoachMachineryService(application, graph, tc.draft)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("%s: valid delete should be ALLOW without findings: %+v", tc.name, evaluation)
		}
		if evaluation.Operation != "machinery_service.delete" || evaluation.Surface != "machinery-services" ||
			evaluation.EvaluatorID != "evaluator:coach-machinery-service" || evaluation.WorkflowID != "W-S03" ||
			evaluation.GraphVersion != graph.GraphVersion || evaluation.RuleSetVersion != "jojo-coach-0.1.0" ||
			evaluation.Mode != "coach-readonly" {
			t.Fatalf("%s: delete metadata is wrong: %+v", tc.name, evaluation)
		}
		if states := coachMachineryServiceStepStates(evaluation); states != "done,done,done,current" {
			t.Fatalf("%s: delete step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, "delete=true") ||
			!strings.Contains(evidence, fmt.Sprintf("id=%d exists=true", rowID)) ||
			!strings.Contains(evidence, "handler=machineryServiceByID") {
			t.Fatalf("%s: delete target evidence=%q", tc.name, evidence)
		}
		if evidence := evaluation.Steps[1].Evidence; !strings.Contains(evidence, "form_fields=not_applicable") ||
			!strings.Contains(evidence, "handler_has_no_field_guard=true") ||
			!strings.Contains(evidence, "method=DELETE") ||
			!strings.Contains(evidence, "menu_access=machinery-services") ||
			!strings.Contains(evidence, "admin_required=false") ||
			!strings.Contains(evidence, "handler_dependency_guard=none") {
			t.Fatalf("%s: delete handler restrictions evidence=%q", tc.name, evidence)
		}
		if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, fmt.Sprintf("spare_part_id=%d", fixture.sparePartID)) ||
			!strings.Contains(evidence, "restore_quantity=3") ||
			!strings.Contains(evidence, "old_stock_before=10") ||
			!strings.Contains(evidence, "old_stock_after=13") ||
			!strings.Contains(evidence, "stock_restore=handler_adds_quantity") {
			t.Fatalf("%s: delete stock evidence=%q", tc.name, evidence)
		}
		if evidence := evaluation.Steps[3].Evidence; !strings.Contains(evidence, "final_delete=user_confirmed") ||
			!strings.Contains(evidence, "handler_final_check=machineryServiceByID") ||
			!strings.Contains(evidence, "awaits_handler=true") ||
			!strings.Contains(evidence, "coach_deleted=false") {
			t.Fatalf("%s: delete ready evidence=%q", tc.name, evidence)
		}
		for _, want := range []string{"حذف", "تأیید", "handler", "machineryServiceByID", "machinery-services", "موجودی", "quantity_spare", "بازگردانی"} {
			if !strings.Contains(evaluation.Summary, want) {
				t.Fatalf("%s: delete summary=%q is missing %q", tc.name, evaluation.Summary, want)
			}
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("%s: delete evaluation is not JSON-safe: %v", tc.name, err)
		}
	}

	requireCoachMachineryServiceRowsUnchanged(t, application, before)
	if afterRow := coachMachineryServiceRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("delete evaluator changed the target row: before=%q after=%q", beforeRow, afterRow)
	}
	if got := coachMachineryServiceInventory(t, application, fixture.sparePartID); got != stockBefore || got != fixture.stock {
		t.Fatalf("delete evaluator changed inventory: got=%d want=%d", got, stockBefore)
	}
	if count := rowCount(t, application, "machinery_service"); count != 1 {
		t.Fatalf("delete evaluator wrote or removed machinery_service rows: count=%d", count)
	}
}

func TestSupervisorMachineryServiceDeleteGuidesMissingTargets(t *testing.T) {
	fixture := newCoachMachineryServiceFixture(t)
	application := fixture.application
	graph := coachMachineryServiceGraph(t)
	rowID := insertCoachMachineryServiceRow(t, application, fixture.sparePartID, fixture.draft.Quantity)
	before := coachMachineryServiceRowCounts(t, application)
	beforeRow := coachMachineryServiceRowSnapshot(t, application, rowID)
	stockBefore := coachMachineryServiceInventory(t, application, fixture.sparePartID)

	for _, tc := range []struct {
		name      string
		draft     supervisorMachineryServiceDraft
		wantID    int64
		missingID bool
	}{
		{name: "no target", draft: supervisorMachineryServiceDraft{Delete: true}},
		{name: "missing editing_id", draft: supervisorMachineryServiceDraft{EditingID: 4242, Delete: true}, wantID: 4242, missingID: true},
		{name: "missing id", draft: supervisorMachineryServiceDraft{ID: 4243, Delete: true}, wantID: 4243, missingID: true},
		{name: "missing id wins over a valid editing_id", draft: supervisorMachineryServiceDraft{ID: 4244, EditingID: rowID, Delete: true}, wantID: 4244, missingID: true},
	} {
		evaluation := evaluateCoachMachineryService(application, graph, tc.draft)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "machinery_service.delete" {
			t.Fatalf("%s: missing delete target status=%s operation=%q findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "G-002") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("%s: missing delete target should be one plain E-002 GUIDE: %+v", tc.name, evaluation.Findings)
		}
		finding := requireCoachMachineryServiceFinding(t, graph, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "MACHINERY_SERVICE_NOT_FOUND" ||
			finding.NextAction == nil || finding.NextAction.Tab != "machinery-services" || finding.NextAction.Field != "id" {
			t.Fatalf("%s: missing delete target guidance=%+v", tc.name, finding)
		}
		if tc.missingID {
			if finding.Numbers["edit_id"] != float64(tc.wantID) || finding.Numbers["id"] != float64(tc.wantID) ||
				finding.Numbers["delete_id"] != float64(tc.wantID) ||
				!strings.Contains(finding.Message, fmt.Sprintf("%d", tc.wantID)) || !strings.Contains(finding.Message, "پیدا نشد") {
				t.Fatalf("%s: missing delete target guidance=%+v", tc.name, finding)
			}
		}
		if states := coachMachineryServiceStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("%s: missing delete target step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" {
				t.Fatalf("%s: missing delete target marked a step done: %+v", tc.name, evaluation.Steps)
			}
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("%s: missing delete evaluation is not JSON-safe: %v", tc.name, err)
		}
	}

	requireCoachMachineryServiceRowsUnchanged(t, application, before)
	if afterRow := coachMachineryServiceRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("missing-target delete evaluations changed the existing row: before=%q after=%q", beforeRow, afterRow)
	}
	if got := coachMachineryServiceInventory(t, application, fixture.sparePartID); got != stockBefore {
		t.Fatalf("missing-target delete evaluations changed inventory: got=%d want=%d", got, stockBefore)
	}
}

func TestSupervisorMachineryServiceDeleteMirrorsHandlerAndStockEffects(t *testing.T) {
	t.Run("draft fields are ignored because the handler only uses the id", func(t *testing.T) {
		fixture := newCoachMachineryServiceFixture(t)
		application := fixture.application
		graph := coachMachineryServiceGraph(t)
		rowID := insertCoachMachineryServiceRow(t, application, fixture.sparePartID, fixture.draft.Quantity)
		before := coachMachineryServiceRowCounts(t, application)
		beforeRow := coachMachineryServiceRowSnapshot(t, application, rowID)

		draft := fixture.draft
		draft.Delete = true
		draft.ID = rowID
		draft.MachineryName = "   "
		draft.ServiceDate = ""
		draft.ServiceTypeID = -9
		draft.OperatorName = "اپراتور ناموجود جوجو-حذف"
		draft.SparePartID = 987654
		draft.Quantity = math.NaN()

		evaluation := evaluateCoachMachineryService(application, graph, draft)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("delete must ignore create/update field rules like the handler: %+v", evaluation)
		}
		if evaluation.Operation != "machinery_service.delete" {
			t.Fatalf("delete with invalid form fields operation=%q", evaluation.Operation)
		}
		// The stored spare part, not the draft's spare_part_id, is what the
		// handler restores before deleting the row.
		if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, fmt.Sprintf("spare_part_id=%d", fixture.sparePartID)) ||
			strings.Contains(evidence, "987654") || !strings.Contains(evidence, "restore_quantity=3") {
			t.Fatalf("delete stock evidence should use the stored spare part: %q", evidence)
		}
		requireCoachMachineryServiceRowsUnchanged(t, application, before)
		if afterRow := coachMachineryServiceRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("delete with invalid form fields changed the target row: before=%q after=%q", beforeRow, afterRow)
		}
		if got := coachMachineryServiceInventory(t, application, fixture.sparePartID); got != fixture.stock {
			t.Fatalf("delete with invalid form fields changed inventory: got=%d want=%d", got, fixture.stock)
		}
	})

	t.Run("legacy NULL quantity restores one like the handler COALESCE", func(t *testing.T) {
		fixture := newCoachMachineryServiceFixture(t)
		application := fixture.application
		graph := coachMachineryServiceGraph(t)
		legacyID := insertCoachMachineryServiceRow(t, application, fixture.sparePartID, 0)
		if _, err := application.exec(`UPDATE machinery_service SET quantity_spare=NULL WHERE id_machinery_service=?`, legacyID); err != nil {
			t.Fatal(err)
		}
		before := coachMachineryServiceRowCounts(t, application)
		beforeRow := coachMachineryServiceRowSnapshot(t, application, legacyID)

		evaluation := evaluateCoachMachineryService(application, graph, supervisorMachineryServiceDraft{ID: legacyID, Delete: true})
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("legacy NULL quantity delete should be ALLOW: %+v", evaluation)
		}
		if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "restore_quantity=1") ||
			!strings.Contains(evidence, "old_stock_before=10") || !strings.Contains(evidence, "old_stock_after=11") {
			t.Fatalf("legacy NULL quantity delete evidence=%q", evidence)
		}
		requireCoachMachineryServiceRowsUnchanged(t, application, before)
		if afterRow := coachMachineryServiceRowSnapshot(t, application, legacyID); afterRow != beforeRow {
			t.Fatalf("legacy NULL quantity delete changed the target row: before=%q after=%q", beforeRow, afterRow)
		}
		if got := coachMachineryServiceInventory(t, application, fixture.sparePartID); got != fixture.stock {
			t.Fatalf("legacy NULL quantity delete changed inventory: got=%d want=%d", got, fixture.stock)
		}
	})

	t.Run("row without spare part has no stock effect and does not read inventory", func(t *testing.T) {
		fixture := newCoachMachineryServiceFixture(t)
		application := fixture.application
		graph := coachMachineryServiceGraph(t)
		rowID := insertCoachMachineryServiceRow(t, application, 0, 3)
		before := coachMachineryServiceRowCounts(t, application)
		beforeRow := coachMachineryServiceRowSnapshot(t, application, rowID)

		evaluation := evaluateCoachMachineryService(application, graph, supervisorMachineryServiceDraft{ID: rowID, Delete: true})
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("delete of a row without a spare part should be ALLOW: %+v", evaluation)
		}
		if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "spare_part_id=0") ||
			!strings.Contains(evidence, "restore_quantity=0") || !strings.Contains(evidence, "stock_restore=none") {
			t.Fatalf("row without spare part stock evidence=%q", evidence)
		}
		if !strings.Contains(evaluation.Summary, "spare_part_id=0") || !strings.Contains(evaluation.Summary, "تغییر نمی‌دهد") {
			t.Fatalf("row without spare part summary=%q", evaluation.Summary)
		}
		requireCoachMachineryServiceRowsUnchanged(t, application, before)
		if afterRow := coachMachineryServiceRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("row without spare part delete changed the target row: before=%q after=%q", beforeRow, afterRow)
		}
		if got := coachMachineryServiceInventory(t, application, fixture.sparePartID); got != fixture.stock {
			t.Fatalf("row without spare part delete changed inventory: got=%d want=%d", got, fixture.stock)
		}

		// With no stored spare_part_id the handler never touches
		// spare_parts_inventory, so its absence must not turn the delete UNKNOWN.
		if _, err := application.exec(`DROP TABLE spare_parts_inventory`); err != nil {
			t.Fatal(err)
		}
		evaluation = evaluateCoachMachineryService(application, graph, supervisorMachineryServiceDraft{ID: rowID, Delete: true})
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("delete without a stored spare part should not read spare_parts_inventory: %+v", evaluation)
		}
		if afterRow := coachMachineryServiceRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("delete after dropping spare_parts_inventory changed the target row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("lookup tables are not read on delete", func(t *testing.T) {
		fixture := newCoachMachineryServiceFixture(t)
		application := fixture.application
		graph := coachMachineryServiceGraph(t)
		rowID := insertCoachMachineryServiceRow(t, application, fixture.sparePartID, fixture.draft.Quantity)

		for _, table := range []string{"service_type", "operator_name", "spare_part"} {
			if _, err := application.exec(`DROP TABLE ` + table); err != nil {
				t.Fatal(err)
			}
		}
		evaluation := evaluateCoachMachineryService(application, graph, supervisorMachineryServiceDraft{ID: rowID, Delete: true})
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("delete should not read service/operator/part lookup tables: %+v", evaluation)
		}
		if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, fmt.Sprintf("spare_part_id=%d", fixture.sparePartID)) ||
			!strings.Contains(evidence, "old_stock_after=13") {
			t.Fatalf("lookup-free delete stock evidence=%q", evidence)
		}
		if got := coachMachineryServiceInventory(t, application, fixture.sparePartID); got != fixture.stock {
			t.Fatalf("lookup-free delete changed inventory: got=%d want=%d", got, fixture.stock)
		}
	})

	t.Run("missing inventory row is a no-op allowed like the handler", func(t *testing.T) {
		fixture := newCoachMachineryServiceFixture(t)
		application := fixture.application
		graph := coachMachineryServiceGraph(t)
		orphanID := insertCoachLookup(t, application, "spare_part", "id_spare_part", "name_spare_part", "قطعهٔ بدون ردیف موجودی جوجو-حذف")
		rowID := insertCoachMachineryServiceRow(t, application, orphanID, 4)
		before := coachMachineryServiceRowCounts(t, application)
		beforeRow := coachMachineryServiceRowSnapshot(t, application, rowID)
		stockBefore := coachMachineryServiceInventory(t, application, fixture.sparePartID)

		evaluation := evaluateCoachMachineryService(application, graph, supervisorMachineryServiceDraft{ID: rowID, Delete: true})
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("delete with a missing inventory row should be ALLOW like the handler: %+v", evaluation)
		}
		if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, fmt.Sprintf("spare_part_id=%d", orphanID)) ||
			!strings.Contains(evidence, "restore_quantity=4") || !strings.Contains(evidence, "inventory=missing") ||
			!strings.Contains(evidence, "stock_restore=noop") {
			t.Fatalf("missing inventory row delete evidence=%q", evidence)
		}
		if !strings.Contains(evaluation.Summary, "spare_parts_inventory") || !strings.Contains(evaluation.Summary, "بی‌اثر") {
			t.Fatalf("missing inventory row delete summary=%q", evaluation.Summary)
		}
		requireCoachMachineryServiceRowsUnchanged(t, application, before)
		if afterRow := coachMachineryServiceRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("missing inventory row delete changed the target row: before=%q after=%q", beforeRow, afterRow)
		}
		if got := coachMachineryServiceInventory(t, application, fixture.sparePartID); got != stockBefore {
			t.Fatalf("missing inventory row delete changed another part's stock: got=%d want=%d", got, stockBefore)
		}
	})

	t.Run("other machinery_service rows sharing the part are not referenced or touched", func(t *testing.T) {
		fixture := newCoachMachineryServiceFixture(t)
		application := fixture.application
		graph := coachMachineryServiceGraph(t)
		rowID := insertCoachMachineryServiceRow(t, application, fixture.sparePartID, fixture.draft.Quantity)
		otherID := insertCoachMachineryServiceRow(t, application, fixture.sparePartID, 5)
		before := coachMachineryServiceRowCounts(t, application)
		beforeRow := coachMachineryServiceRowSnapshot(t, application, rowID)
		otherRow := coachMachineryServiceRowSnapshot(t, application, otherID)
		stockBefore := coachMachineryServiceInventory(t, application, fixture.sparePartID)

		evaluation := evaluateCoachMachineryService(application, graph, supervisorMachineryServiceDraft{ID: rowID, Delete: true})
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("delete with sibling rows sharing the spare part should be ALLOW: %+v", evaluation)
		}
		if evidence := evaluation.Steps[1].Evidence; !strings.Contains(evidence, "references=none") ||
			!strings.Contains(evidence, "handler_dependency_guard=none") {
			t.Fatalf("delete references evidence=%q", evidence)
		}
		if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "restore_quantity=3") ||
			strings.Contains(evidence, "restore_quantity=8") || !strings.Contains(evidence, "old_stock_after=13") {
			t.Fatalf("delete should restore only the target row's quantity: %q", evidence)
		}
		if !strings.Contains(evaluation.Summary, "هیچ جدولی به این رکورد ارجاع نمی‌دهد") ||
			!strings.Contains(evaluation.Summary, "گارد وابستگی ندارد") {
			t.Fatalf("delete sibling rows summary=%q", evaluation.Summary)
		}
		requireCoachMachineryServiceRowsUnchanged(t, application, before)
		if afterRow := coachMachineryServiceRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("delete with sibling rows changed the target row: before=%q after=%q", beforeRow, afterRow)
		}
		if afterRow := coachMachineryServiceRowSnapshot(t, application, otherID); afterRow != otherRow {
			t.Fatalf("delete with sibling rows changed the other row: before=%q after=%q", otherRow, afterRow)
		}
		if got := coachMachineryServiceInventory(t, application, fixture.sparePartID); got != stockBefore {
			t.Fatalf("delete with sibling rows changed inventory: got=%d want=%d", got, stockBefore)
		}
	})
}

func TestSupervisorMachineryServiceDeleteReportsUnknownWhenFactsUnavailable(t *testing.T) {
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
		if evaluation.Operation != "machinery_service.delete" {
			t.Fatalf("database failure delete operation=%q", evaluation.Operation)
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
		rowID := insertCoachMachineryServiceRow(t, fixture.application, fixture.sparePartID, fixture.draft.Quantity)
		if err := fixture.application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachMachineryService(fixture.application, graph, supervisorMachineryServiceDraft{ID: rowID, Delete: true})
		requireUnknown(t, graph, evaluation, "current,remaining,remaining,remaining")
	})

	t.Run("missing machinery_service table", func(t *testing.T) {
		fixture := newCoachMachineryServiceFixture(t)
		graph := coachMachineryServiceGraph(t)
		rowID := insertCoachMachineryServiceRow(t, fixture.application, fixture.sparePartID, fixture.draft.Quantity)
		if _, err := fixture.application.exec(`DROP TABLE machinery_service`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachMachineryService(fixture.application, graph, supervisorMachineryServiceDraft{ID: rowID, Delete: true})
		requireUnknown(t, graph, evaluation, "current,remaining,remaining,remaining")
		if got := coachMachineryServiceInventory(t, fixture.application, fixture.sparePartID); got != fixture.stock {
			t.Fatalf("missing machinery_service delete changed inventory: got=%d want=%d", got, fixture.stock)
		}
	})

	t.Run("missing spare_parts_inventory table while the row has a spare part", func(t *testing.T) {
		fixture := newCoachMachineryServiceFixture(t)
		graph := coachMachineryServiceGraph(t)
		rowID := insertCoachMachineryServiceRow(t, fixture.application, fixture.sparePartID, fixture.draft.Quantity)
		beforeRow := coachMachineryServiceRowSnapshot(t, fixture.application, rowID)
		if _, err := fixture.application.exec(`DROP TABLE spare_parts_inventory`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachMachineryService(fixture.application, graph, supervisorMachineryServiceDraft{ID: rowID, Delete: true})
		requireUnknown(t, graph, evaluation, "done,done,current,remaining")
		if afterRow := coachMachineryServiceRowSnapshot(t, fixture.application, rowID); afterRow != beforeRow {
			t.Fatalf("inventory read failure changed the delete target row: before=%q after=%q", beforeRow, afterRow)
		}
		if count := rowCount(t, fixture.application, "machinery_service"); count != 1 {
			t.Fatalf("inventory read failure delete wrote or removed machinery_service rows: count=%d", count)
		}
	})
}

func TestSupervisorMachineryServiceDeleteFlagLeavesCreateAndUpdateUnchanged(t *testing.T) {
	var decoded supervisorMachineryServiceDraft
	if err := json.Unmarshal([]byte(`{"id":11,"editing_id":12,"delete":false}`), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Delete || decoded.ID != 11 || decoded.EditingID != 12 {
		t.Fatalf("delete=false draft did not decode: %+v", decoded)
	}

	fixture := newCoachMachineryServiceFixture(t)
	application := fixture.application
	graph := coachMachineryServiceGraph(t)

	created := evaluateCoachMachineryService(application, graph, fixture.draft)
	if created.Operation != "machinery_service.create" || created.GlobalStatus != "ALLOW" || len(created.Findings) != 0 ||
		coachMachineryServiceStepStates(created) != "done,done,done,current" {
		t.Fatalf("create path changed: %+v", created)
	}

	rowID := insertCoachMachineryServiceRow(t, application, fixture.sparePartID, fixture.draft.Quantity)
	update := fixture.draft
	update.EditingID = rowID
	updated := evaluateCoachMachineryService(application, graph, update)
	if updated.Operation != "machinery_service.update" || updated.GlobalStatus != "ALLOW" || len(updated.Findings) != 0 ||
		coachMachineryServiceStepStates(updated) != "done,done,done,current" {
		t.Fatalf("update path changed: %+v", updated)
	}

	invalidUpdate := fixture.draft
	invalidUpdate.ID = rowID
	invalidUpdate.MachineryName = ""
	guided := evaluateCoachMachineryService(application, graph, invalidUpdate)
	if guided.Operation != "machinery_service.update" || guided.GlobalStatus != "GUIDE" {
		t.Fatalf("delete=false update validation changed: %+v", guided)
	}
	if finding := requireCoachMachineryServiceFinding(t, graph, guided, "E-002"); finding.ReasonCode != "DRAFT_INCOMPLETE" {
		t.Fatalf("delete=false update should still report missing fields: %+v", guided.Findings)
	}

	invalidCreate := supervisorMachineryServiceDraft{Delete: false}
	guided = evaluateCoachMachineryService(application, graph, invalidCreate)
	if guided.Operation != "machinery_service.create" || guided.GlobalStatus != "GUIDE" {
		t.Fatalf("delete=false create validation changed: %+v", guided)
	}
	if finding := requireCoachMachineryServiceFinding(t, graph, guided, "E-002"); finding.ReasonCode != "DRAFT_INCOMPLETE" {
		t.Fatalf("delete=false create should still report missing fields: %+v", guided.Findings)
	}
}
