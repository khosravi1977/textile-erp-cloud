package main

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestDatabaseToolsRequireAdminRoleEvenWhenRestrictedMenuGranted(t *testing.T) {
	f := newOperationalFixture(t)
	a := f.app

	passwordHash, err := hashPassword("manager-only-test-password")
	if err != nil {
		t.Fatal(err)
	}
	result, err := a.exec(`INSERT INTO users (username,password_hash,role,is_active) VALUES (?,?,?,1)`,
		"database-menu-manager", passwordHash, "manager")
	if err != nil {
		t.Fatal(err)
	}
	managerID, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	// Explicitly grant the restricted menu to this non-admin user. The API
	// must still reject all database-wide read/export/backup/restore/import
	// operations based on role, not just rely on the menu's default setting.
	if _, err := a.exec(`INSERT INTO user_menu_access (user_id,menu_key,has_access,granted_by) VALUES (?,?,1,1)`,
		managerID, "database"); err != nil {
		t.Fatal(err)
	}

	a.sessions["manager-database-test"] = sessionInfo{
		UserID: managerID,
		Role:   "manager",
	}
	a.sessions["admin-database-test"] = sessionInfo{
		UserID: 1,
		Role:   "admin",
	}

	mux := http.NewServeMux()
	a.routes(mux)
	call := func(token, method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.AddCookie(&http.Cookie{Name: "operational_session", Value: token})
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response
	}

	var before int64
	if err := a.queryRow(`SELECT COUNT(*) FROM nakh_vor`).Scan(&before); err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name, method, path, body string
	}{
		{"summary", http.MethodGet, "/api/database/summary", ""},
		{"list backups", http.MethodGet, "/api/database/backups", ""},
		{"create backup", http.MethodPost, "/api/database/backup", ""},
		{"export all tables", http.MethodGet, "/api/database/export-xlsx", ""},
		{"restore backup", http.MethodPost, "/api/database/restore", `{"file":"backup.json"}`},
		{"replace tables from Excel", http.MethodPost, "/api/database/import-xlsx", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := call("manager-database-test", test.method, test.path, test.body)
			if response.Code != http.StatusForbidden {
				t.Fatalf("non-admin database action returned %d, want %d: %s",
					response.Code, http.StatusForbidden, response.Body.String())
			}
		})
	}

	var after int64
	if err := a.queryRow(`SELECT COUNT(*) FROM nakh_vor`).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Fatalf("denied database operations changed yarn inbound rows: before=%d after=%d", before, after)
	}

	adminResponse := call("admin-database-test", http.MethodGet, "/api/database/summary", "")
	if adminResponse.Code != http.StatusOK {
		t.Fatalf("admin database summary returned %d, want %d: %s",
			adminResponse.Code, http.StatusOK, adminResponse.Body.String())
	}
}


func TestUserAdministrationEndpointsRequireAdminEvenWhenMenuGranted(t *testing.T) {
	f := newOperationalFixture(t)
	a := f.app

	passwordHash, err := hashPassword("delegated-user-admin-test-password")
	if err != nil {
		t.Fatal(err)
	}
	result, err := a.exec(`INSERT INTO users (username,password_hash,role,is_active) VALUES (?,?,?,1)`,
		"delegated-user-manager", passwordHash, "manager")
	if err != nil {
		t.Fatal(err)
	}
	managerID, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.exec(`INSERT INTO user_menu_access (user_id,menu_key,has_access,granted_by) VALUES (?,?,1,1)`,
		managerID, "users"); err != nil {
		t.Fatal(err)
	}

	a.sessions["delegated-user-manager-session"] = sessionInfo{
		UserID: managerID,
		Role:   "manager",
	}
	a.sessions["admin-users-session"] = sessionInfo{
		UserID: 1,
		Role:   "admin",
	}

	mux := http.NewServeMux()
	a.routes(mux)
	call := func(token, method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.AddCookie(&http.Cookie{Name: "operational_session", Value: token})
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response
	}

	var before int64
	if err := a.queryRow(`SELECT COUNT(*) FROM users`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, method, path, body string
	}{
		{"read menu definitions", http.MethodGet, "/api/menus", ""},
		{"list users", http.MethodGet, "/api/users", ""},
		{"create admin user", http.MethodPost, "/api/users", `{"username":"unexpected-admin","password":"test-password","role":"admin"}`},
		{"grant self database access", http.MethodPost, "/api/users/"+strconv.FormatInt(managerID, 10)+"/menu-access", `{"menu_access":{"database":1}}`},
		{"toggle another user", http.MethodPost, "/api/users/1/toggle", ""},
		{"delete another user", http.MethodDelete, "/api/users/1", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := call("delegated-user-manager-session", test.method, test.path, test.body)
			if response.Code != http.StatusForbidden {
				t.Fatalf("non-admin user administration action returned %d, want %d: %s",
					response.Code, http.StatusForbidden, response.Body.String())
			}
		})
	}

	var after int64
	if err := a.queryRow(`SELECT COUNT(*) FROM users`).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Fatalf("denied user administration changed user count: before=%d after=%d", before, after)
	}
	var granted int64
	if err := a.queryRow(`SELECT COUNT(*) FROM user_menu_access WHERE user_id=? AND menu_key='database' AND has_access=1`, managerID).Scan(&granted); err != nil {
		t.Fatal(err)
	}
	if granted != 0 {
		t.Fatalf("denied user administration granted database access to manager")
	}

	adminResponse := call("admin-users-session", http.MethodGet, "/api/users", "")
	if adminResponse.Code != http.StatusOK {
		t.Fatalf("admin user list returned %d, want %d: %s",
			adminResponse.Code, http.StatusOK, adminResponse.Body.String())
	}
}
