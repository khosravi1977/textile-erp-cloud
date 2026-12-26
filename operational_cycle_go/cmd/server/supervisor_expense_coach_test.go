package main

import (
	"encoding/json"
	"errors"
	"fmt"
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
	supervisorExpenseAccountLookup = func(*app, sessionInfo) ([]supervisorExpenseAccount, error) {
		return accounts, err
	}
	t.Cleanup(func() { supervisorExpenseAccountLookup = previous })
}

// useRealCoachExpenseAccountLookup restores the production lookup after a
// previous stubCoachExpenseAccounts call in the same test.
func useRealCoachExpenseAccountLookup(t *testing.T) {
	t.Helper()
	previous := supervisorExpenseAccountLookup
	supervisorExpenseAccountLookup = func(a *app, session sessionInfo) ([]supervisorExpenseAccount, error) {
		return a.supervisorExpenseWorkspaceAccounts(session)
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

// insertCoachExpenseRow seeds one existing h_rozmare row so edit-draft tests
// have a real target for the UPDATE branch of expenses(). This is test fixture
// setup only; the evaluator itself only reads.
func insertCoachExpenseRow(t *testing.T, application *app) int64 {
	t.Helper()
	result, err := application.exec(`INSERT INTO h_rozmare
		(tarikh_h_rozmare, onvan_hazine, operator_name, weaver_name, mablagh_h_rozmare, tozih_h_rozmare, shomare_sanad, pay_account, pay_account_name)
		VALUES ('1405/06/10', ?, ?, ?, 1000, 'هزینهٔ موجود جوجو', 'EXP-EXISTING-1', ?, ?)`,
		coachExpenseHazineName, coachExpenseOperatorName, coachExpenseWeaverName,
		coachExpenseAccountID, coachExpenseAccountName)
	if err != nil {
		t.Fatal(err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// coachExpenseRowSnapshot returns every column expenses() writes for one row
// so the edit tests can prove the evaluator left the target untouched.
func coachExpenseRowSnapshot(t *testing.T, application *app, id int64) string {
	t.Helper()
	var tarikh, hazine, operator, weaver, tozih, sanad, payAccount, payAccountName string
	var amount float64
	err := application.queryRow(`SELECT COALESCE(tarikh_h_rozmare,''), COALESCE(onvan_hazine,''), COALESCE(operator_name,''), COALESCE(weaver_name,''),
		COALESCE(mablagh_h_rozmare,0), COALESCE(tozih_h_rozmare,''), COALESCE(shomare_sanad,''), COALESCE(pay_account,''), COALESCE(pay_account_name,'')
		FROM h_rozmare WHERE id_h_rozmare=?`, id).Scan(&tarikh, &hazine, &operator, &weaver, &amount, &tozih, &sanad, &payAccount, &payAccountName)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%s|%s|%s|%s|%.3f|%s|%s|%s|%s", tarikh, hazine, operator, weaver, amount, tozih, sanad, payAccount, payAccountName)
}

func TestSupervisorExpenseReadyDraftAllowsWithoutWriting(t *testing.T) {
	application, graph, draft := newCoachExpenseFixture(t)
	before := coachExpenseRowCounts(t, application)

	evaluation := application.evaluateSupervisorExpense(graph, sessionInfo{}, draft)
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
	evaluation = application.evaluateSupervisorExpense(graph, sessionInfo{}, withoutAccount)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("ready draft without pay_account should be ALLOW: %+v", evaluation)
	}
	if !strings.Contains(evaluation.Steps[1].Evidence, "pay_account=not_set") {
		t.Fatalf("amount_account evidence should say the account was not set: %q", evaluation.Steps[1].Evidence)
	}

	// A blank subgroup (weaver_id) is optional in the handler.
	withoutWeaver := draft
	withoutWeaver.WeaverID = 0
	evaluation = application.evaluateSupervisorExpense(graph, sessionInfo{}, withoutWeaver)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("ready draft without weaver_id should be ALLOW: %+v", evaluation)
	}

	// An empty tarikh means "today" in normalizeExpenseTarikh; it is optional.
	withoutTarikh := draft
	withoutTarikh.Tarikh = ""
	evaluation = application.evaluateSupervisorExpense(graph, sessionInfo{}, withoutTarikh)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("ready draft without tarikh should be ALLOW: %+v", evaluation)
	}
	if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, "tarikh=empty->today(") {
		t.Fatalf("draft_fields evidence should show the defaulted tarikh: %q", evidence)
	}

	// Surrounding whitespace in pay_account is ignored, as in the handler.
	spacedAccount := draft
	spacedAccount.PayAccount = "  " + coachExpenseAccountID + "  "
	evaluation = application.evaluateSupervisorExpense(graph, sessionInfo{}, spacedAccount)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("padded pay_account should still match the account list: %+v", evaluation)
	}

	requireCoachExpenseRowsUnchanged(t, application, before)
}

