package main

import (
	"math"
	"strings"
	"testing"

	"textile-operational-cycle/internal/supervisorgraph"
)

func supervisorFormulaTestGraph(t *testing.T) *supervisorgraph.Graph {
	t.Helper()
	graph, err := supervisorgraph.Load()
	if err != nil {
		t.Fatal(err)
	}
	return graph
}

func supervisorFormulaTestDraft() supervisorFormulaDraft {
	return supervisorFormulaDraft{
		Machine: "5", TarPercent: 60, PodPercent: 40, ApplyExisting: "none",
	}
}

func supervisorFormulaTestSnapshot(t *testing.T, application *app) map[string]int {
	t.Helper()
	tables := []string{
		"machine_formul", "machine_formul_archive", "chelle_formul", "salon",
		"machine_consumption", "offline_weft_reservations", "nakh_salon",
	}
	counts := make(map[string]int, len(tables))
	for _, table := range tables {
		counts[table] = rowCount(t, application, table)
	}
	return counts
}

func requireSupervisorFormulaUnchanged(t *testing.T, application *app, before map[string]int) {
	t.Helper()
	for table, count := range before {
		if got := rowCount(t, application, table); got != count {
			t.Fatalf("%s rows changed: before=%d after=%d", table, count, got)
		}
	}
}

