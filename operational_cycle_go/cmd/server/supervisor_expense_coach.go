package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"textile-operational-cycle/internal/supervisorgraph"
)

// supervisorExpenseDraft mirrors the fields the Expenses form sends as live
// context for the read-only expense coach. The regular expenses POST uses the
// same names (plus id for editing). Evaluating this draft is SELECT-only: it
// never inserts/updates h_rozmare and never touches a financial table.
type supervisorExpenseDraft struct {
	ID             int64   `json:"id"`
	EditingID      int64   `json:"editing_id"`
	HazineID       int64   `json:"hazine_id"`
	OperatorID     int64   `json:"operator_id"`
	WeaverID       int64   `json:"weaver_id"`
	Mablagh        float64 `json:"mablagh"`
	Description    string  `json:"description"`
	SanadNo        string  `json:"sanad_no"`
	Tarikh         string  `json:"tarikh"`
	PayAccount     string  `json:"pay_account"`
	PayAccountName string  `json:"pay_account_name"`
}

// supervisorExpenseAccount is one entry of the payment-account list that the
// Expenses form reads from GET /api/financial-accounts.
type supervisorExpenseAccount struct {
	ID   string
	Name string
}

// The finance-boundary reminder is deliberately worded from the graph's F-003
// rule: JoJo only guides the operational form; the financial workspace owns
// the expense/movement projection and the finance-core transaction. It has no
// financial write authority. F-002 is the delete/edit counterpart: changing
// the operational row may change the financial projection without updating or
// voiding the core document, so an accountant must review it.
const supervisorExpenseFinanceNote = "هشدار WARN (F-003 — مرز مالی): جوجو فقط رابط عملیات است و اختیار مالی ندارد؛ این ثبت فقط هزینهٔ عملیاتی را ذخیره می‌کند و همگام‌سازی با فضای مالی، هزینه/گردش و سند هستهٔ مالی هنگام بازکردن فضای مالی توسط بخش مالی انجام می‌شود. جوجو در مالی چیزی نمی‌نویسد یا تأیید نمی‌کند. هشدار WARN (F-002): ویرایش یا حذف بعدی هزینه ممکن است projection مالی را تغییر دهد ولی سند هستهٔ مالی را به‌روز/ابطال نکند؛ پیش از آن با حسابدار هماهنگ کن."

// supervisorExpenseAccountLookup returns the accounts the Expenses form can
// choose from. The default implementation mirrors the account list behind
// GET /api/financial-accounts (public.financial_workspace_states.state.accounts)
// for the tenant of a.defaultSchema. It is a variable so the SQLite-only server
// tests - where the real handler always returns an empty list - can supply a
// deterministic account list; production always uses the real lookup below.
var supervisorExpenseAccountLookup = func(a *app) ([]supervisorExpenseAccount, error) {
	return a.supervisorExpenseWorkspaceAccounts()
}

// supervisorExpenseWorkspaceAccounts repeats the read side of
// loadFinancialAccounts, but surfaces errors so a failed read becomes G-002
// UNKNOWN instead of "account not found".
//
// /api/financial-accounts resolves the company from the session. This
// evaluator has no session in its signature, so it resolves the company for
// the default schema. For local admin sessions that is the same company the
// handler uses; a portal session whose company has its own workspace accounts
// may need the wiring to pass session context for an exact match.
func (a *app) supervisorExpenseWorkspaceAccounts() ([]supervisorExpenseAccount, error) {
	if a.dialect != "postgres" {
		// financialAccounts returns {"accounts":[]} for every non-Postgres
		// deployment, so the same empty list is the truthful lookup result.
		return nil, nil
	}
	schema := strings.TrimSpace(a.defaultSchema)
	if schema == "" {
		return nil, fmt.Errorf("default schema is not configured")
	}
	var companyID sql.NullInt64
	if err := a.queryRow(`SELECT external_company_id FROM public.operational_tenants WHERE schema_name=? AND active=1 ORDER BY id LIMIT 1`, schema).Scan(&companyID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// loadFinancialAccounts answers an empty list in this situation.
			return nil, nil
		}
		return nil, err
	}
	if !companyID.Valid || companyID.Int64 <= 0 {
		// The legacy internal tenant has no external company: the handler
		// cannot read a financial workspace for it either and returns [].
		return nil, nil
	}
	var raw []byte
	if err := a.queryRow(`SELECT COALESCE(state->'accounts','[]'::jsonb) FROM public.financial_workspace_states WHERE company_id=?`, companyID.Int64).Scan(&raw); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("financial workspace accounts: %w", err)
	}
	out := make([]supervisorExpenseAccount, 0, len(rows))
	for _, row := range rows {
		id, name := strings.TrimSpace(fmt.Sprint(row["id"])), strings.TrimSpace(fmt.Sprint(row["name"]))
		if id == "" || id == "<nil>" || name == "" || name == "<nil>" {
			continue
		}
		out = append(out, supervisorExpenseAccount{ID: id, Name: name})
	}
	return out, nil
}

