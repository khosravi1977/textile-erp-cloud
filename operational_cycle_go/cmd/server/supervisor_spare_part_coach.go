package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"textile-operational-cycle/internal/supervisorgraph"
)

// supervisorSparePartDraft mirrors the fields the spare-parts inventory form
// sends for pre-save guidance (W-S04). The coach only reads this draft; it
// never forwards it to spareParts() and never inserts, updates or deletes a
// spare_part or spare_parts_inventory row.
type supervisorSparePartDraft struct {
	ID              int64   `json:"id"`
	EditingID       int64   `json:"editing_id"`
	SparePartID     int64   `json:"spare_part_id"`
	PartName        string  `json:"part_name"`
	PartNumber      string  `json:"part_number"`
	Quantity        float64 `json:"quantity"`
	ConditionStatus string  `json:"condition_status"`
	VendorName      string  `json:"vendor_name"`
	Description     string  `json:"description"`
}

// supervisorSparePartConditionValid reports whether a condition is one of the
// six values the "وضعیت قطعه" select offers. A blank condition is not checked
// here because spareParts() fills it with «سالم» before saving.
func supervisorSparePartConditionValid(condition string) bool {
	switch condition {
	case "سالم", "دست دوم", "کارکرده", "مصرفی", "تعمیراتی", "اسقاط":
		return true
	}
	return false
}

