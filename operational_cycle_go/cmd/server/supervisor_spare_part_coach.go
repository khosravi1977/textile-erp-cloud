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
	Delete          bool    `json:"delete"`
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
// repeats the checks spareParts() performs for a new record and validates an
// edit against the inventory row the handler will change:
//
//   - part_name is required only when spare_part_id is zero, exactly like
//     spareParts(); part_number is never required;
//   - condition_status, when supplied, must be one of the select's values
//     (a blank value is accepted because the handler stores «سالم» for it);
//   - quantity must be a finite, non-negative whole number, matching the
//     handler's int64 JSON field and its `quantity < 0` rejection (zero is
//     allowed);
//   - vendor_name and description are optional;
//   - a supplied spare_part_id (>0) must exist in spare_part. With no
//     spare_part_id the handler resolves the part by name and creates the
//     spare_part when it is new, so both an existing and a new name are valid;
//   - on the create path, if the resolved spare_part already owns a
//     spare_parts_inventory row, the handler UPDATES that row instead of
//     inserting a new one. The coach emits WARN E-002 so the user does not
//     believe a second inventory row will be added.
//
// For an edit (id or editing_id > 0) the draft must also target an existing
// spare_parts_inventory row. spareParts() updates that row only when its `id`
// is supplied; the UI sends the same row as editing_id while the form is open,
// so editing_id is used as the read-only fallback target here. The handler
// writes the inventory row with the supplied spare_part_id, while the list
// reads part_name from spare_part when that row is linked. A missing target,
// an association already owned by another inventory row, or a part_name that
// differs from the linked spare_part's name is therefore GUIDEd before save.
//
// Every read error becomes G-002 UNKNOWN; only SELECTs run, inside a read-only
// transaction. Steps are marked done only after their facts were verified.
func (a *app) evaluateSupervisorSparePart(graph *supervisorgraph.Graph, draft supervisorSparePartDraft) supervisorEvaluation {
	if draft.Delete {
		return a.evaluateSupervisorSparePartDelete(graph, draft)
	}
	editID := draft.ID
	if editID <= 0 {
		editID = draft.EditingID
	}
	operation := "spare_part.create"
	if editID > 0 {
		operation = "spare_part.update"
	}
	evaluation, _ := newSupervisorCoachEvaluation(graph, "spare-parts", operation)

	partName := strings.TrimSpace(draft.PartName)
	partNumber := strings.TrimSpace(draft.PartNumber)
	condition := strings.TrimSpace(draft.ConditionStatus)
	if condition == "" {
		// spareParts() stores «سالم» when condition_status is blank.
		condition = "سالم"
	}

	missing := make([]string, 0, 1)
	if partName == "" && draft.SparePartID == 0 {
		missing = append(missing, "نام قطعه")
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

	editing := draft.ID > 0 || draft.EditingID > 0

	tx, err := a.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		addSupervisorUnknown(&evaluation, "آماده‌سازی خواندن اطلاعات قطعه انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	defer tx.Rollback()

	if editing {
		var targetID int64
		err := txQueryRow(a.dialect, tx,
			`SELECT id_spare_inventory FROM spare_parts_inventory WHERE id_spare_inventory=?`, editID).Scan(&targetID)
		if errors.Is(err, sql.ErrNoRows) {
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_SPARE_PART",
				Message: fmt.Sprintf("ردیف موجودی انبار قطعات با شناسهٔ %d پیدا نشد؛ برای ویرایش باید ردیف موجودی از قبل وجود داشته باشد. همان ردیف را از فهرست باز کن یا ذخیره را بدون شناسهٔ ویرایش انجام بده.", editID),
				Numbers: map[string]float64{
					"id":             float64(editID),
					"inventory_id":   float64(editID),
					"editing_target": float64(editID),
				},
				NextAction: &supervisorNext{Tab: "spare-parts", Label: "بازکردن ردیف موجود برای ویرایش", Field: "id"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		if err != nil {
			addSupervisorUnknown(&evaluation, "خواندن اطلاعات ردیف در حال ویرایش انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
	}

	evidence := ""
	resolvedSparePartID := int64(0)
	linkedPartName := ""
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
		resolvedSparePartID = draft.SparePartID
		linkedPartName = name
		evidence = fmt.Sprintf("spare_part_id=%d existing=true name=%s", draft.SparePartID, name)
	} else {
		// spareParts() resolves a new draft by `name_spare_part=?` and creates
		// the spare_part row when no match exists. Reading here only reports
		// which branch the handler will take; it never writes either branch.
		var existingID int64
		var existingName string
		err := txQueryRow(a.dialect, tx,
			`SELECT id_spare_part, COALESCE(name_spare_part,'') FROM spare_part WHERE name_spare_part=? ORDER BY id_spare_part LIMIT 1`, partName).Scan(&existingID, &existingName)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			evidence = fmt.Sprintf("part_name=%s existing=false new_spare_part=true", partName)
		case err != nil:
			addSupervisorUnknown(&evaluation, "خواندن اطلاعات قطعه انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		default:
			resolvedSparePartID = existingID
			linkedPartName = existingName
			evidence = fmt.Sprintf("spare_part_id=%d existing=true name=%s", existingID, existingName)
		}
	}

	if resolvedSparePartID > 0 {
		// spare_parts_inventory.spare_part_id is UNIQUE. On an edit the handler
		// updates the row by id and would hit that constraint when the selected
		// part already belongs to another inventory row. On a create (no id)
		// the handler looks up the row by spare_part_id and UPDATEs it when it
		// exists instead of inserting a second inventory row.
		var ownerID, ownerQuantity int64
		err := txQueryRow(a.dialect, tx,
			`SELECT id_spare_inventory, COALESCE(quantity,0) FROM spare_parts_inventory WHERE spare_part_id=? ORDER BY id_spare_inventory LIMIT 1`, resolvedSparePartID).Scan(&ownerID, &ownerQuantity)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			if !editing {
				evidence += " existing_inventory_id=0 will_update_existing_inventory=false"
			}
		case err != nil:
			addSupervisorUnknown(&evaluation, "خواندن اطلاعات موجودی قطعه انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		case editing && ownerID != editID:
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_SPARE_PART",
				Message: fmt.Sprintf("قطعهٔ انتخاب‌شده با شناسهٔ %d از قبل به ردیف موجودی دیگری با شناسهٔ %d متصل است؛ سرور نمی‌تواند ردیف در حال ویرایش را به آن قطعه منتقل کند. ردیف همان قطعه را ویرایش کن یا قطعهٔ دیگری انتخاب کن.", resolvedSparePartID, ownerID),
				Numbers: map[string]float64{
					"spare_part_id":      float64(resolvedSparePartID),
					"inventory_id":       float64(ownerID),
					"existing_inventory": float64(ownerID),
				},
				NextAction: &supervisorNext{Tab: "spare-parts", Label: "انتخاب قطعهٔ دیگر", Field: "spare_part_id"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		case !editing:
			// handler behavior: `SELECT id_spare_inventory ... WHERE
			// spare_part_id=? LIMIT 1` then UPDATE that row, not INSERT.
			evidence += fmt.Sprintf(" existing_inventory_id=%d existing_inventory_quantity=%d will_update_existing_inventory=true", ownerID, ownerQuantity)
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-002", Decision: "WARN", ReasonCode: "EXISTING_INVENTORY_WILL_UPDATE",
				Message: fmt.Sprintf("این قطعه از قبل یک ردیف موجودی با شناسهٔ %d و موجودی %d دارد؛ ذخیرهٔ این فرم به‌جای افزودن ردیف جدید، همان ردیف موجودی را به‌روزرسانی (UPDATE) می‌کند و مقدارهای نام قطعه، شماره قطعه، موجودی، وضعیت قطعه، تأمین‌کننده و توضیح آن را جایگزین می‌کند. اگر قصد افزودن ردیف جداگانه‌ای داری، ابتدا قطعه/ردیف موجودی را در فهرست بررسی کن.", ownerID, ownerQuantity),
				Numbers: map[string]float64{
					"spare_part_id":      float64(resolvedSparePartID),
					"inventory_id":       float64(ownerID),
					"existing_inventory": float64(ownerID),
					"existing_quantity":  float64(ownerQuantity),
				},
			})
		}

		// spareParts() writes inventory.part_name but does not update
		// spare_part.name_spare_part. The list reads a linked part's name from
		// spare_part first, so a different name would not be the name shown
		// after save. Guide that field limitation instead of allowing silence.
		// When spare_part_id is supplied without a part_name the handler accepts
		// the draft, so there is no name to compare or guide.
		if partName != "" && linkedPartName != partName {
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_SPARE_PART",
				Message:    fmt.Sprintf("نام قطعه («%s») با نام ثبت‌شدهٔ قطعهٔ انتخاب‌شده («%s») یکسان نیست. این فرم فقط ردیف موجودی را به‌روز می‌کند و نام قطعه را از اطلاعات اصلی قطعه می‌خواند؛ یا نام را با قطعهٔ انتخابی هماهنگ کن یا قطعهٔ دیگری انتخاب کن.", partName, linkedPartName),
				Numbers:    map[string]float64{"spare_part_id": float64(resolvedSparePartID)},
				NextAction: &supervisorNext{Tab: "spare-parts", Label: "اصلاح نام قطعه", Field: "part_name"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
	}

	if editing {
		evidence = fmt.Sprintf("editing=true inventory_id=%d %s", editID, evidence)
	}
	setSupervisorStep(&evaluation, "part", "done", evidence)
	finishSupervisorEvaluation(&evaluation)
	return evaluation
}

// evaluateSupervisorSparePartDelete is the read-only delete preflight for the
// spare-parts inventory form. sparePartByID() runs only
// `DELETE FROM spare_parts_inventory WHERE id_spare_inventory=?`: it has no
// existence check, no stock check and no machinery_service dependency guard.
// machinery_service rows reference spare_part_id (not the inventory id), so
// deleting the inventory row leaves those service rows pointing at a part whose
// stock row is gone and does not restore the removed quantity. Because the
// handler still accepts that delete, this evaluator reports the reference count
// and the stock effect in the summary instead of turning them into a GUIDE.
// It verifies that the target inventory row exists and never calls DELETE: the
// final delete remains the user's confirmed action and the handler's decision.
func (a *app) evaluateSupervisorSparePartDelete(graph *supervisorgraph.Graph, draft supervisorSparePartDraft) supervisorEvaluation {
	editID := draft.ID
	if editID <= 0 {
		editID = draft.EditingID
	}
	evaluation, _ := newSupervisorCoachEvaluation(graph, "spare-parts", "spare_part.delete")
	if editID <= 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_SPARE_PART",
			Message:    "شناسهٔ ردیف موجودی انبار قطعات برای حذف مشخص نیست؛ ردیف موجود را از فهرست انتخاب کن و دوباره تلاش کن.",
			NextAction: &supervisorNext{Tab: "spare-parts", Label: "انتخاب ردیف موجودی برای حذف", Field: "id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	var existingID, sparePartID, quantity int64
	err := a.queryRow(
		`SELECT id_spare_inventory, COALESCE(spare_part_id,0), COALESCE(quantity,0) FROM spare_parts_inventory WHERE id_spare_inventory=?`,
		editID).Scan(&existingID, &sparePartID, &quantity)
	switch {
	case err == nil:
	case errors.Is(err, sql.ErrNoRows):
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_SPARE_PART",
			Message: fmt.Sprintf("ردیف موجودی انبار قطعات با شناسهٔ %d برای حذف پیدا نشد؛ احتمالاً قبلاً حذف شده است. صفحه را تازه‌سازی کن و ردیف موجود را دوباره انتخاب کن.", editID),
			Numbers: map[string]float64{
				"id":             float64(editID),
				"inventory_id":   float64(editID),
				"editing_target": float64(editID),
			},
			NextAction: &supervisorNext{Tab: "spare-parts", Label: "تازه‌سازی فهرست موجودی قطعات", Field: "id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	default:
		addSupervisorUnknown(&evaluation, "خواندن ردیف موجودی در حال حذف انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	references := int64(0)
	if sparePartID > 0 {
		if err := a.queryRow(`SELECT COUNT(*) FROM machinery_service WHERE spare_part_id=?`, sparePartID).Scan(&references); err != nil {
			addSupervisorUnknown(&evaluation, "خواندن ارجاع‌های سرویس ماشین به قطعهٔ در حال حذف انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
	}

	setSupervisorStep(&evaluation, "draft_fields", "done",
		fmt.Sprintf("delete=true inventory_id=%d exists=true handler=sparePartByID", editID))
	setSupervisorStep(&evaluation, "quantity", "done",
		fmt.Sprintf("delete=true stock_quantity=%d stock_removed_by_handler=true stock_restored=false", quantity))
	setSupervisorStep(&evaluation, "part", "done",
		fmt.Sprintf("delete=true spare_part_id=%d machinery_service_refs=%d handler_dependency_guard=none", sparePartID, references))
	finishSupervisorEvaluation(&evaluation)
	setSupervisorStep(&evaluation, "ready", "current",
		fmt.Sprintf("delete=true inventory_id=%d final_delete=user_confirmed handler_final_check=sparePartByID awaits_handler=true; coach_deleted=false", editID))
	if references > 0 {
		evaluation.Summary = fmt.Sprintf("پیش‌بررسی حذف ردیف موجودی قطعهٔ شمارهٔ %d (spare_part_id=%d): ردیف وجود دارد. handler موجودی قطعات (sparePartByID) فقط «DELETE FROM spare_parts_inventory WHERE id_spare_inventory=?» را اجرا می‌کند و هیچ گارد وابستگی یا بررسی موجودی ندارد. با این حال %d رکورد machinery_service به همین spare_part_id ارجاع می‌دهد؛ این handler آن‌ها را حذف یا قفل نمی‌کند و ردیف موجودی با موجودی %d حذف می‌شود و موجودی برنمی‌گردد، پس سابقهٔ سرویس‌ها بدون ردیف موجودی می‌ماند. حذف نهایی فقط با تأیید خود کاربر و بررسی نهایی همان handler انجام می‌شود؛ جوجو فقط می‌خواند و چیزی حذف نمی‌کند.", editID, sparePartID, references, quantity)
	} else {
		evaluation.Summary = fmt.Sprintf("پیش‌بررسی حذف ردیف موجودی قطعهٔ شمارهٔ %d (spare_part_id=%d): ردیف وجود دارد. handler موجودی قطعات (sparePartByID) فقط «DELETE FROM spare_parts_inventory WHERE id_spare_inventory=?» را اجرا می‌کند و هیچ گارد وابستگی یا بررسی موجودی ندارد. هیچ رکورد machinery_service به این spare_part_id ارجاع نمی‌دهد. ردیف موجودی با موجودی %d حذف می‌شود و این handler موجودی را برنمی‌گرداند. حذف نهایی فقط با تأیید خود کاربر و بررسی نهایی همان handler انجام می‌شود؛ جوجو فقط می‌خواند و چیزی حذف نمی‌کند.", editID, sparePartID, quantity)
	}
	return evaluation
}