func TestSupervisorExpenseGuidesMissingAndInvalidFields(t *testing.T) {
	application, graph, draft := newCoachExpenseFixture(t)
	before := coachExpenseRowCounts(t, application)

	evaluation := application.evaluateSupervisorExpense(graph, sessionInfo{}, supervisorExpenseDraft{})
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
	evaluation = application.evaluateSupervisorExpense(graph, sessionInfo{}, missingHazine)
	finding = requireCoachExpenseReason(t, evaluation, "DRAFT_INCOMPLETE")
	if !strings.Contains(finding.Message, "عنوان هزینه") || strings.Contains(finding.Message, "ثبت‌کننده") {
		t.Fatalf("missing hazine guidance=%+v", finding)
	}

	missingOperator := draft
	missingOperator.OperatorID = 0
	evaluation = application.evaluateSupervisorExpense(graph, sessionInfo{}, missingOperator)
	finding = requireCoachExpenseReason(t, evaluation, "DRAFT_INCOMPLETE")
	if !strings.Contains(finding.Message, "ثبت‌کننده") || strings.Contains(finding.Message, "عنوان هزینه") {
		t.Fatalf("missing operator guidance=%+v", finding)
	}

	missingAmount := draft
	missingAmount.Mablagh = 0
	evaluation = application.evaluateSupervisorExpense(graph, sessionInfo{}, missingAmount)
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
		evaluation = application.evaluateSupervisorExpense(graph, sessionInfo{}, invalid)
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
		evaluation = application.evaluateSupervisorExpense(graph, sessionInfo{}, invalid)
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
	evaluation = application.evaluateSupervisorExpense(graph, sessionInfo{}, gregorian)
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
	evaluation := application.evaluateSupervisorExpense(graph, sessionInfo{}, invalidHazine)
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
	evaluation = application.evaluateSupervisorExpense(graph, sessionInfo{}, invalidOperator)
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
	evaluation = application.evaluateSupervisorExpense(graph, sessionInfo{}, invalidWeaver)
	finding = requireCoachExpenseReason(t, evaluation, "INVALID_WEAVER")
	if finding.RuleID != "E-002" || finding.Decision != "GUIDE" ||
		finding.NextAction == nil || finding.NextAction.Field != "weaver_id" ||
		!strings.Contains(finding.Message, "زیرگروه") || !strings.Contains(finding.Message, "777777") ||
		finding.Numbers["weaver_id"] != 777777 {
		t.Fatalf("invalid weaver guidance=%+v", finding)
	}

	invalidBoth := draft
	invalidBoth.HazineID, invalidBoth.OperatorID = 999999, 888888
	evaluation = application.evaluateSupervisorExpense(graph, sessionInfo{}, invalidBoth)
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
	evaluation := application.evaluateSupervisorExpense(graph, sessionInfo{}, invalid)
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
	evaluation = application.evaluateSupervisorExpense(graph, sessionInfo{}, valid)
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
		eval := app.evaluateSupervisorExpense(graph, sessionInfo{}, unlisted)
		if eval.GlobalStatus != "GUIDE" {
			t.Fatalf("empty financial-accounts list should not validate an account: %+v", eval)
		}
		finding, ok := coachExpenseFindingByReason(eval, "INVALID_PAY_ACCOUNT")
		if !ok || finding.RuleID != "E-002" {
			t.Fatalf("missing invalid-account guidance for empty list: %+v", eval.Findings)
		}
		// A blank account stays valid because the handler accepts it.
		unlisted.PayAccount, unlisted.PayAccountName = "", ""
		if eval = app.evaluateSupervisorExpense(graph, sessionInfo{}, unlisted); eval.GlobalStatus != "ALLOW" {
			t.Fatalf("blank pay_account should stay ALLOW: %+v", eval)
		}
	})

	requireCoachExpenseRowsUnchanged(t, application, before)
}

