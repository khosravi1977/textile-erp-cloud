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
	Delete           bool    `json:"delete"`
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
	deleteValue := strings.ToLower(strings.TrimSpace(values.Get("delete")))
	draft.Delete = deleteValue == "1" || deleteValue == "true"
	if draft.Delete {
		// salonByPath()'s DELETE branch reads only the URL id. The other salon
		// form fields do not apply, so a malformed one must not hide the
		// delete preflight behind a 400. id wins over editing_id, like edit.
		var err error
		if draft.ID, err = parseSupervisorInt(values, "id"); err != nil {
			return draft, err
		}
		if draft.EditingID, err = parseSupervisorInt(values, "editing_id"); err != nil {
			return draft, err
		}
		return draft, nil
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
	if draft.Delete {
		return a.evaluateSupervisorSalonDelete(ctx, draft)
	}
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
	// The JSON evaluate route does not pass through parseSupervisorSalonDraft,
	// so repeat salon()'s digit normalisation before any comparison. The
	// create-form GET path is normalised twice; machineDigits is idempotent.
	draft.HamPod = machineDigits(draft.HamPod)
	draft.HamChelle = machineDigits(draft.HamChelle)
	draft.ShomChelle = machineDigits(draft.ShomChelle)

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
