package main

import (
	"encoding/json"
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
	allowed, err := a.supervisorCanAccessTab(session, surface)
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !allowed {
		fail(w, http.StatusForbidden, "شما به این بخش دسترسی ندارید.")
		return
	}
	// The users POST/DELETE handlers require sessionIsAdmin after the users menu
	// check. Evaluating a user create/delete draft is the same mutation
	// preflight, so a non-admin with the users menu must not receive an ALLOW
	// from the coach either.
	if surface == "users" && !a.sessionIsAdmin(r) {
		fail(w, http.StatusForbidden, "این عملیات فقط برای مدیر سیستم مجاز است.")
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
		evaluation = a.evaluateSupervisorExpense(graph, session, draft)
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
