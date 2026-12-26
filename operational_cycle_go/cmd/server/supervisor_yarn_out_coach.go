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
	Delete          bool    `json:"delete"`
}

// evaluateSupervisorYarnOut explains the checks nakhKhor runs before it
// accepts a yarn-out row: required fields, destination warper|other, valid
// owner/yarn/warper lookups, and enough warehouse balance for the exact
// (owner_mosh, hambaft, nakh_name) dimension. Every query runs inside a
// read-only transaction and only issues SELECTs. The writable nakhKhor handler
// stays the sole authority for the final save.
//
// Editing (id or editing_id > 0) uses the same field rules and first checks
// that the nakh_khor row nakhKhor() would UPDATE still exists. The handler
// switches to its UPDATE branch on id > 0 and answers 404 when no row matches;
// editing_id is the draft-only marker the form bridge may send, so it is only
// a fallback when id is absent. A missing row is GUIDE E-002 (NOT_FOUND).
//
// The handler's edit-time balance guard is mirrored exactly: it reads
// warehouseYarnBalance(new owner, new hambaft, new yarn, id, 0), whose outbound
// query excludes the edited row by id. For a same-key edit that exclusion puts
// the row's old weight back (the reversal); for a key change the new bucket is
// measured without the old row and the old bucket only gains stock because an
// outbound is removed. A new weight above that available amount + 0.001 is
// GUIDE A-002 (WAREHOUSE_SHORTAGE). Every read error becomes G-002 UNKNOWN.
// Only SELECTs run; nothing is written.
//
// On this create/update path A-004 and A-005 are advisory catalog context for
// yarn-out in the graph and are not emitted directly here; the delete preflight
// separately mirrors the handler's 409 chelle guard as A-004.
//
// When Delete is true the evaluator runs the read-only delete preflight in
// evaluateSupervisorYarnOutDelete instead: only the target id (id, or
// editing_id as the form-bridge fallback) matters, and the create/update field
// checks do not apply.
func (a *app) evaluateSupervisorYarnOut(graph *supervisorgraph.Graph, draft supervisorYarnOutDraft) supervisorEvaluation {
	if draft.Delete {
		return a.evaluateSupervisorYarnOutDelete(graph, draft)
	}
	// nakhKhor() switches to its UPDATE branch on id > 0 and reads only `id`
	// from the POST body; editing_id is the draft-only marker the form bridge
	// sends. Prefer id (the handler's choice) and fall back to editing_id so
	// both draft shapes an evaluate caller can send resolve the same target.
	editID := draft.ID
	if editID <= 0 {
		editID = draft.EditingID
	}
	operation := "yarn_out.create"
	if editID > 0 {
		operation = "yarn_out.update"
	}
	evaluation, _ := newSupervisorCoachEvaluation(graph, "yarn-out", operation)

	var tx *sql.Tx
	var oldWeight float64
	var oldHambaft, oldOwner, oldMosh, oldNakh, oldDestination string
	if editID > 0 {
		var err error
		tx, err = a.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
		if err != nil {
			addSupervisorUnknown(&evaluation, "آماده‌سازی خواندن رکورد خروج نخ در حال ویرایش انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		defer tx.Rollback()

		// The handler's UPDATE ... WHERE id_nakh_khor=? affects no row for a
		// missing id and answers 404. This SELECT checks the same condition and
		// reads the old values (owner is the handler's effective owner) without
		// changing the row.
		err = txQueryRow(a.dialect, tx,
			`SELECT ABS(COALESCE(w_vor_nakh_khor,0)),
			        COALESCE(hambaft_nakh_khor,''),
			        COALESCE(NULLIF(owner_mosh_nakh_khor,''),moshname_nakh_khor),
			        COALESCE(moshname_nakh_khor,''),
			        COALESCE(nakh_name_nakh_khor,''),
			        COALESCE(destination_type_nakh_khor,'warper')
			   FROM nakh_khor WHERE id_nakh_khor=?`, editID).
			Scan(&oldWeight, &oldHambaft, &oldOwner, &oldMosh, &oldNakh, &oldDestination)
		switch {
		case err == nil:
		case errors.Is(err, sql.ErrNoRows):
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-002", Decision: "GUIDE", ReasonCode: "NOT_FOUND",
				Message:    fmt.Sprintf("رکورد خروج نخ در حال ویرایش با شناسهٔ %d پیدا نشد؛ احتمالاً قبلاً حذف شده است. صفحه را تازه‌سازی کن و رکورد موجود را دوباره برای ویرایش انتخاب کن.", editID),
				Numbers:    map[string]float64{"edit_id": float64(editID)},
				NextAction: &supervisorNext{Tab: "yarn-out", Label: "تازه‌سازی فهرست خروج نخ", Field: "id"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		default:
			addSupervisorUnknown(&evaluation, "خواندن رکورد خروج نخ در حال ویرایش انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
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
	draftEvidence := fmt.Sprintf("fields=complete destination=%s weight=%.3f", destination, draft.Weight)
	if editID > 0 {
		draftEvidence = fmt.Sprintf("edit_id=%d exists=true old_weight=%.3f old_hambaft=%s old_owner=%s old_mosh=%s old_nakh=%s old_destination=%s ",
			editID, oldWeight, oldHambaft, oldOwner, oldMosh, oldNakh, oldDestination) + draftEvidence
	}
	setSupervisorStep(&evaluation, "draft_fields", "done", draftEvidence)

	if tx == nil {
		var err error
		tx, err = a.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
		if err != nil {
			addSupervisorUnknown(&evaluation, "آماده‌سازی خواندن اطلاعات پایه و موجودی انبار خروج نخ انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		defer tx.Rollback()
	}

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
	// Whether the stored row already sits in the new balance bucket. This is
	// literal equality, like the handler's outbound query; it only explains
	// the evidence below and never changes the handler-equivalent guard.
	sameKey := editID > 0 && oldOwner == owner && oldHambaft == hambaft && oldNakh == nakh
	ownerYarnEvidence := fmt.Sprintf("owner=%s yarn=%s destination=%s", owner, nakh, destination)
	if editID > 0 {
		ownerYarnEvidence += fmt.Sprintf(" same_key=%t", sameKey)
	}
	setSupervisorStep(&evaluation, "owner_yarn", "done", ownerYarnEvidence)

	// Same warehouse balance as warehouseYarnBalance, but read through the
	// read-only transaction so a query error is reported as UNKNOWN instead of
	// being silently treated as a zero balance. For an edit the new bucket is
	// measured with the edited row excluded from outbound, exactly like
	// nakhKhor()'s warehouseYarnBalance(..., p.ID, 0); for a create editID is
	// zero and every existing movement counts.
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
		owner, hambaft, nakh, editID).Scan(&outbound); err != nil {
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
		numbers := map[string]float64{
			"required": draft.Weight, "requested": draft.Weight,
			"available": available, "deficit": deficit,
			"inbound": inbound, "outbound": outbound, "salon_net": salonNet,
		}
		if editID > 0 {
			numbers["edit_id"] = float64(editID)
			numbers["old_weight"] = oldWeight
		}
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "A-002", Decision: "GUIDE", ReasonCode: "WAREHOUSE_SHORTAGE",
			Message: fmt.Sprintf("موجودی انبار این نخ کافی نیست؛ موجودی قابل خروج %s کیلوگرم، نیاز %s کیلوگرم و کسری %s کیلوگرم است.",
				supervisorFormatKg(available), supervisorFormatKg(draft.Weight), supervisorFormatKg(deficit)),
			Numbers:    numbers,
			NextAction: &supervisorNext{Tab: "yarn-out", Label: "بازبینی موجودی انبار و وزن خروج", Field: "weight"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	stockEvidence := fmt.Sprintf("inbound=%.3f outbound=%.3f salon_net=%.3f available=%.3f required=%.3f",
		inbound, outbound, salonNet, available, draft.Weight)
	if editID > 0 {
		stockEvidence = fmt.Sprintf("edit_id=%d same_key=%t old_weight=%.3f ", editID, sameKey, oldWeight) + stockEvidence
	}
	setSupervisorStep(&evaluation, "stock", "done", stockEvidence)
	finishSupervisorEvaluation(&evaluation)
	return evaluation
}

// evaluateSupervisorYarnOutDelete is the read-only delete preflight for the
// yarn-out form (W-A02). nakhKhorByID() first reads the target row's weight and
// effective (warper, owner, hambaft, yarn) key, then mirrors
// warperYarnAmounts(warper, owner, hambaft, yarn, 0):
//
//	sent     = SUM(ABS(w_vor_nakh_khor)) for that key, only rows whose
//	           destination_type is "warper" (the SQL COALESCE default),
//	           INCLUDING the row being deleted;
//	returned = SUM(w_chelle) for the same warper/owner/hambaft/yarn.
//
// When sent-weight < returned-0.001 the handler answers 409 («این خروج نخ در
// چله‌های ثبت‌شده مصرف شده است و قابل حذف نیست»); otherwise it runs the
// unconditional DELETE. This evaluator applies the same comparison through
// SELECTs only and reports a blocked delete as GUIDE A-004
// (CONSUMED_BY_CHELLE) with the numbers involved. A valid delete is ALLOW and
// its summary explains the stock effect: removing the outbound row lowers
// warehouse outbound by its weight, so the available warehouse balance of the
// same (owner, hambaft, yarn) bucket grows by that weight.
//
// The handler ignores a missing row (its DELETE affects zero rows) and ignores
// read errors in its guard; the coach still reports a missing target as GUIDE
// E-002 (NOT_FOUND) and any read error as UNKNOWN G-002 so a delete is never
// presented as a safe candidate without facts.
//
// Only SELECTs run inside a read-only transaction: this never calls
// nakhKhorByID() or any INSERT/UPDATE/DELETE, and the final delete remains the
// user's confirmed action checked again by the handler.
func (a *app) evaluateSupervisorYarnOutDelete(graph *supervisorgraph.Graph, draft supervisorYarnOutDraft) supervisorEvaluation {
	// nakhKhorByID() takes the target only from the URL id; draft.ID is its
	// direct counterpart and editing_id is the form-bridge fallback. Prefer id,
	// like the update branch, and fall back to editing_id only when absent.
	targetID := draft.ID
	if targetID <= 0 {
		targetID = draft.EditingID
	}
	evaluation, _ := newSupervisorCoachEvaluation(graph, "yarn-out", "yarn_out.delete")
	if targetID <= 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "NOT_FOUND",
			Message:    "شناسهٔ رکورد خروج نخ برای حذف مشخص نیست؛ رکورد موجود را از فهرست خروج نخ انتخاب کن و دوباره تلاش کن.",
			NextAction: &supervisorNext{Tab: "yarn-out", Label: "انتخاب رکورد خروج نخ برای حذف", Field: "id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	tx, err := a.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		addSupervisorUnknown(&evaluation, "آماده‌سازی خواندن رکورد خروج نخ در حال حذف انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	defer tx.Rollback()

	// Same target row and key fields nakhKhorByID() reads before its guard: the
	// stored weight (negative outbound quantity, so ABS), the warper name from
	// moshname, the effective owner, hambaft and yarn. The destination type is
	// read only for evidence: the handler's sent sum counts "warper" rows only,
	// while its weight subtraction always uses this row's weight.
	var weight float64
	var warper, owner, hambaft, nakh, destination string
	err = txQueryRow(a.dialect, tx,
		`SELECT ABS(COALESCE(w_vor_nakh_khor,0)),
		        COALESCE(moshname_nakh_khor,''),
		        COALESCE(NULLIF(owner_mosh_nakh_khor,''),moshname_nakh_khor),
		        COALESCE(hambaft_nakh_khor,''),
		        COALESCE(nakh_name_nakh_khor,''),
		        COALESCE(destination_type_nakh_khor,'warper')
		   FROM nakh_khor WHERE id_nakh_khor=?`, targetID).
		Scan(&weight, &warper, &owner, &hambaft, &nakh, &destination)
	switch {
	case err == nil:
	case errors.Is(err, sql.ErrNoRows):
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "NOT_FOUND",
			Message:    fmt.Sprintf("رکورد خروج نخ در حال حذف با شناسهٔ %d پیدا نشد؛ احتمالاً قبلاً حذف شده است. صفحه را تازه‌سازی کن و رکورد موجود را دوباره برای حذف انتخاب کن.", targetID),
			Numbers:    map[string]float64{"edit_id": float64(targetID)},
			NextAction: &supervisorNext{Tab: "yarn-out", Label: "تازه‌سازی فهرست خروج نخ", Field: "id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	default:
		addSupervisorUnknown(&evaluation, "خواندن رکورد خروج نخ در حال حذف انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	setSupervisorStep(&evaluation, "draft_fields", "done",
		fmt.Sprintf("delete=true id=%d exists=true handler=nakhKhorByID old_weight=%.3f old_hambaft=%s old_owner=%s old_warper=%s old_nakh=%s old_destination=%s",
			targetID, weight, hambaft, owner, warper, nakh, destination))
	setSupervisorStep(&evaluation, "owner_yarn", "done",
		fmt.Sprintf("delete=true owner=%s yarn=%s hambaft=%s warper=%s destination=%s",
			owner, nakh, hambaft, warper, destination))

	// Read-only mirror of the two queries in warperYarnAmounts(..., 0). sent
	// includes the row being deleted (the handler subtracts its weight in the
	// comparison below) and counts only destination-type "warper" rows;
	// returned sums every chelle for the same four keys.
	var sent, returned float64
	if err := txQueryRow(a.dialect, tx,
		`SELECT COALESCE(SUM(ABS(w_vor_nakh_khor)),0) FROM nakh_khor
			WHERE moshname_nakh_khor=? AND hambaft_nakh_khor=? AND nakh_name_nakh_khor=?
			AND COALESCE(destination_type_nakh_khor,'warper')='warper'
			AND COALESCE(NULLIF(owner_mosh_nakh_khor,''),moshname_nakh_khor)=?`,
		warper, hambaft, nakh, owner).Scan(&sent); err != nil {
		addSupervisorUnknown(&evaluation, "خواندن خروج‌های ثبت‌شدهٔ این چله‌پیچ برای بررسی حذف انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if err := txQueryRow(a.dialect, tx,
		`SELECT COALESCE(SUM(w_chelle),0) FROM chelle
			WHERE pich_chelle=? AND mosh_chelle=? AND hambaft_chelle=? AND nakh_chelle=? AND id_chelle<>?`,
		warper, owner, hambaft, nakh, int64(0)).Scan(&returned); err != nil {
		addSupervisorUnknown(&evaluation, "خواندن چله‌های برگشتی ثبت‌شده برای بررسی حذف خروج نخ انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	// The exact guard nakhKhorByID() runs before its DELETE: subtract this
	// row's weight from the warper's sent amount and refuse the delete when the
	// remainder is below the registered chelle returns (0.001 tolerance).
	remaining := sent - weight
	if remaining < returned-0.001 {
		shortfall := returned - remaining
		setSupervisorStep(&evaluation, "stock", "remaining",
			fmt.Sprintf("delete=true id=%d weight=%.3f sent=%.3f returned=%.3f remaining_sent=%.3f shortfall=%.3f blocked=true handler=nakhKhorByID",
				targetID, weight, sent, returned, remaining, shortfall))
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "A-004", Decision: "GUIDE", ReasonCode: "CONSUMED_BY_CHELLE",
			Message: fmt.Sprintf("این خروج نخ در چله‌های ثبت‌شده مصرف شده است و قابل حذف نیست: جمع خروج ثبت‌شدهٔ این چله‌پیچ برای همین مالک، هم‌بافت و نوع نخ %.3f کیلوگرم است؛ پس از کنار گذاشتن وزن %.3f کیلوگرم همین ردیف فقط %.3f کیلوگرم می‌ماند، در حالی که جمع چله‌های برگشتی ثبت‌شده %.3f کیلوگرم است (کسری %.3f کیلوگرم). ابتدا چله‌های مرتبط را اصلاح یا حذف کن یا رکورد دیگری را برای حذف انتخاب کن.",
				sent, weight, remaining, returned, shortfall),
			Numbers: map[string]float64{
				"id": float64(targetID), "edit_id": float64(targetID), "delete_id": float64(targetID),
				"weight": weight, "old_weight": weight, "sent": sent, "returned": returned,
				"remaining_sent": remaining, "shortfall": shortfall, "deficit": shortfall,
			},
			NextAction: &supervisorNext{Tab: "yarn-out", Label: "بازبینی چله‌های ثبت‌شدهٔ همین خروج نخ", Field: "id"},
		})
		finishSupervisorEvaluation(&evaluation)
		evaluation.Summary = fmt.Sprintf("پیش‌بررسی حذف خروج نخ شمارهٔ %d: رکورد در nakh_khor وجود دارد، اما handler خروج نخ (nakhKhorByID) این حذف را با 409 رد می‌کند. جمع خروج ثبت‌شدهٔ این چله‌پیچ برای همین مالک، هم‌بافت و نوع نخ %.3f کیلوگرم است، وزن همین ردیف %.3f کیلوگرم است و جمع چله‌های برگشتی ثبت‌شده %.3f کیلوگرم است؛ پس از کنار گذاشتن این ردیف فقط %.3f کیلوگرم خروج می‌ماند که %.3f کیلوگرم از برگشتی‌ها کمتر است، یعنی این خروج نخ در چله‌های ثبت‌شده مصرف شده است. ابتدا چله‌های مرتبط را اصلاح یا حذف کن؛ جوجو فقط می‌خواند و چیزی را تغییر نمی‌دهد.", targetID, sent, weight, returned, remaining, shortfall)
		return evaluation
	}

	setSupervisorStep(&evaluation, "stock", "done",
		fmt.Sprintf("delete=true id=%d weight=%.3f sent=%.3f returned=%.3f remaining_sent=%.3f handler_guard=returned-remaining<=0.001 allows_delete=true warehouse_outbound_released=%.3f",
			targetID, weight, sent, returned, remaining, weight))
	finishSupervisorEvaluation(&evaluation)
	setSupervisorStep(&evaluation, "ready", "current",
		fmt.Sprintf("delete=true id=%d final_delete=user_confirmed handler_final_check=nakhKhorByID awaits_handler=true; coach_deleted=false", targetID))
	evaluation.Summary = fmt.Sprintf("پیش‌بررسی حذف خروج نخ شمارهٔ %d: رکورد در nakh_khor وجود دارد؛ وزن ثبت‌شدهٔ آن %.3f کیلوگرم، مالک %s، هم‌بافت %s، چله‌پیچ %s و نوع نخ %s است. handler خروج نخ (nakhKhorByID) پیش از حذف گارد چله را اجرا می‌کند: جمع خروج ثبت‌شدهٔ همین چله‌پیچ (فقط مقصد چله‌پیچ) %.3f کیلوگرم است و پس از کنار گذاشتن وزن همین ردیف %.3f کیلوگرم می‌ماند که از جمع چله‌های برگشتی ثبت‌شده (%.3f کیلوگرم) کمتر نیست، پس handler حذف را می‌پذیرد. حذف این ردیف %.3f کیلوگرم از خروج انبار کم می‌کند و موجودی قابل خروج انبار این نخ به همین اندازه بیشتر می‌شود. حذف نهایی فقط با تأیید خود کاربر و بررسی نهایی همان handler انجام می‌شود؛ جوجو فقط می‌خواند و چیزی حذف نمی‌کند.",
		targetID, weight, owner, hambaft, warper, nakh, sent, remaining, returned, weight)
	return evaluation
}
