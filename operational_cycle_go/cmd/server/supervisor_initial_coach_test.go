package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"textile-operational-cycle/internal/supervisorgraph"
)

func coachInitialGraph(t *testing.T) *supervisorgraph.Graph {
	t.Helper()
	graph, err := supervisorgraph.Load()
	if err != nil {
		t.Fatal(err)
	}
	return graph
}

func newCoachInitialFixture(t *testing.T) (*app, *supervisorgraph.Graph) {
	t.Helper()
	application, _, _ := newSupervisorSalonTestApp(t)
	return application, coachInitialGraph(t)
}

// coachInitialBasicTables lists one table per kind in App.jsx's basicDefs, the
// same list basicMap() exposes to the API and the live coach uses.
var coachInitialBasicTables = []string{
	"mosh_name", "nakh_name", "kala_name", "chellepich", "kod_navard", "gerezan",
	"operator_name", "driver_name", "hazine", "weaver_name", "service_type",
	"spare_part", "label_header_name", "app_settings",
}

func coachInitialRowCounts(t *testing.T, application *app) []int {
	t.Helper()
	counts := make([]int, len(coachInitialBasicTables))
	for i, table := range coachInitialBasicTables {
		counts[i] = rowCount(t, application, table)
	}
	return counts
}

func requireCoachInitialRowsUnchanged(t *testing.T, application *app, before []int) {
	t.Helper()
	after := coachInitialRowCounts(t, application)
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("initial-data evaluator wrote rows in %s: before=%v after=%v", coachInitialBasicTables[i], before, after)
		}
	}
}

func coachInitialStepStates(evaluation supervisorEvaluation) string {
	states := make([]string, 0, len(evaluation.Steps))
	for _, step := range evaluation.Steps {
		states = append(states, step.State)
	}
	return strings.Join(states, ",")
}

func coachInitialStep(t *testing.T, evaluation supervisorEvaluation, key string) supervisorStep {
	t.Helper()
	index := supervisorStepIndex(evaluation.Steps, key)
	if index < 0 {
		t.Fatalf("step %s missing: %+v", key, evaluation.Steps)
	}
	return evaluation.Steps[index]
}

func requireCoachInitialFinding(t *testing.T, graph *supervisorgraph.Graph, evaluation supervisorEvaluation, ruleID string) supervisorSalonNumber {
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

func requireCoachInitialDoneStepsHaveEvidence(t *testing.T, evaluation supervisorEvaluation) {
	t.Helper()
	for _, step := range evaluation.Steps {
		if step.State == "done" && strings.TrimSpace(step.Evidence) == "" {
			t.Fatalf("step %s marked done without evidence: %+v", step.Key, step)
		}
	}
}

func requireCoachInitialEditUnknown(t *testing.T, graph *supervisorgraph.Graph, evaluation supervisorEvaluation) {
	t.Helper()
	if !evaluation.Success || evaluation.GlobalStatus != "UNKNOWN" {
		t.Fatalf("editing draft should be UNKNOWN: %+v", evaluation)
	}
	if len(evaluation.Findings) != 1 {
		t.Fatalf("editing draft should have one explicit finding: %+v", evaluation.Findings)
	}
	finding := requireCoachInitialFinding(t, graph, evaluation, "PILOT-EDIT-001")
	if finding.Decision != "UNKNOWN" || finding.ReasonCode != "EDIT_NOT_SUPPORTED" || strings.TrimSpace(finding.Message) == "" {
		t.Fatalf("editing finding should be UNKNOWN/EDIT_NOT_SUPPORTED: %+v", finding)
	}
	if _, ok := coachFindingByRule(evaluation, "G-002"); ok {
		t.Fatalf("editing draft must not report a database fact error: %+v", evaluation.Findings)
	}
	if _, ok := coachFindingByRule(evaluation, "E-002"); ok {
		t.Fatalf("editing draft must not be graded as incomplete: %+v", evaluation.Findings)
	}
	if got, want := coachInitialStepStates(evaluation), "current,remaining,remaining,remaining"; got != want {
		t.Fatalf("editing step states=%s want %s: %+v", got, want, evaluation.Steps)
	}
	for _, step := range evaluation.Steps {
		if step.State == "done" || strings.TrimSpace(step.Evidence) != "" {
			t.Fatalf("editing draft must not verify any step: %+v", step)
		}
	}
}

func requireCoachInitialUnknown(t *testing.T, graph *supervisorgraph.Graph, evaluation supervisorEvaluation) {
	t.Helper()
	if !evaluation.Success || evaluation.GlobalStatus != "UNKNOWN" {
		t.Fatalf("unreadable initial data should be UNKNOWN: %+v", evaluation)
	}
	if len(evaluation.Findings) != 1 {
		t.Fatalf("database error should have one G-002 finding: %+v", evaluation.Findings)
	}
	finding := requireCoachInitialFinding(t, graph, evaluation, "G-002")
	if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" || strings.TrimSpace(finding.Message) == "" {
		t.Fatalf("database error finding should be UNKNOWN/FACTS_UNAVAILABLE: %+v", finding)
	}
	if _, ok := coachFindingByRule(evaluation, "E-002"); ok {
		t.Fatalf("database error must not be reported as an invalid draft: %+v", evaluation.Findings)
	}
	if _, ok := coachFindingByRule(evaluation, "PILOT-EDIT-001"); ok {
		t.Fatalf("database error is not an edit: %+v", evaluation.Findings)
	}
	if strings.TrimSpace(evaluation.Summary) == "" {
		t.Fatalf("UNKNOWN evaluation should carry the do-not-decide summary: %+v", evaluation)
	}
}

