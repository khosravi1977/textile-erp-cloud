package main

import (
	"fmt"
	"time"

	"textile-operational-cycle/internal/supervisorgraph"
)

// supervisorInformationalTabs are the reviewed menu tabs that have a page
// guide and a graph workflow but no tenant-fact evaluator. Their coach path is
// intentionally informational only: it must not imply that any document,
// stock, session or tenant record was read.
var supervisorInformationalTabs = map[string]bool{
	"dashboard":     true,
	"advisor":       true,
	"reports":       true,
	"database":      true,
	"offline-salon": true,
}

const (
	supervisorInfoMode        = "informational"
	supervisorInfoOperation   = "page.informational_guide"
	supervisorInfoEvaluatorID = "evaluator:page-guide"
	supervisorInfoStepState   = "info"
	supervisorInfoSummary     = "این صفحه ارزیاب زندهٔ اسناد ندارد. این راهنمای اطلاعاتی فقط از گراف دانش و راهنمای ثابت صفحه می‌آید؛ وضعیت زندهٔ اسناد و موجودی بررسی نشد و نامعلوم است."
)

type supervisorInfoWorkflow struct {
	ID      string `json:"workflow_id"`
	Label   string `json:"label_fa"`
	Summary string `json:"summary_fa,omitempty"`
	Kind    string `json:"kind,omitempty"`
}

// supervisorInformationalEvaluation mirrors the live evaluation envelope so the
// coach UI can present it consistently, but adds the explicit non-live facts:
// mode is informational, live_state is UNKNOWN, live_state_checked is false,
// and there are no findings or tenant-derived numbers. Every field is derived
// from the embedded graph and the static page guide; no database is opened.
type supervisorInformationalEvaluation struct {
	Success          bool                     `json:"success"`
	Operation        string                   `json:"operation"`
	RuleSetVersion   string                   `json:"rule_set_version"`
	Mode             string                   `json:"mode"`
	GraphVersion     string                   `json:"graph_version"`
	Surface          string                   `json:"surface"`
	EvaluatorID      string                   `json:"evaluator_id"`
	WorkflowID       string                   `json:"workflow_id,omitempty"`
	WorkflowIDs      []string                 `json:"workflow_ids"`
	Workflows        []supervisorInfoWorkflow `json:"workflows"`
	AsOf             string                   `json:"as_of"`
	LiveState        string                   `json:"live_state"`
	LiveStateChecked bool                     `json:"live_state_checked"`
	GlobalStatus     string                   `json:"global_status"`
	Summary          string                   `json:"summary_fa"`
	Guide            supervisorPageGuide      `json:"guide"`
	FlowSteps        []supervisorStep         `json:"flow_steps"`
	Findings         []supervisorSalonNumber  `json:"findings"`
}

func supervisorIsInformationalTab(tab string) bool {
	return supervisorInformationalTabs[tab]
}

type supervisorInfoEvaluatorMeta struct {
	id             string
	ruleSetVersion string
}

// supervisorInfoEvaluator reads the reviewed page-guide Evaluator node
// directly. The graph loader only indexes evaluators with a live `surface`, so
// this graph-level evaluator is deliberately resolved from Nodes instead.
func supervisorInfoEvaluator(graph *supervisorgraph.Graph) (supervisorInfoEvaluatorMeta, bool) {
	for _, node := range graph.Nodes {
		if node.Type != "Evaluator" || node.ID != supervisorInfoEvaluatorID {
			continue
		}
		ruleSetVersion, _ := node.Attrs["rule_set_version"].(string)
		if ruleSetVersion == "" {
			return supervisorInfoEvaluatorMeta{}, false
		}
		return supervisorInfoEvaluatorMeta{id: node.ID, ruleSetVersion: ruleSetVersion}, true
	}
	return supervisorInfoEvaluatorMeta{}, false
}

func supervisorInfoWorkflows(graph *supervisorgraph.Graph, workflowIDs []string) []supervisorInfoWorkflow {
	byID := make(map[string]supervisorgraph.Node)
	for _, node := range graph.Nodes {
		if node.Type == "Workflow" {
			byID[node.ID] = node
		}
	}
	workflows := make([]supervisorInfoWorkflow, 0, len(workflowIDs))
	for _, workflowID := range workflowIDs {
		workflow := supervisorInfoWorkflow{ID: workflowID}
		if node, ok := byID["workflow:"+workflowID]; ok {
			workflow.Label = node.LabelFA
			workflow.Summary, _ = node.Attrs["summary_fa"].(string)
			workflow.Kind, _ = node.Attrs["kind"].(string)
		}
		workflows = append(workflows, workflow)
	}
	return workflows
}

// supervisorInfoSteps uses graph-defined workflow steps when they exist. The
// reviewed graph currently has no Step nodes for W-S07, W-S06 or W-O03, so the
// source-backed page-guide steps are returned instead, explicitly marked as
// informational rather than done/current/remaining live progress.
func supervisorInfoSteps(graph *supervisorgraph.Graph, workflowIDs []string, guide supervisorPageGuide) []supervisorStep {
	steps := make([]supervisorStep, 0, len(guide.Steps))
	for _, workflowID := range workflowIDs {
		for _, step := range graph.StepsForWorkflow(workflowID) {
			steps = append(steps, supervisorStep{
				Key: step.Key, Label: step.Label, State: supervisorInfoStepState,
				Evidence: "workflow:" + workflowID,
			})
		}
	}
	if len(steps) > 0 {
		return steps
	}
	for index, label := range guide.Steps {
		steps = append(steps, supervisorStep{
			Key: fmt.Sprintf("guide_step_%d", index+1), Label: label, State: supervisorInfoStepState,
			Evidence: "page-guide",
		})
	}
	return steps
}

// newSupervisorInformationalEvaluation builds the informational coach response.
// It takes only the tab and the static guide: it does not receive a session
// draft or an *app, so there is no path to a tenant database read here.
func newSupervisorInformationalEvaluation(tab string, guide supervisorPageGuide) (supervisorInformationalEvaluation, bool) {
	if !supervisorIsInformationalTab(tab) || guide.Tab != tab {
		return supervisorInformationalEvaluation{}, false
	}
	graph, err := supervisorgraph.Load()
	if err != nil {
		return supervisorInformationalEvaluation{}, false
	}
	evaluator, ok := supervisorInfoEvaluator(graph)
	if !ok {
		return supervisorInformationalEvaluation{}, false
	}
	workflowIDs := graph.WorkflowIDsForPage(tab)
	if len(workflowIDs) == 0 {
		return supervisorInformationalEvaluation{}, false
	}
	steps := supervisorInfoSteps(graph, workflowIDs, guide)
	if len(steps) == 0 {
		return supervisorInformationalEvaluation{}, false
	}
	return supervisorInformationalEvaluation{
		Success:          true,
		Operation:        supervisorInfoOperation,
		RuleSetVersion:   evaluator.ruleSetVersion,
		Mode:             supervisorInfoMode,
		GraphVersion:     graph.GraphVersion,
		Surface:          tab,
		EvaluatorID:      evaluator.id,
		WorkflowID:       workflowIDs[0],
		WorkflowIDs:      workflowIDs,
		Workflows:        supervisorInfoWorkflows(graph, workflowIDs),
		AsOf:             time.Now().UTC().Format(time.RFC3339),
		LiveState:        "UNKNOWN",
		LiveStateChecked: false,
		GlobalStatus:     "UNKNOWN",
		Summary:          supervisorInfoSummary,
		Guide:            guide,
		FlowSteps:        steps,
		Findings:         []supervisorSalonNumber{},
	}, true
}
