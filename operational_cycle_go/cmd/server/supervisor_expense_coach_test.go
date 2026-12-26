package main

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"

	"textile-operational-cycle/internal/supervisorgraph"
)

const (
	coachExpenseHazineName   = "برق کارگاه جوجو"
	coachExpenseOperatorName = "ثبت‌کنندهٔ هزینهٔ جوجو"
	coachExpenseWeaverName   = "زیرگروه هزینهٔ جوجو"
	coachExpenseAccountID    = "bank-melli"
	coachExpenseAccountName  = "بانک ملی"
)

// stubCoachExpenseAccounts replaces the financial-accounts lookup for one
// test. SQLite has no financial workspace (GET /api/financial-accounts always
// returns an empty list there), so the SQLite suite supplies the same account
// list shape the real handler would return.
func stubCoachExpenseAccounts(t *testing.T, accounts []supervisorExpenseAccount, err error) {
	t.Helper()
	previous := supervisorExpenseAccountLookup
	supervisorExpenseAccountLookup = func(*app) ([]supervisorExpenseAccount, error) {
		return accounts, err
	}
	t.Cleanup(func() { supervisorExpenseAccountLookup = previous })
}

// useRealCoachExpenseAccountLookup restores the production lookup after a
// previous stubCoachExpenseAccounts call in the same test.
func useRealCoachExpenseAccountLookup(t *testing.T) {
	t.Helper()
	previous := supervisorExpenseAccountLookup
	supervisorExpenseAccountLookup = func(a *app) ([]supervisorExpenseAccount, error) {
		return a.supervisorExpenseWorkspaceAccounts()
	}
	t.Cleanup(func() { supervisorExpenseAccountLookup = previous })
}

func newCoachExpenseFixture(t *testing.T) (*app, *supervisorgraph.Graph, supervisorExpenseDraft) {
	t.Helper()
	application, _, _ := newSupervisorSalonTestApp(t)
	stubCoachExpenseAccounts(t, []supervisorExpenseAccount{{ID: coachExpenseAccountID, Name: coachExpenseAccountName}}, nil)
	hazineID := insertCoachLookup(t, application, "hazine", "id_hazine", "onvan_hazine", coachExpenseHazineName)
	operatorID := insertCoachLookup(t, application, "operator_name", "id_operator", "name_operator", coachExpenseOperatorName)
	weaverID := insertCoachLookup(t, application, "weaver_name", "id_weaver", "name_weaver", coachExpenseWeaverName)
	draft := supervisorExpenseDraft{
		HazineID: hazineID, OperatorID: operatorID, WeaverID: weaverID,
		Mablagh: 1250000, Description: "صورت‌حساب آزمایشی جوجو",
		SanadNo: "EXP-JOJO-1", Tarikh: "۱۴۰۵/۶/۱۵",
		PayAccount: coachExpenseAccountID, PayAccountName: coachExpenseAccountName,
	}
	graph, err := supervisorgraph.Load()
	if err != nil {
		t.Fatal(err)
	}
	return application, graph, draft
}

func coachExpenseRowCounts(t *testing.T, application *app) []int {
	t.Helper()
	tables := []string{"h_rozmare", "hazine", "operator_name", "weaver_name"}
	counts := make([]int, len(tables))
	for i, table := range tables {
		counts[i] = rowCount(t, application, table)
	}
	return counts
}

func requireCoachExpenseRowsUnchanged(t *testing.T, application *app, before []int) {
	t.Helper()
	after := coachExpenseRowCounts(t, application)
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("expense evaluator wrote rows: before=%v after=%v", before, after)
		}
	}
}

func coachExpenseStepStates(evaluation supervisorEvaluation) string {
	states := make([]string, 0, len(evaluation.Steps))
	for _, step := range evaluation.Steps {
		states = append(states, step.State)
	}
	return strings.Join(states, ",")
}