func TestSupervisorInitialDraftJSONShape(t *testing.T) {
	var draft supervisorInitialDraft
	payload := `{"kind":"customers","name":"نام آزمایشی","editing_id":12,"original_name":"نام قبلی"}`
	if err := json.Unmarshal([]byte(payload), &draft); err != nil {
		t.Fatal(err)
	}
	if draft.Kind != "customers" || draft.Name != "نام آزمایشی" || draft.EditingID != 12 || draft.OriginalName != "نام قبلی" {
		t.Fatalf("initial draft JSON keys do not map to the draft: %+v", draft)
	}
	encoded, err := json.Marshal(supervisorInitialDraft{Kind: "yarns", Name: "نخ", EditingID: 3, OriginalName: "قدیمی"})
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"kind", "name", "editing_id", "original_name"} {
		if _, ok := fields[key]; !ok {
			t.Fatalf("initial draft JSON is missing %q: %s", key, encoded)
		}
	}
	if len(fields) != 4 {
		t.Fatalf("initial draft JSON should carry only the four draft keys: %s", encoded)
	}
}

func TestSupervisorInitialReadyDraftAllowsWithoutWriting(t *testing.T) {
	application, graph := newCoachInitialFixture(t)
	before := coachInitialRowCounts(t, application)

	// Spaces around kind/name are trimmed, exactly as basic() trims the name it
	// is posted. The trimmed name is the one the handler will store and look up.
	draft := supervisorInitialDraft{Kind: " customers ", Name: "  مشتری جدید جوجو  "}
	evaluation := application.evaluateSupervisorInitial(graph, draft)
	if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("ready initial draft should be ALLOW without findings: %+v", evaluation)
	}
	if evaluation.Operation != "basic_data.create" || evaluation.Surface != "initial" ||
		evaluation.EvaluatorID != "evaluator:coach-initial" || evaluation.WorkflowID != "W-S01" ||
		evaluation.GraphVersion != graph.GraphVersion || evaluation.RuleSetVersion != "jojo-coach-0.1.0" ||
		evaluation.Mode != "coach-readonly" {
		t.Fatalf("initial coach metadata is not graph-grounded: %+v", evaluation)
	}
	for _, ruleID := range []string{"E-002", "G-002", "PILOT-EDIT-001"} {
		if !graph.HasActiveRule(evaluation.EvaluatorID, ruleID) {
			t.Fatalf("initial evaluator should have active rule %s", ruleID)
		}
	}

	graphSteps := graph.StepsForWorkflow("W-S01")
	if len(evaluation.Steps) != 4 || len(graphSteps) != 4 {
		t.Fatalf("initial steps=%+v want the four graph steps=%+v", evaluation.Steps, graphSteps)
	}
	for i, step := range graphSteps {
		if evaluation.Steps[i].Key != step.Key || evaluation.Steps[i].Label != step.Label {
			t.Fatalf("step %d=%+v does not match graph step %+v", i, evaluation.Steps[i], step)
		}
	}
	wantKeys := []string{"draft_fields", "kind_valid", "name_unique", "ready"}
	for i, key := range wantKeys {
		if evaluation.Steps[i].Key != key {
			t.Fatalf("initial step %d key=%q want %q: %+v", i, evaluation.Steps[i].Key, key, evaluation.Steps)
		}
	}
	if got, want := coachInitialStepStates(evaluation), "done,done,done,current"; got != want {
		t.Fatalf("ready initial step states=%s, want %s: %+v", got, want, evaluation.Steps)
	}
	requireCoachInitialDoneStepsHaveEvidence(t, evaluation)
	if ready := coachInitialStep(t, evaluation, "ready"); ready.State != "current" || strings.TrimSpace(ready.Evidence) == "" {
		t.Fatalf("ready step should be current with evidence: %+v", ready)
	}
	fields := coachInitialStep(t, evaluation, "draft_fields")
	if !strings.Contains(fields.Evidence, "fields=complete") ||
		!strings.Contains(fields.Evidence, "kind=customers") ||
		!strings.Contains(fields.Evidence, "name=مشتری جدید جوجو") {
		t.Fatalf("draft_fields evidence should show the trimmed kind and name: %q", fields.Evidence)
	}
	kind := coachInitialStep(t, evaluation, "kind_valid")
	if !strings.Contains(kind.Evidence, "kind=customers") || !strings.Contains(kind.Evidence, "allowed=true") {
		t.Fatalf("kind_valid evidence should show the verified kind: %q", kind.Evidence)
	}
	unique := coachInitialStep(t, evaluation, "name_unique")
	if !strings.Contains(unique.Evidence, "kind=customers") ||
		!strings.Contains(unique.Evidence, "name=مشتری جدید جوجو") ||
		!strings.Contains(unique.Evidence, "unique=true") {
		t.Fatalf("name_unique evidence should show the checked kind, name and result: %q", unique.Evidence)
	}

	// A whitespace-only original_name carries no row identity, so it is not an
	// edit marker. A second add of a different, free name is still ALLOW.
	second := application.evaluateSupervisorInitial(graph, supervisorInitialDraft{
		Kind: "customers", Name: "مشتری دیگر جوجو", OriginalName: "   ",
	})
	if !second.Success || second.GlobalStatus != "ALLOW" || len(second.Findings) != 0 {
		t.Fatalf("whitespace-only original_name should not turn an add into an edit: %+v", second)
	}

	requireCoachInitialRowsUnchanged(t, application, before)
	var stored int
	if err := application.queryRow(`SELECT COUNT(*) FROM mosh_name WHERE name_mosh=?`, "مشتری جدید جوجو").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != 0 {
		t.Fatalf("initial evaluator stored %d rows for %q", stored, "مشتری جدید جوجو")
	}
}