func TestSupervisorExpenseEditAllowsExistingRowWithoutWriting(t *testing.T) {
	application, graph, draft := newCoachExpenseFixture(t)
	rowID := insertCoachExpenseRow(t, application)
	before := coachExpenseRowCounts(t, application)
	beforeRow := coachExpenseRowSnapshot(t, application, rowID)

	for _, tc := range []struct {
		name   string
		mutate func(*supervisorExpenseDraft)
	}{
		{name: "editing_id (form bridge draft shape)", mutate: func(d *supervisorExpenseDraft) { d.EditingID = rowID }},
		{name: "id (direct evaluate draft shape)", mutate: func(d *supervisorExpenseDraft) { d.ID = rowID }},
		{name: "id wins over a different editing_id like the handler", mutate: func(d *supervisorExpenseDraft) { d.ID, d.EditingID = rowID, rowID+500 }},
	} {
		edit := draft
		tc.mutate(&edit)
		evaluation := application.evaluateSupervisorExpense(graph, sessionInfo{}, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("%s: existing expense edit should be ALLOW without findings: %+v", tc.name, evaluation)
		}
		if evaluation.Operation != "expense.update" || evaluation.Surface != "expenses" ||
			evaluation.EvaluatorID != "evaluator:coach-expense" || evaluation.WorkflowID != "W-J01" ||
			evaluation.Mode != "coach-readonly" {
			t.Fatalf("%s: edit metadata is wrong: %+v", tc.name, evaluation)
		}
		if states := coachExpenseStepStates(evaluation); states != "done,done,done,current" {
			t.Fatalf("%s: edit step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
		if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, fmt.Sprintf("edit_id=%d", rowID)) ||
			!strings.Contains(evidence, "exists=true") || !strings.Contains(evidence, coachExpenseHazineName) ||
			!strings.Contains(evidence, "tarikh=1405/06/15") {
			t.Fatalf("%s: draft_fields evidence should carry the verified edit target and resolved lookups: %q", tc.name, evidence)
		}
		if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "finance_write=false") ||
			!strings.Contains(evidence, "finance_core_update=false") {
			t.Fatalf("%s: sync_effect evidence should state that no finance write/core update happens: %q", tc.name, evidence)
		}
		// F-002 is the finance-boundary warning. It must stay visible for an
		// edit but must not block an otherwise valid operational update.
		for _, want := range []string{"WARN", "F-002", "ویرایش", "مالی"} {
			if !strings.Contains(evaluation.Summary, want) {
				t.Fatalf("%s: edit summary=%q does not carry the finance warning %q", tc.name, evaluation.Summary, want)
			}
		}
		if hasCoachRule(evaluation, "PILOT-EDIT-001") || hasCoachRule(evaluation, "E-002") {
			t.Fatalf("%s: valid edit must not carry edit-unsupported or field guidance: %+v", tc.name, evaluation.Findings)
		}
	}

	// The optional fields stay optional for an edit, exactly as for a create.
	optional := draft
	optional.EditingID = rowID
	optional.PayAccount, optional.PayAccountName = "", ""
	optional.WeaverID, optional.Tarikh = 0, ""
	evaluation := application.evaluateSupervisorExpense(graph, sessionInfo{}, optional)
	if evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
		t.Fatalf("valid edit without optional fields should be ALLOW: %+v", evaluation)
	}
	if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, "tarikh=empty->today(") {
		t.Fatalf("edit draft_fields evidence should show the defaulted tarikh: %q", evidence)
	}
	if evidence := evaluation.Steps[1].Evidence; !strings.Contains(evidence, "pay_account=not_set") {
		t.Fatalf("edit amount_account evidence should say the account was not set: %q", evidence)
	}

	requireCoachExpenseRowsUnchanged(t, application, before)
	if afterRow := coachExpenseRowSnapshot(t, application, rowID); afterRow != beforeRow {
		t.Fatalf("expense evaluator changed the edited row: before=%q after=%q", beforeRow, afterRow)
	}
}

func TestSupervisorExpenseEditGuidesMissingRecord(t *testing.T) {
	application, graph, draft := newCoachExpenseFixture(t)
	before := coachExpenseRowCounts(t, application)

	for _, tc := range []struct {
		name   string
		wantID int64
		mutate func(*supervisorExpenseDraft)
	}{
		{name: "editing_id", wantID: 4242, mutate: func(d *supervisorExpenseDraft) { d.EditingID = 4242 }},
		{name: "id", wantID: 4243, mutate: func(d *supervisorExpenseDraft) { d.ID = 4243 }},
		{name: "both", wantID: 4244, mutate: func(d *supervisorExpenseDraft) { d.ID, d.EditingID = 4244, 4244 }},
	} {
		edit := draft
		tc.mutate(&edit)
		evaluation := application.evaluateSupervisorExpense(graph, sessionInfo{}, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" {
			t.Fatalf("%s: missing edit target status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		if evaluation.Operation != "expense.update" {
			t.Fatalf("%s: missing edit target operation=%q", tc.name, evaluation.Operation)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("%s: missing edit target should only guide the missing row: %+v", tc.name, evaluation.Findings)
		}
		finding := requireCoachExpenseReason(t, evaluation, "EXPENSE_NOT_FOUND")
		if finding.RuleID != "E-002" || finding.Decision != "GUIDE" || finding.NextAction == nil ||
			finding.NextAction.Tab != "expenses" ||
			finding.Numbers["edit_id"] != float64(tc.wantID) ||
			!strings.Contains(finding.Message, fmt.Sprintf("%d", tc.wantID)) ||
			!strings.Contains(finding.Message, "پیدا نشد") {
			t.Fatalf("%s: missing edit target guidance=%+v", tc.name, finding)
		}
		if states := coachExpenseStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("%s: missing edit target step states=%s: %+v", tc.name, states, evaluation.Steps)
		}
	}

	// An edit draft with an empty form is still checked against the row it
	// names: the missing row is reported as a guide, not the old blanket
	// PILOT-EDIT-001 UNKNOWN.
	emptyEdit := supervisorExpenseDraft{EditingID: 7}
	evaluation := application.evaluateSupervisorExpense(graph, sessionInfo{}, emptyEdit)
	if evaluation.GlobalStatus != "GUIDE" || hasCoachRule(evaluation, "PILOT-EDIT-001") {
		t.Fatalf("empty editing draft should guide the missing row, not PILOT-EDIT-001: %+v", evaluation)
	}
	requireCoachExpenseReason(t, evaluation, "EXPENSE_NOT_FOUND")

	requireCoachExpenseRowsUnchanged(t, application, before)
}

