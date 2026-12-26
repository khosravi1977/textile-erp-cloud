package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// evaluateSupervisorSalonDelete is the read-only preflight for removing one
// production roll from the salon page. It mirrors only what salonByPath()'s
// DELETE branch actually enforces before it removes a row:
//
//   - the target id (draft.ID, falling back to EditingID) selects the salon
//     row, and the stored machin_salon/shom_chelle_salon are read from it.
//     The handler itself ignores a missing row and still returns success, so
//     the guide deliberately surfaces that as GUIDE E-002 NOT_FOUND instead;
//   - the handler uses the decimal id as the taghe code and rejects (409) when
//     f_khor has an invoice row with taghe_cod_f_khor=<code> or
//     loading_reservations has taghe_code=<code>. Both lookups below are the
//     same SELECT ... LIMIT 1 queries the handler runs, with the same
//     COALESCE(..., empty string) emptiness test. Such a reference is GUIDE E-007;
//   - there is no chelle, formula, stock, or offline-reservation guard on the
//     delete branch. After removing the row, salonByPath locks salon
//     materials, inserts the code into salon_code_history and calls
//     rebuildConsumptionTx(machine, shom) for the stored machine/chelle. This
//     evaluator never calls any of those writes. It only previews the derived
//     material balance with a read-only CTE that hides the target row, so the
//     report can say how much warp/weft the removal frees.
//
// All reads happen inside one read-only transaction. A read error on a fact
// the handler's guard relies on, or on the optional stock preview, becomes
// G-002 UNKNOWN. A missing chelle row (sql.ErrNoRows on the preview) is not a
// database error: it only makes the preview unavailable and the delete stays
// ALLOWed, just like the handler, because no stock guard exists.
func (a *app) evaluateSupervisorSalonDelete(ctx context.Context, draft supervisorSalonDraft) supervisorEvaluation {
	targetID := draft.ID
	if targetID <= 0 {
		targetID = draft.EditingID
	}
	evaluation := supervisorEvaluation{
		Success: true, Operation: "production_roll.delete", RuleSetVersion: supervisorGuideRuleSet,
		Mode: "guide", AsOf: time.Now().UTC().Format(time.RFC3339), Steps: supervisorSalonSteps(),
		Findings: []supervisorSalonNumber{},
	}
	if targetID <= 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "NOT_FOUND",
			Message:    "شناسهٔ طاقه برای حذف مشخص نیست؛ طاقهٔ موجود را از فهرست سالن انتخاب کن و دوباره تلاش کن.",
			NextAction: &supervisorNext{Tab: "salon", Label: "انتخاب طاقه برای حذف", Field: "id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	tx, txErr := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if txErr != nil {
		unknownSupervisorEvaluation(&evaluation, "آماده‌سازی خواندن طاقهٔ در حال حذف انجام نشد؛ نتیجهٔ نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	defer tx.Rollback()

	var machine, shom, kala, hamPod, hamChelle, user string
	var chelleID int64
	var weight, metr, tarPercent, podPercent float64
	err := txQueryRow(a.dialect, tx, `SELECT COALESCE(machin_salon,''),COALESCE(shom_chelle_salon,''),COALESCE(chelle_id_salon,0),
		COALESCE(kala_salon,''),COALESCE(ham_pod_salon,''),COALESCE(ham_chelle_salon,''),COALESCE(user_salon,''),
		COALESCE(w_salon,0),COALESCE(metr_salon,0),COALESCE(tar_percent_salon,0),COALESCE(pod_percent_salon,0)
		FROM salon WHERE id_salon=?`, targetID).
		Scan(&machine, &shom, &chelleID, &kala, &hamPod, &hamChelle, &user, &weight, &metr, &tarPercent, &podPercent)
	switch {
	case err == nil:
	case errors.Is(err, sql.ErrNoRows):
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "NOT_FOUND",
			Message:    fmt.Sprintf("طاقهٔ سالن در حال حذف با شناسهٔ %d پیدا نشد؛ احتمالاً قبلاً حذف شده است. صفحه را تازه‌سازی کن و طاقهٔ موجود را دوباره برای حذف انتخاب کن.", targetID),
			Numbers:    map[string]float64{"id": float64(targetID), "edit_id": float64(targetID), "delete_id": float64(targetID)},
			NextAction: &supervisorNext{Tab: "salon", Label: "تازه‌سازی فهرست طاقه‌ها", Field: "id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	default:
		unknownSupervisorEvaluation(&evaluation, "خواندن طاقهٔ سالن در حال حذف انجام نشد؛ نتیجهٔ نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	setSupervisorStep(&evaluation, "chelle_eligible", "done", fmt.Sprintf(
		"delete=true edit_id=%d exists=true handler=salonByPath machine=%s shom_chelle=%s chelle_id=%d kala=%s ham_pod=%s ham_chelle=%s weight=%.3f metr=%.3f tar_percent=%.3f pod_percent=%.3f user=%s",
		targetID, strings.TrimSpace(machine), strings.TrimSpace(shom), chelleID, kala, hamPod, hamChelle, weight, metr, tarPercent, podPercent, user))

	code := strconv.FormatInt(targetID, 10)
	var invoiceNo string
	invoiceErr := txQueryRow(a.dialect, tx, `SELECT COALESCE(shom_f_khor,'') FROM f_khor WHERE taghe_cod_f_khor=? LIMIT 1`, code).Scan(&invoiceNo)
	if invoiceErr != nil && !errors.Is(invoiceErr, sql.ErrNoRows) {
		unknownSupervisorEvaluation(&evaluation, "خواندن ارجاع فاکتور خروج این طاقه انجام نشد؛ نتیجهٔ نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	var loadingSession string
	loadingErr := txQueryRow(a.dialect, tx, `SELECT COALESCE(session_id,'') FROM loading_reservations WHERE taghe_code=? LIMIT 1`, code).Scan(&loadingSession)
	if loadingErr != nil && !errors.Is(loadingErr, sql.ErrNoRows) {
		unknownSupervisorEvaluation(&evaluation, "خواندن ارجاع رزرو بارگیری این طاقه انجام نشد؛ نتیجهٔ نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	invoiceRefs, loadingRefs := 0.0, 0.0
	if invoiceNo != "" {
		invoiceRefs = 1
	}
	if loadingSession != "" {
		loadingRefs = 1
	}
	if invoiceRefs > 0 || loadingRefs > 0 {
		references := make([]string, 0, 2)
		if invoiceNo != "" {
			references = append(references, fmt.Sprintf("فاکتور خروج %s", invoiceNo))
		}
		if loadingSession != "" {
			references = append(references, fmt.Sprintf("رزرو بارگیری %s", loadingSession))
		}
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-007", Decision: "GUIDE", ReasonCode: "ROLL_IN_USE",
			Message: fmt.Sprintf("این طاقه در فاکتور خروج یا بارگیری استفاده شده و قابل حذف نیست. طاقهٔ سالن شمارهٔ %d در %s ارجاع دارد؛ handler حذف سالن (salonByPath) همین ارجاع را پیش از حذف بررسی می‌کند و با 409 پاسخ می‌دهد. ابتدا این ارجاع را بررسی کن؛ تا وقتی باقی است این طاقه حذف نمی‌شود.", targetID, strings.Join(references, " و ")),
			Numbers: map[string]float64{
				"id": float64(targetID), "edit_id": float64(targetID), "delete_id": float64(targetID),
				"invoice_refs": invoiceRefs, "loading_refs": loadingRefs,
			},
			NextAction: &supervisorNext{Tab: "out-invoice", Label: "بررسی فاکتور خروج و رزرو بارگیری طاقه", Field: "items"},
		})
		finishSupervisorEvaluation(&evaluation)
		setSupervisorStep(&evaluation, "formula", "current", fmt.Sprintf(
			"delete=true edit_id=%d handler=salonByPath handler_status=409 dependency_guard=blocked invoice_refs=%.0f loading_refs=%.0f invoice_no=%s loading_session=%s",
			targetID, invoiceRefs, loadingRefs, invoiceNo, loadingSession))
		return evaluation
	}

	setSupervisorStep(&evaluation, "formula", "done", fmt.Sprintf(
		"delete=true edit_id=%d dependency_guard=passed invoice_refs=0 loading_refs=0 f_khor=clear loading_reservations=clear formula_check=not_applicable_for_delete handler=salonByPath handler_status=200", targetID))

	rollWarpUsage := roundKilogram(weight * tarPercent / 100)
	rollWeftUsage := roundKilogram(weight * podPercent / 100)
	machineKey, shomKey := strings.TrimSpace(machine), strings.TrimSpace(shom)
	beforeStock, afterStock, haveStock, stockErr := a.supervisorSalonDeleteStockPreview(tx, targetID, machineKey, chelleID, shomKey)
	if stockErr != nil && !errors.Is(stockErr, sql.ErrNoRows) {
		unknownSupervisorEvaluation(&evaluation, "خواندن اثر موجودی حذف طاقهٔ سالن انجام نشد؛ نتیجهٔ نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	haveStock = haveStock && stockErr == nil
	if haveStock {
		setSupervisorStep(&evaluation, "warp_stock", "done", fmt.Sprintf(
			"delete=true edit_id=%d stock_guard=none rebuild_consumption=handler handler=salonByPath handler_status=200 warp_usage_before=%.3f warp_usage_after=%.3f warp_balance_before=%.3f warp_balance_after=%.3f freed_warp=%.3f",
			targetID, beforeStock.warpUsed, afterStock.warpUsed, beforeStock.warpBalance, afterStock.warpBalance, afterStock.warpBalance-beforeStock.warpBalance))
		setSupervisorStep(&evaluation, "weft_stock", "done", fmt.Sprintf(
			"delete=true edit_id=%d stock_guard=none rebuild_consumption=handler handler=salonByPath handler_status=200 weft_balance_before=%.3f weft_balance_after=%.3f freed_weft=%.3f roll_weft_usage=%.3f",
			targetID, beforeStock.weftBalance(), afterStock.weftBalance(), afterStock.weftBalance()-beforeStock.weftBalance(), rollWeftUsage))
	} else {
		previewEvidence := fmt.Sprintf(
			"delete=true edit_id=%d stock_guard=none rebuild_consumption=handler handler=salonByPath handler_status=200 stock_preview=unavailable roll_warp_usage=%.3f roll_weft_usage=%.3f",
			targetID, rollWarpUsage, rollWeftUsage)
		setSupervisorStep(&evaluation, "warp_stock", "done", previewEvidence)
		setSupervisorStep(&evaluation, "weft_stock", "done", previewEvidence)
	}

	finishSupervisorEvaluation(&evaluation)
	setSupervisorStep(&evaluation, "ready", "current", fmt.Sprintf(
		"delete=true edit_id=%d final_delete=user_confirmed handler_final_check=salonByPath awaits_handler=true; coach_deleted=false", targetID))

	if haveStock {
		evaluation.Summary = fmt.Sprintf("پیش‌بررسی حذف طاقهٔ سالن شمارهٔ %d: طاقه در salon وجود دارد (ماشین %s، چله %s، شناسهٔ چله %d، وزن %.3f کیلوگرم). هیچ ردیفی در f_khor و loading_reservations به کد %s ارجاع نمی‌دهد، پس handler حذف سالن (salonByPath) حذف را می‌پذیرد. این handler گارد فرمول یا موجودی ندارد؛ پس از حذف ردیف، کد را در salon_code_history ثبت و snapshot مصرف (machine_consumption) را برای همین ماشین و چله بازسازی می‌کند. اثر خواندنی حذف: مصرف تار %.3f → %.3f (ماندهٔ تار %.3f → %.3f) و ماندهٔ پود %.3f → %.3f کیلوگرم. حذف نهایی فقط با تأیید خود کاربر و بررسی نهایی همان handler انجام می‌شود؛ جوجو فقط می‌خواند و چیزی حذف نمی‌کند.",
			targetID, machineKey, shomKey, chelleID, weight, code,
			beforeStock.warpUsed, afterStock.warpUsed, beforeStock.warpBalance, afterStock.warpBalance,
			beforeStock.weftBalance(), afterStock.weftBalance())
	} else {
		evaluation.Summary = fmt.Sprintf("پیش‌بررسی حذف طاقهٔ سالن شمارهٔ %d: طاقه در salon وجود دارد (ماشین %s، چله %s، شناسهٔ چله %d، وزن %.3f کیلوگرم). هیچ ردیفی در f_khor و loading_reservations به کد %s ارجاع نمی‌دهد، پس handler حذف سالن (salonByPath) حذف را می‌پذیرد. این handler گارد فرمول یا موجودی ندارد؛ پس از حذف ردیف، کد را در salon_code_history ثبت و snapshot مصرف (machine_consumption) را برای همین ماشین و چله بازسازی می‌کند. حذف این ردیف طبق درصدهای ثبت‌شده حدود %.3f کیلوگرم از مصرف تار و %.3f کیلوگرم از مصرف پود را آزاد می‌کند (پیش‌نمایش خواندنی مانده برای این ردیف در دسترس نبود). حذف نهایی فقط با تأیید خود کاربر و بررسی نهایی همان handler انجام می‌شود؛ جوجو فقط می‌خواند و چیزی حذف نمی‌کند.",
			targetID, machineKey, shomKey, chelleID, weight, code, rollWarpUsage, rollWeftUsage)
	}
	return evaluation
}

// supervisorSalonDeleteStockPreview reads the material balance before the
// removal and the derived balance after it, without writing. It mirrors the
// two values rebuildConsumptionTx() would leave behind for the stored
// machine/chelle. rebuildConsumptionTx() returns early when either key is
// empty, so there is no snapshot (and no preview) in that case.
func (a *app) supervisorSalonDeleteStockPreview(tx *sql.Tx, deleteID int64, machine string, chelleID int64, shom string) (before, after salonMaterialStock, available bool, err error) {
	if machine == "" || shom == "" {
		return before, after, false, nil
	}
	before, err = a.readSalonMaterialStock(tx, machine, chelleID, shom)
	if err != nil {
		return before, after, false, err
	}
	after, err = a.readSupervisorDeletedSalonMaterialStock(tx, before, deleteID, machine, chelleID, shom)
	if err != nil {
		return before, after, false, err
	}
	return before, after, true, nil
}

// readSupervisorDeletedSalonMaterialStock recomputes readSalonMaterialStock's
// aggregates against a read-only remaining_salon CTE that hides the deleted
// row. It reuses the handler's own usage/waste expressions so the preview is
// the same arithmetic the handler's post-delete rebuild produces, just
// without the DELETE or the machine_consumption INSERT.
func (a *app) readSupervisorDeletedSalonMaterialStock(tx *sql.Tx, before salonMaterialStock, deleteID int64, machine string, chelleID int64, shom string) (salonMaterialStock, error) {
	after := before
	const cte = `WITH remaining_salon AS (SELECT * FROM salon WHERE id_salon<>?)`

	rollMachine, rollMachineArgs := machineWhere("machin_salon", machine)
	warpArgs := []any{deleteID, chelleID}
	warpArgs = append(warpArgs, rollMachineArgs...)
	warpArgs = append(warpArgs, shom)
	var warpUsed float64
	if err := txQueryRow(a.dialect, tx, cte+` SELECT COALESCE(SUM(`+salonWarpRollUsage+`),0)
		FROM remaining_salon WHERE chelle_id_salon=? OR (COALESCE(chelle_id_salon,0)=0 AND `+rollMachine+` AND TRIM(shom_chelle_salon)=?)`, warpArgs...).
		Scan(&warpUsed); err != nil {
		return before, err
	}
	after.warpUsed = warpUsed

	balancesQuery, balancesArgs := salonWeftBalances(machine, chelleID, shom)
	balancesQuery = strings.ReplaceAll(balancesQuery, "FROM salon ", "FROM remaining_salon ")
	balancesArgs = append([]any{deleteID}, balancesArgs...)
	if err := txQueryRow(a.dialect, tx,
		cte+`, `+strings.TrimPrefix(balancesQuery, "WITH ")+`SELECT
		COALESCE(SUM(CASE WHEN balance>0 AND hambaft<>'' THEN balance ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN balance<0 THEN -balance ELSE 0 END),0) FROM balances`, balancesArgs...).
		Scan(&after.weftPositive, &after.weftShortage); err != nil {
		return before, err
	}

	whereRoll, rollArgs := salonWeftRollScope(machine, chelleID, shom)
	wovenArgs := append([]any{deleteID}, rollArgs...)
	var wovenWarp, wovenWeft float64
	if err := txQueryRow(a.dialect, tx,
		cte+` SELECT COALESCE(SUM(`+salonWarpRollUsage+`),0),
		COALESCE(SUM(`+salonWeftRollUsage+`),0) FROM remaining_salon WHERE `+whereRoll, wovenArgs...).
		Scan(&wovenWarp, &wovenWeft); err != nil {
		return before, err
	}

	// readSalonMaterialStock() computed before.warpBalance from the initial
	// chelle weight. Recover that initial value from the before state instead
	// of re-reading it, then apply exactly the same mix-charge formula.
	initial := before.warpBalance + before.warpUsed + before.warpWaste + (before.mixedWaste - before.mixedWeftCharge)
	after.mixedWeftCharge = before.mixedWaste / 2
	if total := wovenWarp + wovenWeft; total > 0 {
		after.mixedWeftCharge = before.mixedWaste * wovenWeft / total
	}
	after.warpBalance = initial - after.warpUsed - before.warpWaste - (before.mixedWaste - after.mixedWeftCharge)
	return after, nil
}
