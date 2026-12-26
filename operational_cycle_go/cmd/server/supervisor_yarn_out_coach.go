package main

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strings"

	"textile-operational-cycle/internal/supervisorgraph"
)

// supervisorYarnOutDraft mirrors the yarn-out (خروج نخ) form (W-A02). Evaluation is a
// read-only computation: it never calls nakhKhor, nakhKhorByID or any other
// handler that inserts, updates or deletes a yarn-out row or balance.
type supervisorYarnOutDraft struct {
	ID              int64   `json:"id"`
	EditingID       int64   `json:"editing_id"`
	Hambaft         string  `json:"hambaft"`
	Weight          float64 `json:"weight"`
	OwnerMosh       string  `json:"owner_mosh"`
	MoshName        string  `json:"mosh_name"`
	NakhName        string  `json:"nakh_name"`
	DestinationType string  `json:"destination_type"`
}

// evaluateSupervisorYarnOut explains the checks nakhKhor runs before it
// accepts a new yarn-out row: required fields, destination warper|other, valid
// owner/yarn/warper lookups, and enough warehouse balance for the exact
// (owner_mosh, hambaft, nakh_name) dimension. Every query runs inside a
// read-only transaction and only issues SELECTs. The writable nakhKhor handler
// stays the sole authority for the final save.
//
// Editing an existing row is reported as UNKNOWN (PILOT-EDIT-001) because the
// read-only coach does not evaluate replacement of an existing balance row.
// A-004 and A-005 are advisory catalog context for yarn-out in the graph and
// are not emitted directly here.
func (a *app) evaluateSupervisorYarnOut(graph *supervisorgraph.Graph, draft supervisorYarnOutDraft) supervisorEvaluation {
	evaluation, _ := newSupervisorCoachEvaluation(graph, "yarn-out", "yarn_out.create")
	if draft.ID > 0 || draft.EditingID > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "PILOT-EDIT-001", Decision: "UNKNOWN", ReasonCode: "EDIT_NOT_SUPPORTED",
			Message: "راهنمای زنده فعلاً فقط برای ثبت خروج نخ جدید است؛ برای ویرایش از اعتبارسنجی خود فرم و سرور استفاده کن.",
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	// Normalise exactly like nakhKhor: trim names, fold digit forms in hambaft,
	// and treat an omitted destination as the form default "warper".
	hambaft := strings.TrimSpace(machineDigits(strings.TrimSpace(draft.Hambaft)))
	owner := strings.TrimSpace(draft.OwnerMosh)
	mosh := strings.TrimSpace(draft.MoshName)
	nakh := strings.TrimSpace(draft.NakhName)
	destination := strings.TrimSpace(draft.DestinationType)
	if destination == "" {
		destination = "warper"
	}

	missing := make([]string, 0, 5)
	if hambaft == "" {
		missing = append(missing, "هم‌بافت نخ")
	}
	if owner == "" {
		missing = append(missing, "مالک نخ")
	}
	if mosh == "" {
		missing = append(missing, "مقصد خروج")
	}
	if nakh == "" {
		missing = append(missing, "نوع نخ")
	}
	if draft.Weight == 0 {
		missing = append(missing, "وزن خروج")
	}
	if len(missing) > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "A-002", Decision: "GUIDE", ReasonCode: "DRAFT_INCOMPLETE",
			Message:    "برای بررسی خروج نخ این موارد را کامل کن: " + supervisorMissingList(missing) + ".",
			NextAction: &supervisorNext{Tab: "yarn-out", Label: "تکمیل فرم خروج نخ", Field: "form"},
		})
	}
	if !finiteSalonNumber(draft.Weight) || draft.Weight < 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "A-002", Decision: "GUIDE", ReasonCode: "INVALID_WEIGHT",
			Message:    "وزن خروج باید عددی متناهی و بزرگ‌تر از صفر باشد؛ مقدار واردشده را اصلاح کن.",
			NextAction: &supervisorNext{Tab: "yarn-out", Label: "اصلاح وزن خروج", Field: "weight"},
		})
	}
	if destination != "warper" && destination != "other" {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "A-002", Decision: "GUIDE", ReasonCode: "INVALID_DESTINATION",
			Message:    "نوع مقصد خروج نخ باید چله‌پیچ یا مشتری/مصرف دیگر باشد.",
			NextAction: &supervisorNext{Tab: "yarn-out", Label: "اصلاح نوع مقصد خروج نخ", Field: "destination_type"},
		})
	}
	if len(evaluation.Findings) > 0 {
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	setSupervisorStep(&evaluation, "draft_fields", "done",
		fmt.Sprintf("fields=complete destination=%s weight=%.3f", destination, draft.Weight))

	tx, err := a.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		addSupervisorUnknown(&evaluation, "آماده‌سازی خواندن اطلاعات پایه و موجودی انبار خروج نخ انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	defer tx.Rollback()

	var ownerExists, yarnExists int64
	if err := txQueryRow(a.dialect, tx,
		`SELECT COUNT(*) FROM mosh_name WHERE name_mosh=?`, owner).Scan(&ownerExists); err != nil {
		addSupervisorUnknown(&evaluation, "خواندن مالک نخ انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if err := txQueryRow(a.dialect, tx,
		`SELECT COUNT(*) FROM nakh_name WHERE name_nakh_name=?`, nakh).Scan(&yarnExists); err != nil {
		addSupervisorUnknown(&evaluation, "خواندن نوع نخ انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if ownerExists == 0 || yarnExists == 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "A-002", Decision: "GUIDE", ReasonCode: "INVALID_OWNER_OR_YARN",
			Message:    "مالک نخ یا نوع نخ در اطلاعات اولیه معتبر نیست؛ آن را از فهرست‌های معتبر انتخاب کن.",
			NextAction: &supervisorNext{Tab: "yarn-out", Label: "انتخاب مالک و نوع نخ معتبر", Field: "owner_mosh"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if destination == "warper" {
		var warperExists int64
		if err := txQueryRow(a.dialect, tx,
			`SELECT COUNT(*) FROM chellepich WHERE name_chellepich=?`, mosh).Scan(&warperExists); err != nil {
			addSupervisorUnknown(&evaluation, "خواندن چله‌پیچ مقصد خروج نخ انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		if warperExists == 0 {
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "A-002", Decision: "GUIDE", ReasonCode: "INVALID_WARPER",
				Message:    "چله‌پیچ مقصد در اطلاعات اولیه پیدا نشد؛ آن را از فهرست چله‌پیچ‌ها انتخاب کن.",
				NextAction: &supervisorNext{Tab: "yarn-out", Label: "انتخاب چله‌پیچ مقصد", Field: "mosh_name"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
	}
	setSupervisorStep(&evaluation, "owner_yarn", "done",
		fmt.Sprintf("owner=%s yarn=%s destination=%s", owner, nakh, destination))

	// Same warehouse balance as warehouseYarnBalance, but read through the
	// read-only transaction so a query error is reported as UNKNOWN instead of
	// being silently treated as a zero balance. The draft is always a new row
	// here, so the excluded id stays zero and every existing movement counts.
	var inbound, outbound, salonNet float64
	if err := txQueryRow(a.dialect, tx,
		`SELECT COALESCE(SUM(w_vor_nakh_vor),0) FROM nakh_vor
			WHERE moshname_nakh_vor=? AND hambaft_nakh_vor=? AND nakh_name_nakh_vor=?`,
		owner, hambaft, nakh).Scan(&inbound); err != nil {
		addSupervisorUnknown(&evaluation, "خواندن ورود نخ انبار انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if err := txQueryRow(a.dialect, tx,
		`SELECT COALESCE(SUM(ABS(w_vor_nakh_khor)),0) FROM nakh_khor
			WHERE COALESCE(NULLIF(owner_mosh_nakh_khor,''),moshname_nakh_khor)=? AND hambaft_nakh_khor=? AND nakh_name_nakh_khor=? AND id_nakh_khor<>?`,
		owner, hambaft, nakh, draft.ID).Scan(&outbound); err != nil {
		addSupervisorUnknown(&evaluation, "خواندن خروج نخ‌های ثبت‌شدهٔ انبار انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if err := txQueryRow(a.dialect, tx,
		`SELECT COALESCE(SUM(w_nakh_salon),0) FROM nakh_salon
			WHERE mosh_name_nakh_salon=? AND ham_nakh_salon=? AND COALESCE(nakh_name_nakh_salon,'')=? AND id_nakh_salon<>?`,
		owner, hambaft, nakh, int64(0)).Scan(&salonNet); err != nil {
		addSupervisorUnknown(&evaluation, "خواندن مصرف نخ سالن انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	available := inbound - outbound - salonNet
	if draft.Weight > available+0.001 {
		deficit := math.Max(0, draft.Weight-available)
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "A-002", Decision: "GUIDE", ReasonCode: "WAREHOUSE_SHORTAGE",
			Message: fmt.Sprintf("موجودی انبار این نخ کافی نیست؛ موجودی قابل خروج %s کیلوگرم، نیاز %s کیلوگرم و کسری %s کیلوگرم است.",
				supervisorFormatKg(available), supervisorFormatKg(draft.Weight), supervisorFormatKg(deficit)),
			Numbers: map[string]float64{
				"required": draft.Weight, "requested": draft.Weight,
				"available": available, "deficit": deficit,
				"inbound": inbound, "outbound": outbound, "salon_net": salonNet,
			},
			NextAction: &supervisorNext{Tab: "yarn-out", Label: "بازبینی موجودی انبار و وزن خروج", Field: "weight"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	setSupervisorStep(&evaluation, "stock", "done",
		fmt.Sprintf("inbound=%.3f outbound=%.3f salon_net=%.3f available=%.3f required=%.3f",
			inbound, outbound, salonNet, available, draft.Weight))
	finishSupervisorEvaluation(&evaluation)
	return evaluation
}
