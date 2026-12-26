package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"textile-operational-cycle/internal/supervisorgraph"
)

func coachMiscMovementGraph(t *testing.T) *supervisorgraph.Graph {
	t.Helper()
	graph, err := supervisorgraph.Load()
	if err != nil {
		t.Fatal(err)
	}
	return graph
}

func newCoachMiscMovementFixture(t *testing.T) (*app, supervisorMiscMovementDraft) {
	t.Helper()
	application, _, _ := newSupervisorSalonTestApp(t)
	draft := supervisorMiscMovementDraft{
		Tarikh:         "1405/10/12",
		OperationType:  "khoroj",
		NameKala:       "دستگاه بسته‌بندی آزمایشی جوجو",
		ShomareKala:    "JOJO-MISC-1001",
		FromLocation:   "انبار اصلی",
		ToLocation:     "تعمیرگاه",
		Person:         "اپراتور آزمایشی جوجو",
		Status:         "در حال تعمیر",
		Tozih:          "توضیح آزمایشی گردش متفرقه",
		TarikhBazgasht: "1405/10/20",
	}
	return application, draft
}

// coachMiscMovementRowCounts covers the v_kh_moto tracking table and the
// operational tables the movement document explicitly must NOT touch (it has
// no weight/stock effect).
func coachMiscMovementRowCounts(t *testing.T, application *app) []int {
	t.Helper()
	tables := []string{"v_kh_moto", "nakh_vor", "nakh_khor", "salon", "chelle", "empty_beam_out"}
	counts := make([]int, len(tables))
	for i, table := range tables {
		counts[i] = rowCount(t, application, table)
	}
	return counts
}

func requireCoachMiscMovementRowsUnchanged(t *testing.T, application *app, before []int) {
	t.Helper()
	after := coachMiscMovementRowCounts(t, application)
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("misc-movement evaluator wrote rows: before=%v after=%v", before, after)
		}
	}
}

func coachMiscMovementStepStates(evaluation supervisorEvaluation) string {
	states := make([]string, 0, len(evaluation.Steps))
	for _, step := range evaluation.Steps {
		states = append(states, step.State)
	}
	return strings.Join(states, ",")
}