// supervisorExpenseAccountName finds the chosen account in the same list the
// Expenses form renders. An empty account id is never a match.
func supervisorExpenseAccountName(accounts []supervisorExpenseAccount, payAccount string) (string, bool) {
	payAccount = strings.TrimSpace(payAccount)
	if payAccount == "" {
		return "", false
	}
	for _, account := range accounts {
		if strings.TrimSpace(account.ID) == payAccount {
			return strings.TrimSpace(account.Name), true
		}
	}
	return "", false
}

// evaluateSupervisorExpense is read-only pre-save guidance for W-J01. It
// mirrors the new-record checks in expenses(): a valid cost title
// (hazine.id_hazine) and operator (operator_name.id_operator), an optional
// subgroup (weaver_name) that must exist when selected, a finite positive
// mablagh, the optional tarikh normalized by normalizeExpenseTarikh, and a
// pay_account that is in the financial-accounts list. A blank pay_account is
// allowed exactly as the handler allows it; the financial sync then falls back
// to its default account. Editing (id or editing_id > 0) is UNKNOWN because the
// live draft cannot be checked safely against the record it would replace.
// Every read error becomes G-002 UNKNOWN. Nothing is written.
func (a *app) evaluateSupervisorExpense(graph *supervisorgraph.Graph, draft supervisorExpenseDraft) supervisorEvaluation {
	evaluation, _ := newSupervisorCoachEvaluation(graph, "expenses", "expense.create")
	if draft.ID > 0 || draft.EditingID > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "PILOT-EDIT-001", Decision: "UNKNOWN", ReasonCode: "EDIT_NOT_SUPPORTED",
			Message: "راهنمای زنده فعلاً فقط برای ثبت هزینهٔ جدید است؛ برای ویرایش از اعتبارسنجی خود فرم و سرور استفاده کن و پیش از تغییر یا حذف با حسابدار هماهنگ کن.",
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	mablaghFinite := finiteSalonNumber(draft.Mablagh)
	tarikh := strings.TrimSpace(draft.Tarikh)
	normalizedTarikh, tarikhInvalid := "", false
	if tarikh != "" {
		normalized, err := normalizeExpenseTarikh(tarikh)
		if err != nil {
			tarikhInvalid = true
		} else {
			normalizedTarikh = normalized
		}
	}

	missing := make([]string, 0, 3)
	if draft.HazineID <= 0 {
		missing = append(missing, "عنوان هزینه")
	}
	if draft.OperatorID <= 0 {
		missing = append(missing, "ثبت‌کننده")
	}
	if draft.Mablagh == 0 {
		missing = append(missing, "مبلغ")
	}
	if len(missing) > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "DRAFT_INCOMPLETE",
			Message:    "برای بررسی ثبت هزینه این موارد را کامل کن: " + supervisorMissingList(missing) + ".",
			NextAction: &supervisorNext{Tab: "expenses", Label: "تکمیل فرم هزینه", Field: "form"},
		})
	}
	if !mablaghFinite || draft.Mablagh < 0 {
		finding := supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_AMOUNT",
			Message:    "مبلغ هزینه باید عددی متناهی و بزرگ‌تر از صفر باشد.",
			NextAction: &supervisorNext{Tab: "expenses", Label: "اصلاح مبلغ هزینه", Field: "mablagh"},
		}
		if mablaghFinite {
			// A non-finite amount cannot be encoded in the JSON response.
			finding.Numbers = map[string]float64{"mablagh": draft.Mablagh}
		}
		addSupervisorFinding(&evaluation, finding)
	}
	if tarikhInvalid {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_TARIKH",
			Message:    "قالب تاریخ هزینه معتبر نیست؛ مثل ۱۴۰۵/۰۶/۱۵ وارد کن. تاریخ میلادی و ارقام فارسی هم پذیرفته می‌شود.",
			NextAction: &supervisorNext{Tab: "expenses", Label: "اصلاح تاریخ هزینه", Field: "tarikh"},
		})
	}
	if len(evaluation.Findings) > 0 {
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	hazineName, hazineErr := a.nameByID("hazine", "id_hazine", "onvan_hazine", draft.HazineID)
	operatorName, operatorErr := a.nameByID("operator_name", "id_operator", "name_operator", draft.OperatorID)
	weaverName, weaverErr := "", error(nil)
	if draft.WeaverID > 0 {
		weaverName, weaverErr = a.nameByID("weaver_name", "id_weaver", "name_weaver", draft.WeaverID)
	}
	for _, err := range []error{hazineErr, operatorErr, weaverErr} {
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			addSupervisorUnknown(&evaluation, "خواندن عنوان هزینه، ثبت‌کننده یا زیرگروه از اطلاعات اولیه انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
	}

	invalidRefs := false
	if errors.Is(hazineErr, sql.ErrNoRows) {
		invalidRefs = true
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_HAZINE",
			Message:    fmt.Sprintf("عنوان هزینهٔ انتخاب‌شده با شناسهٔ %d در اطلاعات اولیه پیدا نشد؛ آن را از فهرست هزینه‌ها دوباره انتخاب کن.", draft.HazineID),
			Numbers:    map[string]float64{"hazine_id": float64(draft.HazineID)},
			NextAction: &supervisorNext{Tab: "expenses", Label: "انتخاب مجدد عنوان هزینه", Field: "hazine_id"},
		})
	}
	if errors.Is(operatorErr, sql.ErrNoRows) {
		invalidRefs = true
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_OPERATOR",
			Message:    fmt.Sprintf("ثبت‌کنندهٔ انتخاب‌شده با شناسهٔ %d در اطلاعات اولیه پیدا نشد؛ آن را از فهرست ثبت‌کنندگان دوباره انتخاب کن.", draft.OperatorID),
			Numbers:    map[string]float64{"operator_id": float64(draft.OperatorID)},
			NextAction: &supervisorNext{Tab: "expenses", Label: "انتخاب مجدد ثبت‌کننده", Field: "operator_id"},
		})
	}
	if errors.Is(weaverErr, sql.ErrNoRows) {
		invalidRefs = true
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_WEAVER",
			Message:    fmt.Sprintf("زیرگروه انتخاب‌شده با شناسهٔ %d در اطلاعات اولیه پیدا نشد؛ آن را دوباره انتخاب کن یا خالی بگذار.", draft.WeaverID),
			Numbers:    map[string]float64{"weaver_id": float64(draft.WeaverID)},
			NextAction: &supervisorNext{Tab: "expenses", Label: "انتخاب مجدد زیرگروه", Field: "weaver_id"},
		})
	}
	if invalidRefs {
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	tarikhEvidence := normalizedTarikh
	if tarikhEvidence == "" {
		tarikhEvidence = "empty->today(" + jalaliToday() + ")"
	}
	fieldEvidence := fmt.Sprintf("fields=complete hazine_id=%d hazine=%s operator_id=%d operator=%s mablagh=%.3f tarikh=%s",
		draft.HazineID, hazineName, draft.OperatorID, operatorName, draft.Mablagh, tarikhEvidence)
	if draft.WeaverID > 0 {
		fieldEvidence += fmt.Sprintf(" weaver_id=%d weaver=%s", draft.WeaverID, weaverName)
	}
	setSupervisorStep(&evaluation, "draft_fields", "done", fieldEvidence)

	payAccount := strings.TrimSpace(draft.PayAccount)
	accountEvidence := "pay_account=not_set"
	if payAccount != "" {
		accounts, err := supervisorExpenseAccountLookup(a)
		if err != nil {
			addSupervisorUnknown(&evaluation, "خواندن فهرست حساب‌های مالی انجام نشد؛ تطبیق حساب پرداخت‌کننده نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		accountName, found := supervisorExpenseAccountName(accounts, payAccount)
		if !found {
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_PAY_ACCOUNT",
				Message:    fmt.Sprintf("حساب پرداخت‌کننده «%s» در فهرست حساب‌های مالی پیدا نشد؛ آن را دوباره از فهرست انتخاب کن. حساب نامعتبر در همگام‌سازی مالی نادیده گرفته می‌شود و حساب پیش‌فرض مالی استفاده خواهد شد.", payAccount),
				NextAction: &supervisorNext{Tab: "expenses", Label: "انتخاب مجدد حساب پرداخت‌کننده", Field: "pay_account"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		accountEvidence = "pay_account=" + payAccount
		if accountName != "" {
			accountEvidence += " account_name=" + accountName
		}
	}
	setSupervisorStep(&evaluation, "amount_account", "done",
		fmt.Sprintf("mablagh=%.3f %s", draft.Mablagh, accountEvidence))
	setSupervisorStep(&evaluation, "sync_effect", "done",
		"finance_write=false sync_trigger=financial-workspace-open rules=F-002,F-003")
	finishSupervisorEvaluation(&evaluation)
	// The finance-boundary warning does not block an otherwise valid
	// operational draft, so it lives in the summary (F-003) instead of adding
	// a WARN finding that would turn this ALLOW into WARN.
	evaluation.Summary = strings.TrimSpace(evaluation.Summary + " " + supervisorExpenseFinanceNote)
	return evaluation
}
