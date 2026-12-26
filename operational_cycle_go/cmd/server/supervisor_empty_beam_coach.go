package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"textile-operational-cycle/internal/supervisorgraph"
)

// supervisorEmptyBeamDraft mirrors the fields the empty-beam-out form sends
// for pre-save guidance (W-B01). The coach only reads this draft; it never
// forwards it to emptyBeamOut and never inserts, updates or deletes an
// empty_beam_out row.
type supervisorEmptyBeamDraft struct {
	ID          int64  `json:"id"`
	EditingID   int64  `json:"editing_id"`
	BeamID      int64  `json:"beam_id"`
	WarperID    int64  `json:"warper_id"`
	Description string `json:"description"`
}

// evaluateSupervisorEmptyBeam is read-only pre-save guidance for W-B01. It
// mirrors the checks in emptyBeamOut(): a beam_id and warper_id that exist in
// kod_navard/chellepich, and no still-open empty_beam_out for the selected
// beam. "Open" is derived exactly like emptyBeamPendingMatch: a later chelle
// with the same beam code and warper name, dated at or after the exit and with
// an id greater than chelle_id_at_exit, returns the beam. The description is
// optional.
//
// Editing (id or editing_id > 0) uses the same field and duplicate rules and
// first checks that the empty_beam_out row emptyBeamOut() would UPDATE still
// exists. The handler switches to its UPDATE branch on id > 0 and uses that
// same id to exclude the edited row from the duplicate-open count;
// editing_id is the draft-only marker the form bridge sends, so it is only a
// fallback when id is absent. A missing row is GUIDE E-002 (NOT_FOUND). The
// handler has no separate returned-row edit guard: its only edit-time guard is
// the pending-open duplicate check with the current row excluded, and this
// evaluator mirrors that. Every read error becomes G-002 UNKNOWN; only SELECTs
// run, inside a read-only transaction.
func (a *app) evaluateSupervisorEmptyBeam(graph *supervisorgraph.Graph, draft supervisorEmptyBeamDraft) supervisorEvaluation {
	// emptyBeamOut() switches to its UPDATE branch only on id > 0 and uses id
	// for both the UPDATE and the duplicate-open exclusion. editing_id is the
	// draft-only marker the form bridge sends, so prefer id and fall back to
	// editing_id only when id is absent.
	editID := draft.ID
	if editID <= 0 {
		editID = draft.EditingID
	}
	operation := "empty_beam_out.create"
	if editID > 0 {
		operation = "empty_beam_out.update"
	}
	evaluation, _ := newSupervisorCoachEvaluation(graph, "empty-beam-out", operation)

	var tx *sql.Tx
	if editID > 0 {
		var err error
		tx, err = a.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
		if err != nil {
			addSupervisorUnknown(&evaluation, "آماده‌سازی خواندن اطلاعات نورد و چله‌پیچ انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		defer tx.Rollback()

		// The handler's UPDATE ... WHERE id_empty_beam_out=? would affect no
		// row for a missing id. This SELECT checks the same condition without
		// changing the row.
		var existingID int64
		err = txQueryRow(a.dialect, tx,
			`SELECT id_empty_beam_out FROM empty_beam_out WHERE id_empty_beam_out=?`, editID).Scan(&existingID)
		if errors.Is(err, sql.ErrNoRows) {
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-002", Decision: "GUIDE", ReasonCode: "NOT_FOUND",
				Message:    fmt.Sprintf("رکورد خروج نورد خالی در حال ویرایش با شناسهٔ %d پیدا نشد؛ احتمالاً قبلاً حذف شده است. صفحه را تازه‌سازی کن و رکورد موجود را دوباره برای ویرایش انتخاب کن.", editID),
				Numbers:    map[string]float64{"edit_id": float64(editID)},
				NextAction: &supervisorNext{Tab: "empty-beam-out", Label: "تازه‌سازی فهرست خروج نورد خالی", Field: "id"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		if err != nil {
			addSupervisorUnknown(&evaluation, "خواندن رکورد خروج نورد خالی در حال ویرایش انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
	}

	missing := make([]string, 0, 2)
	if draft.BeamID <= 0 {
		missing = append(missing, "نورد")
	}
	if draft.WarperID <= 0 {
		missing = append(missing, "چله‌پیچ")
	}
	if len(missing) > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "DRAFT_INCOMPLETE",
			Message:    "برای بررسی خروج نورد خالی این موارد را کامل کن: " + supervisorMissingList(missing) + ".",
			NextAction: &supervisorNext{Tab: "empty-beam-out", Label: "تکمیل فرم خروج نورد خالی", Field: "form"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	draftEvidence := fmt.Sprintf("fields=complete beam_id=%d warper_id=%d description=%t",
		draft.BeamID, draft.WarperID, strings.TrimSpace(draft.Description) != "")
	if editID > 0 {
		draftEvidence = fmt.Sprintf("edit_id=%d exists=true ", editID) + draftEvidence
	}
	setSupervisorStep(&evaluation, "draft_fields", "done", draftEvidence)

	if tx == nil {
		var err error
		tx, err = a.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
		if err != nil {
			addSupervisorUnknown(&evaluation, "آماده‌سازی خواندن اطلاعات نورد و چله‌پیچ انجام نشد؛ نتیجه نامعلوم است.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		defer tx.Rollback()
	}

	// Resolve the selected IDs the same way emptyBeamOut() does through
	// nameByID. A missing row (or a blank stored code/name) is an input
	// problem, not an unavailable fact; only real query failures become
	// UNKNOWN.
	var beam string
	err := txQueryRow(a.dialect, tx,
		`SELECT COALESCE(kod_kod_navard,'') FROM kod_navard WHERE id_kod_navard=?`, draft.BeamID).Scan(&beam)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && beam == "") {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_BEAM",
			Message:    fmt.Sprintf("نورد انتخاب‌شده با شناسهٔ %d در اطلاعات اولیه پیدا نشد؛ آن را از فهرست نوردهای معتبر انتخاب کن.", draft.BeamID),
			Numbers:    map[string]float64{"beam_id": float64(draft.BeamID)},
			NextAction: &supervisorNext{Tab: "empty-beam-out", Label: "انتخاب مجدد نورد", Field: "beam_id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if err != nil {
		addSupervisorUnknown(&evaluation, "خواندن نورد انتخاب‌شده انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	var warper string
	err = txQueryRow(a.dialect, tx,
		`SELECT COALESCE(name_chellepich,'') FROM chellepich WHERE id_chellepich=?`, draft.WarperID).Scan(&warper)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && warper == "") {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_WARPER",
			Message:    fmt.Sprintf("چله‌پیچ انتخاب‌شده با شناسهٔ %d در اطلاعات اولیه پیدا نشد؛ آن را از فهرست چله‌پیچ‌های معتبر انتخاب کن.", draft.WarperID),
			Numbers:    map[string]float64{"warper_id": float64(draft.WarperID)},
			NextAction: &supervisorNext{Tab: "empty-beam-out", Label: "انتخاب مجدد چله‌پیچ", Field: "warper_id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if err != nil {
		addSupervisorUnknown(&evaluation, "خواندن چله‌پیچ انتخاب‌شده انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	setSupervisorStep(&evaluation, "beam_available", "done",
		fmt.Sprintf("beam_id=%d beam=%s warper_id=%d warper=%s", draft.BeamID, beam, draft.WarperID, warper))

	// Same predicate and arguments as emptyBeamOut(): duplicate open exits are
	// checked for the beam code only, regardless of the selected warper, and
	// only exits with no derived returning chelle still block. For an edit,
	// editID is the row the handler excludes (the new-record path uses zero,
	// excluding nothing). A returned edited row is therefore allowed as long
	// as the selected beam has no other pending open exit, exactly like the
	// handler.
	var openBeamOut int64
	err = txQueryRow(a.dialect, tx, `
		SELECT COUNT(*)
		FROM empty_beam_out e
		WHERE e.kod_navard=? AND e.id_empty_beam_out<>?
		  AND `+emptyBeamPendingMatch, beam, editID).Scan(&openBeamOut)
	if err != nil {
		addSupervisorUnknown(&evaluation, "خواندن خروج‌های باز نورد انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if openBeamOut > 0 {
		// The handler's duplicate-open guard has no dedicated catalog rule;
		// B-001 is the active rule in this evaluator about an open, unreturned
		// empty-beam exit for a beam.
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "B-001", Decision: "GUIDE", ReasonCode: "DUPLICATE_OPEN_BEAM",
			Message:    fmt.Sprintf("این نورد (%s) هنوز نزد چله‌پیچ است و %d خروج باز و برگشت‌نشده دارد؛ ثبت خروج تکراری برای آن مجاز نیست. نورد دیگری انتخاب کن یا ابتدا چلهٔ برگشتی همان خروج را ثبت کن.", beam, openBeamOut),
			Numbers:    map[string]float64{"open_exits": float64(openBeamOut)},
			NextAction: &supervisorNext{Tab: "empty-beam-out", Label: "انتخاب نورد دیگر یا بررسی خروج باز", Field: "beam_id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	setSupervisorStep(&evaluation, "duplicate_open", "done",
		fmt.Sprintf("beam=%s open_exits=0", beam))
	finishSupervisorEvaluation(&evaluation)
	return evaluation
}
