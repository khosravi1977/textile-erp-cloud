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

// evaluateSupervisorWaste explains the checks productionWaste runs before it
// accepts a new waste row: required fields, a chelle with a history on the
// chosen machine, enough warp/weft balance for the waste type, and no
// conflict with offline weft reservations. It never inserts into
// production_waste and never calls rebuildConsumptionTx.
func (a *app) evaluateSupervisorWaste(graph *supervisorgraph.Graph, draft supervisorWasteDraft) supervisorEvaluation {
	evaluation, _ := newSupervisorCoachEvaluation(graph, "waste", "production_waste.create")
	if draft.ID > 0 || draft.EditingID > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "PILOT-EDIT-001", Decision: "UNKNOWN", ReasonCode: "EDIT_NOT_SUPPORTED",
			Message: "راهنمای زنده فعلاً فقط برای ثبت ضایعات جدید است؛ برای ویرایش از اعتبارسنجی خود فرم و سرور استفاده کن.",
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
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
	setSupervisorStep(&evaluation, "draft_fields", "done", "fields=complete")
	setSupervisorStep(&evaluation, "machine_chelle", "done", fmt.Sprintf("machine=%s chelle=%d shom=%s", machine, resolvedID, resolvedShom))

	// Read-only snapshot. The write handler locks salon materials and re-reads
	// the stock after inserting the waste; here the same "after" balance is
	// derived in memory from the read-only balance, so nothing is written even
	// temporarily.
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
	wovenWarp, wovenWeft := 0.0, 0.0
	if wasteType != "tar" && wasteType != "pod" {
		// readSalonMaterialStock splits non-warp/non-weft waste between warp
		// and weft by the woven weft share; read the same inputs it uses.
		wovenWarp, wovenWeft, err = a.readWasteWovenWeights(tx, machine, resolvedID, resolvedShom)
		if err != nil {
			addSupervisorUnknown(&evaluation, "خواندن مصرف ثبت‌شدهٔ تار و پود این چله انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
	}
	after := supervisorWasteStockAfter(before, wasteType, draft.Weight, wovenWarp, wovenWeft)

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
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-011", Decision: "GUIDE", ReasonCode: reasonCode,
			Message: fmt.Sprintf("ضایعات %s کیلوگرمی از ماندهٔ %s این چله بیشتر است؛ سهم مصرف از %s برابر %s کیلوگرم، مانده قابل استفاده %s کیلوگرم و کسری %s کیلوگرم است. ابتدا گردش مواد و وزن چله را بررسی کن.",
				supervisorFormatKg(draft.Weight), material, material, supervisorFormatKg(required), supervisorFormatKg(available), supervisorFormatKg(deficit)),
			Numbers: map[string]float64{
				"weight": draft.Weight, "requested": draft.Weight, "required": required, "available": available, "deficit": deficit,
				"warp_balance": before.warpBalance, "weft_balance": before.weftBalance(),
				"warp_after": after.warpBalance, "weft_after": after.weftBalance(),
				"warp_charge": warpCharge, "weft_charge": weftCharge,
			},
			NextAction: &supervisorNext{Tab: "consumption", Label: "بازبینی ماندهٔ تار و پود و وزن ضایعات", Field: "weight"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	// Same offline reservation guard productionWaste runs after the insert.
	blocked, lockedTotal, err := a.checkOnlineWeftLocks(tx, machine, resolvedID, resolvedShom, after)
	if err != nil {
		addSupervisorUnknown(&evaluation, "خواندن رزروهای آفلاین پود انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if blocked {
		weftAfter := after.weftBalance()
		available := math.Max(0, weftAfter-lockedTotal)
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "D-004", Decision: "GUIDE", ReasonCode: "OFFLINE_RESERVATION_CONFLICT",
			Message: fmt.Sprintf("ثبت این ضایعات از ماندهٔ پود رزروشده برای طاقه‌های آفلاین کم می‌کند؛ ماندهٔ پود پس از ثبت %s کیلوگرم، رزرو آفلاین %s کیلوگرم و ماندهٔ آزاد %s کیلوگرم است. ابتدا در «ورود نخ سالن» نخ پود بیشتری تخصیص بده یا منتظر تسویهٔ همان دستگاه بمان.",
				supervisorFormatKg(weftAfter), supervisorFormatKg(lockedTotal), supervisorFormatKg(available)),
			Numbers: map[string]float64{
				"weight": draft.Weight, "requested": draft.Weight,
				"locked": lockedTotal, "weft_balance": before.weftBalance(),
				"weft_after": weftAfter, "available": available,
			},
			NextAction: &supervisorNext{Tab: "nakh-salon", Label: "تخصیص نخ پود و بازبینی رزرو آفلاین"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	setSupervisorStep(&evaluation, "stock", "done", fmt.Sprintf("warp_balance=%.3f weft_balance=%.3f locked=%.3f weight=%.3f",
		after.warpBalance, after.weftBalance(), lockedTotal, draft.Weight))
	finishSupervisorEvaluation(&evaluation)
	return evaluation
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
// would return after inserting this waste row, without writing anything. The
// three waste families are exactly those the write handler and stock query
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
