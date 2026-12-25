package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"textile-operational-cycle/internal/supervisorgraph"
)

// supervisorFormulaDraft mirrors the fields the machine formula form sends for
// pre-save guidance. The coach only reads this draft; it never forwards it to
// the writable formulas handler.
type supervisorFormulaDraft struct {
	ID            int64   `json:"id"`
	EditingID     int64   `json:"editing_id"`
	Machine       string  `json:"machine"`
	TarPercent    float64 `json:"tar_percent"`
	PodPercent    float64 `json:"pod_percent"`
	Tozih         string  `json:"tozih"`
	ApplyExisting string  `json:"apply_existing"`
}

// supervisorFormulaApplyScope accepts the choices the formula form offers. An
// empty value is the form's default "none". The write handler silently turns
// unknown scopes into "none"; the coach must not, because the user could
// believe historical records are about to change when they are not.
func supervisorFormulaApplyScope(value string) (scope, chelleShom string, ok bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return formulaApplyNone, "", true
	}
	lowered := strings.ToLower(trimmed)
	switch lowered {
	case formulaApplyNone, formulaApplyMatching, formulaApplyAll:
		return lowered, "", true
	}
	if strings.HasPrefix(lowered, formulaApplyChellePrefix) {
		shom := strings.TrimSpace(trimmed[len(formulaApplyChellePrefix):])
		if shom != "" {
			return formulaApplyChelle, shom, true
		}
	}
	return "", "", false
}

