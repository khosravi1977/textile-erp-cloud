package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// addSupervisorMenuSession creates a non-admin user with explicit menu grants
// and registers an authenticated session for that user.
func addSupervisorMenuSession(t *testing.T, application *app, username string, access map[string]int) string {
	t.Helper()
	result, err := application.exec(
		`INSERT INTO users(username,password_hash,role,is_active) VALUES (?, 'unused', 'viewer', 1)`, username)
	if err != nil {
		t.Fatal(err)
	}
	userID, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	for menuKey, hasAccess := range access {
		if _, err := application.exec(
			`INSERT INTO user_menu_access(user_id,menu_key,has_access) VALUES (?,?,?)`,
			userID, menuKey, hasAccess); err != nil {
			t.Fatal(err)
		}
	}
	token := "supervisor-permission-" + username
	application.sessions[token] = sessionInfo{UserID: userID, Username: username, Role: "viewer"}
	return token
}

func supervisorPermissionRequest(t *testing.T, mux *http.ServeMux, token, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.AddCookie(&http.Cookie{Name: "operational_session", Value: token})
	}
	record := httptest.NewRecorder()
	mux.ServeHTTP(record, request)
	return record
}

func TestSupervisorRequiredMenuCentralMapping(t *testing.T) {
	for _, tc := range []struct {
		surface string
		want    string
	}{
		{"waste", "consumption"},
		{"expenses", "reports"},
		{"reports", "reports"},
		{"consumption", "consumption"},
		{"users", "users"},
		{"salon", "salon"},
		{"offline-salon", "offline-salon"},
	} {
		if got := supervisorRequiredMenu(tc.surface); got != tc.want {
			t.Fatalf("supervisorRequiredMenu(%q)=%q want %q", tc.surface, got, tc.want)
		}
	}
}

func TestSupervisorExpensesPermissionsMatchReportsRoutes(t *testing.T) {
	application, mux, _ := newSupervisorSalonTestApp(t)

	// The restricted expenses menu must not substitute for reports: the real
	// routes require reports, so evaluate and page-guide must deny this user too.
	expensesOnly := addSupervisorMenuSession(t, application, "permission-expenses-only", map[string]int{
		"expenses": 1, "reports": 0,
	})
	for _, path := range []string{"/api/expenses", "/api/expenses/123"} {
		record := supervisorPermissionRequest(t, mux, expensesOnly, http.MethodGet, path, "")
		if record.Code != http.StatusForbidden {
			t.Fatalf("expenses-only GET %s = %d %s", path, record.Code, record.Body.String())
		}
	}
	record, _ := postSupervisorEvaluate(t, mux, expensesOnly, "expenses", map[string]any{})
	if record.Code != http.StatusForbidden {
		t.Fatalf("expenses-only evaluate = %d %s", record.Code, record.Body.String())
	}
	record, _ = getSupervisorPageGuide(t, mux, expensesOnly, "expenses")
	if record.Code != http.StatusForbidden {
		t.Fatalf("expenses-only page-guide = %d %s", record.Code, record.Body.String())
	}

	// reports alone is the permission the real expense routes use, without an
	// explicit expenses menu grant.
	reportsOnly := addSupervisorMenuSession(t, application, "permission-reports-only", map[string]int{
		"expenses": 0, "reports": 1,
	})
	if record := supervisorPermissionRequest(t, mux, reportsOnly, http.MethodGet, "/api/expenses", ""); record.Code != http.StatusOK {
		t.Fatalf("reports-only GET /api/expenses = %d %s", record.Code, record.Body.String())
	}
	if record := supervisorPermissionRequest(t, mux, reportsOnly, http.MethodGet, "/api/expenses/123", ""); record.Code != http.StatusMethodNotAllowed {
		t.Fatalf("reports-only GET /api/expenses/123 = %d %s", record.Code, record.Body.String())
	}
	record, evaluation := postSupervisorEvaluate(t, mux, reportsOnly, "expenses", map[string]any{})
	if record.Code != http.StatusOK || !evaluation.Success {
		t.Fatalf("reports-only evaluate = %d %s", record.Code, record.Body.String())
	}
	record, _ = getSupervisorPageGuide(t, mux, reportsOnly, "expenses")
	if record.Code != http.StatusOK {
		t.Fatalf("reports-only page-guide = %d %s", record.Code, record.Body.String())
	}
}