func coachExpenseFindingByReason(evaluation supervisorEvaluation, reasonCode string) (supervisorSalonNumber, bool) {
	for _, finding := range evaluation.Findings {
		if finding.ReasonCode == reasonCode {
			return finding, true
		}
	}
	return supervisorSalonNumber{}, false
}

func requireCoachExpenseFinding(t *testing.T, graph *supervisorgraph.Graph, evaluation supervisorEvaluation, ruleID string) supervisorSalonNumber {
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

func requireCoachExpenseReason(t *testing.T, evaluation supervisorEvaluation, reasonCode string) supervisorSalonNumber {
	t.Helper()
	finding, ok := coachExpenseFindingByReason(evaluation, reasonCode)
	if !ok {
		t.Fatalf("missing finding reason %s: %+v", reasonCode, evaluation.Findings)
	}
	return finding
}

func TestSupervisorExpenseReadyDraftAllowsWithoutWriting(t *testing.T) {
	application, graph, draft := newCoachExpenseFixture(t)
	before := coachExpenseRowCounts(t, application)

	evaluation := application.evaluateSupervisorExpense(graph, draft)
	if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("ready expense draft should be ALLOW without findings: %+v", evaluation)
	}
	if evaluation.Operation != "expense.create" || evaluation.Surface != "expenses" ||
		evaluation.EvaluatorID != "evaluator:coach-expense" || evaluation.WorkflowID != "W-J01" ||
		evaluation.GraphVersion != graph.GraphVersion || evaluation.RuleSetVersion != "jojo-coach-0.1.0" ||
		evaluation.Mode != "coach-readonly" {
		t.Fatalf("expense coach metadata is not graph-grounded: %+v", evaluation)
	}
	graphSteps := graph.StepsForWorkflow("W-J01")
	if len(evaluation.Steps) != 4 || len(graphSteps) != 4 {
		t.Fatalf("expense steps=%+v want the four graph steps=%+v", evaluation.Steps, graphSteps)
	}
	for i, step := range graphSteps {
		if evaluation.Steps[i].Key != step.Key || evaluation.Steps[i].Label != step.Label {
			t.Fatalf("step %d=%+v does not match graph step %+v", i, evaluation.Steps[i], step)
		}
	}
	if states := coachExpenseStepStates(evaluation); states != "done,done,done,current" {
		t.Fatalf("ready expense step states=%s, want done,done,done,current: %+v", states, evaluation.Steps)
	}
	for i := 0; i < 3; i++ {
		if evaluation.Steps[i].State != "done" || evaluation.Steps[i].Evidence == "" {
			t.Fatalf("expense step %s should be done with evidence: %+v", evaluation.Steps[i].Key, evaluation.Steps[i])
		}
	}
	if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, "hazine_id=") ||
		!strings.Contains(evidence, coachExpenseHazineName) || !strings.Contains(evidence, "operator_id=") ||
		!strings.Contains(evidence, coachExpenseOperatorName) {
		t.Fatalf("draft_fields evidence should include the resolved lookups: %q", evidence)
	}
	if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, "tarikh=1405/06/15") {
		t.Fatalf("draft_fields evidence should include the normalised Jalali tarikh: %q", evidence)
	}
	if evidence := evaluation.Steps[1].Evidence; !strings.Contains(evidence, "mablagh=1250000.000") ||
		!strings.Contains(evidence, "pay_account=bank-melli") || !strings.Contains(evidence, coachExpenseAccountName) {
		t.Fatalf("amount_account evidence should include amount and validated account: %q", evidence)
	}
	if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "finance_write=false") {
		t.Fatalf("sync_effect evidence should state that no financial write happens here: %q", evidence)
	}
	// F-003 is the finance-boundary note. It must not block the operational
	// draft, so it is carried in the summary (ALLOW stays ALLOW).
	for _, want := range []string{"WARN", "F-003", "F-002", "مالی", "جوجو"} {
		if !strings.Contains(evaluation.Summary, want) {
			t.Fatalf("ready summary=%q does not carry the finance-boundary reminder %q", evaluation.Summary, want)
		}
	}

	requireCoachExpenseRowsUnchanged(t, application, before)
	var count int
	var total float64
	if err := application.queryRow(`SELECT COUNT(*), COALESCE(SUM(mablagh_h_rozmare),0) FROM h_rozmare`).Scan(&count, &total); err != nil {
		t.Fatal(err)
	}
	if count != 0 || total != 0 {
		t.Fatalf("ready evaluator wrote h_rozmare: count=%d total=%v", count, total)
	}

	// The handler accepts an empty payment account (the financial sync then
	// uses its default account); the coach must not block that.
	withoutAccount := draft
	withoutAccount.PayAccount, withoutAccount.PayAccountName = "", ""
	evaluation = application.evaluateSupervisorExpense(graph, withoutAccount)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("ready draft without pay_account should be ALLOW: %+v", evaluation)
	}
	if !strings.Contains(evaluation.Steps[1].Evidence, "pay_account=not_set") {
		t.Fatalf("amount_account evidence should say the account was not set: %q", evaluation.Steps[1].Evidence)
	}

	// A blank subgroup (weaver_id) is optional in the handler.
	withoutWeaver := draft
	withoutWeaver.WeaverID = 0
	evaluation = application.evaluateSupervisorExpense(graph, withoutWeaver)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("ready draft without weaver_id should be ALLOW: %+v", evaluation)
	}

	// An empty tarikh means "today" in normalizeExpenseTarikh; it is optional.
	withoutTarikh := draft
	withoutTarikh.Tarikh = ""
	evaluation = application.evaluateSupervisorExpense(graph, withoutTarikh)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("ready draft without tarikh should be ALLOW: %+v", evaluation)
	}
	if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, "tarikh=empty->today(") {
		t.Fatalf("draft_fields evidence should show the defaulted tarikh: %q", evidence)
	}

	// Surrounding whitespace in pay_account is ignored, as in the handler.
	spacedAccount := draft
	spacedAccount.PayAccount = "  " + coachExpenseAccountID + "  "
	evaluation = application.evaluateSupervisorExpense(graph, spacedAccount)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("padded pay_account should still match the account list: %+v", evaluation)
	}

	requireCoachExpenseRowsUnchanged(t, application, before)
}

