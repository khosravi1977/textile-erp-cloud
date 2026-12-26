package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"textile-operational-cycle/internal/supervisorgraph"
)

func getSupervisorInformationalEvaluation(t *testing.T, mux *http.ServeMux, token, tab, mode string) (*httptest.ResponseRecorder, supervisorInformationalEvaluation) {
	t.Helper()
	target := "/api/operational-supervisor/page-guide?tab=" + url.QueryEscape(tab)
	if mode != "" {
		target += "&mode=" + url.QueryEscape(mode)
	}
	request := httptest.NewRequest(http.MethodGet, target, nil)
	if token != "" {
		request.AddCookie(&http.Cookie{Name: "operational_session", Value: token})
	}
	record := httptest.NewRecorder()
	mux.ServeHTTP(record, request)
	var evaluation supervisorInformationalEvaluation
	if record.Body.Len() > 0 {
		_ = json.Unmarshal(record.Body.Bytes(), &evaluation)
	}
	return record, evaluation
}

func TestSupervisorInformationalEvaluationCoversRemainingTabs(t *testing.T) {
	_, mux, token := newSupervisorSalonTestApp(t)
	graph := supervisorgraph.MustLoad()
	cases := []struct {
		tab, workflow string
	}{
		{"dashboard", "W-S07"},
		{"advisor", "W-S07"},
		{"reports", "W-S07"},
		{"database", "W-S06"},
		{"offline-salon", "W-O03"},
	}
	for _, testCase := range cases {
		record, evaluation := getSupervisorInformationalEvaluation(t, mux, token, testCase.tab, "informational")
		if record.Code != http.StatusOK || !evaluation.Success {
			t.Fatalf("%s informational guide = %d %s", testCase.tab, record.Code, record.Body.String())
		}
		if evaluation.Mode != "informational" || evaluation.Operation != "page.informational_guide" ||
			evaluation.LiveState != "UNKNOWN" || evaluation.LiveStateChecked || evaluation.GlobalStatus != "UNKNOWN" {
			t.Fatalf("%s informational metadata wrong: %+v", testCase.tab, evaluation)
		}
		if evaluation.AsOf == "" {
			t.Fatalf("%s informational response has no as_of", testCase.tab)
		}
		if _, err := time.Parse(time.RFC3339, evaluation.AsOf); err != nil {
			t.Fatalf("%s informational as_of is not RFC3339: %q (%v)", testCase.tab, evaluation.AsOf, err)
		}
		if evaluation.Surface != testCase.tab || evaluation.EvaluatorID != "evaluator:page-guide" ||
			evaluation.RuleSetVersion != "jojo-page-guide-0.1.0" || evaluation.GraphVersion != graph.GraphVersion {
			t.Fatalf("%s informational graph metadata wrong: %+v", testCase.tab, evaluation)
		}
		if evaluation.WorkflowID != testCase.workflow || len(evaluation.WorkflowIDs) == 0 ||
			evaluation.WorkflowIDs[0] != testCase.workflow {
			t.Fatalf("%s informational workflow wrong: %+v", testCase.tab, evaluation)
		}
		if len(evaluation.Workflows) != len(evaluation.WorkflowIDs) ||
			evaluation.Workflows[0].ID != testCase.workflow || evaluation.Workflows[0].Label == "" {
			t.Fatalf("%s informational workflow descriptions wrong: %+v", testCase.tab, evaluation.Workflows)
		}
		if evaluation.Guide.Tab != testCase.tab || len(evaluation.Guide.Steps) == 0 {
			t.Fatalf("%s informational guide is incomplete: %+v", testCase.tab, evaluation.Guide)
		}
		if len(evaluation.FlowSteps) == 0 {
			t.Fatalf("%s informational guide has no steps", testCase.tab)
		}
		for _, step := range evaluation.FlowSteps {
			if step.State != "info" || step.Label == "" {
				t.Fatalf("%s informational step is not marked info: %+v", testCase.tab, step)
			}
		}
		if len(evaluation.Findings) != 0 {
			t.Fatalf("%s informational guide must not carry live findings: %+v", testCase.tab, evaluation.Findings)
		}
		if !strings.Contains(evaluation.Summary, "نامعلوم") || !strings.Contains(evaluation.Summary, "راهنمای اطلاعاتی") {
			t.Fatalf("%s informational summary does not disclaim live state: %q", testCase.tab, evaluation.Summary)
		}
		if strings.Contains(record.Body.String(), `"numbers"`) {
			t.Fatalf("%s informational response carries live numbers: %s", testCase.tab, record.Body.String())
		}
	}
}

