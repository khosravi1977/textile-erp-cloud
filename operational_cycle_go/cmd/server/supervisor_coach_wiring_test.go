package main

import (
	"net/http"
	"testing"
)

func TestSupervisorEvaluateWiredForAdditionalCoaches(t *testing.T) {
	_, mux, token := newSupervisorSalonTestApp(t)
	cases := []struct {
		surface, evaluator, workflow string
		steps                        int
	}{
		{"waste", "evaluator:coach-waste", "W-E02", 4},
		{"formulas", "evaluator:coach-formula", "W-E03", 4},
		{"out-invoice", "evaluator:coach-outbound", "W-I01", 5},
		{"nakh-vor", "evaluator:coach-yarn-in", "W-A01", 4},
		{"yarn-out", "evaluator:coach-yarn-out", "W-A02", 4},
		{"empty-beam-out", "evaluator:coach-empty-beam", "W-B01", 4},
		{"expenses", "evaluator:coach-expense", "W-J01", 4},
		{"spare-parts", "evaluator:coach-spare-part", "W-S04", 4},
		{"machinery-services", "evaluator:coach-machinery-service", "W-S03", 4},
		{"v-kh-moto", "evaluator:coach-misc-movement", "W-S02", 4},
		{"users", "evaluator:coach-user", "W-S05", 4},
		{"initial", "evaluator:coach-initial", "W-S01", 4},
	}
	for _, tc := range cases {
		record, evaluation := postSupervisorEvaluate(t, mux, token, tc.surface, map[string]any{})
		if record.Code != http.StatusOK || !evaluation.Success {
			t.Fatalf("%s dispatch failed: %d %s", tc.surface, record.Code, record.Body.String())
		}
		if evaluation.GraphVersion != "0.13.0" || evaluation.Surface != tc.surface ||
			evaluation.EvaluatorID != tc.evaluator || evaluation.WorkflowID != tc.workflow ||
			evaluation.RuleSetVersion != "jojo-coach-0.1.0" {
			t.Fatalf("%s graph metadata wrong: %+v", tc.surface, evaluation)
		}
		if len(evaluation.Steps) != tc.steps {
			t.Fatalf("%s steps got %d want %d", tc.surface, len(evaluation.Steps), tc.steps)
		}
		if len(evaluation.Findings) == 0 {
			t.Fatalf("%s empty draft should guide, got %+v", tc.surface, evaluation)
		}
	}
}

func TestSupervisorEvaluateWasteUsesConsumptionPermission(t *testing.T) {
	application, mux, _ := newSupervisorSalonTestApp(t)
	if _, err := application.exec(`INSERT INTO users(username,password_hash,role,is_active) VALUES ('waste-viewer','unused','viewer',1)`); err != nil {
		t.Fatal(err)
	}
	var viewerID int64
	if err := application.queryRow(`SELECT id_user FROM users WHERE username='waste-viewer'`).Scan(&viewerID); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO user_menu_access(user_id,menu_key,has_access) VALUES (?, 'consumption', 0)`, viewerID); err != nil {
		t.Fatal(err)
	}
	token := "waste-viewer-session"
	application.sessions[token] = sessionInfo{UserID: viewerID, Username: "waste-viewer", Role: "viewer"}
	record, _ := postSupervisorEvaluate(t, mux, token, "waste", map[string]any{})
	if record.Code != http.StatusForbidden {
		t.Fatalf("waste without consumption permission = %d %s", record.Code, record.Body.String())
	}
}
