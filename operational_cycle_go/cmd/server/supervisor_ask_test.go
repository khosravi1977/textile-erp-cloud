package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"textile-operational-cycle/internal/supervisorgraph"
)

func getSupervisorKnowledgeSearch(t *testing.T, mux *http.ServeMux, token string, values url.Values) (*httptest.ResponseRecorder, supervisorKnowledgeSearchResponse) {
	t.Helper()
	target := "/api/operational-supervisor/page-guide"
	if len(values) > 0 {
		target += "?" + values.Encode()
	}
	request := httptest.NewRequest(http.MethodGet, target, nil)
	if token != "" {
		request.AddCookie(&http.Cookie{Name: "operational_session", Value: token})
	}
	record := httptest.NewRecorder()
	mux.ServeHTTP(record, request)
	var response supervisorKnowledgeSearchResponse
	if record.Body.Len() > 0 {
		_ = json.Unmarshal(record.Body.Bytes(), &response)
	}
	return record, response
}

func knowledgeSearchHasID(matches []supervisorgraph.Match, id string) bool {
	for _, match := range matches {
		if match.ID == id {
			return true
		}
	}
	return false
}

// addSupervisorAskViewer creates an active non-admin user with no explicit
// menu grants (restricted menus default to denied) and a live session.
func addSupervisorAskViewer(t *testing.T, application *app) (int64, string) {
	t.Helper()
	if _, err := application.exec(`INSERT INTO users(username,password_hash,role,is_active) VALUES ('jojo-ask-viewer','unused','viewer',1)`); err != nil {
		t.Fatal(err)
	}
	var viewerID int64
	if err := application.queryRow(`SELECT id_user FROM users WHERE username='jojo-ask-viewer'`).Scan(&viewerID); err != nil {
		t.Fatal(err)
	}
	viewerToken := "supervisor-ask-viewer-session"
	application.sessions[viewerToken] = sessionInfo{UserID: viewerID, Username: "jojo-ask-viewer", Role: "viewer"}
	return viewerID, viewerToken
}

func TestSupervisorAskKnowledgeSearchRequiresAuth(t *testing.T) {
	application, mux, token := newSupervisorSalonTestApp(t)

	for _, credential := range []struct {
		name, token string
	}{{"anonymous", ""}, {"invalid", "not-a-real-session"}} {
		record, _ := getSupervisorKnowledgeSearch(t, mux, credential.token, url.Values{"q": {"گره"}})
		if record.Code != http.StatusUnauthorized {
			t.Fatalf("%s q search status = %d %s", credential.name, record.Code, record.Body.String())
		}
	}
	// The handler also checks the session itself, so it cannot answer q search
	// if it is ever mounted without the route-level auth wrapper.
	directRequest := httptest.NewRequest(http.MethodGet, "/api/operational-supervisor/page-guide?q="+url.QueryEscape("گره"), nil)
	directRecord := httptest.NewRecorder()
	application.supervisorPageGuide(directRecord, directRequest)
	if directRecord.Code != http.StatusUnauthorized {
		t.Fatalf("direct handler q search without session status = %d %s", directRecord.Code, directRecord.Body.String())
	}

	record, response := getSupervisorKnowledgeSearch(t, mux, token, url.Values{"q": {"گره"}})
	if record.Code != http.StatusOK || !response.Success || response.Mode != "knowledge-search" {
		t.Fatalf("authenticated q search = %d %s", record.Code, record.Body.String())
	}
	if response.Query != "گره" || response.GraphVersion != "0.11.0" || len(response.Matches) == 0 {
		t.Fatalf("q search metadata/results missing: %+v", response)
	}

	post := httptest.NewRequest(http.MethodPost, "/api/operational-supervisor/page-guide?q="+url.QueryEscape("گره"), nil)
	post.AddCookie(&http.Cookie{Name: "operational_session", Value: token})
	postRecord := httptest.NewRecorder()
	mux.ServeHTTP(postRecord, post)
	if postRecord.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST q search status = %d %s", postRecord.Code, postRecord.Body.String())
	}
}

func TestSupervisorAskKnowledgeSearchNeedsNoTab(t *testing.T) {
	_, mux, token := newSupervisorSalonTestApp(t)
	record, response := getSupervisorKnowledgeSearch(t, mux, token, url.Values{"q": {"  گره  "}})
	if record.Code != http.StatusOK || response.Mode != "knowledge-search" || response.Query != "گره" {
		t.Fatalf("q without tab = %d %s", record.Code, record.Body.String())
	}
	if len(response.Matches) == 0 || response.Matches[0].ID != "page:gere" || response.Matches[0].LabelFA != "گره" || response.Matches[0].SummaryFA == "" {
		t.Fatalf("q without tab ranking = %+v", response.Matches)
	}
	// A non-empty q takes the search branch even when an unrelated/invalid tab
	// accompanies it; tab is not required for search.
	record, response = getSupervisorKnowledgeSearch(t, mux, token, url.Values{"tab": {"not-a-real-page"}, "q": {"چله"}})
	if record.Code != http.StatusOK || response.Mode != "knowledge-search" || len(response.Matches) == 0 || response.Matches[0].ID != "page:chelle" {
		t.Fatalf("q with invalid tab = %d %s", record.Code, record.Body.String())
	}
}

