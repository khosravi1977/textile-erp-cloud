package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

// evaluateSupervisorSalonEdit is the read-only edit-aware guide for the salon
// production-roll form. The production salon() handler switches to its UPDATE
// branch when the POST body carries a positive `id`; the form bridge sends the
// same row as `editing_id`. Prefer `id` (what the handler reads) and fall back
// to `editing_id` (the draft-only marker) so both evaluate shapes resolve.
//
// The edit path has different guards from a new roll:
//   - the target row must exist: readSalonRecordedBeam() is the same SELECT
//     salon() performs; sql.ErrNoRows is GUIDE E-002 NOT_FOUND and any other
//     read error is UNKNOWN G-002;
//   - a row whose saved machine/chelle/hambaft are no longer the active ones
//     can still be edited in place (the handler's historicalBeam path). That
//     keeps the saved snapshot formula and skips the active-chelle mismatch
//     checks; changing any of those keys loses the exemption;
//   - an omitted formula (both percentages zero) defaults to the saved roll
//     snapshot and then to the resolved known formula, exactly like the
//     handler. A provided formula must sum to 100, both percentages must be
//     positive, and an unconfigured combination needs explicit confirmation;
//   - warp shortage is NOT a pre-edit rejection for edits: salon() applies that
//     guard only when p.ID == 0. The online weft guard is applied with the
//     edited roll id, and the post-UPDATE checkMaterial guard is mirrored by
//     recomputing readSalonMaterialStock against a read-only edited_salon CTE.
//     That lets us evaluate before.rollConflict(after) without writing;
//   - id_salon (the taghe code) stays unchanged on edit: salon() never calls
//     nextSalonCodeTx in its UPDATE branch, so there is no new-code uniqueness
//     rule to mirror here. The primary-key existence SELECT is the code check.
//
// Only SELECTs run. The chelle_formul upsert, consumption rebuild and commit
// remain the write handler's job and are not attempted here.
func (a *app) evaluateSupervisorSalonEdit(ctx context.Context, draft supervisorSalonDraft, editID int64) supervisorEvaluation {
	evaluation := supervisorEvaluation{
		Success: true, Operation: "production_roll.update", RuleSetVersion: supervisorGuideRuleSet,
		Mode: "guide", AsOf: time.Now().UTC().Format(time.RFC3339), Steps: supervisorSalonSteps(),
		Findings: []supervisorSalonNumber{},
	}
	// The JSON evaluate route does not pass through parseSupervisorSalonDraft,
	// so repeat salon()'s digit normalisation before comparing the draft with
	// the active chelle, the saved beam or the formula lookup key.
	draft.HamPod = machineDigits(draft.HamPod)
	draft.HamChelle = machineDigits(draft.HamChelle)
	draft.ShomChelle = machineDigits(draft.ShomChelle)
	savedBeam, err := a.readSalonRecordedBeam(editID)
	switch {
	case err == nil:
	case errors.Is(err, sql.ErrNoRows):
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "NOT_FOUND",
			Message:    fmt.Sprintf("طاقهٔ در حال ویرایش با شناسهٔ %d پیدا نشد؛ احتمالاً قبلاً حذف شده است. صفحه را تازه‌سازی کن و طاقهٔ موجود را دوباره برای ویرایش انتخاب کن.", editID),
			Numbers:    map[string]float64{"edit_id": float64(editID)},
			NextAction: &supervisorNext{Tab: "salon", Label: "تازه‌سازی فهرست طاقه‌ها", Field: "id"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	default:
		unknownSupervisorEvaluation(&evaluation, "خواندن رکورد طاقه در حال ویرایش انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	if strings.TrimSpace(draft.Machine) == "" {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "DRAFT_INCOMPLETE",
			Message:    "شماره ماشین را انتخاب یا وارد کن تا وضعیت چله، فرمول و موجودی را بتوانم بررسی کنم.",
			NextAction: &supervisorNext{Tab: "salon", Label: "ورود شماره ماشین", Field: "machine"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	machine, machineErr := canonicalMachineNumber(draft.Machine)
	if machineErr != nil {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_MACHINE",
			Message:    "شماره ماشین معتبر نیست؛ آن را مانند شماره ماشین‌های همان سالن وارد کن.",
			NextAction: &supervisorNext{Tab: "salon", Label: "اصلاح شماره ماشین", Field: "machine"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	missing := make([]string, 0, 6)
	if !finiteSalonNumber(draft.Weight) || draft.Weight <= 0 {
		missing = append(missing, "وزن")
	}
	if !finiteSalonNumber(draft.Metr) || draft.Metr <= 0 {
		missing = append(missing, "متراژ")
	}
	if draft.KalaID <= 0 {
		missing = append(missing, "کالا")
	}
	if draft.HamPod == "" {
		missing = append(missing, "هم‌بافت پود")
	}
	if draft.HamChelle == "" {
		missing = append(missing, "هم‌بافت چله")
	}
	if draft.ShomChelle == "" {
		missing = append(missing, "شماره چله")
	}
	if len(missing) > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "DRAFT_INCOMPLETE",
			Message: "برای بررسی ویرایش طاقه این موارد را کامل کن: " + strings.Join(missing, "، ") + ".",
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	kalaName, kalaErr := a.nameByID("kala_name", "id_kala_name", "name_kala_name", draft.KalaID)
	if kalaErr != nil {
		if errors.Is(kalaErr, sql.ErrNoRows) {
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_PRODUCT",
				Message:    "کالای انتخاب‌شده در اطلاعات اولیه پیدا نشد؛ کالای معتبر انتخاب کن.",
				NextAction: &supervisorNext{Tab: "salon", Label: "انتخاب کالا", Field: "kala"},
			})
		} else {
			unknownSupervisorEvaluation(&evaluation, "خواندن اطلاعات کالا انجام نشد؛ نمی‌توانم وضعیت را تعیین کنم.")
		}
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	activeID, activeHambaft, activeShom, chelleErr := a.productionChelleInfo(machine, draft.ChelleID, draft.ShomChelle)
	matchesActive := chelleErr == nil && sameText(draft.ShomChelle, activeShom) && sameText(draft.HamChelle, activeHambaft)
	historicalBeam := !matchesActive && savedBeam.matches(machine, draft.ChelleID, draft.ShomChelle, draft.HamChelle)
	if chelleErr != nil && !errors.Is(chelleErr, sql.ErrNoRows) {
		// salon() treats any productionChelleInfo error as "not active" and can
		// still take the historical path. The guide deliberately refuses to
		// turn an unreadable chelle table into a confident answer.
		unknownSupervisorEvaluation(&evaluation, "خواندن چلهٔ ماشین انجام نشد؛ نمی‌توانم وضعیت را تعیین کنم.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	effectiveChelleID, effectiveShom, effectiveHamChelle := activeID, activeShom, draft.HamChelle
	knownFormula := chelleFormula{
		TarPercent: savedBeam.tarPercent, PodPercent: savedBeam.podPercent,
	}
	if historicalBeam {
		// salon() replaces p.ShomChelle/p.HamChelle from the stored roll and
		// uses its saved snapshot formula, so an old roll stays editable after
		// a newer chelle is tied to the machine.
		effectiveChelleID, effectiveShom, effectiveHamChelle = savedBeam.chelleID, savedBeam.shom, savedBeam.hambaft
		knownFormula = chelleFormula{
			ChelleID: savedBeam.chelleID, Machine: machine, ShomChelle: savedBeam.shom,
			Kala: kalaName, HamChelle: savedBeam.hambaft, HamPod: draft.HamPod,
			TarPercent: savedBeam.tarPercent, PodPercent: savedBeam.podPercent,
			Configured: true, Source: "beam_snapshot",
		}
	} else {
		switch {
		case errors.Is(chelleErr, sql.ErrNoRows):
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-001", Decision: "GUIDE", ReasonCode: "CHELLE_NOT_ELIGIBLE",
				Message:    "چلهٔ انتخاب‌شده روی این ماشین فعال یا در دو چلهٔ اخیر آن نیست؛ ابتدا ثبت گره/چله را بررسی کن.",
				NextAction: &supervisorNext{Tab: "gere", Label: "بررسی گره"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		case chelleErr != nil:
			// Already returned above; kept so the switch documents every case.
			unknownSupervisorEvaluation(&evaluation, "خواندن چلهٔ ماشین انجام نشد؛ نمی‌توانم وضعیت را تعیین کنم.")
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		case !sameText(draft.ShomChelle, activeShom):
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-001", Decision: "GUIDE", ReasonCode: "CHELLE_NUMBER_MISMATCH",
				Message:    "شمارهٔ چله با چلهٔ انتخاب‌شده تطابق ندارد؛ چله را دوباره از فهرست انتخاب کن.",
				NextAction: &supervisorNext{Tab: "salon", Label: "انتخاب مجدد چله", Field: "chelle"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		case !sameText(draft.HamChelle, activeHambaft):
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-001", Decision: "GUIDE", ReasonCode: "WARP_BATCH_MISMATCH",
				Message:    "هم‌بافت چله با هم‌بافت ثبت‌شدهٔ این چله تطابق ندارد؛ مقدار را از شناسنامهٔ چله بردار.",
				NextAction: &supervisorNext{Tab: "salon", Label: "بازبینی هم‌بافت چله", Field: "ham_chelle"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		var formulaErr error
		knownFormula, formulaErr = a.resolveChelleFormula(machine, effectiveShom, kalaName, draft.HamChelle, draft.HamPod)
		if formulaErr != nil {
			if errors.Is(formulaErr, sql.ErrNoRows) {
				addSupervisorFinding(&evaluation, supervisorSalonNumber{
					RuleID: "E-004", Decision: "GUIDE", ReasonCode: "FORMULA_NOT_AVAILABLE",
					Message: "چلهٔ فعال برای بررسی فرمول در دسترس نیست؛ وضعیت چله/گره را دوباره بررسی کن.",
				})
			} else {
				unknownSupervisorEvaluation(&evaluation, "خواندن فرمول این چله انجام نشد؛ نمی‌توانم وضعیت را تعیین کنم.")
			}
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
	}
	setSupervisorStep(&evaluation, "chelle_eligible", "done",
		fmt.Sprintf("edit_id=%d exists=true chelle:%d gere:%s historical=%t", editID, effectiveChelleID, effectiveHamChelle, historicalBeam))

	formulaProvided := draft.TarPercent != 0 || draft.PodPercent != 0
	tarPercent, podPercent := draft.TarPercent, draft.PodPercent
	if !formulaProvided {
		// The edit handler keeps the saved snapshot for an empty formula.
		tarPercent, podPercent = savedBeam.tarPercent, savedBeam.podPercent
	}
	if !formulaIsValid(tarPercent, podPercent) {
		if formulaProvided {
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-003", Decision: "GUIDE", ReasonCode: "FORMULA_INVALID",
				Message:    "جمع درصد تار و پود باید دقیقاً ۱۰۰ باشد.",
				NextAction: &supervisorNext{Tab: "salon", Label: "بازبینی فرمول", Field: "formula"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		tarPercent, podPercent = knownFormula.TarPercent, knownFormula.PodPercent
	}
	if !knownFormula.Configured && !draft.FormulaConfirmed {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-004", Decision: "GUIDE", ReasonCode: "FORMULA_CONFIRMATION_REQUIRED",
			Message:    "برای این ترکیب چله/کالا/هم‌بافت فرمول ذخیره‌شده‌ای نیست؛ درصدها را بازبینی و صریحاً تأیید کن.",
			NextAction: &supervisorNext{Tab: "salon", Label: "بازبینی فرمول", Field: "formula"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if !formulaIsValid(tarPercent, podPercent) || !finiteSalonNumber(tarPercent) || !finiteSalonNumber(podPercent) ||
		tarPercent <= 0 || podPercent <= 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-003", Decision: "GUIDE", ReasonCode: "FORMULA_INVALID",
			Message:    "درصد تار و پود باید هر دو بیشتر از صفر و جمعشان دقیقاً ۱۰۰ باشد.",
			NextAction: &supervisorNext{Tab: "salon", Label: "بازبینی فرمول", Field: "formula"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	setSupervisorStep(&evaluation, "formula", "done",
		fmt.Sprintf("edit_id=%d source=%s tar=%.3f pod=%.3f", editID, knownFormula.Source, tarPercent, podPercent))

	tx, txErr := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if txErr != nil {
		unknownSupervisorEvaluation(&evaluation, "آماده‌سازی خواندن موجودی انجام نشد؛ نتیجهٔ نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	defer tx.Rollback()

	before, stockErr := a.readSalonMaterialStock(tx, machine, effectiveChelleID, effectiveShom)
	if stockErr != nil {
		unknownSupervisorEvaluation(&evaluation, "خواندن موجودی تار و پود انجام نشد؛ نتیجهٔ نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	warpRequired, weftRequired, requirementsValid := salonMaterialRequirements(draft.Weight, tarPercent, podPercent)
	if !requirementsValid {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-003", Decision: "GUIDE", ReasonCode: "FORMULA_INVALID",
			Message:    "وزن یا درصد مصرف معتبر نیست؛ مقدار وزن و جمع ۱۰۰ درصد را بررسی کن.",
			NextAction: &supervisorNext{Tab: "salon", Label: "بازبینی وزن و فرمول", Field: "formula"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	// This is the handler's only pre-UPDATE weft guard for edits. It is
	// deliberately called with editID: for an in-scope, same-pod edit the
	// helper adds the edited row's previous usage back (the reversal).
	allowed, available, locked, weftErr := a.checkOnlineSalonWeftTx(tx, before, machine, effectiveChelleID, effectiveShom, draft.HamPod, editID, weftRequired)
	if weftErr != nil {
		unknownSupervisorEvaluation(&evaluation, "خواندن موجودی هم‌بافت پود انجام نشد؛ نتیجهٔ نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if !allowed {
		message := fmt.Sprintf("مانده هم‌بافت پود %s روی این ماشین برای این ویرایش کافی نیست؛ نیاز %s کیلوگرم و مانده قابل استفاده %s کیلوگرم است.",
			draft.HamPod, supervisorFormatKg(weftRequired), supervisorFormatKg(available))
		if locked > salonWeftEpsilon {
			message += " بخشی از این مانده برای طاقه‌های آفلاین قفل شده است؛ نخ پود بیشتری به این چله تخصیص بده."
		}
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-006", Decision: "GUIDE", ReasonCode: "WEFT_SHORTAGE",
			Message:    message,
			Numbers:    map[string]float64{"required": weftRequired, "available": available, "locked": locked, "edit_id": float64(editID)},
			NextAction: &supervisorNext{Tab: "nakh-salon", Label: "ورود نخ سالن"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	after, afterErr := a.readSupervisorEditedSalonMaterialStock(tx, before, editID, supervisorSalonEditStock{
		machine: machine, hamPod: draft.HamPod, hamChelle: effectiveHamChelle, shomChelle: effectiveShom,
		chelleID: effectiveChelleID, weight: draft.Weight, tarPercent: tarPercent, podPercent: podPercent,
	})
	if afterErr != nil {
		unknownSupervisorEvaluation(&evaluation, "خواندن موجودی پس از ویرایش انجام نشد؛ نتیجهٔ نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	// Mirrors the handler's post-UPDATE checkMaterial()/before.rollConflict(after).
	if after.warpBalance < math.Min(0, before.warpBalance)-salonWeightToleranceKg {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-005", Decision: "GUIDE", ReasonCode: "WARP_SHORTAGE",
			Message: before.rollConflict(after),
			Numbers: map[string]float64{
				"required": warpRequired, "available": math.Max(before.warpBalance, 0),
				"deficit":        math.Max(0, warpRequired-math.Max(before.warpBalance, 0)),
				"before_balance": before.warpBalance, "after_balance": after.warpBalance, "edit_id": float64(editID),
			},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	setSupervisorStep(&evaluation, "warp_stock", "done",
		fmt.Sprintf("edit_id=%d required=%.3f before=%.3f after=%.3f", editID, warpRequired, before.warpBalance, after.warpBalance))
	if after.weftBalance() < math.Min(0, before.weftBalance())-salonWeightToleranceKg {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-006", Decision: "GUIDE", ReasonCode: "WEFT_SHORTAGE",
			Message: before.rollConflict(after),
			Numbers: map[string]float64{
				"required": weftRequired, "available": math.Max(before.weftBalance(), 0),
				"deficit":        math.Max(0, weftRequired-math.Max(before.weftBalance(), 0)),
				"before_balance": before.weftBalance(), "after_balance": after.weftBalance(), "edit_id": float64(editID),
			},
			NextAction: &supervisorNext{Tab: "nakh-salon", Label: "ورود نخ سالن"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	setSupervisorStep(&evaluation, "weft_stock", "done",
		fmt.Sprintf("edit_id=%d required=%.3f before=%.3f after=%.3f", editID, weftRequired, before.weftBalance(), after.weftBalance()))
	finishSupervisorEvaluation(&evaluation)
	return evaluation
}

// supervisorSalonEditStock is the post-UPDATE value of every salon column that
// affects material stock. tarikh, kala and user do not affect stock and are
// intentionally absent from the read-only edited_salon CTE below.
type supervisorSalonEditStock struct {
	machine, hamPod, hamChelle, shomChelle string
	chelleID                               int64
	weight, tarPercent, podPercent         float64
}

// supervisorEditedSalonCTE materialises, inside a read-only SELECT, the row
// salon()'s UPDATE would leave behind: the same id_salon with the submitted
// stock-relevant fields substituted for the edited row. It never changes salon.
func supervisorEditedSalonCTE(editID int64, edit supervisorSalonEditStock) (string, []any) {
	query := `WITH edited_salon AS (
		SELECT id_salon,
			CASE WHEN id_salon=? THEN ? ELSE w_salon END AS w_salon,
			CASE WHEN id_salon=? THEN ? ELSE machin_salon END AS machin_salon,
			CASE WHEN id_salon=? THEN ? ELSE ham_pod_salon END AS ham_pod_salon,
			CASE WHEN id_salon=? THEN ? ELSE ham_chelle_salon END AS ham_chelle_salon,
			CASE WHEN id_salon=? THEN ? ELSE shom_chelle_salon END AS shom_chelle_salon,
			CASE WHEN id_salon=? THEN NULLIF(?,0) ELSE chelle_id_salon END AS chelle_id_salon,
			CASE WHEN id_salon=? THEN ? ELSE tar_percent_salon END AS tar_percent_salon,
			CASE WHEN id_salon=? THEN ? ELSE pod_percent_salon END AS pod_percent_salon
		FROM salon
	)`
	args := []any{
		editID, edit.weight,
		editID, edit.machine,
		editID, edit.hamPod,
		editID, edit.hamChelle,
		editID, edit.shomChelle,
		editID, edit.chelleID,
		editID, edit.tarPercent,
		editID, edit.podPercent,
	}
	return query, args
}

// readSupervisorEditedSalonMaterialStock recomputes readSalonMaterialStock's
// aggregates against the read-only edited_salon CTE. It keeps the same guard
// queries with only the salon table name replaced, so rollConflict(after)
// sees exactly what the handler would see after its UPDATE (including the SQL
// rounding and the mixed-waste split), without writing.
func (a *app) readSupervisorEditedSalonMaterialStock(tx *sql.Tx, before salonMaterialStock, editID int64, edit supervisorSalonEditStock) (salonMaterialStock, error) {
	stock := before
	cte, cteArgs := supervisorEditedSalonCTE(editID, edit)
	whereMachine, machineArgs := machineWhere("machin_salon", edit.machine)

	var initial float64
	if err := txQueryRow(a.dialect, tx, `SELECT COALESCE(w_chelle,0) FROM chelle WHERE id_chelle=?`, edit.chelleID).Scan(&initial); err != nil {
		return stock, err
	}

	warpQuery := cte + ` SELECT COALESCE(SUM(` + salonWarpRollUsage + `),0)
		FROM edited_salon WHERE chelle_id_salon=? OR (COALESCE(chelle_id_salon,0)=0 AND ` + whereMachine + ` AND TRIM(shom_chelle_salon)=?)`
	warpArgs := append(append([]any{}, cteArgs...), edit.chelleID)
	warpArgs = append(warpArgs, machineArgs...)
	warpArgs = append(warpArgs, edit.shomChelle)
	if err := txQueryRow(a.dialect, tx, warpQuery, warpArgs...).Scan(&stock.warpUsed); err != nil {
		return stock, err
	}

	balancesQuery, balancesArgs := salonWeftBalances(edit.machine, edit.chelleID, edit.shomChelle)
	balancesQuery = strings.ReplaceAll(balancesQuery, "FROM salon ", "FROM edited_salon ")
	balancesArgs = append(append([]any{}, cteArgs...), balancesArgs...)
	if err := txQueryRow(a.dialect, tx,
		cte+`, `+strings.TrimPrefix(balancesQuery, "WITH ")+`SELECT
		COALESCE(SUM(CASE WHEN balance>0 AND hambaft<>'' THEN balance ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN balance<0 THEN -balance ELSE 0 END),0) FROM balances`, balancesArgs...).
		Scan(&stock.weftPositive, &stock.weftShortage); err != nil {
		return stock, err
	}

	whereRoll, rollArgs := salonWeftRollScope(edit.machine, edit.chelleID, edit.shomChelle)
	var wovenWarp, wovenWeft float64
	rollArgs = append(append([]any{}, cteArgs...), rollArgs...)
	if err := txQueryRow(a.dialect, tx,
		cte+` SELECT COALESCE(SUM(`+salonWarpRollUsage+`),0),
		COALESCE(SUM(`+salonWeftRollUsage+`),0) FROM edited_salon WHERE `+whereRoll, rollArgs...).
		Scan(&wovenWarp, &wovenWeft); err != nil {
		return stock, err
	}

	stock.mixedWeftCharge = stock.mixedWaste / 2
	if total := wovenWarp + wovenWeft; total > 0 {
		stock.mixedWeftCharge = stock.mixedWaste * wovenWeft / total
	}
	stock.warpBalance = initial - stock.warpUsed - stock.warpWaste - (stock.mixedWaste - stock.mixedWeftCharge)
	return stock, nil
}
