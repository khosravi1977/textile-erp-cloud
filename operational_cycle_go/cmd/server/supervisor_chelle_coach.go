package main

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"

	"textile-operational-cycle/internal/supervisorgraph"
)

// supervisorChelleDraft mirrors the fields the chelle form sends for pre-save
// guidance. The coach only reads this draft; it never forwards it to chelle()
// and never inserts or updates a chelle row.
type supervisorChelleDraft struct {
	ID          int64   `json:"id"`
	EditingID   int64   `json:"editing_id"`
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
func (a *app) evaluateSupervisorChelle(graph *supervisorgraph.Graph, draft supervisorChelleDraft) supervisorEvaluation {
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