func TestSupervisorWastePermissionsMatchConsumptionRoutes(t *testing.T) {
	application, mux, _ := newSupervisorSalonTestApp(t)

	withoutConsumption := addSupervisorMenuSession(t, application, "permission-no-consumption", map[string]int{
		"consumption": 0,
	})
	for _, path := range []string{"/api/production-waste", "/api/production-waste/123"} {
		record := supervisorPermissionRequest(t, mux, withoutConsumption, http.MethodGet, path, "")
		if record.Code != http.StatusForbidden {
			t.Fatalf("no-consumption GET %s = %d %s", path, record.Code, record.Body.String())
		}
	}
	record, _ := postSupervisorEvaluate(t, mux, withoutConsumption, "waste", map[string]any{})
	if record.Code != http.StatusForbidden {
		t.Fatalf("no-consumption evaluate waste = %d %s", record.Code, record.Body.String())
	}

	withConsumption := addSupervisorMenuSession(t, application, "permission-consumption-only", map[string]int{
		"consumption": 1,
	})
	if record := supervisorPermissionRequest(t, mux, withConsumption, http.MethodGet, "/api/production-waste", ""); record.Code != http.StatusOK {
		t.Fatalf("consumption GET /api/production-waste = %d %s", record.Code, record.Body.String())
	}
	if record := supervisorPermissionRequest(t, mux, withConsumption, http.MethodGet, "/api/production-waste/123", ""); record.Code != http.StatusMethodNotAllowed {
		t.Fatalf("consumption GET /api/production-waste/123 = %d %s", record.Code, record.Body.String())
	}
	record, evaluation := postSupervisorEvaluate(t, mux, withConsumption, "waste", map[string]any{})
	if record.Code != http.StatusOK || !evaluation.Success {
		t.Fatalf("consumption evaluate waste = %d %s", record.Code, record.Body.String())
	}
}

func TestSupervisorUsersEvaluateRequiresAdminLikeMutationRoutes(t *testing.T) {
	application, mux, adminToken := newSupervisorSalonTestApp(t)
	usersMenuViewer := addSupervisorMenuSession(t, application, "permission-users-menu-viewer", map[string]int{
		"users": 1,
	})

	// GET and the page guide stay menu-scoped like GET /api/users itself.
	if record := supervisorPermissionRequest(t, mux, usersMenuViewer, http.MethodGet, "/api/users", ""); record.Code != http.StatusOK {
		t.Fatalf("users-menu viewer GET /api/users = %d %s", record.Code, record.Body.String())
	}
	record, _ := getSupervisorPageGuide(t, mux, usersMenuViewer, "users")
	if record.Code != http.StatusOK {
		t.Fatalf("users-menu viewer page-guide = %d %s", record.Code, record.Body.String())
	}

	// The writable handlers reject this non-admin even though the menu allows
	// them. The coach's create/delete evaluations must enforce the same gate.
	for _, tc := range []struct {
		method, path, body string
	}{
		{http.MethodPost, "/api/users", `{"username":"must-not-be-created","password":"unused","role":"viewer"}`},
		{http.MethodDelete, "/api/users/2", ""},
		{http.MethodPost, "/api/users/2/menu-access", `{"menu_key":"users","has_access":1}`},
		{http.MethodPost, "/api/users/2/toggle", ""},
	} {
		record := supervisorPermissionRequest(t, mux, usersMenuViewer, tc.method, tc.path, tc.body)
		if record.Code != http.StatusForbidden {
			t.Fatalf("users-menu viewer %s %s = %d %s", tc.method, tc.path, record.Code, record.Body.String())
		}
	}
	for _, draft := range []map[string]any{
		{"username": "must-not-be-created", "role": "operator"},
		{"id": 2, "delete": true},
	} {
		record, _ := postSupervisorEvaluate(t, mux, usersMenuViewer, "users", draft)
		if record.Code != http.StatusForbidden {
			t.Fatalf("users-menu viewer evaluate %+v = %d %s", draft, record.Code, record.Body.String())
		}
	}

	// Admin retains the existing menu-authorized evaluation behavior.
	record, evaluation := postSupervisorEvaluate(t, mux, adminToken, "users", map[string]any{})
	if record.Code != http.StatusOK || !evaluation.Success {
		t.Fatalf("admin evaluate users = %d %s", record.Code, record.Body.String())
	}
	if record := supervisorPermissionRequest(t, mux, adminToken, http.MethodGet, "/api/users", ""); record.Code != http.StatusOK {
		t.Fatalf("admin GET /api/users = %d %s", record.Code, record.Body.String())
	}
}