func TestSupervisorInformationalEvaluationRejectsUnsupportedTabsAndModes(t *testing.T) {
	_, mux, token := newSupervisorSalonTestApp(t)
	record, _ := getSupervisorInformationalEvaluation(t, mux, token, "salon", "informational")
	if record.Code != http.StatusNotFound {
		t.Fatalf("live tab in informational mode = %d %s", record.Code, record.Body.String())
	}
	record, _ = getSupervisorInformationalEvaluation(t, mux, token, "dashboard", "live")
	if record.Code != http.StatusBadRequest {
		t.Fatalf("unknown page-guide mode = %d %s", record.Code, record.Body.String())
	}
	// The normal page-guide response must keep its existing shape.
	record, guide := getSupervisorPageGuide(t, mux, token, "dashboard")
	if record.Code != http.StatusOK || guide.Mode != "guide" || guide.Guide.Tab != "dashboard" {
		t.Fatalf("plain dashboard guide changed: %d %s", record.Code, record.Body.String())
	}
	var raw map[string]any
	if err := json.Unmarshal(record.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if _, present := raw["live_state"]; present {
		t.Fatalf("plain guide unexpectedly gained live_state: %s", record.Body.String())
	}
}

func TestSupervisorInformationalEvaluationRequiresTabPermission(t *testing.T) {
	application, mux, _ := newSupervisorSalonTestApp(t)
	if _, err := application.exec(`INSERT INTO users(username,password_hash,role,is_active) VALUES ('jojo-info-viewer','unused','viewer',1)`); err != nil {
		t.Fatal(err)
	}
	var viewerID int64
	if err := application.queryRow(`SELECT id_user FROM users WHERE username='jojo-info-viewer'`).Scan(&viewerID); err != nil {
		t.Fatal(err)
	}
	for _, menu := range []string{"dashboard", "advisor", "reports", "salon"} {
		if _, err := application.exec(`INSERT INTO user_menu_access(user_id,menu_key,has_access) VALUES (?,?,0)`, viewerID, menu); err != nil {
			t.Fatal(err)
		}
	}
	viewerToken := "jojo-info-viewer-session"
	application.sessions[viewerToken] = sessionInfo{UserID: viewerID, Username: "jojo-info-viewer", Role: "viewer"}
	for _, tab := range []string{"dashboard", "advisor", "reports", "database", "offline-salon"} {
		record, _ := getSupervisorInformationalEvaluation(t, mux, viewerToken, tab, "informational")
		if record.Code != http.StatusForbidden {
			t.Fatalf("%s informational guide without permission = %d %s", tab, record.Code, record.Body.String())
		}
	}
	if record, _ := getSupervisorInformationalEvaluation(t, mux, "", "dashboard", "informational"); record.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous informational guide = %d %s", record.Code, record.Body.String())
	}
	// database is restricted by default; offline-salon follows the salon menu
	// rule used by supervisorCanAccessTab (and by the sidebar). Each fresh
	// viewer below receives exactly the menu that opens its requested tab.
	grants := []struct {
		tab, menu, username string
	}{
		{"dashboard", "dashboard", "jojo-info-dashboard"},
		{"advisor", "advisor", "jojo-info-advisor"},
		{"reports", "reports", "jojo-info-reports"},
		{"database", "database", "jojo-info-database"},
		{"offline-salon", "salon", "jojo-info-offline-salon"},
	}
	for _, grant := range grants {
		if _, err := application.exec(`INSERT INTO users(username,password_hash,role,is_active) VALUES (?,'unused','viewer',1)`, grant.username); err != nil {
			t.Fatal(err)
		}
		var userID int64
		if err := application.queryRow(`SELECT id_user FROM users WHERE username=?`, grant.username).Scan(&userID); err != nil {
			t.Fatal(err)
		}
		if _, err := application.exec(`INSERT INTO user_menu_access(user_id,menu_key,has_access) VALUES (?,?,1)`, userID, grant.menu); err != nil {
			t.Fatal(err)
		}
		token := "jojo-info-session-" + grant.tab
		application.sessions[token] = sessionInfo{UserID: userID, Username: grant.username, Role: "viewer"}
		record, evaluation := getSupervisorInformationalEvaluation(t, mux, token, grant.tab, "informational")
		if record.Code != http.StatusOK || evaluation.Surface != grant.tab || evaluation.Mode != "informational" {
			t.Fatalf("%s informational guide with its menu = %d %s", grant.tab, record.Code, record.Body.String())
		}
	}

	// Portal sessions use the same tab-permission bridge.
	portalToken := "jojo-info-portal-session"
	application.sessions[portalToken] = sessionInfo{Portal: true, MenuKeys: map[string]bool{"salon": true, "dashboard": true}}
	portalGuide := func(tab string) (*httptest.ResponseRecorder, supervisorInformationalEvaluation) {
		request := httptest.NewRequest(http.MethodGet, "/api/operational-supervisor/page-guide?tab="+url.QueryEscape(tab)+"&mode=informational", nil)
		request.AddCookie(&http.Cookie{Name: "operational_session", Value: portalToken})
		record := httptest.NewRecorder()
		application.supervisorPageGuide(record, request)
		var evaluation supervisorInformationalEvaluation
		if record.Body.Len() > 0 {
			_ = json.Unmarshal(record.Body.Bytes(), &evaluation)
		}
		return record, evaluation
	}
	record, evaluation := portalGuide("offline-salon")
	if record.Code != http.StatusOK || evaluation.Surface != "offline-salon" {
		t.Fatalf("portal salon menu should allow offline-salon informational guide: %d %s", record.Code, record.Body.String())
	}
	record, _ = portalGuide("database")
	if record.Code != http.StatusForbidden {
		t.Fatalf("portal without database menu = %d %s", record.Code, record.Body.String())
	}
}