func TestSupervisorExpenseEditUsesCreateFieldRules(t *testing.T) {
	application, graph, draft := newCoachExpenseFixture(t)
	rowID := insertCoachExpenseRow(t, application)
	before := coachExpenseRowCounts(t, application)

	for _, tc := range []struct {
		name       string
		wantReason string
		wantField  string
		mutate     func(*supervisorExpenseDraft)
	}{
		{name: "missing hazine", wantReason: "DRAFT_INCOMPLETE", wantField: "form", mutate: func(d *supervisorExpenseDraft) { d.HazineID = 0 }},
		{name: "missing operator", wantReason: "DRAFT_INCOMPLETE", wantField: "form", mutate: func(d *supervisorExpenseDraft) { d.OperatorID = 0 }},
		{name: "zero amount", wantReason: "DRAFT_INCOMPLETE", wantField: "form", mutate: func(d *supervisorExpenseDraft) { d.Mablagh = 0 }},
		{name: "negative amount", wantReason: "INVALID_AMOUNT", wantField: "mablagh", mutate: func(d *supervisorExpenseDraft) { d.Mablagh = -1 }},
		{name: "nan amount", wantReason: "INVALID_AMOUNT", wantField: "mablagh", mutate: func(d *supervisorExpenseDraft) { d.Mablagh = math.NaN() }},
		{name: "infinite amount", wantReason: "INVALID_AMOUNT", wantField: "mablagh", mutate: func(d *supervisorExpenseDraft) { d.Mablagh = math.Inf(1) }},
		{name: "invalid tarikh", wantReason: "INVALID_TARIKH", wantField: "tarikh", mutate: func(d *supervisorExpenseDraft) { d.Tarikh = "1405/13/01" }},
		{name: "unknown hazine", wantReason: "INVALID_HAZINE", wantField: "hazine_id", mutate: func(d *supervisorExpenseDraft) { d.HazineID = 999999 }},
		{name: "unknown operator", wantReason: "INVALID_OPERATOR", wantField: "operator_id", mutate: func(d *supervisorExpenseDraft) { d.OperatorID = 888888 }},
		{name: "unknown weaver", wantReason: "INVALID_WEAVER", wantField: "weaver_id", mutate: func(d *supervisorExpenseDraft) { d.WeaverID = 777777 }},
		{name: "unknown pay account", wantReason: "INVALID_PAY_ACCOUNT", wantField: "pay_account", mutate: func(d *supervisorExpenseDraft) { d.PayAccount = "bank-not-in-financial-list" }},
	} {
		edit := draft
		edit.EditingID = rowID
		tc.mutate(&edit)
		evaluation := application.evaluateSupervisorExpense(graph, sessionInfo{}, edit)
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" {
			t.Fatalf("%s: invalid edit field status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		if hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("%s: edit field guidance must not fall back to PILOT-EDIT-001: %+v", tc.name, evaluation.Findings)
		}
		if _, ok := coachExpenseFindingByReason(evaluation, "EXPENSE_NOT_FOUND"); ok {
			t.Fatalf("%s: existing edit target must not be reported missing: %+v", tc.name, evaluation.Findings)
		}
		finding := requireCoachExpenseReason(t, evaluation, tc.wantReason)
		if finding.RuleID != "E-002" || finding.Decision != "GUIDE" || finding.NextAction == nil ||
			finding.NextAction.Field != tc.wantField {
			t.Fatalf("%s: edit field guidance=%+v", tc.name, finding)
		}
		if tc.wantReason != "INVALID_PAY_ACCOUNT" {
			for _, step := range evaluation.Steps {
				if step.State == "done" {
					t.Fatalf("%s: invalid edit field marked a step done: %+v", tc.name, evaluation.Steps)
				}
			}
		}
	}

	requireCoachExpenseRowsUnchanged(t, application, before)
}