func TestSupervisorExpenseGuidesMissingAndInvalidFields(t *testing.T) {
	application, graph, draft := newCoachExpenseFixture(t)
	before := coachExpenseRowCounts(t, application)

	evaluation := application.evaluateSupervisorExpense(graph, supervisorExpenseDraft{})
	if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
		t.Fatalf("empty draft status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding := requireCoachExpenseReason(t, evaluation, "DRAFT_INCOMPLETE")
	if finding.RuleID != "E-002" || finding.Decision != "GUIDE" ||
		finding.NextAction == nil || finding.NextAction.Tab != "expenses" || finding.NextAction.Field != "form" {
		t.Fatalf("missing fields guidance=%+v", finding)
	}
	for _, want := range []string{"عنوان هزینه", "ثبت‌کننده", "مبلغ"} {
		if !strings.Contains(finding.Message, want) {
			t.Fatalf("missing fields message=%q does not mention %q", finding.Message, want)
		}
	}
	if states := coachExpenseStepStates(evaluation); states != "current,remaining,remaining,remaining" {
		t.Fatalf("empty draft step states=%s: %+v", states, evaluation.Steps)
	}

	missingHazine := draft
	missingHazine.HazineID = 0
	evaluation = application.evaluateSupervisorExpense(graph, missingHazine)
	finding = requireCoachExpenseReason(t, evaluation, "DRAFT_INCOMPLETE")
	if !strings.Contains(finding.Message, "عنوان هزینه") || strings.Contains(finding.Message, "ثبت‌کننده") {
		t.Fatalf("missing hazine guidance=%+v", finding)
	}

	missingOperator := draft
	missingOperator.OperatorID = 0
	evaluation = application.evaluateSupervisorExpense(graph, missingOperator)
	finding = requireCoachExpenseReason(t, evaluation, "DRAFT_INCOMPLETE")
	if !strings.Contains(finding.Message, "ثبت‌کننده") || strings.Contains(finding.Message, "عنوان هزینه") {
		t.Fatalf("missing operator guidance=%+v", finding)
	}

	missingAmount := draft
	missingAmount.Mablagh = 0
	evaluation = application.evaluateSupervisorExpense(graph, missingAmount)
	finding = requireCoachExpenseReason(t, evaluation, "DRAFT_INCOMPLETE")
	if !strings.Contains(finding.Message, "مبلغ") {
		t.Fatalf("missing amount guidance=%+v", finding)
	}

	for _, tc := range []struct {
		name   string
		amount float64
	}{
		{name: "negative", amount: -1},
		{name: "nan", amount: math.NaN()},
		{name: "positive infinity", amount: math.Inf(1)},
		{name: "negative infinity", amount: math.Inf(-1)},
	} {
		invalid := draft
		invalid.Mablagh = tc.amount
		evaluation = application.evaluateSupervisorExpense(graph, invalid)
		if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
			t.Fatalf("%s amount status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		finding = requireCoachExpenseReason(t, evaluation, "INVALID_AMOUNT")
		if finding.RuleID != "E-002" || finding.Decision != "GUIDE" ||
			finding.NextAction == nil || finding.NextAction.Field != "mablagh" ||
			!strings.Contains(finding.Message, "مبلغ") {
			t.Fatalf("%s amount guidance=%+v", tc.name, finding)
		}
		if states := coachExpenseStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("%s amount step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" {
				t.Fatalf("%s amount marked a step done: %+v", tc.name, evaluation.Steps)
			}
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("%s amount evaluation is not JSON-safe: %v", tc.name, err)
		}
	}

	for _, badTarikh := range []string{"فردا", "1405/13/01", "2026-13-40", "1405/06"} {
		invalid := draft
		invalid.Tarikh = badTarikh
		evaluation = application.evaluateSupervisorExpense(graph, invalid)
		if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
			t.Fatalf("tarikh %q status=%s findings=%+v", badTarikh, evaluation.GlobalStatus, evaluation.Findings)
		}
		finding = requireCoachExpenseReason(t, evaluation, "INVALID_TARIKH")
		if finding.RuleID != "E-002" || finding.Decision != "GUIDE" ||
			finding.NextAction == nil || finding.NextAction.Field != "tarikh" ||
			!strings.Contains(finding.Message, "تاریخ") {
			t.Fatalf("tarikh %q guidance=%+v", badTarikh, finding)
		}
		if states := coachExpenseStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("tarikh %q step states=%s: %+v", badTarikh, states, evaluation.Steps)
		}
	}

	// Gregorian input is normalized to Jalali in the step evidence, just as
	// normalizeExpenseTarikh stores it.
	gregorian := draft
	gregorian.Tarikh = "2026-09-06"
	evaluation = application.evaluateSupervisorExpense(graph, gregorian)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("valid Gregorian tarikh should be ALLOW: %+v", evaluation)
	}
	if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, "tarikh=1405/06/15") {
		t.Fatalf("Gregorian tarikh was not normalised in evidence: %q", evidence)
	}

	requireCoachExpenseRowsUnchanged(t, application, before)
}

