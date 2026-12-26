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
func (a *app) evaluateSupervisorGere(graph *supervisorgraph.Graph, draft supervisorGereDraft) supervisorEvaluation {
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
