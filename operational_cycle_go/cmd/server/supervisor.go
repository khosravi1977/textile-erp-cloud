package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// supervisorGuideRuleSet is deliberately separate from the business handlers.
// This first pilot is read-only: it explains the same checks that salon() runs
// before saving a new production roll. It never grants authorisation and never
// writes a document or changes material balances.
const supervisorGuideRuleSet = "jojo-guide-pilot-0.1.0"

type supervisorSalonDraft struct {
	ID               int64   `json:"id"`
	Machine          string  `json:"machine"`
	Metr             float64 `json:"metr"`
	Weight           float64 `json:"weight"`
	KalaID           int64   `json:"kala_id"`
	HamPod           string  `json:"ham_pod"`
	HamChelle        string  `json:"ham_chelle"`
	ShomChelle       string  `json:"shom_chelle"`
	ChelleID         int64   `json:"chelle_id"`
	TarPercent       float64 `json:"tar_percent"`
	PodPercent       float64 `json:"pod_percent"`
	FormulaConfirmed bool    `json:"formula_confirmed"`
	EditingID        int64   `json:"editing_id"`
}

type supervisorSalonNumber struct {
	RuleID      string             `json:"rule_id"`
	Decision    string             `json:"decision"`
	ReasonCode  string             `json:"reason_code"`
	Message     string             `json:"message_fa"`
	Numbers     map[string]float64 `json:"numbers,omitempty"`
	NextAction  *supervisorNext    `json:"next_action,omitempty"`
	ExplainPath []string           `json:"explain_path,omitempty"`
}

type supervisorNext struct {
	Tab   string `json:"tab"`
	Label string `json:"label"`
	Field string `json:"field,omitempty"`
}

type supervisorStep struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	State    string `json:"state"`
	Evidence string `json:"evidence,omitempty"`
}

type supervisorEvaluation struct {
	Success        bool                    `json:"success"`
	Operation      string                  `json:"operation"`
	RuleSetVersion string                  `json:"rule_set_version"`
	Mode           string                  `json:"mode"`
	GraphVersion   string                  `json:"graph_version,omitempty"`
	Surface        string                  `json:"surface,omitempty"`
	EvaluatorID    string                  `json:"evaluator_id,omitempty"`
	WorkflowID     string                  `json:"workflow_id,omitempty"`
	AsOf           string                  `json:"as_of"`
	GlobalStatus   string                  `json:"global_status"`
	Summary        string                  `json:"summary_fa"`
	Steps          []supervisorStep        `json:"flow_steps"`
	Findings       []supervisorSalonNumber `json:"findings"`
}

func parseSupervisorInt(values url.Values, key string) (int64, error) {
	raw := strings.TrimSpace(values.Get(key))
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value < 0 {
		return 0, fmt.Errorf("پارامتر %s معتبر نیست", key)
	}
	return value, nil
}

func parseSupervisorFloat(values url.Values, key string) (float64, error) {
	raw := strings.TrimSpace(values.Get(key))
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, fmt.Errorf("پارامتر %s معتبر نیست", key)
	}
	return value, nil
}

func parseSupervisorSalonDraft(values url.Values) (supervisorSalonDraft, error) {
	draft := supervisorSalonDraft{
		Machine:    strings.TrimSpace(values.Get("machine")),
		HamPod:     machineDigits(strings.TrimSpace(values.Get("ham_pod"))),
		HamChelle:  machineDigits(strings.TrimSpace(values.Get("ham_chelle"))),
		ShomChelle: machineDigits(strings.TrimSpace(values.Get("shom_chelle"))),
	}
	var err error
	if draft.Metr, err = parseSupervisorFloat(values, "metr"); err != nil {
		return draft, err
	}
	if draft.Weight, err = parseSupervisorFloat(values, "weight"); err != nil {
		return draft, err
	}
	if draft.TarPercent, err = parseSupervisorFloat(values, "tar_percent"); err != nil {
		return draft, err
	}
	if draft.PodPercent, err = parseSupervisorFloat(values, "pod_percent"); err != nil {
		return draft, err
	}
	if draft.KalaID, err = parseSupervisorInt(values, "kala_id"); err != nil {
		return draft, err
	}
	if draft.ChelleID, err = parseSupervisorInt(values, "chelle_id"); err != nil {
		return draft, err
	}
	if draft.ID, err = parseSupervisorInt(values, "id"); err != nil {
		return draft, err
	}
	if draft.EditingID, err = parseSupervisorInt(values, "editing_id"); err != nil {
		return draft, err
	}
	confirmed := strings.ToLower(strings.TrimSpace(values.Get("formula_confirmed")))
	draft.FormulaConfirmed = confirmed == "1" || confirmed == "true"
	return draft, nil
}