// The handler path for informational coaching must not need any tenant table.
// requireAuth still validates the active user in the real HTTP route; here we
// call the handler directly with a portal session and a closed database to
// prove the informational branch itself is graph + static guide only.
func TestSupervisorInformationalGuideDoesNotQueryTenantDatabase(t *testing.T) {
	application, _, _ := newSupervisorSalonTestApp(t)
	if err := application.db.Close(); err != nil {
		t.Fatal(err)
	}
	application.sessions["jojo-info-closed-db"] = sessionInfo{Portal: true, MenuKeys: map[string]bool{"dashboard": true, "salon": true}}
	for _, target := range []string{
		"/api/operational-supervisor/page-guide?tab=dashboard&mode=informational",
		"/api/operational-supervisor/page-guide?tab=offline-salon&mode=informational",
	} {
		request := httptest.NewRequest(http.MethodGet, target, nil)
		request.AddCookie(&http.Cookie{Name: "operational_session", Value: "jojo-info-closed-db"})
		record := httptest.NewRecorder()
		application.supervisorPageGuide(record, request)
		if record.Code != http.StatusOK || !strings.Contains(record.Body.String(), `"mode":"informational"`) {
			t.Fatalf("informational guide needed tenant database: %d %s", record.Code, record.Body.String())
		}
	}
	// The existing plain-guide fallback also remains available without it.
	request := httptest.NewRequest(http.MethodGet, "/api/operational-supervisor/page-guide?tab=dashboard", nil)
	request.AddCookie(&http.Cookie{Name: "operational_session", Value: "jojo-info-closed-db"})
	record := httptest.NewRecorder()
	application.supervisorPageGuide(record, request)
	if record.Code != http.StatusOK || !strings.Contains(record.Body.String(), `"mode":"guide"`) {
		t.Fatalf("plain guide fallback failed: %d %s", record.Code, record.Body.String())
	}
}