func TestSupervisorInitialAcceptsEveryKindOfferedByBasicData(t *testing.T) {
	application, graph := newCoachInitialFixture(t)
	before := coachInitialRowCounts(t, application)

	// App.jsx basicDefs, the only kinds BasicDataManager offers for adding.
	kinds := []string{
		"customers", "yarns", "fabrics", "warpers", "beams", "tiers", "operators",
		"drivers", "costs", "weavers", "serviceTypes", "spareParts", "labelHeaders",
	}
	for _, kind := range kinds {
		if _, _, _, ok := basicMap(kind); !ok {
			t.Fatalf("kind %q is offered by App.jsx but unknown to basicMap", kind)
		}
		name := fmt.Sprintf("مورد آزمایشی جوجو-%s", kind)
		evaluation := application.evaluateSupervisorInitial(graph, supervisorInitialDraft{Kind: kind, Name: name})
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("new %s item should be ALLOW without findings: %+v", kind, evaluation)
		}
		if got, want := coachInitialStepStates(evaluation), "done,done,done,current"; got != want {
			t.Fatalf("%s step states=%s, want %s: %+v", kind, got, want, evaluation.Steps)
		}
		requireCoachInitialDoneStepsHaveEvidence(t, evaluation)
		verified := coachInitialStep(t, evaluation, "kind_valid")
		if !strings.Contains(verified.Evidence, "kind="+kind) || !strings.Contains(verified.Evidence, "allowed=true") {
			t.Fatalf("%s kind evidence=%q", kind, verified.Evidence)
		}
		unique := coachInitialStep(t, evaluation, "name_unique")
		if !strings.Contains(unique.Evidence, "unique=true") {
			t.Fatalf("%s uniqueness evidence=%q", kind, unique.Evidence)
		}
	}
	requireCoachInitialRowsUnchanged(t, application, before)
}