func supervisorSalonSteps() []supervisorStep {
	return []supervisorStep{
		{Key: "chelle_eligible", Label: "چلهٔ فعال یا دو چلهٔ اخیر", State: "remaining"},
		{Key: "formula", Label: "فرمول تار و پود", State: "remaining"},
		{Key: "warp_stock", Label: "موجودی تار", State: "remaining"},
		{Key: "weft_stock", Label: "موجودی پود", State: "remaining"},
		{Key: "ready", Label: "آماده برای ثبت نهایی", State: "remaining"},
	}
}

func supervisorStepIndex(steps []supervisorStep, key string) int {
	for i := range steps {
		if steps[i].Key == key {
			return i
		}
	}
	return -1
}

func setSupervisorStep(evaluation *supervisorEvaluation, key, state, evidence string) {
	index := supervisorStepIndex(evaluation.Steps, key)
	if index < 0 {
		return
	}
	evaluation.Steps[index].State = state
	evaluation.Steps[index].Evidence = evidence
}

func addSupervisorFinding(evaluation *supervisorEvaluation, finding supervisorSalonNumber) {
	evaluation.Findings = append(evaluation.Findings, finding)
}

func finishSupervisorEvaluation(evaluation *supervisorEvaluation) {
	sort.SliceStable(evaluation.Findings, func(i, j int) bool {
		return supervisorFindingRank(evaluation.Findings[i].Decision) < supervisorFindingRank(evaluation.Findings[j].Decision)
	})
	evaluation.GlobalStatus = "ALLOW"
	for _, finding := range evaluation.Findings {
		switch finding.Decision {
		case "UNKNOWN":
			evaluation.GlobalStatus = "UNKNOWN"
		case "WARN":
			if evaluation.GlobalStatus != "UNKNOWN" {
				evaluation.GlobalStatus = "WARN"
			}
		case "GUIDE":
			if evaluation.GlobalStatus == "ALLOW" {
				evaluation.GlobalStatus = "GUIDE"
			}
		}
	}

	for i := range evaluation.Steps {
		if evaluation.Steps[i].State == "remaining" {
			evaluation.Steps[i].State = "current"
			break
		}
	}
	if evaluation.GlobalStatus == "ALLOW" {
		setSupervisorStep(evaluation, "ready", "current", "از دید قواعد پایلوت، مانعی دیده نشد؛ ثبت نهایی با اعتبارسنجی Backend است.")
		evaluation.Summary = "از دید قواعد این پایلوت، مانعی برای ثبت دیده نشد؛ ثبت نهایی را خود سرور اعتبارسنجی می‌کند."
	} else if evaluation.GlobalStatus == "UNKNOWN" {
		evaluation.Summary = "امکان بررسی کامل وضعیت وجود ندارد؛ تا دریافت دادهٔ معتبر، تصمیمی بر مبنای صفر یا «انجام‌شده» نگیر."
	} else if len(evaluation.Findings) > 0 {
		evaluation.Summary = evaluation.Findings[0].Message
	}
}

func supervisorFindingRank(decision string) int {
	switch decision {
	case "UNKNOWN":
		return 0
	case "WARN":
		return 1
	case "GUIDE":
		return 2
	default:
		return 3
	}
}

