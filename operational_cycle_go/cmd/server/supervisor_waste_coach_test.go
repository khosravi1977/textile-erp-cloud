package main

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"textile-operational-cycle/internal/supervisorgraph"
)

func newCoachWasteFixture(t *testing.T) (*app, supervisorWasteDraft, string, int64) {
	t.Helper()
	application, _, _ := newSupervisorSalonTestApp(t)
	ham := "هم‌بافت پود ضایعات جوجو"
	if _, err := application.exec(`INSERT INTO chelle (shom_chelle,hambaft_chelle,w_chelle,machin_chelle)
		VALUES ('CH-JOJO-WASTE','هم‌بافت تار ضایعات جوجو',100,'5')`); err != nil {
		t.Fatal(err)
	}
	var chelleID int64
	if err := application.queryRow(`SELECT id_chelle FROM chelle WHERE shom_chelle='CH-JOJO-WASTE'`).Scan(&chelleID); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO nakh_salon
		(tarikh_nakh_salon,shom_machin_nakh_salon,ham_nakh_salon,w_nakh_salon,shom_chelle_nakh_salon,mosh_name_nakh_salon,vor_khor_nakh_salon,nakh_name_nakh_salon,chelle_id_nakh_salon)
		VALUES ('1405/10/01','5',?,60,'CH-JOJO-WASTE','مشتری ضایعات جوجو','vorud','نخ پود ضایعات جوجو',?)`, ham, chelleID); err != nil {
		t.Fatal(err)
	}
	draft := supervisorWasteDraft{
		Machine: "5", ChelleID: chelleID, ShomChelle: "CH-JOJO-WASTE",
		WasteType: "tar", Weight: 10, Reason: "ضایعات آزمایشی جوجو",
	}
	return application, draft, ham, chelleID
}

func evaluateCoachWaste(t *testing.T, application *app, draft supervisorWasteDraft) supervisorEvaluation {
	t.Helper()
	graph, err := supervisorgraph.Load()
	if err != nil {
		t.Fatal(err)
	}
	return application.evaluateSupervisorWaste(graph, draft)
}

func wasteCoachRowCounts(t *testing.T, application *app) []int {
	t.Helper()
	tables := []string{"production_waste", "offline_weft_reservations", "machine_consumption", "chelle", "nakh_salon", "salon"}
	counts := make([]int, len(tables))
	for i, table := range tables {
		counts[i] = rowCount(t, application, table)
	}
	return counts
}

func requireWasteRowsUnchanged(t *testing.T, application *app, before []int) {
	t.Helper()
	after := wasteCoachRowCounts(t, application)
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("waste evaluator wrote rows: before=%v after=%v", before, after)
		}
	}
}

func insertCoachWasteRow(t *testing.T, application *app, machine, shom string, chelleID int64, wasteType string, weight float64) int64 {
	t.Helper()
	result, err := application.exec(`INSERT INTO production_waste
		(waste_date,machine,shom_chelle,waste_type,weight,reason,operator_name,description,chelle_id_waste,corrective_action)
		VALUES ('1405/10/01',?,?,?,?,?,?,?,?,?)`,
		machine, shom, wasteType, weight, "ضایعات موجود جوجو", "admin", "توضیح موجود", chelleID, "اقدام موجود")
	if err != nil {
		t.Fatal(err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// coachWasteRowSnapshot reads every field productionWaste() writes for one
// row so edit tests can prove the evaluator left the target untouched.
func coachWasteRowSnapshot(t *testing.T, application *app, id int64) string {
	t.Helper()
	var wasteDate, machine, shom, wasteType, reason, operator, description, corrective string
	var weight float64
	var chelleID int64
	err := application.queryRow(`SELECT COALESCE(waste_date,''),COALESCE(machine,''),COALESCE(shom_chelle,''),
		COALESCE(waste_type,''),COALESCE(weight,0),COALESCE(reason,''),COALESCE(operator_name,''),
		COALESCE(description,''),COALESCE(chelle_id_waste,0),COALESCE(corrective_action,'')
		FROM production_waste WHERE id_waste=?`, id).
		Scan(&wasteDate, &machine, &shom, &wasteType, &weight, &reason, &operator, &description, &chelleID, &corrective)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%s|%s|%s|%s|%.3f|%s|%s|%s|%d|%s",
		wasteDate, machine, shom, wasteType, weight, reason, operator, description, chelleID, corrective)
}

func coachWasteStepStates(evaluation supervisorEvaluation) string {
	states := make([]string, len(evaluation.Steps))
	for i, step := range evaluation.Steps {
		states[i] = step.State
	}
	return strings.Join(states, ",")
}

func TestSupervisorWasteReadyIsReadOnlyAndGraphGrounded(t *testing.T) {
	application, draft, _, _ := newCoachWasteFixture(t)
	graph, err := supervisorgraph.Load()
	if err != nil {
		t.Fatal(err)
	}
	before := wasteCoachRowCounts(t, application)

	evaluation := evaluateCoachWaste(t, application, draft)
	if evaluation.GlobalStatus != "ALLOW" || !evaluation.Success {
		t.Fatalf("ready draft status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if evaluation.Operation != "production_waste.create" || evaluation.Surface != "waste" ||
		evaluation.EvaluatorID != "evaluator:coach-waste" || evaluation.WorkflowID != "W-E02" ||
		evaluation.GraphVersion != graph.GraphVersion || evaluation.RuleSetVersion != "jojo-coach-0.1.0" ||
		evaluation.Mode != "coach-readonly" {
		t.Fatalf("waste graph metadata missing: %+v", evaluation)
	}
	if len(evaluation.Steps) != 4 {
		t.Fatalf("waste steps = %+v", evaluation.Steps)
	}
	for i, key := range []string{"draft_fields", "machine_chelle", "stock"} {
		step := evaluation.Steps[i]
		if step.Key != key || step.State != "done" || step.Evidence == "" {
			t.Fatalf("waste step %d = %+v, want done %s with evidence", i, step, key)
		}
	}
	if evaluation.Steps[3].Key != "ready" || evaluation.Steps[3].State != "current" {
		t.Fatalf("waste ready step = %+v", evaluation.Steps[3])
	}

	pod := draft
	pod.WasteType, pod.Weight = "pod", 20
	if got := evaluateCoachWaste(t, application, pod); got.GlobalStatus != "ALLOW" {
		t.Fatalf("pod draft status=%s findings=%+v", got.GlobalStatus, got.Findings)
	}
	mixed := draft
	mixed.WasteType, mixed.Weight = "fabric", 10
	if got := evaluateCoachWaste(t, application, mixed); got.GlobalStatus != "ALLOW" {
		t.Fatalf("mixed draft status=%s findings=%+v", got.GlobalStatus, got.Findings)
	}
	byShom := draft
	byShom.ChelleID, byShom.WasteType, byShom.Weight = 0, "pod", 5
	if got := evaluateCoachWaste(t, application, byShom); got.GlobalStatus != "ALLOW" {
		t.Fatalf("shom-only draft status=%s findings=%+v", got.GlobalStatus, got.Findings)
	}
	exact := draft
	exact.Weight = 100 // using the whole warp balance is still allowed by the kg tolerance
	if got := evaluateCoachWaste(t, application, exact); got.GlobalStatus != "ALLOW" {
		t.Fatalf("exact-balance draft status=%s findings=%+v", got.GlobalStatus, got.Findings)
	}
	requireWasteRowsUnchanged(t, application, before)
}

func TestSupervisorWasteGuidesMissingAndInvalidFields(t *testing.T) {
	application, draft, _, _ := newCoachWasteFixture(t)

	evaluation := evaluateCoachWaste(t, application, supervisorWasteDraft{})
	if evaluation.GlobalStatus != "GUIDE" {
		t.Fatalf("empty draft status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	base, ok := coachFindingByRule(evaluation, "E-002")
	if !ok || base.Decision != "GUIDE" || base.ReasonCode != "DRAFT_INCOMPLETE" ||
		!strings.Contains(base.Message, "ماشین") || !strings.Contains(base.Message, "چله") || base.NextAction == nil {
		t.Fatalf("missing machine/chelle guidance = %+v", base)
	}
	fields, ok := coachFindingByRule(evaluation, "E-011")
	if !ok || fields.Decision != "GUIDE" || fields.ReasonCode != "DRAFT_INCOMPLETE" ||
		!strings.Contains(fields.Message, "ضایعات") || fields.NextAction == nil || fields.NextAction.Field != "waste_type" {
		t.Fatalf("missing waste fields guidance = %+v", fields)
	}
	for _, step := range evaluation.Steps {
		if step.State == "done" {
			t.Fatalf("invalid draft marked a step done: %+v", evaluation.Steps)
		}
	}
	if evaluation.Steps[0].State != "current" {
		t.Fatalf("invalid draft steps = %+v", evaluation.Steps)
	}

	badMachine := draft
	badMachine.Machine = "1.5"
	evaluation = evaluateCoachWaste(t, application, badMachine)
	if finding, ok := coachFindingByRule(evaluation, "E-002"); !ok || finding.ReasonCode != "INVALID_MACHINE" || finding.NextAction == nil || finding.NextAction.Field != "machine" {
		t.Fatalf("invalid machine guidance = %+v", evaluation.Findings)
	}

	badType := draft
	badType.WasteType = "metal"
	evaluation = evaluateCoachWaste(t, application, badType)
	if finding, ok := coachFindingByRule(evaluation, "E-011"); !ok || finding.ReasonCode != "INVALID_WASTE_TYPE" ||
		finding.NextAction == nil || finding.NextAction.Field != "waste_type" || !strings.Contains(finding.Message, "نوع ضایعات") {
		t.Fatalf("invalid waste type guidance = %+v", evaluation.Findings)
	}

	zeroWeight := draft
	zeroWeight.Weight = 0
	evaluation = evaluateCoachWaste(t, application, zeroWeight)
	if finding, ok := coachFindingByRule(evaluation, "E-011"); !ok || finding.ReasonCode != "DRAFT_INCOMPLETE" || finding.NextAction == nil || finding.NextAction.Field != "weight" {
		t.Fatalf("missing weight guidance = %+v", evaluation.Findings)
	}

	negativeWeight := draft
	negativeWeight.Weight = -3
	evaluation = evaluateCoachWaste(t, application, negativeWeight)
	if finding, ok := coachFindingByRule(evaluation, "E-011"); !ok || finding.ReasonCode != "INVALID_WEIGHT" {
		t.Fatalf("negative weight guidance = %+v", evaluation.Findings)
	}

	notFiniteWeight := draft
	notFiniteWeight.Weight = math.NaN()
	evaluation = evaluateCoachWaste(t, application, notFiniteWeight)
	if finding, ok := coachFindingByRule(evaluation, "E-011"); !ok || finding.ReasonCode != "INVALID_WEIGHT" {
		t.Fatalf("non-finite weight guidance = %+v", evaluation.Findings)
	}

	noReason := draft
	noReason.Reason = "   "
	evaluation = evaluateCoachWaste(t, application, noReason)
	if finding, ok := coachFindingByRule(evaluation, "E-011"); !ok || finding.ReasonCode != "DRAFT_INCOMPLETE" || finding.NextAction == nil || finding.NextAction.Field != "reason" {
		t.Fatalf("missing reason guidance = %+v", evaluation.Findings)
	}

	wrongMachine := draft
	wrongMachine.Machine = "6"
	evaluation = evaluateCoachWaste(t, application, wrongMachine)
	if evaluation.GlobalStatus != "GUIDE" {
		t.Fatalf("wrong machine status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if finding, ok := coachFindingByRule(evaluation, "E-011"); !ok || finding.ReasonCode != "CHELLE_MACHINE_MISMATCH" {
		t.Fatalf("wrong machine guidance = %+v", evaluation.Findings)
	}
	for _, step := range evaluation.Steps {
		if step.State == "done" {
			t.Fatalf("machine/chelle mismatch marked a step done: %+v", evaluation.Steps)
		}
	}

	wrongShom := draft
	wrongShom.ShomChelle = "CH-JOJO-OTHER"
	evaluation = evaluateCoachWaste(t, application, wrongShom)
	if finding, ok := coachFindingByRule(evaluation, "E-011"); !ok || finding.ReasonCode != "CHELLE_NUMBER_MISMATCH" {
		t.Fatalf("wrong shom guidance = %+v", evaluation.Findings)
	}

	missingChelle := draft
	missingChelle.ChelleID, missingChelle.ShomChelle = 0, "CH-JOJO-MISSING"
	evaluation = evaluateCoachWaste(t, application, missingChelle)
	if finding, ok := coachFindingByRule(evaluation, "E-011"); !ok || finding.ReasonCode != "CHELLE_MACHINE_MISMATCH" {
		t.Fatalf("unknown chelle guidance = %+v", evaluation.Findings)
	}
}

func TestSupervisorWasteGuidesStockShortageWithoutWriting(t *testing.T) {
	application, draft, _, _ := newCoachWasteFixture(t)
	before := wasteCoachRowCounts(t, application)

	heavy := draft
	heavy.Weight = 101
	evaluation := evaluateCoachWaste(t, application, heavy)
	if evaluation.GlobalStatus != "GUIDE" {
		t.Fatalf("warp shortage status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding, ok := coachFindingByRule(evaluation, "E-011")
	if !ok || finding.Decision != "GUIDE" || finding.ReasonCode != "WARP_STOCK_SHORTAGE" {
		t.Fatalf("warp shortage guidance = %+v", evaluation.Findings)
	}
	if finding.Numbers["available"] != 100 || finding.Numbers["required"] != 101 || finding.Numbers["deficit"] != 1 ||
		finding.Numbers["warp_after"] != -1 || finding.Numbers["weft_after"] != 60 {
		t.Fatalf("warp shortage numbers = %+v", finding.Numbers)
	}
	if finding.NextAction == nil || !strings.Contains(finding.Message, "100.000") || !strings.Contains(finding.Message, "101.000") {
		t.Fatalf("warp shortage message/action = %+v", finding)
	}
	if evaluation.Steps[0].State != "done" || evaluation.Steps[1].State != "done" ||
		evaluation.Steps[2].State != "current" || evaluation.Steps[3].State != "remaining" {
		t.Fatalf("warp shortage steps = %+v", evaluation.Steps)
	}

	heavyPod := draft
	heavyPod.WasteType, heavyPod.Weight = "pod", 61
	evaluation = evaluateCoachWaste(t, application, heavyPod)
	finding, ok = coachFindingByRule(evaluation, "E-011")
	if !ok || finding.ReasonCode != "WEFT_STOCK_SHORTAGE" || finding.Numbers["available"] != 60 || finding.Numbers["required"] != 61 || finding.Numbers["deficit"] != 1 {
		t.Fatalf("weft shortage guidance = %+v", evaluation.Findings)
	}

	heavyMixed := draft
	heavyMixed.WasteType, heavyMixed.Weight = "fabric", 121
	evaluation = evaluateCoachWaste(t, application, heavyMixed)
	finding, ok = coachFindingByRule(evaluation, "E-011")
	if !ok || finding.ReasonCode != "WEFT_STOCK_SHORTAGE" || finding.Numbers["available"] != 60 ||
		math.Abs(finding.Numbers["required"]-60.5) > 0.001 || math.Abs(finding.Numbers["deficit"]-0.5) > 0.001 {
		t.Fatalf("mixed waste shortage guidance = %+v", evaluation.Findings)
	}
	requireWasteRowsUnchanged(t, application, before)
}

func TestSupervisorWasteSeesOfflineReservationConflict(t *testing.T) {
	application, draft, ham, chelleID := newCoachWasteFixture(t)
	if _, err := application.exec(`INSERT INTO offline_weft_reservations
		(device_id,machine,chelle_id,shom_chelle,hambaft,locked_kg,created_at,updated_at)
		VALUES ('device-waste','5',?,'CH-JOJO-WASTE',?,50,'2026-12-25T20:00:00Z','2026-12-25T20:00:00Z')`, chelleID, ham); err != nil {
		t.Fatal(err)
	}
	before := wasteCoachRowCounts(t, application)

	// A warp waste does not reduce the reserved weft balance, so it stays ALLOW.
	tar := draft
	tar.Weight = 5
	if got := evaluateCoachWaste(t, application, tar); got.GlobalStatus != "ALLOW" {
		t.Fatalf("tar draft with reservation status=%s findings=%+v", got.GlobalStatus, got.Findings)
	}

	pod := draft
	pod.WasteType, pod.Weight = "pod", 20 // 60 - 20 = 40 < 50 reserved
	evaluation := evaluateCoachWaste(t, application, pod)
	if evaluation.GlobalStatus != "GUIDE" {
		t.Fatalf("reservation conflict status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding, ok := coachFindingByRule(evaluation, "D-004")
	if !ok || finding.Decision != "GUIDE" || finding.ReasonCode != "OFFLINE_RESERVATION_CONFLICT" {
		t.Fatalf("reservation conflict guidance = %+v", evaluation.Findings)
	}
	if finding.Numbers["locked"] != 50 || finding.Numbers["weft_after"] != 40 || finding.Numbers["weft_balance"] != 60 {
		t.Fatalf("reservation conflict numbers = %+v", finding.Numbers)
	}
	if !strings.Contains(finding.Message, "رزرو") || !strings.Contains(finding.Message, "آفلاین") {
		t.Fatalf("reservation conflict message = %q", finding.Message)
	}
	if finding.NextAction == nil || finding.NextAction.Tab != "nakh-salon" {
		t.Fatalf("reservation conflict next action = %+v", finding.NextAction)
	}
	if evaluation.Steps[2].State != "current" || evaluation.Steps[3].State != "remaining" {
		t.Fatalf("reservation conflict steps = %+v", evaluation.Steps)
	}

	// Leaving exactly the reserved amount is accepted by the same tolerance.
	exact := draft
	exact.WasteType, exact.Weight = "pod", 10
	if got := evaluateCoachWaste(t, application, exact); got.GlobalStatus != "ALLOW" {
		t.Fatalf("exact reservation boundary status=%s findings=%+v", got.GlobalStatus, got.Findings)
	}
	requireWasteRowsUnchanged(t, application, before)
}

func TestSupervisorWasteEditAllowsExistingRowWithoutWriting(t *testing.T) {
	application, draft, _, chelleID := newCoachWasteFixture(t)
	graph, err := supervisorgraph.Load()
	if err != nil {
		t.Fatal(err)
	}
	rowID := insertCoachWasteRow(t, application, draft.Machine, draft.ShomChelle, chelleID, "tar", 10)
	before := wasteCoachRowCounts(t, application)
	beforeRow := coachWasteRowSnapshot(t, application, rowID)

	for _, tc := range []struct {
		name   string
		mutate func(*supervisorWasteDraft)
	}{
		{name: "id (direct evaluate draft shape)", mutate: func(d *supervisorWasteDraft) { d.ID = rowID }},
		{name: "editing_id (form bridge fallback)", mutate: func(d *supervisorWasteDraft) { d.EditingID = rowID }},
		{name: "both", mutate: func(d *supervisorWasteDraft) { d.ID, d.EditingID = rowID, rowID }},
		{name: "id wins over a different editing_id like the handler", mutate: func(d *supervisorWasteDraft) { d.ID, d.EditingID = rowID, rowID+500 }},
	} {
		edit := draft
		edit.Weight = 6
		tc.mutate(&edit)
		evaluation := evaluateCoachWaste(t, application, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("%s: existing waste edit should be ALLOW without findings: %+v", tc.name, evaluation.Findings)
		}
		if evaluation.Operation != "production_waste.update" || evaluation.Surface != "waste" ||
			evaluation.EvaluatorID != "evaluator:coach-waste" || evaluation.WorkflowID != "W-E02" ||
			evaluation.GraphVersion != graph.GraphVersion || evaluation.RuleSetVersion != "jojo-coach-0.1.0" ||
			evaluation.Mode != "coach-readonly" {
			t.Fatalf("%s: waste edit metadata is not graph-grounded: %+v", tc.name, evaluation)
		}
		if states := coachWasteStepStates(evaluation); states != "done,done,done,current" {
			t.Fatalf("%s: edit step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, fmt.Sprintf("edit_id=%d", rowID)) ||
			!strings.Contains(evidence, "exists=true") || !strings.Contains(evidence, "old_type=tar") ||
			!strings.Contains(evidence, "old_weight=10.000") {
			t.Fatalf("%s: draft_fields evidence should carry the verified edit target and old row: %q", tc.name, evidence)
		}
		if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "old_counted=true") ||
			!strings.Contains(evidence, "warp_before=90.000") || !strings.Contains(evidence, "warp_balance=94.000") {
			t.Fatalf("%s: stock evidence should show the reversed and reapplied old row: %q", tc.name, evidence)
		}
		for _, rule := range []string{"E-002", "E-011", "G-002", "D-004"} {
			if hasCoachRule(evaluation, rule) {
				t.Fatalf("%s: valid edit must not carry %s: %+v", tc.name, rule, evaluation.Findings)
			}
		}
	}

	requireWasteRowsUnchanged(t, application, before)
	if afterRow := coachWasteRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("waste evaluator changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
}

func TestSupervisorWasteEditGuidesMissingRecord(t *testing.T) {
	application, draft, _, _ := newCoachWasteFixture(t)
	before := wasteCoachRowCounts(t, application)

	for _, tc := range []struct {
		name   string
		wantID int64
		mutate func(*supervisorWasteDraft)
	}{
		{name: "editing_id", wantID: 4242, mutate: func(d *supervisorWasteDraft) { d.EditingID = 4242 }},
		{name: "id", wantID: 4243, mutate: func(d *supervisorWasteDraft) { d.ID = 4243 }},
		{name: "both", wantID: 4244, mutate: func(d *supervisorWasteDraft) { d.ID, d.EditingID = 4244, 4244 }},
		{name: "id wins over a different editing_id", wantID: 4245, mutate: func(d *supervisorWasteDraft) { d.ID, d.EditingID = 4245, 4246 }},
	} {
		edit := draft
		tc.mutate(&edit)
		evaluation := evaluateCoachWaste(t, application, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" {
			t.Fatalf("%s: missing edit target status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		if evaluation.Operation != "production_waste.update" {
			t.Fatalf("%s: missing edit target operation=%q", tc.name, evaluation.Operation)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("%s: missing edit target should only guide the missing row: %+v", tc.name, evaluation.Findings)
		}
		finding, ok := coachFindingByRule(evaluation, "E-002")
		if !ok || finding.Decision != "GUIDE" || finding.ReasonCode != "NOT_FOUND" || finding.NextAction == nil ||
			finding.NextAction.Tab != "consumption" || finding.NextAction.Field != "id" ||
			finding.Numbers["edit_id"] != float64(tc.wantID) ||
			!strings.Contains(finding.Message, fmt.Sprintf("%d", tc.wantID)) ||
			!strings.Contains(finding.Message, "پیدا نشد") {
			t.Fatalf("%s: missing edit target guidance=%+v", tc.name, finding)
		}
		if states := coachWasteStepStates(evaluation); states != "current,remaining,remaining,remaining" {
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
	emptyEdit := supervisorWasteDraft{EditingID: 7}
	evaluation := evaluateCoachWaste(t, application, emptyEdit)
	if evaluation.GlobalStatus != "GUIDE" || hasCoachRule(evaluation, "PILOT-EDIT-001") ||
		hasCoachRule(evaluation, "E-011") {
		t.Fatalf("empty editing draft should guide the missing row, not PILOT-EDIT-001: %+v", evaluation)
	}
	if finding, ok := coachFindingByRule(evaluation, "E-002"); !ok || finding.ReasonCode != "NOT_FOUND" {
		t.Fatalf("empty editing draft guidance=%+v", evaluation.Findings)
	}

	requireWasteRowsUnchanged(t, application, before)
}

func TestSupervisorWasteEditUsesCreateFieldRules(t *testing.T) {
	application, draft, _, chelleID := newCoachWasteFixture(t)
	rowID := insertCoachWasteRow(t, application, draft.Machine, draft.ShomChelle, chelleID, "tar", 10)
	before := wasteCoachRowCounts(t, application)
	beforeRow := coachWasteRowSnapshot(t, application, rowID)

	for _, tc := range []struct {
		name   string
		rule   string
		reason string
		tab    string
		field  string
		mutate func(*supervisorWasteDraft)
	}{
		{name: "missing machine", rule: "E-002", reason: "DRAFT_INCOMPLETE", tab: "consumption", field: "form",
			mutate: func(d *supervisorWasteDraft) { d.Machine = "   " }},
		{name: "missing chelle", rule: "E-002", reason: "DRAFT_INCOMPLETE", tab: "consumption", field: "form",
			mutate: func(d *supervisorWasteDraft) { d.ChelleID, d.ShomChelle = 0, "   " }},
		{name: "invalid machine", rule: "E-002", reason: "INVALID_MACHINE", tab: "consumption", field: "machine",
			mutate: func(d *supervisorWasteDraft) { d.Machine = "1.5" }},
		{name: "invalid waste type", rule: "E-011", reason: "INVALID_WASTE_TYPE", tab: "consumption", field: "waste_type",
			mutate: func(d *supervisorWasteDraft) { d.WasteType = "metal" }},
		{name: "missing weight", rule: "E-011", reason: "DRAFT_INCOMPLETE", tab: "consumption", field: "weight",
			mutate: func(d *supervisorWasteDraft) { d.Weight = 0 }},
		{name: "negative weight", rule: "E-011", reason: "INVALID_WEIGHT", tab: "consumption", field: "weight",
			mutate: func(d *supervisorWasteDraft) { d.Weight = -5 }},
		{name: "nan weight", rule: "E-011", reason: "INVALID_WEIGHT", tab: "consumption", field: "weight",
			mutate: func(d *supervisorWasteDraft) { d.Weight = math.NaN() }},
		{name: "missing reason", rule: "E-011", reason: "DRAFT_INCOMPLETE", tab: "consumption", field: "reason",
			mutate: func(d *supervisorWasteDraft) { d.Reason = "   " }},
		{name: "wrong machine for chelle", rule: "E-011", reason: "CHELLE_MACHINE_MISMATCH", tab: "gere", field: "",
			mutate: func(d *supervisorWasteDraft) { d.Machine = "6" }},
		{name: "wrong chelle number", rule: "E-011", reason: "CHELLE_NUMBER_MISMATCH", tab: "consumption", field: "chelle_id",
			mutate: func(d *supervisorWasteDraft) { d.ShomChelle = "CH-JOJO-OTHER" }},
	} {
		edit := draft
		edit.EditingID = rowID
		tc.mutate(&edit)
		evaluation := evaluateCoachWaste(t, application, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" {
			t.Fatalf("%s: invalid edit field status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		if evaluation.Operation != "production_waste.update" {
			t.Fatalf("%s: invalid edit field operation=%q", tc.name, evaluation.Operation)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") || hasCoachRule(evaluation, "G-002") {
			t.Fatalf("%s: invalid edit field should be one plain guide: %+v", tc.name, evaluation.Findings)
		}
		finding, ok := coachFindingByRule(evaluation, tc.rule)
		if !ok || finding.Decision != "GUIDE" || finding.ReasonCode != tc.reason ||
			finding.NextAction == nil || finding.NextAction.Tab != tc.tab || finding.NextAction.Field != tc.field {
			t.Fatalf("%s: invalid edit field guidance=%+v", tc.name, finding)
		}
		if states := coachWasteStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("%s: invalid edit field step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" {
				t.Fatalf("%s: invalid edit draft marked a step done: %+v", tc.name, evaluation.Steps)
			}
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("%s: invalid edit evaluation is not JSON-safe: %v", tc.name, err)
		}
	}

	requireWasteRowsUnchanged(t, application, before)
	if afterRow := coachWasteRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("invalid waste edit evaluation changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
}

func TestSupervisorWasteEditMirrorsStockSemantics(t *testing.T) {
	t.Run("same scope reduction reverses the old row", func(t *testing.T) {
		application, draft, _, chelleID := newCoachWasteFixture(t)
		rowID := insertCoachWasteRow(t, application, draft.Machine, draft.ShomChelle, chelleID, "tar", 80)
		before := wasteCoachRowCounts(t, application)
		beforeRow := coachWasteRowSnapshot(t, application, rowID)
		current, err := application.readSalonMaterialStock(nil, draft.Machine, chelleID, draft.ShomChelle)
		if err != nil {
			t.Fatal(err)
		}
		if current.warpBalance != 20 {
			t.Fatalf("seeded warp balance=%.3f want 20", current.warpBalance)
		}

		edit := draft
		edit.ID = rowID
		edit.Weight = 25
		evaluation := evaluateCoachWaste(t, application, edit)
		// Without reversing the old 80, before(20)-25 would be a 5kg shortage;
		// the handler's UPDATE removes that old row's effect first.
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "production_waste.update" ||
			len(evaluation.Findings) != 0 {
			t.Fatalf("reduced same-scope edit status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "old_counted=true") ||
			!strings.Contains(evidence, "warp_before=20.000") || !strings.Contains(evidence, "warp_balance=75.000") {
			t.Fatalf("reduced edit stock evidence=%q", evidence)
		}
		requireWasteRowsUnchanged(t, application, before)
		if afterRow := coachWasteRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("reduced edit changed the row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("same scope increase reports the net shortage", func(t *testing.T) {
		application, draft, _, chelleID := newCoachWasteFixture(t)
		rowID := insertCoachWasteRow(t, application, draft.Machine, draft.ShomChelle, chelleID, "tar", 10)
		before := wasteCoachRowCounts(t, application)
		beforeRow := coachWasteRowSnapshot(t, application, rowID)

		edit := draft
		edit.ID = rowID
		edit.Weight = 101
		evaluation := evaluateCoachWaste(t, application, edit)
		if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "production_waste.update" {
			t.Fatalf("increased edit status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding, ok := coachFindingByRule(evaluation, "E-011")
		if !ok || finding.Decision != "GUIDE" || finding.ReasonCode != "WARP_STOCK_SHORTAGE" {
			t.Fatalf("increased edit guidance=%+v", evaluation.Findings)
		}
		for key, want := range map[string]float64{
			"edit_id": float64(rowID), "old_weight": 10, "weight": 101, "requested": 101,
			"required": 91, "available": 90, "deficit": 1,
			"warp_balance": 90, "warp_after": -1, "weft_after": 60, "warp_charge": 91, "weft_charge": 0,
		} {
			if got := finding.Numbers[key]; got != want {
				t.Fatalf("increased edit numbers[%s]=%v want %v: %+v", key, got, want, finding.Numbers)
			}
		}
		if !strings.Contains(finding.Message, "101.000") || !strings.Contains(finding.Message, "91.000") ||
			!strings.Contains(finding.Message, "90.000") {
			t.Fatalf("increased edit message=%q", finding.Message)
		}
		if states := coachWasteStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("increased edit step states=%s: %+v", states, evaluation.Steps)
		}
		requireWasteRowsUnchanged(t, application, before)
		if afterRow := coachWasteRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("blocked edit changed the row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("type change reverses the old mixed charge", func(t *testing.T) {
		application, draft, _, chelleID := newCoachWasteFixture(t)
		rowID := insertCoachWasteRow(t, application, draft.Machine, draft.ShomChelle, chelleID, "fabric", 30)
		before := wasteCoachRowCounts(t, application)
		beforeRow := coachWasteRowSnapshot(t, application, rowID)
		current, err := application.readSalonMaterialStock(nil, draft.Machine, chelleID, draft.ShomChelle)
		if err != nil {
			t.Fatal(err)
		}
		// mixed 30 with no woven rolls charges 15 to each material:
		// warp 100-(30-15)=85 and weft 60-15=45.
		if current.warpBalance != 85 || current.weftBalance() != 45 {
			t.Fatalf("seeded stock warp=%.3f weft=%.3f want 85/45", current.warpBalance, current.weftBalance())
		}

		edit := draft
		edit.ID = rowID
		edit.WasteType, edit.Weight = "tar", 86
		evaluation := evaluateCoachWaste(t, application, edit)
		// Reversing fabric 30 restores warp to 100 (mixed charge 15 removed),
		// then tar 86 leaves 14. A create-style check from 85 would flag 1kg.
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "production_waste.update" ||
			len(evaluation.Findings) != 0 {
			t.Fatalf("mixed-to-tar edit status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "old_counted=true") ||
			!strings.Contains(evidence, "old_type=fabric") || !strings.Contains(evidence, "warp_before=85.000") ||
			!strings.Contains(evidence, "warp_balance=14.000") {
			t.Fatalf("mixed-to-tar edit stock evidence=%q", evidence)
		}
		requireWasteRowsUnchanged(t, application, before)
		if afterRow := coachWasteRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("mixed-to-tar edit changed the row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("mixed edit shortage uses the recomputed weft charge", func(t *testing.T) {
		application, draft, _, chelleID := newCoachWasteFixture(t)
		rowID := insertCoachWasteRow(t, application, draft.Machine, draft.ShomChelle, chelleID, "fabric", 30)

		edit := draft
		edit.ID = rowID
		edit.WasteType, edit.Weight = "fabric", 130
		evaluation := evaluateCoachWaste(t, application, edit)
		finding, ok := coachFindingByRule(evaluation, "E-011")
		if evaluation.GlobalStatus != "GUIDE" || !ok || finding.ReasonCode != "WEFT_STOCK_SHORTAGE" {
			t.Fatalf("mixed edit shortage status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		// mixed 130 charges 65; warp 100-(130-65)=35 and weft 60-65=-5.
		for key, want := range map[string]float64{
			"old_weight": 30, "weight": 130, "required": 50, "available": 45, "deficit": 5,
			"warp_balance": 85, "weft_balance": 45, "warp_after": 35, "weft_after": -5, "warp_charge": 50, "weft_charge": 50,
		} {
			if got := finding.Numbers[key]; got != want {
				t.Fatalf("mixed edit numbers[%s]=%v want %v: %+v", key, got, want, finding.Numbers)
			}
		}
		if states := coachWasteStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("mixed edit step states=%s: %+v", states, evaluation.Steps)
		}
	})

	secondChelle := func(t *testing.T, application *app, shom, machine string) int64 {
		t.Helper()
		if _, err := application.exec(`INSERT INTO chelle (shom_chelle,hambaft_chelle,w_chelle,machin_chelle)
			VALUES (?,?,100,?)`, shom, "هم‌بافت تار ضایعات جوجو دوم", machine); err != nil {
			t.Fatal(err)
		}
		var id int64
		if err := application.queryRow(`SELECT id_chelle FROM chelle WHERE shom_chelle=?`, shom).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}

	t.Run("moving to another machine uses only the target scope", func(t *testing.T) {
		application, draft, _, chelleID := newCoachWasteFixture(t)
		rowID := insertCoachWasteRow(t, application, draft.Machine, draft.ShomChelle, chelleID, "tar", 80)
		otherChelleID := secondChelle(t, application, "CH-JOJO-WASTE-6", "6")

		edit := draft
		edit.ID = rowID
		edit.Machine, edit.ChelleID, edit.ShomChelle, edit.Weight = "6", otherChelleID, "CH-JOJO-WASTE-6", 110
		evaluation := evaluateCoachWaste(t, application, edit)
		finding, ok := coachFindingByRule(evaluation, "E-011")
		if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "production_waste.update" || !ok ||
			finding.ReasonCode != "WARP_STOCK_SHORTAGE" {
			t.Fatalf("moved edit shortage status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		// The target machine has its own untouched 100kg chelle; the old 80kg
		// row on machine 5 is not part of that scope and cannot be reversed there.
		for key, want := range map[string]float64{
			"edit_id": float64(rowID), "old_weight": 80, "weight": 110,
			"required": 110, "available": 100, "deficit": 10, "warp_balance": 100, "warp_after": -10,
		} {
			if got := finding.Numbers[key]; got != want {
				t.Fatalf("moved edit numbers[%s]=%v want %v: %+v", key, got, want, finding.Numbers)
			}
		}
		// A lighter move fits the target scope and is accepted.
		edit.Weight = 40
		evaluation = evaluateCoachWaste(t, application, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("valid moved edit status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "old_counted=false") ||
			!strings.Contains(evidence, "warp_balance=60.000") {
			t.Fatalf("valid moved edit stock evidence=%q", evidence)
		}
		oldStock, err := application.readSalonMaterialStock(nil, draft.Machine, chelleID, draft.ShomChelle)
		if err != nil {
			t.Fatal(err)
		}
		if oldStock.warpBalance != 20 {
			t.Fatalf("old scope stock changed by evaluation: warp=%.3f want 20", oldStock.warpBalance)
		}
	})

	t.Run("moving to another chelle on the same machine uses only the target chelle", func(t *testing.T) {
		application, draft, _, chelleID := newCoachWasteFixture(t)
		rowID := insertCoachWasteRow(t, application, draft.Machine, draft.ShomChelle, chelleID, "tar", 80)
		otherChelleID := secondChelle(t, application, "CH-JOJO-WASTE-5B", "5")

		edit := draft
		edit.ID = rowID
		edit.ChelleID, edit.ShomChelle, edit.Weight = otherChelleID, "CH-JOJO-WASTE-5B", 110
		evaluation := evaluateCoachWaste(t, application, edit)
		finding, ok := coachFindingByRule(evaluation, "E-011")
		if evaluation.GlobalStatus != "GUIDE" || !ok || finding.ReasonCode != "WARP_STOCK_SHORTAGE" {
			t.Fatalf("chelle-move edit status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		for key, want := range map[string]float64{
			"required": 110, "available": 100, "deficit": 10, "warp_balance": 100, "warp_after": -10,
		} {
			if got := finding.Numbers[key]; got != want {
				t.Fatalf("chelle-move numbers[%s]=%v want %v: %+v", key, got, want, finding.Numbers)
			}
		}
	})
}

func TestSupervisorWasteEditMatchesStockScopeAttribution(t *testing.T) {
	linkChelleToMachine := func(t *testing.T, application *app, machine string, chelleID int64) {
		t.Helper()
		if _, err := application.exec(`INSERT INTO gere (name_gere,shom_chelle_gere,machin_gere,chelle_id_gere)
			VALUES ('گره‌زن ضایعات جوجو',?,?,?)`, "CH-JOJO-WASTE", machine, chelleID); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("tar on the same chelle is counted on another machine", func(t *testing.T) {
		application, draft, _, chelleID := newCoachWasteFixture(t)
		linkChelleToMachine(t, application, "6", chelleID)
		rowID := insertCoachWasteRow(t, application, draft.Machine, draft.ShomChelle, chelleID, "tar", 80)
		current, err := application.readSalonMaterialStock(nil, "6", chelleID, draft.ShomChelle)
		if err != nil {
			t.Fatal(err)
		}
		// salonWarpUsage matches tar waste by chelle id alone, so the machine 5
		// row is already inside machine 6's before snapshot.
		if current.warpBalance != 20 {
			t.Fatalf("machine 6 warp balance=%.3f want 20", current.warpBalance)
		}

		edit := draft
		edit.ID = rowID
		edit.Machine, edit.Weight = "6", 25
		evaluation := evaluateCoachWaste(t, application, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "production_waste.update" ||
			len(evaluation.Findings) != 0 {
			t.Fatalf("same-chelle tar edit on machine 6 status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "old_counted=true") ||
			!strings.Contains(evidence, "warp_before=20.000") || !strings.Contains(evidence, "warp_balance=75.000") {
			t.Fatalf("same-chelle tar edit stock evidence=%q", evidence)
		}
	})

	t.Run("pod on the same chelle is not counted on another machine", func(t *testing.T) {
		application, draft, ham, chelleID := newCoachWasteFixture(t)
		linkChelleToMachine(t, application, "6", chelleID)
		if _, err := application.exec(`INSERT INTO nakh_salon
			(tarikh_nakh_salon,shom_machin_nakh_salon,ham_nakh_salon,w_nakh_salon,shom_chelle_nakh_salon,mosh_name_nakh_salon,vor_khor_nakh_salon,nakh_name_nakh_salon,chelle_id_nakh_salon)
			VALUES ('1405/10/01','6',?,60,'CH-JOJO-WASTE','مشتری ضایعات جوجو','vorud','نخ پود ضایعات جوجو',?)`, ham, chelleID); err != nil {
			t.Fatal(err)
		}
		rowID := insertCoachWasteRow(t, application, draft.Machine, draft.ShomChelle, chelleID, "pod", 10)
		current, err := application.readSalonMaterialStock(nil, "6", chelleID, draft.ShomChelle)
		if err != nil {
			t.Fatal(err)
		}
		// readSalonMaterialStock always restricts pod waste to the machine, so
		// the old machine 5 pod row is not part of machine 6's before snapshot.
		if current.weftBalance() != 60 {
			t.Fatalf("machine 6 weft balance=%.3f want 60", current.weftBalance())
		}

		edit := draft
		edit.ID = rowID
		edit.Machine, edit.WasteType, edit.Weight = "6", "pod", 65
		evaluation := evaluateCoachWaste(t, application, edit)
		finding, ok := coachFindingByRule(evaluation, "E-011")
		if evaluation.GlobalStatus != "GUIDE" || !ok || finding.ReasonCode != "WEFT_STOCK_SHORTAGE" {
			t.Fatalf("same-chelle pod edit on machine 6 status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		for key, want := range map[string]float64{
			"old_weight": 10, "weight": 65, "required": 65, "available": 60, "deficit": 5,
			"weft_balance": 60, "weft_after": -5,
		} {
			if got := finding.Numbers[key]; got != want {
				t.Fatalf("same-chelle pod edit numbers[%s]=%v want %v: %+v", key, got, want, finding.Numbers)
			}
		}
	})
}

func TestSupervisorWasteEditMirrorsOfflineReservationGuard(t *testing.T) {
	insertReservation := func(t *testing.T, application *app, machine, shom, ham string, chelleID int64, locked float64) {
		t.Helper()
		if _, err := application.exec(`INSERT INTO offline_weft_reservations
			(device_id,machine,chelle_id,shom_chelle,hambaft,locked_kg,created_at,updated_at)
			VALUES ('device-waste-edit',?,?,?,?,?,'2026-12-25T20:00:00Z','2026-12-25T20:00:00Z')`,
			machine, chelleID, shom, ham, locked); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("same scope pod edit crosses the reservation", func(t *testing.T) {
		application, draft, ham, chelleID := newCoachWasteFixture(t)
		insertReservation(t, application, draft.Machine, draft.ShomChelle, ham, chelleID, 50)
		rowID := insertCoachWasteRow(t, application, draft.Machine, draft.ShomChelle, chelleID, "pod", 10)
		before := wasteCoachRowCounts(t, application)
		beforeRow := coachWasteRowSnapshot(t, application, rowID)

		edit := draft
		edit.ID = rowID
		edit.WasteType, edit.Weight = "pod", 20
		evaluation := evaluateCoachWaste(t, application, edit)
		finding, ok := coachFindingByRule(evaluation, "D-004")
		if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "production_waste.update" || !ok ||
			finding.Decision != "GUIDE" || finding.ReasonCode != "OFFLINE_RESERVATION_CONFLICT" {
			t.Fatalf("edit reservation conflict status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		// before is the current stock after the old 10kg pod row: 60-10=50.
		// Reversing it gives 60, then the new 20 leaves 40 < 50 reserved.
		for key, want := range map[string]float64{
			"edit_id": float64(rowID), "old_weight": 10, "weight": 20,
			"locked": 50, "weft_balance": 50, "weft_after": 40, "available": 0,
		} {
			if got := finding.Numbers[key]; got != want {
				t.Fatalf("edit reservation numbers[%s]=%v want %v: %+v", key, got, want, finding.Numbers)
			}
		}
		if !strings.Contains(finding.Message, "رزرو") || !strings.Contains(finding.Message, "آفلاین") {
			t.Fatalf("edit reservation message=%q", finding.Message)
		}
		if finding.NextAction == nil || finding.NextAction.Tab != "nakh-salon" {
			t.Fatalf("edit reservation next action=%+v", finding.NextAction)
		}
		if states := coachWasteStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("edit reservation step states=%s: %+v", states, evaluation.Steps)
		}

		// A lighter edit leaves 60-5=55 >= 50 and stays accepted.
		edit.Weight = 5
		evaluation = evaluateCoachWaste(t, application, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("reduced pod edit with reservation status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "old_counted=true") ||
			!strings.Contains(evidence, "weft_balance=55.000") {
			t.Fatalf("reduced pod edit stock evidence=%q", evidence)
		}
		requireWasteRowsUnchanged(t, application, before)
		if afterRow := coachWasteRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("reservation edit changed the row: before=%q after=%q", beforeRow, afterRow)
		}
	})

	t.Run("tar to mixed edit adds a weft charge that crosses the reservation", func(t *testing.T) {
		application, draft, ham, chelleID := newCoachWasteFixture(t)
		insertReservation(t, application, draft.Machine, draft.ShomChelle, ham, chelleID, 50)
		rowID := insertCoachWasteRow(t, application, draft.Machine, draft.ShomChelle, chelleID, "tar", 80)

		edit := draft
		edit.ID = rowID
		edit.WasteType, edit.Weight = "fabric", 30
		evaluation := evaluateCoachWaste(t, application, edit)
		finding, ok := coachFindingByRule(evaluation, "D-004")
		if evaluation.GlobalStatus != "GUIDE" || !ok || finding.ReasonCode != "OFFLINE_RESERVATION_CONFLICT" {
			t.Fatalf("tar-to-mixed reservation status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		// The old tar row left warp at 20 and weft at 60. Reversing it and
		// applying fabric 30 charges 15 to weft, leaving 45 < 50 reserved.
		for key, want := range map[string]float64{
			"old_weight": 80, "weight": 30, "locked": 50, "weft_balance": 60, "weft_after": 45, "available": 0,
		} {
			if got := finding.Numbers[key]; got != want {
				t.Fatalf("tar-to-mixed numbers[%s]=%v want %v: %+v", key, got, want, finding.Numbers)
			}
		}
	})

	t.Run("moving a pod row checks the target machine reservation without reversing it there", func(t *testing.T) {
		application, draft, ham, chelleID := newCoachWasteFixture(t)
		if _, err := application.exec(`INSERT INTO chelle (shom_chelle,hambaft_chelle,w_chelle,machin_chelle)
			VALUES ('CH-JOJO-WASTE-6','هم‌بافت تار ضایعات جوجو ۶',100,'6')`); err != nil {
			t.Fatal(err)
		}
		var otherChelleID int64
		if err := application.queryRow(`SELECT id_chelle FROM chelle WHERE shom_chelle='CH-JOJO-WASTE-6'`).Scan(&otherChelleID); err != nil {
			t.Fatal(err)
		}
		if _, err := application.exec(`INSERT INTO nakh_salon
			(tarikh_nakh_salon,shom_machin_nakh_salon,ham_nakh_salon,w_nakh_salon,shom_chelle_nakh_salon,mosh_name_nakh_salon,vor_khor_nakh_salon,nakh_name_nakh_salon,chelle_id_nakh_salon)
			VALUES ('1405/10/01','6',?,60,'CH-JOJO-WASTE-6','مشتری ضایعات جوجو','vorud','نخ پود ضایعات جوجو',?)`, ham, otherChelleID); err != nil {
			t.Fatal(err)
		}
		insertReservation(t, application, "6", "CH-JOJO-WASTE-6", ham, otherChelleID, 50)
		rowID := insertCoachWasteRow(t, application, draft.Machine, draft.ShomChelle, chelleID, "pod", 10)

		edit := draft
		edit.ID = rowID
		edit.Machine, edit.ChelleID, edit.ShomChelle, edit.WasteType, edit.Weight = "6", otherChelleID, "CH-JOJO-WASTE-6", "pod", 20
		evaluation := evaluateCoachWaste(t, application, edit)
		finding, ok := coachFindingByRule(evaluation, "D-004")
		if evaluation.GlobalStatus != "GUIDE" || !ok || finding.ReasonCode != "OFFLINE_RESERVATION_CONFLICT" {
			t.Fatalf("moved pod reservation status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		// The old machine 5 pod row is not part of machine 6's before snapshot,
		// so the target starts at 60 and ends at 40. A wrongly reversed old row
		// would report weft_balance=50 here.
		for key, want := range map[string]float64{
			"old_weight": 10, "weight": 20, "locked": 50, "weft_balance": 60, "weft_after": 40, "available": 0,
		} {
			if got := finding.Numbers[key]; got != want {
				t.Fatalf("moved pod reservation numbers[%s]=%v want %v: %+v", key, got, want, finding.Numbers)
			}
		}
	})
}

func TestSupervisorWasteEditReportsUnknownWhenFactsUnavailable(t *testing.T) {
	t.Run("edit lookup closed database", func(t *testing.T) {
		application, draft, _, chelleID := newCoachWasteFixture(t)
		rowID := insertCoachWasteRow(t, application, draft.Machine, draft.ShomChelle, chelleID, "tar", 10)
		edit := draft
		edit.ID = rowID
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachWaste(t, application, edit)
		if evaluation.GlobalStatus != "UNKNOWN" || evaluation.Operation != "production_waste.update" {
			t.Fatalf("closed database edit status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding, ok := coachFindingByRule(evaluation, "G-002")
		if !ok || finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("closed database edit guidance=%+v", evaluation.Findings)
		}
		if states := coachWasteStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("closed database edit step states=%s: %+v", states, evaluation.Steps)
		}
	})

	t.Run("edit row table missing", func(t *testing.T) {
		application, draft, _, chelleID := newCoachWasteFixture(t)
		rowID := insertCoachWasteRow(t, application, draft.Machine, draft.ShomChelle, chelleID, "tar", 10)
		edit := draft
		edit.ID = rowID
		if _, err := application.exec(`DROP TABLE production_waste`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachWaste(t, application, edit)
		if evaluation.GlobalStatus != "UNKNOWN" || evaluation.Operation != "production_waste.update" {
			t.Fatalf("missing waste table edit status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding, ok := coachFindingByRule(evaluation, "G-002")
		if !ok || finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("missing waste table edit guidance=%+v", evaluation.Findings)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" {
				t.Fatalf("missing waste table edit marked a step done: %+v", evaluation.Steps)
			}
		}
	})

	t.Run("edit stock facts missing", func(t *testing.T) {
		application, draft, _, chelleID := newCoachWasteFixture(t)
		rowID := insertCoachWasteRow(t, application, draft.Machine, draft.ShomChelle, chelleID, "tar", 10)
		edit := draft
		edit.ID = rowID
		edit.Weight = 5
		if _, err := application.exec(`DROP TABLE offline_weft_reservations`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachWaste(t, application, edit)
		if evaluation.GlobalStatus != "UNKNOWN" || evaluation.Operation != "production_waste.update" {
			t.Fatalf("missing reservation table edit status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding, ok := coachFindingByRule(evaluation, "G-002")
		if !ok || finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("missing reservation table edit guidance=%+v", evaluation.Findings)
		}
		if states := coachWasteStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("missing reservation table edit step states=%s: %+v", states, evaluation.Steps)
		}
	})
}

func TestSupervisorWasteReportsUnknownWhenFactsUnavailable(t *testing.T) {
	t.Run("lookup", func(t *testing.T) {
		application, draft, _, _ := newCoachWasteFixture(t)
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachWaste(t, application, draft)
		if evaluation.GlobalStatus != "UNKNOWN" {
			t.Fatalf("closed database status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding, ok := coachFindingByRule(evaluation, "G-002")
		if !ok || finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("closed database guidance = %+v", evaluation.Findings)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" {
				t.Fatalf("unknown lookup marked a step done: %+v", evaluation.Steps)
			}
		}
	})
	t.Run("stock", func(t *testing.T) {
		application, draft, _, _ := newCoachWasteFixture(t)
		if _, err := application.exec(`DROP TABLE production_waste`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachWaste(t, application, draft)
		if evaluation.GlobalStatus != "UNKNOWN" {
			t.Fatalf("missing stock table status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		if finding, ok := coachFindingByRule(evaluation, "G-002"); !ok || finding.Decision != "UNKNOWN" {
			t.Fatalf("missing stock table guidance = %+v", evaluation.Findings)
		}
		if evaluation.Steps[0].State != "done" || evaluation.Steps[1].State != "done" || evaluation.Steps[2].State == "done" {
			t.Fatalf("missing stock table steps = %+v", evaluation.Steps)
		}
	})
}

func TestSupervisorWasteMixedStockAfterMatchesReadStock(t *testing.T) {
	application, draft, ham, chelleID := newCoachWasteFixture(t)
	if _, err := application.exec(`INSERT INTO salon
		(id_salon,w_salon,machin_salon,ham_pod_salon,shom_chelle_salon,chelle_id_salon,ham_chelle_salon,tar_percent_salon,pod_percent_salon)
		VALUES (7001,40,'5',?,'CH-JOJO-WASTE',?,'هم‌بافت تار ضایعات جوجو',50,50)`, ham, chelleID); err != nil {
		t.Fatal(err)
	}
	before, err := application.readSalonMaterialStock(nil, draft.Machine, chelleID, draft.ShomChelle)
	if err != nil {
		t.Fatal(err)
	}
	wovenWarp, wovenWeft, err := application.readWasteWovenWeights(nil, draft.Machine, chelleID, draft.ShomChelle)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(wovenWarp-20) > 0.001 || math.Abs(wovenWeft-20) > 0.001 {
		t.Fatalf("woven weights warp=%.3f weft=%.3f want 20/20", wovenWarp, wovenWeft)
	}
	if got := evaluateCoachWaste(t, application, supervisorWasteDraft{
		Machine: draft.Machine, ChelleID: chelleID, ShomChelle: draft.ShomChelle,
		WasteType: "fabric", Weight: 30, Reason: draft.Reason,
	}); got.GlobalStatus != "ALLOW" {
		t.Fatalf("mixed waste with woven rolls status=%s findings=%+v", got.GlobalStatus, got.Findings)
	}
	simulated := supervisorWasteStockAfter(before, "fabric", 30, wovenWarp, wovenWeft)
	if _, err := application.exec(`INSERT INTO production_waste
		(waste_date,machine,shom_chelle,waste_type,weight,reason,operator_name,description,chelle_id_waste,corrective_action)
		VALUES ('1405/10/01','5','CH-JOJO-WASTE','fabric',30,'آزمایش','admin','',?,'')`, chelleID); err != nil {
		t.Fatal(err)
	}
	actual, err := application.readSalonMaterialStock(nil, draft.Machine, chelleID, draft.ShomChelle)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(simulated.warpBalance-actual.warpBalance) > 0.001 || math.Abs(simulated.weftBalance()-actual.weftBalance()) > 0.001 {
		t.Fatalf("simulated stock warp=%.3f weft=%.3f, real read warp=%.3f weft=%.3f",
			simulated.warpBalance, simulated.weftBalance(), actual.warpBalance, actual.weftBalance())
	}
	if math.Abs(simulated.mixedWeftCharge-15) > 0.001 {
		t.Fatalf("simulated mixed weft charge=%.3f want 15", simulated.mixedWeftCharge)
	}
}

func TestSupervisorWasteEditPredictedStockMatchesReadStock(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		oldType, newType     string
		oldWeight, newWeight float64
	}{
		{name: "mixed edit recomputes the charge", oldType: "fabric", oldWeight: 30, newType: "fabric", newWeight: 50},
		{name: "mixed to tar resets the old charge", oldType: "fabric", oldWeight: 30, newType: "tar", newWeight: 25},
	} {
		t.Run(tc.name, func(t *testing.T) {
			application, draft, ham, chelleID := newCoachWasteFixture(t)
			if _, err := application.exec(`INSERT INTO salon
				(id_salon,w_salon,machin_salon,ham_pod_salon,shom_chelle_salon,chelle_id_salon,ham_chelle_salon,tar_percent_salon,pod_percent_salon)
				VALUES (7001,40,'5',?,'CH-JOJO-WASTE',?,'هم‌بافت تار ضایعات جوجو',50,50)`, ham, chelleID); err != nil {
				t.Fatal(err)
			}
			rowID := insertCoachWasteRow(t, application, draft.Machine, draft.ShomChelle, chelleID, tc.oldType, tc.oldWeight)
			before := wasteCoachRowCounts(t, application)

			edit := draft
			edit.ID, edit.WasteType, edit.Weight = rowID, tc.newType, tc.newWeight
			evaluation := evaluateCoachWaste(t, application, edit)
			if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "production_waste.update" ||
				len(evaluation.Findings) != 0 {
				t.Fatalf("edit status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
			}

			// Now perform the write handler's UPDATE against the test database
			// and compare its real read to the balance the evaluator predicted.
			if _, err := application.exec(`UPDATE production_waste SET waste_type=?,weight=? WHERE id_waste=?`,
				tc.newType, tc.newWeight, rowID); err != nil {
				t.Fatal(err)
			}
			actual, err := application.readSalonMaterialStock(nil, draft.Machine, chelleID, draft.ShomChelle)
			if err != nil {
				t.Fatal(err)
			}
			want := fmt.Sprintf("warp_balance=%.3f weft_balance=%.3f", actual.warpBalance, actual.weftBalance())
			if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, want) {
				t.Fatalf("predicted edit stock evidence=%q, actual read stock=%q", evidence, want)
			}
			requireWasteRowsUnchanged(t, application, before)
		})
	}
}

func runCoachWasteDeleteHandler(t *testing.T, application *app, rowID int64) {
	t.Helper()
	request := httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/production-waste/%d", rowID), nil)
	recorder := httptest.NewRecorder()
	application.productionWasteByID(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("waste delete handler status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestSupervisorWasteDeleteAllowsExistingRowWithoutWriting(t *testing.T) {
	application, draft, _, chelleID := newCoachWasteFixture(t)
	graph, err := supervisorgraph.Load()
	if err != nil {
		t.Fatal(err)
	}
	rowID := insertCoachWasteRow(t, application, draft.Machine, draft.ShomChelle, chelleID, "tar", 10)
	if _, err := application.exec(`INSERT INTO machine_consumption
		(machine,shom_chelle,tar_used,pod_used,total_weight,remaining_weight,tarikh_consumption)
		VALUES ('5','CH-JOJO-WASTE',1,2,3,999,'1405/10/01')`); err != nil {
		t.Fatal(err)
	}
	before := wasteCoachRowCounts(t, application)
	beforeRow := coachWasteRowSnapshot(t, application, rowID)

	for _, tc := range []struct {
		name   string
		mutate func(*supervisorWasteDraft)
	}{
		{name: "id", mutate: func(d *supervisorWasteDraft) { d.ID = rowID }},
		{name: "editing_id fallback", mutate: func(d *supervisorWasteDraft) { d.EditingID = rowID }},
		{name: "both", mutate: func(d *supervisorWasteDraft) { d.ID, d.EditingID = rowID, rowID }},
		{name: "id wins over a different editing_id", mutate: func(d *supervisorWasteDraft) { d.ID, d.EditingID = rowID, rowID+500 }},
		{name: "create and update form fields are ignored", mutate: func(d *supervisorWasteDraft) {
			d.ID, d.Machine, d.ChelleID, d.ShomChelle = rowID, "", 0, "   "
			d.WasteType, d.Weight, d.Reason = "metal", -5, "   "
			d.Description, d.CorrectiveAction = "ignored", "ignored"
		}},
	} {
		deletion := draft
		deletion.Delete = true
		tc.mutate(&deletion)
		evaluation := evaluateCoachWaste(t, application, deletion)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("%s: existing waste delete should be ALLOW without findings: %+v", tc.name, evaluation.Findings)
		}
		if evaluation.Operation != "production_waste.delete" || evaluation.Surface != "waste" ||
			evaluation.EvaluatorID != "evaluator:coach-waste" || evaluation.WorkflowID != "W-E02" ||
			evaluation.GraphVersion != graph.GraphVersion || evaluation.RuleSetVersion != "jojo-coach-0.1.0" ||
			evaluation.Mode != "coach-readonly" {
			t.Fatalf("%s: waste delete metadata is not graph-grounded: %+v", tc.name, evaluation)
		}
		if len(evaluation.Steps) != 4 {
			t.Fatalf("%s: waste delete steps=%+v", tc.name, evaluation.Steps)
		}
		for i, key := range []string{"draft_fields", "machine_chelle", "stock", "ready"} {
			if evaluation.Steps[i].Key != key {
				t.Fatalf("%s: step %d key=%q want %q: %+v", tc.name, i, evaluation.Steps[i].Key, key, evaluation.Steps)
			}
		}
		if states := coachWasteStepStates(evaluation); states != "done,done,done,current" {
			t.Fatalf("%s: delete step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		for i := 0; i < 3; i++ {
			if evaluation.Steps[i].State != "done" || !strings.Contains(evaluation.Steps[i].Evidence, "delete=true") {
				t.Fatalf("%s: delete step %d should be done with delete evidence: %+v", tc.name, i, evaluation.Steps[i])
			}
		}
		if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, "exists=true") ||
			!strings.Contains(evidence, "handler=productionWasteByID") ||
			!strings.Contains(evidence, fmt.Sprintf("edit_id=%d", rowID)) ||
			!strings.Contains(evidence, "old_type=tar") || !strings.Contains(evidence, "old_weight=10.000") ||
			!strings.Contains(evidence, "old_machine=5") || !strings.Contains(evidence, "old_shom=CH-JOJO-WASTE") ||
			!strings.Contains(evidence, fmt.Sprintf("old_chelle_id=%d", chelleID)) {
			t.Fatalf("%s: delete target evidence=%q", tc.name, evidence)
		}
		if evidence := evaluation.Steps[1].Evidence; !strings.Contains(evidence, "handler_rebuilds_consumption=true") ||
			!strings.Contains(evidence, "rebuild_consumption=handler") ||
			!strings.Contains(evidence, "handler_stock_guard=none") ||
			!strings.Contains(evidence, "handler_offline_guard=none") ||
			!strings.Contains(evidence, "handler_dependency_guard=none") ||
			!strings.Contains(evidence, "machine_consumption_rows_before=1") ||
			!strings.Contains(evidence, "machine_consumption_rows_after=1") ||
			!strings.Contains(evidence, "machine_consumption_remaining_before=999.000") ||
			!strings.Contains(evidence, "machine_consumption_remaining_after=160.000") ||
			!strings.Contains(evidence, "remaining_weight=160.000") ||
			!strings.Contains(evidence, "waste_after=0.000") {
			t.Fatalf("%s: delete consumption evidence=%q", tc.name, evidence)
		}
		if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "old_counted=true") ||
			!strings.Contains(evidence, "warp_before=90.000") || !strings.Contains(evidence, "weft_before=60.000") ||
			!strings.Contains(evidence, "warp_after=100.000") || !strings.Contains(evidence, "weft_after=60.000") ||
			!strings.Contains(evidence, "warp_balance=100.000") || !strings.Contains(evidence, "weft_balance=60.000") ||
			!strings.Contains(evidence, "warp_freed=10.000") || !strings.Contains(evidence, "locked=0.000") ||
			!strings.Contains(evidence, "offline_blocked_after=false") ||
			!strings.Contains(evidence, "stock_guard=none") || !strings.Contains(evidence, "offline_guard=none") ||
			!strings.Contains(evidence, "reservation_guard=none") {
			t.Fatalf("%s: delete stock evidence=%q", tc.name, evidence)
		}
		if evidence := evaluation.Steps[3].Evidence; !strings.Contains(evidence, "final_delete=user_confirmed") ||
			!strings.Contains(evidence, "handler_final_check=productionWasteByID") ||
			!strings.Contains(evidence, "coach_deleted=false") {
			t.Fatalf("%s: delete ready evidence=%q", tc.name, evidence)
		}
		for _, want := range []string{
			"production_waste", "productionWasteByID", "machine_consumption", "rebuildConsumptionTx",
			"remaining_weight=160.000", "تأیید", "جوجو", "گارد",
		} {
			if !strings.Contains(evaluation.Summary, want) {
				t.Fatalf("%s: delete ALLOW summary should explain %q: %q", tc.name, want, evaluation.Summary)
			}
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("%s: delete evaluation is not JSON-safe: %v", tc.name, err)
		}
	}

	var decoded supervisorWasteDraft
	if err := json.Unmarshal([]byte(`{"id":41,"editing_id":42,"delete":true}`), &decoded); err != nil {
		t.Fatal(err)
	}
	if !decoded.Delete || decoded.ID != 41 || decoded.EditingID != 42 {
		t.Fatalf("decoded waste delete draft=%+v", decoded)
	}
	requireWasteRowsUnchanged(t, application, before)
	if afterRow := coachWasteRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("waste delete evaluator changed the target row: before=%q after=%q", beforeRow, afterRow)
	}
	var remaining float64
	if err := application.queryRow(`SELECT remaining_weight FROM machine_consumption WHERE machine='5' AND shom_chelle='CH-JOJO-WASTE'`).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining != 999 {
		t.Fatalf("waste delete evaluator rewrote machine_consumption: remaining=%.3f want 999", remaining)
	}
}

func TestSupervisorWasteDeleteMirrorsHandlerEffects(t *testing.T) {
	t.Run("tar deletion matches the handler stock and consumption rebuild", func(t *testing.T) {
		application, draft, ham, chelleID := newCoachWasteFixture(t)
		if _, err := application.exec(`INSERT INTO salon
			(id_salon,w_salon,machin_salon,ham_pod_salon,shom_chelle_salon,chelle_id_salon,ham_chelle_salon,tar_percent_salon,pod_percent_salon)
			VALUES (7001,40,'5',?,'CH-JOJO-WASTE',?,'هم‌بافت تار ضایعات جوجو',50,50)`, ham, chelleID); err != nil {
			t.Fatal(err)
		}
		rowID := insertCoachWasteRow(t, application, draft.Machine, draft.ShomChelle, chelleID, "tar", 10)
		if _, err := application.exec(`INSERT INTO machine_consumption
			(machine,shom_chelle,tar_used,pod_used,total_weight,remaining_weight,tarikh_consumption)
			VALUES ('5','CH-JOJO-WASTE',1,2,3,999,'1405/10/01')`); err != nil {
			t.Fatal(err)
		}
		before := wasteCoachRowCounts(t, application)
		beforeRow := coachWasteRowSnapshot(t, application, rowID)

		deletion := draft
		deletion.ID, deletion.Delete = rowID, true
		evaluation := evaluateCoachWaste(t, application, deletion)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 ||
			evaluation.Operation != "production_waste.delete" {
			t.Fatalf("tar delete preflight status=%s op=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		for _, want := range []string{
			"old_counted=true", "warp_before=70.000", "weft_before=40.000",
			"warp_after=80.000", "weft_after=40.000", "warp_freed=10.000",
		} {
			if !strings.Contains(evaluation.Steps[2].Evidence, want) {
				t.Fatalf("tar delete stock evidence should contain %q: %q", want, evaluation.Steps[2].Evidence)
			}
		}
		for _, want := range []string{
			"tar_used=20.000", "pod_used=20.000", "total_weight=40.000", "remaining_weight=120.000",
			"waste_after=0.000", "machine_consumption_rows_before=1", "machine_consumption_rows_after=1",
		} {
			if !strings.Contains(evaluation.Steps[1].Evidence, want) {
				t.Fatalf("tar delete consumption evidence should contain %q: %q", want, evaluation.Steps[1].Evidence)
			}
		}
		current, err := application.readSalonMaterialStock(nil, draft.Machine, chelleID, draft.ShomChelle)
		if err != nil {
			t.Fatal(err)
		}
		if current.warpBalance != 70 || current.weftBalance() != 40 {
			t.Fatalf("seeded stock warp=%.3f weft=%.3f want 70/40", current.warpBalance, current.weftBalance())
		}
		requireWasteRowsUnchanged(t, application, before)
		if afterRow := coachWasteRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("tar delete preflight changed the row: before=%q after=%q", beforeRow, afterRow)
		}

		// Now let the real DELETE handler do what the evaluator only predicted.
		runCoachWasteDeleteHandler(t, application, rowID)
		actual, err := application.readSalonMaterialStock(nil, draft.Machine, chelleID, draft.ShomChelle)
		if err != nil {
			t.Fatal(err)
		}
		if actual.warpBalance != 80 || actual.weftBalance() != 40 {
			t.Fatalf("handler stock warp=%.3f weft=%.3f want 80/40", actual.warpBalance, actual.weftBalance())
		}
		var tarUsed, podUsed, totalWeight, remainingWeight float64
		if err := application.queryRow(`SELECT tar_used,pod_used,total_weight,remaining_weight
			FROM machine_consumption WHERE machine='5' AND shom_chelle='CH-JOJO-WASTE'`).
			Scan(&tarUsed, &podUsed, &totalWeight, &remainingWeight); err != nil {
			t.Fatal(err)
		}
		if tarUsed != 20 || podUsed != 20 || totalWeight != 40 || remainingWeight != 120 {
			t.Fatalf("handler rebuilt consumption tar=%v pod=%v total=%v remaining=%v want 20/20/40/120",
				tarUsed, podUsed, totalWeight, remainingWeight)
		}
		if rows := rowCount(t, application, "machine_consumption"); rows != 1 {
			t.Fatalf("handler machine_consumption rows=%d want 1", rows)
		}
	})

	t.Run("mixed deletion reverses the mixed waste charge", func(t *testing.T) {
		application, draft, _, chelleID := newCoachWasteFixture(t)
		rowID := insertCoachWasteRow(t, application, draft.Machine, draft.ShomChelle, chelleID, "fabric", 30)
		before := wasteCoachRowCounts(t, application)
		beforeRow := coachWasteRowSnapshot(t, application, rowID)

		deletion := draft
		deletion.ID, deletion.Delete = rowID, true
		evaluation := evaluateCoachWaste(t, application, deletion)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("mixed delete preflight status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		for _, want := range []string{
			"old_counted=true", "warp_before=85.000", "weft_before=45.000",
			"warp_after=100.000", "weft_after=60.000", "warp_freed=15.000", "weft_freed=15.000",
		} {
			if !strings.Contains(evaluation.Steps[2].Evidence, want) {
				t.Fatalf("mixed delete stock evidence should contain %q: %q", want, evaluation.Steps[2].Evidence)
			}
		}
		if !strings.Contains(evaluation.Steps[1].Evidence, "remaining_weight=160.000") ||
			!strings.Contains(evaluation.Steps[1].Evidence, "waste_after=0.000") {
			t.Fatalf("mixed delete consumption evidence=%q", evaluation.Steps[1].Evidence)
		}
		requireWasteRowsUnchanged(t, application, before)
		if afterRow := coachWasteRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("mixed delete preflight changed the row: before=%q after=%q", beforeRow, afterRow)
		}

		runCoachWasteDeleteHandler(t, application, rowID)
		actual, err := application.readSalonMaterialStock(nil, draft.Machine, chelleID, draft.ShomChelle)
		if err != nil {
			t.Fatal(err)
		}
		if actual.warpBalance != 100 || actual.weftBalance() != 60 {
			t.Fatalf("handler mixed stock warp=%.3f weft=%.3f want 100/60", actual.warpBalance, actual.weftBalance())
		}
	})

	t.Run("pod deletion never blocks on offline reservations", func(t *testing.T) {
		application, draft, ham, chelleID := newCoachWasteFixture(t)
		if _, err := application.exec(`INSERT INTO offline_weft_reservations
			(device_id,machine,chelle_id,shom_chelle,hambaft,locked_kg,created_at,updated_at)
			VALUES ('device-waste-delete','5',?,'CH-JOJO-WASTE',?,50,'2026-12-25T20:00:00Z','2026-12-25T20:00:00Z')`,
			chelleID, ham); err != nil {
			t.Fatal(err)
		}
		rowID := insertCoachWasteRow(t, application, draft.Machine, draft.ShomChelle, chelleID, "pod", 20)
		before := wasteCoachRowCounts(t, application)
		beforeRow := coachWasteRowSnapshot(t, application, rowID)

		deletion := draft
		deletion.ID, deletion.Delete = rowID, true
		evaluation := evaluateCoachWaste(t, application, deletion)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 ||
			evaluation.Operation != "production_waste.delete" {
			t.Fatalf("pod delete with reservation status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		for _, want := range []string{
			"weft_before=40.000", "weft_after=60.000", "locked=50.000", "available=10.000",
			"offline_blocked_after=false", "stock_guard=none", "offline_guard=none", "reservation_guard=none",
		} {
			if !strings.Contains(evaluation.Steps[2].Evidence, want) {
				t.Fatalf("pod delete reservation evidence should contain %q: %q", want, evaluation.Steps[2].Evidence)
			}
		}
		if hasCoachRule(evaluation, "D-004") {
			t.Fatalf("pod delete should not run the create/update offline reservation guard: %+v", evaluation.Findings)
		}

		// Even a reservation larger than the restored balance is informational:
		// productionWasteByID has no offline guard on DELETE and still deletes.
		if _, err := application.exec(`UPDATE offline_weft_reservations SET locked_kg=70 WHERE device_id='device-waste-delete'`); err != nil {
			t.Fatal(err)
		}
		evaluation = evaluateCoachWaste(t, application, deletion)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("pod delete above reservation status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		for _, want := range []string{
			"weft_before=40.000", "weft_after=60.000", "locked=70.000", "available=0.000",
			"offline_blocked_after=true", "offline_guard=none",
		} {
			if !strings.Contains(evaluation.Steps[2].Evidence, want) {
				t.Fatalf("blocked-looking pod delete evidence should contain %q: %q", want, evaluation.Steps[2].Evidence)
			}
		}
		if hasCoachRule(evaluation, "D-004") {
			t.Fatalf("pod delete above reservation must not invent a handler guard: %+v", evaluation.Findings)
		}
		requireWasteRowsUnchanged(t, application, before)
		if afterRow := coachWasteRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("pod delete preflight changed the row: before=%q after=%q", beforeRow, afterRow)
		}
		var locked float64
		if err := application.queryRow(`SELECT locked_kg FROM offline_weft_reservations WHERE device_id='device-waste-delete'`).Scan(&locked); err != nil {
			t.Fatal(err)
		}
		if locked != 70 {
			t.Fatalf("pod delete preflight changed the reservation: locked=%.3f want 70", locked)
		}
	})

	t.Run("legacy shom-only row uses the handler chelle fallback", func(t *testing.T) {
		application, draft, _, chelleID := newCoachWasteFixture(t)
		rowID := insertCoachWasteRow(t, application, draft.Machine, draft.ShomChelle, 0, "tar", 10)
		before := wasteCoachRowCounts(t, application)
		beforeRow := coachWasteRowSnapshot(t, application, rowID)

		deletion := draft
		deletion.ID, deletion.Delete = rowID, true
		evaluation := evaluateCoachWaste(t, application, deletion)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("legacy waste delete status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, "old_chelle_id=0") {
			t.Fatalf("legacy delete target evidence=%q", evidence)
		}
		if evidence := evaluation.Steps[1].Evidence; !strings.Contains(evidence, fmt.Sprintf("rebuild_chelle_id=%d", chelleID)) ||
			!strings.Contains(evidence, "remaining_weight=160.000") {
			t.Fatalf("legacy delete consumption evidence=%q", evidence)
		}
		if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "old_counted=true") ||
			!strings.Contains(evidence, "warp_before=90.000") || !strings.Contains(evidence, "warp_after=100.000") {
			t.Fatalf("legacy delete stock evidence=%q", evidence)
		}
		requireWasteRowsUnchanged(t, application, before)
		if afterRow := coachWasteRowSnapshot(t, application, rowID); afterRow != beforeRow {
			t.Fatalf("legacy waste delete preflight changed the row: before=%q after=%q", beforeRow, afterRow)
		}
	})
}

func TestSupervisorWasteDeleteGuidesMissingTarget(t *testing.T) {
	application, draft, _, chelleID := newCoachWasteFixture(t)
	rowID := insertCoachWasteRow(t, application, draft.Machine, draft.ShomChelle, chelleID, "tar", 10)
	before := wasteCoachRowCounts(t, application)
	beforeRow := coachWasteRowSnapshot(t, application, rowID)

	for _, tc := range []struct {
		name   string
		draft  supervisorWasteDraft
		wantID float64
	}{
		{name: "no target id", draft: supervisorWasteDraft{Delete: true}},
		{name: "missing id", draft: supervisorWasteDraft{ID: 4242, Delete: true}, wantID: 4242},
		{name: "missing editing_id", draft: supervisorWasteDraft{EditingID: 4243, Delete: true}, wantID: 4243},
		{name: "both missing ids", draft: supervisorWasteDraft{ID: 4244, EditingID: 4244, Delete: true}, wantID: 4244},
		{name: "missing id wins over valid editing_id", draft: supervisorWasteDraft{ID: 4245, EditingID: rowID, Delete: true}, wantID: 4245},
		{name: "complete form fields do not hide a missing target", draft: supervisorWasteDraft{
			ID: 4246, Delete: true, Machine: draft.Machine, ChelleID: chelleID, ShomChelle: draft.ShomChelle,
			WasteType: draft.WasteType, Weight: draft.Weight, Reason: draft.Reason,
		}, wantID: 4246},
	} {
		evaluation := evaluateCoachWaste(t, application, tc.draft)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || len(evaluation.Findings) != 1 ||
			evaluation.Operation != "production_waste.delete" {
			t.Fatalf("%s should be a single delete GUIDE: %+v", tc.name, evaluation)
		}
		finding, ok := coachFindingByRule(evaluation, "E-002")
		if !ok || finding.Decision != "GUIDE" || finding.ReasonCode != "NOT_FOUND" {
			t.Fatalf("%s should be GUIDE E-002 NOT_FOUND: %+v", tc.name, evaluation.Findings)
		}
		if tc.wantID > 0 {
			for _, key := range []string{"id", "edit_id", "delete_id"} {
				if finding.Numbers[key] != tc.wantID {
					t.Fatalf("%s: missing target numbers[%s]=%v want %v: %+v", tc.name, key, finding.Numbers[key], tc.wantID, finding.Numbers)
				}
			}
			if !strings.Contains(finding.Message, fmt.Sprintf("%.0f", tc.wantID)) || !strings.Contains(finding.Message, "پیدا نشد") {
				t.Fatalf("%s: missing target message=%q", tc.name, finding.Message)
			}
		}
		if finding.NextAction == nil || finding.NextAction.Tab != "consumption" || finding.NextAction.Field != "id" {
			t.Fatalf("%s should point back to the waste id: %+v", tc.name, finding.NextAction)
		}
		if states := coachWasteStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("%s: missing delete target step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		for _, rule := range []string{"E-011", "D-004", "G-002"} {
			if hasCoachRule(evaluation, rule) {
				t.Fatalf("%s should not run create/update guidance (%s): %+v", tc.name, rule, evaluation.Findings)
			}
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("%s: missing delete evaluation is not JSON-safe: %v", tc.name, err)
		}
	}
	requireWasteRowsUnchanged(t, application, before)
	if afterRow := coachWasteRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("missing waste delete target changed an existing row: before=%q after=%q", beforeRow, afterRow)
	}
}

func TestSupervisorWasteDeleteReportsUnknownWhenFactsUnavailable(t *testing.T) {
	for _, tc := range []struct {
		name       string
		damage     func(*testing.T, *app)
		wantStates string
	}{
		{
			name: "closed database",
			damage: func(t *testing.T, application *app) {
				if err := application.db.Close(); err != nil {
					t.Fatal(err)
				}
			},
			wantStates: "current,remaining,remaining,remaining",
		},
		{
			name: "target table missing",
			damage: func(t *testing.T, application *app) {
				if _, err := application.exec(`DROP TABLE production_waste`); err != nil {
					t.Fatal(err)
				}
			},
			wantStates: "current,remaining,remaining,remaining",
		},
		{
			name: "consumption snapshot table missing",
			damage: func(t *testing.T, application *app) {
				if _, err := application.exec(`DROP TABLE machine_consumption`); err != nil {
					t.Fatal(err)
				}
			},
			wantStates: "done,current,remaining,remaining",
		},
		{
			name: "offline reservation table missing",
			damage: func(t *testing.T, application *app) {
				if _, err := application.exec(`DROP TABLE offline_weft_reservations`); err != nil {
					t.Fatal(err)
				}
			},
			wantStates: "done,done,current,remaining",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			application, draft, _, chelleID := newCoachWasteFixture(t)
			rowID := insertCoachWasteRow(t, application, draft.Machine, draft.ShomChelle, chelleID, "tar", 10)
			tc.damage(t, application)
			deletion := draft
			deletion.ID, deletion.Delete = rowID, true
			evaluation := evaluateCoachWaste(t, application, deletion)
			if !evaluation.Success || evaluation.GlobalStatus != "UNKNOWN" ||
				evaluation.Operation != "production_waste.delete" {
				t.Fatalf("unreadable waste delete should be UNKNOWN delete guidance: %s op=%s findings=%+v",
					evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
			}
			finding, ok := coachFindingByRule(evaluation, "G-002")
			if !ok || finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
				t.Fatalf("delete read failure should be UNKNOWN G-002: %+v", evaluation.Findings)
			}
			if states := coachWasteStepStates(evaluation); states != tc.wantStates {
				t.Fatalf("delete read failure step states=%s want %s: %+v", states, tc.wantStates, evaluation.Steps)
			}
			if hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "E-011") || hasCoachRule(evaluation, "D-004") {
				t.Fatalf("delete read failure should not masquerade as a record or form guide: %+v", evaluation.Findings)
			}
			if _, err := json.Marshal(evaluation); err != nil {
				t.Fatalf("unknown delete evaluation is not JSON-safe: %v", err)
			}
		})
	}
}

func TestSupervisorWasteDeleteFlagLeavesCreateAndUpdateUnchanged(t *testing.T) {
	application, draft, _, chelleID := newCoachWasteFixture(t)

	created := evaluateCoachWaste(t, application, draft)
	if !created.Success || created.GlobalStatus != "ALLOW" || created.Operation != "production_waste.create" ||
		len(created.Findings) != 0 || coachWasteStepStates(created) != "done,done,done,current" {
		t.Fatalf("create without delete flag status=%s op=%s findings=%+v", created.GlobalStatus, created.Operation, created.Findings)
	}
	if strings.Contains(created.Steps[0].Evidence, "delete=true") ||
		strings.Contains(created.Steps[3].Evidence, "coach_deleted=false") {
		t.Fatalf("create must not receive delete evidence: %+v", created.Steps)
	}

	rowID := insertCoachWasteRow(t, application, draft.Machine, draft.ShomChelle, chelleID, "tar", 10)
	edit := draft
	edit.ID, edit.Weight = rowID, 6
	updated := evaluateCoachWaste(t, application, edit)
	if !updated.Success || updated.GlobalStatus != "ALLOW" || updated.Operation != "production_waste.update" ||
		len(updated.Findings) != 0 || coachWasteStepStates(updated) != "done,done,done,current" {
		t.Fatalf("update without delete flag status=%s op=%s findings=%+v", updated.GlobalStatus, updated.Operation, updated.Findings)
	}
	if strings.Contains(updated.Steps[0].Evidence, "delete=true") {
		t.Fatalf("update must keep its edit evidence, not delete evidence: %+v", updated.Steps[0])
	}
	if !strings.Contains(updated.Steps[0].Evidence, "edit_id="+fmt.Sprintf("%d", rowID)) ||
		!strings.Contains(updated.Steps[0].Evidence, "exists=true") {
		t.Fatalf("update target evidence=%q", updated.Steps[0].Evidence)
	}

	deletion := draft
	deletion.ID, deletion.Delete = rowID, true
	deleted := evaluateCoachWaste(t, application, deletion)
	if !deleted.Success || deleted.GlobalStatus != "ALLOW" || deleted.Operation != "production_waste.delete" ||
		len(deleted.Findings) != 0 || coachWasteStepStates(deleted) != "done,done,done,current" {
		t.Fatalf("delete flag status=%s op=%s findings=%+v", deleted.GlobalStatus, deleted.Operation, deleted.Findings)
	}
}