func requireCoachMiscMovementFinding(t *testing.T, graph *supervisorgraph.Graph, evaluation supervisorEvaluation, ruleID string) supervisorSalonNumber {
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

func evaluateCoachMiscMovement(t *testing.T, application *app, graph *supervisorgraph.Graph, draft supervisorMiscMovementDraft) supervisorEvaluation {
	t.Helper()
	return application.evaluateSupervisorMiscMovement(graph, draft)
}

// insertCoachMiscMovementRow seeds one existing v_kh_moto row so the edit-draft
// tests have a real target for the UPDATE branch of vKhMoto(). This is test
// fixture setup only; the evaluator itself only reads.
func insertCoachMiscMovementRow(t *testing.T, application *app) int64 {
	t.Helper()
	result, err := application.exec(`INSERT INTO v_kh_moto
		(tarikh_v_kh_moto, operation_type, name_kala, shomare_kala, from_location, to_location, person, status, tozih_v_kh_moto, tarikh_bazgasht)
		VALUES (?,?,?,?,?,?,?,?,?,?)`,
		"1405/09/01", "vorud", "کالای قبلی جوجو", "JOJO-MISC-OLD", "", "", "", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// coachMiscMovementRowSnapshot returns every column vKhMoto() writes for one
// row so the edit tests can prove the evaluator left the target untouched.
func coachMiscMovementRowSnapshot(t *testing.T, application *app, id int64) string {
	t.Helper()
	var tarikh, operationType, nameKala, shomareKala, fromLocation, toLocation, person, status, tozih, tarikhBazgasht string
	err := application.queryRow(`SELECT COALESCE(tarikh_v_kh_moto,''), COALESCE(operation_type,''), COALESCE(name_kala,''), COALESCE(shomare_kala,''),
		COALESCE(from_location,''), COALESCE(to_location,''), COALESCE(person,''), COALESCE(status,''), COALESCE(tozih_v_kh_moto,''), COALESCE(tarikh_bazgasht,'')
		FROM v_kh_moto WHERE id=?`, id).Scan(&tarikh, &operationType, &nameKala, &shomareKala, &fromLocation, &toLocation, &person, &status, &tozih, &tarikhBazgasht)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join([]string{tarikh, operationType, nameKala, shomareKala, fromLocation, toLocation, person, status, tozih, tarikhBazgasht}, "|")
}

func TestSupervisorMiscMovementDraftJSONFieldNames(t *testing.T) {
	var draft supervisorMiscMovementDraft
	raw := `{"id":11,"editing_id":12,"tarikh":"1405/10/01","operation_type":"transfer","name_kala":"کالای آزمایشی جوجو","shomare_kala":"M-14","from_location":"انبار اصلی","to_location":"سالن تولید","person":"اپراتور آزمایشی","status":"در حال انتقال","tozih":"توضیح آزمایشی","tarikh_bazgasht":"1405/10/09"}`
	if err := json.Unmarshal([]byte(raw), &draft); err != nil {
		t.Fatal(err)
	}
	want := supervisorMiscMovementDraft{
		ID: 11, EditingID: 12, Tarikh: "1405/10/01", OperationType: "transfer",
		NameKala: "کالای آزمایشی جوجو", ShomareKala: "M-14",
		FromLocation: "انبار اصلی", ToLocation: "سالن تولید", Person: "اپراتور آزمایشی",
		Status: "در حال انتقال", Tozih: "توضیح آزمایشی", TarikhBazgasht: "1405/10/09",
	}
	if draft != want {
		t.Fatalf("draft JSON fields do not match the form names: got=%+v want=%+v", draft, want)
	}
	encoded, err := json.Marshal(draft)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{
		"id", "editing_id", "tarikh", "operation_type", "name_kala", "shomare_kala",
		"from_location", "to_location", "person", "status", "tozih", "tarikh_bazgasht",
	} {
		if _, ok := fields[key]; !ok {
			t.Fatalf("draft JSON is missing form field %q: %s", key, encoded)
		}
	}
}

func TestSupervisorMiscMovementReadyAllowsWithoutWriting(t *testing.T) {
	application, draft := newCoachMiscMovementFixture(t)
	graph := coachMiscMovementGraph(t)
	for _, ruleID := range []string{"E-002", "G-002"} {
		if !graph.HasActiveRule("evaluator:coach-misc-movement", ruleID) {
			t.Fatalf("misc-movement evaluator is missing active rule %s", ruleID)
		}
	}

	// A pre-existing tracking row makes the table probe read real data and
	// proves a ready draft neither adds to nor rewrites it.
	if _, err := application.exec(`INSERT INTO v_kh_moto
		(tarikh_v_kh_moto, operation_type, name_kala, shomare_kala, from_location, to_location, person, status, tozih_v_kh_moto, tarikh_bazgasht)
		VALUES (?,?,?,?,?,?,?,?,?,?)`,
		"1405/09/01", "vorud", "کالای قبلی جوجو", "JOJO-MISC-OLD", "", "", "", "", "", ""); err != nil {
		t.Fatal(err)
	}
	before := coachMiscMovementRowCounts(t, application)

	evaluation := evaluateCoachMiscMovement(t, application, graph, draft)
	if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("ready misc-movement draft should be ALLOW without findings: %+v", evaluation)
	}
	if evaluation.Operation != "misc_movement.create" || evaluation.Surface != "v-kh-moto" ||
		evaluation.EvaluatorID != "evaluator:coach-misc-movement" || evaluation.WorkflowID != "W-S02" ||
		evaluation.GraphVersion != graph.GraphVersion || evaluation.RuleSetVersion != "jojo-coach-0.1.0" ||
		evaluation.Mode != "coach-readonly" {
		t.Fatalf("misc-movement coach metadata is not graph-grounded: %+v", evaluation)
	}
	graphSteps := graph.StepsForWorkflow("W-S02")
	if len(evaluation.Steps) != 4 || len(graphSteps) != 4 {
		t.Fatalf("misc-movement steps=%+v want the four graph steps=%+v", evaluation.Steps, graphSteps)
	}
	for i, step := range graphSteps {
		if evaluation.Steps[i].Key != step.Key || evaluation.Steps[i].Label != step.Label {
			t.Fatalf("step %d=%+v does not match graph step %+v", i, evaluation.Steps[i], step)
		}
	}
	if states := coachMiscMovementStepStates(evaluation); states != "done,done,done,current" {
		t.Fatalf("ready misc-movement step states=%s, want done,done,done,current: %+v", states, evaluation.Steps)
	}
	for i := 0; i < 3; i++ {
		if evaluation.Steps[i].State != "done" || evaluation.Steps[i].Evidence == "" {
			t.Fatalf("misc-movement step %s should be done with evidence: %+v", evaluation.Steps[i].Key, evaluation.Steps[i])
		}
	}
	if !strings.Contains(evaluation.Steps[0].Evidence, "name_kala=") ||
		!strings.Contains(evaluation.Steps[0].Evidence, "shomare_kala=") ||
		!strings.Contains(evaluation.Steps[0].Evidence, "tarikh=1405/10/12") ||
		!strings.Contains(evaluation.Steps[0].Evidence, "operation_type=khoroj") {
		t.Fatalf("draft_fields evidence should name the validated fields: %q", evaluation.Steps[0].Evidence)
	}
	if !strings.Contains(evaluation.Steps[1].Evidence, "operation_type=khoroj") ||
		!strings.Contains(evaluation.Steps[1].Evidence, "from_location=انبار اصلی") ||
		!strings.Contains(evaluation.Steps[1].Evidence, "to_location=تعمیرگاه") ||
		!strings.Contains(evaluation.Steps[1].Evidence, "person=اپراتور آزمایشی جوجو") {
		t.Fatalf("movement_type evidence should name the validated movement: %q", evaluation.Steps[1].Evidence)
	}
	if !strings.Contains(evaluation.Steps[2].Evidence, "status=در حال تعمیر") ||
		!strings.Contains(evaluation.Steps[2].Evidence, "tarikh_bazgasht=1405/10/20") ||
		!strings.Contains(evaluation.Steps[2].Evidence, "v_kh_moto_readable=true") ||
		!strings.Contains(evaluation.Steps[2].Evidence, "rows=1") {
		t.Fatalf("status evidence should include the validated status, return date and table probe: %q", evaluation.Steps[2].Evidence)
	}
	if _, err := json.Marshal(evaluation); err != nil {
		t.Fatalf("ready misc-movement evaluation is not JSON-safe: %v", err)
	}
	requireCoachMiscMovementRowsUnchanged(t, application, before)
	if count := rowCount(t, application, "v_kh_moto"); count != 1 {
		t.Fatalf("evaluator wrote v_kh_moto rows: count=%d", count)
	}

	// Every optional field is really optional: blank tarikh defaults to today
	// in vKhMoto(), blank locations/status/person/tozih/return date are stored
	// as-is, and a minimal draft must still be ALLOW.
	minimal := draft
	minimal.Tarikh = "   "
	minimal.FromLocation = ""
	minimal.ToLocation = ""
	minimal.Person = ""
	minimal.Status = ""
	minimal.Tozih = ""
	minimal.TarikhBazgasht = ""
	evaluation = evaluateCoachMiscMovement(t, application, graph, minimal)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("optional fields should stay optional: status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if states := coachMiscMovementStepStates(evaluation); states != "done,done,done,current" {
		t.Fatalf("minimal draft step states=%s: %+v", states, evaluation.Steps)
	}
	if !strings.Contains(evaluation.Steps[0].Evidence, "empty->today(") {
		t.Fatalf("blank tarikh should be evidence of the handler's today default: %q", evaluation.Steps[0].Evidence)
	}
	for _, evidence := range []string{evaluation.Steps[1].Evidence, evaluation.Steps[2].Evidence} {
		if !strings.Contains(evidence, "not_set") {
			t.Fatalf("blank optional field should be reported as not_set: %q", evidence)
		}
	}
	requireCoachMiscMovementRowsUnchanged(t, application, before)

	// Every choice the form's five operation-type, seven location and five
	// status options can send must remain ALLOW.
	for _, operationType := range []string{"vorud", "khoroj", "transfer", "repair", "return"} {
		withType := draft
		withType.OperationType = operationType
		evaluation := evaluateCoachMiscMovement(t, application, graph, withType)
		if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("UI operation_type %q should be accepted: status=%s findings=%+v", operationType, evaluation.GlobalStatus, evaluation.Findings)
		}
	}
	for _, location := range []string{"انبار اصلی", "انبار قطعات", "سالن تولید", "تعمیرگاه", "اداری", "نزد اپراتور", "خارج از کارخانه"} {
		withFrom := draft
		withFrom.FromLocation = location
		withFrom.ToLocation = ""
		evaluation := evaluateCoachMiscMovement(t, application, graph, withFrom)
		if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("UI from_location %q should be accepted: status=%s findings=%+v", location, evaluation.GlobalStatus, evaluation.Findings)
		}
		withTo := draft
		withTo.FromLocation = ""
		withTo.ToLocation = location
		evaluation = evaluateCoachMiscMovement(t, application, graph, withTo)
		if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("UI to_location %q should be accepted: status=%s findings=%+v", location, evaluation.GlobalStatus, evaluation.Findings)
		}
	}
	for _, status := range []string{"در حال تعمیر", "در حال استفاده", "موجود در انبار", "خارج از کارخانه", "در حال انتقال"} {
		withStatus := draft
		withStatus.Status = status
		evaluation := evaluateCoachMiscMovement(t, application, graph, withStatus)
		if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("UI status %q should be accepted: status=%s findings=%+v", status, evaluation.GlobalStatus, evaluation.Findings)
		}
	}
	requireCoachMiscMovementRowsUnchanged(t, application, before)

	// Persian digits are the other way the same Jalali date is written in the
	// operational UI, and normalizeExpenseTarikh accepts them.
	persianDigits := draft
	persianDigits.Tarikh = "۱۴۰۵/۱۰/۱۲"
	persianDigits.TarikhBazgasht = "۱۴۰۵/۱۰/۲۰"
	evaluation = evaluateCoachMiscMovement(t, application, graph, persianDigits)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("Persian-digit dates should be accepted: status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	requireCoachMiscMovementRowsUnchanged(t, application, before)
}

