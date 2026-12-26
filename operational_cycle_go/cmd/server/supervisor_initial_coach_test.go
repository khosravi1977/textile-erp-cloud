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

func requireCoachInitialEditAllowed(t *testing.T, evaluation supervisorEvaluation, kind string, editID int64, oldName, name string) {
	t.Helper()
	if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("ready rename draft should be ALLOW without findings: %+v", evaluation)
	}
	if evaluation.Operation != "basic_data.update" || evaluation.Surface != "initial" ||
		evaluation.EvaluatorID != "evaluator:coach-initial" || evaluation.WorkflowID != "W-S01" ||
		evaluation.Mode != "coach-readonly" {
		t.Fatalf("rename coach metadata/operation is not the initial update evaluation: %+v", evaluation)
	}
	if got, want := coachInitialStepStates(evaluation), "done,done,done,current"; got != want {
		t.Fatalf("rename step states=%s, want %s: %+v", got, want, evaluation.Steps)
	}
	requireCoachInitialDoneStepsHaveEvidence(t, evaluation)
	fields := coachInitialStep(t, evaluation, "draft_fields")
	for _, want := range []string{"fields=complete", "kind=" + kind, "name=" + name, fmt.Sprintf("edit_id=%d", editID)} {
		if !strings.Contains(fields.Evidence, want) {
			t.Fatalf("rename draft_fields evidence %q should contain %q", fields.Evidence, want)
		}
	}
	unique := coachInitialStep(t, evaluation, "name_unique")
	for _, want := range []string{"kind=" + kind, fmt.Sprintf("edit_id=%d", editID), "old_name=" + oldName, "name=" + name, "unique=true"} {
		if !strings.Contains(unique.Evidence, want) {
			t.Fatalf("rename name_unique evidence %q should contain %q", unique.Evidence, want)
		}
	}
	for _, want := range []string{"نام", "مرتبط", "cascade", "سرور"} {
		if !strings.Contains(evaluation.Summary, want) {
			t.Fatalf("ALLOW rename summary %q should carry the related-record caution (%q)", evaluation.Summary, want)
		}
	}
	if _, ok := coachFindingByRule(evaluation, "PILOT-EDIT-001"); ok {
		t.Fatalf("supported rename must not be reported as unsupported: %+v", evaluation.Findings)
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

func TestSupervisorInitialEditRenamesWithoutWriting(t *testing.T) {
	application, graph := newCoachInitialFixture(t)
	const oldName = "مشتری قدیمی آزمایش ویرایش جوجو"
	const newName = "مشتری جدید آزمایش ویرایش جوجو"
	result, err := application.exec(`INSERT INTO mosh_name (name_mosh) VALUES (?)`, oldName)
	if err != nil {
		t.Fatal(err)
	}
	editID, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	before := coachInitialRowCounts(t, application)

	draft := supervisorInitialDraft{
		Kind: " customers ", Name: "  " + newName + " \t", EditingID: editID, OriginalName: oldName,
	}
	evaluation := application.evaluateSupervisorInitial(graph, draft)
	requireCoachInitialEditAllowed(t, evaluation, "customers", editID, oldName, newName)

	// original_name is only the edit marker. basic()'s PUT ignores it, so a
	// stale label from the opened form cannot change which id is updated or
	// block an otherwise valid rename.
	stale := application.evaluateSupervisorInitial(graph, supervisorInitialDraft{
		Kind: "customers", Name: newName, EditingID: editID, OriginalName: "نام قدیمی نادرست",
	})
	requireCoachInitialEditAllowed(t, stale, "customers", editID, oldName, newName)

	// The collision query excludes the row's own id, so saving the current
	// name is the handler's accepted no-op.
	noop := application.evaluateSupervisorInitial(graph, supervisorInitialDraft{
		Kind: "customers", Name: " " + oldName + " ", EditingID: editID, OriginalName: oldName,
	})
	requireCoachInitialEditAllowed(t, noop, "customers", editID, oldName, oldName)

	requireCoachInitialRowsUnchanged(t, application, before)
	var storedName string
	if err := application.queryRow(`SELECT name_mosh FROM mosh_name WHERE id_mosh_name=?`, editID).Scan(&storedName); err != nil {
		t.Fatal(err)
	}
	if storedName != oldName {
		t.Fatalf("rename evaluator changed the row name: got %q want %q", storedName, oldName)
	}
	var oldCount, newCount int
	if err := application.queryRow(`SELECT COUNT(*) FROM mosh_name WHERE name_mosh=?`, oldName).Scan(&oldCount); err != nil {
		t.Fatal(err)
	}
	if err := application.queryRow(`SELECT COUNT(*) FROM mosh_name WHERE name_mosh=?`, newName).Scan(&newCount); err != nil {
		t.Fatal(err)
	}
	if oldCount != 1 || newCount != 0 {
		t.Fatalf("rename evaluator wrote/cascaded names: old=%d new=%d", oldCount, newCount)
	}
}

func TestSupervisorInitialEditAcceptsEveryKindOfferedByBasicData(t *testing.T) {
	application, graph := newCoachInitialFixture(t)
	kinds := []string{
		"customers", "yarns", "fabrics", "warpers", "beams", "tiers", "operators",
		"drivers", "costs", "weavers", "serviceTypes", "spareParts", "labelHeaders",
	}
	type editFixture struct {
		kind, oldName, newName string
		id                     int64
	}
	fixtures := make([]editFixture, 0, len(kinds))
	for _, kind := range kinds {
		table, idCol, nameCol, ok := basicMap(kind)
		if !ok {
			t.Fatalf("kind %q is offered by App.jsx but unknown to basicMap", kind)
		}
		oldName := "مورد قدیمی ویرایش جوجو-" + kind
		newName := "مورد جدید ویرایش جوجو-" + kind
		id := insertCoachLookup(t, application, table, idCol, nameCol, oldName)
		fixtures = append(fixtures, editFixture{kind: kind, oldName: oldName, newName: newName, id: id})
	}
	before := coachInitialRowCounts(t, application)

	for _, fixture := range fixtures {
		table, idCol, nameCol, _ := basicMap(fixture.kind)
		evaluation := application.evaluateSupervisorInitial(graph, supervisorInitialDraft{
			Kind: fixture.kind, Name: " " + fixture.newName + " ", EditingID: fixture.id, OriginalName: fixture.oldName,
		})
		requireCoachInitialEditAllowed(t, evaluation, fixture.kind, fixture.id, fixture.oldName, fixture.newName)

		var stored string
		query := fmt.Sprintf("SELECT %s FROM %s WHERE %s=?", quoteIdent(nameCol), quoteIdent(table), quoteIdent(idCol))
		if err := application.queryRow(query, fixture.id).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		if stored != fixture.oldName {
			t.Fatalf("rename evaluator changed %s row %d: got %q want %q", fixture.kind, fixture.id, stored, fixture.oldName)
		}
	}
	requireCoachInitialRowsUnchanged(t, application, before)
}

func TestSupervisorInitialEditGuidesMissingOrArchivedRow(t *testing.T) {
	t.Run("missing row", func(t *testing.T) {
		application, graph := newCoachInitialFixture(t)
		const missingID int64 = 987654321
		before := coachInitialRowCounts(t, application)
		evaluation := application.evaluateSupervisorInitial(graph, supervisorInitialDraft{
			Kind: "customers", Name: "نام آزاد برای ردیف ناموجود جوجو", EditingID: missingID, OriginalName: "نام قبلی ردیف ناموجود",
		})
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "basic_data.update" {
			t.Fatalf("missing edit row should be a GUIDE update: %+v", evaluation)
		}
		if len(evaluation.Findings) != 1 {
			t.Fatalf("missing edit row should have one finding: %+v", evaluation.Findings)
		}
		finding := requireCoachInitialFinding(t, graph, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "NOT_FOUND" ||
			!strings.Contains(finding.Message, fmt.Sprintf("%d", missingID)) {
			t.Fatalf("missing edit row finding=%+v", finding)
		}
		if finding.NextAction == nil || finding.NextAction.Tab != "initial" || finding.NextAction.Field != "editing_id" {
			t.Fatalf("missing edit row guidance should point at refreshing the initial list: %+v", finding.NextAction)
		}
		if finding.Numbers == nil || finding.Numbers["edit_id"] != float64(missingID) {
			t.Fatalf("missing edit row should retain the checked id as a number: %+v", finding.Numbers)
		}
		if got, want := coachInitialStepStates(evaluation), "done,done,current,remaining"; got != want {
			t.Fatalf("missing edit row step states=%s, want %s: %+v", got, want, evaluation.Steps)
		}
		if unique := coachInitialStep(t, evaluation, "name_unique"); unique.State != "current" || strings.TrimSpace(unique.Evidence) != "" {
			t.Fatalf("missing edit row must not be marked unique: %+v", unique)
		}
		requireCoachInitialDoneStepsHaveEvidence(t, evaluation)
		requireCoachInitialRowsUnchanged(t, application, before)
	})

	t.Run("archived row", func(t *testing.T) {
		application, graph := newCoachInitialFixture(t)
		const archivedName = "مشتری بایگانی‌شدهٔ در حال ویرایش جوجو"
		result, err := application.exec(`INSERT INTO mosh_name (name_mosh, is_active) VALUES (?, 0)`, archivedName)
		if err != nil {
			t.Fatal(err)
		}
		editID, err := result.LastInsertId()
		if err != nil {
			t.Fatal(err)
		}
		before := coachInitialRowCounts(t, application)
		evaluation := application.evaluateSupervisorInitial(graph, supervisorInitialDraft{
			Kind: "customers", Name: "نام جدید برای ردیف بایگانی‌شدهٔ جوجو", EditingID: editID, OriginalName: archivedName,
		})
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "basic_data.update" || len(evaluation.Findings) != 1 {
			t.Fatalf("archived edit row should be a GUIDE update with one finding: %+v", evaluation)
		}
		finding := requireCoachInitialFinding(t, graph, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "NOT_FOUND" {
			t.Fatalf("archived edit row finding=%+v", finding)
		}
		if got, want := coachInitialStepStates(evaluation), "done,done,current,remaining"; got != want {
			t.Fatalf("archived edit row step states=%s, want %s: %+v", got, want, evaluation.Steps)
		}
		requireCoachInitialRowsUnchanged(t, application, before)
		var storedName string
		var active int
		if err := application.queryRow(`SELECT name_mosh, is_active FROM mosh_name WHERE id_mosh_name=?`, editID).Scan(&storedName, &active); err != nil {
			t.Fatal(err)
		}
		if storedName != archivedName || active != 0 {
			t.Fatalf("archived edit row was changed/restored: name=%q active=%d", storedName, active)
		}
	})
}

func TestSupervisorInitialEditGuidesIncompleteDraft(t *testing.T) {
	cases := []struct {
		name        string
		draft       supervisorInitialDraft
		wantMissing string
	}{
		{"missing name", supervisorInitialDraft{Kind: "customers", EditingID: 7, OriginalName: "نام قدیمی جوجو"}, "نام"},
		{"missing kind", supervisorInitialDraft{Name: "مشتری جدید جوجو", EditingID: 7, OriginalName: "نام قدیمی جوجو"}, "نوع اطلاعات اولیه"},
		{"editing id without kind or name", supervisorInitialDraft{EditingID: 3}, "نوع اطلاعات اولیه، نام"},
		{"original name without editing id", supervisorInitialDraft{Kind: "customers", Name: "مشتری جدید جوجو", OriginalName: "نام قدیمی جوجو"}, "شناسهٔ گزینه برای ویرایش"},
		{"original name only", supervisorInitialDraft{OriginalName: "نام قدیمی جوجو"}, "نوع اطلاعات اولیه، شناسهٔ گزینه برای ویرایش، نام"},
		{"negative editing id with original name", supervisorInitialDraft{Kind: "customers", Name: "مشتری جدید جوجو", EditingID: -2, OriginalName: "نام قدیمی جوجو"}, "شناسهٔ گزینه برای ویرایش"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			application, graph := newCoachInitialFixture(t)
			before := coachInitialRowCounts(t, application)
			evaluation := application.evaluateSupervisorInitial(graph, tc.draft)
			if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "basic_data.update" || len(evaluation.Findings) != 1 {
				t.Fatalf("incomplete edit draft should be a GUIDE update with one finding: %+v", evaluation)
			}
			finding := requireCoachInitialFinding(t, graph, evaluation, "E-002")
			if finding.Decision != "GUIDE" || finding.ReasonCode != "DRAFT_INCOMPLETE" ||
				!strings.Contains(finding.Message, "ویرایش نام") || !strings.Contains(finding.Message, tc.wantMissing) {
				t.Fatalf("incomplete edit finding %+v should name %q", finding, tc.wantMissing)
			}
			if finding.NextAction == nil || finding.NextAction.Tab != "initial" || finding.NextAction.Field != "form" {
				t.Fatalf("incomplete edit guidance should point at the initial form: %+v", finding.NextAction)
			}
			if got, want := coachInitialStepStates(evaluation), "current,remaining,remaining,remaining"; got != want {
				t.Fatalf("incomplete edit step states=%s, want %s: %+v", got, want, evaluation.Steps)
			}
			for _, step := range evaluation.Steps {
				if step.State == "done" || strings.TrimSpace(step.Evidence) != "" {
					t.Fatalf("an incomplete edit must not verify any step: %+v", step)
				}
			}
			requireCoachInitialRowsUnchanged(t, application, before)
		})
	}

	t.Run("original name only does not read a closed database", func(t *testing.T) {
		application, graph := newCoachInitialFixture(t)
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := application.evaluateSupervisorInitial(graph, supervisorInitialDraft{
			Kind: "customers", Name: "مشتری جدید بدون شناسهٔ ویرایش", OriginalName: "نام قدیمی بدون شناسه",
		})
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "basic_data.update" || len(evaluation.Findings) != 1 {
			t.Fatalf("original_name-only draft should be incomplete without a database read: %+v", evaluation)
		}
		finding := requireCoachInitialFinding(t, graph, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "DRAFT_INCOMPLETE" ||
			!strings.Contains(finding.Message, "شناسهٔ گزینه برای ویرایش") {
			t.Fatalf("original_name-only draft should ask for an editing id: %+v", finding)
		}
		if _, ok := coachFindingByRule(evaluation, "G-002"); ok {
			t.Fatalf("original_name-only draft must not reach or report a database read: %+v", evaluation.Findings)
		}
	})
}

func TestSupervisorInitialEditGuidesInvalidKind(t *testing.T) {
	application, graph := newCoachInitialFixture(t)
	before := coachInitialRowCounts(t, application)
	for _, kind := range []string{"unknown", "Customers", "customer", "customers/yarns", "service_types"} {
		t.Run(kind, func(t *testing.T) {
			evaluation := application.evaluateSupervisorInitial(graph, supervisorInitialDraft{
				Kind: kind, Name: "مشتری جدید برای نوع نامعتبر جوجو", EditingID: 777, OriginalName: "نام قدیمی جوجو",
			})
			if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "basic_data.update" || len(evaluation.Findings) != 1 {
				t.Fatalf("invalid edit kind %q should be a GUIDE update with one finding: %+v", kind, evaluation)
			}
			finding := requireCoachInitialFinding(t, graph, evaluation, "E-002")
			if finding.Decision != "GUIDE" || finding.ReasonCode != "INVALID_KIND" {
				t.Fatalf("invalid edit kind %q finding=%+v", kind, finding)
			}
			if finding.NextAction == nil || finding.NextAction.Tab != "initial" || finding.NextAction.Field != "kind" {
				t.Fatalf("invalid edit kind guidance should point at the kind field: %+v", finding.NextAction)
			}
			if got, want := coachInitialStepStates(evaluation), "done,current,remaining,remaining"; got != want {
				t.Fatalf("invalid edit kind step states=%s, want %s: %+v", got, want, evaluation.Steps)
			}
			fields := coachInitialStep(t, evaluation, "draft_fields")
			if fields.State != "done" || !strings.Contains(fields.Evidence, "fields=complete") ||
				!strings.Contains(fields.Evidence, "edit_id=777") || !strings.Contains(fields.Evidence, "name=مشتری جدید برای نوع نامعتبر جوجو") {
				t.Fatalf("invalid edit draft_fields should record the edit id and trimmed fields: %+v", fields)
			}
			kindStep := coachInitialStep(t, evaluation, "kind_valid")
			if kindStep.State != "current" || strings.TrimSpace(kindStep.Evidence) != "" {
				t.Fatalf("invalid edit kind must not be marked valid: %+v", kindStep)
			}
			requireCoachInitialDoneStepsHaveEvidence(t, evaluation)
		})
	}
	requireCoachInitialRowsUnchanged(t, application, before)
}

func TestSupervisorInitialEditGuidesDuplicateNameExcludingCurrent(t *testing.T) {
	application, graph := newCoachInitialFixture(t)
	const targetName = "مشتری هدف بررسی تداخل نام جوجو"
	const otherName = "مشتری دیگر با نام تکراری جوجو"
	const archivedOtherName = "مشتری تکراری بایگانی‌شدهٔ جوجو"
	const otherKindName = "نام آزاد همین نوع اما ثبت‌شده در نخ جوجو"
	targetID := insertCoachLookup(t, application, "mosh_name", "id_mosh_name", "name_mosh", targetName)
	insertCoachLookup(t, application, "mosh_name", "id_mosh_name", "name_mosh", otherName)
	if _, err := application.exec(`INSERT INTO mosh_name (name_mosh, is_active) VALUES (?, 0)`, archivedOtherName); err != nil {
		t.Fatal(err)
	}
	insertCoachLookup(t, application, "nakh_name", "id_nakh_name", "name_nakh_name", otherKindName)
	before := coachInitialRowCounts(t, application)

	for _, tc := range []struct {
		name      string
		draftName string
	}{
		{"active other row", "  " + otherName + " \t"},
		{"archived other row", archivedOtherName},
	} {
		t.Run(tc.name, func(t *testing.T) {
			evaluation := application.evaluateSupervisorInitial(graph, supervisorInitialDraft{
				Kind: "customers", Name: tc.draftName, EditingID: targetID, OriginalName: targetName,
			})
			if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "basic_data.update" || len(evaluation.Findings) != 1 {
				t.Fatalf("colliding edit name should be a GUIDE update with one finding: %+v", evaluation)
			}
			finding := requireCoachInitialFinding(t, graph, evaluation, "E-002")
			candidate := strings.TrimSpace(tc.draftName)
			if finding.Decision != "GUIDE" || finding.ReasonCode != "DUPLICATE_NAME" || !strings.Contains(finding.Message, candidate) {
				t.Fatalf("colliding edit name finding=%+v", finding)
			}
			if finding.NextAction == nil || finding.NextAction.Tab != "initial" || finding.NextAction.Field != "name" {
				t.Fatalf("colliding edit guidance should point at the name field: %+v", finding.NextAction)
			}
			if got, want := coachInitialStepStates(evaluation), "done,done,current,remaining"; got != want {
				t.Fatalf("colliding edit step states=%s, want %s: %+v", got, want, evaluation.Steps)
			}
			if unique := coachInitialStep(t, evaluation, "name_unique"); unique.State != "current" || strings.TrimSpace(unique.Evidence) != "" {
				t.Fatalf("colliding edit name must not be marked unique: %+v", unique)
			}
			requireCoachInitialDoneStepsHaveEvidence(t, evaluation)
		})
	}

	// Excluding the current id mirrors PUT: a same-name no-op is not a
	// collision with itself.
	sameName := application.evaluateSupervisorInitial(graph, supervisorInitialDraft{
		Kind: "customers", Name: " " + targetName + " ", EditingID: targetID, OriginalName: targetName,
	})
	requireCoachInitialEditAllowed(t, sameName, "customers", targetID, targetName, targetName)

	// Collision is per kind: a name used in nakh_name is free in mosh_name.
	otherKind := application.evaluateSupervisorInitial(graph, supervisorInitialDraft{
		Kind: "customers", Name: otherKindName, EditingID: targetID, OriginalName: targetName,
	})
	requireCoachInitialEditAllowed(t, otherKind, "customers", targetID, targetName, otherKindName)

	// PUT checks the other-row collision before it looks up the edited row.
	// This missing id with a colliding name is therefore the same GUIDE as the
	// handler's earlier 409, not NOT_FOUND.
	const missingID int64 = 987654322
	missingCollision := application.evaluateSupervisorInitial(graph, supervisorInitialDraft{
		Kind: "customers", Name: " " + otherName + " ", EditingID: missingID, OriginalName: targetName,
	})
	if !missingCollision.Success || missingCollision.GlobalStatus != "GUIDE" || len(missingCollision.Findings) != 1 {
		t.Fatalf("missing-id collision should be one GUIDE finding: %+v", missingCollision)
	}
	collision := requireCoachInitialFinding(t, graph, missingCollision, "E-002")
	if collision.Decision != "GUIDE" || collision.ReasonCode != "DUPLICATE_NAME" {
		t.Fatalf("PUT checks the name collision before row existence; got=%+v", collision)
	}

	requireCoachInitialRowsUnchanged(t, application, before)
	var storedTarget, storedOther string
	var archivedActive int
	if err := application.queryRow(`SELECT name_mosh FROM mosh_name WHERE id_mosh_name=?`, targetID).Scan(&storedTarget); err != nil {
		t.Fatal(err)
	}
	if err := application.queryRow(`SELECT name_mosh FROM mosh_name WHERE name_mosh=?`, otherName).Scan(&storedOther); err != nil {
		t.Fatal(err)
	}
	if err := application.queryRow(`SELECT is_active FROM mosh_name WHERE name_mosh=?`, archivedOtherName).Scan(&archivedActive); err != nil {
		t.Fatal(err)
	}
	if storedTarget != targetName || storedOther != otherName || archivedActive != 0 {
		t.Fatalf("edit collision checks changed rows: target=%q other=%q archived_active=%d", storedTarget, storedOther, archivedActive)
	}
}

func TestSupervisorInitialEditDatabaseErrorsBecomeUnknown(t *testing.T) {
	t.Run("closed database", func(t *testing.T) {
		application, graph := newCoachInitialFixture(t)
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := application.evaluateSupervisorInitial(graph, supervisorInitialDraft{
			Kind: "customers", Name: "مشتری جدید با پایگاه دادهٔ بسته", EditingID: 42, OriginalName: "مشتری قدیمی جوجو",
		})
		requireCoachInitialUnknown(t, graph, evaluation)
		if evaluation.Operation != "basic_data.update" {
			t.Fatalf("closed-database edit should retain update operation: %+v", evaluation)
		}
		if got, want := coachInitialStepStates(evaluation), "done,done,current,remaining"; got != want {
			t.Fatalf("closed-database edit step states=%s, want %s: %+v", got, want, evaluation.Steps)
		}
		requireCoachInitialDoneStepsHaveEvidence(t, evaluation)
		if unique := coachInitialStep(t, evaluation, "name_unique"); unique.State != "current" || strings.TrimSpace(unique.Evidence) != "" {
			t.Fatalf("unreadable edit name must not be marked unique: %+v", unique)
		}
	})

	t.Run("missing customers table", func(t *testing.T) {
		application, graph := newCoachInitialFixture(t)
		if _, err := application.exec(`DROP TABLE mosh_name`); err != nil {
			t.Fatal(err)
		}
		evaluation := application.evaluateSupervisorInitial(graph, supervisorInitialDraft{
			Kind: "customers", Name: "مشتری جدید بدون جدول", EditingID: 42, OriginalName: "مشتری قدیمی جوجو",
		})
		requireCoachInitialUnknown(t, graph, evaluation)
		if evaluation.Operation != "basic_data.update" {
			t.Fatalf("missing-table edit should retain update operation: %+v", evaluation)
		}
		if got, want := coachInitialStepStates(evaluation), "done,done,current,remaining"; got != want {
			t.Fatalf("missing-table edit step states=%s, want %s: %+v", got, want, evaluation.Steps)
		}
		requireCoachInitialDoneStepsHaveEvidence(t, evaluation)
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
