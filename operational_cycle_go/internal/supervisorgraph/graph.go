// Package supervisorgraph loads the reviewed knowledge graph for the read-only
// JoJo supervisory coach. The JSON is an embedded design artifact; it is not a
// policy authority and never widens an API permission.
package supervisorgraph

import (
	_ "embed"
	"encoding/json"
	"errors"
	"sort"
	"sync"
)

//go:embed operational_knowledge_graph.json
var embedded []byte

// Node is one node of the reviewed operational knowledge graph.
type Node struct {
	ID      string         `json:"id"`
	Type    string         `json:"type"`
	LabelFA string         `json:"label_fa"`
	Attrs   map[string]any `json:"attrs"`
}

// Edge is a typed, evidence-bearing relationship between two nodes.
type Edge struct {
	From      string `json:"from"`
	Type      string `json:"type"`
	To        string `json:"to"`
	Evidence  string `json:"evidence,omitempty"`
	Certainty string `json:"certainty,omitempty"`
}

// Evaluator describes the graph entry for a live surface coach.
type Evaluator struct {
	ID             string
	Surface        string
	PageID         string
	WorkflowID     string
	RuleSetVersion string
	Mode           string
	ActiveRules    map[string]bool
}

// Step is a graph-defined step of a workflow.
type Step struct {
	ID       string
	Key      string
	Label    string
	Workflow string
	Order    int
}

// Graph is an indexed, immutable view of the embedded artifact.
type Graph struct {
	GraphVersion string
	Baseline     string
	Nodes        []Node
	Edges        []Edge
	nodeByID     map[string]Node
	activeByEval map[string]map[string]bool
	evaluators   map[string]Evaluator
	steps        map[string][]Step
}

// Summary is the small metadata surface exposed to the HTTP layer.
type Summary struct {
	GraphVersion string `json:"graph_version"`
	Baseline     string `json:"baseline_commit"`
	Pages        int    `json:"pages"`
	Workflows    int    `json:"workflows"`
	Routes       int    `json:"routes"`
	Tables       int    `json:"tables"`
	Rules        int    `json:"rules"`
	States       int    `json:"states"`
}

var (
	loadOnce sync.Once
	loaded   *Graph
	loadErr  error
)

// Load returns the indexed graph. A malformed embedded artifact is a startup
// error for callers, never a silently empty graph.
func Load() (*Graph, error) {
	loadOnce.Do(func() {
		var raw struct {
			GraphVersion string `json:"graph_version"`
			Baseline     struct {
				Commit string `json:"commit"`
			} `json:"baseline"`
			Nodes []Node `json:"nodes"`
			Edges []Edge `json:"edges"`
		}
		if err := json.Unmarshal(embedded, &raw); err != nil {
			loadErr = err
			return
		}
		if raw.GraphVersion == "" || raw.Baseline.Commit == "" || len(raw.Nodes) == 0 {
			loadErr = errors.New("supervisorgraph: incomplete embedded graph")
			return
		}
		graph := &Graph{
			GraphVersion: raw.GraphVersion,
			Baseline:     raw.Baseline.Commit,
			Nodes:        raw.Nodes,
			Edges:        raw.Edges,
			nodeByID:     make(map[string]Node, len(raw.Nodes)),
			activeByEval: map[string]map[string]bool{},
			evaluators:   map[string]Evaluator{},
			steps:        map[string][]Step{},
		}
		for _, n := range raw.Nodes {
			graph.nodeByID[n.ID] = n
		}
		for _, e := range raw.Edges {
			if e.Type == "active_in_pilot" {
				if graph.activeByEval[e.To] == nil {
					graph.activeByEval[e.To] = map[string]bool{}
				}
				graph.activeByEval[e.To][trimPrefix(e.From, "rule:")] = true
			}
		}
		for _, n := range raw.Nodes {
			if n.Type == "Evaluator" {
				surface := stringAttr(n.Attrs, "surface")
				if surface == "" {
					continue
				}
				ev := Evaluator{
					ID:             n.ID,
					Surface:        surface,
					PageID:         stringAttr(n.Attrs, "page_id"),
					WorkflowID:     stringAttr(n.Attrs, "workflow_id"),
					RuleSetVersion: stringAttr(n.Attrs, "rule_set_version"),
					Mode:           stringAttr(n.Attrs, "mode"),
					ActiveRules:    graph.activeByEval[n.ID],
				}
				if ev.RuleSetVersion == "" || ev.WorkflowID == "" {
					loadErr = errors.New("supervisorgraph: evaluator lacks workflow/version: " + n.ID)
					return
				}
				graph.evaluators[surface] = ev
			}
			if n.Type == "Step" {
				workflow := stringAttr(n.Attrs, "workflow")
				graph.steps[workflow] = append(graph.steps[workflow], Step{
					ID: n.ID, Key: stringAttr(n.Attrs, "step_key"), Label: n.LabelFA,
					Workflow: workflow, Order: intAttr(n.Attrs, "order"),
				})
			}
		}
		for workflow := range graph.steps {
			sort.SliceStable(graph.steps[workflow], func(i, j int) bool {
				return graph.steps[workflow][i].Order < graph.steps[workflow][j].Order
			})
		}
		loaded = graph
	})
	return loaded, loadErr
}