func TestSupervisorExpenseEditReportsUnknownWhenFactsUnavailable(t *testing.T) {
	t.Run("closed database", func(t *testing.T) {
		application, graph, draft := newCoachExpenseFixture(t)
		rowID := insertCoachExpenseRow(t, application)
		edit := draft
		edit.EditingID = rowID
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := application.evaluateSupervisorExpense(graph, sessionInfo{}, edit)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("closed database edit status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachExpenseFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("closed database edit guidance=%+v", finding)
		}
		if hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("closed database edit must not fall back to PILOT-EDIT-001: %+v", evaluation.Findings)
		}
		if evaluation.Operation != "expense.update" {
			t.Fatalf("closed database edit operation=%q", evaluation.Operation)
		}
		if states := coachExpenseStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("closed database edit step states=%s: %+v", states, evaluation.Steps)
		}
	})

	t.Run("missing h_rozmare table", func(t *testing.T) {
		application, graph, draft := newCoachExpenseFixture(t)
		rowID := insertCoachExpenseRow(t, application)
		edit := draft
		edit.ID = rowID
		if _, err := application.exec(`DROP TABLE h_rozmare`); err != nil {
			t.Fatal(err)
		}
		evaluation := application.evaluateSupervisorExpense(graph, sessionInfo{}, edit)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("missing h_rozmare status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachExpenseFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("missing h_rozmare guidance=%+v", finding)
		}
		if states := coachExpenseStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("missing h_rozmare step states=%s: %+v", states, evaluation.Steps)
		}
		for _, table := range []string{"hazine", "operator_name", "weaver_name"} {
			if rowCount(t, application, table) != 1 {
				t.Fatalf("missing h_rozmare evaluator changed %s", table)
			}
		}
	})

	t.Run("lookup error after the edit target exists", func(t *testing.T) {
		application, graph, draft := newCoachExpenseFixture(t)
		rowID := insertCoachExpenseRow(t, application)
		edit := draft
		edit.EditingID = rowID
		if _, err := application.exec(`DROP TABLE hazine`); err != nil {
			t.Fatal(err)
		}
		evaluation := application.evaluateSupervisorExpense(graph, sessionInfo{}, edit)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("missing hazine on edit status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachExpenseFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("missing hazine on edit guidance=%+v", finding)
		}
		if states := coachExpenseStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("missing hazine on edit step states=%s: %+v", states, evaluation.Steps)
		}
		if rowCount(t, application, "h_rozmare") != 1 {
			t.Fatal("edit lookup failure wrote h_rozmare")
		}
	})

	t.Run("account lookup error on edit", func(t *testing.T) {
		application, graph, draft := newCoachExpenseFixture(t)
		rowID := insertCoachExpenseRow(t, application)
		edit := draft
		edit.EditingID = rowID
		stubCoachExpenseAccounts(t, nil, errors.New("financial workspace unavailable"))
		before := coachExpenseRowCounts(t, application)
		evaluation := application.evaluateSupervisorExpense(graph, sessionInfo{}, edit)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("account lookup error on edit status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachExpenseFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("account lookup error on edit guidance=%+v", finding)
		}
		if states := coachExpenseStepStates(evaluation); states != "done,current,remaining,remaining" {
			t.Fatalf("account lookup error on edit step states=%s: %+v", states, evaluation.Steps)
		}
		requireCoachExpenseRowsUnchanged(t, application, before)
	})
}

