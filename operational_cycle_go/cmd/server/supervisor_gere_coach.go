package main

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"textile-operational-cycle/internal/supervisorgraph"
)

type supervisorGereDraft struct {
	ID        int64  `json:"id"`
	EditingID int64  `json:"editing_id"`
	GerezanID int64  `json:"gerezan_id"`
	ChelleID  int64  `json:"chelle_id"`
	Machine   string `json:"machine"`
	Delete    bool   `json:"delete"`
}

// evaluateSupervisorGere is read-only pre-save guidance for W-C01. It mirrors
// the checks gere() runs for a new or edited knot record: a valid positive
// machine number, an existing gerezan, an existing chelle, a chelle that is
// not active on another machine, and the one-machine-per-chelle assignment
// history (gere_assignment.go). A same-machine duplicate is only a WARN.
//
// Editing (id or editing_id > 0) uses the same field rules and first checks
// that the gere row gere() would UPDATE still exists. The handler switches to
// its UPDATE branch on id > 0 and reads only `id` from the POST body;
// editing_id is the draft-only marker the form bridge may send, so id is the
// target and editing_id is only a fallback when id is absent. A missing row is
// GUIDE E-002 (NOT_FOUND) and every read error becomes G-002 UNKNOWN.
//
// The update path is mirrored read-only. gere() reads the old chelle and old
// machine of the row, allows the active-machine conflict only when the edited
// row already references the requested chelle (oldChelleID == chelleID), and
// validateGereAssignmentTx excludes the edited row (id_gere<>gereID) from the
// history. For an in-place edit that keeps both chelle and machine it also
// skips other legacy rows tied to another machine (unchangedLegacyEdit);
// changing the chelle or machine loses that exemption. The same-machine
// duplicate warning counts only the other rows, so editing the only row for a
// chelle/machine does not warn. Reassignment is not forbidden by the handler;
// it is guided by the same active-machine and history checks. The request has
// no status field: the handler always writes name/shom/machine/tarikh/
// chelle_id and activates the latest chelle, none of which this evaluator
// performs. Only SELECTs run; nothing is written.
//
// When Delete is true the evaluator runs the read-only delete preflight in
// evaluateSupervisorGereDelete instead: only the target id (id, or editing_id
// as the form-bridge fallback) matters, and the create/update field checks do
// not apply.
func (a *app) evaluateSupervisorGere(graph *supervisorgraph.Graph, draft supervisorGereDraft) supervisorEvaluation {
	if draft.Delete {
		return a.evaluateSupervisorGereDelete(graph, draft)
	}
	editID := draft.ID
	if editID <= 0 {
		editID = draft.EditingID
	}
	operation := "production_gere.create"
	if editID > 0 {
		operation = "production_gere.update"
	}
	evaluation, _ := newSupervisorCoachEvaluation(graph, "gere", operation)

	var oldMachine string
	var oldChelleID int64
	if editID > 0 {
		// gere() silently affects no row for a missing id; guide the stale
		// edit target explicitly before checking the draft fields. These are
		// the two old values its assignment guard reads.
		err := a.queryRow(`SELECT COALESCE(chelle_id_gere,0),COALESCE(machin_gere,'') FROM gere WHERE id_gere=?`, editID).Scan(&oldChelleID, &oldMachine)
		switch {
		case err == nil:
		case errors.Is(err, sql.ErrNoRows):
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-002", Decision: "GUIDE", ReasonCode: "NOT_FOUND",
				Message:    fmt.Sprintf("رکورد گره در حال ویرایش با شناسهٔ %d پیدا نشد؛ احتمالاً قبلاً حذف شده است. صفحه را تازه‌سازی کن و رکورد موجود را دوباره برای ویرایش انتخاب کن.", editID),
				Numbers:    map[string]float64{"edit_id": float64(editID)},
				NextAction: &supervisorNext{Tab: "gere", Label: "تازه‌سازی فهرست گره", Field: "id"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		default:
			addSupervisorUnknown(&evaluation, "خواندن رکورد گره در حال ویرایش انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
	}

	machine, machineErr := canonicalMachineNumber(draft.Machine)
	missing := make([]string, 0, 3)
	if draft.GerezanID <= 0 {
		missing = append(missing, "گره‌زن")
	}
	if draft.ChelleID <= 0 {
		missing = append(missing, "چله")
	}
	if strings.TrimSpace(draft.Machine) == "" || strings.TrimSpace(machine) == "" {
		missing = append(missing, "شماره ماشین")
	}
	if len(missing) > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "DRAFT_INCOMPLETE",
			Message:    "برای بررسی گره این موارد را کامل کن: " + supervisorMissingList(missing) + ".",
			NextAction: &supervisorNext{Tab: "gere", Label: "تکمیل فرم گره", Field: "form"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if machineErr != nil {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_MACHINE",
			Message:    "شماره ماشین معتبر نیست؛ آن را مانند شماره ماشین‌های همین سالن وارد کن.",
			NextAction: &supervisorNext{Tab: "gere", Label: "اصلاح شماره ماشین", Field: "machine"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if _, err := a.nameByID("gerezan", "id_gerezan", "name_gerezan", draft.GerezanID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_GEREZAN",
				Message: "گره‌زن انتخاب‌شده در اطلاعات اولیه پیدا نشد.",
			})
		} else {
			addSupervisorUnknown(&evaluation, "خواندن اطلاعات گره‌زن انجام نشد؛ نتیجه نامعلوم است.")
		}
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	var shom, activeMachine string
	if err := a.queryRow(`SELECT COALESCE(shom_chelle,''),COALESCE(machin_chelle,'') FROM chelle WHERE id_chelle=?`, draft.ChelleID).Scan(&shom, &activeMachine); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_CHELLE",
				Message: "چلهٔ انتخاب‌شده معتبر نیست؛ آن را دوباره از فهرست انتخاب کن.",
			})
		} else {
			addSupervisorUnknown(&evaluation, "خواندن چلهٔ انتخاب‌شده انجام نشد؛ نتیجه نامعلوم است.")
		}
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	draftEvidence := "fields=complete"
	if editID > 0 {
		draftEvidence = fmt.Sprintf("edit_id=%d exists=true old_chelle_id=%d old_machine=%s %s", editID, oldChelleID, canonicalGereMachine(oldMachine), draftEvidence)
	}
	setSupervisorStep(&evaluation, "draft_fields", "done", draftEvidence)
	activeMachine = normalizeStoredMachine(activeMachine)
	unchangedChelle := editID > 0 && oldChelleID == draft.ChelleID
	if activeMachine != "" && !sameGereMachine(activeMachine, machine) && !unchangedChelle {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "C-001", Decision: "GUIDE", ReasonCode: "CHELLE_ACTIVE_ON_ANOTHER_MACHINE",
			Message: fmt.Sprintf("این چله هم‌اکنون روی ماشین %s فعال است و نمی‌توان آن را روی ماشین %s گره زد.", canonicalGereMachine(activeMachine), machine),
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	rows, err := a.query(`SELECT COALESCE(g.machin_gere,''), COALESCE(g.shom_chelle_gere,''), COALESCE(g.chelle_id_gere,0)
		FROM gere g WHERE g.id_gere<>? AND (COALESCE(g.chelle_id_gere,0)=? OR (COALESCE(g.chelle_id_gere,0)=0 AND LOWER(TRIM(COALESCE(g.shom_chelle_gere,'')))<>'' AND LOWER(TRIM(g.shom_chelle_gere))=LOWER(TRIM(?))))`, editID, draft.ChelleID, shom)
	if err != nil {
		addSupervisorUnknown(&evaluation, "خواندن سابقهٔ گره انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	defer rows.Close()
	sameMachineCount := 0
	// validateGereAssignmentTx only exempts other-machine history when an
	// existing row is edited in place (chelle and machine both unchanged).
	unchangedLegacyEdit := editID > 0 && oldChelleID == draft.ChelleID && sameGereMachine(oldMachine, machine)
	for rows.Next() {
		var rowMachine, rowShom string
		var rowChelleID int64
		if err := rows.Scan(&rowMachine, &rowShom, &rowChelleID); err != nil {
			addSupervisorUnknown(&evaluation, "خواندن سابقهٔ گره انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		if rowChelleID != draft.ChelleID && !sameText(rowShom, shom) {
			continue
		}
		rowMachine = strings.TrimSpace(rowMachine)
		if rowMachine == "" {
			continue
		}
		if sameGereMachine(rowMachine, machine) {
			sameMachineCount++
			continue
		}
		if unchangedLegacyEdit {
			continue
		}
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "B-008", Decision: "GUIDE", ReasonCode: "CHELLE_HISTORICAL_OTHER_MACHINE",
			Message: fmt.Sprintf("این چله قبلاً روی ماشین %s گره خورده و نمی‌توان آن را روی ماشین %s گره زد.", canonicalGereMachine(rowMachine), machine),
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if err := rows.Err(); err != nil {
		addSupervisorUnknown(&evaluation, "خواندن سابقهٔ گره انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	setSupervisorStep(&evaluation, "assignment_valid", "done", "machine_assignment=valid")
	if sameMachineCount > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "C-002", Decision: "WARN", ReasonCode: "DUPLICATE_SAME_MACHINE",
			Message: fmt.Sprintf("برای همین چله روی ماشین %s از قبل %d رکورد گره وجود دارد؛ اگر قصد اصلاح داری رکورد موجود را ویرایش کن، نه ثبت دوباره.", machine, sameMachineCount),
		})
	} else {
		setSupervisorStep(&evaluation, "duplicate_warning", "done", "same_machine_records=0")
	}
	finishSupervisorEvaluation(&evaluation)
	return evaluation
}

// evaluateSupervisorGereDelete is the read-only delete preflight for the gere
// form (W-C01). gereByID() reads the target row's machine, deletes the row and
// then calls activateLatestChelleForMachineTx(tx, machine, 0), which clears the
// active chelle of that machine and reactivates the latest remaining gere
// assignment for the machine (if one is still available). The handler has no
// existence check, no status check and no dependency guard on salon,
// nakh_salon or chelle rows: deleting a gere row leaves those rows in place.
// This evaluator therefore never blocks a delete the handler would accept. It
// verifies that the target row exists and predicts which chelle the handler's
// recalculation would activate, so the user sees the side effect before
// confirming.
//
// A missing target (or a draft without a target id) is GUIDE E-002
// (NOT_FOUND). Any read error is UNKNOWN G-002. Only SELECTs run: this never
// calls gereByID() and never INSERTs, UPDATEs or DELETEs a row; the final
// delete stays the user's confirmed action checked again by the handler.
func (a *app) evaluateSupervisorGereDelete(graph *supervisorgraph.Graph, draft supervisorGereDraft) supervisorEvaluation {
	// gereByID() takes the target only from the URL id; draft.ID is its direct
	// counterpart and editing_id is the form-bridge fallback. Prefer id, like
	// the update branch, and fall back to editing_id only when absent.
	targetID := draft.ID
	if targetID <= 0 {
		targetID = draft.EditingID
	}
	evaluation, _ := newSupervisorCoachEvaluation(graph, "gere", "production_gere.delete")
	if targetID <= 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "NOT_FOUND",
			Message:    "شناسهٔ رکورد گره برای حذف مشخص نیست؛ رکورد موجود را از فهرست گره انتخاب کن و دوباره تلاش کن.",
			NextAction: &supervisorNext{Tab: "gere", Label: "انتخاب رکورد گره برای حذف", Field: "id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	var machine, name, shom, date string
	var chelleID int64
	err := a.queryRow(`SELECT COALESCE(machin_gere,''), COALESCE(chelle_id_gere,0),
		COALESCE(name_gere,''), COALESCE(shom_chelle_gere,''), COALESCE(tarikh_gere,'')
		FROM gere WHERE id_gere=?`, targetID).Scan(&machine, &chelleID, &name, &shom, &date)
	switch {
	case err == nil:
	case errors.Is(err, sql.ErrNoRows):
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "NOT_FOUND",
			Message:    fmt.Sprintf("رکورد گره در حال حذف با شناسهٔ %d پیدا نشد؛ احتمالاً قبلاً حذف شده است. صفحه را تازه‌سازی کن و رکورد موجود را دوباره برای حذف انتخاب کن.", targetID),
			Numbers:    map[string]float64{"edit_id": float64(targetID), "id": float64(targetID)},
			NextAction: &supervisorNext{Tab: "gere", Label: "تازه‌سازی فهرست گره", Field: "id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	default:
		addSupervisorUnknown(&evaluation, "خواندن رکورد گره در حال حذف انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	setSupervisorStep(&evaluation, "draft_fields", "done",
		fmt.Sprintf("delete=true edit_id=%d exists=true handler=gereByID machine=%s chelle_id=%d date=%s name=%s shom=%s",
			targetID, machine, chelleID, date, name, shom))

	machine = strings.TrimSpace(machine)
	nextChelleID := int64(0)
	nextShom := ""
	reactivation := "machine_empty=skip"
	if machine != "" {
		// Mirror the candidate activateLatestChelleForMachineTx(tx, machine, 0)
		// selects after DELETE FROM gere: the latest remaining gere for the same
		// machine whose chelle is currently free (or already on this machine).
		// The old row is excluded because the handler deletes it first.
		err = a.queryRow(`SELECT g.chelle_id_gere, COALESCE(c.shom_chelle,'')
			FROM gere g JOIN chelle c ON c.id_chelle=g.chelle_id_gere
			WHERE g.machin_gere=? AND g.id_gere<>? AND COALESCE(g.chelle_id_gere,0)>0
			  AND COALESCE(c.machin_chelle,'') IN ('',?)
			ORDER BY COALESCE(g.tarikh_gere,'') DESC, g.id_gere DESC LIMIT 1`, machine, targetID, machine).Scan(&nextChelleID, &nextShom)
		switch {
		case err == nil:
			reactivation = fmt.Sprintf("machine=%s active_chelle_after=%d shom_chelle=%s", machine, nextChelleID, nextShom)
		case errors.Is(err, sql.ErrNoRows):
			nextChelleID = 0
			reactivation = fmt.Sprintf("machine=%s active_chelle_after=none", machine)
		default:
			addSupervisorUnknown(&evaluation, "خواندن چلهٔ جایگزین برای بازمحاسبهٔ ماشین پس از حذف گره انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
	}
	setSupervisorStep(&evaluation, "assignment_valid", "done",
		fmt.Sprintf("delete=true edit_id=%d handler_dependency_guard=none handler_recalculates_active_chelle=activateLatestChelleForMachineTx %s",
			targetID, reactivation))
	setSupervisorStep(&evaluation, "duplicate_warning", "done",
		fmt.Sprintf("delete=true edit_id=%d duplicate_warning=not_applicable_for_delete", targetID))
	finishSupervisorEvaluation(&evaluation)
	setSupervisorStep(&evaluation, "ready", "current",
		fmt.Sprintf("delete=true edit_id=%d final_delete=user_confirmed handler_final_check=gereByID awaits_handler=true; coach_deleted=false", targetID))

	if machine == "" {
		evaluation.Summary = fmt.Sprintf("پیش‌بررسی حذف گره شمارهٔ %d: رکورد در gere وجود دارد (گره‌زن %s، چله %s). چون ماشین این رکورد خالی است، handler گره (gereByID) فقط همین ردیف را حذف می‌کند و فعال بودن چلهٔ هیچ ماشینی را بازمحاسبه نمی‌کند. handler هیچ گاردی برای ارجاع‌های سالن، نخ سالن یا چلهٔ فعال ندارد و ردیف‌های salon، nakh_salon و chelle را حذف یا تغییر نمی‌دهد. حذف نهایی فقط با تأیید خود کاربر و بررسی نهایی همان handler انجام می‌شود؛ جوجو فقط می‌خواند و چیزی حذف نمی‌کند.",
			targetID, name, shom)
	} else if nextChelleID > 0 {
		evaluation.Summary = fmt.Sprintf("پیش‌بررسی حذف گره شمارهٔ %d: رکورد در gere وجود دارد (گره‌زن %s، چله %s، ماشین %s). handler گره (gereByID) ردیف را حذف می‌کند و سپس فعال بودن چلهٔ ماشین %s را بازمحاسبه می‌کند: بر اساس آخرین گرهٔ باقی‌ماندهٔ همین ماشین، چلهٔ %s (شناسهٔ %d) روی ماشین %s فعال خواهد شد. handler هیچ گاردی برای ارجاع‌های سالن، نخ سالن یا چلهٔ فعال ندارد و ردیف‌های salon، nakh_salon و chelle را حذف نمی‌کند. حذف نهایی فقط با تأیید خود کاربر و بررسی نهایی همان handler انجام می‌شود؛ جوجو فقط می‌خواند و چیزی حذف نمی‌کند.",
			targetID, name, shom, machine, machine, nextShom, nextChelleID, machine)
	} else {
		evaluation.Summary = fmt.Sprintf("پیش‌بررسی حذف گره شمارهٔ %d: رکورد در gere وجود دارد (گره‌زن %s، چله %s، ماشین %s). handler گره (gereByID) ردیف را حذف می‌کند و سپس فعال بودن چلهٔ ماشین %s را بازمحاسبه می‌کند؛ هیچ گرهٔ باقی‌مانده‌ای برای این ماشین با چلهٔ آزاد وجود ندارد، پس چلهٔ فعال این ماشین پاک می‌شود و چله‌ای روی آن فعال نمی‌ماند. handler هیچ گاردی برای ارجاع‌های سالن، نخ سالن یا چلهٔ فعال ندارد و ردیف‌های salon، nakh_salon و chelle را حذف نمی‌کند. حذف نهایی فقط با تأیید خود کاربر و بررسی نهایی همان handler انجام می‌شود؛ جوجو فقط می‌خواند و چیزی حذف نمی‌کند.",
			targetID, name, shom, machine, machine)
	}
	return evaluation
}