func TestSupervisorExpenseGuidesInvalidLookupIDs(t *testing.T) {
	application, graph, draft := newCoachExpenseFixture(t)
	before := coachExpenseRowCounts(t, application)

	invalidHazine := draft
	invalidHazine.HazineID = 999999
	evaluation := application.evaluateSupervisorExpense(graph, invalidHazine)
	if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
		t.Fatalf("invalid hazine status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding := requireCoachExpenseReason(t, evaluation, "INVALID_HAZINE")
	if finding.RuleID != "E-002" || finding.Decision != "GUIDE" ||
		finding.NextAction == nil || finding.NextAction.Field != "hazine_id" ||
		!strings.Contains(finding.Message, "عنوان هزینه") || !strings.Contains(finding.Message, "999999") ||
		finding.Numbers["hazine_id"] != 999999 {
		t.Fatalf("invalid hazine guidance=%+v", finding)
	}
	if states := coachExpenseStepStates(evaluation); states != "current,remaining,remaining,remaining" {
		t.Fatalf("invalid hazine step states=%s: %+v", states, evaluation.Steps)
	}

	invalidOperator := draft
	invalidOperator.OperatorID = 888888
	evaluation = application.evaluateSupervisorExpense(graph, invalidOperator)
	finding = requireCoachExpenseReason(t, evaluation, "INVALID_OPERATOR")
	if finding.RuleID != "E-002" || finding.Decision != "GUIDE" ||
		finding.NextAction == nil || finding.NextAction.Field != "operator_id" ||
		!strings.Contains(finding.Message, "ثبت‌کننده") || !strings.Contains(finding.Message, "888888") ||
		finding.Numbers["operator_id"] != 888888 {
		t.Fatalf("invalid operator guidance=%+v", finding)
	}
	if states := coachExpenseStepStates(evaluation); states != "current,remaining,remaining,remaining" {
		t.Fatalf("invalid operator step states=%s: %+v", states, evaluation.Steps)
	}

	invalidWeaver := draft
	invalidWeaver.WeaverID = 777777
	evaluation = application.evaluateSupervisorExpense(graph, invalidWeaver)
	finding = requireCoachExpenseReason(t, evaluation, "INVALID_WEAVER")
	if finding.RuleID != "E-002" || finding.Decision != "GUIDE" ||
		finding.NextAction == nil || finding.NextAction.Field != "weaver_id" ||
		!strings.Contains(finding.Message, "زیرگروه") || !strings.Contains(finding.Message, "777777") ||
		finding.Numbers["weaver_id"] != 777777 {
		t.Fatalf("invalid weaver guidance=%+v", finding)
	}

	invalidBoth := draft
	invalidBoth.HazineID, invalidBoth.OperatorID = 999999, 888888
	evaluation = application.evaluateSupervisorExpense(graph, invalidBoth)
	for _, reason := range []string{"INVALID_HAZINE", "INVALID_OPERATOR"} {
		requireCoachExpenseReason(t, evaluation, reason)
	}
	if states := coachExpenseStepStates(evaluation); states != "current,remaining,remaining,remaining" {
		t.Fatalf("invalid hazine/operator step states=%s: %+v", states, evaluation.Steps)
	}
	for _, finding := range evaluation.Findings {
		if !graph.HasActiveRule(evaluation.EvaluatorID, finding.RuleID) {
			t.Fatalf("finding uses an inactive rule: %+v", finding)
		}
	}

	requireCoachExpenseRowsUnchanged(t, application, before)
}

func TestSupervisorExpenseGuidesInvalidPayAccount(t *testing.T) {
	application, graph, draft := newCoachExpenseFixture(t)
	before := coachExpenseRowCounts(t, application)

	invalid := draft
	invalid.PayAccount = "bank-not-in-financial-list"
	invalid.PayAccountName = "حساب ساختگی"
	evaluation := application.evaluateSupervisorExpense(graph, invalid)
	if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
		t.Fatalf("invalid pay account status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding := requireCoachExpenseFinding(t, graph, evaluation, "E-002")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "INVALID_PAY_ACCOUNT" ||
		finding.NextAction == nil || finding.NextAction.Field != "pay_account" ||
		!strings.Contains(finding.Message, "حساب پرداخت") || !strings.Contains(finding.Message, "bank-not-in-financial-list") {
		t.Fatalf("invalid pay account guidance=%+v", finding)
	}
	if states := coachExpenseStepStates(evaluation); states != "done,current,remaining,remaining" {
		t.Fatalf("invalid pay account step states=%s: %+v", states, evaluation.Steps)
	}
	if _, ok := coachExpenseFindingByReason(evaluation, "DRAFT_INCOMPLETE"); ok {
		t.Fatalf("valid fields must not fall back to DRAFT_INCOMPLETE: %+v", evaluation.Findings)
	}

	// The same draft with an account from the list is ready.
	valid := draft
	evaluation = application.evaluateSupervisorExpense(graph, valid)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("listed pay account should be ALLOW: %+v", evaluation)
	}

	requireCoachExpenseRowsUnchanged(t, application, before)

	// Without an injected list the real SQLite lookup is empty, exactly like
	// GET /api/financial-accounts on SQLite, so a chosen account cannot match.
	t.Run("sqlite financial accounts are empty", func(t *testing.T) {
		useRealCoachExpenseAccountLookup(t)
		app, _, _ := newSupervisorSalonTestApp(t)
		hazineID := insertCoachLookup(t, app, "hazine", "id_hazine", "onvan_hazine", coachExpenseHazineName)
		operatorID := insertCoachLookup(t, app, "operator_name", "id_operator", "name_operator", coachExpenseOperatorName)
		unlisted := supervisorExpenseDraft{
			HazineID: hazineID, OperatorID: operatorID, Mablagh: 250000,
			PayAccount: coachExpenseAccountID, PayAccountName: coachExpenseAccountName,
		}
		eval := app.evaluateSupervisorExpense(graph, unlisted)
		if eval.GlobalStatus != "GUIDE" {
			t.Fatalf("empty financial-accounts list should not validate an account: %+v", eval)
		}
		finding, ok := coachExpenseFindingByReason(eval, "INVALID_PAY_ACCOUNT")
		if !ok || finding.RuleID != "E-002" {
			t.Fatalf("missing invalid-account guidance for empty list: %+v", eval.Findings)
		}
		// A blank account stays valid because the handler accepts it.
		unlisted.PayAccount, unlisted.PayAccountName = "", ""
		if eval = app.evaluateSupervisorExpense(graph, unlisted); eval.GlobalStatus != "ALLOW" {
			t.Fatalf("blank pay_account should stay ALLOW: %+v", eval)
		}
	})

	requireCoachExpenseRowsUnchanged(t, application, before)
}

func TestSupervisorExpenseTreatsEditingAsUnknown(t *testing.T) {
	application, graph, draft := newCoachExpenseFixture(t)
	before := coachExpenseRowCounts(t, application)

	for name, mutate := range map[string]func(*supervisorExpenseDraft){
		"id":         func(d *supervisorExpenseDraft) { d.ID = 42 },
		"editing_id": func(d *supervisorExpenseDraft) { d.EditingID = 43 },
		"both":       func(d *supervisorExpenseDraft) { d.ID, d.EditingID = 42, 43 },
	} {
		editing := draft
		mutate(&editing)
		evaluation := application.evaluateSupervisorExpense(graph, editing)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("%s: edit draft status=%s findings=%+v", name, evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachExpenseFinding(t, graph, evaluation, "PILOT-EDIT-001")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "EDIT_NOT_SUPPORTED" {
			t.Fatalf("%s: edit guidance=%+v", name, finding)
		}
		if !strings.Contains(finding.Message, "ویرایش") || !strings.Contains(finding.Message, "هزینهٔ جدید") {
			t.Fatalf("%s: edit message should explain this is only for a new expense: %q", name, finding.Message)
		}
		if hasCoachRule(evaluation, "E-002") {
			t.Fatalf("%s: edit must not fall through to new-record field guidance: %+v", name, evaluation.Findings)
		}
		if states := coachExpenseStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("%s: edit step states=%s: %+v", name, states, evaluation.Steps)
		}
		for _, step := range evaluation.Steps {
			if step.State == "done" {
				t.Fatalf("%s: edit marked a step done: %+v", name, evaluation.Steps)
			}
		}
	}

	// Editing takes precedence even when the rest of the draft would also be
	// incomplete: nothing about the existing row can be verified read-only.
	emptyEdit := supervisorExpenseDraft{EditingID: 7}
	evaluation := application.evaluateSupervisorExpense(graph, emptyEdit)
	if evaluation.GlobalStatus != "UNKNOWN" || !hasCoachRule(evaluation, "PILOT-EDIT-001") ||
		hasCoachRule(evaluation, "E-002") {
		t.Fatalf("empty editing draft should be UNKNOWN PILOT-EDIT-001 only: %+v", evaluation)
	}

	requireCoachExpenseRowsUnchanged(t, application, before)
}

func TestSupervisorExpenseReportsUnknownWhenFactsUnavailable(t *testing.T) {
	t.Run("closed database", func(t *testing.T) {
		application, graph, draft := newCoachExpenseFixture(t)
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		// The database is closed now, so the before/after row check cannot run.
		// The fixture had exactly one lookup row each and no h_rozmare yet.
		evaluation := application.evaluateSupervisorExpense(graph, draft)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("closed database status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachExpenseFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("closed database guidance=%+v", finding)
		}
		if states := coachExpenseStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("closed database step states=%s: %+v", states, evaluation.Steps)
		}
	})

	for _, table := range []string{"hazine", "operator_name", "weaver_name"} {
		t.Run("missing "+table, func(t *testing.T) {
			application, graph, draft := newCoachExpenseFixture(t)
			if _, err := application.exec(`DROP TABLE ` + table); err != nil {
				t.Fatal(err)
			}
			evaluation := application.evaluateSupervisorExpense(graph, draft)
			if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
				t.Fatalf("missing %s status=%s findings=%+v", table, evaluation.GlobalStatus, evaluation.Findings)
			}
			finding := requireCoachExpenseFinding(t, graph, evaluation, "G-002")
			if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
				t.Fatalf("missing %s guidance=%+v", table, finding)
			}
			if states := coachExpenseStepStates(evaluation); states != "current,remaining,remaining,remaining" {
				t.Fatalf("missing %s step states=%s: %+v", table, states, evaluation.Steps)
			}
			if rowCount(t, application, "h_rozmare") != 0 {
				t.Fatalf("missing %s evaluator wrote h_rozmare", table)
			}
		})
	}

	t.Run("financial accounts lookup error", func(t *testing.T) {
		application, graph, draft := newCoachExpenseFixture(t)
		stubCoachExpenseAccounts(t, nil, errors.New("financial workspace unavailable"))
		before := coachExpenseRowCounts(t, application)
		evaluation := application.evaluateSupervisorExpense(graph, draft)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("account lookup error status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachExpenseFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("account lookup error guidance=%+v", finding)
		}
		if states := coachExpenseStepStates(evaluation); states != "done,current,remaining,remaining" {
			t.Fatalf("account lookup error step states=%s: %+v", states, evaluation.Steps)
		}
		requireCoachExpenseRowsUnchanged(t, application, before)
	})
}