func TestSupervisorExpenseReportsUnknownWhenFactsUnavailable(t *testing.T) {
	t.Run("closed database", func(t *testing.T) {
		application, graph, draft := newCoachExpenseFixture(t)
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		// The database is closed now, so the before/after row check cannot run.
		// The fixture had exactly one lookup row each and no h_rozmare yet.
		evaluation := application.evaluateSupervisorExpense(graph, sessionInfo{}, draft)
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
			evaluation := application.evaluateSupervisorExpense(graph, sessionInfo{}, draft)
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
		evaluation := application.evaluateSupervisorExpense(graph, sessionInfo{}, draft)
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
	for _, rule := range []string{"E-002", "F-002", "F-003", "G-002"} {
		if !graph.HasActiveRule("evaluator:coach-expense", rule) {
			t.Fatalf("expense coach rule %s is not active in the graph", rule)
		}
	}

	application, _, base := newCoachExpenseFixture(t)
	// The Expenses form state has exactly these keys (empty map in App.jsx);
	// editing adds `id` through mapEdit. The live form bridge's evaluate draft
	// carries editing_id on edit while a direct evaluate caller may send `id`,
	// so both tags have to be decoded and checked.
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

	// Decode an edit shape that only carries `id` and point it at a real row.
	if _, err := application.exec(`INSERT INTO h_rozmare (id_h_rozmare, tarikh_h_rozmare, onvan_hazine, operator_name, mablagh_h_rozmare) VALUES (42, '1405/06/10', ?, ?, 100)`,
		coachExpenseHazineName, coachExpenseOperatorName); err != nil {
		t.Fatal(err)
	}
	var editDraft supervisorExpenseDraft
	if err := json.Unmarshal([]byte(fmt.Sprintf(`{"surface":"expenses","id":42,"hazine_id":%d,"operator_id":%d,"mablagh":100}`, base.HazineID, base.OperatorID)), &editDraft); err != nil {
		t.Fatal(err)
	}
	if editDraft.ID != 42 || editDraft.EditingID != 0 {
		t.Fatalf("UI edit shape (id without editing_id) was not decoded: %+v", editDraft)
	}
	evaluation := application.evaluateSupervisorExpense(graph, sessionInfo{}, editDraft)
	if evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "expense.update" || hasCoachRule(evaluation, "PILOT-EDIT-001") {
		t.Fatalf("id-only edit shape should be allowed against the existing row: %+v", evaluation)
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
		{"edit missing row", func(d *supervisorExpenseDraft) { d.ID = 424242 }},
		{"edit invalid amount", func(d *supervisorExpenseDraft) { d.ID = 42; d.Mablagh = -5 }},
	}
	for _, scenario := range scenarios {
		candidate := base
		scenario.mutate(&candidate)
		evaluation := application.evaluateSupervisorExpense(graph, sessionInfo{}, candidate)
		if len(evaluation.Findings) == 0 {
			t.Fatalf("%s: expected a finding, got %+v", scenario.name, evaluation)
		}
		if hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("%s: expense edits must not use the blanket edit-unknown rule: %+v", scenario.name, evaluation)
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

func TestSupervisorExpenseDeletePreflight(t *testing.T) {
	t.Run("valid target via id is allowed without writing", func(t *testing.T) {
		application, graph, _ := newCoachExpenseFixture(t)
		rowID := insertCoachExpenseRow(t, application)
		before := coachExpenseRowCounts(t, application)
		beforeRow := coachExpenseRowSnapshot(t, application, rowID)

		// A delete draft carries only the target id: create/update field checks
		// must not run on this path.
		evaluation := application.evaluateSupervisorExpense(graph, sessionInfo{}, supervisorExpenseDraft{ID: rowID, Delete: true})
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("valid expense delete should be ALLOW without findings: %+v", evaluation)
		}
		if evaluation.Operation != "expense.delete" || evaluation.Surface != "expenses" ||
			evaluation.EvaluatorID != "evaluator:coach-expense" || evaluation.WorkflowID != "W-J01" ||
			evaluation.GraphVersion != graph.GraphVersion || evaluation.Mode != "coach-readonly" {
			t.Fatalf("expense delete metadata: %+v", evaluation)
		}
		if states := coachExpenseStepStates(evaluation); states != "done,done,done,current" {
			t.Fatalf("expense delete step states=%s: %+v", states, evaluation.Steps)
		}
		if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, "delete=true") || !strings.Contains(evidence, "exists=true") || !strings.Contains(evidence, "expenseByID") {
			t.Fatalf("expense delete target evidence=%q", evidence)
		}
		if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, "finance_projection_cleanup=none") || !strings.Contains(evidence, "F-002") {
			t.Fatalf("expense delete sync evidence=%q", evidence)
		}
		if evidence := evaluation.Steps[3].Evidence; !strings.Contains(evidence, "final_delete=user_confirmed") || !strings.Contains(evidence, "handler_final_check=expenseByID") {
			t.Fatalf("expense delete ready evidence=%q", evidence)
		}
		for _, want := range []string{"حذف", "تأیید", "handler", "expenseByID", "F-002", "مالی", "projection"} {
			if !strings.Contains(evaluation.Summary, want) {
				t.Fatalf("expense delete summary=%q is missing %q", evaluation.Summary, want)
			}
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("expense delete evaluation is not JSON-safe: %v", err)
		}
		requireCoachExpenseRowsUnchanged(t, application, before)
		if after := coachExpenseRowSnapshot(t, application, rowID); after != beforeRow {
			t.Fatalf("expense delete evaluator changed the target row: before=%s after=%s", beforeRow, after)
		}
	})

	t.Run("editing_id is the fallback target and id wins when both are set", func(t *testing.T) {
		application, graph, _ := newCoachExpenseFixture(t)
		rowID := insertCoachExpenseRow(t, application)

		fallback := application.evaluateSupervisorExpense(graph, sessionInfo{}, supervisorExpenseDraft{EditingID: rowID, Delete: true})
		if fallback.GlobalStatus != "ALLOW" || fallback.Operation != "expense.delete" || len(fallback.Findings) != 0 {
			t.Fatalf("editing_id delete fallback should be ALLOW: %+v", fallback)
		}
		preferred := application.evaluateSupervisorExpense(graph, sessionInfo{}, supervisorExpenseDraft{ID: rowID, EditingID: 987654, Delete: true})
		if preferred.GlobalStatus != "ALLOW" || preferred.Operation != "expense.delete" || len(preferred.Findings) != 0 {
			t.Fatalf("id must take precedence over editing_id: %+v", preferred)
		}
		missingPreferred := application.evaluateSupervisorExpense(graph, sessionInfo{}, supervisorExpenseDraft{ID: 987654, EditingID: rowID, Delete: true})
		if missingPreferred.GlobalStatus != "GUIDE" || missingPreferred.Operation != "expense.delete" {
			t.Fatalf("missing id must win over a valid editing_id: %+v", missingPreferred)
		}
		requireCoachExpenseReason(t, missingPreferred, "EXPENSE_NOT_FOUND")
	})

	t.Run("missing target is guided", func(t *testing.T) {
		application, graph, _ := newCoachExpenseFixture(t)
		rowID := insertCoachExpenseRow(t, application)
		before := coachExpenseRowCounts(t, application)

		evaluation := application.evaluateSupervisorExpense(graph, sessionInfo{}, supervisorExpenseDraft{ID: rowID + 1000, Delete: true})
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "expense.delete" {
			t.Fatalf("missing expense delete target status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		if len(evaluation.Findings) != 1 {
			t.Fatalf("missing expense delete target should be one GUIDE: %+v", evaluation.Findings)
		}
		finding := requireCoachExpenseFinding(t, graph, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "EXPENSE_NOT_FOUND" ||
			finding.NextAction == nil || finding.NextAction.Tab != "expenses" || finding.NextAction.Field != "id" ||
			finding.Numbers["edit_id"] != float64(rowID+1000) {
			t.Fatalf("missing expense delete guidance=%+v", finding)
		}
		if states := coachExpenseStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("missing expense delete step states=%s: %+v", states, evaluation.Steps)
		}
		requireCoachExpenseRowsUnchanged(t, application, before)
		if after := coachExpenseRowSnapshot(t, application, rowID); after == "" {
			t.Fatal("missing expense delete target test lost the existing row")
		}
	})

	t.Run("missing editing_id target and absent ids are guided", func(t *testing.T) {
		application, graph, _ := newCoachExpenseFixture(t)
		for name, draft := range map[string]supervisorExpenseDraft{
			"editing_id": {EditingID: 987654, Delete: true},
			"no id":      {Delete: true},
		} {
			evaluation := application.evaluateSupervisorExpense(graph, sessionInfo{}, draft)
			if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "expense.delete" {
				t.Fatalf("%s: status=%s findings=%+v", name, evaluation.GlobalStatus, evaluation.Findings)
			}
			finding := requireCoachExpenseFinding(t, graph, evaluation, "E-002")
			if finding.Decision != "GUIDE" || finding.ReasonCode != "EXPENSE_NOT_FOUND" || finding.NextAction == nil || finding.NextAction.Field != "id" {
				t.Fatalf("%s: guidance=%+v", name, finding)
			}
			if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "G-002") {
				t.Fatalf("%s: delete without target must be one E-002 GUIDE: %+v", name, evaluation.Findings)
			}
		}
	})

	t.Run("closed database is unknown", func(t *testing.T) {
		application, graph, _ := newCoachExpenseFixture(t)
		rowID := insertCoachExpenseRow(t, application)
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := application.evaluateSupervisorExpense(graph, sessionInfo{}, supervisorExpenseDraft{ID: rowID, Delete: true})
		if !evaluation.Success || evaluation.GlobalStatus != "UNKNOWN" || evaluation.Operation != "expense.delete" {
			t.Fatalf("closed database expense delete status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachExpenseFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("closed database expense delete guidance=%+v", finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") {
			t.Fatalf("closed database expense delete must be UNKNOWN G-002 only: %+v", evaluation.Findings)
		}
		if states := coachExpenseStepStates(evaluation); states != "current,remaining,remaining,remaining" {
			t.Fatalf("closed database expense delete step states=%s: %+v", states, evaluation.Steps)
		}
	})

	t.Run("missing h_rozmare table is unknown", func(t *testing.T) {
		application, graph, _ := newCoachExpenseFixture(t)
		rowID := insertCoachExpenseRow(t, application)
		if _, err := application.exec(`DROP TABLE h_rozmare`); err != nil {
			t.Fatal(err)
		}
		evaluation := application.evaluateSupervisorExpense(graph, sessionInfo{}, supervisorExpenseDraft{ID: rowID, Delete: true})
		if evaluation.GlobalStatus != "UNKNOWN" || evaluation.Operation != "expense.delete" {
			t.Fatalf("missing h_rozmare delete status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireCoachExpenseFinding(t, graph, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("missing h_rozmare delete guidance=%+v", finding)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "E-002") {
			t.Fatalf("missing h_rozmare delete must be UNKNOWN G-002 only: %+v", evaluation.Findings)
		}
	})

	t.Run("delete flag decodes and create/update paths are unchanged", func(t *testing.T) {
		var decoded supervisorExpenseDraft
		if err := json.Unmarshal([]byte(`{"id":7,"editing_id":8,"delete":true}`), &decoded); err != nil {
			t.Fatal(err)
		}
		if !decoded.Delete || decoded.ID != 7 || decoded.EditingID != 8 {
			t.Fatalf("expense delete JSON flag did not decode: %+v", decoded)
		}

		application, graph, draft := newCoachExpenseFixture(t)
		created := application.evaluateSupervisorExpense(graph, sessionInfo{}, draft)
		if created.Operation != "expense.create" || created.GlobalStatus != "ALLOW" || len(created.Findings) != 0 {
			t.Fatalf("create path changed: %+v", created)
		}
		rowID := insertCoachExpenseRow(t, application)
		edit := draft
		edit.ID = rowID
		updated := application.evaluateSupervisorExpense(graph, sessionInfo{}, edit)
		if updated.Operation != "expense.update" || updated.GlobalStatus != "ALLOW" || len(updated.Findings) != 0 {
			t.Fatalf("update path changed: %+v", updated)
		}
		invalid := supervisorExpenseDraft{ID: rowID}
		guided := application.evaluateSupervisorExpense(graph, sessionInfo{}, invalid)
		if guided.Operation != "expense.update" || guided.GlobalStatus != "GUIDE" {
			t.Fatalf("delete=false update validation changed: %+v", guided)
		}
		if _, ok := coachExpenseFindingByReason(guided, "DRAFT_INCOMPLETE"); !ok {
			t.Fatalf("delete=false update should still report missing fields: %+v", guided.Findings)
		}
	})
}

func TestSupervisorExpenseAccountsUseCallerSessionTenant(t *testing.T) {
	application, graph, draft := newCoachExpenseFixture(t)
	useRealCoachExpenseAccountLookup(t)
	before := coachExpenseRowCounts(t, application)

	// The production lookup reads the same public tenant registry and financial
	// workspace state as loadFinancialAccounts. SQLite can host those tables in
	// an attached public schema, so this exercises the real lookup without a
	// Postgres dependency. The postgres dialect is needed only for the lookup's
	// production guard; SQLite accepts the rebound $N placeholders.
	for _, stmt := range []string{
		`ATTACH DATABASE ':memory:' AS public`,
		`CREATE TABLE public.operational_tenants (id INTEGER PRIMARY KEY AUTOINCREMENT, external_company_id INTEGER, company_name TEXT, schema_name TEXT, active INTEGER NOT NULL)`,
		`CREATE TABLE public.financial_workspace_states (company_id INTEGER PRIMARY KEY, state TEXT NOT NULL)`,
		`INSERT INTO public.operational_tenants (id, external_company_id, company_name, schema_name, active) VALUES
			(1, 101, 'Default tenant', 'tenant_default', 1),
			(2, 202, 'Other tenant', 'tenant_other', 1)`,
		`INSERT INTO public.financial_workspace_states (company_id, state) VALUES
			(101, '{"accounts":[{"id":"default-bank","name":"Default bank"}]}'),
			(202, '{"accounts":[{"id":"other-bank","name":"Other bank"}]}')`,
	} {
		if _, err := application.exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	application.defaultSchema = "tenant_default"
	application.dialect = "postgres"

	for _, tc := range []struct {
		name       string
		session    sessionInfo
		payAccount string
		wantStatus string
	}{
		{
			name:       "local session schema selects the other tenant",
			session:    sessionInfo{Schema: "tenant_other"},
			payAccount: "other-bank",
			wantStatus: "ALLOW",
		},
		{
			name:       "default tenant account does not leak into another session schema",
			session:    sessionInfo{Schema: "tenant_other"},
			payAccount: "default-bank",
			wantStatus: "GUIDE",
		},
		{
			name:       "portal session company id selects the other tenant",
			session:    sessionInfo{CompanyID: 202},
			payAccount: "other-bank",
			wantStatus: "ALLOW",
		},
		{
			name:       "portal session company id does not see the default tenant workspace",
			session:    sessionInfo{CompanyID: 202},
			payAccount: "default-bank",
			wantStatus: "GUIDE",
		},
		{
			name:       "session company id takes precedence over the schema name",
			session:    sessionInfo{CompanyID: 202, Schema: "tenant_default"},
			payAccount: "other-bank",
			wantStatus: "ALLOW",
		},
		{
			name:       "empty session falls back to the default tenant",
			session:    sessionInfo{},
			payAccount: "default-bank",
			wantStatus: "ALLOW",
		},
	} {
		candidate := draft
		candidate.PayAccount = tc.payAccount
		candidate.PayAccountName = ""
		evaluation := application.evaluateSupervisorExpense(graph, tc.session, candidate)
		if evaluation.GlobalStatus != tc.wantStatus {
			t.Fatalf("%s: status=%s want=%s findings=%+v", tc.name, evaluation.GlobalStatus, tc.wantStatus, evaluation.Findings)
		}
		if tc.wantStatus == "GUIDE" {
			finding := requireCoachExpenseReason(t, evaluation, "INVALID_PAY_ACCOUNT")
			if finding.RuleID != "E-002" || finding.Decision != "GUIDE" {
				t.Fatalf("%s: account guidance=%+v", tc.name, finding)
			}
		}
	}

	requireCoachExpenseRowsUnchanged(t, application, before)
}