func TestSupervisorInitialGuidesMissingDraftFields(t *testing.T) {
	application, graph := newCoachInitialFixture(t)
	before := coachInitialRowCounts(t, application)

	cases := []struct {
		name        string
		kind        string
		draftName   string
		wantMissing string
	}{
		{"empty draft", "", "", "نوع اطلاعات اولیه، نام"},
		{"whitespace only", " \t ", "  \n ", "نوع اطلاعات اولیه، نام"},
		{"kind without name", "customers", "   ", "نام"},
		{"name without kind", "  ", "مشتری جدید جوجو", "نوع اطلاعات اولیه"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			evaluation := application.evaluateSupervisorInitial(graph, supervisorInitialDraft{Kind: tc.kind, Name: tc.draftName})
			if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" {
				t.Fatalf("incomplete initial draft status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
			}
			if len(evaluation.Findings) != 1 {
				t.Fatalf("incomplete initial draft should have one finding: %+v", evaluation.Findings)
			}
			finding := requireCoachInitialFinding(t, graph, evaluation, "E-002")
			if finding.Decision != "GUIDE" || finding.ReasonCode != "DRAFT_INCOMPLETE" {
				t.Fatalf("incomplete initial draft finding=%+v", finding)
			}
			if !strings.Contains(finding.Message, "این موارد را کامل کن") || !strings.Contains(finding.Message, tc.wantMissing) {
				t.Fatalf("missing-field message %q should name %q", finding.Message, tc.wantMissing)
			}
			if finding.NextAction == nil || finding.NextAction.Tab != "initial" || finding.NextAction.Field != "form" {
				t.Fatalf("missing-field guidance should point at the initial form: %+v", finding.NextAction)
			}
			if got, want := coachInitialStepStates(evaluation), "current,remaining,remaining,remaining"; got != want {
				t.Fatalf("incomplete step states=%s, want %s: %+v", got, want, evaluation.Steps)
			}
			for _, step := range evaluation.Steps {
				if step.State == "done" || strings.TrimSpace(step.Evidence) != "" {
					t.Fatalf("an incomplete draft must not verify any step: %+v", step)
				}
			}
		})
	}
	requireCoachInitialRowsUnchanged(t, application, before)
}