func TestSupervisorAskKnowledgeSearchNormalizesPersianInput(t *testing.T) {
	_, mux, token := newSupervisorSalonTestApp(t)
	record, response := getSupervisorKnowledgeSearch(t, mux, token, url.Values{"q": {"مديريت كاربران"}})
	if record.Code != http.StatusOK || len(response.Matches) == 0 || response.Matches[0].ID != "page:users" || response.Matches[0].LabelFA != "مدیریت کاربران" {
		t.Fatalf("Arabic yeh/kaf q search = %d %s", record.Code, record.Body.String())
	}
	if response.Query != "مديريت كاربران" {
		t.Fatalf("query echo changed the requested text: %q", response.Query)
	}
	record, response = getSupervisorKnowledgeSearch(t, mux, token, url.Values{"q": {"G-۰۰۱"}})
	if record.Code != http.StatusOK || len(response.Matches) != 1 || response.Matches[0].ID != "rule:G-001" || response.Matches[0].SummaryFA == "" {
		t.Fatalf("Persian digit q search = %d %s", record.Code, record.Body.String())
	}
}

func TestSupervisorAskEmptyQueryFallsBackToTabGuide(t *testing.T) {
	_, mux, token := newSupervisorSalonTestApp(t)

	record, guide := getSupervisorPageGuide(t, mux, token, "gere")
	if record.Code != http.StatusOK || guide.Mode != "guide" || guide.Guide.Tab != "gere" || guide.Guide.Title != "گره" {
		t.Fatalf("normal tab guide regressed: %d %s", record.Code, record.Body.String())
	}

	for _, q := range []string{"", "   "} {
		record, _ := getSupervisorKnowledgeSearch(t, mux, token, url.Values{"tab": {"gere"}, "q": {q}})
		if record.Code != http.StatusOK {
			t.Fatalf("tab guide with empty q=%q status = %d %s", q, record.Code, record.Body.String())
		}
		var fallback supervisorPageGuideEnvelope
		if err := json.Unmarshal(record.Body.Bytes(), &fallback); err != nil {
			t.Fatal(err)
		}
		if fallback.Mode != "guide" || fallback.Guide.Tab != "gere" || fallback.RuleSetVersion != "jojo-page-guide-0.1.0" {
			t.Fatalf("empty q=%q did not fall back to the tab guide: %+v", q, fallback)
		}
		// An empty q must not change the existing tab requirement: no tab = 404.
		record, _ = getSupervisorKnowledgeSearch(t, mux, token, url.Values{"q": {q}})
		if record.Code != http.StatusNotFound {
			t.Fatalf("empty q=%q without tab status = %d %s", q, record.Code, record.Body.String())
		}
	}

	record, _ = getSupervisorPageGuide(t, mux, token, "not-a-real-page")
	if record.Code != http.StatusNotFound {
		t.Fatalf("unknown tab guide status = %d %s", record.Code, record.Body.String())
	}
}

func TestSupervisorAskKnowledgeSearchCapsAtEight(t *testing.T) {
	_, mux, token := newSupervisorSalonTestApp(t)
	record, response := getSupervisorKnowledgeSearch(t, mux, token, url.Values{"q": {"چله"}})
	if record.Code != http.StatusOK || len(response.Matches) != supervisorgraph.MaxSearchMatches {
		t.Fatalf("چله search returned %d matches: %d %s", len(response.Matches), record.Code, record.Body.String())
	}
	seen := map[string]bool{}
	for _, match := range response.Matches {
		if seen[match.ID] {
			t.Fatalf("duplicate match id %q", match.ID)
		}
		seen[match.ID] = true
		switch match.Type {
		case "Page", "Workflow", "Rule", "Evaluator", "Step":
		default:
			t.Fatalf("non-structural match type %q in response", match.Type)
		}
	}
}

