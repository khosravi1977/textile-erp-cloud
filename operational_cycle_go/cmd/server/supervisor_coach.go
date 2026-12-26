package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"textile-operational-cycle/internal/supervisorgraph"
)

// supervisorEvaluate is a read-only computation. A POST body avoids putting a
// growing draft into URLs, but the intent is a query: no document, stock, lease
// or reservation is written here.
func (a *app) supervisorEvaluate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	session, ok := a.currentSession(r)
	if !ok {
		fail(w, http.StatusUnauthorized, "نشست شما معتبر نیست. دوباره وارد شوید.")
		return
	}
	var request struct {
		Surface string          `json:"surface"`
		Draft   json.RawMessage `json:"draft"`
	}
	if !decode(w, r, &request) {
		return
	}
	surface := strings.TrimSpace(request.Surface)
	graph, err := supervisorgraph.Load()
	if err != nil {
		fail(w, http.StatusInternalServerError, "گراف دانش جوجو در دسترس نیست.")
		return
	}
	evaluator, found := graph.EvaluatorForSurface(surface)
	if !found {
		fail(w, http.StatusNotFound, "این صفحه ارزیابی زنده ندارد.")
		return
	}
	accessTab := surface
	if surface == "waste" {
		accessTab = "consumption"
	}
	allowed, err := a.supervisorCanAccessTab(session, accessTab)
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !allowed {
		fail(w, http.StatusForbidden, "شما به این بخش دسترسی ندارید.")
		return
	}
	if len(request.Draft) == 0 || string(request.Draft) == "null" {
		request.Draft = []byte("{}")
	}

	var evaluation supervisorEvaluation
	switch surface {
	case "salon":
		var draft supervisorSalonDraft
		if err := json.Unmarshal(request.Draft, &draft); err != nil {
			fail(w, http.StatusBadRequest, "دادهٔ ارسالی معتبر نیست.")
			return
		}
		evaluation = a.evaluateSupervisorSalonSalon(r.Context(), draft)
	case "chelle":
		var draft supervisorChelleDraft
		if err := json.Unmarshal(request.Draft, &draft); err != nil {
			fail(w, http.StatusBadRequest, "دادهٔ ارسالی معتبر نیست.")
			return
		}
		evaluation = a.evaluateSupervisorChelle(graph, draft)
	case "gere":
		var draft supervisorGereDraft
		if err := json.Unmarshal(request.Draft, &draft); err != nil {
			fail(w, http.StatusBadRequest, "دادهٔ ارسالی معتبر نیست.")
			return
		}
		evaluation = a.evaluateSupervisorGere(graph, draft)
	case "nakh-salon":
		var draft supervisorNakhSalonDraft
		if err := json.Unmarshal(request.Draft, &draft); err != nil {
			fail(w, http.StatusBadRequest, "دادهٔ ارسالی معتبر نیست.")
			return
		}
		evaluation = a.evaluateSupervisorNakhSalon(r.Context(), graph, draft)
	case "waste":
		var draft supervisorWasteDraft
		if err := json.Unmarshal(request.Draft, &draft); err != nil {
			fail(w, http.StatusBadRequest, "دادهٔ ارسالی معتبر نیست.")
			return
		}
		evaluation = a.evaluateSupervisorWaste(graph, draft)
	case "formulas":
		var draft supervisorFormulaDraft
		if err := json.Unmarshal(request.Draft, &draft); err != nil {
			fail(w, http.StatusBadRequest, "دادهٔ ارسالی معتبر نیست.")
			return
		}
		evaluation = a.evaluateSupervisorFormula(graph, draft)
	case "out-invoice":
		var draft supervisorOutInvoiceDraft
		if err := json.Unmarshal(request.Draft, &draft); err != nil {
			fail(w, http.StatusBadRequest, "دادهٔ ارسالی معتبر نیست.")
			return
		}
		evaluation = a.evaluateSupervisorOutInvoice(r.Context(), graph, draft)
	case "nakh-vor":
		var draft supervisorYarnInDraft
		if err := json.Unmarshal(request.Draft, &draft); err != nil {
			fail(w, http.StatusBadRequest, "دادهٔ ارسالی معتبر نیست.")
			return
		}
		evaluation = a.evaluateSupervisorYarnIn(graph, draft)
	case "yarn-out":
		var draft supervisorYarnOutDraft
		if err := json.Unmarshal(request.Draft, &draft); err != nil {
			fail(w, http.StatusBadRequest, "دادهٔ ارسالی معتبر نیست.")
			return
		}
		evaluation = a.evaluateSupervisorYarnOut(graph, draft)
	case "empty-beam-out":
		var draft supervisorEmptyBeamDraft
		if err := json.Unmarshal(request.Draft, &draft); err != nil {
			fail(w, http.StatusBadRequest, "دادهٔ ارسالی معتبر نیست.")
			return
		}
		evaluation = a.evaluateSupervisorEmptyBeam(graph, draft)
	case "expenses":
		var draft supervisorExpenseDraft
		if err := json.Unmarshal(request.Draft, &draft); err != nil {
			fail(w, http.StatusBadRequest, "دادهٔ ارسالی معتبر نیست.")
			return
		}
		evaluation = a.evaluateSupervisorExpense(graph, draft)
	case "spare-parts":
		var draft supervisorSparePartDraft
		if err := json.Unmarshal(request.Draft, &draft); err != nil {
			fail(w, http.StatusBadRequest, "دادهٔ ارسالی معتبر نیست.")
			return
		}
		evaluation = a.evaluateSupervisorSparePart(graph, draft)
	case "machinery-services":
		var draft supervisorMachineryServiceDraft
		if err := json.Unmarshal(request.Draft, &draft); err != nil {
			fail(w, http.StatusBadRequest, "دادهٔ ارسالی معتبر نیست.")
			return
		}
		evaluation = a.evaluateSupervisorMachineryService(graph, draft)
	case "v-kh-moto":
		var draft supervisorMiscMovementDraft
		if err := json.Unmarshal(request.Draft, &draft); err != nil {
			fail(w, http.StatusBadRequest, "دادهٔ ارسالی معتبر نیست.")
			return
		}
		evaluation = a.evaluateSupervisorMiscMovement(graph, draft)
	case "users":
		var draft supervisorUserDraft
		if err := json.Unmarshal(request.Draft, &draft); err != nil {
			fail(w, http.StatusBadRequest, "دادهٔ ارسالی معتبر نیست.")
			return
		}
		evaluation = a.evaluateSupervisorUser(graph, draft)
	case "initial":
		var draft supervisorInitialDraft
		if err := json.Unmarshal(request.Draft, &draft); err != nil {
			fail(w, http.StatusBadRequest, "دادهٔ ارسالی معتبر نیست.")
			return
		}
		evaluation = a.evaluateSupervisorInitial(graph, draft)
	default:
		fail(w, http.StatusNotFound, "این صفحه ارزیابی زنده ندارد.")
		return
	}
	evaluation.GraphVersion = graph.GraphVersion
	evaluation.Surface = surface
	evaluation.EvaluatorID = evaluator.ID
	evaluation.WorkflowID = evaluator.WorkflowID
	evaluation.RuleSetVersion = evaluator.RuleSetVersion
	evaluation.Mode = evaluator.Mode
	for i := range evaluation.Findings {
		if len(evaluation.Findings[i].ExplainPath) == 0 {
			evaluation.Findings[i].ExplainPath = graph.ExplainPath(evaluator.ID, evaluation.Findings[i].RuleID)
		}
	}
	writeJSON(w, evaluation)
}