// evaluateSupervisorFormula is read-only pre-save guidance for W-E03. It
// mirrors the checks in formulas(): machine, positive finite percentages with
// a total of 100, and an explicit apply scope. Saving the default formula
// alone only affects future beams, so a valid draft is ALLOW; any request to
// rewrite recorded beams or rolls is WARN E-008 and is backed by read-only
// probes of the affected rows and offline weft reservations.
func (a *app) evaluateSupervisorFormula(graph *supervisorgraph.Graph, draft supervisorFormulaDraft) supervisorEvaluation {
	evaluation, _ := newSupervisorCoachEvaluation(graph, "formulas", "production_formula.save")

	if strings.TrimSpace(draft.Machine) == "" {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "DRAFT_INCOMPLETE",
			Message:    "شماره یا نام ماشین را وارد کن تا فرمول پیش‌فرض آن را بررسی کنم.",
			NextAction: &supervisorNext{Tab: "formulas", Label: "ورود شماره یا نام ماشین", Field: "machine"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	machine, machineErr := canonicalMachineNumber(draft.Machine)
	if machineErr != nil {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_MACHINE",
			Message:    "شماره ماشین معتبر نیست؛ یک عدد صحیح مثبت یا شناسهٔ متنی مانند M-1 وارد کن.",
			NextAction: &supervisorNext{Tab: "formulas", Label: "اصلاح شماره ماشین", Field: "machine"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	tarFinite := finiteSalonNumber(draft.TarPercent)
	podFinite := finiteSalonNumber(draft.PodPercent)
	if !tarFinite || !podFinite || draft.TarPercent <= 0 || draft.PodPercent <= 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-003", Decision: "GUIDE", ReasonCode: "FORMULA_INVALID",
			Message:    "درصد تار و پود باید هر دو عددی متناهی و بیشتر از صفر باشند؛ مقدار نامعتبر را اصلاح کن.",
			NextAction: &supervisorNext{Tab: "formulas", Label: "بازبینی درصدهای تار و پود", Field: "formula"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	setSupervisorStep(&evaluation, "draft_fields", "done",
		fmt.Sprintf("machine=%s tar=%.3f pod=%.3f", machine, draft.TarPercent, draft.PodPercent))

	total := draft.TarPercent + draft.PodPercent
	if absFloat(total-100) > 0.001 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-003", Decision: "GUIDE", ReasonCode: "FORMULA_INVALID",
			Message: fmt.Sprintf("جمع درصد تار و پود باید دقیقاً ۱۰۰ باشد؛ جمع فعلی %.3f است.", total),
			Numbers: map[string]float64{
				"tar_percent": draft.TarPercent, "pod_percent": draft.PodPercent, "total": total,
			},
			NextAction: &supervisorNext{Tab: "formulas", Label: "بازبینی درصدهای تار و پود", Field: "formula"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	setSupervisorStep(&evaluation, "percent_total", "done", fmt.Sprintf("total=%.3f", total))

	scope, chelleShom, scopeOK := supervisorFormulaApplyScope(draft.ApplyExisting)
	if !scopeOK {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-008", Decision: "GUIDE", ReasonCode: "INVALID_APPLY_SCOPE",
			Message:    "دامنهٔ اعمال روی سوابق معتبر نیست؛ یکی از none (فقط چله‌های جدید)، matching (فقط سوابق روی فرمول قبلی)، all (همهٔ سوابق این ماشین) یا chelle:شمارهٔ چله را انتخاب کن.",
			NextAction: &supervisorNext{Tab: "formulas", Label: "انتخاب دامنهٔ اعمال فرمول", Field: "apply_existing"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	if scope == formulaApplyNone {
		// Editing an existing default (ID/EditingID) follows the same path: it
		// only changes the suggestion for future beams and does not touch the
		// stored percentages of recorded beams or rolls.
		setSupervisorStep(&evaluation, "scope", "done", "scope="+scope)
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	numbers, message, err := a.supervisorFormulaApplyProbe(machine, draft, scope, chelleShom)
	if err != nil {
		// The scope choice itself is valid, but its effect cannot be measured.
		// Leave the scope step as the first open step instead of "done".
		addSupervisorUnknown(&evaluation, "خواندن سوابق فرمول و رزروهای پود این ماشین انجام نشد؛ وضعیت اعمال روی سوابق نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	scopeEvidence := "scope=" + scope
	if scope == formulaApplyChelle {
		scopeEvidence += " chelle=" + chelleShom
	}
	setSupervisorStep(&evaluation, "scope", "done",
		fmt.Sprintf("%s targets_beams=%.0f targets_rolls=%.0f offline_reservations=%.0f",
			scopeEvidence, numbers["beams"], numbers["rolls"], numbers["offline_reservations"]))
	addSupervisorFinding(&evaluation, supervisorSalonNumber{
		RuleID: "E-008", Decision: "WARN", ReasonCode: "APPLY_EXISTING_REWRITES_HISTORY",
		Message: message, Numbers: numbers,
		NextAction: &supervisorNext{Tab: "formulas", Label: "بازبینی دامنهٔ اعمال و رزرو پود آفلاین", Field: "apply_existing"},
	})
	finishSupervisorEvaluation(&evaluation)
	return evaluation
}

// supervisorFormulaApplyProbe counts what an explicit apply scope would touch
// without performing the apply. It runs in a read-only transaction and only
// issues SELECT queries. The previous-default lookup follows the same branch
// as formulas(): by row id for an edit, otherwise by machine. When no row
// exists yet the handler compares against the 50/50 defaults, so the probe
// does too.
func (a *app) supervisorFormulaApplyProbe(machine string, draft supervisorFormulaDraft, scope, chelleShom string) (map[string]float64, string, error) {
	tx, err := a.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, "", err
	}
	defer tx.Rollback()

	previousMachine := ""
	previousTar, previousPod := 50.0, 50.0
	hasPrevious := false
	editID := draft.ID
	if editID <= 0 {
		editID = draft.EditingID
	}
	var previousErr error
	if editID > 0 {
		previousErr = txQueryRow(a.dialect, tx,
			`SELECT COALESCE(machine,''),COALESCE(tar_percent,50),COALESCE(pod_percent,50) FROM machine_formul WHERE id_formul=?`,
			editID).Scan(&previousMachine, &previousTar, &previousPod)
	} else {
		previousErr = txQueryRow(a.dialect, tx,
			`SELECT COALESCE(machine,''),COALESCE(tar_percent,50),COALESCE(pod_percent,50) FROM machine_formul WHERE machine=?`,
			machine).Scan(&previousMachine, &previousTar, &previousPod)
	}
	switch {
	case previousErr == nil:
		hasPrevious = true
	case errors.Is(previousErr, sql.ErrNoRows):
		// The handler falls back to 50/50 when there is no previous default.
	default:
		return nil, "", previousErr
	}

	// Mirrors the handler's sameMachine guard: applying a scope while moving an
	// edited formula to another machine is skipped.
	applies := !hasPrevious || strings.TrimSpace(previousMachine) == machine
	var beams, rolls int64
	if applies {
		beams, rolls, err = a.machineFormulaTargetsTx(tx, machine, previousTar, previousPod, scope, chelleShom)
		if err != nil {
			return nil, "", err
		}
	}

	where, args := machineWhere("machine", machine)
	var reservationCount int64
	var lockedKg float64
	if err := txQueryRow(a.dialect, tx,
		`SELECT COUNT(*),COALESCE(SUM(locked_kg),0) FROM offline_weft_reservations WHERE `+where,
		args...).Scan(&reservationCount, &lockedKg); err != nil {
		return nil, "", err
	}

	numbers := map[string]float64{
		"beams": float64(beams), "rolls": float64(rolls),
		"offline_reservations": float64(reservationCount), "offline_locked_kg": lockedKg,
	}
	message := "با اعمال فرمول روی سوابق، درصد تار و پود چله‌ها و طاقه‌های ثبت‌شده بازنویسی و مصرف گذشته بازمحاسبه می‌شود؛ این تغییر ممکن است با رزرو پود آفلاین همین ماشین تعارض کند و ذخیره را با خطای ۴۰۹ متوقف کند. فقط پس از بازبینی سوابق و تأیید صریح مشتری یا کاربر ادامه بده."
	switch {
	case !applies:
		message = "چون شمارهٔ ماشین نسبت به رکورد در حال ویرایش تغییر کرده، سرور دامنهٔ اعمال را روی سوابق اجرا نمی‌کند؛ اما اگر ماشین را به رکورد قبلی برگردانی، اعمال روی سوابق می‌تواند مصرف گذشته را بازمحاسبه کند و با رزرو پود آفلاین تعارض داشته باشد. دامنه را با دقت انتخاب کن."
	case beams > 0 || rolls > 0:
		message = fmt.Sprintf("این دامنه روی %d چله و %d طاقهٔ ثبت‌شده اعمال می‌شود و مصرف تار و پود گذشته را بازمحاسبه می‌کند. ", beams, rolls) + message
	}
	if applies && reservationCount > 0 {
		message += fmt.Sprintf(" در حال حاضر %d رزرو پود آفلاین با مجموع %.3f کیلوگرم برای این ماشین ثبت شده است؛ پس از اعمال، ماندهٔ پود باید همچنان پاسخ‌گوی این رزروها باشد.", reservationCount, lockedKg)
	} else if applies {
		message += " در حال حاضر رزرو پود آفلاین برای این ماشین ثبت نشده است، اما اگر دستگاه آفلاین دیگری در حال کار باشد همچنان ریسک تعارض وجود دارد."
	}
	return numbers, message, nil
}