// MustLoad is for main/route wiring where an invalid embedded artifact should
// fail fast. Tests call Load and assert the error instead.
func MustLoad() *Graph {
	g, err := Load()
	if err != nil {
		panic(err)
	}
	return g
}

// EvaluatorForSurface returns the graph-defined live coach for a menu surface.
func (g *Graph) EvaluatorForSurface(surface string) (Evaluator, bool) {
	ev, ok := g.evaluators[surface]
	return ev, ok
}

// StepsForWorkflow returns graph-defined steps sorted by their order field.
func (g *Graph) StepsForWorkflow(workflowID string) []Step {
	return g.steps[workflowID]
}

// WorkflowIDsForPage returns workflows linked by the graph's
// page --supports_workflow--> workflow edges.
func (g *Graph) WorkflowIDsForPage(tab string) []string {
	pageID := "page:" + tab
	var ids []string
	for _, e := range g.Edges {
		if e.From == pageID && e.Type == "supports_workflow" {
			ids = append(ids, trimPrefix(e.To, "workflow:"))
		}
	}
	sort.Strings(ids)
	return ids
}

// HasActiveRule answers whether the graph marks a rule active for evaluatorID.
func (g *Graph) HasActiveRule(evaluatorID, ruleID string) bool {
	return g.activeByEval[evaluatorID][ruleID]
}

// ExplainPath is the compact graph route shown with a finding.
func (g *Graph) ExplainPath(evaluatorID, ruleID string) []string {
	ev, ok := g.evaluatorsByID(evaluatorID)
	if !ok {
		return nil
	}
	pageID := ev.PageID
	if pageID == "" {
		pageID = "page:" + ev.Surface
	}
	return []string{pageID, evaluatorID,
		"workflow:" + ev.WorkflowID, "rule:" + ruleID}
}

func (g *Graph) evaluatorsByID(id string) (Evaluator, bool) {
	for _, ev := range g.evaluators {
		if ev.ID == id {
			return ev, true
		}
	}
	return Evaluator{}, false
}

// Summary reports graph size metadata without leaking facts or data.
func (g *Graph) Summary() Summary {
	counts := map[string]int{}
	for _, n := range g.Nodes {
		counts[n.Type]++
	}
	return Summary{
		GraphVersion: g.GraphVersion, Baseline: g.Baseline,
		Pages: counts["Page"], Workflows: counts["Workflow"], Routes: counts["Route"],
		Tables: counts["Table"], Rules: counts["Rule"], States: counts["State"],
	}
}

func stringAttr(attrs map[string]any, key string) string {
	value, _ := attrs[key].(string)
	return value
}

func intAttr(attrs map[string]any, key string) int {
	switch value := attrs[key].(type) {
	case float64:
		return int(value)
	case int:
		return value
	default:
		return 0
	}
}

func trimPrefix(value, prefix string) string {
	if len(value) >= len(prefix) && value[:len(prefix)] == prefix {
		return value[len(prefix):]
	}
	return value
}