func TestSupervisorInitialGuidesInvalidKind(t *testing.T) {
	application, graph := newCoachInitialFixture(t)
	before := coachInitialRowCounts(t, application)

	for _, kind := range []string{"unknown", "Customers", "customer", "customers/yarns", "service_types"} {
		t.Run(kind, func(t *testing.T) {
			evaluation := application.evaluateSupervisorInitial(graph, supervisorInitialDraft{Kind: kind, Name: "نام آزمایشی جوجو"})
			if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" {
				t.Fatalf("invalid kind %q status=%s findings=%+v", kind, evaluation.GlobalStatus, evaluation.Findings)
			}
			if len(evaluation.Findings) != 1 {
				t.Fatalf("invalid kind %q should have one finding: %+v", kind, evaluation.Findings)
			}
			finding := requireCoachInitialFinding(t, graph, evaluation, "E-002")
			if finding.Decision != "GUIDE" || finding.ReasonCode != "INVALID_KIND" {
				t.Fatalf("invalid kind %q finding=%+v", kind, finding)
			}
			if finding.NextAction == nil || finding.NextAction.Tab != "initial" || finding.NextAction.Field != "kind" {
				t.Fatalf("invalid kind guidance should point at the kind field: %+v", finding.NextAction)
			}
			if got, want := coachInitialStepStates(evaluation), "done,current,remaining,remaining"; got != want {
				t.Fatalf("invalid kind step states=%s, want %s: %+v", got, want, evaluation.Steps)
			}
			fields := coachInitialStep(t, evaluation, "draft_fields")
			if fields.State != "done" || !strings.Contains(fields.Evidence, "fields=complete") ||
				!strings.Contains(fields.Evidence, "name=نام آزمایشی جوجو") {
				t.Fatalf("draft_fields should only record present fields: %+v", fields)
			}
			kindStep := coachInitialStep(t, evaluation, "kind_valid")
			if kindStep.State != "current" || strings.TrimSpace(kindStep.Evidence) != "" {
				t.Fatalf("invalid kind must not be marked valid: %+v", kindStep)
			}
			requireCoachInitialDoneStepsHaveEvidence(t, evaluation)
		})
	}
	requireCoachInitialRowsUnchanged(t, application, before)
}

func TestSupervisorInitialGuidesDuplicateSameKindName(t *testing.T) {
	application, graph := newCoachInitialFixture(t)
	const existing = "مشتری تکراری جوجو"
	if _, err := application.exec(`INSERT INTO mosh_name (name_mosh) VALUES (?)`, existing); err != nil {
		t.Fatal(err)
	}
	const mixedCase = "Jojo Mixed Case"
	if _, err := application.exec(`INSERT INTO kala_name (name_kala_name) VALUES (?)`, mixedCase); err != nil {
		t.Fatal(err)
	}
	before := coachInitialRowCounts(t, application)

	// The handler trims before its exact-name lookup, so padded input still
	// finds the stored row.
	evaluation := application.evaluateSupervisorInitial(graph, supervisorInitialDraft{
		Kind: "customers", Name: "  " + existing + " \t",
	})
	if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" {
		t.Fatalf("duplicate initial name status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if len(evaluation.Findings) != 1 {
		t.Fatalf("duplicate initial name should have one finding: %+v", evaluation.Findings)
	}
	finding := requireCoachInitialFinding(t, graph, evaluation, "E-002")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "DUPLICATE_NAME" {
		t.Fatalf("duplicate initial name finding=%+v", finding)
	}
	if !strings.Contains(finding.Message, existing) {
		t.Fatalf("duplicate message %q should name the existing value", finding.Message)
	}
	if finding.NextAction == nil || finding.NextAction.Tab != "initial" || finding.NextAction.Field != "name" {
		t.Fatalf("duplicate guidance should point at the name field: %+v", finding.NextAction)
	}
	if got, want := coachInitialStepStates(evaluation), "done,done,current,remaining"; got != want {
		t.Fatalf("duplicate step states=%s, want %s: %+v", got, want, evaluation.Steps)
	}
	if unique := coachInitialStep(t, evaluation, "name_unique"); unique.State != "current" || strings.TrimSpace(unique.Evidence) != "" {
		t.Fatalf("duplicate name must not be marked unique: %+v", unique)
	}
	requireCoachInitialDoneStepsHaveEvidence(t, evaluation)

	// Uniqueness is per kind: the same text is free in another list.
	otherKind := application.evaluateSupervisorInitial(graph, supervisorInitialDraft{Kind: "yarns", Name: existing})
	if !otherKind.Success || otherKind.GlobalStatus != "ALLOW" || len(otherKind.Findings) != 0 {
		t.Fatalf("same name in another kind should be ALLOW: %+v", otherKind)
	}

	// basic() looks up with `name=?`, which is case-sensitive on the default
	// SQLite/PostgreSQL collations, so a different case is a different name.
	lower := application.evaluateSupervisorInitial(graph, supervisorInitialDraft{Kind: "fabrics", Name: "jojo mixed case"})
	if !lower.Success || lower.GlobalStatus != "ALLOW" || len(lower.Findings) != 0 {
		t.Fatalf("a name differing only in case is not the handler's duplicate: %+v", lower)
	}

	requireCoachInitialRowsUnchanged(t, application, before)
	var stored int
	if err := application.queryRow(`SELECT COUNT(*) FROM mosh_name WHERE name_mosh=?`, existing).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != 1 {
		t.Fatalf("duplicate guidance changed the %q rows: count=%d", existing, stored)
	}
}

