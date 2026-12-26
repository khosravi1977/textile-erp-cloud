package supervisorgraph

import (
	"bytes"
	"os"
	"testing"
)

func TestEmbeddedGraphIsCurrentReviewedArtifact(t *testing.T) {
	graph, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if graph.GraphVersion != "0.16.0" {
		t.Fatalf("graph version = %q", graph.GraphVersion)
	}
	if len(graph.Baseline) != 40 {
		t.Fatalf("baseline should be a full git SHA: %q", graph.Baseline)
	}
	summary := graph.Summary()
	if summary.Pages != 24 || summary.Workflows != 27 || summary.Routes != 68 ||
		summary.Tables != 64 || summary.Rules != 71 || summary.States != 25 {
		t.Fatalf("unexpected graph summary: %+v", summary)
	}
	reviewed, err := os.ReadFile("../../../docs/operational-supervisor/OPERATIONAL-KNOWLEDGE-GRAPH.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(reviewed, embedded) {
		t.Fatal("embedded graph differs from the reviewed docs artifact; run build_knowledge_graph.py and copy it")
	}
}

func TestCoachEvaluatorsAndStepsComeFromGraph(t *testing.T) {
	graph, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		surface, evaluator, workflow, version string
		active, steps                         int
	}{
		{"salon", "evaluator:salon-state", "W-E01", "jojo-guide-pilot-0.1.0", 7, 5},
		{"chelle", "evaluator:coach-chel", "W-B02", "jojo-coach-0.1.0", 5, 4},
		{"gere", "evaluator:coach-gere", "W-C01", "jojo-coach-0.1.0", 5, 4},
		{"nakh-salon", "evaluator:coach-weft", "W-D01", "jojo-coach-0.1.0", 7, 5},
	}
	for _, tc := range cases {
		ev, ok := graph.EvaluatorForSurface(tc.surface)
		if !ok {
			t.Fatalf("missing evaluator for %s", tc.surface)
		}
		if ev.ID != tc.evaluator || ev.WorkflowID != tc.workflow || ev.RuleSetVersion != tc.version {
			t.Fatalf("%s evaluator mismatch: %+v", tc.surface, ev)
		}
		if len(ev.ActiveRules) != tc.active {
			t.Fatalf("%s active rules = %d, want %d", tc.surface, len(ev.ActiveRules), tc.active)
		}
		if len(graph.StepsForWorkflow(tc.workflow)) != tc.steps {
			t.Fatalf("%s step count = %d, want %d", tc.workflow, len(graph.StepsForWorkflow(tc.workflow)), tc.steps)
		}
		if path := graph.ExplainPath(tc.evaluator, "E-002"); len(path) != 4 || path[0] != "page:"+tc.surface {
			t.Fatalf("unexpected explain path: %v", path)
		}
		if path := graph.ExplainPath(tc.evaluator, "E-002"); path[1] != tc.evaluator {
			t.Fatalf("evaluator id was prefixed twice: %v", path)
		}
	}
	waste, ok := graph.EvaluatorForSurface("waste")
	if !ok || waste.PageID != "page:consumption" {
		t.Fatalf("waste surface page mapping missing: %+v", waste)
	}
	if path := graph.ExplainPath(waste.ID, "E-011"); len(path) != 4 || path[0] != "page:consumption" {
		t.Fatalf("waste explain path wrong: %v", path)
	}
	if !graph.HasActiveRule("evaluator:coach-chel", "B-001") || graph.HasActiveRule("evaluator:coach-chel", "E-001") {
		t.Fatal("active-rule graph lookup is wrong")
	}
	salonWorkflows := graph.WorkflowIDsForPage("salon")
	if len(salonWorkflows) != 3 {
		t.Fatalf("salon graph workflows = %v", salonWorkflows)
	}
}