func TestSupervisorExpenseDraftShapeAndActiveRules(t *testing.T) {
	graph, err := supervisorgraph.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []string{"E-002", "F-002", "F-003", "G-002", "PILOT-EDIT-001"} {
		if !graph.HasActiveRule("evaluator:coach-expense", rule) {
			t.Fatalf("expense coach rule %s is not active in the graph", rule)
		}
	}

	application, _, base := newCoachExpenseFixture(t)
	// The Expenses form state has exactly these keys (empty map in App.jsx);
	// editing adds `id` through mapEdit. No `editing_id` is sent by the default
	// CrudPage bridge branch, so both tags have to be decoded and checked.
	uiPayload := map[string]any{
		"surface": "expenses", "id": base.ID, "editing_id": base.EditingID,
		"hazine_id": base.HazineID, "operator_id": base.OperatorID, "weaver_id": base.WeaverID,
		"mablagh": base.Mablagh, "description": base.Description, "sanad_no": base.SanadNo,
		"tarikh": base.Tarikh, "pay_account": base.PayAccount, "pay_account_name": base.PayAccountName,
	}
	raw, err := json.Marshal(uiPayload)
	if err != nil {
		t.Fatal(err)
	}
	var decoded supervisorExpenseDraft
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded != base {
		t.Fatalf("expense draft JSON tags do not match the UI shape: %+v want %+v", decoded, base)
	}

	var editDraft supervisorExpenseDraft
	if err := json.Unmarshal([]byte(`{"surface":"expenses","id":42,"hazine_id":1,"operator_id":1,"mablagh":100}`), &editDraft); err != nil {
		t.Fatal(err)
	}
	if editDraft.ID != 42 || editDraft.EditingID != 0 {
		t.Fatalf("UI edit shape (id without editing_id) was not decoded: %+v", editDraft)
	}
	evaluation := application.evaluateSupervisorExpense(graph, editDraft)
	if evaluation.GlobalStatus != "UNKNOWN" || !hasCoachRule(evaluation, "PILOT-EDIT-001") {
		t.Fatalf("UI edit shape should be UNKNOWN PILOT-EDIT-001: %+v", evaluation)
	}

	scenarios := []struct {
		name   string
		mutate func(*supervisorExpenseDraft)
	}{
		{"empty", func(d *supervisorExpenseDraft) { *d = supervisorExpenseDraft{} }},
		{"invalid amount", func(d *supervisorExpenseDraft) { d.Mablagh = -5 }},
		{"invalid tarikh", func(d *supervisorExpenseDraft) { d.Tarikh = "1405/13/01" }},
		{"invalid hazine", func(d *supervisorExpenseDraft) { d.HazineID = 999999 }},
		{"invalid operator", func(d *supervisorExpenseDraft) { d.OperatorID = 888888 }},
		{"invalid weaver", func(d *supervisorExpenseDraft) { d.WeaverID = 777777 }},
		{"invalid pay account", func(d *supervisorExpenseDraft) { d.PayAccount = "missing-account" }},
		{"edit", func(d *supervisorExpenseDraft) { d.ID = 42 }},
	}
	for _, scenario := range scenarios {
		candidate := base
		scenario.mutate(&candidate)
		evaluation := application.evaluateSupervisorExpense(graph, candidate)
		if len(evaluation.Findings) == 0 {
			t.Fatalf("%s: expected a finding, got %+v", scenario.name, evaluation)
		}
		for _, finding := range evaluation.Findings {
			if !graph.HasActiveRule(evaluation.EvaluatorID, finding.RuleID) {
				t.Fatalf("%s: finding uses an inactive rule: %+v", scenario.name, finding)
			}
		}
	}
}

func TestSupervisorExpenseAccountNameLookup(t *testing.T) {
	accounts := []supervisorExpenseAccount{{ID: "bank-melli", Name: "بانک ملی"}, {ID: " cash ", Name: " صندوق "}}
	if name, ok := supervisorExpenseAccountName(accounts, " bank-melli "); !ok || name != "بانک ملی" {
		t.Fatalf("listed account should be found with its name: %q %v", name, ok)
	}
	if name, ok := supervisorExpenseAccountName(accounts, "cash"); !ok || name != "صندوق" {
		t.Fatalf("account ids are trimmed like the handler list: %q %v", name, ok)
	}
	if _, ok := supervisorExpenseAccountName(accounts, "bank-other"); ok {
		t.Fatal("unlisted account must not match")
	}
	if _, ok := supervisorExpenseAccountName(accounts, ""); ok {
		t.Fatal("empty account id must not match")
	}
	if _, ok := supervisorExpenseAccountName(nil, "bank-melli"); ok {
		t.Fatal("no accounts means no match (SQLite financial-accounts response)")
	}
}