func supervisorGraphSteps(graph *supervisorgraph.Graph, workflowID string) []supervisorStep {
	raw := graph.StepsForWorkflow(workflowID)
	steps := make([]supervisorStep, 0, len(raw))
	for _, step := range raw {
		steps = append(steps, supervisorStep{Key: step.Key, Label: step.Label, State: "remaining"})
	}
	return steps
}

func newSupervisorCoachEvaluation(graph *supervisorgraph.Graph, surface, operation string) (supervisorEvaluation, bool) {
	evaluator, ok := graph.EvaluatorForSurface(surface)
	if !ok {
		return supervisorEvaluation{}, false
	}
	return supervisorEvaluation{
		Success: true, Operation: operation, RuleSetVersion: evaluator.RuleSetVersion,
		Mode: evaluator.Mode, GraphVersion: graph.GraphVersion,
		Surface: surface, EvaluatorID: evaluator.ID, WorkflowID: evaluator.WorkflowID,
		AsOf:     time.Now().UTC().Format(time.RFC3339),
		Steps:    supervisorGraphSteps(graph, evaluator.WorkflowID),
		Findings: []supervisorSalonNumber{},
	}, true
}

func addSupervisorUnknown(evaluation *supervisorEvaluation, message string) {
	addSupervisorFinding(evaluation, supervisorSalonNumber{
		RuleID: "G-002", Decision: "UNKNOWN", ReasonCode: "FACTS_UNAVAILABLE",
		Message: message,
	})
}

func supervisorMissingList(values []string) string {
	return strings.Join(values, "، ")
}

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

