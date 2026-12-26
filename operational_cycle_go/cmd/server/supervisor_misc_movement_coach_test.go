package main

import (
	"encoding/json"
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
	for _, ruleID := range []string{"E-002", "G-002", "PILOT-EDIT-001"} {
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

func TestSupervisorMiscMovementTreatsEditingAsUnknown(t *testing.T) {
	application, draft := newCoachMiscMovementFixture(t)
	graph := coachMiscMovementGraph(t)
	before := coachMiscMovementRowCounts(t, application)

	for _, tc := range []struct {
		name   string
		mutate func(*supervisorMiscMovementDraft)
	}{
		{name: "id", mutate: func(d *supervisorMiscMovementDraft) { d.ID = 42 }},
		{name: "editing_id", mutate: func(d *supervisorMiscMovementDraft) { d.EditingID = 43 }},
	} {
		editing := draft
		tc.mutate(&editing)
		evaluation := evaluateCoachMiscMovement(t, application, graph, editing)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("%s: edit draft status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachMiscMovementFinding(t, graph, evaluation, "PILOT-EDIT-001")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "EDIT_NOT_SUPPORTED" {
			t.Fatalf("%s: edit guidance=%+v", tc.name, finding)
		}
		if !strings.Contains(finding.Message, "ویرایش") || !strings.Contains(finding.Message, "جدید") {
			t.Fatalf("%s: edit message should explain this is only for a new movement: %q", tc.name, finding.Message)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") || hasCoachRule(evaluation, "G-002") {
			t.Fatalf("%s: editing must not fall through to new-record guidance: %+v", tc.name, evaluation.Findings)
		}
		if states := coachMiscMovementStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("%s: edit step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" {
				t.Fatalf("%s: edit marked a step done: %+v", tc.name, evaluation.Steps)
			}
		}
	}

	// Editing wins even when the rest of the draft would fail validation.
	emptyEdit := supervisorMiscMovementDraft{EditingID: 7}
	evaluation := evaluateCoachMiscMovement(t, application, graph, emptyEdit)
	if evaluation.GlobalStatus != "UNKNOWN" || len(evaluation.Findings) != 1 || !hasCoachRule(evaluation, "PILOT-EDIT-001") {
		t.Fatalf("empty editing draft should be UNKNOWN PILOT-EDIT-001 only: %+v", evaluation)
	}
	requireCoachMiscMovementRowsUnchanged(t, application, before)

	// Editing needs no database read at all: the result must not change when
	// the database is unavailable.
	if err := application.db.Close(); err != nil {
		t.Fatal(err)
	}
	afterClose := draft
	afterClose.ID = 42
	evaluation = evaluateCoachMiscMovement(t, application, graph, afterClose)
	if evaluation.GlobalStatus != "UNKNOWN" || len(evaluation.Findings) != 1 || !hasCoachRule(evaluation, "PILOT-EDIT-001") ||
		hasCoachRule(evaluation, "G-002") {
		t.Fatalf("edit with closed database should stay UNKNOWN PILOT-EDIT-001: %+v", evaluation)
	}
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
