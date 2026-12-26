package main

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"textile-operational-cycle/internal/supervisorgraph"
)

// supervisorInitialDraft mirrors the draft the «اطلاعات اولیه» page sends for
// pre-save guidance on the "initial" surface (W-S01): adding a new item to,
// renaming an item in, or deleting (archiving) an item from, one of the
// editable master-data lists.
//
// EditingID is the row id basic()'s PUT branch expects in its `id` field, and
// OriginalName is the name shown when editing was opened. Either one marks the
// draft as an edit. The handler ignores original_name, and a name alone cannot
// safely identify a row (names are not a key), so an original_name-only draft
// is incomplete guidance rather than a lookup by name. When Delete is true the
// draft is a pre-delete preflight: EditingID is the target row (the form
// bridge copies the selected row id there) and Name/OriginalName are ignored,
// exactly as the DELETE branch of basic() ignores the name it receives.
type supervisorInitialDraft struct {
	Kind         string `json:"kind"`
	Name         string `json:"name"`
	EditingID    int64  `json:"editing_id"`
	OriginalName string `json:"original_name"`
	Delete       bool   `json:"delete"`
}

// evaluateSupervisorInitial is read-only pre-save guidance for W-S01, adding
// or renaming an item in the «اطلاعات اولیه» page. The page's
// BasicDataManager posts adds to /api/basic/{kind} and sends renames as PUT
// {id, name} to that same route. basic() accepts exactly the kinds basicMap()
// knows. The coach deliberately calls basicMap() instead of keeping a second
// list, so the guidance and the API/UI (App.jsx basicDefs) cannot drift apart.
// The allowed kinds are: customers, yarns, fabrics, warpers, beams, tiers,
// operators, drivers, costs, weavers, serviceTypes, spareParts, labelHeaders.
//
// The add path (neither edit marker) mirrors basic()'s POST branch:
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
// The edit path is selected by editing_id>0 or a non-whitespace original_name
// and uses operation basic_data.update. BasicDataManager's PUT sends the numeric
// id and the trimmed new name; original_name is not part of that request, so
// only editing_id can identify the row. A positive editing_id is used as the
// handler's `id`. The checks mirror basic()'s PUT branch without writing:
//
//   - kind, editing_id and trimmed new name must be present and valid;
//   - basic() first counts rows in the same kind with the new name and a
//     different id, including archived rows, and rejects a collision. This
//     coach runs that same SELECT with the current id excluded. Exact `=`
//     matching, per-kind scope and case sensitivity are therefore identical to
//     the add path; a same-name no-op does not collide with its own row;
//   - basic() then reads the target row with id=? AND active, and answers 404
//     when it is missing or archived. That is GUIDE E-002 NOT_FOUND here.
//
// After those checks basic() updates the name and, in the same transaction,
// rewrites the text references listed by basicTextReferences(kind); for
// labelHeaders it also updates the selected label-header setting in
// app_settings. This evaluator does not perform or verify those cascades: it
// only reads the current kind's table, so a valid rename is ALLOW with an
// explicit summary caution about related records rather than a claim that
// their contents were checked. A read error becomes G-002 UNKNOWN. Every
// database statement here is a SELECT in the kind's table; nothing is inserted,
// updated, archived, restored or otherwise written. Steps are marked done only
// after their fact was verified.
//
// When Delete is true the evaluator runs the read-only pre-delete preflight in
// evaluateSupervisorInitialDelete instead: see that function for the DELETE
// mirror (soft archive, ignored name, missing/already-archived row).
func (a *app) evaluateSupervisorInitial(graph *supervisorgraph.Graph, draft supervisorInitialDraft) supervisorEvaluation {
	if draft.Delete {
		return a.evaluateSupervisorInitialDelete(graph, draft)
	}
	kind := strings.TrimSpace(draft.Kind)
	name := strings.TrimSpace(draft.Name)
	originalName := strings.TrimSpace(draft.OriginalName)
	isEdit := draft.EditingID > 0 || originalName != ""
	operation := "basic_data.create"
	if isEdit {
		operation = "basic_data.update"
	}
	evaluation, _ := newSupervisorCoachEvaluation(graph, "initial", operation)

	missing := make([]string, 0, 3)
	if kind == "" {
		missing = append(missing, "نوع اطلاعات اولیه")
	}
	if isEdit && draft.EditingID <= 0 {
		missing = append(missing, "شناسهٔ گزینه برای ویرایش")
	}
	if name == "" {
		missing = append(missing, "نام")
	}
	if len(missing) > 0 {
		checkLabel := "ثبت مورد جدید"
		if isEdit {
			checkLabel = "ویرایش نام"
		}
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "DRAFT_INCOMPLETE",
			Message:    "برای بررسی " + checkLabel + " در اطلاعات اولیه این موارد را کامل کن: " + supervisorMissingList(missing) + ".",
			NextAction: &supervisorNext{Tab: "initial", Label: "تکمیل فرم اطلاعات اولیه", Field: "form"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	draftEvidence := fmt.Sprintf("fields=complete kind=%s name=%s", kind, name)
	if isEdit {
		draftEvidence += fmt.Sprintf(" edit_id=%d", draft.EditingID)
	}
	setSupervisorStep(&evaluation, "draft_fields", "done", draftEvidence)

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

	if isEdit {
		qTable, qID, qName := quoteIdent(table), quoteIdent(idCol), quoteIdent(nameCol)

		// Same collision statement as PUT, with its same exact-name scope and
		// with the edited row excluded. It counts archived rows too.
		var conflicts int64
		err := a.queryRow(fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE %s=? AND %s<>?", qTable, qName, qID),
			name, draft.EditingID).Scan(&conflicts)
		if err != nil {
			addSupervisorUnknown(&evaluation, "خواندن فهرست اطلاعات اولیه انجام نشد؛ یکتا بودن نام برای ویرایش نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		if conflicts > 0 {
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-002", Decision: "GUIDE", ReasonCode: "DUPLICATE_NAME",
				Message:    fmt.Sprintf("نام «%s» قبلاً برای ردیف دیگری در همین نوع اطلاعات اولیه ثبت شده است؛ برای ویرایش این ردیف نام دیگری انتخاب کن.", name),
				NextAction: &supervisorNext{Tab: "initial", Label: "اصلاح نام", Field: "name"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}

		// PUT only renames a row matching id=? AND COALESCE(is_active,1)=1.
		// Read the old name too, for evidence only; original_name is not
		// compared because the handler does not send or trust it.
		var oldName string
		err = a.queryRow(fmt.Sprintf("SELECT %s FROM %s WHERE %s=? AND COALESCE(is_active,1)=1", qName, qTable, qID),
			draft.EditingID).Scan(&oldName)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				addSupervisorFinding(&evaluation, supervisorSalonNumber{
					RuleID: "E-002", Decision: "GUIDE", ReasonCode: "NOT_FOUND",
					Message:    fmt.Sprintf("گزینهٔ در حال ویرایش با شناسهٔ %d در این نوع اطلاعات اولیه پیدا نشد یا دیگر فعال نیست؛ فهرست را تازه‌سازی کن و گزینهٔ موجود را دوباره برای ویرایش انتخاب کن.", draft.EditingID),
					Numbers:    map[string]float64{"edit_id": float64(draft.EditingID)},
					NextAction: &supervisorNext{Tab: "initial", Label: "تازه‌سازی فهرست اطلاعات اولیه", Field: "editing_id"},
				})
			} else {
				addSupervisorUnknown(&evaluation, "خواندن ردیف در حال ویرایش انجام نشد؛ نتیجهٔ ویرایش نام نامعلوم است.")
			}
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}

		setSupervisorStep(&evaluation, "name_unique", "done",
			fmt.Sprintf("kind=%s edit_id=%d old_name=%s name=%s unique=true", kind, draft.EditingID, oldName, name))
		finishSupervisorEvaluation(&evaluation)
		evaluation.Summary = supervisorInitialEditSummary(kind)
		return evaluation
	}

	// This is the same lookup basic() does before deciding INSERT, restore or
	// no-op. It reads both active and archived rows on purpose. The statement
	// is a SELECT.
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

// evaluateSupervisorInitialDelete is the read-only pre-delete preflight for
// one option of an editable master-data list (the «حذف» button of
// BasicDataManager). BasicDataManager's remove() sends DELETE /api/basic/{kind}
// with {id}. basic()'s DELETE branch:
//
//   - resolves kind through basicMap(); an unknown kind answers 404 before
//     reading the payload;
//   - reads {id, name}, requires id>0 (400 otherwise) and never looks at name;
//   - runs one UPDATE ... SET is_active=0 WHERE id=? AND COALESCE(is_active,1)=1
//     in the kind's own table;
//   - maps a database error to 500 and a zero affected-row count (missing id or
//     a row that is already archived) to 404;
//   - has no dependency/usage guard and no cascade: the row is only archived
//     (soft delete), its name and the historical rows that still contain that
//     name remain untouched.
//
// The delete draft's only row identity is EditingID, because the form bridge
// copies the selected row's id there and the draft has no id field. Name and
// OriginalName are not keys and are ignored, like the DELETE payload's name.
// This evaluator mirrors those decisions with a single SELECT from the kind's
// own table: a missing kind or id is GUIDE E-002 DRAFT_INCOMPLETE, a kind that
// basicMap() rejects is GUIDE E-002 INVALID_KIND, a missing row is GUIDE E-002
// NOT_FOUND, and a row whose COALESCE(is_active,1) is not 1 is GUIDE E-002
// ALREADY_ARCHIVED (the handler's UPDATE would affect zero rows). A read error
// is G-002 UNKNOWN. An active row is ALLOW with operation basic_data.delete;
// the summary explains that the handler only archives the row, leaves its name
// and historical references in place, ignores a mismatched draft name, and
// restores the same option if that name is posted again. Nothing is written:
// only the SELECT below runs and the evaluator never calls basic().
func (a *app) evaluateSupervisorInitialDelete(graph *supervisorgraph.Graph, draft supervisorInitialDraft) supervisorEvaluation {
	kind := strings.TrimSpace(draft.Kind)
	targetID := draft.EditingID
	evaluation, _ := newSupervisorCoachEvaluation(graph, "initial", "basic_data.delete")

	missing := make([]string, 0, 2)
	if kind == "" {
		missing = append(missing, "نوع اطلاعات اولیه")
	}
	if targetID <= 0 {
		missing = append(missing, "شناسهٔ گزینه برای حذف")
	}
	if len(missing) > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "DRAFT_INCOMPLETE",
			Message:    "برای بررسی حذف از اطلاعات اولیه این موارد را کامل کن: " + supervisorMissingList(missing) + ".",
			NextAction: &supervisorNext{Tab: "initial", Label: "تکمیل فرم حذف اطلاعات اولیه", Field: "form"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	table, idCol, nameCol, ok := basicMap(kind)
	if !ok {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_KIND",
			Message:    "نوع اطلاعات اولیهٔ انتخاب‌شده برای حذف معتبر نیست؛ آن را از فهرست نوع‌های اطلاعات اولیه انتخاب کن.",
			NextAction: &supervisorNext{Tab: "initial", Label: "اصلاح نوع اطلاعات اولیه", Field: "kind"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	// Same target statement as the DELETE branch's UPDATE, as a SELECT: the row
	// must belong to this kind's table, and COALESCE(is_active,1)=1 must hold
	// for the handler's UPDATE to affect it. The stored name is evidence only;
	// the handler compares no name.
	var storedName string
	var active int
	err := a.queryRow(fmt.Sprintf("SELECT COALESCE(%s,''), COALESCE(is_active,1) FROM %s WHERE %s=?",
		quoteIdent(nameCol), quoteIdent(table), quoteIdent(idCol)), targetID).Scan(&storedName, &active)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-002", Decision: "GUIDE", ReasonCode: "NOT_FOUND",
				Message:    fmt.Sprintf("گزینهٔ در حال حذف با شناسهٔ %d در این نوع اطلاعات اولیه پیدا نشد؛ احتمالاً قبلاً حذف یا بایگانی شده است. فهرست را تازه‌سازی کن و گزینهٔ موجود را دوباره برای حذف انتخاب کن.", targetID),
				Numbers:    map[string]float64{"edit_id": float64(targetID), "delete_id": float64(targetID)},
				NextAction: &supervisorNext{Tab: "initial", Label: "تازه‌سازی فهرست اطلاعات اولیه", Field: "editing_id"},
			})
		} else {
			addSupervisorUnknown(&evaluation, "خواندن گزینهٔ در حال حذف از اطلاعات اولیه انجام نشد؛ نتیجهٔ حذف نامعلوم است.")
		}
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if active != 1 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "ALREADY_ARCHIVED",
			Message:    fmt.Sprintf("گزینهٔ «%s» با شناسهٔ %d در این نوع اطلاعات اولیه هم‌اکنون بایگانی شده و فعال نیست؛ handler حذف basic() برای ردیف بایگانی‌شده «این گزینه دیگر وجود ندارد یا قبلاً بایگانی شده است» برمی‌گرداند. فهرست را تازه‌سازی کن؛ اگر می‌خواهی این گزینه دوباره در فهرست انتخاب باشد، همان نام را دوباره ثبت کن.", storedName, targetID),
			Numbers:    map[string]float64{"edit_id": float64(targetID), "delete_id": float64(targetID)},
			NextAction: &supervisorNext{Tab: "initial", Label: "تازه‌سازی فهرست اطلاعات اولیه", Field: "editing_id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	draftName := strings.TrimSpace(draft.Name)
	setSupervisorStep(&evaluation, "draft_fields", "done",
		fmt.Sprintf("delete=true fields=complete kind=%s edit_id=%d exists=true active=true handler=basic stored_name=%s draft_name=%s name_matches=%t",
			kind, targetID, storedName, draftName, draftName == storedName))
	setSupervisorStep(&evaluation, "kind_valid", "done",
		fmt.Sprintf("delete=true kind=%s allowed=true handler=basicMap", kind))
	// The DELETE branch reads no name, so the create/edit uniqueness rule must
	// not run for a delete draft. The step stays in the graph's step list and
	// is marked done only to record that this check does not apply.
	setSupervisorStep(&evaluation, "name_unique", "done",
		fmt.Sprintf("delete=true edit_id=%d name_unique=not_applicable_for_delete handler_ignores_name=true", targetID))
	finishSupervisorEvaluation(&evaluation)
	setSupervisorStep(&evaluation, "ready", "current",
		fmt.Sprintf("delete=true edit_id=%d final_delete=user_confirmed handler_final_check=basic awaits_handler=true; coach_deleted=false", targetID))

	summary := fmt.Sprintf("پیش‌بررسی حذف گزینهٔ «%s» (شناسهٔ %d) از «%s»: این ردیف در فهرست اطلاعات اولیه وجود دارد و فعال است. handler حذف basic() ردیف را پاک نمی‌کند؛ فقط is_active=0 را در همان جدول می‌نویسد و گزینه را بایگانی (حذف نرم) می‌کند تا از فهرست انتخاب کنار برود. نام ردیف و سوابق تاریخی دست‌نخورده می‌مانند و این مسیر cascade متنی ندارد. handler هیچ گارد وابستگی یا بررسی استفاده ندارد و نام ارسالی را نادیده می‌گیرد؛ فقط شناسه تعیین می‌کند کدام ردیف بایگانی شود. اگر همان نام دوباره ثبت شود، POST همان ردیف بایگانی‌شده را فعال می‌کند. ",
		storedName, targetID, kind)
	if draftName != "" && draftName != storedName {
		summary += fmt.Sprintf("توجه: نام واردشده در فرم («%s») با نام ثبت‌شدهٔ این ردیف («%s») یکی نیست؛ handler نام را نادیده می‌گیرد و با شناسهٔ %d همین ردیف را بایگانی می‌کند. ", draftName, storedName, targetID)
	}
	summary += "حذف نهایی فقط با تأیید خود کاربر و بررسی نهایی همان handler انجام می‌شود؛ جوجو فقط می‌خواند و چیزی حذف نمی‌کند."
	evaluation.Summary = summary
	return evaluation
}

// supervisorInitialEditSummary makes the side effect that basic()'s PUT branch
// can have explicit without turning the read-only checks into a claim that
// those related rows were inspected. It follows the same static cascade map as
// the handler; kinds without textual references still get a historical-name
// caution.
func supervisorInitialEditSummary(kind string) string {
	switch {
	case kind == "labelHeaders":
		return "این تغییر نام از بررسی‌های خواندنی عبور کرد؛ توجه: عنوان لیبل انتخاب‌شده در تنظیمات برنامه هم در سوابق مرتبط به‌روزرسانی می‌شود و این راهنما محتوای آن سوابق را بررسی نمی‌کند. پیش از ذخیره اثر تغییر را بسنج؛ ثبت نهایی و cascade را سرور انجام می‌دهد."
	case len(basicTextReferences(kind)) > 0:
		return "این تغییر نام از بررسی‌های خواندنی عبور کرد؛ توجه: سرور نام را در ارجاع‌های متنی سوابق مرتبط هم به‌روزرسانی می‌کند و این راهنما آن سوابق و همهٔ پیامدهای cascade را بررسی نمی‌کند. پیش از ذخیره اثر تغییر را بسنج؛ ثبت نهایی را سرور انجام می‌دهد."
	default:
		return "این تغییر نام از بررسی‌های خواندنی عبور کرد؛ برای این نوع، مسیر ویرایش سرور cascade متنی تعریف نکرده است، اما سوابق مرتبط و تاریخی ممکن است نام قبلی را حفظ کنند و این راهنما آن‌ها را بررسی نمی‌کند. پیش از ذخیره اثر تغییر را بسنج؛ ثبت نهایی را سرور انجام می‌دهد."
	}
}