func (a *app) evaluateSupervisorChelle(graph *supervisorgraph.Graph, draft supervisorChelleDraft) supervisorEvaluation {
	evaluation, _ := newSupervisorCoachEvaluation(graph, "chelle", "production_chelle.create")
	if draft.ID > 0 || draft.EditingID > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "PILOT-EDIT-001", Decision: "UNKNOWN", ReasonCode: "EDIT_NOT_SUPPORTED",
			Message: "راهنمای زنده فعلاً فقط برای ثبت چلهٔ جدید است؛ برای ویرایش از اعتبارسنجی خود فرم و سرور استفاده کن.",
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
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
	setSupervisorStep(&evaluation, "draft_fields", "done", "fields=complete")

	var duplicate int64
	if err := a.queryRow(`SELECT COUNT(*) FROM chelle WHERE LOWER(shom_chelle)=LOWER(?)`, shom).Scan(&duplicate); err != nil {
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

	beamQuery := `SELECT COUNT(*) FROM empty_beam_out e WHERE e.chellepich_name=? AND e.kod_navard=? AND ` + emptyBeamPendingMatch
	beamArgs := []any{pichName, beamCode}
	if draft.BeamExitID > 0 {
		beamQuery += ` AND e.id_empty_beam_out=?`
		beamArgs = append(beamArgs, draft.BeamExitID)
	}
	var openBeams int64
	if err := a.queryRow(beamQuery, beamArgs...).Scan(&openBeams); err != nil {
		addSupervisorUnknown(&evaluation, "خواندن خروج نورد/چله‌پیچ انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if openBeams == 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "B-001", Decision: "GUIDE", ReasonCode: "OPEN_BEAM_MISSING",
			Message:    fmt.Sprintf("برای نورد %s و چله‌پیچ %s خروج باز و برگشت‌نشده پیدا نشد؛ ابتدا «خروج نورد خالی» را برای همین نورد و چله‌پیچ ثبت کن.", beamCode, pichName),
			NextAction: &supervisorNext{Tab: "empty-beam-out", Label: "ثبت خروج نورد خالی"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	setSupervisorStep(&evaluation, "open_beam", "done", "open_beam_exit=true")

	sent, returned := a.warperYarnAmounts(pichName, moshName, hambaft, nakhName, 0)
	available := math.Max(sent-returned, 0)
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
	setSupervisorStep(&evaluation, "yarn_balance", "done", fmt.Sprintf("sent=%.3f returned=%.3f available=%.3f", sent, returned, available))
	finishSupervisorEvaluation(&evaluation)
	return evaluation
}

type supervisorGereDraft struct {
	ID        int64  `json:"id"`
	EditingID int64  `json:"editing_id"`
	GerezanID int64  `json:"gerezan_id"`
	ChelleID  int64  `json:"chelle_id"`
	Machine   string `json:"machine"`
}

func (a *app) evaluateSupervisorGere(graph *supervisorgraph.Graph, draft supervisorGereDraft) supervisorEvaluation {
	evaluation, _ := newSupervisorCoachEvaluation(graph, "gere", "production_gere.create")
	if draft.ID > 0 || draft.EditingID > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "PILOT-EDIT-001", Decision: "UNKNOWN", ReasonCode: "EDIT_NOT_SUPPORTED",
			Message: "راهنمای زنده فعلاً فقط برای ثبت گرهٔ جدید است؛ برای ویرایش از اعتبارسنجی خود فرم و سرور استفاده کن.",
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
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
	setSupervisorStep(&evaluation, "draft_fields", "done", "fields=complete")
	activeMachine = normalizeStoredMachine(activeMachine)
	if activeMachine != "" && !sameGereMachine(activeMachine, machine) {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "C-001", Decision: "GUIDE", ReasonCode: "CHELLE_ACTIVE_ON_ANOTHER_MACHINE",
			Message: fmt.Sprintf("این چله هم‌اکنون روی ماشین %s فعال است و نمی‌توان آن را روی ماشین %s گره زد.", canonicalGereMachine(activeMachine), machine),
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	rows, err := a.query(`SELECT COALESCE(g.machin_gere,''), COALESCE(g.shom_chelle_gere,''), COALESCE(g.chelle_id_gere,0)
		FROM gere g WHERE g.id_gere<>0 AND (COALESCE(g.chelle_id_gere,0)=? OR (COALESCE(g.chelle_id_gere,0)=0 AND LOWER(TRIM(COALESCE(g.shom_chelle_gere,'')))<>'' AND LOWER(TRIM(g.shom_chelle_gere))=LOWER(TRIM(?))))`, draft.ChelleID, shom)
	if err != nil {
		addSupervisorUnknown(&evaluation, "خواندن سابقهٔ گره انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	defer rows.Close()
	sameMachineCount := 0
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

type supervisorNakhSalonDraft struct {
	ID                 int64   `json:"id"`
	EditingID          int64   `json:"editing_id"`
	Machine            string  `json:"machine"`
	HamNakh            string  `json:"ham_nakh"`
	Weight             float64 `json:"weight"`
	ChelleID           int64   `json:"chelle_id"`
	MoshName           string  `json:"mosh_name"`
	NakhName           string  `json:"nakh_name"`
	VorKhor            string  `json:"vor_khor"`
	AllowOwnerMismatch bool    `json:"allow_owner_mismatch"`
}

func (a *app) evaluateSupervisorNakhSalon(ctx context.Context, graph *supervisorgraph.Graph, draft supervisorNakhSalonDraft) supervisorEvaluation {
	evaluation, _ := newSupervisorCoachEvaluation(graph, "nakh-salon", "production_weft.create")
	if draft.ID > 0 || draft.EditingID > 0 {
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: "PILOT-EDIT-001", Decision: "UNKNOWN", ReasonCode: "EDIT_NOT_SUPPORTED",
			Message: "راهنمای زنده فعلاً فقط برای ثبت تخصیص/مرجوعی جدید است؛ برای ویرایش از اعتبارسنجی خود فرم و سرور استفاده کن.",
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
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
	if err := a.queryRow(`SELECT shom_chelle,COALESCE(machin_chelle,''),COALESCE(mosh_chelle,'') FROM chelle WHERE id_chelle=?`, draft.ChelleID).Scan(&shom, &activeMachine, &chelleOwner); err != nil {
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
	setSupervisorStep(&evaluation, "draft_fields", "done", "fields=complete")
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
	if err := a.queryRow(`SELECT COUNT(*) FROM mosh_name WHERE name_mosh=?`, mosh).Scan(&ownerExists); err != nil {
		addSupervisorUnknown(&evaluation, "خواندن مالک نخ انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	if err := a.queryRow(`SELECT COUNT(*) FROM nakh_name WHERE name_nakh_name=?`, nakh).Scan(&yarnExists); err != nil {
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
	if vorKhor == "vorud" {
		available := a.warehouseYarnBalance(mosh, ham, nakh, 0, 0)
		if draft.Weight > available+0.001 {
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "D-003", Decision: "GUIDE", ReasonCode: "WAREHOUSE_SHORTAGE",
				Message: fmt.Sprintf("موجودی انبار این نخ کافی نیست؛ نیاز %s کیلوگرم و موجودی قابل تخصیص %s کیلوگرم است.", supervisorFormatKg(draft.Weight), supervisorFormatKg(available)),
				Numbers: map[string]float64{"required": draft.Weight, "available": available, "deficit": draft.Weight - available},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
	} else {
		assigned := a.machineYarnBalance(machine, draft.ChelleID, shom, mosh, ham, nakh, 0)
		if draft.Weight > assigned+0.001 {
			addSupervisorFinding(&evaluation, supervisorSalonNumber{
				RuleID: "D-003", Decision: "GUIDE", ReasonCode: "MACHINE_WEFT_SHORTAGE",
				Message: fmt.Sprintf("وزن مرجوعی از مانده پود روی ماشین بیشتر است؛ مانده قابل مرجوع %s کیلوگرم و وزن واردشده %s کیلوگرم است.", supervisorFormatKg(assigned), supervisorFormatKg(draft.Weight)),
				Numbers: map[string]float64{"required": draft.Weight, "available": assigned, "deficit": draft.Weight - assigned},
			})
			finishSupervisorEvaluation(&evaluation)
			return evaluation
		}
	}

	// The same conflict helper as the write handler, but in a read-only
	// transaction. It captures offline reservations before we say "ready".
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		addSupervisorUnknown(&evaluation, "آماده‌سازی خواندن رزروهای پود انجام نشد؛ نتیجه نامعلوم است.")
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	defer tx.Rollback()
	finalWeight := draft.Weight
	if vorKhor == "khoroj" {
		finalWeight = -draft.Weight
	}
	conflict, err := a.hallChangeConflict(tx, 0, hallStockKey{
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
		addSupervisorFinding(&evaluation, supervisorSalonNumber{
			RuleID: ruleID, Decision: "GUIDE", ReasonCode: reason,
			Message:    conflict,
			NextAction: &supervisorNext{Tab: "nakh-salon", Label: "بازبینی مانده و رزرو پود"},
		})
		finishSupervisorEvaluation(&evaluation)
		return evaluation
	}
	setSupervisorStep(&evaluation, "stock", "done", fmt.Sprintf("movement=%s weight=%.3f", vorKhor, draft.Weight))
	finishSupervisorEvaluation(&evaluation)
	return evaluation
}