func unknownSupervisorEvaluation(evaluation *supervisorEvaluation, message string) {
	addSupervisorFinding(evaluation, supervisorSalonNumber{
		RuleID: "G-002", Decision: "UNKNOWN", ReasonCode: "FACTS_UNAVAILABLE",
		Message: message,
	})
}

func supervisorFormatKg(value float64) string {
	return strconv.FormatFloat(value, 'f', 3, 64)
}

// supervisorSalonState is the read-only entry point used by the first JoJo pilot.
// It never calls a mutating handler. The regular salon POST remains the sole
// authority for accepting a new roll or changing stock.
func (a *app) supervisorSalonState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	draft, err := parseSupervisorSalonDraft(r.URL.Query())
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	evaluation := a.evaluateSupervisorSalonSalon(r.Context(), draft)
	writeJSON(w, evaluation)
}

func (a *app) evaluateSupervisorSalonSalon(ctx context.Context, draft supervisorSalonDraft) supervisorEvaluation {
	editID := draft.ID
	if editID <= 0 {
		editID = draft.EditingID
	}
	if editID > 0 {
		return a.evaluateSupervisorSalonEdit(ctx, draft, editID)
	}
	return a.evaluateSupervisorSalonCreate(ctx, draft)
}

func (a *app) evaluateSupervisorSalonCreate(ctx context.Context, draft supervisorSalonDraft) supervisorEvaluation {
	evaluation := supervisorEvaluation{
		Success: true, Operation: "production_roll.create", RuleSetVersion: supervisorGuideRuleSet,
		Mode: "guide", AsOf: time.Now().UTC().Format(time.RFC3339), Steps: supervisorSalonSteps(),
		Findings: []supervisorSalonNumber{},
	}

	machine, machineErr := canonicalMachineNumber(draft.Machine)
	if draft.Machine == "" {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "DRAFT_INCOMPLETE",
			Message:    "شماره ماشین را انتخاب یا وارد کن تا وضعیت چله، فرمول و موجودی را بتوانم بررسی کنم.",
			NextAction: &supervisorNext{Tab: "salon", Label: "ورود شماره ماشین", Field: "machine"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if machineErr != nil {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "INVALID_MACHINE",
			Message:    "شماره ماشین معتبر نیست؛ آن را مانند شماره ماشین‌های همان سالن وارد کن.",
			NextAction: &supervisorNext{Tab: "salon", Label: "اصلاح شماره ماشین", Field: "machine"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	missing := []string{}
	if draft.Weight <= 0 {
		missing = append(missing, "وزن")
	}
	if draft.Metr <= 0 {
		missing = append(missing, "متراژ")
	}
	if draft.KalaID <= 0 {
		missing = append(missing, "کالا")
	}
	if draft.ChelleID == 0 && draft.ShomChelle == "" {
		missing = append(missing, "چله")
	}

	chelleID, activeHambaft, activeShom, chelleErr := int64(0), "", "", error(nil)
	if draft.ChelleID > 0 || draft.ShomChelle != "" {
		chelleID, activeHambaft, activeShom, chelleErr = a.productionChelleInfo(machine, draft.ChelleID, draft.ShomChelle)
		switch {
		case errors.Is(chelleErr, sql.ErrNoRows):
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-001", Decision: "GUIDE", ReasonCode: "CHELLE_NOT_ELIGIBLE",
				Message:    "چلهٔ انتخاب‌شده روی این ماشین فعال یا در دو چلهٔ اخیر آن نیست؛ ابتدا ثبت گره/چله را بررسی کن.",
				NextAction: &supervisorNext{Tab: "gere", Label: "بررسی گره"},
			})
		case chelleErr != nil:
			unknownSupervisorEvaluation(&evaluation, "خواندن چلهٔ ماشین انجام نشد؛ نمی‌توانم وضعیت را تعیین کنم.")
		case draft.ShomChelle != "" && !sameText(draft.ShomChelle, activeShom):
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-001", Decision: "GUIDE", ReasonCode: "CHELLE_NUMBER_MISMATCH",
				Message:    "شمارهٔ چله با چلهٔ انتخاب‌شده تطابق ندارد؛ چله را دوباره از فهرست انتخاب کن.",
				NextAction: &supervisorNext{Tab: "salon", Label: "انتخاب مجدد چله", Field: "chelle"},
			})
		case draft.HamChelle != "" && !sameText(draft.HamChelle, activeHambaft):
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-001", Decision: "GUIDE", ReasonCode: "WARP_BATCH_MISMATCH",
				Message:    "هم‌بافت چله با هم‌بافت ثبت‌شدهٔ این چله تطابق ندارد؛ مقدار را از شناسنامهٔ چله بردار.",
				NextAction: &supervisorNext{Tab: "salon", Label: "بازبینی هم‌بافت چله", Field: "ham_chelle"},
			})
		default:
			setSupervisorStep(&evaluation, "chelle_eligible", "done", fmt.Sprintf("chelle:%d gere:%s", chelleID, activeHambaft))
			if draft.HamChelle == "" {
				missing = append(missing, "هم‌بافت چله")
			}
		}
	}
	if len(evaluation.Findings) > 0 {
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	if len(missing) > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-002", Decision: "GUIDE", ReasonCode: "DRAFT_INCOMPLETE",
			Message: "این موارد را کامل کن: " + strings.Join(missing, "، ") + ".",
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

	formulaValid := finiteSalonNumber(draft.TarPercent) && finiteSalonNumber(draft.PodPercent) &&
		formulaIsValid(draft.TarPercent, draft.PodPercent) && draft.TarPercent > 0 && draft.PodPercent > 0
	if !formulaValid {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-003", Decision: "GUIDE", ReasonCode: "FORMULA_INVALID",
			Message:    "درصد تار و پود باید هر دو بیشتر از صفر و جمعشان دقیقاً ۱۰۰ باشد.",
			NextAction: &supervisorNext{Tab: "salon", Label: "بازبینی فرمول", Field: "formula"},
		})
	} else {
		if draft.HamPod == "" {
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-002", Decision: "GUIDE", ReasonCode: "DRAFT_INCOMPLETE",
				Message:    "هم‌بافت پود را انتخاب کن.",
				NextAction: &supervisorNext{Tab: "salon", Label: "انتخاب هم‌بافت پود", Field: "ham_pod"},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
		knownFormula, formulaErr := a.resolveChelleFormula(machine, activeShom, kalaName, activeHambaft, draft.HamPod)
		if formulaErr != nil {
			if errors.Is(formulaErr, sql.ErrNoRows) {
				addSupervisorFinding(&evaluation, supervisorSalonNumber{
					RuleID: "E-004", Decision: "GUIDE", ReasonCode: "FORMULA_NOT_AVAILABLE",
					Message: "چلهٔ فعال برای بررسی فرمول در دسترس نیست؛ وضعیت چله/گره را دوباره بررسی کن.",
				})
			} else {
				unknownSupervisorEvaluation(&evaluation, "خواندن فرمول این چله انجام نشد؛ نمی‌توانم وضعیت را تعیین کنم.")
			}
		} else if !knownFormula.Configured && !draft.FormulaConfirmed {
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "E-004", Decision: "GUIDE", ReasonCode: "FORMULA_CONFIRMATION_REQUIRED",
				Message:    "برای این ترکیب چله/کالا/هم‌بافت فرمول ذخیره‌شده‌ای نیست؛ درصدها را بازبینی و صریحاً تأیید کن.",
				NextAction: &supervisorNext{Tab: "salon", Label: "بازبینی فرمول", Field: "formula"},
			})
		}
		if formulaErr == nil && draft.HamPod != "" && (knownFormula.Configured || draft.FormulaConfirmed) && formulaValid {
			setSupervisorStep(&evaluation, "formula", "done", "source="+knownFormula.Source)
		}
	}

	if !formulaValid || draft.Weight <= 0 || chelleID == 0 || draft.HamPod == "" || draft.HamChelle == "" {
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	tx, txErr := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if txErr != nil {
		unknownSupervisorEvaluation(&evaluation, "آماده‌سازی خواندن موجودی انجام نشد؛ نتیجهٔ نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	defer tx.Rollback()

	stock, stockErr := a.readSalonMaterialStock(tx, machine, chelleID, activeShom)
	if stockErr != nil {
		unknownSupervisorEvaluation(&evaluation, "خواندن موجودی تار و پود انجام نشد؛ نتیجهٔ نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	warpRequired, weftRequired, requirementsValid := salonMaterialRequirements(draft.Weight, draft.TarPercent, draft.PodPercent)
	if !requirementsValid {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-003", Decision: "GUIDE", ReasonCode: "FORMULA_INVALID",
			Message:    "وزن یا درصد مصرف معتبر نیست؛ مقدار وزن و جمع ۱۰۰ درصد را بررسی کن.",
			NextAction: &supervisorNext{Tab: "salon", Label: "بازبینی وزن و فرمول", Field: "formula"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}

	warpAvailable := math.Max(stock.warpBalance, 0)
	warpCheck := decideSalonStock(warpRequired, warpAvailable, 0, salonWeftEpsilon)
	if !warpCheck.Allowed {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-005", Decision: "GUIDE", ReasonCode: "WARP_SHORTAGE",
			Message: fmt.Sprintf("مانده تار این چله کافی نیست؛ نیاز %s کیلوگرم و مانده قابل استفاده %s کیلوگرم است (%s کیلوگرم کسری). مصرف قبلی/وزن چله را بررسی کن.",
				supervisorFormatKg(warpRequired), supervisorFormatKg(warpAvailable), supervisorFormatKg(warpCheck.Deficit)),
			Numbers: map[string]float64{"required": warpRequired, "available": warpAvailable, "deficit": warpCheck.Deficit},
		})
	} else {
		setSupervisorStep(&evaluation, "warp_stock", "done", fmt.Sprintf("required=%.3f available=%.3f", warpRequired, warpAvailable))
	}

	allowed, weftAvailable, locked, weftErr := a.checkOnlineSalonWeftTx(tx, stock, machine, chelleID, activeShom, draft.HamPod, 0, weftRequired)
	if weftErr != nil {
		unknownSupervisorEvaluation(&evaluation, "خواندن موجودی هم‌بافت پود انجام نشد؛ نتیجهٔ نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	weftCheck := decideSalonStock(weftRequired, weftAvailable, 0, salonWeightToleranceKg)
	if !allowed || !weftCheck.Allowed {
		message := fmt.Sprintf("مانده هم‌بافت پود %s روی این ماشین کافی نیست؛ نیاز %s کیلوگرم و مانده قابل استفاده %s کیلوگرم است.",
			draft.HamPod, supervisorFormatKg(weftRequired), supervisorFormatKg(weftAvailable))
		if locked > salonWeftEpsilon {
			message += " بخشی از این مانده برای طاقه‌های آفلاین قفل شده است؛ نخ پود بیشتری به این چله تخصیص بده."
		}
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "E-006", Decision: "GUIDE", ReasonCode: "WEFT_SHORTAGE",
			Message:    message,
			Numbers:    map[string]float64{"required": weftRequired, "available": weftAvailable, "locked": locked},
			NextAction: &supervisorNext{Tab: "nakh-salon", Label: "ورود نخ سالن"},
		})
	} else {
		setSupervisorStep(&evaluation, "weft_stock", "done", fmt.Sprintf("required=%.3f available=%.3f", weftRequired, weftAvailable))
	}

	// E-005 alone is a GUIDE; stock checks never grant a BLOCK in this pilot.
	finishSupervisorEvaluation(&evaluation)
	return evaluation
}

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