func TestSupervisorAskKnowledgeSearchFiltersInaccessiblePages(t *testing.T) {
	application, mux, adminToken := newSupervisorSalonTestApp(t)
	viewerID, viewerToken := addSupervisorAskViewer(t, application)

	_, adminResponse := getSupervisorKnowledgeSearch(t, mux, adminToken, url.Values{"q": {"مدیریت کاربران"}})
	if !knowledgeSearchHasID(adminResponse.Matches, "page:users") {
		t.Fatalf("admin should see the users page title: %+v", adminResponse.Matches)
	}
	record, viewerResponse := getSupervisorKnowledgeSearch(t, mux, viewerToken, url.Values{"q": {"مدیریت کاربران"}})
	if record.Code != http.StatusOK || viewerResponse.Mode != "knowledge-search" {
		t.Fatalf("viewer q search = %d %s", record.Code, record.Body.String())
	}
	if knowledgeSearchHasID(viewerResponse.Matches, "page:users") {
		t.Fatalf("viewer without the users menu grant saw page:users: %+v", viewerResponse.Matches)
	}
	for _, match := range viewerResponse.Matches {
		if match.Type == "Page" {
			t.Fatalf("viewer saw an inaccessible page title: %+v", match)
		}
	}
	// Unrestricted pages remain searchable for the same viewer.
	_, allowedResponse := getSupervisorKnowledgeSearch(t, mux, viewerToken, url.Values{"q": {"گره"}})
	if len(allowedResponse.Matches) == 0 || allowedResponse.Matches[0].ID != "page:gere" {
		t.Fatalf("viewer lost an accessible page title: %+v", allowedResponse.Matches)
	}
	// The filter reads real menu access: explicitly granting users exposes it.
	if _, err := application.exec(`INSERT INTO user_menu_access(user_id,menu_key,has_access) VALUES (?, 'users', 1)`, viewerID); err != nil {
		t.Fatal(err)
	}
	_, grantedResponse := getSupervisorKnowledgeSearch(t, mux, viewerToken, url.Values{"q": {"مدیریت کاربران"}})
	if !knowledgeSearchHasID(grantedResponse.Matches, "page:users") {
		t.Fatalf("viewer granted the users menu still did not see its page title: %+v", grantedResponse.Matches)
	}
}

func TestSupervisorAskKnowledgeSearchFiltersPortalPages(t *testing.T) {
	application, _, _ := newSupervisorSalonTestApp(t)
	portalToken := "supervisor-ask-portal-session"
	application.sessions[portalToken] = sessionInfo{Portal: true, MenuKeys: map[string]bool{"gere": true}}
	search := func(query string) (int, supervisorKnowledgeSearchResponse) {
		request := httptest.NewRequest(http.MethodGet, "/api/operational-supervisor/page-guide?q="+url.QueryEscape(query), nil)
		request.AddCookie(&http.Cookie{Name: "operational_session", Value: portalToken})
		record := httptest.NewRecorder()
		application.supervisorPageGuide(record, request)
		var response supervisorKnowledgeSearchResponse
		if record.Body.Len() > 0 {
			_ = json.Unmarshal(record.Body.Bytes(), &response)
		}
		return record.Code, response
	}

	code, response := search("چله")
	if code != http.StatusOK || response.Mode != "knowledge-search" {
		t.Fatalf("portal q search = %d %+v", code, response)
	}
	if knowledgeSearchHasID(response.Matches, "page:chelle") {
		t.Fatalf("portal without the chelle menu key saw page:chelle: %+v", response.Matches)
	}
	for _, match := range response.Matches {
		if match.Type == "Page" {
			t.Fatalf("portal saw an inaccessible page title: %+v", match)
		}
	}
	code, response = search("گره")
	if code != http.StatusOK || !knowledgeSearchHasID(response.Matches, "page:gere") {
		t.Fatalf("portal with the gere menu key lost page:gere: %d %+v", code, response.Matches)
	}
	for _, match := range response.Matches {
		if match.Type == "Page" && match.ID != "page:gere" {
			t.Fatalf("portal saw a page outside its menu keys: %+v", match)
		}
	}
}

func TestSupervisorAskKnowledgeSearchReturnsEmptyArrayAndIgnoresTenantData(t *testing.T) {
	application, mux, token := newSupervisorSalonTestApp(t)
	if _, err := application.exec(`INSERT INTO kala_name (name_kala_name) VALUES ('محرمانه-۸۸۸۸-qqzz')`); err != nil {
		t.Fatal(err)
	}
	record, response := getSupervisorKnowledgeSearch(t, mux, token, url.Values{"q": {"محرمانه-۸۸۸۸-qqzz"}})
	if record.Code != http.StatusOK || !response.Success || response.Mode != "knowledge-search" {
		t.Fatalf("tenant-only text q search = %d %s", record.Code, record.Body.String())
	}
	if len(response.Matches) != 0 {
		t.Fatalf("search matched tenant data or an unrelated structural node: %+v", response.Matches)
	}
	if !strings.Contains(record.Body.String(), `"matches":[]`) {
		t.Fatalf("empty matches must be a JSON array, body = %s", record.Body.String())
	}

	record, response = getSupervisorKnowledgeSearch(t, mux, token, url.Values{"q": {"qqqqzzzz"}})
	if record.Code != http.StatusOK || len(response.Matches) != 0 {
		t.Fatalf("unrelated query = %d %s", record.Code, record.Body.String())
	}
}
