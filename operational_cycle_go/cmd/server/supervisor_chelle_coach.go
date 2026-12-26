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

// supervisorChelleDraft mirrors the fields the chelle form sends for pre-save
// guidance. The coach only reads this draft; it never forwards it to chelle()
// or chelleByID() and never inserts, updates or deletes a chelle row.
type supervisorChelleDraft struct {
	ID          int64   `json:"id"`
	EditingID   int64   `json:"editing_id"`
	Delete      bool    `json:"delete"`
	ShomChelle  string  `json:"shom_chelle"`
	NakhID      int64   `json:"nakh_id"`
	Weight      float64 `json:"weight"`
	PichID      int64   `json:"pich_id"`
	MoshID      int64   `json:"mosh_id"`
	Hambaft     string  `json:"hambaft"`
	KodNavardID int64   `json:"kod_navard_id"`
	BeamExitID  int64   `json:"beam_exit_id"`
}

// evaluateSupervisorChelle is read-only pre-save guidance for W-B02. It mirrors
// the checks chelle() and saveChelleReturn() run: normalised required fields,
// basic-data lookups, a case-insensitive unique chelle number, an open empty
// beam exit for the beam/warper pair, and enough yarn sent to the warper for
// the owner/hambaft/yarn bucket. It only SELECTs; the regular POST handler is
// the sole writer.
//
// Editing (id or editing_id > 0) uses the same field rules and first checks
// that the chelle row chelle() would UPDATE still exists. The handler switches
// to its UPDATE branch only on id > 0 and reads only `id` from the POST body;
// editing_id is the draft-only marker the form bridge sends. So id is the
// target and editing_id is the fallback when id is absent. A missing row is
// GUIDE E-002 (NOT_FOUND) and every read error becomes G-002 UNKNOWN.
//
// saveChelleReturn() only checks the open beam exit when the beam or warper
// changes (or an explicit beam_exit_id is sent); an unchanged edit keeps the
// exit already linked to the row, so that check is skipped here for the same
// case. When the check does run it uses the handler's returnable-exit query,
// including the row's own id and exit-date/id-at-exit conditions; the
// duplicate and yarn queries exclude the edited row by id, exactly like the
// handler. Reducing the weight below the warp already consumed or wasted is
// rejected by the handler's 409 guard, mirrored here with
// readSalonMaterialStock() on the old machine/shom row values.
//
// When Delete is true the evaluator runs the read-only delete preflight in
// evaluateSupervisorChelleDelete instead: only the target id (id, or editing_id
// as fallback) matters and the create/update field checks do not apply.
func (a *app) evaluateSupervisorChelle(graph *supervisorgraph.Graph, draft supervisorChelleDraft) supervisorEvaluation {
	if draft.Delete {
		return a.evaluateSupervisorChelleDelete(graph, draft)
	}
	editID := draft.ID
	if editID <= 0 {
		editID = draft.EditingID
	}
	operation := "production_chelle.create"
	if editID > 0 {
		operation = "production_chelle.update"
	}
	evaluation, _ := newSupervisorCoachEvaluation(graph, "chelle", operation)

	var oldShom, oldNakh, oldPich, oldMosh, oldHambaft, oldBeam, oldMachine string
	var oldWeight float64
	if editID > 0 {
		// chelle()'s UPDATE affects no row for a missing id and answers 404.
		// Read the old values its guards compare against, without changing the
		// row.
		err := a.queryRow(`SELECT COALESCE(shom_chelle,''), COALESCE(w_chelle,0),
			COALESCE(nakh_chelle,''), COALESCE(pich_chelle,''), COALESCE(mosh_chelle,''),
			COALESCE(hambaft_chelle,''), COALESCE(codnavard_chelle,''), COALESCE(machin_chelle,'')
			FROM chelle WHERE id_chelle=?`, editID).
			Scan(&oldShom, &oldWeight, &oldNakh, &oldPich, &oldMosh, &oldHambaft, &oldBeam, &oldMachine)
		switch {
		case err == nil:
		case errors.Is(err, sql.ErrNoRows):
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-002", Decision: "GUIDE", ReasonCode: "NOT_FOUND",
				Message:    fmt.Sprintf("چلهٔ در حال ویرایش با شناسهٔ %d پیدا نشد؛ احتمالاً قبلاً حذف شده است. صفحه را تازه‌سازی کن و رکورد موجود را دوباره برای ویرایش انتخاب کن.", editID),
				Numbers:    map[string]float64{"edit_id": float64(editID)},
				NextAction: &supervisorNext{Tab: "chelle", Label: "تازه‌سازی فهرست چله‌ها", Field: "id"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		default:
			addSupervisorUnknown(&evaluation, "خواندن رکورد چلهٔ در حال ویرایش انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
	}

	shom := strings.TrimSpace(machineDigits(strings.TrimSpace(draft.ShomChelle)))
	hambaft := strings.TrimSpace(machineDigits(strings.TrimSpace(draft.Hambaft)))
	missing := make([]string, 0, 7)
	if shom == "" {
		missing = append(missing, "شماره چله")
	}
	if draft.NakhID <= 0 {
		missing = append(missing, "نوع نخ")
	}
	if !finiteSalonNumber(draft.Weight) || draft.Weight <= 0 {
		missing = append(missing, "وزن چله")
	}
	if draft.PichID <= 0 {
		missing = append(missing, "چله‌پیچ")
	}
	if draft.MoshID <= 0 {
		missing = append(missing, "مشتری / مالک")
	}
	if hambaft == "" {
		missing = append(missing, "هم‌بافت چله")
	}
	if draft.KodNavardID <= 0 {
		missing = append(missing, "نورد")
	}
	if len(missing) > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "DRAFT_INCOMPLETE",
			Message:    "برای بررسی چله این موارد را کامل کن: " + supervisorMissingList(missing) + ".",
			NextAction: &supervisorNext{Tab: "chelle", Label: "تکمیل فرم چله", Field: "form"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	nakhName, nakhErr := a.nameByID("nakh_name", "id_nakh_name", "name_nakh_name", draft.NakhID)
	pichName, pichErr := a.nameByID("chellepich", "id_chellepich", "name_chellepich", draft.PichID)
	moshName, moshErr := a.nameByID("mosh_name", "id_mosh_name", "name_mosh", draft.MoshID)
	beamCode, beamErr := a.nameByID("kod_navard", "id_kod_navard", "kod_kod_navard", draft.KodNavardID)
	if errors.Is(nakhErr, sql.ErrNoRows) || errors.Is(pichErr, sql.ErrNoRows) ||
		errors.Is(moshErr, sql.ErrNoRows) || errors.Is(beamErr, sql.ErrNoRows) {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "DRAFT_INCOMPLETE",
			Message: "یکی از انتخاب‌های پایه (نوع نخ، چله‌پیچ، مشتری یا نورد) دیگر در اطلاعات اولیه معتبر نیست؛ آن را دوباره انتخاب کن.",
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if nakhErr != nil || pichErr != nil || moshErr != nil || beamErr != nil {
		addSupervisorUnknown(&evaluation, "خواندن اطلاعات پایهٔ چله انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	draftEvidence := fmt.Sprintf("fields=complete shom=%s weight=%.3f hambaft=%s nakh_id=%d pich_id=%d mosh_id=%d kod_navard_id=%d",
		shom, draft.Weight, hambaft, draft.NakhID, draft.PichID, draft.MoshID, draft.KodNavardID)
	if editID > 0 {
		draftEvidence = fmt.Sprintf("edit_id=%d exists=true old_shom=%s old_weight=%.3f old_nakh=%s old_pich=%s old_mosh=%s old_hambaft=%s old_beam=%s old_machine=%s ",
			editID, oldShom, oldWeight, oldNakh, oldPich, oldMosh, oldHambaft, oldBeam, oldMachine) + draftEvidence
	}
	setSupervisorStep(&evaluation, "draft_fields", "done", draftEvidence)

	var duplicate int64
	if err := a.queryRow(`SELECT COUNT(*) FROM chelle WHERE LOWER(shom_chelle)=LOWER(?) AND id_chelle<>?`, shom, editID).Scan(&duplicate); err != nil {
		addSupervisorUnknown(&evaluation, "خواندن شماره چله انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if duplicate > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "B-003", Decision: "GUIDE", ReasonCode: "DUPLICATE_CHELLE",
			Message:    "این شمارهٔ چله قبلاً ثبت شده است؛ برای ردیابی درست یک شمارهٔ یکتا وارد کن.",
			NextAction: &supervisorNext{Tab: "chelle", Label: "اصلاح شماره چله", Field: "shom_chelle"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	// saveChelleReturn() only runs its open-exit query when the row is new, its
	// beam or warper changes, or the form sends an explicit exit id. An edit of
	// the same beam/warper keeps the already linked exit and is not rechecked.
	needsBeamCheck := editID == 0 || beamCode != oldBeam || pichName != oldPich || draft.BeamExitID > 0
	if needsBeamCheck {
		query := `SELECT e.id_empty_beam_out ` + chelleReturnableExits + ` AND e.kod_navard=?`
		args := []any{editID, pichName, beamCode}
		if draft.BeamExitID > 0 {
			query += ` AND e.id_empty_beam_out=?`
			args = append(args, draft.BeamExitID)
		}
		var exitID int64
		err := a.queryRow(query+` LIMIT 1`, args...).Scan(&exitID)
		if errors.Is(err, sql.ErrNoRows) {
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "B-001", Decision: "GUIDE", ReasonCode: "OPEN_BEAM_MISSING",
				Message:    fmt.Sprintf("برای نورد %s و چله‌پیچ %s خروج باز و برگشت‌نشده پیدا نشد؛ ابتدا «خروج نورد خالی» را برای همین نورد و چله‌پیچ ثبت کن.", beamCode, pichName),
				NextAction: &supervisorNext{Tab: "empty-beam-out", Label: "ثبت خروج نورد خالی"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		if err != nil {
			addSupervisorUnknown(&evaluation, "خواندن خروج نورد/چله‌پیچ انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		setSupervisorStep(&evaluation, "open_beam", "done", fmt.Sprintf("open_beam_exit=true exit_id=%d", exitID))
	} else {
		setSupervisorStep(&evaluation, "open_beam", "done", "open_beam_exit=linked beam_warper_unchanged=true")
	}

	sent, returned, err := a.supervisorChelleWarperYarnAmounts(pichName, moshName, hambaft, nakhName, editID)
	if err != nil {
		addSupervisorUnknown(&evaluation, "خواندن خروج نخ به چله‌پیچ انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	available := math.Max(sent-returned, 0)
	yarnEvidence := fmt.Sprintf("sent=%.3f returned=%.3f available=%.3f", sent, returned, available)
	if editID > 0 {
		yarnEvidence = fmt.Sprintf("edit_id=%d old_weight=%.3f %s", editID, oldWeight, yarnEvidence)
	}
	if sent <= 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "B-002", Decision: "GUIDE", ReasonCode: "YARN_NOT_SENT",
			Message:    fmt.Sprintf("برای مالک %s، هم‌بافت %s و نخ %s هیچ خروجی به چله‌پیچ %s ثبت نشده است؛ ابتدا خروج نخ به چله‌پیچ را ثبت کن.", moshName, hambaft, nakhName, pichName),
			Numbers:    map[string]float64{"sent": sent, "returned": returned, "available": 0},
			NextAction: &supervisorNext{Tab: "yarn-out", Label: "خروج نخ به چله‌پیچ"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if returned+draft.Weight > sent+0.001 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "B-002", Decision: "GUIDE", ReasonCode: "YARN_BALANCE_SHORTAGE",
			Message:    fmt.Sprintf("وزن چله از مانده نخ نزد چله‌پیچ بیشتر است؛ مانده قابل ثبت %s کیلوگرم و وزن واردشده %s کیلوگرم است.", supervisorFormatKg(available), supervisorFormatKg(draft.Weight)),
			Numbers:    map[string]float64{"sent": sent, "returned": returned, "available": available, "requested": draft.Weight},
			NextAction: &supervisorNext{Tab: "yarn-out", Label: "بازبینی خروج نخ و مانده چله‌پیچ"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	// Reducing a chelle's weight must not go below the warp already consumed or
	// recorded as waste. This is the handler's 409 guard, read on the old
	// machine/shom row values with the read-only stock query.
	if editID > 0 && draft.Weight < oldWeight-salonWeftEpsilon {
		stock, err := a.readSalonMaterialStock(nil, oldMachine, editID, oldShom)
		if err != nil {
			addSupervisorUnknown(&evaluation, "خواندن مصرف تار و ضایعات ثبت‌شدهٔ این چله انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		reduction := oldWeight - draft.Weight
		availableReduction := math.Max(stock.warpBalance, 0)
		if reduction > availableReduction+salonWeftEpsilon {
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "B-002", Decision: "GUIDE", ReasonCode: "WARP_STOCK_SHORTAGE",
				Message: fmt.Sprintf("وزن چله را نمی‌توان به کمتر از تار مصرف‌شده و ضایعات ثبت‌شده کاهش داد؛ وزن فعلی %s کیلوگرم، وزن جدید %s کیلوگرم و مانده قابل کاهش %s کیلوگرم است.", supervisorFormatKg(oldWeight), supervisorFormatKg(draft.Weight), supervisorFormatKg(availableReduction)),
				Numbers: map[string]float64{
					"edit_id": float64(editID), "old_weight": oldWeight, "weight": draft.Weight,
					"reduction": reduction, "available": availableReduction,
					"warp_balance": stock.warpBalance, "warp_used": stock.warpUsed, "warp_waste": stock.warpWaste,
				},
				NextAction: &supervisorNext{Tab: "chelle", Label: "بازبینی وزن چله و مصرف تار", Field: "weight"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		yarnEvidence += fmt.Sprintf(" warp_balance=%.3f weight=%.3f reduction=%.3f", stock.warpBalance, draft.Weight, reduction)
	}
	setSupervisorStep(&evaluation, "yarn_balance", "done", yarnEvidence)
	finishSupervisorEvaluation(&evaluation)
	return evaluation
}

// supervisorChelleWarperYarnAmounts repeats the two aggregate queries
// warperYarnAmounts() runs for chelle() but surfaces read errors so the coach
// can return G-002 instead of treating a failed read as zero sent yarn. It only
// SELECTs.
func (a *app) supervisorChelleWarperYarnAmounts(warper, owner, hambaft, yarn string, excludeChelleID int64) (float64, float64, error) {
	var sent, returned float64
	if err := a.queryRow(`SELECT COALESCE(SUM(ABS(w_vor_nakh_khor)),0) FROM nakh_khor
		WHERE moshname_nakh_khor=? AND hambaft_nakh_khor=? AND nakh_name_nakh_khor=?
		AND COALESCE(destination_type_nakh_khor,'warper')='warper'
		AND COALESCE(NULLIF(owner_mosh_nakh_khor,''),moshname_nakh_khor)=?`,
		warper, hambaft, yarn, owner).Scan(&sent); err != nil {
		return 0, 0, err
	}
	if err := a.queryRow(`SELECT COALESCE(SUM(w_chelle),0) FROM chelle
		WHERE pich_chelle=? AND mosh_chelle=? AND hambaft_chelle=? AND nakh_chelle=? AND id_chelle<>?`,
		warper, owner, hambaft, yarn, excludeChelleID).Scan(&returned); err != nil {
		return 0, 0, err
	}
	return sent, returned, nil
}

// evaluateSupervisorChelleDelete is the read-only delete preflight for the
// chelle form (W-B02). chelleByID() takes the URL id, opens a transaction and
// runs one EXISTS guard over salon, nakh_salon, production_waste and gere: a
// chelle referenced by any of them is refused with 409. Only after that guard
// passes does it DELETE offline_weft_reservations, chelle_formul and the
// chelle row itself.
//
// This evaluator mirrors that guard with SELECTs only:
//   - the target row is read and a missing target is GUIDE E-002 (NOT_FOUND);
//   - the handler's exact reference predicate is evaluated, including the
//     legacy shom fallback for salon/nakh_salon/production_waste (gere has no
//     shom fallback);
//   - a referenced target is GUIDE B-004 (USED_BY_MATERIAL_FLOW) and nothing
//     after the guard is treated as verified;
//   - for an allowed delete the evidence and summary describe what the handler
//     would do: the rows it cleans up, the warper "returned" yarn that drops
//     by this chelle's weight (so the available yarn rises), and the returned
//     empty-beam exits that become open again because this chelle was their
//     only returning row. None of those rows are written here.
//
// Any read error becomes UNKNOWN G-002. Only SELECTs run inside a read-only
// transaction: this never calls chelleByID() or any INSERT/UPDATE/DELETE, and
// the final delete remains the user's confirmed action checked again by the
// handler.
func (a *app) evaluateSupervisorChelleDelete(graph *supervisorgraph.Graph, draft supervisorChelleDraft) supervisorEvaluation {
	targetID := draft.ID
	if targetID <= 0 {
		targetID = draft.EditingID
	}
	evaluation, _ := newSupervisorCoachEvaluation(graph, "chelle", "production_chelle.delete")
	if targetID <= 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "NOT_FOUND",
			Message:    "شناسهٔ چله برای حذف مشخص نیست؛ چلهٔ موجود را از فهرست چله‌ها انتخاب کن و دوباره تلاش کن.",
			NextAction: &supervisorNext{Tab: "chelle", Label: "انتخاب چله برای حذف", Field: "id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	tx, err := a.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		addSupervisorUnknown(&evaluation, "آماده‌سازی خواندن چلهٔ در حال حذف انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	defer tx.Rollback()

	var shom, nakh, pich, mosh, hambaft, beam, machine string
	var weight float64
	err = txQueryRow(a.dialect, tx, `SELECT COALESCE(shom_chelle,''), COALESCE(w_chelle,0),
		COALESCE(nakh_chelle,''), COALESCE(pich_chelle,''), COALESCE(mosh_chelle,''),
		COALESCE(hambaft_chelle,''), COALESCE(codnavard_chelle,''), COALESCE(machin_chelle,'')
		FROM chelle WHERE id_chelle=?`, targetID).
		Scan(&shom, &weight, &nakh, &pich, &mosh, &hambaft, &beam, &machine)
	switch {
	case err == nil:
	case errors.Is(err, sql.ErrNoRows):
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "NOT_FOUND",
			Message: fmt.Sprintf("چلهٔ در حال حذف با شناسهٔ %d پیدا نشد؛ احتمالاً قبلاً حذف شده است. صفحه را تازه‌سازی کن و چلهٔ موجود را دوباره برای حذف انتخاب کن.", targetID),
			Numbers: map[string]float64{
				"id": float64(targetID), "edit_id": float64(targetID), "delete_id": float64(targetID),
			},
			NextAction: &supervisorNext{Tab: "chelle", Label: "تازه‌سازی فهرست چله‌ها", Field: "id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	default:
		addSupervisorUnknown(&evaluation, "خواندن چلهٔ در حال حذف انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	setSupervisorStep(&evaluation, "draft_fields", "done",
		fmt.Sprintf("delete=true edit_id=%d exists=true handler=chelleByID shom=%s weight=%.3f nakh=%s pich=%s mosh=%s hambaft=%s beam=%s machine=%s",
			targetID, shom, weight, nakh, pich, mosh, hambaft, beam, machine))

	// Exact guard from chelleByID(): a chelle referenced by salon, nakh_salon,
	// production_waste (by id, or by shom when the stored id is 0/NULL) or gere
	// (by id only) is refused with 409.
	var referenced bool
	err = txQueryRow(a.dialect, tx, `SELECT EXISTS(SELECT 1 FROM chelle c WHERE c.id_chelle=? AND (
		EXISTS(SELECT 1 FROM salon s WHERE s.chelle_id_salon=c.id_chelle OR (COALESCE(s.chelle_id_salon,0)=0 AND s.shom_chelle_salon=c.shom_chelle))
		OR EXISTS(SELECT 1 FROM nakh_salon n WHERE n.chelle_id_nakh_salon=c.id_chelle OR (COALESCE(n.chelle_id_nakh_salon,0)=0 AND n.shom_chelle_nakh_salon=c.shom_chelle))
		OR EXISTS(SELECT 1 FROM production_waste w WHERE w.chelle_id_waste=c.id_chelle OR (COALESCE(w.chelle_id_waste,0)=0 AND w.shom_chelle=c.shom_chelle))
		OR EXISTS(SELECT 1 FROM gere g WHERE g.chelle_id_gere=c.id_chelle)))`, targetID).Scan(&referenced)
	if err != nil {
		addSupervisorUnknown(&evaluation, "خواندن وابستگی‌های ثبت‌شدهٔ چله برای بررسی حذف انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	var salonRefs, nakhRefs, wasteRefs, gereRefs int64
	for _, ref := range []struct {
		count *int64
		query string
	}{
		{&salonRefs, `SELECT COUNT(*) FROM salon s JOIN chelle c ON c.id_chelle=?
			WHERE s.chelle_id_salon=c.id_chelle OR (COALESCE(s.chelle_id_salon,0)=0 AND s.shom_chelle_salon=c.shom_chelle)`},
		{&nakhRefs, `SELECT COUNT(*) FROM nakh_salon n JOIN chelle c ON c.id_chelle=?
			WHERE n.chelle_id_nakh_salon=c.id_chelle OR (COALESCE(n.chelle_id_nakh_salon,0)=0 AND n.shom_chelle_nakh_salon=c.shom_chelle)`},
		{&wasteRefs, `SELECT COUNT(*) FROM production_waste w JOIN chelle c ON c.id_chelle=?
			WHERE w.chelle_id_waste=c.id_chelle OR (COALESCE(w.chelle_id_waste,0)=0 AND w.shom_chelle=c.shom_chelle)`},
		{&gereRefs, `SELECT COUNT(*) FROM gere g JOIN chelle c ON c.id_chelle=? WHERE g.chelle_id_gere=c.id_chelle`},
	} {
		if err := txQueryRow(a.dialect, tx, ref.query, targetID).Scan(ref.count); err != nil {
			addSupervisorUnknown(&evaluation, "خواندن ارجاع‌های ثبت‌شدهٔ چله برای بررسی حذف انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
	}
	referenceBreakdown := fmt.Sprintf("سالن=%d، نخ سالن=%d، ضایعات=%d، گره=%d", salonRefs, nakhRefs, wasteRefs, gereRefs)
	referenceEvidence := fmt.Sprintf("salon=%d nakh_salon=%d production_waste=%d gere=%d", salonRefs, nakhRefs, wasteRefs, gereRefs)

	if referenced {
		setSupervisorStep(&evaluation, "open_beam", "remaining",
			fmt.Sprintf("delete=true edit_id=%d dependency_guard=blocked blocked=true referenced=true %s handler=chelleByID handler_status=409",
				targetID, referenceEvidence))
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "B-004", Decision: "GUIDE", ReasonCode: "USED_BY_MATERIAL_FLOW",
			Message: fmt.Sprintf("این چله در گردش مواد، تولید یا ضایعات ثبت‌شده استفاده شده و قابل حذف نیست: ارجاع‌های ثبت‌شده %s است. handler حذف چله (chelleByID) این حذف را با 409 رد می‌کند؛ ابتدا این ارجاع‌ها را بررسی یا اصلاح کن یا چلهٔ دیگری را برای حذف انتخاب کن.", referenceBreakdown),
			Numbers: map[string]float64{
				"id": float64(targetID), "edit_id": float64(targetID), "delete_id": float64(targetID),
				"salon_refs": float64(salonRefs), "nakh_salon_refs": float64(nakhRefs),
				"production_waste_refs": float64(wasteRefs), "gere_refs": float64(gereRefs),
				"references": float64(salonRefs + nakhRefs + wasteRefs + gereRefs),
			},
			NextAction: &supervisorNext{Tab: "chelle", Label: "بازبینی ارجاع‌های چله در سالن، نخ سالن، ضایعات و گره", Field: "id"},
		})
		finishSupervisorEvaluation(&evaluation)
		evaluation.Summary = fmt.Sprintf("پیش‌بررسی حذف چله شمارهٔ %d (%s): رکورد در chelle وجود دارد، اما handler حذف چله (chelleByID) این حذف را با 409 رد می‌کند، زیرا این چله در گردش مواد، تولید یا ضایعات ثبت‌شده استفاده شده است. ارجاع‌های ثبت‌شده: %s. تا این ارجاع‌ها بررسی یا اصلاح نشوند، چله قابل حذف نیست؛ جوجو فقط می‌خواند و چیزی تغییر نمی‌دهد.", targetID, shom, referenceBreakdown)
		return evaluation
	}
	setSupervisorStep(&evaluation, "open_beam", "done",
		fmt.Sprintf("delete=true edit_id=%d dependency_guard=passed referenced=false %s handler=chelleByID",
			targetID, referenceEvidence))

	// The handler cleans these two tables up before deleting the chelle row.
	// Count them for the evidence; deleting them is the handler's job.
	var reservationRows, formulaRows int64
	if err := txQueryRow(a.dialect, tx, `SELECT COUNT(*) FROM offline_weft_reservations WHERE chelle_id=?`, targetID).
		Scan(&reservationRows); err != nil {
		addSupervisorUnknown(&evaluation, "خواندن رزروهای نخ آفلاین مرتبط با چلهٔ در حال حذف انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if err := txQueryRow(a.dialect, tx, `SELECT COUNT(*) FROM chelle_formul WHERE chelle_id=?`, targetID).
		Scan(&formulaRows); err != nil {
		addSupervisorUnknown(&evaluation, "خواندن فرمول‌های مرتبط با چلهٔ در حال حذف انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	// Beam effect: an empty_beam_out row is "returned" when a chelle matches
	// emptyBeamReturnMatch. Count the exits this chelle returns, and those that
	// have no other returning chelle and would therefore be open again after
	// this delete. The handler never writes empty_beam_out: the status is
	// derived from the surviving chelle rows.
	var returnedBeamExits, reopenedBeamExits int64
	if err := txQueryRow(a.dialect, tx, `SELECT COUNT(*) FROM empty_beam_out e
		WHERE EXISTS (SELECT 1 FROM chelle c WHERE c.id_chelle=? AND `+emptyBeamReturnMatch+`)`, targetID).
		Scan(&returnedBeamExits); err != nil {
		addSupervisorUnknown(&evaluation, "خواندن خروج‌های نورد خالیِ برگشتی این چله برای بررسی حذف انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if err := txQueryRow(a.dialect, tx, `SELECT COUNT(*) FROM empty_beam_out e
		WHERE EXISTS (SELECT 1 FROM chelle c WHERE c.id_chelle=? AND `+emptyBeamReturnMatch+`)
		  AND NOT EXISTS (SELECT 1 FROM chelle c WHERE c.id_chelle<>? AND `+emptyBeamReturnMatch+`)`,
		targetID, targetID).Scan(&reopenedBeamExits); err != nil {
		addSupervisorUnknown(&evaluation, "خواندن خروج‌های نورد خالیِ بازشدنی این چله برای بررسی حذف انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	stillReturnedBeamExits := returnedBeamExits - reopenedBeamExits

	// Yarn effect: the same two aggregates warperYarnAmounts() runs for
	// chelle(). returnedBefore includes every chelle of this
	// (warper, owner, hambaft, yarn) bucket; returnedAfter is what survives the
	// delete. The difference is this row's contribution, so available yarn
	// (sent-returned, clamped at 0 like the chelle create/update coach) rises
	// by that much.
	var sent, returnedBefore, returnedAfter float64
	if err := txQueryRow(a.dialect, tx, `SELECT COALESCE(SUM(ABS(w_vor_nakh_khor)),0) FROM nakh_khor
		WHERE moshname_nakh_khor=? AND hambaft_nakh_khor=? AND nakh_name_nakh_khor=?
		AND COALESCE(destination_type_nakh_khor,'warper')='warper'
		AND COALESCE(NULLIF(owner_mosh_nakh_khor,''),moshname_nakh_khor)=?`,
		pich, hambaft, nakh, mosh).Scan(&sent); err != nil {
		addSupervisorUnknown(&evaluation, "خواندن خروج نخ به چله‌پیچ برای بررسی حذف چله انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if err := txQueryRow(a.dialect, tx, `SELECT COALESCE(SUM(w_chelle),0) FROM chelle
		WHERE pich_chelle=? AND mosh_chelle=? AND hambaft_chelle=? AND nakh_chelle=?`,
		pich, mosh, hambaft, nakh).Scan(&returnedBefore); err != nil {
		addSupervisorUnknown(&evaluation, "خواندن چله‌های برگشتی نزد چله‌پیچ برای بررسی حذف انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if err := txQueryRow(a.dialect, tx, `SELECT COALESCE(SUM(w_chelle),0) FROM chelle
		WHERE pich_chelle=? AND mosh_chelle=? AND hambaft_chelle=? AND nakh_chelle=? AND id_chelle<>?`,
		pich, mosh, hambaft, nakh, targetID).Scan(&returnedAfter); err != nil {
		addSupervisorUnknown(&evaluation, "خواندن چله‌های برگشتیِ باقی‌مانده برای بررسی حذف انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	availableBefore := math.Max(sent-returnedBefore, 0)
	availableAfter := math.Max(sent-returnedAfter, 0)
	targetReturned := returnedBefore - returnedAfter
	if targetReturned < 0 {
		targetReturned = 0
	}

	setSupervisorStep(&evaluation, "yarn_balance", "done",
		fmt.Sprintf("delete=true edit_id=%d cleanup_offline_weft_reservations=%d cleanup_chelle_formul=%d returned_beam_exits=%d reopened_beam_exits=%d still_returned_beam_exits=%d sent=%.3f returned_before=%.3f returned_after=%.3f available_before=%.3f available_after=%.3f",
			targetID, reservationRows, formulaRows, returnedBeamExits, reopenedBeamExits, stillReturnedBeamExits,
			sent, returnedBefore, returnedAfter, availableBefore, availableAfter))

	finishSupervisorEvaluation(&evaluation)
	setSupervisorStep(&evaluation, "ready", "current",
		fmt.Sprintf("delete=true edit_id=%d final_delete=user_confirmed handler_final_check=chelleByID awaits_handler=true; coach_deleted=false", targetID))

	beamEffect := "این چله با هیچ خروج نورد خالیِ برگشتی منطبق نیست، پس وضعیت برگشت نورد تغییر نمی‌کند. "
	if returnedBeamExits > 0 {
		beamEffect = fmt.Sprintf("اثر بر نورد: این چله با %d خروج نورد خالیِ برگشتی منطبق است؛ پس از حذف، %d خروج دوباره باز (در انتظار برگشت) می‌شود و %d خروج همچنان با چله‌های دیگر برگشته می‌ماند. handler رکورد empty_beam_out را تغییر نمی‌دهد و وضعیت برگشت از چله‌های باقی‌مانده مشتق می‌شود. ",
			returnedBeamExits, reopenedBeamExits, stillReturnedBeamExits)
	}
	evaluation.Summary = fmt.Sprintf("پیش‌بررسی حذف چله شمارهٔ %d (%s): رکورد در chelle وجود دارد؛ وزن %.3f کیلوگرم، چله‌پیچ %s، مالک %s، هم‌بافت %s، نوع نخ %s و نورد %s است. گارد وابستگی handler (chelleByID) با بررسی salon، nakh_salon، production_waste و gere هیچ ارجاعی پیدا نکرد (%s)، پس handler حذف را می‌پذیرد و %d ردیف offline_weft_reservations، %d ردیف chelle_formul و خود ردیف chelle را حذف می‌کند. اثر بر نخ برگشتی: جمع چله‌های برگشتی نزد چله‌پیچ برای همین مالک، هم‌بافت و نوع نخ از %.3f به %.3f کیلوگرم کاهش می‌یابد (سهم این چله %.3f کیلوگرم) و مانده قابل ثبت نخ از %.3f به %.3f کیلوگرم می‌رسد. %sحذف نهایی فقط با تأیید خود کاربر و بررسی نهایی همان handler انجام می‌شود؛ جوجو فقط می‌خواند و چیزی حذف نمی‌کند.",
		targetID, shom, weight, pich, mosh, hambaft, nakh, beam, referenceBreakdown,
		reservationRows, formulaRows, returnedBefore, returnedAfter, targetReturned, availableBefore, availableAfter, beamEffect)
	return evaluation
}
