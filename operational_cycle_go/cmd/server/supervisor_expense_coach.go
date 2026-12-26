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
	Delete         bool    `json:"delete"`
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

// supervisorExpenseEditFinanceNote is the edit-specific counterpart of the
// finance-boundary note above. expenses() has no status or finance lock on its
// UPDATE branch: it updates the operational row and the financial workspace
// later refreshes its projection from it. The typed finance-core document is
// only posted when an expense is created, so an edit can leave it stale. That
// is a WARN in the summary, not a blocking finding: the handler accepts the
// update and a valid edit stays ALLOW.
const supervisorExpenseEditFinanceNote = "هشدار WARN (F-002 — ویرایش): این ذخیره رکورد موجود هزینهٔ عملیاتی را به‌روز می‌کند؛ همگام‌سازی بعدی فضای مالی projection هزینه/گردش را با مقدار جدید تنظیم می‌کند اما سند هستهٔ مالی را به‌روز یا ابطال نمی‌کند. پیش از ذخیره با حسابدار هماهنگ کن و پس از آن مالی را بازبینی کن."

// supervisorExpenseAccountLookup returns the accounts the Expenses form can
// choose from. The default implementation mirrors the account list behind
// GET /api/financial-accounts (public.financial_workspace_states.state.accounts)
// for the caller's tenant/session. It is a variable so the SQLite-only server
// tests - where the real handler always returns an empty list - can supply a
// deterministic account list; production always uses the real lookup below.
var supervisorExpenseAccountLookup = func(a *app, session sessionInfo) ([]supervisorExpenseAccount, error) {
	return a.supervisorExpenseWorkspaceAccounts(session)
}

