package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"

	"textile-operational-cycle/internal/supervisorgraph"
)

// supervisorMachineryServiceDraft mirrors the fields the machinery-services
// form sends as live context for the read-only coach (W-S03). The regular
// machineryServices() POST uses the same JSON field names. Evaluating this
// draft never forwards it to machineryServices() and never inserts, updates or
// deletes a machinery_service row, a spare part stock row, or any other row.
type supervisorMachineryServiceDraft struct {
	ID            int64   `json:"id"`
	EditingID     int64   `json:"editing_id"`
	MachineryName string  `json:"machinery_name"`
	ServiceDate   string  `json:"service_date"`
	ServiceTypeID int64   `json:"service_type_id"`
	SparePartID   int64   `json:"spare_part_id"`
	Quantity      float64 `json:"quantity"`
	Description   string  `json:"description"`
	OperatorName  string  `json:"operator_name"`
}

// evaluateSupervisorMachineryService is read-only pre-save guidance for W-S03.
// It repeats the new-record checks machineryServices() performs and adds the
// form-level checks the UI relies on:
//
//   - machinery_name and service_date must not be blank. machineryServices()
//     only checks that they are non-empty; it does not enforce a date format,
//     so any non-blank date text is accepted here too. Description is optional;
//   - service_type_id is optional (0 is stored as NULL). A supplied id must be
//     an active row in the service_type lookup the "نوع سرویس" select reads;
//   - operator_name is optional (blank is stored as-is). A supplied name must
//     be an active row in the operator_name lookup the "اپراتور" select reads;
//   - spare_part_id is optional (0 is stored as NULL). When a part is selected,
//     quantity must be a finite, positive whole number, and the selected part
//     must have a spare_parts_inventory row whose quantity is at least the
//     requested amount. Those are the same checks the handler runs before it
//     subtracts stock. Without a selected part the handler forces quantity to
//     0, so quantity is not required in that case;
//   - description stays optional and is never required.
//
// Editing (id or editing_id > 0) uses the same field rules and first checks
// that the machinery_service row machineryServices() would UPDATE still
// exists. The handler switches to its UPDATE branch on id > 0; editing_id is
// the draft-only marker the form bridge may send, so it is only a fallback
// when id is absent. A missing row is GUIDE E-002
// (MACHINERY_SERVICE_NOT_FOUND).
//
// The handler's update first restores the old spare-part quantity and only
// then checks and consumes the new quantity. The coach mirrors that order
// read-only: when the selected part is unchanged, the restored old quantity
// is available again before the new quantity is checked; when the part
// changes, the old part is restored and the new part is checked against its
// own current stock. A cleared part restores the old part without consuming
// anything. Every read error becomes G-002 UNKNOWN; only SELECTs run, inside
// a read-only transaction. Steps are marked done only after their facts were
// verified.
func (a *app) evaluateSupervisorMachineryService(graph *supervisorgraph.Graph, draft supervisorMachineryServiceDraft) supervisorEvaluation {
	// machineryServices() switches to its UPDATE branch on id > 0 and reads
	// only `id` from the POST body; editing_id is the draft-only marker the
	// form bridge may send. Prefer id (the handler's choice) and fall back to
	// editing_id so both draft shapes an evaluate caller can send resolve the
	// same target.
	editID := draft.ID
	if editID <= 0 {
		editID = draft.EditingID
	}
	operation := "machinery_service.create"
	if editID > 0 {
		operation = "machinery_service.update"
	}
	evaluation, _ := newSupervisorCoachEvaluation(graph, "machinery-services", operation)

	var tx *sql.Tx
	var err error
	var oldPart, oldQuantity int64
	if editID > 0 {
		tx, err = a.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
		if err != nil {
			addSupervisorUnknown(&evaluation, "آماده‌سازی خواندن اطلاعات خدمات ماشین‌آلات انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		defer tx.Rollback()
		var existingID int64
		err = txQueryRow(a.dialect, tx,
			`SELECT id_machinery_service, COALESCE(spare_part_id,0), COALESCE(quantity_spare,1) FROM machinery_service WHERE id_machinery_service=?`,
			editID).Scan(&existingID, &oldPart, &oldQuantity)
		if errors.Is(err, sql.ErrNoRows) {
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-002", Decision: "GUIDE", ReasonCode: "MACHINERY_SERVICE_NOT_FOUND",
				Message:    fmt.Sprintf("رکورد خدمات ماشین‌آلات در حال ویرایش با شناسهٔ %d پیدا نشد؛ احتمالاً قبلاً حذف شده است. صفحه را تازه‌سازی کن و رکورد موجود را دوباره برای ویرایش انتخاب کن.", editID),
				Numbers:    map[string]float64{"edit_id": float64(editID)},
				NextAction: &supervisorNext{Tab: "machinery-services", Label: "تازه‌سازی فهرست خدمات ماشین‌آلات", Field: "id"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		if err != nil {
			addSupervisorUnknown(&evaluation, "خواندن رکورد خدمات ماشین‌آلات در حال ویرایش انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
	}

	machineryName := strings.TrimSpace(draft.MachineryName)
	serviceDate := strings.TrimSpace(draft.ServiceDate)
	operatorName := strings.TrimSpace(draft.OperatorName)

	missing := make([]string, 0, 2)
	if machineryName == "" {
		missing = append(missing, "نام ماشین")
	}
	if serviceDate == "" {
		missing = append(missing, "تاریخ سرویس")
	}
	if len(missing) > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "DRAFT_INCOMPLETE",
			Message:    "برای بررسی ثبت خدمات ماشین‌آلات این موارد را کامل کن: " + supervisorMissingList(missing) + ".",
			NextAction: &supervisorNext{Tab: "machinery-services", Label: "تکمیل فرم خدمات ماشین‌آلات", Field: "form"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	if draft.ServiceTypeID < 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_SERVICE_TYPE",
			Message:    fmt.Sprintf("شناسهٔ نوع سرویس %d معتبر نیست؛ آن را از فهرست انواع سرویس انتخاب کن یا خالی بگذار.", draft.ServiceTypeID),
			Numbers:    map[string]float64{"service_type_id": float64(draft.ServiceTypeID)},
			NextAction: &supervisorNext{Tab: "machinery-services", Label: "انتخاب مجدد نوع سرویس", Field: "service_type_id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	if tx == nil {
		tx, err = a.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
		if err != nil {
			addSupervisorUnknown(&evaluation, "آماده‌سازی خواندن اطلاعات خدمات ماشین‌آلات انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		defer tx.Rollback()
	}

	serviceTypeEvidence := "service_type_id=0 service_type=not_set"
	if draft.ServiceTypeID > 0 {
		var serviceTypeName string
		err := txQueryRow(a.dialect, tx,
			`SELECT COALESCE(name_service_type,'') FROM service_type WHERE id_service_type=? AND COALESCE(is_active,1)=1`,
			draft.ServiceTypeID).Scan(&serviceTypeName)
		if errors.Is(err, sql.ErrNoRows) {
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_SERVICE_TYPE",
				Message:    fmt.Sprintf("نوع سرویس انتخاب‌شده با شناسهٔ %d در اطلاعات اولیه پیدا نشد؛ آن را از فهرست انواع سرویس انتخاب کن یا خالی بگذار.", draft.ServiceTypeID),
				Numbers:    map[string]float64{"service_type_id": float64(draft.ServiceTypeID)},
				NextAction: &supervisorNext{Tab: "machinery-services", Label: "انتخاب مجدد نوع سرویس", Field: "service_type_id"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		if err != nil {
			addSupervisorUnknown(&evaluation, "خواندن نوع سرویس انتخاب‌شده انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		serviceTypeEvidence = fmt.Sprintf("service_type_id=%d service_type=%s", draft.ServiceTypeID, strings.TrimSpace(serviceTypeName))
	}
	fieldsEvidence := fmt.Sprintf("fields=complete machinery_name=%s service_date=%s %s", machineryName, serviceDate, serviceTypeEvidence)
	if editID > 0 {
		fieldsEvidence = fmt.Sprintf("edit_id=%d exists=true ", editID) + fieldsEvidence
	}
	setSupervisorStep(&evaluation, "draft_fields", "done", fieldsEvidence)

	operatorEvidence := "operator_name=not_set"
	if operatorName != "" {
		var operatorID int64
		err := txQueryRow(a.dialect, tx,
			`SELECT id_operator FROM operator_name WHERE name_operator=? AND COALESCE(is_active,1)=1 ORDER BY id_operator LIMIT 1`,
			operatorName).Scan(&operatorID)
		if errors.Is(err, sql.ErrNoRows) {
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_OPERATOR",
				Message:    fmt.Sprintf("اپراتور/تحویل‌گیرندهٔ «%s» در اطلاعات اولیه پیدا نشد؛ آن را از فهرست اپراتورها انتخاب کن یا خالی بگذار.", operatorName),
				NextAction: &supervisorNext{Tab: "machinery-services", Label: "انتخاب مجدد اپراتور", Field: "operator_name"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		if err != nil {
			addSupervisorUnknown(&evaluation, "خواندن اپراتور انتخاب‌شده انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		operatorEvidence = fmt.Sprintf("operator_name=%s operator_id=%d", operatorName, operatorID)
	}
	descriptionEvidence := "description=empty"
	if strings.TrimSpace(draft.Description) != "" {
		descriptionEvidence = "description=present"
	}
	setSupervisorStep(&evaluation, "service", "done", operatorEvidence+" "+descriptionEvidence)

	if draft.SparePartID < 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_SPARE_PART",
			Message:    "شناسهٔ قطعهٔ مصرفی نامعتبر است؛ آن را از فهرست قطعه‌های دارای موجودی انتخاب کن یا خالی بگذار.",
			Numbers:    map[string]float64{"spare_part_id": float64(draft.SparePartID)},
			NextAction: &supervisorNext{Tab: "machinery-services", Label: "انتخاب مجدد قطعهٔ مصرفی", Field: "spare_part_id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if draft.SparePartID == 0 {
		// machineryServices() clears quantity when no part is selected, so
		// neither a part nor a quantity is required for a valid draft.
		spareEvidence := "spare_part_id=0 spare_part=not_set quantity=0 quantity_input_ignored=true"
		if editID > 0 {
			// The handler restores the old part before clearing the selection,
			// even though no new quantity is consumed.
			restoreEvidence := fmt.Sprintf("edit_id=%d old_spare_part_id=%d old_quantity=%d", editID, oldPart, oldQuantity)
			if oldPart > 0 {
				var oldStock int64
				err := txQueryRow(a.dialect, tx,
					`SELECT COALESCE(quantity,0) FROM spare_parts_inventory WHERE spare_part_id=?`, oldPart).Scan(&oldStock)
				switch {
				case errors.Is(err, sql.ErrNoRows):
					restoreEvidence += " old_stock=missing"
				case err != nil:
					addSupervisorUnknown(&evaluation, "خواندن موجودی قطعهٔ قبلی برای بازگردانی انجام نشد؛ نتیجه نامعلوم است.")
					finishSupervisorEvaluation(&evaluation)
					return evaluation
				default:
					restoreEvidence += fmt.Sprintf(" old_stock_before=%d restored_quantity=%d old_stock_after=%d", oldStock, oldQuantity, oldStock+oldQuantity)
				}
			}
			spareEvidence = restoreEvidence + " " + spareEvidence
		}
		setSupervisorStep(&evaluation, "spare_parts", "done", spareEvidence)
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	quantityFinite := finiteSalonNumber(draft.Quantity)
	if !quantityFinite || draft.Quantity <= 0 || draft.Quantity != math.Trunc(draft.Quantity) || draft.Quantity >= float64(math.MaxInt64) {
		finding := supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_QUANTITY",
			Message:    "تعداد مصرفی قطعه باید عددی صحیح، متناهی و بزرگ‌تر از صفر باشد.",
			NextAction: &supervisorNext{Tab: "machinery-services", Label: "اصلاح تعداد مصرفی قطعه", Field: "quantity"},
		}
		if quantityFinite {
			// A non-finite quantity cannot be represented in the JSON response.
			finding.Numbers = map[string]float64{"quantity": draft.Quantity}
		}
		addSupervisorFinding(&evaluation, finding)
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	quantity := int64(draft.Quantity)

	// The handler restores the old part before it reads and consumes the new
	// part, so read that restored stock only for the edit evidence and for
	// the same-part check below. A missing old inventory row makes the
	// handler's restore a no-op; it is not itself a validation failure.
	oldStock := int64(0)
	oldStockFound := true
	if editID > 0 && oldPart > 0 {
		err = txQueryRow(a.dialect, tx,
			`SELECT COALESCE(quantity,0) FROM spare_parts_inventory WHERE spare_part_id=?`, oldPart).Scan(&oldStock)
		if errors.Is(err, sql.ErrNoRows) {
			oldStock = 0
			oldStockFound = false
		} else if err != nil {
			addSupervisorUnknown(&evaluation, "خواندن موجودی قطعهٔ قبلی برای بازگردانی انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
	}

	var stock int64
	var partName string
	err = txQueryRow(a.dialect, tx,
		`SELECT COALESCE(spi.quantity,0), COALESCE(sp.name_spare_part, spi.part_name, '')
			FROM spare_parts_inventory spi
			LEFT JOIN spare_part sp ON sp.id_spare_part=spi.spare_part_id
			WHERE spi.spare_part_id=?`, draft.SparePartID).Scan(&stock, &partName)
	if errors.Is(err, sql.ErrNoRows) {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_SPARE_PART",
			Message:    fmt.Sprintf("قطعهٔ مصرفی انتخاب‌شده با شناسهٔ %d در موجودی انبار قطعات پیدا نشد؛ آن را از فهرست قطعه‌های دارای موجودی انتخاب کن یا خالی بگذار.", draft.SparePartID),
			Numbers:    map[string]float64{"spare_part_id": float64(draft.SparePartID)},
			NextAction: &supervisorNext{Tab: "machinery-services", Label: "انتخاب مجدد قطعهٔ مصرفی", Field: "spare_part_id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if err != nil {
		addSupervisorUnknown(&evaluation, "خواندن موجودی قطعهٔ انتخاب‌شده انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	available := stock
	restoreToSelected := int64(0)
	if editID > 0 && oldPart > 0 && oldPart == draft.SparePartID {
		// Same part: the handler adds back the old quantity before checking
		// and subtracting the new quantity (the net effect is the difference).
		available = stock + oldQuantity
		restoreToSelected = oldQuantity
	}
	if available < quantity {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INSUFFICIENT_SPARE_PART_STOCK",
			Message: fmt.Sprintf("موجودی قطعهٔ «%s» برای این سرویس کافی نیست؛ موجودی فعلی %d و تعداد درخواستی %d است.",
				partName, available, quantity),
			Numbers: map[string]float64{
				"available": float64(available),
				"requested": float64(quantity),
				"deficit":   float64(quantity - available),
			},
			NextAction: &supervisorNext{Tab: "machinery-services", Label: "بازبینی موجودی قطعه", Field: "quantity"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	spareEvidence := fmt.Sprintf("spare_part_id=%d spare_part=%s stock_before=%d quantity=%d stock_after=%d",
		draft.SparePartID, partName, stock, quantity, stock-quantity)
	if editID > 0 {
		oldEvidence := fmt.Sprintf("edit_id=%d old_spare_part_id=%d old_quantity=%d", editID, oldPart, oldQuantity)
		if oldPart > 0 {
			if oldStockFound {
				oldEvidence += fmt.Sprintf(" old_stock_before=%d restored_quantity=%d old_stock_after=%d", oldStock, oldQuantity, oldStock+oldQuantity)
			} else {
				oldEvidence += " old_stock=missing"
			}
		}
		spareEvidence = oldEvidence + " " + fmt.Sprintf(
			"spare_part_id=%d spare_part=%s stock_before=%d restore_quantity=%d available_after_restore=%d quantity=%d stock_after=%d",
			draft.SparePartID, partName, stock, restoreToSelected, available, quantity, available-quantity)
	}
	setSupervisorStep(&evaluation, "spare_parts", "done", spareEvidence)
	finishSupervisorEvaluation(&evaluation)
	return evaluation
}
