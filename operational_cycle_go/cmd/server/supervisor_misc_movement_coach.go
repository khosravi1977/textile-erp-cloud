package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"textile-operational-cycle/internal/supervisorgraph"
)

// supervisorMiscMovementDraft mirrors the fields the "ورودی/خروجی متفرقه"
// form (MiscMovement) sends as live context for the read-only coach (W-S02).
// The regular vKhMoto() POST uses the same JSON field names. Evaluating this
// draft never forwards it to vKhMoto() and never inserts, updates or deletes a
// v_kh_moto row (or any other row): this file only issues SELECT statements.
type supervisorMiscMovementDraft struct {
	ID             int64  `json:"id"`
	EditingID      int64  `json:"editing_id"`
	Tarikh         string `json:"tarikh"`
	OperationType  string `json:"operation_type"`
	NameKala       string `json:"name_kala"`
	ShomareKala    string `json:"shomare_kala"`
	FromLocation   string `json:"from_location"`
	ToLocation     string `json:"to_location"`
	Person         string `json:"person"`
	Status         string `json:"status"`
	Tozih          string `json:"tozih"`
	TarikhBazgasht string `json:"tarikh_bazgasht"`
	Delete         bool   `json:"delete"`
}

// supervisorMiscMovementOperationValid reports whether an operation type is
// one of the five choices the "نوع عملیات" select on the MiscMovement form
// offers. vKhMoto() only rejects a blank type and would store anything else as
// sent, so the coach must not approve a value the form cannot display.
func supervisorMiscMovementOperationValid(operationType string) bool {
	switch operationType {
	case "vorud", "khoroj", "transfer", "repair", "return":
		return true
	}
	return false
}

// supervisorMiscMovementLocationValid reports whether a location is one of the
// seven fixed choices behind the "از محل" and "به محل" selects.
func supervisorMiscMovementLocationValid(location string) bool {
	switch location {
	case "انبار اصلی", "انبار قطعات", "سالن تولید", "تعمیرگاه", "اداری", "نزد اپراتور", "خارج از کارخانه":
		return true
	}
	return false
}

// supervisorMiscMovementStatusValid reports whether a status is one of the
// five choices behind the "وضعیت" select.
func supervisorMiscMovementStatusValid(status string) bool {
	switch status {
	case "در حال تعمیر", "در حال استفاده", "موجود در انبار", "خارج از کارخانه", "در حال انتقال":
		return true
	}
	return false
}

// supervisorMiscMovementDateValid accepts the date text the operational app
// already understands through normalizeExpenseTarikh: Jalali or Gregorian
// calendar dates with '/', '-' or '.' separators, including Persian digits.
// A blank value is accepted because vKhMoto() fills a blank tarikh with
// jalaliToday() and stores a blank tarikh_bazgasht as-is. The handler itself
// does not reject malformed date text and would store it as-is; the coach still
// guides it because the form and the "کالاهای خارج از کارخانه" tracking view
// expect a usable date.
func supervisorMiscMovementDateValid(value string) bool {
	if strings.TrimSpace(value) == "" {
		return true
	}
	_, err := normalizeExpenseTarikh(value)
	return err == nil
}

