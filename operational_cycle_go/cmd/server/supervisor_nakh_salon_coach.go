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

// supervisorNakhSalonDraft mirrors the fields the nakh-salon (weft) form
// sends for pre-save guidance. The coach only reads this draft; it never
// forwards it to nakhSalon()/nakhSalonByID() and never inserts, updates or
// deletes a nakh_salon row, stock or an offline reservation.
type supervisorNakhSalonDraft struct {
	ID                 int64   `json:"id"`
	EditingID          int64   `json:"editing_id"`
	Delete             bool    `json:"delete"`
	Machine            string  `json:"machine"`
	HamNakh            string  `json:"ham_nakh"`
	Weight             float64 `json:"weight"`
	ChelleID           int64   `json:"chelle_id"`
	MoshName           string  `json:"mosh_name"`
	NakhName           string  `json:"nakh_name"`
	VorKhor            string  `json:"vor_khor"`
	AllowOwnerMismatch bool    `json:"allow_owner_mismatch"`
}

// evaluateSupervisorNakhSalon is read-only pre-save guidance for W-D01/D02.
// It mirrors the checks nakhSalon() runs before it accepts a nakh_salon row:
// required fields, a canonical machine number, an existing chelle that is
// active on that machine, the owner-mismatch confirmation, valid owner/yarn
// names, and enough weft balance for the movement direction. A warehouse
// inbound (vorud) draws on warehouseYarnBalance; a return (khoroj) draws on
// machineYarnBalance. Both guards use the same 0.001 kg tolerance as the
// handler, and the same hallChangeConflict() helper then checks the on-machine
// weft batch and the offline reservations for the machine/chelle scope.
//
// Editing (id or editing_id > 0) uses the same field rules and first checks
// that the nakh_salon row nakhSalon() would UPDATE still exists. The handler
// switches to its UPDATE branch on id > 0 and reads only `id` from the POST
// body; editing_id is the draft-only marker the form bridge may send, so it is
// only a fallback when id is absent. A missing row is GUIDE E-002 (NOT_FOUND).
//
// The handler's edit-time accounting is mirrored exactly. Its balance calls
// pass p.ID as the excluded salon row, so warehouseYarnBalance(..., 0, id) and
// machineYarnBalance(..., id) both ignore the edited row: a same-key edit
// removes its old effect (the reversal) before measuring the new weight, and a
// key change measures the new bucket without the old row. hallChangeConflict
// is then called with the same edit id and final signed weight; it reverses the
// old row and applies the new movement against the on-machine weft balance and
// offline reservations. Every read error becomes G-002 UNKNOWN. Only SELECTs
// run, all inside one read-only transaction; nothing is written.
//
// When Delete is true the evaluator runs the read-only delete preflight in
// evaluateSupervisorNakhSalonDelete instead: only the target id (id, or
// editing_id as fallback) matters and the create/update field checks do not
// apply.
func (a *app) evaluateSupervisorNakhSalon(ctx context.Context, graph *supervisorgraph.Graph, draft supervisorNakhSalonDraft) supervisorEvaluation {
	if draft.Delete {
		return a.evaluateSupervisorNakhSalonDelete(ctx, graph, draft)
	}
	// nakhSalon() switches to its UPDATE branch on id > 0 and reads only `id`
	// from the POST body; editing_id is the draft-only marker the form bridge
	// sends. Prefer id (the handler's choice) and fall back to editing_id so
	// both draft shapes an evaluate caller can send resolve the same target.
	editID := draft.ID
	if editID <= 0 {
		editID = draft.EditingID
	}
	operation := "production_weft.create"
	if editID > 0 {
		operation = "production_weft.update"
	}
	evaluation, _ := newSupervisorCoachEvaluation(graph, "nakh-salon", operation)

	// All facts are read in one read-only transaction so only SELECTs run and
	// a failed read becomes G-002 instead of a silently zero balance.
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		addSupervisorUnknown(&evaluation, "آماده‌سازی خواندن اطلاعات نخ سالن انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	defer tx.Rollback()

	var oldWeight float64
	var oldChelleID int64
	var oldMachine, oldHamNakh, oldShom, oldMosh, oldNakh, oldVorKhor string
	if editID > 0 {
		// The handler's UPDATE ... WHERE id_nakh_salon=? affects no row for a
		// missing id. This SELECT checks the same condition and reads the old
		// values its balance guards use, without changing the record.
		err := txQueryRow(a.dialect, tx, `SELECT COALESCE(w_nakh_salon,0),
			COALESCE(shom_machin_nakh_salon,''),COALESCE(ham_nakh_salon,''),
			COALESCE(shom_chelle_nakh_salon,''),COALESCE(chelle_id_nakh_salon,0),
			COALESCE(mosh_name_nakh_salon,''),COALESCE(nakh_name_nakh_salon,''),
			COALESCE(vor_khor_nakh_salon,'')
			FROM nakh_salon WHERE id_nakh_salon=?`, editID).
			Scan(&oldWeight, &oldMachine, &oldHamNakh, &oldShom, &oldChelleID, &oldMosh, &oldNakh, &oldVorKhor)
		switch {
		case err == nil:
		case errors.Is(err, sql.ErrNoRows):
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-002", Decision: "GUIDE", ReasonCode: "NOT_FOUND",
				Message:    fmt.Sprintf("رکورد نخ سالن در حال ویرایش با شناسهٔ %d پیدا نشد؛ احتمالاً قبلاً حذف شده است. صفحه را تازه‌سازی کن و رکورد موجود را دوباره برای ویرایش انتخاب کن.", editID),
				Numbers:    map[string]float64{"edit_id": float64(editID)},
				NextAction: &supervisorNext{Tab: "nakh-salon", Label: "تازه‌سازی فهرست نخ سالن", Field: "id"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		default:
			addSupervisorUnknown(&evaluation, "خواندن رکورد نخ سالن در حال ویرایش انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
	}

	machine, machineErr := canonicalMachineNumber(draft.Machine)
	ham := strings.TrimSpace(machineDigits(strings.TrimSpace(draft.HamNakh)))
	mosh := strings.TrimSpace(draft.MoshName)
	nakh := strings.TrimSpace(draft.NakhName)
	vorKhor := strings.TrimSpace(draft.VorKhor)
	missing := make([]string, 0, 7)
	if strings.TrimSpace(draft.Machine) == "" {
		missing = append(missing, "شماره ماشین")
	}
	if ham == "" {
		missing = append(missing, "هم‌بافت نخ پود")
	}
	if !finiteSalonNumber(draft.Weight) || draft.Weight <= 0 {
		missing = append(missing, "وزن")
	}
	if draft.ChelleID <= 0 {
		missing = append(missing, "چله فعال")
	}
	if mosh == "" {
		missing = append(missing, "مالک نخ")
	}
	if nakh == "" {
		missing = append(missing, "نوع نخ پود")
	}
	if vorKhor != "vorud" && vorKhor != "khoroj" {
		missing = append(missing, "نوع حرکت (ورود/خروج)")
	}
	if len(missing) > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "DRAFT_INCOMPLETE",
			Message:    "برای بررسی نخ سالن این موارد را کامل کن: " + supervisorMissingList(missing) + ".",
			NextAction: &supervisorNext{Tab: "nakh-salon", Label: "تکمیل فرم نخ سالن", Field: "form"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if machineErr != nil {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_MACHINE",
			Message:    "شماره ماشین معتبر نیست؛ از چلهٔ فعال همان ماشین استفاده کن.",
			NextAction: &supervisorNext{Tab: "nakh-salon", Label: "انتخاب چلهٔ فعال", Field: "chelle_id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	var shom, activeMachine, chelleOwner string
	if err := txQueryRow(a.dialect, tx, `SELECT shom_chelle,COALESCE(machin_chelle,''),COALESCE(mosh_chelle,'') FROM chelle WHERE id_chelle=?`, draft.ChelleID).Scan(&shom, &activeMachine, &chelleOwner); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "D-001", Decision: "GUIDE", ReasonCode: "CHELLE_NOT_ACTIVE",
				Message:    "چلهٔ انتخاب‌شده معتبر نیست؛ ابتدا چله و گره را بررسی کن.",
				NextAction: &supervisorNext{Tab: "gere", Label: "بررسی گره"},
			})
		} else {
			addSupervisorUnknown(&evaluation, "خواندن چلهٔ انتخاب‌شده انجام نشد؛ نتیجه نامعلوم است.")
		}
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	draftEvidence := fmt.Sprintf("fields=complete machine=%s movement=%s weight=%.3f", machine, vorKhor, draft.Weight)
	if editID > 0 {
		draftEvidence = fmt.Sprintf("edit_id=%d exists=true old_weight=%.3f old_machine=%s old_shom=%s old_ham=%s old_owner=%s old_yarn=%s old_vor_khor=%s old_chelle_id=%d ",
			editID, oldWeight, oldMachine, oldShom, oldHamNakh, oldMosh, oldNakh, oldVorKhor, oldChelleID) + draftEvidence
	}
	setSupervisorStep(&evaluation, "draft_fields", "done", draftEvidence)
	activeMachine = normalizeStoredMachine(activeMachine)
	if activeMachine == "" || activeMachine != machine {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "D-001", Decision: "GUIDE", ReasonCode: "CHELLE_NOT_ACTIVE",
			Message:    "چلهٔ انتخاب‌شده روی این ماشین فعال نیست؛ نخ پود باید به چلهٔ فعال همان ماشین تخصیص یابد.",
			NextAction: &supervisorNext{Tab: "gere", Label: "بررسی فعال‌بودن چله روی ماشین"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	setSupervisorStep(&evaluation, "chelle_active", "done", "chelle.machin_chelle="+activeMachine)
	if strings.TrimSpace(chelleOwner) != "" && strings.TrimSpace(chelleOwner) != mosh && !draft.AllowOwnerMismatch {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "D-002", Decision: "WARN", ReasonCode: "OWNER_MISMATCH_CONFIRM_REQUIRED",
			Message: fmt.Sprintf("مالک نخ «%s» با مالک چله «%s» متفاوت است؛ اگر آگاهانه ادامه می‌دهی، تأیید صریح مغایرت را ثبت کن.", mosh, strings.TrimSpace(chelleOwner)),
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	setSupervisorStep(&evaluation, "owner_acceptance", "done", "owner_mismatch="+fmt.Sprint(draft.AllowOwnerMismatch))
	var ownerExists, yarnExists int64
	if err := txQueryRow(a.dialect, tx, `SELECT COUNT(*) FROM mosh_name WHERE name_mosh=?`, mosh).Scan(&ownerExists); err != nil {
		addSupervisorUnknown(&evaluation, "خواندن مالک نخ انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if err := txQueryRow(a.dialect, tx, `SELECT COUNT(*) FROM nakh_name WHERE name_nakh_name=?`, nakh).Scan(&yarnExists); err != nil {
		addSupervisorUnknown(&evaluation, "خواندن نوع نخ انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if ownerExists == 0 || yarnExists == 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "D-008", Decision: "GUIDE", ReasonCode: "INVALID_OWNER_OR_YARN",
			Message: "مالک نخ یا نوع نخ در اطلاعات اولیه معتبر نیست؛ آن را از فهرست‌های معتبر انتخاب کن.",
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	stockEvidence := fmt.Sprintf("movement=%s weight=%.3f", vorKhor, draft.Weight)
	if editID > 0 {
		stockEvidence = fmt.Sprintf("edit_id=%d old_weight=%.3f ", editID, oldWeight) + stockEvidence
	}
	if vorKhor == "vorud" {
		// Same warehouse balance as warehouseYarnBalance(..., 0, p.ID), but read
		// through the read-only transaction so failures become G-002. Passing
		// the edited row id excludes its old effect (the reversal).
		available, inbound, outbound, salonNet, err := a.supervisorNakhSalonWarehouseBalance(tx, mosh, ham, nakh, editID)
		if err != nil {
			addSupervisorUnknown(&evaluation, "خواندن موجودی انبار این نخ انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		if draft.Weight > available+0.001 {
			numbers := map[string]float64{"required": draft.Weight, "available": available, "deficit": draft.Weight - available}
			if editID > 0 {
				numbers["edit_id"] = float64(editID)
				numbers["old_weight"] = oldWeight
				numbers["inbound"] = inbound
				numbers["outbound"] = outbound
				numbers["salon_net"] = salonNet
			}
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "D-003", Decision: "GUIDE", ReasonCode: "WAREHOUSE_SHORTAGE",
				Message: fmt.Sprintf("موجودی انبار این نخ کافی نیست؛ نیاز %s کیلوگرم و موجودی قابل تخصیص %s کیلوگرم است.", supervisorFormatKg(draft.Weight), supervisorFormatKg(available)),
				Numbers: numbers,
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		stockEvidence += fmt.Sprintf(" inbound=%.3f outbound=%.3f salon_net=%.3f available=%.3f required=%.3f",
			inbound, outbound, salonNet, available, draft.Weight)
	} else {
		// Same machine weft balance as machineYarnBalance(..., p.ID), again
		// through the read-only transaction and excluding the edited row.
		assigned, err := a.supervisorNakhSalonMachineBalance(tx, machine, draft.ChelleID, shom, mosh, ham, nakh, editID)
		if err != nil {
			addSupervisorUnknown(&evaluation, "خواندن ماندهٔ پود روی ماشین انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		if draft.Weight > assigned+0.001 {
			numbers := map[string]float64{"required": draft.Weight, "available": assigned, "deficit": draft.Weight - assigned}
			if editID > 0 {
				numbers["edit_id"] = float64(editID)
				numbers["old_weight"] = oldWeight
			}
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "D-003", Decision: "GUIDE", ReasonCode: "MACHINE_WEFT_SHORTAGE",
				Message: fmt.Sprintf("وزن مرجوعی از مانده پود روی ماشین بیشتر است؛ مانده قابل مرجوع %s کیلوگرم و وزن واردشده %s کیلوگرم است.", supervisorFormatKg(assigned), supervisorFormatKg(draft.Weight)),
				Numbers: numbers,
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		stockEvidence += fmt.Sprintf(" assigned=%.3f required=%.3f", assigned, draft.Weight)
	}

	// The same conflict helper as the write handler, now inside our read-only
	// transaction. With the edit id it reverses the old row and applies the new
	// movement, and captures offline reservations before saying "ready".
	finalWeight := draft.Weight
	if vorKhor == "khoroj" {
		finalWeight = -draft.Weight
	}
	conflict, err := a.hallChangeConflict(tx, editID, hallStockKey{
		machine: machine, shom: shom, code: ham, chelleID: draft.ChelleID,
	}, finalWeight)
	if err != nil {
		addSupervisorUnknown(&evaluation, "خواندن رزروها/ماندهٔ پود انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if conflict != "" {
		ruleID, reason := "D-003", "WEFT_STOCK_CONFLICT"
		if strings.Contains(conflict, "رزرو") {
			ruleID, reason = "D-004", "OFFLINE_RESERVATION_CONFLICT"
		}
		finding := supervisorSalonNumber{
			RuleID: ruleID, Decision: "GUIDE", ReasonCode: reason,
			Message:    conflict,
			NextAction: &supervisorNext{Tab: "nakh-salon", Label: "بازبینی مانده و رزرو پود"},
		}
		if editID > 0 {
			finding.Numbers = map[string]float64{"edit_id": float64(editID), "old_weight": oldWeight, "weight": draft.Weight}
		}
		addSupervisorFinding(&evaluation, finding)
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	setSupervisorStep(&evaluation, "stock", "done", stockEvidence)
	finishSupervisorEvaluation(&evaluation)
	return evaluation
}

// supervisorNakhSalonWarehouseBalance repeats the aggregate warehouse balance
// (owner + hambaft + yarn) that warehouseYarnBalance computes, but through the
// evaluator's read-only transaction and with read errors surfaced so the coach
// can return G-002. excludeSalonID is the edited nakh_salon row (0 for a
// create), exactly like the handler's warehouseYarnBalance(..., 0, p.ID).
// It only SELECTs.
func (a *app) supervisorNakhSalonWarehouseBalance(tx *sql.Tx, owner, hambaft, yarn string, excludeSalonID int64) (available, inbound, outbound, salonNet float64, err error) {
	err = txQueryRow(a.dialect, tx, `SELECT
		(SELECT COALESCE(SUM(w_vor_nakh_vor),0) FROM nakh_vor WHERE moshname_nakh_vor=? AND hambaft_nakh_vor=? AND nakh_name_nakh_vor=?),
		(SELECT COALESCE(SUM(ABS(w_vor_nakh_khor)),0) FROM nakh_khor WHERE COALESCE(NULLIF(owner_mosh_nakh_khor,''),moshname_nakh_khor)=? AND hambaft_nakh_khor=? AND nakh_name_nakh_khor=? AND id_nakh_khor<>0),
		(SELECT COALESCE(SUM(w_nakh_salon),0) FROM nakh_salon WHERE mosh_name_nakh_salon=? AND ham_nakh_salon=? AND COALESCE(nakh_name_nakh_salon,'')=? AND id_nakh_salon<>?)`,
		owner, hambaft, yarn, owner, hambaft, yarn, owner, hambaft, yarn, excludeSalonID).Scan(&inbound, &outbound, &salonNet)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	return inbound - outbound - salonNet, inbound, outbound, salonNet, nil
}

// supervisorNakhSalonMachineBalance repeats the machine weft balance
// machineYarnBalance computes (same machineWhere variants, same scope and
// same exclusion) through the read-only transaction and surfaces read errors.
// It only SELECTs.
func (a *app) supervisorNakhSalonMachineBalance(tx *sql.Tx, machine string, chelleID int64, shom, owner, hambaft, yarn string, excludeID int64) (float64, error) {
	where, args := machineWhere("shom_machin_nakh_salon", machine)
	query := `SELECT COALESCE(SUM(w_nakh_salon),0) FROM nakh_salon
		WHERE ` + where + ` AND ((chelle_id_nakh_salon>0 AND chelle_id_nakh_salon=?) OR
			(COALESCE(chelle_id_nakh_salon,0)=0 AND TRIM(shom_chelle_nakh_salon)=?))
		AND mosh_name_nakh_salon=? AND ham_nakh_salon=? AND COALESCE(nakh_name_nakh_salon,'')=? AND id_nakh_salon<>?`
	allArgs := append(append(args, chelleID, shom), owner, hambaft, yarn, excludeID)
	var balance float64
	err := txQueryRow(a.dialect, tx, query, allArgs...).Scan(&balance)
	return balance, err
}

// evaluateSupervisorNakhSalonDelete is the read-only delete preflight for the
// nakh-salon (weft) form (W-D01). nakhSalonByID() opens a transaction, runs
// lockSalonMaterials(), then hallChangeConflict(tx, id, hallStockKey{}, 0).
// Because the next key is empty, that call runs hallReductionConflict() with
// the row's own batch key (machine, chelle, chelle number, weft hambaft) and
// its full stored weight: it reads the batch balance, the weft stock (including
// salon rolls and production waste), and the offline reservations for the
// row's machine/chelle scope. A non-empty message is refused with 409;
// otherwise the handler deletes the row and commits. There is no separate
// existence check, and the handler never re-checks that the row's chelle is
// still active on the machine: a missing row surfaces as a read error in
// readHallStockEntry() and an inactive chelle is still deleted. A stored weight
// at or below salonWeightToleranceKg short-circuits the reduction guard.
//
// This evaluator mirrors that guard with SELECTs only inside one read-only
// transaction: the target must exist (a missing target is GUIDE E-002
// NOT_FOUND), any read error is UNKNOWN G-002, a stock or offline-reservation
// conflict is GUIDE D-003 / D-004 carrying the handler's message, and a
// passing row is ALLOW with a summary that explains the handler's final
// delete decision. It never calls nakhSalonByID() or any INSERT/UPDATE/DELETE:
// the final delete remains the user's confirmed action checked again by the
// handler.
func (a *app) evaluateSupervisorNakhSalonDelete(ctx context.Context, graph *supervisorgraph.Graph, draft supervisorNakhSalonDraft) supervisorEvaluation {
	// nakhSalonByID() reads the target only from the URL id; the draft's id is
	// its direct counterpart and editing_id is the form-bridge fallback, same
	// as the update branch. Prefer id and fall back to editing_id when absent.
	targetID := draft.ID
	if targetID <= 0 {
		targetID = draft.EditingID
	}
	evaluation, _ := newSupervisorCoachEvaluation(graph, "nakh-salon", "production_weft.delete")
	if targetID <= 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "NOT_FOUND",
			Message:    "شناسهٔ نخ سالن برای حذف مشخص نیست؛ رکورد موجود را از فهرست نخ سالن انتخاب کن و دوباره تلاش کن.",
			NextAction: &supervisorNext{Tab: "nakh-salon", Label: "انتخاب رکورد نخ سالن برای حذف", Field: "id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		addSupervisorUnknown(&evaluation, "آماده‌سازی خواندن رکورد نخ سالن در حال حذف انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	defer tx.Rollback()

	var storedMachine, shom, hambaft, owner, yarn, direction string
	var chelleID int64
	var oldWeight float64
	err = txQueryRow(a.dialect, tx, `SELECT COALESCE(shom_machin_nakh_salon,''),
		TRIM(COALESCE(shom_chelle_nakh_salon,'')),TRIM(COALESCE(ham_nakh_salon,'')),
		COALESCE(chelle_id_nakh_salon,0),COALESCE(w_nakh_salon,0),
		COALESCE(mosh_name_nakh_salon,''),COALESCE(nakh_name_nakh_salon,''),
		COALESCE(vor_khor_nakh_salon,'')
		FROM nakh_salon WHERE id_nakh_salon=?`, targetID).
		Scan(&storedMachine, &shom, &hambaft, &chelleID, &oldWeight, &owner, &yarn, &direction)
	switch {
	case err == nil:
	case errors.Is(err, sql.ErrNoRows):
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "NOT_FOUND",
			Message:    fmt.Sprintf("نخ سالن در حال حذف با شناسهٔ %d پیدا نشد؛ احتمالاً قبلاً حذف شده است. صفحه را تازه‌سازی کن و رکورد موجود را دوباره برای حذف انتخاب کن.", targetID),
			Numbers:    map[string]float64{"id": float64(targetID), "edit_id": float64(targetID), "delete_id": float64(targetID)},
			NextAction: &supervisorNext{Tab: "nakh-salon", Label: "تازه‌سازی فهرست نخ سالن", Field: "id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	default:
		addSupervisorUnknown(&evaluation, "خواندن رکورد نخ سالن در حال حذف انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	machine := normalizeStoredMachine(storedMachine)
	setSupervisorStep(&evaluation, "draft_fields", "done",
		fmt.Sprintf("delete=true edit_id=%d exists=true handler=nakhSalonByID machine=%s shom_chelle=%s ham_nakh=%s weight=%.3f chelle_id=%d mosh=%s nakh=%s vor_khor=%s",
			targetID, machine, shom, hambaft, oldWeight, chelleID, owner, yarn, direction))

	// readHallStockEntry() resolves a legacy row with no chelle id through its
	// chelle number, exactly like the handler's delete guard does before it
	// measures the reduction.
	if chelleID == 0 && shom != "" {
		if err := txQueryRow(a.dialect, tx, `SELECT COALESCE(MAX(id_chelle),0) FROM chelle WHERE TRIM(shom_chelle)=?`, shom).Scan(&chelleID); err != nil {
			addSupervisorUnknown(&evaluation, "خواندن چلهٔ رکورد نخ سالن در حال حذف انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
	}

	// hallReductionConflict() first returns "" for a reduction at or below
	// salonWeightToleranceKg; only a larger, fully-keyed row reaches the stock
	// and reservation reads below.
	guardApplies := oldWeight > salonWeightToleranceKg
	keyComplete := machine != "" && chelleID != 0 && hambaft != ""
	if guardApplies && keyComplete {
		// readSalonMaterialStock() reads w_chelle from the row's chelle, so a
		// missing chelle row is a handler read error. The delete handler never
		// checks that the chelle is still active on the row's machine, so
		// chelle activity is recorded as evidence only, never as a block.
		var chelleMachine, chelleShom string
		var chelleWeight float64
		err := txQueryRow(a.dialect, tx, `SELECT COALESCE(machin_chelle,''),COALESCE(shom_chelle,''),COALESCE(w_chelle,0) FROM chelle WHERE id_chelle=?`, chelleID).
			Scan(&chelleMachine, &chelleShom, &chelleWeight)
		switch {
		case err == nil:
			activeOnMachine := machine != "" && normalizeStoredMachine(chelleMachine) == machine
			setSupervisorStep(&evaluation, "chelle_active", "done",
				fmt.Sprintf("delete=true edit_id=%d chelle_id=%d chelle_machine=%s row_machine=%s chelle_active_on_row_machine=%t chelle_weight=%.3f chelle_shom=%s",
					targetID, chelleID, normalizeStoredMachine(chelleMachine), machine, activeOnMachine, chelleWeight, strings.TrimSpace(chelleShom)))
		case errors.Is(err, sql.ErrNoRows):
			addSupervisorUnknown(&evaluation, "خواندن چلهٔ رکورد نخ سالن در حال حذف انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		default:
			addSupervisorUnknown(&evaluation, "خواندن چلهٔ رکورد نخ سالن در حال حذف انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
	}
	if !guardApplies || keyComplete {
		setSupervisorStep(&evaluation, "owner_acceptance", "done",
			fmt.Sprintf("delete=true edit_id=%d owner_acceptance=not_applicable_for_delete handler_has_no_owner_guard=true owner=%s", targetID, owner))
	}

	// The handler's exact guard: hallChangeConflict(tx, id, hallStockKey{}, 0).
	// It re-reads the row, runs hallReductionConflict() against its own batch
	// key with the full stored weight, then sees the empty next key and does
	// nothing more. Only SELECTs run here.
	conflict, err := a.hallChangeConflict(tx, targetID, hallStockKey{}, 0)
	if err != nil {
		addSupervisorUnknown(&evaluation, "خواندن ماندهٔ پود، مصرف سالن، ضایعات یا رزروهای آفلاین برای بررسی حذف نخ سالن انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	// Repeat the same read-only guard queries to put the same balances into the
	// evidence and numbers. They only run when hallChangeConflict() itself
	// reached them, so an error here is the same G-002 as above.
	var batchBalance, weftBalance, lockedTotal, lockedBatch, available float64
	haveDetail := false
	if guardApplies && keyComplete {
		query, args := salonWeftBalances(machine, chelleID, shom)
		if err := txQueryRow(a.dialect, tx, query+`SELECT COALESCE(MAX(balance),0) FROM balances WHERE hambaft=?`,
			append(args, hambaft)...).Scan(&batchBalance); err != nil {
			addSupervisorUnknown(&evaluation, "خواندن ماندهٔ هم‌بافت پود برای بررسی حذف نخ سالن انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		stock, err := a.readSalonMaterialStock(tx, machine, chelleID, shom)
		if err != nil {
			addSupervisorUnknown(&evaluation, "خواندن ماندهٔ پود و مصرف سالن برای بررسی حذف نخ سالن انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		locks, err := a.readSalonWeftLocks(tx, machine, chelleID, shom, "")
		if err != nil {
			addSupervisorUnknown(&evaluation, "خواندن رزروهای پود آفلاین برای بررسی حذف نخ سالن انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		weftBalance = stock.weftBalance()
		lockedTotal = locks.Total
		lockedBatch = locks.forBatch(hambaft)
		available = math.Max(0, math.Min(batchBalance, weftBalance))
		if lockedTotal > salonWeftEpsilon {
			batchAvail := math.Max(0, batchBalance-lockedBatch)
			totalAvail := math.Max(0, weftBalance-lockedTotal)
			available = math.Min(batchAvail, totalAvail)
		}
		haveDetail = true
	}

	if conflict != "" {
		ruleID, reason := "D-003", "WEFT_STOCK_CONFLICT"
		message := fmt.Sprintf("%s handler حذف نخ سالن (nakhSalonByID) این حذف را با 409 رد می‌کند، چون حذف این ردیف ماندهٔ قابل استفادهٔ پود را منفی می‌کند و بخشی از آن در تولید سالن، ضایعات یا برگشت‌ها مصرف شده است؛ ابتدا گردش‌های مرتبط را اصلاح کن یا رکورد دیگری را برای حذف انتخاب کن.", conflict)
		nextLabel := "بازبینی ماندهٔ پود و مصرف سالن پیش از حذف نخ سالن"
		if guardApplies && !keyComplete {
			// hallReductionConflict() refuses this before reading any stock: the
			// legacy row has no complete machine/chelle/hambaft link.
			setSupervisorStep(&evaluation, "chelle_active", "remaining",
				fmt.Sprintf("delete=true edit_id=%d chelle_link=invalid key_complete=false blocked=true handler=nakhSalonByID handler_status=409 chelle_id=%d machine=%s ham_nakh=%s shom_chelle=%s",
					targetID, chelleID, machine, hambaft, shom))
			nextLabel = "اصلاح اتصال نخ سالن به ماشین، چله و هم‌بافت"
		} else if strings.Contains(conflict, "رزرو") {
			ruleID, reason = "D-004", "OFFLINE_RESERVATION_CONFLICT"
			message = fmt.Sprintf("%s handler حذف نخ سالن (nakhSalonByID) این حذف را با 409 رد می‌کند، چون بخشی از پود این هم‌بافت برای طاقه‌های آفلاین رزرو شده است؛ ابتدا رزروهای آفلاین این ماشین/چله را بررسی یا آزاد کن یا رکورد دیگری را برای حذف انتخاب کن.", conflict)
			nextLabel = "بازبینی رزرو پود آفلاین پیش از حذف نخ سالن"
		}
		numbers := map[string]float64{
			"id": float64(targetID), "edit_id": float64(targetID), "delete_id": float64(targetID),
			"old_weight": oldWeight, "weight": oldWeight, "required": oldWeight, "reduction": oldWeight,
		}
		if haveDetail {
			numbers["batch"] = batchBalance
			numbers["batch_balance"] = batchBalance
			numbers["weft_balance"] = weftBalance
			numbers["locked"] = lockedTotal
			numbers["locked_total"] = lockedTotal
			numbers["offline_locked"] = lockedTotal
			numbers["locked_batch"] = lockedBatch
			numbers["available"] = available
			numbers["deficit"] = oldWeight - available
		}
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: ruleID, Decision: "GUIDE", ReasonCode: reason,
			Message:    message,
			Numbers:    numbers,
			NextAction: &supervisorNext{Tab: "nakh-salon", Label: nextLabel, Field: "id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	if !guardApplies {
		setSupervisorStep(&evaluation, "chelle_active", "done",
			fmt.Sprintf("delete=true edit_id=%d chelle_id=%d machine=%s key_complete=%t guard=not_required weight_within_tolerance=true",
				targetID, chelleID, machine, keyComplete))
	}
	if haveDetail {
		setSupervisorStep(&evaluation, "stock", "done",
			fmt.Sprintf("delete=true edit_id=%d old_weight=%.3f reduction=%.3f batch=%.3f weft_balance=%.3f locked=%.3f locked_batch=%.3f available=%.3f stock_guard=passed reservation_guard=passed dependency_guard=passed handler=nakhSalonByID handler_status=200",
				targetID, oldWeight, oldWeight, batchBalance, weftBalance, lockedTotal, lockedBatch, available))
	} else {
		setSupervisorStep(&evaluation, "stock", "done",
			fmt.Sprintf("delete=true edit_id=%d old_weight=%.3f reduction=%.3f guard=not_required weight_within_tolerance=true handler=nakhSalonByID handler_status=200",
				targetID, oldWeight, oldWeight))
	}
	finishSupervisorEvaluation(&evaluation)
	setSupervisorStep(&evaluation, "ready", "current",
		fmt.Sprintf("delete=true edit_id=%d final_delete=user_confirmed handler_final_check=nakhSalonByID awaits_handler=true; coach_deleted=false", targetID))

	if haveDetail {
		evaluation.Summary = fmt.Sprintf("پیش‌بررسی حذف نخ سالن شمارهٔ %d: رکورد در nakh_salon وجود دارد؛ ماشین %s، چله %s (شناسهٔ %d)، هم‌بافت %s، مالک %s، نوع نخ %s، جهت %s و وزن ثبت‌شده %.3f کیلوگرم است. handler حذف نخ سالن (nakhSalonByID) پیش از حذف همان گارد hallChangeConflict را اجرا می‌کند: کاهش کامل این ردیف از ماندهٔ هم‌بافت پود و موجودی پود ماشین با احتساب مصرف سالن، ضایعات و رزروهای آفلاین سنجیده می‌شود و در این مورد مانعی ندارد (ماندهٔ هم‌بافت %.3f، موجودی پود %.3f، رزرو آفلاین %.3f، ماندهٔ قابل استفاده %.3f کیلوگرم). پس handler حذف را می‌پذیرد و ردیف nakh_salon را حذف می‌کند. حذف نهایی فقط با تأیید خود کاربر و بررسی نهایی همان handler انجام می‌شود؛ جوجو فقط می‌خواند و چیزی حذف نمی‌کند.",
			targetID, machine, shom, chelleID, hambaft, owner, yarn, direction, oldWeight, batchBalance, weftBalance, lockedTotal, available)
	} else {
		evaluation.Summary = fmt.Sprintf("پیش‌بررسی حذف نخ سالن شمارهٔ %d: رکورد در nakh_salon وجود دارد؛ ماشین %s، چله %s (شناسهٔ %d)، هم‌بافت %s، مالک %s، نوع نخ %s، جهت %s و وزن ثبت‌شده %.3f کیلوگرم است. وزن این ردیف در محدودهٔ مجاز گارد کاهشی است (وزن ثبت‌شده %.3f کیلوگرم)، پس گارد hallChangeConflict سنجش ماندهٔ پود، مصرف سالن، ضایعات و رزروهای آفلاین را رد می‌کند و handler حذف نخ سالن (nakhSalonByID) حذف را می‌پذیرد و ردیف nakh_salon را حذف می‌کند. حذف نهایی فقط با تأیید خود کاربر و بررسی نهایی همان handler انجام می‌شود؛ جوجو فقط می‌خواند و چیزی حذف نمی‌کند.",
			targetID, machine, shom, chelleID, hambaft, owner, yarn, direction, oldWeight, oldWeight)
	}
	return evaluation
}