func TestSupervisorInitialGuidesArchivedDuplicateWithoutRestoringIt(t *testing.T) {
	application, graph := newCoachInitialFixture(t)
	const archived = "نخ بایگانی‌شدهٔ جوجو"
	if _, err := application.exec(`INSERT INTO nakh_name (name_nakh_name, is_active) VALUES (?, 0)`, archived); err != nil {
		t.Fatal(err)
	}
	before := coachInitialRowCounts(t, application)

	// basic()'s POST lookup reads archived rows too: posting this name would
	// restore the same option (is_active=1) rather than create a new one, so
	// the coach still guides it as an existing name and never restores it.
	evaluation := application.evaluateSupervisorInitial(graph, supervisorInitialDraft{Kind: "yarns", Name: archived})
	if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" {
		t.Fatalf("archived duplicate status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if len(evaluation.Findings) != 1 {
		t.Fatalf("archived duplicate should have one finding: %+v", evaluation.Findings)
	}
	finding := requireCoachInitialFinding(t, graph, evaluation, "E-002")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "DUPLICATE_NAME" {
		t.Fatalf("archived duplicate finding=%+v", finding)
	}
	if !strings.Contains(finding.Message, "بایگانی") {
		t.Fatalf("archived duplicate message %q should explain the restore behaviour", finding.Message)
	}
	if finding.NextAction == nil || finding.NextAction.Tab != "initial" || finding.NextAction.Field != "name" {
		t.Fatalf("archived duplicate guidance should point at the name field: %+v", finding.NextAction)
	}
	if got, want := coachInitialStepStates(evaluation), "done,done,current,remaining"; got != want {
		t.Fatalf("archived duplicate step states=%s, want %s: %+v", got, want, evaluation.Steps)
	}
	requireCoachInitialDoneStepsHaveEvidence(t, evaluation)

	requireCoachInitialRowsUnchanged(t, application, before)
	var active int
	if err := application.queryRow(`SELECT is_active FROM nakh_name WHERE name_nakh_name=?`, archived).Scan(&active); err != nil {
		t.Fatal(err)
	}
	if active != 0 {
		t.Fatalf("initial evaluator restored archived name %q: is_active=%d", archived, active)
	}
}