func TestSupervisorMiscMovementGuidesMissingAndInvalidFields(t *testing.T) {
	application, draft := newCoachMiscMovementFixture(t)
	graph := coachMiscMovementGraph(t)
	before := coachMiscMovementRowCounts(t, application)

	evaluation := evaluateCoachMiscMovement(t, application, graph, supervisorMiscMovementDraft{})
	if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
		t.Fatalf("empty draft status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding := requireCoachMiscMovementFinding(t, graph, evaluation, "E-002")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "DRAFT_INCOMPLETE" ||
		finding.NextAction == nil || finding.NextAction.Tab != "v-kh-moto" || finding.NextAction.Field != "form" {
		t.Fatalf("missing fields guidance=%+v", finding)
	}
	for _, want := range []string{"نام کالا", "شماره کالا", "نوع عملیات"} {
		if !strings.Contains(finding.Message, want) {
			t.Fatalf("missing fields message=%q does not mention %q", finding.Message, want)
		}
	}
	if len(evaluation.Findings) != 1 {
		t.Fatalf("empty draft should produce one E-002 finding: %+v", evaluation.Findings)
	}
	if states := coachMiscMovementStepStates(evaluation); states != "current,remaining,remaining,remaining" {
		t.Fatalf("empty draft step states=%s: %+v", states, evaluation.Steps)
	}
	for _, step := range evaluation.Steps {
		if step.State == "done" {
			t.Fatalf("empty draft marked a step done: %+v", evaluation.Steps)
		}
	}

	for _, tc := range []struct {
		name    string
		mutate  func(*supervisorMiscMovementDraft)
		want    string
		notWant []string
	}{
		{
			name:    "name_kala",
			mutate:  func(d *supervisorMiscMovementDraft) { d.NameKala = "   " },
			want:    "نام کالا",
			notWant: []string{"شماره کالا", "نوع عملیات"},
		},
		{
			name:    "shomare_kala",
			mutate:  func(d *supervisorMiscMovementDraft) { d.ShomareKala = "\t" },
			want:    "شماره کالا",
			notWant: []string{"نام کالا", "نوع عملیات"},
		},
		{
			name:    "operation_type",
			mutate:  func(d *supervisorMiscMovementDraft) { d.OperationType = " " },
			want:    "نوع عملیات",
			notWant: []string{"نام کالا", "شماره کالا"},
		},
	} {
		missing := draft
		tc.mutate(&missing)
		evaluation := evaluateCoachMiscMovement(t, application, graph, missing)
		if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
			t.Fatalf("%s missing: status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachMiscMovementFinding(t, graph, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "DRAFT_INCOMPLETE" ||
			finding.NextAction == nil || finding.NextAction.Tab != "v-kh-moto" || finding.NextAction.Field != "form" {
			t.Fatalf("%s missing guidance=%+v", tc.name, finding)
		}
		if !strings.Contains(finding.Message, tc.want) {
			t.Fatalf("%s missing message=%q does not mention %q", tc.name, finding.Message, tc.want)
		}
		for _, notWant := range tc.notWant {
			if strings.Contains(finding.Message, notWant) {
				t.Fatalf("%s missing message=%q should not mention %q", tc.name, finding.Message, notWant)
			}
		}
		if len(evaluation.Findings) != 1 {
			t.Fatalf("%s missing should produce one finding: %+v", tc.name, evaluation.Findings)
		}
		if states := coachMiscMovementStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("%s missing step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
	}

	for _, tc := range []struct {
		name          string
		mutate        func(*supervisorMiscMovementDraft)
		reason        string
		field         string
		wantStates    string
		messageSubstr string
	}{
		{
			name:       "operation_type",
			mutate:     func(d *supervisorMiscMovementDraft) { d.OperationType = "bogus" },
			reason:     "INVALID_OPERATION_TYPE",
			field:      "operation_type",
			wantStates: "done,current,remaining,remaining",
		},
		{
			name:       "from_location",
			mutate:     func(d *supervisorMiscMovementDraft) { d.FromLocation = "بندر نامعتبر" },
			reason:     "INVALID_FROM_LOCATION",
			field:      "from_location",
			wantStates: "done,current,remaining,remaining",
		},
		{
			name:       "to_location",
			mutate:     func(d *supervisorMiscMovementDraft) { d.ToLocation = "بندر نامعتبر" },
			reason:     "INVALID_TO_LOCATION",
			field:      "to_location",
			wantStates: "done,current,remaining,remaining",
		},
		{
			name:       "status",
			mutate:     func(d *supervisorMiscMovementDraft) { d.Status = "گم‌شده" },
			reason:     "INVALID_STATUS",
			field:      "status",
			wantStates: "done,done,current,remaining",
		},
		{
			name:       "tarikh",
			mutate:     func(d *supervisorMiscMovementDraft) { d.Tarikh = "not-a-date" },
			reason:     "INVALID_TARIKH",
			field:      "tarikh",
			wantStates: "current,remaining,remaining,remaining",
		},
		{
			name:       "tarikh_bazgasht",
			mutate:     func(d *supervisorMiscMovementDraft) { d.TarikhBazgasht = "1405/13/40" },
			reason:     "INVALID_TARIKH_BAZGASHT",
			field:      "tarikh_bazgasht",
			wantStates: "done,done,current,remaining",
		},
	} {
		invalid := draft
		tc.mutate(&invalid)
		evaluation := evaluateCoachMiscMovement(t, application, graph, invalid)
		if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
			t.Fatalf("%s invalid: status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachMiscMovementFinding(t, graph, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != tc.reason ||
			finding.NextAction == nil || finding.NextAction.Tab != "v-kh-moto" || finding.NextAction.Field != tc.field {
			t.Fatalf("%s invalid guidance=%+v", tc.name, finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "G-002") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("%s invalid should be a plain E-002 guide: %+v", tc.name, evaluation.Findings)
		}
		if states := coachMiscMovementStepStates(evaluation); states != tc.wantStates {
			t.Fatalf("%s invalid step states=%s want=%s: %+v", tc.name, states, tc.wantStates, evaluation.Steps)
		}
		for i, step := range evaluation.Steps {
			if step.State == "done" && i >= strings.Count(tc.wantStates, "done") {
				t.Fatalf("%s invalid marked a later step done: %+v", tc.name, evaluation.Steps)
			}
		}
	}
	requireCoachMiscMovementRowsUnchanged(t, application, before)

	// Missing required fields take precedence over every other draft problem.
	both := draft
	both.NameKala = ""
	both.OperationType = "bogus"
	both.Status = "گم‌شده"
	both.Tarikh = "not-a-date"
	evaluation = evaluateCoachMiscMovement(t, application, graph, both)
	finding = requireCoachMiscMovementFinding(t, graph, evaluation, "E-002")
	if finding.ReasonCode != "DRAFT_INCOMPLETE" || !strings.Contains(finding.Message, "نام کالا") {
		t.Fatalf("missing name should be reported before invalid type/status/date: %+v", finding)
	}
	if states := coachMiscMovementStepStates(evaluation); states != "current,remaining,remaining,remaining" {
		t.Fatalf("missing name with other invalid fields step states=%s", states)
	}
	requireCoachMiscMovementRowsUnchanged(t, application, before)
}

func TestSupervisorMiscMovementEditAllowsExistingRowWithoutWriting(t *testing.T) {
	application, draft := newCoachMiscMovementFixture(t)
	graph := coachMiscMovementGraph(t)
	rowID := insertCoachMiscMovementRow(t, application)
	before := coachMiscMovementRowCounts(t, application)
	beforeRow := coachMiscMovementRowSnapshot(t, application, rowID)

	for _, tc := range []struct {
		name   string
		mutate func(*supervisorMiscMovementDraft)
	}{
		{name: "id (direct evaluate draft shape)", mutate: func(d *supervisorMiscMovementDraft) { d.ID = rowID }},
		{name: "editing_id (form bridge fallback)", mutate: func(d *supervisorMiscMovementDraft) { d.EditingID = rowID }},
		{name: "id wins over a different editing_id like the handler", mutate: func(d *supervisorMiscMovementDraft) { d.ID, d.EditingID = rowID, rowID+500 }},
	} {
		edit := draft
		tc.mutate(&edit)
		evaluation := evaluateCoachMiscMovement(t, application, graph, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("%s: existing misc-movement edit should be ALLOW without findings: %+v", tc.name, evaluation)
		}
		if evaluation.Operation != "misc_movement.update" || evaluation.Surface != "v-kh-moto" ||
			evaluation.EvaluatorID != "evaluator:coach-misc-movement" || evaluation.WorkflowID != "W-S02" ||
			evaluation.GraphVersion != graph.GraphVersion || evaluation.RuleSetVersion != "jojo-coach-0.1.0" ||
			evaluation.Mode != "coach-readonly" {
			t.Fatalf("%s: misc-movement edit metadata is not graph-grounded: %+v", tc.name, evaluation)
		}
		if states := coachMiscMovementStepStates(evaluation); states != "done,done,done,current" {
			t.Fatalf("%s: edit step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, fmt.Sprintf("edit_id=%d", rowID)) ||
			!strings.Contains(evidence, "exists=true") || !strings.Contains(evidence, "name_kala=") ||
			!strings.Contains(evidence, "tarikh=1405/10/12") || !strings.Contains(evidence, "operation_type=khoroj") {
			t.Fatalf("%s: draft_fields evidence should carry the verified edit target and validated fields: %q", tc.name, evidence)
		}
		if hasCoachRule(evaluation, "PILOT-EDIT-001") || hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "G-002") {
			t.Fatalf("%s: valid edit must not carry edit-unsupported, field or unknown guidance: %+v", tc.name, evaluation.Findings)
		}
	}

	// The optional fields stay optional for an edit, exactly as for a create.
	optional := draft
	optional.EditingID = rowID
	optional.Tarikh = "   "
	optional.FromLocation = ""
	optional.ToLocation = ""
	optional.Person = ""
	optional.Status = ""
	optional.Tozih = ""
	optional.TarikhBazgasht = ""
	evaluation := evaluateCoachMiscMovement(t, application, graph, optional)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("valid edit without optional fields should be ALLOW: %+v", evaluation)
	}
	if states := coachMiscMovementStepStates(evaluation); states != "done,done,done,current" {
		t.Fatalf("optional edit draft step states=%s: %+v", states, evaluation.Steps)
	}
	if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, "empty->today(") {
		t.Fatalf("edit draft_fields evidence should show the defaulted tarikh: %q", evidence)
	}
	for _, evidence := range []string{evaluation.Steps[1].Evidence, evaluation.Steps[2].Evidence} {
		if !strings.Contains(evidence, "not_set") {
			t.Fatalf("edit evidence for blank optional fields should say not_set: %q", evidence)
		}
	}

	requireCoachMiscMovementRowsUnchanged(t, application, before)
	if afterRow := coachMiscMovementRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("misc-movement evaluator changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
	if count := rowCount(t, application, "v_kh_moto"); count != 1 {
		t.Fatalf("misc-movement evaluator wrote v_kh_moto rows during edit: count=%d", count)
	}
}

func TestSupervisorMiscMovementEditGuidesMissingRecord(t *testing.T) {
	application, draft := newCoachMiscMovementFixture(t)
	graph := coachMiscMovementGraph(t)
	before := coachMiscMovementRowCounts(t, application)

	for _, tc := range []struct {
		name   string
		wantID int64
		mutate func(*supervisorMiscMovementDraft)
	}{
		{name: "editing_id", wantID: 4242, mutate: func(d *supervisorMiscMovementDraft) { d.EditingID = 4242 }},
		{name: "id", wantID: 4243, mutate: func(d *supervisorMiscMovementDraft) { d.ID = 4243 }},
		{name: "both", wantID: 4244, mutate: func(d *supervisorMiscMovementDraft) { d.ID, d.EditingID = 4244, 4244 }},
		{name: "id wins over a different editing_id", wantID: 4245, mutate: func(d *supervisorMiscMovementDraft) { d.ID, d.EditingID = 4245, 4246 }},
	} {
		edit := draft
		tc.mutate(&edit)
		evaluation := evaluateCoachMiscMovement(t, application, graph, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" {
			t.Fatalf("%s: missing edit target status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		if evaluation.Operation != "misc_movement.update" {
			t.Fatalf("%s: missing edit target operation=%q", tc.name, evaluation.Operation)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("%s: missing edit target should only guide the missing row: %+v", tc.name, evaluation.Findings)
		}
		finding := requireCoachMiscMovementFinding(t, graph, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "MISC_MOVEMENT_NOT_FOUND" || finding.NextAction == nil ||
			finding.NextAction.Tab != "v-kh-moto" || finding.NextAction.Field != "id" ||
			finding.Numbers["edit_id"] != float64(tc.wantID) ||
			!strings.Contains(finding.Message, fmt.Sprintf("%d", tc.wantID)) ||
			!strings.Contains(finding.Message, "پیدا نشد") {
			t.Fatalf("%s: missing edit target guidance=%+v", tc.name, finding)
		}
		if states := coachMiscMovementStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("%s: missing edit target step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
	}

	// An edit draft with an empty form is still checked against the row it
	// names: the missing row is guided as E-002, not the old blanket
	// PILOT-EDIT-001 UNKNOWN.
	emptyEdit := supervisorMiscMovementDraft{EditingID: 7}
	evaluation := evaluateCoachMiscMovement(t, application, graph, emptyEdit)
	if evaluation.GlobalStatus != "GUIDE" || hasCoachRule(evaluation, "PILOT-EDIT-001") {
		t.Fatalf("empty editing draft should guide the missing row, not PILOT-EDIT-001: %+v", evaluation)
	}
	finding := requireCoachMiscMovementFinding(t, graph, evaluation, "E-002")
	if finding.ReasonCode != "MISC_MOVEMENT_NOT_FOUND" {
		t.Fatalf("empty editing draft guidance=%+v", finding)
	}
	requireCoachMiscMovementRowsUnchanged(t, application, before)
}

func TestSupervisorMiscMovementEditUsesCreateFieldRules(t *testing.T) {
	application, draft := newCoachMiscMovementFixture(t)
	graph := coachMiscMovementGraph(t)
	rowID := insertCoachMiscMovementRow(t, application)
	before := coachMiscMovementRowCounts(t, application)
	beforeRow := coachMiscMovementRowSnapshot(t, application, rowID)

	for _, tc := range []struct {
		name       string
		reason     string
		field      string
		wantStates string
		mutate     func(*supervisorMiscMovementDraft)
	}{
		{name: "missing name_kala", reason: "DRAFT_INCOMPLETE", field: "form", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorMiscMovementDraft) { d.NameKala = "   " }},
		{name: "missing shomare_kala", reason: "DRAFT_INCOMPLETE", field: "form", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorMiscMovementDraft) { d.ShomareKala = "\t" }},
		{name: "missing operation_type", reason: "DRAFT_INCOMPLETE", field: "form", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorMiscMovementDraft) { d.OperationType = " " }},
		{name: "invalid operation_type", reason: "INVALID_OPERATION_TYPE", field: "operation_type", wantStates: "done,current,remaining,remaining",
			mutate: func(d *supervisorMiscMovementDraft) { d.OperationType = "bogus" }},
		{name: "invalid from_location", reason: "INVALID_FROM_LOCATION", field: "from_location", wantStates: "done,current,remaining,remaining",
			mutate: func(d *supervisorMiscMovementDraft) { d.FromLocation = "بندر نامعتبر" }},
		{name: "invalid to_location", reason: "INVALID_TO_LOCATION", field: "to_location", wantStates: "done,current,remaining,remaining",
			mutate: func(d *supervisorMiscMovementDraft) { d.ToLocation = "بندر نامعتبر" }},
		{name: "invalid status", reason: "INVALID_STATUS", field: "status", wantStates: "done,done,current,remaining",
			mutate: func(d *supervisorMiscMovementDraft) { d.Status = "گم‌شده" }},
		{name: "invalid tarikh", reason: "INVALID_TARIKH", field: "tarikh", wantStates: "current,remaining,remaining,remaining",
			mutate: func(d *supervisorMiscMovementDraft) { d.Tarikh = "not-a-date" }},
		{name: "invalid tarikh_bazgasht", reason: "INVALID_TARIKH_BAZGASHT", field: "tarikh_bazgasht", wantStates: "done,done,current,remaining",
			mutate: func(d *supervisorMiscMovementDraft) { d.TarikhBazgasht = "1405/13/40" }},
	} {
		edit := draft
		edit.EditingID = rowID
		tc.mutate(&edit)
		evaluation := evaluateCoachMiscMovement(t, application, graph, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" {
			t.Fatalf("%s: invalid edit field status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		if evaluation.Operation != "misc_movement.update" {
			t.Fatalf("%s: invalid edit field operation=%q", tc.name, evaluation.Operation)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("%s: invalid edit field should be plain E-002 field guidance: %+v", tc.name, evaluation.Findings)
		}
		finding := requireCoachMiscMovementFinding(t, graph, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != tc.reason ||
			finding.NextAction == nil || finding.NextAction.Tab != "v-kh-moto" || finding.NextAction.Field != tc.field {
			t.Fatalf("%s: invalid edit field guidance=%+v", tc.name, finding)
		}
		if states := coachMiscMovementStepStates(evaluation); states != tc.wantStates {
			t.Fatalf("%s: invalid edit field step states=%s want=%s: %+v", tc.name, states, tc.wantStates, evaluation.Steps)
		}
	}

	// Missing fields still win over other invalid fields on an edit, as on create.
	both := draft
	both.ID = rowID
	both.NameKala = ""
	both.OperationType = "bogus"
	both.Tarikh = "not-a-date"
	evaluation := evaluateCoachMiscMovement(t, application, graph, both)
	finding := requireCoachMiscMovementFinding(t, graph, evaluation, "E-002")
	if finding.ReasonCode != "DRAFT_INCOMPLETE" || !strings.Contains(finding.Message, "نام کالا") {
		t.Fatalf("edit missing name should be reported before invalid type/date: %+v", finding)
	}
	requireCoachMiscMovementRowsUnchanged(t, application, before)
	if afterRow := coachMiscMovementRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("invalid edit evaluation changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
}

func TestSupervisorMiscMovementEditReportsUnknownWhenFactsUnavailable(t *testing.T) {
	t.Run("closed database", func(t *testing.T) {
		application, draft := newCoachMiscMovementFixture(t)
		graph := coachMiscMovementGraph(t)
		rowID := insertCoachMiscMovementRow(t, application)
		edit := draft
		edit.EditingID = rowID
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachMiscMovement(t, application, graph, edit)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("closed database edit status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachMiscMovementFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("closed database edit guidance=%+v", finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("closed database edit must be UNKNOWN G-002 only: %+v", evaluation.Findings)
		}
		if evaluation.Operation != "misc_movement.update" {
			t.Fatalf("closed database edit operation=%q", evaluation.Operation)
		}
		if states := coachMiscMovementStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("closed database edit step states=%s: %+v", states, evaluation.Steps)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" {
				t.Fatalf("closed database edit marked an unverified step done: %+v", evaluation.Steps)
			}
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("closed database edit evaluation is not JSON-safe: %v", err)
		}
	})

	t.Run("missing v_kh_moto table", func(t *testing.T) {
		application, draft := newCoachMiscMovementFixture(t)
		graph := coachMiscMovementGraph(t)
		rowID := insertCoachMiscMovementRow(t, application)
		otherTables := []string{"nakh_vor", "nakh_khor", "salon", "chelle", "empty_beam_out"}
		before := make([]int, len(otherTables))
		for i, table := range otherTables {
			before[i] = rowCount(t, application, table)
		}
		if _, err := application.exec(`DROP TABLE v_kh_moto`); err != nil {
			t.Fatal(err)
		}
		edit := draft
		edit.ID = rowID
		evaluation := evaluateCoachMiscMovement(t, application, graph, edit)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("missing v_kh_moto edit status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachMiscMovementFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("missing v_kh_moto edit guidance=%+v", finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("missing v_kh_moto edit must be UNKNOWN G-002 only: %+v", evaluation.Findings)
		}
		if states := coachMiscMovementStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("missing v_kh_moto edit step states=%s: %+v", states, evaluation.Steps)
		}
		for i, table := range otherTables {
			if after := rowCount(t, application, table); after != before[i] {
				t.Fatalf("missing v_kh_moto edit evaluation wrote %s rows: before=%d after=%d", table, before[i], after)
			}
		}
	})
}

func TestSupervisorMiscMovementReportsUnknownWhenFactsUnavailable(t *testing.T) {
	t.Run("closed database", func(t *testing.T) {
		application, draft := newCoachMiscMovementFixture(t)
		graph := coachMiscMovementGraph(t)
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachMiscMovement(t, application, graph, draft)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("closed database status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachMiscMovementFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("closed database guidance=%+v", finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("closed database must be UNKNOWN G-002 only: %+v", evaluation.Findings)
		}
		if states := coachMiscMovementStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("closed database step states=%s: %+v", states, evaluation.Steps)
		}
		for i, step := range evaluation.Steps {
			if i >= 2 && step.State == "done" {
				t.Fatalf("closed database marked an unverified step done: %+v", evaluation.Steps)
			}
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("closed database evaluation is not JSON-safe: %v", err)
		}
	})

	t.Run("missing v_kh_moto table", func(t *testing.T) {
		application, draft := newCoachMiscMovementFixture(t)
		graph := coachMiscMovementGraph(t)
		otherTables := []string{"nakh_vor", "nakh_khor", "salon", "chelle", "empty_beam_out"}
		before := make([]int, len(otherTables))
		for i, table := range otherTables {
			before[i] = rowCount(t, application, table)
		}
		if _, err := application.exec(`DROP TABLE v_kh_moto`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachMiscMovement(t, application, graph, draft)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("missing v_kh_moto status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachMiscMovementFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("missing v_kh_moto guidance=%+v", finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("missing v_kh_moto must be UNKNOWN G-002 only: %+v", evaluation.Findings)
		}
		if states := coachMiscMovementStepStates(evaluation); states != "done,done,current,remaining" {
			t.Fatalf("missing v_kh_moto step states=%s: %+v", states, evaluation.Steps)
		}
		for i, table := range otherTables {
			if after := rowCount(t, application, table); after != before[i] {
				t.Fatalf("missing v_kh_moto evaluation wrote %s rows: before=%d after=%d", table, before[i], after)
			}
		}
	})
}

func TestSupervisorMiscMovementDeletePreflight(t *testing.T) {
	t.Run("valid target via id is allowed without writing", func(t *testing.T) {
		application, _ := newCoachMiscMovementFixture(t)
		graph := coachMiscMovementGraph(t)
		rowID := insertCoachMiscMovementRow(t, application)
		before := coachMiscMovementRowCounts(t, application)
		beforeRow := coachMiscMovementRowSnapshot(t, application, rowID)

		// A delete draft carries only the target id: create/update field checks
		// must not run on this path.
		evaluation := evaluateCoachMiscMovement(t, application, graph, supervisorMiscMovementDraft{ID: rowID, Delete: true})
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("valid misc-movement delete should be ALLOW without findings: %+v", evaluation)
		}
		if evaluation.Operation != "misc_movement.delete" || evaluation.Surface != "v-kh-moto" ||
			evaluation.EvaluatorID != "evaluator:coach-misc-movement" || evaluation.WorkflowID != "W-S02" ||
			evaluation.GraphVersion != graph.GraphVersion || evaluation.Mode != "coach-readonly" {
			t.Fatalf("misc-movement delete metadata: %+v", evaluation)
		}
		if states := coachMiscMovementStepStates(evaluation); states != "done,done,done,current" {
			t.Fatalf("misc-movement delete step states=%s: %+v", states, evaluation.Steps)
		}
		if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, "delete=true") || !strings.Contains(evidence, "exists=true") || !strings.Contains(evidence, "vKhMotoByID") {
			t.Fatalf("misc-movement delete target evidence=%q", evidence)
		}
		if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "handler_dependency_guard=none") || !strings.Contains(evidence, "stock_effect=none") {
			t.Fatalf("misc-movement delete status evidence=%q", evidence)
		}
		if evidence := evaluation.Steps[3].Evidence; !strings.Contains(evidence, "final_delete=user_confirmed") || !strings.Contains(evidence, "handler_final_check=vKhMotoByID") {
			t.Fatalf("misc-movement delete ready evidence=%q", evidence)
		}
		for _, want := range []string{"حذف", "تأیید", "handler", "vKhMotoByID", "موجودی"} {
			if !strings.Contains(evaluation.Summary, want) {
				t.Fatalf("misc-movement delete summary=%q is missing %q", evaluation.Summary, want)
			}
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("misc-movement delete evaluation is not JSON-safe: %v", err)
		}
		requireCoachMiscMovementRowsUnchanged(t, application, before)
		if after := coachMiscMovementRowSnapshot(t, application, rowID); after != beforeRow {
			t.Fatalf("misc-movement delete evaluator changed the target row: before=%q after=%q", beforeRow, after)
		}
	})

	t.Run("editing_id is the fallback target and id wins when both are set", func(t *testing.T) {
		application, _ := newCoachMiscMovementFixture(t)
		graph := coachMiscMovementGraph(t)
		rowID := insertCoachMiscMovementRow(t, application)

		fallback := evaluateCoachMiscMovement(t, application, graph, supervisorMiscMovementDraft{EditingID: rowID, Delete: true})
		if fallback.GlobalStatus != "ALLOW" || fallback.Operation != "misc_movement.delete" || len(fallback.Findings) != 0 {
			t.Fatalf("editing_id delete fallback should be ALLOW: %+v", fallback)
		}
		preferred := evaluateCoachMiscMovement(t, application, graph, supervisorMiscMovementDraft{ID: rowID, EditingID: 987654, Delete: true})
		if preferred.GlobalStatus != "ALLOW" || preferred.Operation != "misc_movement.delete" || len(preferred.Findings) != 0 {
			t.Fatalf("id must take precedence over editing_id: %+v", preferred)
		}
		missingPreferred := evaluateCoachMiscMovement(t, application, graph, supervisorMiscMovementDraft{ID: 987654, EditingID: rowID, Delete: true})
		if missingPreferred.GlobalStatus != "GUIDE" || missingPreferred.Operation != "misc_movement.delete" {
			t.Fatalf("missing id must win over a valid editing_id: %+v", missingPreferred)
		}
		finding := requireCoachMiscMovementFinding(t, graph, missingPreferred, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "MISC_MOVEMENT_NOT_FOUND" ||
			finding.NextAction == nil || finding.NextAction.Field != "id" {
			t.Fatalf("missing preferred misc-movement id guidance=%+v", finding)
		}
	})

	t.Run("missing target is guided", func(t *testing.T) {
		application, _ := newCoachMiscMovementFixture(t)
		graph := coachMiscMovementGraph(t)
		rowID := insertCoachMiscMovementRow(t, application)
		before := coachMiscMovementRowCounts(t, application)

		evaluation := evaluateCoachMiscMovement(t, application, graph, supervisorMiscMovementDraft{ID: rowID + 1000, Delete: true})
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "misc_movement.delete" {
			t.Fatalf("missing misc-movement delete target status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		if len(evaluation.Findings) != 1 {
			t.Fatalf("missing misc-movement delete target should be one GUIDE: %+v", evaluation.Findings)
		}
		finding := requireCoachMiscMovementFinding(t, graph, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "MISC_MOVEMENT_NOT_FOUND" ||
			finding.NextAction == nil || finding.NextAction.Tab != "v-kh-moto" || finding.NextAction.Field != "id" ||
			finding.Numbers["edit_id"] != float64(rowID+1000) {
			t.Fatalf("missing misc-movement delete guidance=%+v", finding)
		}
		if states := coachMiscMovementStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("missing misc-movement delete step states=%s: %+v", states, evaluation.Steps)
		}
		requireCoachMiscMovementRowsUnchanged(t, application, before)
	})

	t.Run("absent ids are guided", func(t *testing.T) {
		application, _ := newCoachMiscMovementFixture(t)
		graph := coachMiscMovementGraph(t)
		for name, draft := range map[string]supervisorMiscMovementDraft{
			"editing_id": {EditingID: 987654, Delete: true},
			"no id":      {Delete: true},
		} {
			evaluation := evaluateCoachMiscMovement(t, application, graph, draft)
			if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "misc_movement.delete" {
				t.Fatalf("%s: status=%s findings=%+v", name, evaluation.GlobalStatus, evaluation.Findings)
			}
			finding := requireCoachMiscMovementFinding(t, graph, evaluation, "E-002")
			if finding.Decision != "GUIDE" || finding.ReasonCode != "MISC_MOVEMENT_NOT_FOUND" || finding.NextAction == nil || finding.NextAction.Field != "id" {
				t.Fatalf("%s: guidance=%+v", name, finding)
			}
			if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "G-002") {
				t.Fatalf("%s: delete without target must be one E-002 GUIDE: %+v", name, evaluation.Findings)
			}
		}
	})

	t.Run("closed database is unknown", func(t *testing.T) {
		application, _ := newCoachMiscMovementFixture(t)
		graph := coachMiscMovementGraph(t)
		rowID := insertCoachMiscMovementRow(t, application)
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachMiscMovement(t, application, graph, supervisorMiscMovementDraft{ID: rowID, Delete: true})
		if !evaluation.Success || evaluation.GlobalStatus != "UNKNOWN" || evaluation.Operation != "misc_movement.delete" {
			t.Fatalf("closed database misc-movement delete status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachMiscMovementFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("closed database misc-movement delete guidance=%+v", finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") {
			t.Fatalf("closed database misc-movement delete must be UNKNOWN G-002 only: %+v", evaluation.Findings)
		}
		if states := coachMiscMovementStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("closed database misc-movement delete step states=%s: %+v", states, evaluation.Steps)
		}
	})

	t.Run("missing v_kh_moto table is unknown", func(t *testing.T) {
		application, _ := newCoachMiscMovementFixture(t)
		graph := coachMiscMovementGraph(t)
		rowID := insertCoachMiscMovementRow(t, application)
		otherTables := []string{"nakh_vor", "nakh_khor", "salon", "chelle", "empty_beam_out"}
		before := make([]int, len(otherTables))
		for i, table := range otherTables {
			before[i] = rowCount(t, application, table)
		}
		if _, err := application.exec(`DROP TABLE v_kh_moto`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachMiscMovement(t, application, graph, supervisorMiscMovementDraft{ID: rowID, Delete: true})
		if evaluation.GlobalStatus != "UNKNOWN" || evaluation.Operation != "misc_movement.delete" {
			t.Fatalf("missing v_kh_moto delete status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachMiscMovementFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("missing v_kh_moto delete guidance=%+v", finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") {
			t.Fatalf("missing v_kh_moto delete must be UNKNOWN G-002 only: %+v", evaluation.Findings)
		}
		for i, table := range otherTables {
			if after := rowCount(t, application, table); after != before[i] {
				t.Fatalf("missing v_kh_moto delete evaluator wrote %s rows: before=%d after=%d", table, before[i], after)
			}
		}
	})

	t.Run("delete flag decodes and create/update paths are unchanged", func(t *testing.T) {
		var decoded supervisorMiscMovementDraft
		if err := json.Unmarshal([]byte(`{"id":5,"editing_id":6,"delete":true}`), &decoded); err != nil {
			t.Fatal(err)
		}
		if !decoded.Delete || decoded.ID != 5 || decoded.EditingID != 6 {
			t.Fatalf("misc-movement delete JSON flag did not decode: %+v", decoded)
		}

		application, draft := newCoachMiscMovementFixture(t)
		graph := coachMiscMovementGraph(t)
		created := evaluateCoachMiscMovement(t, application, graph, draft)
		if created.Operation != "misc_movement.create" || created.GlobalStatus != "ALLOW" || len(created.Findings) != 0 {
			t.Fatalf("create path changed: %+v", created)
		}
		rowID := insertCoachMiscMovementRow(t, application)
		edit := draft
		edit.ID = rowID
		updated := evaluateCoachMiscMovement(t, application, graph, edit)
		if updated.Operation != "misc_movement.update" || updated.GlobalStatus != "ALLOW" || len(updated.Findings) != 0 {
			t.Fatalf("update path changed: %+v", updated)
		}
		invalid := supervisorMiscMovementDraft{ID: rowID}
		guided := evaluateCoachMiscMovement(t, application, graph, invalid)
		if guided.Operation != "misc_movement.update" || guided.GlobalStatus != "GUIDE" {
			t.Fatalf("delete=false update validation changed: %+v", guided)
		}
		if finding := requireCoachMiscMovementFinding(t, graph, guided, "E-002"); finding.ReasonCode != "DRAFT_INCOMPLETE" {
			t.Fatalf("delete=false update should still report missing fields: %+v", guided.Findings)
		}
	})
}
