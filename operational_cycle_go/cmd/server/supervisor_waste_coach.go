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

// supervisorWasteDraft mirrors the production-waste form. Evaluation is a
// read-only computation: no document, stock row or reservation is written
// here. The regular productionWaste handler remains the sole writer.
type supervisorWasteDraft struct {
	ID               int64   `json:"id"`
	EditingID        int64   `json:"editing_id"`
	Delete           bool    `json:"delete"`
	Machine          string  `json:"machine"`
	ChelleID         int64   `json:"chelle_id"`
	ShomChelle       string  `json:"shom_chelle"`
	WasteType        string  `json:"waste_type"`
	Weight           float64 `json:"weight"`
	Reason           string  `json:"reason"`
	Description      string  `json:"description"`
	CorrectiveAction string  `json:"corrective_action"`
}

func supervisorWasteTypeAllowed(value string) bool {
	switch value {
	case "tar", "pod", "fabric", "selvage", "other":
		return true
	}
	return false
}

// evaluateSupervisorWaste explains the checks productionWaste runs for a new
// or edited waste row: required fields, a chelle with a history on the chosen
// machine, enough warp/weft balance for the waste type, and no conflict with
// offline weft reservations. It never inserts or updates production_waste and
// never calls rebuildConsumptionTx.
//
// Delete=true selects the read-only pre-delete preflight in
// evaluateSupervisorWasteDelete, which mirrors productionWasteByID's DELETE
// branch: only the target id matters, the stored row must exist, and the
// deleted row's stock and machine_consumption rebuild effects are previewed
// without changing either table.
//
// Editing (id or editing_id > 0) uses the same field rules and first checks
// that the row productionWaste() would UPDATE still exists. The handler
// switches to its UPDATE branch only on id > 0 and reads only `id` from the
// POST body; editing_id is the draft-only marker the form bridge may send, so
// id is the target and editing_id is only a fallback when id is absent. A
// missing row is GUIDE E-002 (NOT_FOUND) and every read error becomes G-002
// UNKNOWN.
//
// The handler's stock guard is mirrored read-only. productionWaste() reads
// `before` for the chosen machine/chelle, updates the row and then reads
// `after` for that same machine/chelle. readSalonMaterialStock() sums the old
// row into `before` only when it was already in that scope, so the simulated
// `after` reverses the old row's effect only in that case and then applies the
// new weight/type. The two write queries in readSalonMaterialStock() use
// different scopes: tar waste is matched by chelle id alone, or by legacy
// machine+shom; pod and mixed waste additionally always require the machine.
// The same check is applied here with the same SQL predicates. Offline weft
// reservations are checked on the target machine/chelle's `after` balance,
// exactly like the handler; the old scope is not lock-checked by the handler
// either (moving or shrinking an old row only gives that scope stock back).
// Only SELECTs run, inside a read-only transaction.
func (a *app) evaluateSupervisorWaste(graph *supervisorgraph.Graph, draft supervisorWasteDraft) supervisorEvaluation {
	if draft.Delete {
		return a.evaluateSupervisorWasteDelete(graph, draft)
	}
	editID := draft.ID
	if editID <= 0 {
		editID = draft.EditingID
	}
	operation := "production_waste.create"
	if editID > 0 {
		operation = "production_waste.update"
	}
	evaluation, _ := newSupervisorCoachEvaluation(graph, "waste", operation)

	// The handler's UPDATE ... WHERE id_waste=? affects no row for a missing
	// id and answers 404. Read the old values its stock guard depends on while
	// checking the same condition; nothing is changed here.
	var oldType, oldMachine, oldShom string
	var oldWeight float64
	var oldChelleID int64
	if editID > 0 {
		err := a.queryRow(`SELECT COALESCE(waste_type,''),COALESCE(weight,0),COALESCE(machine,''),COALESCE(shom_chelle,''),COALESCE(chelle_id_waste,0) FROM production_waste WHERE id_waste=?`, editID).
			Scan(&oldType, &oldWeight, &oldMachine, &oldShom, &oldChelleID)
		switch {
		case err == nil:
		case errors.Is(err, sql.ErrNoRows):
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-002", Decision: "GUIDE", ReasonCode: "NOT_FOUND",
				Message:    fmt.Sprintf("رکورد ضایعات در حال ویرایش با شناسهٔ %d پیدا نشد؛ احتمالاً قبلاً حذف شده است. صفحه را تازه‌سازی کن و رکورد موجود را دوباره برای ویرایش انتخاب کن.", editID),
				Numbers:    map[string]float64{"edit_id": float64(editID)},
				NextAction: &supervisorNext{Tab: "consumption", Label: "تازه‌سازی فهرست ضایعات", Field: "id"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		default:
			addSupervisorUnknown(&evaluation, "خواندن رکورد ضایعات در حال ویرایش انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
	}

	shom := strings.TrimSpace(draft.ShomChelle)
	wasteType := strings.TrimSpace(draft.WasteType)
	reason := strings.TrimSpace(draft.Reason)

	machine, machineErr := canonicalMachineNumber(draft.Machine)
	machineMissing := strings.TrimSpace(draft.Machine) == ""
	chelleMissing := draft.ChelleID <= 0 && shom == ""

	// E-002 covers the required machine/chelle selections; E-011 covers the
	// waste-specific fields (type, weight, reason) that productionWaste
	// validates with the same 400 "ماشین، چله، نوع، وزن و علت ضایعات الزامی است".
	missingBase := make([]string, 0, 2)
	if machineMissing {
		missingBase = append(missingBase, "شماره ماشین")
	}
	if chelleMissing {
		missingBase = append(missingBase, "چله")
	}
	if len(missingBase) > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "DRAFT_INCOMPLETE",
			Message:    "برای بررسی ضایعات این موارد را کامل کن: " + supervisorMissingList(missingBase) + ".",
			NextAction: &supervisorNext{Tab: "consumption", Label: "تکمیل فرم ضایعات", Field: "form"},
		})
	}
	if !machineMissing && machineErr != nil {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_MACHINE",
			Message:    "شماره ماشین معتبر نیست؛ آن را مانند شماره ماشین‌های همین سالن وارد کن.",
			NextAction: &supervisorNext{Tab: "consumption", Label: "اصلاح شماره ماشین", Field: "machine"},
		})
	}

	wasteMissing := make([]string, 0, 3)
	wasteInvalid := make([]string, 0, 3)
	wasteField := ""
	invalidType, invalidWeight := false, false
	if wasteType == "" {
		wasteMissing = append(wasteMissing, "نوع ضایعات")
		wasteField = "waste_type"
	} else if !supervisorWasteTypeAllowed(wasteType) {
		wasteInvalid = append(wasteInvalid, "نوع ضایعات (تار، پود، پارچه، کناره یا سایر)")
		invalidType = true
		wasteField = "waste_type"
	}
	if !finiteSalonNumber(draft.Weight) {
		wasteInvalid = append(wasteInvalid, "وزن ضایعات (باید عددی معتبر باشد)")
		invalidWeight = true
		if wasteField == "" {
			wasteField = "weight"
		}
	} else if draft.Weight < 0 {
		wasteInvalid = append(wasteInvalid, "وزن ضایعات (باید بزرگ‌تر از صفر باشد)")
		invalidWeight = true
		if wasteField == "" {
			wasteField = "weight"
		}
	} else if draft.Weight == 0 {
		wasteMissing = append(wasteMissing, "وزن ضایعات")
		if wasteField == "" {
			wasteField = "weight"
		}
	}
	if reason == "" {
		wasteMissing = append(wasteMissing, "علت ضایعات")
		if wasteField == "" {
			wasteField = "reason"
		}
	}
	if len(wasteMissing) > 0 || len(wasteInvalid) > 0 {
		parts := make([]string, 0, 2)
		if len(wasteMissing) > 0 {
			parts = append(parts, "این موارد را کامل کن: "+supervisorMissingList(wasteMissing))
		}
		if len(wasteInvalid) > 0 {
			parts = append(parts, "این مقادیر معتبر نیستند: "+supervisorMissingList(wasteInvalid))
		}
		wasteCode := "DRAFT_INCOMPLETE"
		if invalidType {
			wasteCode = "INVALID_WASTE_TYPE"
		} else if invalidWeight {
			wasteCode = "INVALID_WEIGHT"
		}
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-011", Decision: "GUIDE", ReasonCode: wasteCode,
			Message:    "برای بررسی ضایعات " + strings.Join(parts, "؛ ") + ".",
			NextAction: &supervisorNext{Tab: "consumption", Label: "تکمیل نوع، وزن و علت ضایعات", Field: wasteField},
		})
	}
	if len(evaluation.Findings) > 0 {
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	resolvedID, resolvedShom, err := a.resolveWasteChelleForMachine(machine, draft.ChelleID, shom)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-011", Decision: "GUIDE", ReasonCode: "CHELLE_MACHINE_MISMATCH",
				Message:    fmt.Sprintf("چلهٔ انتخاب‌شده برای ماشین %s سابقهٔ معتبر ندارد؛ ابتدا چله/گرهٔ همین ماشین را بررسی کن.", machine),
				NextAction: &supervisorNext{Tab: "gere", Label: "بررسی چله و گرهٔ ماشین"},
			})
		} else {
			addSupervisorUnknown(&evaluation, "خواندن چلهٔ انتخاب‌شده برای این ماشین انجام نشد؛ نتیجه نامعلوم است.")
		}
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if shom != "" && !sameText(shom, resolvedShom) {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-011", Decision: "GUIDE", ReasonCode: "CHELLE_NUMBER_MISMATCH",
			Message:    "شمارهٔ چله با چلهٔ انتخاب‌شده تطابق ندارد؛ چله را دوباره از فهرست انتخاب کن.",
			NextAction: &supervisorNext{Tab: "consumption", Label: "انتخاب مجدد چله", Field: "chelle_id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	draftEvidence := "fields=complete"
	if editID > 0 {
		draftEvidence = fmt.Sprintf("edit_id=%d exists=true old_type=%s old_weight=%.3f old_machine=%s old_chelle_id=%d old_shom=%s %s",
			editID, oldType, oldWeight, oldMachine, oldChelleID, oldShom, draftEvidence)
	}
	setSupervisorStep(&evaluation, "draft_fields", "done", draftEvidence)
	setSupervisorStep(&evaluation, "machine_chelle", "done", fmt.Sprintf("machine=%s chelle=%d shom=%s", machine, resolvedID, resolvedShom))

	// Read-only snapshot. The write handler locks salon materials and re-reads
	// the stock after inserting or updating the waste; here the same "after"
	// balance is derived in memory from the read-only balance, so nothing is
	// written even temporarily.
	tx, err := a.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		addSupervisorUnknown(&evaluation, "آماده‌سازی خواندن ماندهٔ تار و پود انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	defer tx.Rollback()

	before, err := a.readSalonMaterialStock(tx, machine, resolvedID, resolvedShom)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-011", Decision: "GUIDE", ReasonCode: "CHELLE_MACHINE_MISMATCH",
				Message:    "چلهٔ انتخاب‌شده دیگر در دسترس نیست؛ آن را دوباره از فهرست انتخاب کن.",
				NextAction: &supervisorNext{Tab: "consumption", Label: "انتخاب مجدد چله", Field: "chelle_id"},
			})
		} else {
			addSupervisorUnknown(&evaluation, "خواندن ماندهٔ تار و پود این چله انجام نشد؛ نتیجه نامعلوم است.")
		}
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	oldCounted := false
	if editID > 0 {
		oldCounted, err = a.wasteRowCountedInSalonStock(tx, editID, oldType, machine, resolvedID, resolvedShom)
		if err != nil {
			addSupervisorUnknown(&evaluation, "خواندن جایگاه رکورد ضایعات در ماندهٔ این چله انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
	}
	wovenWarp, wovenWeft := 0.0, 0.0
	if (wasteType != "tar" && wasteType != "pod") ||
		(oldCounted && oldType != "tar" && oldType != "pod") {
		// readSalonMaterialStock splits non-warp/non-weft waste between warp
		// and weft by the woven weft share; read the same inputs it uses. An
		// edited old row of that family needs the same split to be reversed.
		wovenWarp, wovenWeft, err = a.readWasteWovenWeights(tx, machine, resolvedID, resolvedShom)
		if err != nil {
			addSupervisorUnknown(&evaluation, "خواندن مصرف ثبت‌شدهٔ تار و پود این چله انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
	}
	after := before
	if oldCounted {
		// Remove the old row's contribution before applying the edited one, so
		// mixed-waste charge and warp/weft balances match the row the handler
		// would read after its UPDATE.
		after = supervisorWasteStockAfter(after, oldType, -oldWeight, wovenWarp, wovenWeft)
	}
	after = supervisorWasteStockAfter(after, wasteType, draft.Weight, wovenWarp, wovenWeft)

	if before.rollConflict(after) != "" {
		warpShort := after.warpBalance < math.Min(0, before.warpBalance)-salonWeightToleranceKg
		weftShort := after.weftBalance() < math.Min(0, before.weftBalance())-salonWeightToleranceKg
		material, reasonCode := "تار", "WARP_STOCK_SHORTAGE"
		available := math.Max(before.warpBalance, 0)
		if weftShort && !warpShort {
			material, reasonCode = "پود", "WEFT_STOCK_SHORTAGE"
			available = math.Max(before.weftBalance(), 0)
		}
		warpCharge := before.warpBalance - after.warpBalance
		weftCharge := (after.weftWaste - before.weftWaste) + (after.mixedWeftCharge - before.mixedWeftCharge)
		required := warpCharge
		if material == "پود" {
			required = weftCharge
		}
		deficit := math.Max(0, required-available)
		shortageNumbers := map[string]float64{
			"weight": draft.Weight, "requested": draft.Weight, "required": required, "available": available, "deficit": deficit,
			"warp_balance": before.warpBalance, "weft_balance": before.weftBalance(),
			"warp_after": after.warpBalance, "weft_after": after.weftBalance(),
			"warp_charge": warpCharge, "weft_charge": weftCharge,
		}
		if editID > 0 {
			shortageNumbers["edit_id"] = float64(editID)
			shortageNumbers["old_weight"] = oldWeight
		}
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-011", Decision: "GUIDE", ReasonCode: reasonCode,
			Message: fmt.Sprintf("ضایعات %s کیلوگرمی از ماندهٔ %s این چله بیشتر است؛ سهم مصرف از %s برابر %s کیلوگرم، مانده قابل استفاده %s کیلوگرم و کسری %s کیلوگرم است. ابتدا گردش مواد و وزن چله را بررسی کن.",
				supervisorFormatKg(draft.Weight), material, material, supervisorFormatKg(required), supervisorFormatKg(available), supervisorFormatKg(deficit)),
			Numbers:    shortageNumbers,
			NextAction: &supervisorNext{Tab: "consumption", Label: "بازبینی ماندهٔ تار و پود و وزن ضایعات", Field: "weight"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	// Same offline reservation guard productionWaste runs after the insert or
	// update, on the target machine/chelle's simulated after balance.
	blocked, lockedTotal, err := a.checkOnlineWeftLocks(tx, machine, resolvedID, resolvedShom, after)
	if err != nil {
		addSupervisorUnknown(&evaluation, "خواندن رزروهای آفلاین پود انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if blocked {
		weftAfter := after.weftBalance()
		available := math.Max(0, weftAfter-lockedTotal)
		lockNumbers := map[string]float64{
			"weight": draft.Weight, "requested": draft.Weight,
			"locked": lockedTotal, "weft_balance": before.weftBalance(),
			"weft_after": weftAfter, "available": available,
		}
		if editID > 0 {
			lockNumbers["edit_id"] = float64(editID)
			lockNumbers["old_weight"] = oldWeight
		}
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "D-004", Decision: "GUIDE", ReasonCode: "OFFLINE_RESERVATION_CONFLICT",
			Message: fmt.Sprintf("ثبت این ضایعات از ماندهٔ پود رزروشده برای طاقه‌های آفلاین کم می‌کند؛ ماندهٔ پود پس از ثبت %s کیلوگرم، رزرو آفلاین %s کیلوگرم و ماندهٔ آزاد %s کیلوگرم است. ابتدا در «ورود نخ سالن» نخ پود بیشتری تخصیص بده یا منتظر تسویهٔ همان دستگاه بمان.",
				supervisorFormatKg(weftAfter), supervisorFormatKg(lockedTotal), supervisorFormatKg(available)),
			Numbers:    lockNumbers,
			NextAction: &supervisorNext{Tab: "nakh-salon", Label: "تخصیص نخ پود و بازبینی رزرو آفلاین"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	stockEvidence := fmt.Sprintf("warp_balance=%.3f weft_balance=%.3f locked=%.3f weight=%.3f",
		after.warpBalance, after.weftBalance(), lockedTotal, draft.Weight)
	if editID > 0 {
		stockEvidence = fmt.Sprintf("edit_id=%d old_type=%s old_weight=%.3f old_counted=%t warp_before=%.3f weft_before=%.3f %s",
			editID, oldType, oldWeight, oldCounted, before.warpBalance, before.weftBalance(), stockEvidence)
	}
	setSupervisorStep(&evaluation, "stock", "done", stockEvidence)
	finishSupervisorEvaluation(&evaluation)
	return evaluation
}

// evaluateSupervisorWasteDelete is the read-only pre-delete preflight for one
// production_waste row. productionWasteByID() takes the target id from the
// URL, reads the stored machine/shom_chelle while ignoring a missing row and
// any read error, deletes that row, then calls rebuildConsumptionTx(tx,
// machine, shom). The DELETE branch has no existence, form-field, stock,
// offline-reservation, usage or dependency guard. It also never locks salon
// materials and never checks stock again after the delete.
//
// Because the handler would silently answer success for a stale id, this
// evaluator verifies the target row first: a missing row is GUIDE E-002
// NOT_FOUND and a read error is UNKNOWN G-002. For an existing row it mirrors
// the handler's effects with SELECTs only:
//   - the row's stored machine and chelle number identify the scope whose
//     material balance changes by removing this waste's contribution;
//   - the stored chelle, or the same fallback chain rebuildConsumptionTx uses,
//     identifies the material being repaired for the consumption snapshot;
//   - the rebuilt machine_consumption values (tar_used, pod_used,
//     total_weight and remaining_weight) are computed from the post-delete
//     waste sum, without deleting or inserting a row.
//
// Deleting waste only gives stock back, so the absent stock and offline
// reservation guards are reported as information, never as a new conflict.
// The final row is still deleted only by productionWasteByID after the user
// confirms it; this evaluator never calls that handler.
func (a *app) evaluateSupervisorWasteDelete(graph *supervisorgraph.Graph, draft supervisorWasteDraft) supervisorEvaluation {
	targetID := draft.ID
	if targetID <= 0 {
		targetID = draft.EditingID
	}
	evaluation, _ := newSupervisorCoachEvaluation(graph, "waste", "production_waste.delete")
	if targetID <= 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "NOT_FOUND",
			Message:    "شناسهٔ ضایعات برای حذف مشخص نیست؛ رکورد موجود را از فهرست ضایعات انتخاب کن و دوباره تلاش کن.",
			NextAction: &supervisorNext{Tab: "consumption", Label: "انتخاب رکورد ضایعات برای حذف", Field: "id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	tx, err := a.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		addSupervisorUnknown(&evaluation, "آماده‌سازی خواندن رکورد ضایعات در حال حذف انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	defer tx.Rollback()

	var oldType, oldMachine, oldShom string
	var oldWeight float64
	var oldChelleID int64
	err = txQueryRow(a.dialect, tx, `SELECT COALESCE(waste_type,''),COALESCE(weight,0),COALESCE(machine,''),COALESCE(shom_chelle,''),COALESCE(chelle_id_waste,0) FROM production_waste WHERE id_waste=?`, targetID).
		Scan(&oldType, &oldWeight, &oldMachine, &oldShom, &oldChelleID)
	switch {
	case err == nil:
	case errors.Is(err, sql.ErrNoRows):
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "NOT_FOUND",
			Message: fmt.Sprintf("رکورد ضایعات در حال حذف با شناسهٔ %d پیدا نشد؛ احتمالاً قبلاً حذف شده است. صفحه را تازه‌سازی کن و رکورد موجود را دوباره برای حذف انتخاب کن.", targetID),
			Numbers: map[string]float64{
				"id": float64(targetID), "edit_id": float64(targetID), "delete_id": float64(targetID),
			},
			NextAction: &supervisorNext{Tab: "consumption", Label: "تازه‌سازی فهرست ضایعات", Field: "id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	default:
		addSupervisorUnknown(&evaluation, "خواندن رکورد ضایعات در حال حذف انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	// rebuildConsumptionTx trims both keys and returns immediately when either
	// is empty. productionWasteByID passes the two stored values unchanged.
	storedMachine := strings.TrimSpace(oldMachine)
	storedShom := strings.TrimSpace(oldShom)
	setSupervisorStep(&evaluation, "draft_fields", "done", fmt.Sprintf(
		"delete=true id=%d edit_id=%d delete_id=%d exists=true handler=productionWasteByID machine=%s shom_chelle=%s old_machine=%s old_shom=%s old_type=%s old_weight=%.3f waste_type=%s weight=%.3f old_chelle_id=%d chelle_id=%d",
		targetID, targetID, targetID, storedMachine, storedShom, storedMachine, storedShom,
		oldType, oldWeight, oldType, oldWeight, oldChelleID, oldChelleID))

	rebuildsConsumption := storedMachine != "" && storedShom != ""
	var consumption supervisorWasteDeleteConsumption
	if rebuildsConsumption {
		consumption, err = a.previewSupervisorWasteDeleteConsumption(tx, targetID, storedMachine, storedShom)
		if err != nil {
			addSupervisorUnknown(&evaluation, "خواندن snapshot مصرف برای بررسی حذف ضایعات انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		setSupervisorStep(&evaluation, "machine_chelle", "done", fmt.Sprintf(
			"delete=true id=%d edit_id=%d delete_id=%d handler=productionWasteByID machine=%s shom_chelle=%s chelle_id=%d rebuild_chelle_id=%d rebuild_consumption=handler handler_rebuilds_consumption=true handler_stock_guard=none handler_offline_guard=none handler_dependency_guard=none machine_consumption_rows=%d machine_consumption_rows_before=%d machine_consumption_rows_after=1 machine_consumption_remaining_before=%.3f machine_consumption_remaining_after=%.3f remaining_before=%.3f remaining_after=%.3f chelle_weight=%.3f pod_assigned=%.3f waste_after=%.3f tar_used=%.3f pod_used=%.3f total_weight=%.3f remaining_weight=%.3f",
			targetID, targetID, targetID, storedMachine, storedShom, consumption.chelleID, consumption.chelleID,
			consumption.rowsBefore, consumption.rowsBefore, consumption.remainingBefore, consumption.remainingWeight,
			consumption.remainingBefore, consumption.remainingWeight, consumption.chelleWeight, consumption.podAssigned,
			consumption.wasteWeight, consumption.tarUsed, consumption.podUsed, consumption.totalWeight, consumption.remainingWeight))
	} else {
		setSupervisorStep(&evaluation, "machine_chelle", "done", fmt.Sprintf(
			"delete=true id=%d edit_id=%d delete_id=%d handler=productionWasteByID machine=%s shom_chelle=%s rebuild_consumption=skipped_missing_machine_or_shom handler_rebuilds_consumption=false handler_stock_guard=none handler_offline_guard=none handler_dependency_guard=none machine_consumption_unchanged=true",
			targetID, targetID, targetID, storedMachine, storedShom))
	}

	stockChelleID := oldChelleID
	if stockChelleID <= 0 && rebuildsConsumption {
		stockChelleID = consumption.chelleID
	}
	stock, stockErr := a.previewSupervisorWasteDeleteStock(tx, targetID, oldType, oldWeight, stockChelleID, storedMachine, storedShom)
	if stockErr != nil {
		addSupervisorUnknown(&evaluation, "خواندن ماندهٔ تار و پود و رزرو آفلاین برای بررسی حذف ضایعات انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if stock.available {
		setSupervisorStep(&evaluation, "stock", "done", fmt.Sprintf(
			"delete=true id=%d edit_id=%d delete_id=%d old_type=%s old_weight=%.3f old_counted=%t warp_before=%.3f weft_before=%.3f warp_after=%.3f weft_after=%.3f warp_balance=%.3f weft_balance=%.3f warp_freed=%.3f weft_freed=%.3f locked=%.3f offline_locked=%.3f available=%.3f weight=%.3f offline_blocked_after=%t stock_guard=none offline_guard=none reservation_guard=none handler=productionWasteByID handler_status=200",
			targetID, targetID, targetID, oldType, oldWeight, stock.oldCounted,
			stock.before.warpBalance, stock.before.weftBalance(), stock.after.warpBalance, stock.after.weftBalance(),
			stock.after.warpBalance, stock.after.weftBalance(),
			stock.after.warpBalance-stock.before.warpBalance, stock.after.weftBalance()-stock.before.weftBalance(),
			stock.lockedTotal, stock.lockedTotal, math.Max(0, stock.after.weftBalance()-stock.lockedTotal),
			oldWeight, stock.offlineBlocked))
	} else {
		setSupervisorStep(&evaluation, "stock", "done", fmt.Sprintf(
			"delete=true id=%d edit_id=%d delete_id=%d old_type=%s old_weight=%.3f stock_preview=unavailable stock_guard=none offline_guard=none reservation_guard=none handler=productionWasteByID handler_status=200",
			targetID, targetID, targetID, oldType, oldWeight))
	}

	finishSupervisorEvaluation(&evaluation)
	setSupervisorStep(&evaluation, "ready", "current", fmt.Sprintf(
		"delete=true id=%d edit_id=%d delete_id=%d final_delete=user_confirmed handler_final_check=productionWasteByID awaits_handler=true; coach_deleted=false",
		targetID, targetID, targetID))

	summary := fmt.Sprintf(
		"پیش‌بررسی حذف ضایعات شمارهٔ %d: رکورد در production_waste وجود دارد (ماشین %s، چله %s، شناسهٔ چله %d، نوع %s، وزن %.3f کیلوگرم). handler حذف ضایعات (productionWasteByID) فقط همین ردیف production_waste را حذف می‌کند؛ این مسیر گارد موجودی، رزرو پود آفلاین یا وابستگی ندارد و حذف ضایعات مانده‌ها را آزاد می‌کند، پس handler آن را می‌پذیرد. ",
		targetID, storedMachine, storedShom, oldChelleID, oldType, oldWeight)
	if rebuildsConsumption {
		summary += fmt.Sprintf(
			"handler پس از حذف، snapshot مصرف machine_consumption را با rebuildConsumptionTx برای ماشین %s و چلهٔ %s بازسازی می‌کند: از %d ردیف فعلی، tar_used=%.3f، pod_used=%.3f، total_weight=%.3f و remaining_weight=%.3f کیلوگرم (جمع ضایعات باقی‌مانده %.3f کیلوگرم). ",
			storedMachine, storedShom, consumption.rowsBefore, consumption.tarUsed, consumption.podUsed,
			consumption.totalWeight, consumption.remainingWeight, consumption.wasteWeight)
	} else {
		summary += "چون ماشین یا شمارهٔ چلهٔ ذخیره‌شده خالی است، rebuildConsumptionTx زودتر برمی‌گردد و machine_consumption تغییری نمی‌کند. "
	}
	if stock.available {
		summary += fmt.Sprintf(
			"اثر خواندنی حذف روی موجودی: ماندهٔ تار %.3f → %.3f و ماندهٔ پود %.3f → %.3f کیلوگرم؛ رزرو آفلاین %.3f کیلوگرم و ماندهٔ آزاد پود پس از حذف %.3f کیلوگرم. ",
			stock.before.warpBalance, stock.after.warpBalance, stock.before.weftBalance(), stock.after.weftBalance(),
			stock.lockedTotal, math.Max(0, stock.after.weftBalance()-stock.lockedTotal))
	} else {
		summary += "اثر خواندنی موجودی این ردیف در دسترس نبود. "
	}
	summary += "حذف نهایی فقط با تأیید خود کاربر و بررسی نهایی همان handler انجام می‌شود؛ جوجو فقط می‌خواند و چیزی حذف یا تغییر نمی‌کند."
	evaluation.Summary = summary
	return evaluation
}

type supervisorWasteDeleteConsumption struct {
	chelleID                                                int64
	rowsBefore                                              int64
	remainingBefore                                         float64
	tarUsed, podUsed, totalWeight                           float64
	chelleWeight, podAssigned, wasteWeight, remainingWeight float64
}

// previewSupervisorWasteDeleteConsumption repeats the read-only arithmetic of
// rebuildConsumptionTx for the stored machine/shom after removing the target
// waste row. It never runs the handler's DELETE or INSERT. The chelle lookup
// follows the same four fallbacks, with the target row hidden from the waste
// fallback because the handler resolves it after deleting the row.
func (a *app) previewSupervisorWasteDeleteConsumption(tx *sql.Tx, deleteID int64, machine, shom string) (supervisorWasteDeleteConsumption, error) {
	var preview supervisorWasteDeleteConsumption
	chelleID, err := a.previewSupervisorWasteDeleteChelleID(tx, deleteID, machine, shom)
	if err != nil {
		return preview, err
	}
	preview.chelleID = chelleID

	if err := txQueryRow(a.dialect, tx,
		`SELECT COUNT(*),COALESCE(SUM(remaining_weight),0) FROM machine_consumption WHERE machine=? AND shom_chelle=?`,
		machine, shom).Scan(&preview.rowsBefore, &preview.remainingBefore); err != nil {
		return preview, err
	}
	if err := txQueryRow(a.dialect, tx, `SELECT
		COALESCE(SUM(ROUND(COALESCE(w_salon,0)*100)/100.0),0),
		COALESCE(SUM(ROUND(COALESCE(w_salon,0)*COALESCE(tar_percent_salon,50)/100.0*100)/100.0),0),
		COALESCE(SUM(ROUND(COALESCE(w_salon,0)*COALESCE(pod_percent_salon,50)/100.0*100)/100.0),0)
		FROM salon WHERE machin_salon=? AND (chelle_id_salon=? OR (COALESCE(chelle_id_salon,0)=0 AND shom_chelle_salon=?))`,
		machine, chelleID, shom).Scan(&preview.totalWeight, &preview.tarUsed, &preview.podUsed); err != nil {
		return preview, err
	}
	err = txQueryRow(a.dialect, tx, `SELECT COALESCE(w_chelle,0) FROM chelle WHERE id_chelle=?`, chelleID).
		Scan(&preview.chelleWeight)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return preview, err
	}
	if err := txQueryRow(a.dialect, tx,
		`SELECT COALESCE(SUM(w_nakh_salon),0) FROM nakh_salon WHERE shom_machin_nakh_salon=? AND (chelle_id_nakh_salon=? OR (COALESCE(chelle_id_nakh_salon,0)=0 AND shom_chelle_nakh_salon=?))`,
		machine, chelleID, shom).Scan(&preview.podAssigned); err != nil {
		return preview, err
	}
	if err := txQueryRow(a.dialect, tx,
		`SELECT COALESCE(SUM(weight),0) FROM production_waste WHERE machine=? AND (chelle_id_waste=? OR (COALESCE(chelle_id_waste,0)=0 AND shom_chelle=?)) AND id_waste<>?`,
		machine, chelleID, shom, deleteID).Scan(&preview.wasteWeight); err != nil {
		return preview, err
	}
	preview.remainingWeight = roundKilogram(preview.chelleWeight + preview.podAssigned - preview.totalWeight - preview.wasteWeight)
	return preview, nil
}

// previewSupervisorWasteDeleteChelleID mirrors the four chelle lookups in
// rebuildConsumptionTx. The third lookup reads production_waste after the
// target has been deleted, so the target id is excluded here as well.
func (a *app) previewSupervisorWasteDeleteChelleID(tx *sql.Tx, deleteID int64, machine, shom string) (int64, error) {
	queries := []struct {
		query string
		args  []any
	}{
		{query: `SELECT COALESCE(MAX(id_chelle),0) FROM chelle WHERE machin_chelle=? AND shom_chelle=?`, args: []any{machine, shom}},
		{query: `SELECT COALESCE(MAX(chelle_id_salon),0) FROM salon WHERE machin_salon=? AND shom_chelle_salon=?`, args: []any{machine, shom}},
		{query: `SELECT COALESCE(MAX(chelle_id_waste),0) FROM production_waste WHERE machine=? AND shom_chelle=? AND id_waste<>?`, args: []any{machine, shom, deleteID}},
		{query: `SELECT COALESCE(MAX(id_chelle),0) FROM chelle WHERE shom_chelle=?`, args: []any{shom}},
	}
	for _, lookup := range queries {
		var chelleID int64
		if err := txQueryRow(a.dialect, tx, lookup.query, lookup.args...).Scan(&chelleID); err != nil {
			return 0, err
		}
		if chelleID != 0 {
			return chelleID, nil
		}
	}
	return 0, nil
}

type supervisorWasteDeleteStock struct {
	available      bool
	oldCounted     bool
	before, after  salonMaterialStock
	lockedTotal    float64
	offlineBlocked bool
}

// previewSupervisorWasteDeleteStock mirrors the read-only stock effect of
// removing the target waste row: readSalonMaterialStock() includes the row
// only when its stored type/machine/chelle scope matches, so the after balance
// is derived by reversing exactly that contribution in memory. Removal of
// waste can only give stock back; therefore the handler does not run
// rollConflict() or checkOnlineWeftLocks(), and neither result blocks here.
// The offline total is still read to explain the resulting balance. A missing
// chelle row makes the preview unavailable, not a failed delete: the handler
// ignores subquery errors in rebuildConsumptionTx and still removes the row.
func (a *app) previewSupervisorWasteDeleteStock(tx *sql.Tx, deleteID int64, wasteType string, weight float64, chelleID int64, machine, shom string) (supervisorWasteDeleteStock, error) {
	var preview supervisorWasteDeleteStock
	if machine == "" || shom == "" || chelleID == 0 {
		return preview, nil
	}
	before, err := a.readSalonMaterialStock(tx, machine, chelleID, shom)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return preview, nil
		}
		return preview, err
	}
	oldCounted, err := a.wasteRowCountedInSalonStock(tx, deleteID, wasteType, machine, chelleID, shom)
	if err != nil {
		return preview, err
	}
	after := before
	if oldCounted {
		var wovenWarp, wovenWeft float64
		if wasteType != "tar" && wasteType != "pod" {
			wovenWarp, wovenWeft, err = a.readWasteWovenWeights(tx, machine, chelleID, shom)
			if err != nil {
				return preview, err
			}
		}
		after = supervisorWasteStockAfter(before, wasteType, -weight, wovenWarp, wovenWeft)
	}
	blocked, lockedTotal, err := a.checkOnlineWeftLocks(tx, machine, chelleID, shom, after)
	if err != nil {
		return preview, err
	}
	preview.available = true
	preview.oldCounted = oldCounted
	preview.before = before
	preview.after = after
	preview.lockedTotal = lockedTotal
	preview.offlineBlocked = blocked
	return preview, nil
}

// wasteRowCountedInSalonStock reports whether the existing production_waste
// row would be summed into readSalonMaterialStock's `before` snapshot for the
// target machine/chelle. It repeats the two different scope predicates that
// salonWarpUsage and readSalonMaterialStock use: tar is matched by chelle id
// alone, or by legacy machine+shom; pod and mixed waste always also require
// the machine. The handler reads `before` before its UPDATE and `after` after
// it, so this decides whether the old row has to be reversed in the simulated
// `after`.
func (a *app) wasteRowCountedInSalonStock(tx *sql.Tx, id int64, wasteType, machine string, chelleID int64, shom string) (bool, error) {
	where, whereArgs := machineWhere("machine", machine)
	var query string
	args := make([]any, 0, len(whereArgs)+3)
	if wasteType == "tar" {
		query = `SELECT COUNT(*) FROM production_waste WHERE id_waste=? AND waste_type='tar'
			AND (chelle_id_waste=? OR (COALESCE(chelle_id_waste,0)=0 AND ` + where + ` AND TRIM(shom_chelle)=?))`
		args = append(args, id, chelleID)
		args = append(args, whereArgs...)
		args = append(args, shom)
	} else {
		query = `SELECT COUNT(*) FROM production_waste WHERE id_waste=? AND ` + where + `
			AND (chelle_id_waste=? OR (COALESCE(chelle_id_waste,0)=0 AND TRIM(shom_chelle)=?))`
		args = append(args, id)
		args = append(args, whereArgs...)
		args = append(args, chelleID, shom)
	}
	var count int
	if err := a.materialRow(tx, query, args...).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

// resolveWasteChelleForMachine mirrors the eligibility query productionWaste
// runs: the chelle must match the machine directly, through a gere record, or
// through a salon roll. By id the id wins over shom; without an id the latest
// matching chelle for the shom is used.
func (a *app) resolveWasteChelleForMachine(machine string, chelleID int64, shom string) (int64, string, error) {
	var resolvedID int64
	var resolvedShom string
	var err error
	if chelleID > 0 {
		err = a.queryRow(`SELECT id_chelle,shom_chelle FROM chelle c WHERE id_chelle=? AND (machin_chelle=? OR EXISTS(SELECT 1 FROM gere g WHERE g.chelle_id_gere=c.id_chelle AND g.machin_gere=?) OR EXISTS(SELECT 1 FROM salon s WHERE s.chelle_id_salon=c.id_chelle AND s.machin_salon=?))`,
			chelleID, machine, machine, machine).Scan(&resolvedID, &resolvedShom)
	} else {
		err = a.queryRow(`SELECT id_chelle,shom_chelle FROM chelle c WHERE shom_chelle=? AND (machin_chelle=? OR EXISTS(SELECT 1 FROM gere g WHERE g.chelle_id_gere=c.id_chelle AND g.machin_gere=?) OR EXISTS(SELECT 1 FROM salon s WHERE s.chelle_id_salon=c.id_chelle AND s.machin_salon=?)) ORDER BY id_chelle DESC LIMIT 1`,
			shom, machine, machine, machine).Scan(&resolvedID, &resolvedShom)
	}
	return resolvedID, resolvedShom, err
}

// readWasteWovenWeights reads the same woven warp/weft totals that
// readSalonMaterialStock uses to split mixed waste between warp and weft.
func (a *app) readWasteWovenWeights(tx *sql.Tx, machine string, chelleID int64, shom string) (float64, float64, error) {
	where, args := salonWeftRollScope(machine, chelleID, shom)
	var warp, weft float64
	err := a.materialRow(tx, `SELECT COALESCE(SUM(`+salonWarpRollUsage+`),0), COALESCE(SUM(`+salonWeftRollUsage+`),0) FROM salon WHERE `+where, args...).Scan(&warp, &weft)
	return warp, weft, err
}

// supervisorWasteStockAfter derives the stock that readSalonMaterialStock
// would return after adding this waste row's contribution, without writing
// anything. A negative weight removes an old row's contribution, which is how
// an edited row already counted in the before snapshot is reversed. The three
// waste families are exactly those the write handler and stock query
// distinguish: tar (warp), pod (weft), and fabric/selvage/other (mixed).
func supervisorWasteStockAfter(before salonMaterialStock, wasteType string, weight, wovenWarp, wovenWeft float64) salonMaterialStock {
	after := before
	switch wasteType {
	case "tar":
		after.warpWaste += weight
		after.warpBalance -= weight
	case "pod":
		after.weftWaste += weight
	default:
		after.mixedWaste += weight
		total := wovenWarp + wovenWeft
		charge := after.mixedWaste / 2
		if total > 0 {
			charge = after.mixedWaste * wovenWeft / total
		}
		after.warpBalance -= weight - (charge - before.mixedWeftCharge)
		after.mixedWeftCharge = charge
	}
	return after
}