// evaluateSupervisorSparePart is read-only pre-save guidance for W-S04. It
// repeats the new-record checks spareParts() performs and adds the form-level
// checks the UI relies on:
//
//   - part_name and part_number must not be blank;
//   - condition_status, when supplied, must be one of the select's values
//     (a blank value is accepted because the handler stores «سالم» for it);
//   - quantity must be a finite, non-negative whole number, matching the
//     handler's int64 JSON field and its `quantity < 0` rejection (zero is
//     allowed);
//   - vendor_name and description are optional;
//   - a supplied spare_part_id (>0) must exist in spare_part. With no
//     spare_part_id the handler resolves the part by name and creates the
//     spare_part when it is new, so both an existing and a new name are valid.
//
// Editing (id or editing_id > 0) is UNKNOWN because the live draft cannot be
// checked safely against the rows it would replace. Every read error becomes
// G-002 UNKNOWN; only SELECTs run, inside a read-only transaction. Steps are
// marked done only after their facts were verified.
func (a *app) evaluateSupervisorSparePart(graph *supervisorgraph.Graph, draft supervisorSparePartDraft) supervisorEvaluation {
	evaluation, _ := newSupervisorCoachEvaluation(graph, "spare-parts", "spare_part.create")
	if draft.ID > 0 || draft.EditingID > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "PILOT-EDIT-001", Decision: "UNKNOWN", ReasonCode: "EDIT_NOT_SUPPORTED",
			Message: "راهنمای زنده فعلاً فقط برای ثبت قطعهٔ جدید در انبار است؛ برای ویرایش از اعتبارسنجی خود فرم و سرور استفاده کن.",
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	partName := strings.TrimSpace(draft.PartName)
	partNumber := strings.TrimSpace(draft.PartNumber)
	condition := strings.TrimSpace(draft.ConditionStatus)
	if condition == "" {
		// spareParts() stores «سالم» when condition_status is blank.
		condition = "سالم"
	}

	missing := make([]string, 0, 2)
	if partName == "" {
		missing = append(missing, "نام قطعه")
	}
	if partNumber == "" {
		missing = append(missing, "شماره قطعه")
	}
	if len(missing) > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "DRAFT_INCOMPLETE",
			Message:    "برای بررسی موجودی انبار قطعات این موارد را کامل کن: " + supervisorMissingList(missing) + ".",
			NextAction: &supervisorNext{Tab: "spare-parts", Label: "تکمیل فرم موجودی انبار قطعات", Field: "form"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	if !supervisorSparePartConditionValid(condition) {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_CONDITION_STATUS",
			Message:    "وضعیت قطعهٔ انتخاب‌شده معتبر نیست؛ یکی از وضعیت‌های «سالم»، «دست دوم»، «کارکرده»، «مصرفی»، «تعمیراتی» یا «اسقاط» را انتخاب کن.",
			NextAction: &supervisorNext{Tab: "spare-parts", Label: "اصلاح وضعیت قطعه", Field: "condition_status"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	setSupervisorStep(&evaluation, "draft_fields", "done",
		fmt.Sprintf("fields=complete part_name=%s part_number=%s condition_status=%s", partName, partNumber, condition))

	// spareParts() decodes quantity into an int64 and rejects only negative
	// values, so zero is valid and a fraction is not a value it can decode.
	if !finiteSalonNumber(draft.Quantity) || draft.Quantity < 0 || draft.Quantity != math.Trunc(draft.Quantity) {
		finding := supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_QUANTITY",
			Message:    "موجودی واردشده معتبر نیست؛ موجودی باید عددی صحیح، نامنفی و متناهی باشد.",
			NextAction: &supervisorNext{Tab: "spare-parts", Label: "اصلاح موجودی", Field: "quantity"},
		}
		if finiteSalonNumber(draft.Quantity) {
			// A non-finite quantity cannot be represented in the JSON response.
			finding.Numbers = map[string]float64{"quantity": draft.Quantity}
		}
		addSupervisorFinding(&evaluation, finding)
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	setSupervisorStep(&evaluation, "quantity", "done",
		fmt.Sprintf("quantity=%s finite=true nonnegative=true", strconv.FormatFloat(draft.Quantity, 'f', -1, 64)))

	if draft.SparePartID < 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_SPARE_PART",
			Message:    "شناسهٔ قطعه نامعتبر است؛ قطعه را از فهرست معتبر انتخاب کن.",
			Numbers:    map[string]float64{"spare_part_id": float64(draft.SparePartID)},
			NextAction: &supervisorNext{Tab: "spare-parts", Label: "انتخاب مجدد قطعه", Field: "spare_part_id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	tx, err := a.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		addSupervisorUnknown(&evaluation, "آماده‌سازی خواندن اطلاعات قطعه انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	defer tx.Rollback()

	evidence := ""
	if draft.SparePartID > 0 {
		var name string
		err := txQueryRow(a.dialect, tx,
			`SELECT COALESCE(name_spare_part,'') FROM spare_part WHERE id_spare_part=?`, draft.SparePartID).Scan(&name)
		if errors.Is(err, sql.ErrNoRows) {
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_SPARE_PART",
				Message:    fmt.Sprintf("قطعهٔ انتخاب‌شده با شناسهٔ %d در اطلاعات اولیه پیدا نشد؛ آن را از فهرست قطعه‌های معتبر انتخاب کن.", draft.SparePartID),
				Numbers:    map[string]float64{"spare_part_id": float64(draft.SparePartID)},
				NextAction: &supervisorNext{Tab: "spare-parts", Label: "انتخاب مجدد قطعه", Field: "spare_part_id"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		if err != nil {
			addSupervisorUnknown(&evaluation, "خواندن اطلاعات قطعه انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		evidence = fmt.Sprintf("spare_part_id=%d existing=true name=%s", draft.SparePartID, name)
	} else {
		// spareParts() resolves a new draft by `name_spare_part=?` and creates
		// the spare_part row when no match exists. Reading here only reports
		// which branch the handler will take; it never writes either branch.
		var existingID int64
		err := txQueryRow(a.dialect, tx,
			`SELECT id_spare_part FROM spare_part WHERE name_spare_part=? ORDER BY id_spare_part LIMIT 1`, partName).Scan(&existingID)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			evidence = fmt.Sprintf("part_name=%s existing=false new_spare_part=true", partName)
		case err != nil:
			addSupervisorUnknown(&evaluation, "خواندن اطلاعات قطعه انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		default:
			evidence = fmt.Sprintf("spare_part_id=%d existing=true name=%s", existingID, partName)
		}
	}
	setSupervisorStep(&evaluation, "part", "done", evidence)
	finishSupervisorEvaluation(&evaluation)
	return evaluation
}