func TestSupervisorInitialEditingIsUnknownWithoutReadingDatabase(t *testing.T) {
	cases := []struct {
		name  string
		draft supervisorInitialDraft
	}{
		{"editing id", supervisorInitialDraft{Kind: "customers", Name: "مشتری جدید جوجو", EditingID: 42}},
		{"original name", supervisorInitialDraft{Kind: "customers", Name: "مشتری جدید جوجو", OriginalName: "مشتری قدیمی جوجو"}},
		{"both edit markers", supervisorInitialDraft{Kind: "customers", Name: "مشتری جدید جوجو", EditingID: 9, OriginalName: "مشتری قدیمی جوجو"}},
		{"editing id without fields", supervisorInitialDraft{EditingID: 3}},
		{"original name without fields", supervisorInitialDraft{OriginalName: "نام قدیمی جوجو"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			application, graph := newCoachInitialFixture(t)
			before := coachInitialRowCounts(t, application)
			evaluation := application.evaluateSupervisorInitial(graph, tc.draft)
			requireCoachInitialEditUnknown(t, graph, evaluation)
			requireCoachInitialRowsUnchanged(t, application, before)
		})
	}

	t.Run("edit with closed database", func(t *testing.T) {
		application, graph := newCoachInitialFixture(t)
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := application.evaluateSupervisorInitial(graph, supervisorInitialDraft{
			Kind: "customers", Name: "مشتری جدید جوجو", EditingID: 42,
		})
		requireCoachInitialEditUnknown(t, graph, evaluation)
	})

	t.Run("original name with closed database", func(t *testing.T) {
		application, graph := newCoachInitialFixture(t)
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := application.evaluateSupervisorInitial(graph, supervisorInitialDraft{
			Kind: "customers", Name: "مشتری جدید جوجو", OriginalName: "مشتری قدیمی جوجو",
		})
		requireCoachInitialEditUnknown(t, graph, evaluation)
	})
}

func TestSupervisorInitialDatabaseErrorsBecomeUnknown(t *testing.T) {
	t.Run("closed database", func(t *testing.T) {
		application, graph := newCoachInitialFixture(t)
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := application.evaluateSupervisorInitial(graph, supervisorInitialDraft{
			Kind: "customers", Name: "مشتری بدون پایگاه داده",
		})
		requireCoachInitialUnknown(t, graph, evaluation)
		if got, want := coachInitialStepStates(evaluation), "done,done,current,remaining"; got != want {
			t.Fatalf("closed database step states=%s, want %s: %+v", got, want, evaluation.Steps)
		}
		requireCoachInitialDoneStepsHaveEvidence(t, evaluation)
		if unique := coachInitialStep(t, evaluation, "name_unique"); unique.State != "current" || strings.TrimSpace(unique.Evidence) != "" {
			t.Fatalf("unreadable name must not be marked unique: %+v", unique)
		}
	})

	t.Run("missing customers table", func(t *testing.T) {
		application, graph := newCoachInitialFixture(t)
		if _, err := application.exec(`DROP TABLE mosh_name`); err != nil {
			t.Fatal(err)
		}
		evaluation := application.evaluateSupervisorInitial(graph, supervisorInitialDraft{
			Kind: "customers", Name: "مشتری بدون جدول",
		})
		requireCoachInitialUnknown(t, graph, evaluation)
		if got, want := coachInitialStepStates(evaluation), "done,done,current,remaining"; got != want {
			t.Fatalf("missing-table step states=%s, want %s: %+v", got, want, evaluation.Steps)
		}
		requireCoachInitialDoneStepsHaveEvidence(t, evaluation)
	})

	t.Run("missing label headers table", func(t *testing.T) {
		application, graph := newCoachInitialFixture(t)
		if _, err := application.exec(`DROP TABLE label_header_name`); err != nil {
			t.Fatal(err)
		}
		evaluation := application.evaluateSupervisorInitial(graph, supervisorInitialDraft{
			Kind: "labelHeaders", Name: "عنوان لیبل بدون جدول",
		})
		requireCoachInitialUnknown(t, graph, evaluation)
		if got, want := coachInitialStepStates(evaluation), "done,done,current,remaining"; got != want {
			t.Fatalf("missing-label-table step states=%s, want %s: %+v", got, want, evaluation.Steps)
		}
		requireCoachInitialDoneStepsHaveEvidence(t, evaluation)
	})
}