// evaluateSupervisorMiscMovement is read-only pre-save guidance for W-S02. It
// repeats the new-record checks vKhMoto() performs and adds the form-level
// checks the MiscMovement UI relies on:
//
//   - name_kala and shomare_kala must not be blank. vKhMoto() rejects both
//     with 400 («نام کالا را وارد کنید» / «شماره/کد کالا را وارد کنید»);
//   - operation_type must not be blank and must be one of vorud, khoroj,
//     transfer, repair or return. A blank type is DRAFT_INCOMPLETE; any other
//     value outside the select's list is INVALID_OPERATION_TYPE;
//   - tarikh is optional (the handler defaults it to today) but when supplied
//     it must be a valid Jalali/Gregorian date;
//   - from_location and to_location are optional (blank is stored as-is). When
//     supplied each must be one of the seven fixed location choices the form
//     offers; vKhMoto() would store any text, but an out-of-list place could
//     never be re-selected in the form;
//   - person and tozih are optional free text and are never required. The
//     form's person field is an input with an operator datalist, not a closed
//     select, and vKhMoto() accepts any text for both;
//   - status is optional (blank is stored as-is). When supplied it must be one
//     of the five choices behind the status select;
//   - tarikh_bazgasht is optional (blank is stored as-is). When supplied it
//     must be a valid date, like tarikh.
//
// Editing (id or editing_id > 0) uses the same field rules and first checks
// that the v_kh_moto row vKhMoto() would UPDATE still exists: the handler
// switches to its UPDATE branch on id > 0 and answers 404 when no row matches.
// id is the target the handler reads; editing_id is the draft-only marker the
// form bridge may send, so it is only a fallback when id is absent. A missing
// row is GUIDE E-002 (MISC_MOVEMENT_NOT_FOUND). Every read error becomes G-002
// UNKNOWN. Only SELECTs run; the table probe runs inside a read-only
// transaction. Steps are marked done only after their facts were verified; on
// an unreadable table the last open field step stays current instead of being
// reported as done.
func (a *app) evaluateSupervisorMiscMovement(graph *supervisorgraph.Graph, draft supervisorMiscMovementDraft) supervisorEvaluation {
	if draft.Delete {
		return a.evaluateSupervisorMiscMovementDelete(graph, draft)
	}
	// vKhMoto() switches to its UPDATE branch only on id > 0 and reads only
	// `id` from the POST body; editing_id is the draft-only marker the form
	// bridge may send. Prefer id (the handler's choice) and fall back to
	// editing_id so both draft shapes an evaluate caller can send resolve the
	// same target.
	editID := draft.ID
	if editID <= 0 {
		editID = draft.EditingID
	}
	operation := "misc_movement.create"
	if editID > 0 {
		operation = "misc_movement.update"
	}
	evaluation, _ := newSupervisorCoachEvaluation(graph, "v-kh-moto", operation)
	if editID > 0 {
		// The handler's UPDATE ... WHERE id=? affects no row for a missing id
		// and answers 404. This SELECT checks the same condition without
		// changing the tracking row.
		var existingID int64
		err := a.queryRow(`SELECT id FROM v_kh_moto WHERE id=?`, editID).Scan(&existingID)
		switch {
		case err == nil:
		case errors.Is(err, sql.ErrNoRows):
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-002", Decision: "GUIDE", ReasonCode: "MISC_MOVEMENT_NOT_FOUND",
				Message:    fmt.Sprintf("رکورد گردش متفرقهٔ در حال ویرایش با شناسهٔ %d پیدا نشد؛ احتمالاً قبلاً حذف شده است. صفحه را تازه‌سازی کن و رکورد موجود را دوباره برای ویرایش انتخاب کن.", editID),
				Numbers:    map[string]float64{"edit_id": float64(editID)},
				NextAction: &supervisorNext{Tab: "v-kh-moto", Label: "تازه‌سازی فهرست گردش‌های متفرقه", Field: "id"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		default:
			addSupervisorUnknown(&evaluation, "خواندن رکورد گردش متفرقهٔ در حال ویرایش انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
	}

	// vKhMoto() trims every text field before its blank checks and before it
	// stores them, so validate the same trimmed values here.
	tarikh := strings.TrimSpace(draft.Tarikh)
	operationType := strings.TrimSpace(draft.OperationType)
	nameKala := strings.TrimSpace(draft.NameKala)
	shomareKala := strings.TrimSpace(draft.ShomareKala)
	fromLocation := strings.TrimSpace(draft.FromLocation)
	toLocation := strings.TrimSpace(draft.ToLocation)
	person := strings.TrimSpace(draft.Person)
	status := strings.TrimSpace(draft.Status)
	tozih := strings.TrimSpace(draft.Tozih)
	tarikhBazgasht := strings.TrimSpace(draft.TarikhBazgasht)

	missing := make([]string, 0, 3)
	if nameKala == "" {
		missing = append(missing, "نام کالا")
	}
	if shomareKala == "" {
		missing = append(missing, "شماره کالا")
	}
	if operationType == "" {
		missing = append(missing, "نوع عملیات")
	}
	if len(missing) > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "DRAFT_INCOMPLETE",
			Message:    "برای بررسی گردش متفرقهٔ کالا این موارد را کامل کن: " + supervisorMissingList(missing) + ".",
			NextAction: &supervisorNext{Tab: "v-kh-moto", Label: "تکمیل فرم گردش متفرقه", Field: "form"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	if !supervisorMiscMovementDateValid(tarikh) {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_TARIKH",
			Message:    "قالب تاریخ گردش معتبر نیست؛ مثل ۱۴۰۵/۰۶/۱۵ وارد کن یا آن را خالی بگذار. تاریخ میلادی و ارقام فارسی هم پذیرفته می‌شود.",
			NextAction: &supervisorNext{Tab: "v-kh-moto", Label: "اصلاح تاریخ گردش", Field: "tarikh"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	tarikhEvidence := tarikh
	if tarikhEvidence == "" {
		tarikhEvidence = "empty->today(" + jalaliToday() + ")"
	}
	tozihEvidence := "tozih=empty"
	if tozih != "" {
		tozihEvidence = "tozih=present"
	}
	draftEvidence := fmt.Sprintf("fields=complete name_kala=%s shomare_kala=%s tarikh=%s operation_type=%s %s",
		nameKala, shomareKala, tarikhEvidence, operationType, tozihEvidence)
	if editID > 0 {
		draftEvidence = fmt.Sprintf("edit_id=%d exists=true ", editID) + draftEvidence
	}
	setSupervisorStep(&evaluation, "draft_fields", "done", draftEvidence)

	if !supervisorMiscMovementOperationValid(operationType) {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_OPERATION_TYPE",
			Message:    fmt.Sprintf("نوع عملیات «%s» معتبر نیست؛ یکی از گزینه‌های «ورود به کارخانه»، «خروج از کارخانه»، «انتقال داخلی»، «ارسال به تعمیرگاه» یا «بازگشت از تعمیرگاه» را انتخاب کن.", operationType),
			NextAction: &supervisorNext{Tab: "v-kh-moto", Label: "انتخاب مجدد نوع عملیات", Field: "operation_type"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if fromLocation != "" && !supervisorMiscMovementLocationValid(fromLocation) {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_FROM_LOCATION",
			Message:    fmt.Sprintf("محل مبدأ «%s» در فهرست محل‌های معتبر فرم نیست؛ آن را از فهرست انتخاب کن یا خالی بگذار.", fromLocation),
			NextAction: &supervisorNext{Tab: "v-kh-moto", Label: "انتخاب مجدد محل مبدأ", Field: "from_location"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if toLocation != "" && !supervisorMiscMovementLocationValid(toLocation) {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_TO_LOCATION",
			Message:    fmt.Sprintf("محل مقصد «%s» در فهرست محل‌های معتبر فرم نیست؛ آن را از فهرست انتخاب کن یا خالی بگذار.", toLocation),
			NextAction: &supervisorNext{Tab: "v-kh-moto", Label: "انتخاب مجدد محل مقصد", Field: "to_location"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	fromEvidence := "from_location=not_set"
	if fromLocation != "" {
		fromEvidence = "from_location=" + fromLocation
	}
	toEvidence := "to_location=not_set"
	if toLocation != "" {
		toEvidence = "to_location=" + toLocation
	}
	personEvidence := "person=not_set"
	if person != "" {
		personEvidence = "person=" + person
	}
	setSupervisorStep(&evaluation, "movement_type", "done",
		fmt.Sprintf("operation_type=%s %s %s %s", operationType, fromEvidence, toEvidence, personEvidence))

	if status != "" && !supervisorMiscMovementStatusValid(status) {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_STATUS",
			Message:    fmt.Sprintf("وضعیت «%s» در فهرست وضعیت‌های معتبر فرم نیست؛ آن را از فهرست انتخاب کن یا خالی بگذار.", status),
			NextAction: &supervisorNext{Tab: "v-kh-moto", Label: "انتخاب مجدد وضعیت کالا", Field: "status"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if !supervisorMiscMovementDateValid(tarikhBazgasht) {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_TARIKH_BAZGASHT",
			Message:    "قالب تاریخ بازگشت معتبر نیست؛ مثل ۱۴۰۵/۰۶/۱۵ وارد کن یا آن را خالی بگذار. تاریخ میلادی و ارقام فارسی هم پذیرفته می‌شود.",
			NextAction: &supervisorNext{Tab: "v-kh-moto", Label: "اصلاح تاریخ بازگشت", Field: "tarikh_bazgasht"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	// The draft's own checks are done. The only remaining fact is whether the
	// tracking table can be read; a missing/unreadable table must become G-002
	// UNKNOWN and must leave the status step current rather than done. The
	// read-only transaction below issues exactly one SELECT and is rolled back.
	tx, err := a.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		addSupervisorUnknown(&evaluation, "آماده‌سازی خواندن گردش‌های متفرقه انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	defer tx.Rollback()

	var trackedRows int64
	if err := txQueryRow(a.dialect, tx, `SELECT COUNT(*) FROM v_kh_moto`).Scan(&trackedRows); err != nil {
		addSupervisorUnknown(&evaluation, "خواندن جدول گردش‌های متفرقه انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	statusEvidence := "status=not_set"
	if status != "" {
		statusEvidence = "status=" + status
	}
	returnEvidence := "tarikh_bazgasht=not_set"
	if tarikhBazgasht != "" {
		returnEvidence = "tarikh_bazgasht=" + tarikhBazgasht
	}
	setSupervisorStep(&evaluation, "status", "done",
		fmt.Sprintf("%s %s v_kh_moto_readable=true rows=%d", statusEvidence, returnEvidence, trackedRows))
	finishSupervisorEvaluation(&evaluation)
	return evaluation
}

// evaluateSupervisorMiscMovementDelete is the read-only delete preflight for
// the "ورودی/خروجی متفرقه" form. vKhMotoByID() runs only
// `DELETE FROM v_kh_moto WHERE id=?`: it has no existence check, status guard
// or dependency guard, and v_kh_moto is a tracking table with no stock effect.
// This evaluator therefore verifies that the target row exists and mirrors the
// handler's unconditional delete; it never calls DELETE. The final delete
// remains the user's confirmed action and the handler's own decision.
func (a *app) evaluateSupervisorMiscMovementDelete(graph *supervisorgraph.Graph, draft supervisorMiscMovementDraft) supervisorEvaluation {
	editID := draft.ID
	if editID <= 0 {
		editID = draft.EditingID
	}
	evaluation, _ := newSupervisorCoachEvaluation(graph, "v-kh-moto", "misc_movement.delete")
	if editID <= 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "MISC_MOVEMENT_NOT_FOUND",
			Message:    "شناسهٔ رکورد گردش متفرقه برای حذف مشخص نیست؛ رکورد موجود را از فهرست گردش‌های متفرقه انتخاب کن و دوباره تلاش کن.",
			NextAction: &supervisorNext{Tab: "v-kh-moto", Label: "انتخاب رکورد گردش متفرقه برای حذف", Field: "id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	var existingID int64
	err := a.queryRow(`SELECT id FROM v_kh_moto WHERE id=?`, editID).Scan(&existingID)
	switch {
	case err == nil:
	case errors.Is(err, sql.ErrNoRows):
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "MISC_MOVEMENT_NOT_FOUND",
			Message:    fmt.Sprintf("رکورد گردش متفرقهٔ در حال حذف با شناسهٔ %d پیدا نشد؛ احتمالاً قبلاً حذف شده است. صفحه را تازه‌سازی کن و رکورد موجود را دوباره انتخاب کن.", editID),
			Numbers:    map[string]float64{"edit_id": float64(editID)},
			NextAction: &supervisorNext{Tab: "v-kh-moto", Label: "تازه‌سازی فهرست گردش‌های متفرقه", Field: "id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	default:
		addSupervisorUnknown(&evaluation, "خواندن رکورد گردش متفرقهٔ در حال حذف انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	setSupervisorStep(&evaluation, "draft_fields", "done",
		fmt.Sprintf("delete=true id=%d exists=true handler=vKhMotoByID", editID))
	setSupervisorStep(&evaluation, "movement_type", "done",
		"delete=true operation_fields=not_applicable_for_delete handler_has_no_field_guard=true")
	setSupervisorStep(&evaluation, "status", "done",
		fmt.Sprintf("delete=true id=%d handler_dependency_guard=none stock_effect=none", editID))
	finishSupervisorEvaluation(&evaluation)
	setSupervisorStep(&evaluation, "ready", "current",
		fmt.Sprintf("delete=true id=%d final_delete=user_confirmed handler_final_check=vKhMotoByID awaits_handler=true; coach_deleted=false", editID))
	evaluation.Summary = fmt.Sprintf("پیش‌بررسی حذف گردش متفرقهٔ شمارهٔ %d: رکورد در v_kh_moto وجود دارد. handler گردش متفرقه (vKhMotoByID) فقط «DELETE FROM v_kh_moto WHERE id=?» را اجرا می‌کند و هیچ گارد وابستگی، وضعیت یا موجودی ندارد؛ این جدول فقط پیگیری گردش کالاست و حذف آن موجودی انبار یا گردش دیگری را تغییر نمی‌دهد. حذف نهایی فقط با تأیید خود کاربر و بررسی نهایی همان handler انجام می‌شود؛ جوجو فقط می‌خواند و چیزی حذف نمی‌کند.", editID)
	return evaluation
}
