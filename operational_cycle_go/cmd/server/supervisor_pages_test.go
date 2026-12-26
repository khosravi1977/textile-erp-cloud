package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func getSupervisorPageGuide(t *testing.T, mux *http.ServeMux, token, tab string) (*httptest.ResponseRecorder, supervisorPageGuideEnvelope) {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/api/operational-supervisor/page-guide?tab="+url.QueryEscape(tab), nil)
	if token != "" {
		request.AddCookie(&http.Cookie{Name: "operational_session", Value: token})
	}
	record := httptest.NewRecorder()
	mux.ServeHTTP(record, request)
	var envelope supervisorPageGuideEnvelope
	if record.Body.Len() > 0 {
		_ = json.Unmarshal(record.Body.Bytes(), &envelope)
	}
	return record, envelope
}

func TestSupervisorPageGuidesCoverAllOperationalTabs(t *testing.T) {
	tabs := []string{
		"dashboard", "advisor", "initial", "nakh-vor", "chelle", "gere", "nakh-salon",
		"formulas", "offline-salon", "salon", "consumption", "yarn-out", "empty-beam-out",
		"out-invoice", "expenses", "reports", "v-kh-moto", "database", "machinery-services",
		"spare-parts", "users",
	}
	if len(supervisorPageGuides) != len(tabs) {
		t.Fatalf("page guide count=%d, want %d", len(supervisorPageGuides), len(tabs))
	}
	for _, tab := range tabs {
		guide, ok := supervisorPageGuides[tab]
		if !ok {
			t.Fatalf("missing page guide for %s", tab)
		}
		if guide.Tab != tab || guide.Title == "" || guide.Purpose == "" || len(guide.Steps) == 0 ||
			len(guide.Prerequisites) == 0 || len(guide.Tips) == 0 || len(guide.Warnings) == 0 {
			t.Fatalf("incomplete page guide for %s: %+v", tab, guide)
		}
	}
}

func TestSupervisorPageGuideEndpointIsScopedToAccessiblePage(t *testing.T) {
	application, mux, token := newSupervisorSalonTestApp(t)
	if _, err := application.exec(`INSERT INTO users(username,password_hash,role,is_active) VALUES ('jojo-guide-viewer','unused','viewer',1)`); err != nil {
		t.Fatal(err)
	}
	var viewerID int64
	if err := application.queryRow(`SELECT id_user FROM users WHERE username='jojo-guide-viewer'`).Scan(&viewerID); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO user_menu_access(user_id,menu_key,has_access) VALUES (?, 'salon', 0)`, viewerID); err != nil {
		t.Fatal(err)
	}
	viewerToken := "supervisor-guide-viewer-session"
	application.sessions[viewerToken] = sessionInfo{UserID: viewerID, Username: "jojo-guide-viewer", Role: "viewer"}

	record, _ := getSupervisorPageGuide(t, mux, "", "gere")
	if record.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous page guide status = %d %s", record.Code, record.Body.String())
	}
	record, _ = getSupervisorPageGuide(t, mux, viewerToken, "gere")
	if record.Code != http.StatusOK {
		t.Fatalf("accessible viewer page guide status = %d %s", record.Code, record.Body.String())
	}
	record, _ = getSupervisorPageGuide(t, mux, viewerToken, "salon")
	if record.Code != http.StatusForbidden {
		t.Fatalf("forbidden viewer page guide status = %d %s", record.Code, record.Body.String())
	}
	record, _ = getSupervisorPageGuide(t, mux, token, "not-a-real-page")
	if record.Code != http.StatusNotFound {
		t.Fatalf("unknown page guide status = %d %s", record.Code, record.Body.String())
	}

	request := httptest.NewRequest(http.MethodPost, "/api/operational-supervisor/page-guide?tab=gere", nil)
	request.AddCookie(&http.Cookie{Name: "operational_session", Value: token})
	record = httptest.NewRecorder()
	mux.ServeHTTP(record, request)
	if record.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST page guide status = %d %s", record.Code, record.Body.String())
	}
}

func TestSupervisorPageGuideContainsSourceBackedExplanation(t *testing.T) {
	_, mux, token := newSupervisorSalonTestApp(t)
	record, envelope := getSupervisorPageGuide(t, mux, token, "gere")
	if record.Code != http.StatusOK || !envelope.Success || envelope.Guide.Title != "گره" {
		t.Fatalf("gere guide = %d %s", record.Code, record.Body.String())
	}
	if envelope.RuleSetVersion != "jojo-page-guide-0.1.0" || envelope.Mode != "guide" || envelope.AsOf == "" {
		t.Fatalf("guide metadata missing: %+v", envelope)
	}
	if envelope.GraphVersion != "0.13.0" || len(envelope.WorkflowIDs) == 0 {
		t.Fatalf("guide is not linked to the graph: %+v", envelope)
	}
	if len(envelope.Guide.Prerequisites) == 0 || len(envelope.Guide.Steps) == 0 {
		t.Fatalf("gere guide is not actionable: %+v", envelope.Guide)
	}
}

func TestSupervisorPortalMenusStayScoped(t *testing.T) {
	portal := sessionInfo{Portal: true, MenuKeys: map[string]bool{"salon": true}}
	application := &app{}
	for _, test := range []struct {
		tab  string
		want bool
	}{
		{"salon", true}, {"offline-salon", true}, {"gere", false}, {"users", false}, {"dashboard", false},
	} {
		got, err := application.supervisorCanAccessTab(portal, test.tab)
		if err != nil || got != test.want {
			t.Fatalf("portal tab %s = %v, %v; want %v", test.tab, got, err, test.want)
		}
	}
}