// supervisorExpenseWorkspaceAccounts repeats the read side of
// loadFinancialAccounts and the financialAccounts handler, but surfaces errors
// so a failed read becomes G-002 UNKNOWN instead of "account not found".
//
// The caller's session is the tenant source of truth: its company id wins, and
// otherwise the company is resolved from the session's schema. Like
// loadFinancialAccounts, the default schema is only a fallback when the
// session carries no schema; it must never override another tenant's schema.
func (a *app) supervisorExpenseWorkspaceAccounts(session sessionInfo) ([]supervisorExpenseAccount, error) {
	if a.dialect != "postgres" {
		// financialAccounts returns {"accounts":[]} for every non-Postgres
		// deployment, so the same empty list is the truthful lookup result.
		return nil, nil
	}
	schema := a.defaultSchema
	if strings.TrimSpace(session.Schema) != "" {
		schema = session.Schema
	}
	companyID := session.CompanyID
	if companyID <= 0 {
		// Portal sessions carry the company id; a local login session does not,
		// so resolve it from the tenant registry by the session's schema, using
		// the same precedence as loadFinancialAccounts.
		if strings.TrimSpace(schema) == "" {
			return nil, fmt.Errorf("session and default schema are not configured")
		}
		var resolvedCompanyID sql.NullInt64
		if err := a.queryRow(`SELECT external_company_id FROM public.operational_tenants WHERE schema_name=? AND active=1 ORDER BY id LIMIT 1`, schema).Scan(&resolvedCompanyID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				// loadFinancialAccounts answers an empty list in this situation.
				return nil, nil
			}
			return nil, err
		}
		if !resolvedCompanyID.Valid || resolvedCompanyID.Int64 <= 0 {
			// The legacy internal tenant has no external company: the handler
			// cannot read a financial workspace for it either and returns [].
			return nil, nil
		}
		companyID = resolvedCompanyID.Int64
	}
	var raw []byte
	if err := a.queryRow(`SELECT state FROM public.financial_workspace_states WHERE company_id=?`, companyID).Scan(&raw); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	if len(raw) == 0 || strings.TrimSpace(string(raw)) == "null" {
		return nil, nil
	}
	var state struct {
		Accounts []map[string]any `json:"accounts"`
	}
	if err := json.Unmarshal(raw, &state); err != nil {
		return nil, fmt.Errorf("financial workspace accounts: %w", err)
	}
	rows := state.Accounts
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
// mirrors the checks in expenses(): a valid cost title (hazine.id_hazine) and
// operator (operator_name.id_operator), an optional subgroup (weaver_name)
// that must exist when selected, a finite positive mablagh, the optional
// tarikh normalized by normalizeExpenseTarikh, and a pay_account that is in
// the financial-accounts list. A blank pay_account is allowed exactly as the
// handler allows it; the financial sync then falls back to its default
// account.
//
// Editing (id or editing_id > 0) uses the same field rules and first checks
// that the h_rozmare row expenses() would UPDATE still exists: its update
// branch answers 404 when no row matches. The handler has no other update
// restriction (no status or finance lock); the finance-core staleness noted
// above stays a summary WARN for edits. Every read error becomes G-002
// UNKNOWN. Nothing is written.
func (a *app) evaluateSupervisorExpense(graph *supervisorgraph.Graph, session sessionInfo, draft supervisorExpenseDraft) supervisorEvaluation {
	if draft.Delete {
		return a.evaluateSupervisorExpenseDelete(graph, draft)
	}
	// expenses() switches to its UPDATE branch on id > 0 and reads only `id`
	// from the POST body; editing_id is the draft-only marker the form bridge
	// sends. Prefer id (the handler's choice) and fall back to editing_id so
	// both draft shapes an evaluate caller can send resolve the same target.
	editID := draft.ID
	if editID <= 0 {
		editID = draft.EditingID
	}
	operation := "expense.create"
	if editID > 0 {
		operation = "expense.update"
	}
	evaluation, _ := newSupervisorCoachEvaluation(graph, "expenses", operation)
	if editID > 0 {
		// The handler's UPDATE ... WHERE id_h_rozmare=? affects no row for a
		// missing id and answers 404. This SELECT checks the same condition
		// without changing the record.
		var existingID int64
		err := a.queryRow(`SELECT id_h_rozmare FROM h_rozmare WHERE id_h_rozmare=?`, editID).Scan(&existingID)
		switch {
		case err == nil:
		case errors.Is(err, sql.ErrNoRows):
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-002", Decision: "GUIDE", ReasonCode: "EXPENSE_NOT_FOUND",
				Message:    fmt.Sprintf("رکورد هزینهٔ در حال ویرایش با شناسهٔ %d پیدا نشد؛ احتمالاً قبلاً حذف شده است. صفحه را تازه‌سازی کن و رکورد موجود را دوباره برای ویرایش انتخاب کن.", editID),
				Numbers:    map[string]float64{"edit_id": float64(editID)},
				NextAction: &supervisorNext{Tab: "expenses", Label: "تازه‌سازی فهرست هزینه‌ها", Field: "id"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		default:
			addSupervisorUnknown(&evaluation, "خواندن رکورد هزینهٔ در حال ویرایش انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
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
	if editID > 0 {
		fieldEvidence = fmt.Sprintf("edit_id=%d exists=true ", editID) + fieldEvidence
	}
	if draft.WeaverID > 0 {
		fieldEvidence += fmt.Sprintf(" weaver_id=%d weaver=%s", draft.WeaverID, weaverName)
	}
	setSupervisorStep(&evaluation, "draft_fields", "done", fieldEvidence)

	payAccount := strings.TrimSpace(draft.PayAccount)
	accountEvidence := "pay_account=not_set"
	if payAccount != "" {
		accounts, err := supervisorExpenseAccountLookup(a, session)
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
	syncEvidence := "finance_write=false sync_trigger=financial-workspace-open rules=F-002,F-003"
	if editID > 0 {
		syncEvidence = fmt.Sprintf("edit_id=%d finance_write=false finance_core_update=false projection_sync=on-financial-workspace-open rules=F-002,F-003", editID)
	}
	setSupervisorStep(&evaluation, "sync_effect", "done", syncEvidence)
	finishSupervisorEvaluation(&evaluation)
	// The finance-boundary warning does not block an otherwise valid
	// operational draft, so it lives in the summary (F-003) instead of adding
	// a WARN finding that would turn this ALLOW into WARN.
	evaluation.Summary = strings.TrimSpace(evaluation.Summary + " " + supervisorExpenseFinanceNote)
	if editID > 0 {
		evaluation.Summary = strings.TrimSpace(evaluation.Summary + " " + supervisorExpenseEditFinanceNote)
	}
	return evaluation
}

// evaluateSupervisorExpenseDelete is the read-only delete preflight for the
// Expenses form. expenseByID() runs only
// `DELETE FROM h_rozmare WHERE id_h_rozmare=?`: it has no existence check,
// status lock or dependency guard, and the finance sync in
// operational_expense_auto_sync.go is an upsert that never removes or voids the
// expense/movement projection of a deleted h_rozmare row. There is therefore no
// handler-blocked dependency to mirror. This evaluator still verifies that the
// target row exists (a delete of a missing row must not be presented as a
// successful candidate), then reports the handler's unconditional delete and
// its financial side effect in the summary. It never calls DELETE: the final
// delete remains the user's confirmed action and the handler's own decision.
func (a *app) evaluateSupervisorExpenseDelete(graph *supervisorgraph.Graph, draft supervisorExpenseDraft) supervisorEvaluation {
	editID := draft.ID
	if editID <= 0 {
		editID = draft.EditingID
	}
	evaluation, _ := newSupervisorCoachEvaluation(graph, "expenses", "expense.delete")
	if editID <= 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "EXPENSE_NOT_FOUND",
			Message:    "شناسهٔ رکورد هزینه برای حذف مشخص نیست؛ رکورد موجود را از فهرست هزینه‌ها انتخاب کن و دوباره تلاش کن.",
			NextAction: &supervisorNext{Tab: "expenses", Label: "انتخاب رکورد هزینه برای حذف", Field: "id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	var existingID int64
	err := a.queryRow(`SELECT id_h_rozmare FROM h_rozmare WHERE id_h_rozmare=?`, editID).Scan(&existingID)
	switch {
	case err == nil:
	case errors.Is(err, sql.ErrNoRows):
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "EXPENSE_NOT_FOUND",
			Message:    fmt.Sprintf("رکورد هزینهٔ در حال حذف با شناسهٔ %d پیدا نشد؛ احتمالاً قبلاً حذف شده است. صفحه را تازه‌سازی کن و رکورد موجود را دوباره انتخاب کن.", editID),
			Numbers:    map[string]float64{"edit_id": float64(editID)},
			NextAction: &supervisorNext{Tab: "expenses", Label: "تازه‌سازی فهرست هزینه‌ها", Field: "id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	default:
		addSupervisorUnknown(&evaluation, "خواندن رکورد هزینهٔ در حال حذف انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	setSupervisorStep(&evaluation, "draft_fields", "done",
		fmt.Sprintf("delete=true expense_id=%d exists=true handler=expenseByID", editID))
	setSupervisorStep(&evaluation, "amount_account", "done",
		"delete=true amount_account=not_applicable_for_delete handler_has_no_field_guard=true")
	setSupervisorStep(&evaluation, "sync_effect", "done",
		fmt.Sprintf("delete=true expense_id=%d finance_projection_cleanup=none warn=F-002 handler_finance_guard=none", editID))
	finishSupervisorEvaluation(&evaluation)
	setSupervisorStep(&evaluation, "ready", "current",
		fmt.Sprintf("delete=true expense_id=%d final_delete=user_confirmed handler_final_check=expenseByID awaits_handler=true; coach_deleted=false", editID))
	evaluation.Summary = fmt.Sprintf("پیش‌بررسی حذف هزینهٔ شمارهٔ %d: رکورد در h_rozmare وجود دارد. handler هزینه (expenseByID) فقط «DELETE FROM h_rozmare WHERE id_h_rozmare=?» را اجرا می‌کند و هیچ گارد وابستگی، وضعیت یا قفل مالی ندارد. حذف نهایی فقط با تأیید خود کاربر و بررسی نهایی همان handler انجام می‌شود؛ جوجو فقط می‌خواند و چیزی حذف نمی‌کند. هشدار WARN (F-002): همگام‌سازی مالی این حذف را دنبال نمی‌کند و projection هزینه/گردش ساخته‌شده از این رکورد را پاک یا ابطال نمی‌کند؛ سند هستهٔ مالی هم دست‌نخورده می‌ماند، پس پیش از حذف با حسابدار هماهنگ کن.", editID)
	return evaluation
}
