package main

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"textile-operational-cycle/internal/supervisorgraph"
)

// supervisorInitialDraft mirrors the draft the «اطلاعات اولیه» page sends for
// pre-save guidance on the "initial" surface (W-S01): adding one new item to
// one of the editable master-data lists.
//
// EditingID is the id of the row the form is changing and OriginalName is the
// previous name of that row. Either one marks the draft as an edit. The draft
// has no delete flag: deleting (archiving) a list item is not supported by the
// live coach at all, and an edit-shaped draft is answered with UNKNOWN rather
// than being treated as a new add.
type supervisorInitialDraft struct {
	Kind         string `json:"kind"`
	Name         string `json:"name"`
	EditingID    int64  `json:"editing_id"`
	OriginalName string `json:"original_name"`
}

// evaluateSupervisorInitial is read-only pre-save guidance for W-S01, adding a
// new item to the «اطلاعات اولیه» page. The page's BasicDataManager posts to
// /api/basic/{kind} and basic() accepts exactly the kinds basicMap() knows.
// The coach deliberately calls basicMap() instead of keeping a second list, so
// the guidance and the API/UI (App.jsx basicDefs) cannot drift apart. The
// allowed kinds are: customers, yarns, fabrics, warpers, beams, tiers,
// operators, drivers, costs, weavers, serviceTypes, spareParts, labelHeaders.
//
// The checks mirror basic()'s POST branch:
//
//   - kind must be one of those basicMap() kinds (trimmed, exact case);
//   - name is trimmed and must not be empty, exactly as the handler stores it;
//   - a name already present for the same kind is a GUIDE, because the
//     handler's lookup is by exact `name=?` equality in that kind's own table.
//     The lookup is case-sensitive like SQLite's/PostgreSQL's default `=`, and
//     it does not normalise Arabic/Persian letters or inner whitespace. A row
//     in a different kind's table, or a name differing only in case, is not a
//     duplicate. Rows with is_active=0 still match: POST on an archived name
//     restores that same option instead of creating a new one, so it is
//     reported as a duplicate too (never reactivated here).
//
// Editing is UNKNOWN (PILOT-EDIT-001): the live draft cannot be checked
// safely against the row it would replace, and delete/archive is not
// supported by this coach. Every read error becomes G-002 UNKNOWN; the only
// database statement is one SELECT in the kind's table, and nothing is
// inserted, updated, archived, restored or otherwise written. Steps are marked
// done only after their fact was verified: draft presence, kind validity and
// name uniqueness.
func (a *app) evaluateSupervisorInitial(graph *supervisorgraph.Graph, draft supervisorInitialDraft) supervisorEvaluation {
	evaluation, _ := newSupervisorCoachEvaluation(graph, "initial", "basic_data.create")
	if draft.EditingID > 0 || strings.TrimSpace(draft.OriginalName) != "" {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "PILOT-EDIT-001", Decision: "UNKNOWN", ReasonCode: "EDIT_NOT_SUPPORTED",
			Message: "راهنمای زنده فعلاً فقط برای افزودن مورد جدید به اطلاعات اولیه است؛ برای ویرایش یا حذف از اعتبارسنجی خود فرم و سرور استفاده کن.",
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	kind := strings.TrimSpace(draft.Kind)
	name := strings.TrimSpace(draft.Name)
	missing := make([]string, 0, 2)
	if kind == "" {
		missing = append(missing, "نوع اطلاعات اولیه")
	}
	if name == "" {
		missing = append(missing, "نام")
	}
	if len(missing) > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "DRAFT_INCOMPLETE",
			Message:    "برای بررسی ثبت مورد جدید در اطلاعات اولیه این موارد را کامل کن: " + supervisorMissingList(missing) + ".",
			NextAction: &supervisorNext{Tab: "initial", Label: "تکمیل فرم اطلاعات اولیه", Field: "form"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	setSupervisorStep(&evaluation, "draft_fields", "done", fmt.Sprintf("fields=complete kind=%s name=%s", kind, name))

	table, idCol, nameCol, ok := basicMap(kind)
	if !ok {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_KIND",
			Message:    "نوع اطلاعات اولیهٔ انتخاب‌شده معتبر نیست؛ آن را از فهرست نوع‌های اطلاعات اولیه انتخاب کن.",
			NextAction: &supervisorNext{Tab: "initial", Label: "اصلاح نوع اطلاعات اولیه", Field: "kind"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	setSupervisorStep(&evaluation, "kind_valid", "done", fmt.Sprintf("kind=%s allowed=true", kind))

	// This is the same lookup basic() does before deciding INSERT, restore or
	// no-op. It reads both active and archived rows on purpose. The statement
	// is the only database access of this evaluator and it is a SELECT.
	var existingID int64
	var active int
	err := a.queryRow(fmt.Sprintf("SELECT %s, COALESCE(is_active,1) FROM %s WHERE %s=?",
		quoteIdent(idCol), quoteIdent(table), quoteIdent(nameCol)), name).Scan(&existingID, &active)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		addSupervisorUnknown(&evaluation, "خواندن فهرست اطلاعات اولیه انجام نشد؛ یکتا بودن نام نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if err == nil {
		message := fmt.Sprintf("نام «%s» قبلاً برای همین نوع اطلاعات اولیه ثبت شده است؛ برای مورد جدید نام دیگری انتخاب کن.", name)
		if active == 0 {
			message = fmt.Sprintf("نام «%s» قبلاً برای همین نوع اطلاعات اولیه ثبت شده و در حال حاضر بایگانی است؛ ثبت دوبارهٔ آن همان گزینه را به فهرست برمی‌گرداند، نه یک مورد تازه.", name)
		}
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "DUPLICATE_NAME",
			Message:    message,
			NextAction: &supervisorNext{Tab: "initial", Label: "اصلاح نام", Field: "name"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	setSupervisorStep(&evaluation, "name_unique", "done", fmt.Sprintf("kind=%s name=%s unique=true", kind, name))
	finishSupervisorEvaluation(&evaluation)
	return evaluation
}
