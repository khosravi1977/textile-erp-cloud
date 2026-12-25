package main

import (
	"math"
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

func TestSupervisorWasteEditIsExplicitlyUnknown(t *testing.T) {
	application, draft, _, _ := newCoachWasteFixture(t)
	before := wasteCoachRowCounts(t, application)
	for _, set := range []func(*supervisorWasteDraft){
		func(d *supervisorWasteDraft) { d.ID = 12 },
		func(d *supervisorWasteDraft) { d.EditingID = 13 },
	} {
		editingDraft := draft
		set(&editingDraft)
		evaluation := evaluateCoachWaste(t, application, editingDraft)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("edit draft status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding, ok := coachFindingByRule(evaluation, "PILOT-EDIT-001")
		if !ok || finding.Decision != "UNKNOWN" || finding.ReasonCode != "EDIT_NOT_SUPPORTED" {
			t.Fatalf("edit guidance = %+v", evaluation.Findings)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" {
				t.Fatalf("edit draft marked a step done: %+v", evaluation.Steps)
			}
		}
		if evaluation.Steps[0].State != "current" {
			t.Fatalf("edit draft steps = %+v", evaluation.Steps)
		}
	}
	requireWasteRowsUnchanged(t, application, before)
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
