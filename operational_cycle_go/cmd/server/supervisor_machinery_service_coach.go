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
// Editing (id or editing_id > 0) is UNKNOWN because the live draft cannot be
// checked safely against the rows the handler would update. Every read error
// becomes G-002 UNKNOWN; only SELECTs run, inside a read-only transaction.
// Steps are marked done only after their facts were verified.
func (a *app) evaluateSupervisorMachineryService(graph *supervisorgraph.Graph, draft supervisorMachineryServiceDraft) supervisorEvaluation {
	evaluation, _ := newSupervisorCoachEvaluation(graph, "machinery-services", "machinery_service.create")
	if draft.ID > 0 || draft.EditingID > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "PILOT-EDIT-001", Decision: "UNKNOWN", ReasonCode: "EDIT_NOT_SUPPORTED",
			Message: "راهنمای زنده فعلاً فقط برای ثبت خدمات جدید ماشین‌آلات است؛ برای ویرایش از اعتبارسنجی خود فرم و سرور استفاده کن.",
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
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

	tx, err := a.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		addSupervisorUnknown(&evaluation, "آماده‌سازی خواندن اطلاعات خدمات ماشین‌آلات انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	defer tx.Rollback()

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
	setSupervisorStep(&evaluation, "draft_fields", "done",
		fmt.Sprintf("fields=complete machinery_name=%s service_date=%s %s", machineryName, serviceDate, serviceTypeEvidence))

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
		setSupervisorStep(&evaluation, "spare_parts", "done", "spare_part_id=0 spare_part=not_set quantity=0 quantity_input_ignored=true")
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
	if stock < quantity {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INSUFFICIENT_SPARE_PART_STOCK",
			Message: fmt.Sprintf("موجودی قطعهٔ «%s» برای این سرویس کافی نیست؛ موجودی فعلی %d و تعداد درخواستی %d است.",
				partName, stock, quantity),
			Numbers: map[string]float64{
				"available": float64(stock),
				"requested": float64(quantity),
				"deficit":   float64(quantity - stock),
			},
			NextAction: &supervisorNext{Tab: "machinery-services", Label: "بازبینی موجودی قطعه", Field: "quantity"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	setSupervisorStep(&evaluation, "spare_parts", "done",
		fmt.Sprintf("spare_part_id=%d spare_part=%s stock_before=%d quantity=%d stock_after=%d",
			draft.SparePartID, partName, stock, quantity, stock-quantity))
	finishSupervisorEvaluation(&evaluation)
	return evaluation
}