// seedSupervisorFormulaHistory creates a machine default of 50/50, two beams
// and two rolls still on that default, a newer 60/40 beam and roll, and rows on
// another machine. Reservations exist on both machines.
func seedSupervisorFormulaHistory(t *testing.T, application *app) {
	t.Helper()
	if _, err := application.exec(`INSERT INTO machine_formul (machine,tar_percent,pod_percent,tozih_formul)
		VALUES ('5',50,50,'قبلی')`); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO chelle_formul
		(chelle_id,machine,shom_chelle,kala_name,ham_chelle,ham_pod,tar_percent,pod_percent)
		VALUES
		(301,'5','CH-A','K','W','P',50,50),
		(302,'5','CH-B','K','W','P',50,50),
		(303,'5','CH-C','K','W','P',60,40),
		(304,'6','CH-D','K','W','P',50,50)`); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO salon
		(id_salon,w_salon,machin_salon,tar_percent_salon,pod_percent_salon,chelle_id_salon,shom_chelle_salon,ham_pod_salon)
		VALUES
		(1,100,'5',50,50,301,'CH-A','P'),
		(2,90,'5',50,50,302,'CH-B','P'),
		(3,80,'5',60,40,303,'CH-C','P'),
		(4,70,'6',50,50,304,'CH-D','P')`); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO offline_weft_reservations
		(device_id,machine,chelle_id,shom_chelle,hambaft,locked_kg,created_at,updated_at)
		VALUES
		('dev-a','5',301,'CH-A','P',10,'2026-12-25T20:00:00Z','2026-12-25T20:00:00Z'),
		('dev-b','5',302,'CH-B','P',3,'2026-12-25T20:00:00Z','2026-12-25T20:00:00Z'),
		('dev-c','6',304,'CH-D','P',7,'2026-12-25T20:00:00Z','2026-12-25T20:00:00Z')`); err != nil {
		t.Fatal(err)
	}
}

func TestSupervisorFormulaReadyDraftAllowsWithoutWriting(t *testing.T) {
	application := newBeamFormulaTestApp(t)
	if _, err := application.exec(`INSERT INTO machine_formul (machine,tar_percent,pod_percent,tozih_formul)
		VALUES ('5',50,50,'قبلی')`); err != nil {
		t.Fatal(err)
	}
	graph := supervisorFormulaTestGraph(t)
	before := supervisorFormulaTestSnapshot(t, application)

	draft := supervisorFormulaDraft{
		Machine: " 5 ", TarPercent: 60, PodPercent: 40, Tozih: "فرمول جدید", ApplyExisting: "none",
	}
	evaluation := application.evaluateSupervisorFormula(graph, draft)

	if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("ready draft should be ALLOW without findings: %+v", evaluation)
	}
	if evaluation.Surface != "formulas" || evaluation.EvaluatorID != "evaluator:coach-formula" ||
		evaluation.WorkflowID != "W-E03" || evaluation.Operation != "production_formula.save" ||
		evaluation.RuleSetVersion != "jojo-coach-0.1.0" || evaluation.Mode != "coach-readonly" ||
		evaluation.GraphVersion != graph.GraphVersion {
		t.Fatalf("formula coach metadata is not graph-grounded: %+v", evaluation)
	}
	if len(evaluation.Steps) != 4 {
		t.Fatalf("expected four graph-defined steps, got %+v", evaluation.Steps)
	}
	wantKeys := []string{"draft_fields", "percent_total", "scope", "ready"}
	for i, key := range wantKeys {
		if evaluation.Steps[i].Key != key {
			t.Fatalf("step %d key=%q want %q: %+v", i, evaluation.Steps[i].Key, key, evaluation.Steps)
		}
	}
	for i := 0; i < 3; i++ {
		if evaluation.Steps[i].State != "done" {
			t.Fatalf("step %s should be done: %+v", evaluation.Steps[i].Key, evaluation.Steps[i])
		}
	}
	if evaluation.Steps[3].State != "current" {
		t.Fatalf("ready step should be current: %+v", evaluation.Steps[3])
	}

	requireSupervisorFormulaUnchanged(t, application, before)
	var machine, tozih string
	var tar, pod float64
	if err := application.queryRow(`SELECT machine,tar_percent,pod_percent,tozih_formul
		FROM machine_formul WHERE machine='5'`).Scan(&machine, &tar, &pod, &tozih); err != nil {
		t.Fatal(err)
	}
	if machine != "5" || tar != 50 || pod != 50 || tozih != "قبلی" {
		t.Fatalf("ready evaluator changed the saved default: machine=%q tar=%v pod=%v tozih=%q", machine, tar, pod, tozih)
	}
}

func TestSupervisorFormulaGuidesMachinePercentagesAndScope(t *testing.T) {
	application := newBeamFormulaTestApp(t)
	graph := supervisorFormulaTestGraph(t)

	missingMachine := supervisorFormulaDraft{TarPercent: 50, PodPercent: 50, ApplyExisting: "none"}
	evaluation := application.evaluateSupervisorFormula(graph, missingMachine)
	if evaluation.GlobalStatus != "GUIDE" || !hasCoachRule(evaluation, "E-002") {
		t.Fatalf("missing machine should be GUIDE E-002: %+v", evaluation)
	}
	if evaluation.Steps[0].State != "current" {
		t.Fatalf("missing machine should leave draft_fields current: %+v", evaluation.Steps)
	}

	invalidMachine := supervisorFormulaTestDraft()
	invalidMachine.Machine = "0"
	evaluation = application.evaluateSupervisorFormula(graph, invalidMachine)
	if finding, ok := coachFindingByRule(evaluation, "E-002"); !ok || finding.ReasonCode != "INVALID_MACHINE" {
		t.Fatalf("invalid machine should be GUIDE E-002 INVALID_MACHINE: %+v", evaluation)
	}

	invalidSum := supervisorFormulaTestDraft()
	invalidSum.PodPercent = 50
	evaluation = application.evaluateSupervisorFormula(graph, invalidSum)
	finding, ok := coachFindingByRule(evaluation, "E-003")
	if evaluation.GlobalStatus != "GUIDE" || !ok || finding.Decision != "GUIDE" || finding.ReasonCode != "FORMULA_INVALID" {
		t.Fatalf("invalid sum should be GUIDE E-003: %+v", evaluation)
	}
	if evaluation.Steps[0].State != "done" || evaluation.Steps[1].State != "current" ||
		evaluation.Steps[2].State != "remaining" || evaluation.Steps[3].State != "remaining" {
		t.Fatalf("invalid sum should stop at percent_total: %+v", evaluation.Steps)
	}

	for name, percentages := range map[string][2]float64{
		"zero sum":  {0, 99},
		"negative":  {-10, 110},
		"nan":       {math.NaN(), 40},
		"infinite":  {math.Inf(1), 40},
		"under-sum": {33.33, 66.66},
	} {
		invalid := supervisorFormulaDraft{Machine: "5", TarPercent: percentages[0], PodPercent: percentages[1], ApplyExisting: "none"}
		evaluation = application.evaluateSupervisorFormula(graph, invalid)
		if evaluation.GlobalStatus != "GUIDE" || !hasCoachRule(evaluation, "E-003") {
			t.Fatalf("%s percentages should be GUIDE E-003: %+v", name, evaluation)
		}
	}

	// formulas() only requires non-negative finite percentages summing to 100,
	// so a zero share (with the other side at 100) must be ALLOW. This is the
	// handler's actual rule and differs from the >0 rule for salon rolls.
	for name, percentages := range map[string][2]float64{
		"zero pod": {100, 0},
		"zero tar": {0, 100},
	} {
		zeroShare := supervisorFormulaDraft{Machine: "5", TarPercent: percentages[0], PodPercent: percentages[1], ApplyExisting: "none"}
		evaluation = application.evaluateSupervisorFormula(graph, zeroShare)
		if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("%s percentages should be ALLOW like formulas(): %+v", name, evaluation)
		}
		if states := []string{evaluation.Steps[0].State, evaluation.Steps[1].State, evaluation.Steps[2].State, evaluation.Steps[3].State}; strings.Join(states, ",") != "done,done,done,current" {
			t.Fatalf("%s percentages should finish the percentage steps: %+v", name, evaluation.Steps)
		}
	}

	for _, rawScope := range []string{"everyone", "all_machines", "chelle:", "chelle:   ", "previous"} {
		invalidScope := supervisorFormulaTestDraft()
		invalidScope.ApplyExisting = rawScope
		evaluation = application.evaluateSupervisorFormula(graph, invalidScope)
		finding, ok := coachFindingByRule(evaluation, "E-008")
		if evaluation.GlobalStatus != "GUIDE" || !ok || finding.Decision != "GUIDE" || finding.ReasonCode != "INVALID_APPLY_SCOPE" {
			t.Fatalf("scope %q should be GUIDE E-008 INVALID_APPLY_SCOPE: %+v", rawScope, evaluation)
		}
		if evaluation.Steps[0].State != "done" || evaluation.Steps[1].State != "done" ||
			evaluation.Steps[2].State != "current" || evaluation.Steps[3].State != "remaining" {
			t.Fatalf("invalid scope %q should stop at scope: %+v", rawScope, evaluation.Steps)
		}
	}

	textMachine := supervisorFormulaTestDraft()
	textMachine.Machine = "M-1"
	evaluation = application.evaluateSupervisorFormula(graph, textMachine)
	if evaluation.GlobalStatus != "ALLOW" {
		t.Fatalf("a textual machine identifier should be accepted: %+v", evaluation)
	}
}

func TestSupervisorFormulaApplyExistingWarnsAndProbesReadOnly(t *testing.T) {
	application := newBeamFormulaTestApp(t)
	seedSupervisorFormulaHistory(t, application)
	graph := supervisorFormulaTestGraph(t)
	before := supervisorFormulaTestSnapshot(t, application)

	requireWarning := func(evaluation supervisorEvaluation, wantBeams, wantRolls, wantReservations float64) {
		t.Helper()
		if evaluation.GlobalStatus != "WARN" {
			t.Fatalf("apply scope should be WARN: %+v", evaluation)
		}
		finding, ok := coachFindingByRule(evaluation, "E-008")
		if !ok || finding.Decision != "WARN" {
			t.Fatalf("apply scope should carry WARN E-008: %+v", evaluation.Findings)
		}
		if !strings.Contains(finding.Message, "رزرو") || !strings.Contains(finding.Message, "بازمحاسبه") {
			t.Fatalf("E-008 should explain recomputation and offline reservation risk: %q", finding.Message)
		}
		if finding.Numbers["beams"] != wantBeams || finding.Numbers["rolls"] != wantRolls ||
			finding.Numbers["offline_reservations"] != wantReservations {
			t.Fatalf("unexpected probe counts: %+v (want beams=%v rolls=%v reservations=%v)",
				finding.Numbers, wantBeams, wantRolls, wantReservations)
		}
		if evaluation.Steps[2].State != "done" || evaluation.Steps[3].State != "current" {
			t.Fatalf("scope should be done and ready current after a warning: %+v", evaluation.Steps)
		}
	}

	matching := supervisorFormulaTestDraft()
	matching.ApplyExisting = "matching"
	evaluation := application.evaluateSupervisorFormula(graph, matching)
	requireWarning(evaluation, 2, 2, 2)
	finding, _ := coachFindingByRule(evaluation, "E-008")
	if finding.Numbers["offline_locked_kg"] != 13 {
		t.Fatalf("probe should sum only this machine's offline locks: %+v", finding.Numbers)
	}

	all := supervisorFormulaTestDraft()
	all.ApplyExisting = "all"
	requireWarning(application.evaluateSupervisorFormula(graph, all), 3, 3, 2)

	perChelle := supervisorFormulaTestDraft()
	perChelle.ApplyExisting = "chelle:CH-A"
	requireWarning(application.evaluateSupervisorFormula(graph, perChelle), 1, 1, 2)

	// A fresh scope probe can never have changed anything: the rows, their
	// values, and the historical snapshots must all be intact.
	requireSupervisorFormulaUnchanged(t, application, before)
	var machineTar, machinePod, rollTar, rollPod, beamTar, beamPod, locked float64
	if err := application.queryRow(`SELECT tar_percent,pod_percent FROM machine_formul WHERE machine='5'`).Scan(&machineTar, &machinePod); err != nil {
		t.Fatal(err)
	}
	if err := application.queryRow(`SELECT tar_percent_salon,pod_percent_salon FROM salon WHERE id_salon=1`).Scan(&rollTar, &rollPod); err != nil {
		t.Fatal(err)
	}
	if err := application.queryRow(`SELECT tar_percent,pod_percent FROM chelle_formul WHERE chelle_id=301`).Scan(&beamTar, &beamPod); err != nil {
		t.Fatal(err)
	}
	if err := application.queryRow(`SELECT locked_kg FROM offline_weft_reservations WHERE device_id='dev-a'`).Scan(&locked); err != nil {
		t.Fatal(err)
	}
	if machineTar != 50 || machinePod != 50 || rollTar != 50 || rollPod != 50 ||
		beamTar != 50 || beamPod != 50 || locked != 10 {
		t.Fatalf("read-only probe altered a value: default=%v/%v roll=%v/%v beam=%v/%v locked=%v",
			machineTar, machinePod, rollTar, rollPod, beamTar, beamPod, locked)
	}

	// The default "none" path stays ALLOW and must not produce E-008.
	none := supervisorFormulaTestDraft()
	evaluation = application.evaluateSupervisorFormula(graph, none)
	if evaluation.GlobalStatus != "ALLOW" || hasCoachRule(evaluation, "E-008") {
		t.Fatalf("scope none should remain ALLOW: %+v", evaluation)
	}
}

func TestSupervisorFormulaEditingDraftIsGuidanceNotPilotEditUnknown(t *testing.T) {
	application := newBeamFormulaTestApp(t)
	seedSupervisorFormulaHistory(t, application)
	graph := supervisorFormulaTestGraph(t)
	var formulaID int64
	if err := application.queryRow(`SELECT id_formul FROM machine_formul WHERE machine='5'`).Scan(&formulaID); err != nil {
		t.Fatal(err)
	}
	before := supervisorFormulaTestSnapshot(t, application)

	byID := supervisorFormulaTestDraft()
	byID.ID = formulaID
	byID.TarPercent, byID.PodPercent = 55, 45
	evaluation := application.evaluateSupervisorFormula(graph, byID)
	if evaluation.GlobalStatus != "ALLOW" || hasCoachRule(evaluation, "PILOT-EDIT-001") {
		t.Fatalf("a safe edit of the machine default should be allowed, not treated as unsupported: %+v", evaluation)
	}

	byEditingID := byID
	byEditingID.ID = 0
	byEditingID.EditingID = formulaID
	evaluation = application.evaluateSupervisorFormula(graph, byEditingID)
	if evaluation.GlobalStatus != "ALLOW" || hasCoachRule(evaluation, "PILOT-EDIT-001") {
		t.Fatalf("editing_id should also be guided safely: %+v", evaluation)
	}

	badSum := byID
	badSum.TarPercent, badSum.PodPercent = 55, 55
	evaluation = application.evaluateSupervisorFormula(graph, badSum)
	if evaluation.GlobalStatus != "GUIDE" || !hasCoachRule(evaluation, "E-003") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
		t.Fatalf("an edit draft should still get percentage guidance: %+v", evaluation)
	}

	editWithScope := byEditingID
	editWithScope.ApplyExisting = "matching"
	evaluation = application.evaluateSupervisorFormula(graph, editWithScope)
	finding, ok := coachFindingByRule(evaluation, "E-008")
	if evaluation.GlobalStatus != "WARN" || !ok || finding.Decision != "WARN" || hasCoachRule(evaluation, "PILOT-EDIT-001") {
		t.Fatalf("an edit draft with apply scope should be WARN E-008: %+v", evaluation)
	}
	if finding.Numbers["beams"] != 2 || finding.Numbers["rolls"] != 2 {
		t.Fatalf("edit probe should use the previous 50/50 defaults of the edited row: %+v", finding.Numbers)
	}
	requireSupervisorFormulaUnchanged(t, application, before)
}

func TestSupervisorFormulaReadErrorsBecomeUnknownG002(t *testing.T) {
	application := newBeamFormulaTestApp(t)
	graph := supervisorFormulaTestGraph(t)
	draft := supervisorFormulaTestDraft()
	draft.ApplyExisting = "all"
	if err := application.db.Close(); err != nil {
		t.Fatal(err)
	}
	evaluation := application.evaluateSupervisorFormula(graph, draft)
	if evaluation.GlobalStatus != "UNKNOWN" {
		t.Fatalf("unreadable apply probe should be UNKNOWN: %+v", evaluation)
	}
	finding, ok := coachFindingByRule(evaluation, "G-002")
	if !ok || finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
		t.Fatalf("read failure should be UNKNOWN G-002: %+v", evaluation.Findings)
	}
	if evaluation.Steps[2].State != "current" || evaluation.Steps[3].State != "remaining" {
		t.Fatalf("an unreadable scope must stay open, not done: %+v", evaluation.Steps)
	}
}

func requireSupervisorFormulaDeleteEvaluation(t *testing.T, evaluation supervisorEvaluation, graph *supervisorgraph.Graph) {
	t.Helper()
	if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("a valid delete preflight should be ALLOW without findings: %+v", evaluation)
	}
	if evaluation.Surface != "formulas" || evaluation.EvaluatorID != "evaluator:coach-formula" ||
		evaluation.WorkflowID != "W-E03" || evaluation.Operation != "production_formula.delete" ||
		evaluation.RuleSetVersion != "jojo-coach-0.1.0" || evaluation.Mode != "coach-readonly" ||
		evaluation.GraphVersion != graph.GraphVersion {
		t.Fatalf("formula delete metadata is not graph-grounded: %+v", evaluation)
	}
	if len(evaluation.Steps) != 4 {
		t.Fatalf("expected four graph-defined steps, got %+v", evaluation.Steps)
	}
	wantKeys := []string{"draft_fields", "percent_total", "scope", "ready"}
	for i, key := range wantKeys {
		if evaluation.Steps[i].Key != key {
			t.Fatalf("step %d key=%q want %q: %+v", i, evaluation.Steps[i].Key, key, evaluation.Steps)
		}
	}
	for i := 0; i < 3; i++ {
		if evaluation.Steps[i].State != "done" {
			t.Fatalf("step %s should be done: %+v", evaluation.Steps[i].Key, evaluation.Steps[i])
		}
	}
	if evaluation.Steps[3].State != "current" {
		t.Fatalf("ready step should be current: %+v", evaluation.Steps[3])
	}
	for _, want := range []string{"machine_formul", "machine_consumption", "formulaByID", "رزرو", "۵۰/۵۰"} {
		if !strings.Contains(evaluation.Summary, want) {
			t.Fatalf("delete ALLOW summary should explain %q: %q", want, evaluation.Summary)
		}
	}
}

func TestSupervisorFormulaDeleteAllowsWithoutWriting(t *testing.T) {
	application := newBeamFormulaTestApp(t)
	seedSupervisorFormulaHistory(t, application)
	graph := supervisorFormulaTestGraph(t)
	var formulaID int64
	if err := application.queryRow(`SELECT id_formul FROM machine_formul WHERE machine='5'`).Scan(&formulaID); err != nil {
		t.Fatal(err)
	}
	before := supervisorFormulaTestSnapshot(t, application)

	// Only the delete target matters. Create/update fields, including invalid
	// percentages and an unknown apply scope, must not guide or block a delete.
	byID := application.evaluateSupervisorFormula(graph, supervisorFormulaDraft{
		ID: formulaID, Delete: true, Machine: " ", TarPercent: -1, PodPercent: 0, ApplyExisting: "everyone",
	})
	requireSupervisorFormulaDeleteEvaluation(t, byID, graph)

	// id is preferred over a different editing_id, and editing_id is the
	// fallback only when id is absent.
	preferredID := application.evaluateSupervisorFormula(graph, supervisorFormulaDraft{
		ID: formulaID, EditingID: formulaID + 987654, Delete: true,
	})
	requireSupervisorFormulaDeleteEvaluation(t, preferredID, graph)
	byEditingID := application.evaluateSupervisorFormula(graph, supervisorFormulaDraft{EditingID: formulaID, Delete: true})
	requireSupervisorFormulaDeleteEvaluation(t, byEditingID, graph)

	// The handler deletes only the default row and rebuilds machine_consumption.
	// It leaves the usages and offline weft reservations on this machine alone.
	if evidence := byID.Steps[2].Evidence; !strings.Contains(evidence, "beams=3") ||
		!strings.Contains(evidence, "rolls=3") || !strings.Contains(evidence, "offline_reservations=2") ||
		!strings.Contains(evidence, "offline_locked_kg=13.000") || !strings.Contains(evidence, "rebuilds_salon_chelles=3") ||
		!strings.Contains(evidence, "handler_dependency_guard=none") || !strings.Contains(evidence, "handler_lock_guard=none") ||
		!strings.Contains(evidence, "handler_offline_guard=none") {
		t.Fatalf("delete evidence should describe handler effects and absent guards: %q", evidence)
	}

	requireSupervisorFormulaUnchanged(t, application, before)
	var machine, tozih string
	var tar, pod float64
	if err := application.queryRow(`SELECT machine,tar_percent,pod_percent,tozih_formul
		FROM machine_formul WHERE id_formul=?`, formulaID).Scan(&machine, &tar, &pod, &tozih); err != nil {
		t.Fatal(err)
	}
	if machine != "5" || tar != 50 || pod != 50 || tozih != "قبلی" {
		t.Fatalf("delete preflight changed the target default: machine=%q tar=%v pod=%v tozih=%q", machine, tar, pod, tozih)
	}
	var beamTar, beamPod, rollTar, rollPod, locked float64
	if err := application.queryRow(`SELECT tar_percent,pod_percent FROM chelle_formul WHERE chelle_id=301`).Scan(&beamTar, &beamPod); err != nil {
		t.Fatal(err)
	}
	if err := application.queryRow(`SELECT tar_percent_salon,pod_percent_salon FROM salon WHERE id_salon=1`).Scan(&rollTar, &rollPod); err != nil {
		t.Fatal(err)
	}
	if err := application.queryRow(`SELECT locked_kg FROM offline_weft_reservations WHERE device_id='dev-a'`).Scan(&locked); err != nil {
		t.Fatal(err)
	}
	if beamTar != 50 || beamPod != 50 || rollTar != 50 || rollPod != 50 || locked != 10 {
		t.Fatalf("delete preflight altered a usage or reservation: beam=%v/%v roll=%v/%v locked=%v",
			beamTar, beamPod, rollTar, rollPod, locked)
	}
}

func TestSupervisorFormulaDeleteDoesNotBlockOnUsagesOrOfflineReservations(t *testing.T) {
	application := newBeamFormulaTestApp(t)
	seedSupervisorFormulaHistory(t, application)
	graph := supervisorFormulaTestGraph(t)
	var formulaID int64
	if err := application.queryRow(`SELECT id_formul FROM machine_formul WHERE machine='5'`).Scan(&formulaID); err != nil {
		t.Fatal(err)
	}
	before := supervisorFormulaTestSnapshot(t, application)

	evaluation := application.evaluateSupervisorFormula(graph, supervisorFormulaDraft{ID: formulaID, Delete: true})
	requireSupervisorFormulaDeleteEvaluation(t, evaluation, graph)
	if hasCoachRule(evaluation, "E-008") || hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "G-002") {
		t.Fatalf("the current formula delete handler has no usage/offline guard or save-scope rule: %+v", evaluation.Findings)
	}
	if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "handler_dependency_guard=none") ||
		!strings.Contains(evidence, "handler_offline_guard=none") || !strings.Contains(evidence, "beams=3") ||
		!strings.Contains(evidence, "rolls=3") || !strings.Contains(evidence, "offline_reservations=2") {
		t.Fatalf("dependency findings should explain that usages and offline reservations do not block: %q", evidence)
	}
	if !strings.Contains(evaluation.Summary, "دست‌نخورده") {
		t.Fatalf("ALLOW summary should say usages and reservations stay unchanged: %q", evaluation.Summary)
	}
	requireSupervisorFormulaUnchanged(t, application, before)

	// Both usage tables and the offline reservation table still contain the
	// machine's rows after the read-only evaluation.
	for table, want := range map[string]int{
		"chelle_formul": 4, "salon": 4, "offline_weft_reservations": 3,
	} {
		if got := rowCount(t, application, table); got != want {
			t.Fatalf("%s rows changed: got=%d want=%d", table, got, want)
		}
	}
}

func TestSupervisorFormulaDeleteMissingTargetGuidesE002(t *testing.T) {
	application := newBeamFormulaTestApp(t)
	seedSupervisorFormulaHistory(t, application)
	graph := supervisorFormulaTestGraph(t)
	var formulaID int64
	if err := application.queryRow(`SELECT id_formul FROM machine_formul WHERE machine='5'`).Scan(&formulaID); err != nil {
		t.Fatal(err)
	}
	before := supervisorFormulaTestSnapshot(t, application)

	cases := []struct {
		name   string
		draft  supervisorFormulaDraft
		wantID float64
	}{
		{name: "no target id", draft: supervisorFormulaDraft{Delete: true}},
		{name: "missing id", draft: supervisorFormulaDraft{ID: 4242, Delete: true}, wantID: 4242},
		{name: "missing editing_id", draft: supervisorFormulaDraft{EditingID: 4243, Delete: true}, wantID: 4243},
		{name: "both missing ids", draft: supervisorFormulaDraft{ID: 4244, EditingID: 4244, Delete: true}, wantID: 4244},
		{name: "missing id wins over valid editing_id", draft: supervisorFormulaDraft{ID: 4245, EditingID: formulaID, Delete: true}, wantID: 4245},
		{name: "missing id with complete create fields", draft: supervisorFormulaDraft{
			ID: 4246, Delete: true, Machine: "5", TarPercent: 60, PodPercent: 40, ApplyExisting: "none",
		}, wantID: 4246},
	}
	for _, tc := range cases {
		evaluation := application.evaluateSupervisorFormula(graph, tc.draft)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || len(evaluation.Findings) != 1 ||
			evaluation.Operation != "production_formula.delete" {
			t.Fatalf("%s should be a single delete GUIDE: %+v", tc.name, evaluation)
		}
		finding, ok := coachFindingByRule(evaluation, "E-002")
		if !ok || finding.Decision != "GUIDE" || finding.ReasonCode != "NOT_FOUND" {
			t.Fatalf("%s should be GUIDE E-002 NOT_FOUND: %+v", tc.name, evaluation.Findings)
		}
		if tc.wantID > 0 && finding.Numbers["id"] != tc.wantID {
			t.Fatalf("%s should report the preferred target id %v: %+v", tc.name, tc.wantID, finding.Numbers)
		}
		if evaluation.Steps[0].State != "current" || evaluation.Steps[1].State != "remaining" ||
			evaluation.Steps[2].State != "remaining" || evaluation.Steps[3].State != "remaining" {
			t.Fatalf("%s should stop at the missing target: %+v", tc.name, evaluation.Steps)
		}
		if finding.NextAction == nil || finding.NextAction.Tab != "formulas" || finding.NextAction.Field != "id" {
			t.Fatalf("%s should point back to the formula id: %+v", tc.name, finding.NextAction)
		}
		if hasCoachRule(evaluation, "E-003") || hasCoachRule(evaluation, "E-008") {
			t.Fatalf("%s should not run create/update or scope guidance: %+v", tc.name, evaluation.Findings)
		}
	}
	requireSupervisorFormulaUnchanged(t, application, before)
}

func TestSupervisorFormulaDeleteReadErrorsBecomeUnknownG002(t *testing.T) {
	application := newBeamFormulaTestApp(t)
	seedSupervisorFormulaHistory(t, application)
	graph := supervisorFormulaTestGraph(t)
	var formulaID int64
	if err := application.queryRow(`SELECT id_formul FROM machine_formul WHERE machine='5'`).Scan(&formulaID); err != nil {
		t.Fatal(err)
	}
	if err := application.db.Close(); err != nil {
		t.Fatal(err)
	}

	evaluation := application.evaluateSupervisorFormula(graph, supervisorFormulaDraft{ID: formulaID, Delete: true})
	if !evaluation.Success || evaluation.GlobalStatus != "UNKNOWN" ||
		evaluation.Operation != "production_formula.delete" {
		t.Fatalf("unreadable delete target should be UNKNOWN delete guidance: %+v", evaluation)
	}
	finding, ok := coachFindingByRule(evaluation, "G-002")
	if !ok || finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
		t.Fatalf("delete read failure should be UNKNOWN G-002: %+v", evaluation.Findings)
	}
	if evaluation.Steps[0].State != "current" || evaluation.Steps[3].State != "remaining" {
		t.Fatalf("an unreadable delete target must stay open: %+v", evaluation.Steps)
	}
}

func TestSupervisorFormulaDeleteProbeErrorsBecomeUnknownG002(t *testing.T) {
	application := newBeamFormulaTestApp(t)
	seedSupervisorFormulaHistory(t, application)
	graph := supervisorFormulaTestGraph(t)
	var formulaID int64
	if err := application.queryRow(`SELECT id_formul FROM machine_formul WHERE machine='5'`).Scan(&formulaID); err != nil {
		t.Fatal(err)
	}
	// Test-only schema break so the target read succeeds but the read-only
	// usage/offline probe fails. The evaluator must not claim the delete is safe.
	if _, err := application.exec(`DROP TABLE offline_weft_reservations`); err != nil {
		t.Fatal(err)
	}

	evaluation := application.evaluateSupervisorFormula(graph, supervisorFormulaDraft{ID: formulaID, Delete: true})
	if !evaluation.Success || evaluation.GlobalStatus != "UNKNOWN" ||
		evaluation.Operation != "production_formula.delete" {
		t.Fatalf("failed delete probe should be UNKNOWN delete guidance: %+v", evaluation)
	}
	finding, ok := coachFindingByRule(evaluation, "G-002")
	if !ok || finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
		t.Fatalf("delete probe failure should be UNKNOWN G-002: %+v", evaluation.Findings)
	}
	if evaluation.Steps[0].State != "done" || evaluation.Steps[1].State != "done" ||
		evaluation.Steps[2].State != "current" || evaluation.Steps[3].State != "remaining" {
		t.Fatalf("an unreadable dependency probe must keep scope open: %+v", evaluation.Steps)
	}
}
