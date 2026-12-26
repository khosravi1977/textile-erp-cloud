package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func signedModuleCookie(t *testing.T, app *portalApp, module, authMode string, record projectAccess) *http.Cookie {
	t.Helper()
	value, err := app.signModuleSession(module, authMode, record, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatalf("sign module session: %v", err)
	}
	return &http.Cookie{Name: moduleCookieName(module), Value: value}
}

func TestTelegramReportStatusRequiresAvailableFinancialService(t *testing.T) {
	t.Parallel()

	available := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","telegramReports":{"available":true}}`))
	}))
	defer available.Close()

	if got := (&portalApp{financialAPIURL: available.URL}).telegramReportStatus(context.Background()); got != "ok" {
		t.Fatalf("expected Telegram status ok, got %q", got)
	}
	if got := (&portalApp{financialAPIURL: "http://127.0.0.1:1"}).telegramReportStatus(context.Background()); got != "unavailable" {
		t.Fatalf("expected unavailable status, got %q", got)
	}
}

func TestWeavingIntegrationStatusValidatesTheServerBridge(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/auth/portal-sso/health" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","bridge":"textile"}`))
	}))
	defer server.Close()

	app := &portalApp{weavingAppURL: server.URL}
	if got := app.weavingIntegrationStatus(context.Background()); got != "ok" {
		t.Fatalf("expected integration status ok, got %q", got)
	}
	app.weavingAppURL = "http://127.0.0.1:1"
	if got := app.weavingIntegrationStatus(context.Background()); got != "unavailable" {
		t.Fatalf("expected integration failure, got %q", got)
	}
}

func TestCustomerLoginDoesNotExposeDefaultCredentials(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	(&portalApp{}).renderCustomerLogin(recorder, "", "")
	body := recorder.Body.String()
	if strings.Contains(body, "admin123") || strings.Contains(body, "admin /") {
		t.Fatal("customer login page must not expose default credentials")
	}
	if !strings.Contains(body, "نام کاربری و رمز عبور اختصاصی") {
		t.Fatal("customer login page should direct users to their assigned credentials")
	}
}

func TestCreateAccessPersistsPasswordHash(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	accessFile := filepath.Join(tempDir, "portal-access.db")
	if err := os.WriteFile(accessFile, []byte("[]\n"), 0o644); err != nil {
		t.Fatalf("write access file: %v", err)
	}

	app := &portalApp{
		accessFile:    accessFile,
		sessionSecret: "test-secret",
	}

	_, err := app.createAccess("textile-erp", "شرکت نمونه", "تست", "trial_user", "Secret123!", 7, time.Now().Add(48*time.Hour), "")
	if err != nil {
		t.Fatalf("create access: %v", err)
	}

	items, err := readAccesses(accessFile)
	if err != nil {
		t.Fatalf("read accesses: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 access, got %d", len(items))
	}
	if items[0].PasswordHash == "" {
		t.Fatal("expected password_hash to be persisted")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(items[0].PasswordHash), []byte("Secret123!")); err != nil {
		t.Fatalf("persisted password hash does not match: %v", err)
	}
}

func TestAccessUsernameTakenIsGlobalForCentralTextileLogin(t *testing.T) {
	t.Parallel()

	items := []projectAccess{
		{
			ID:                 1,
			ProjectKey:         "textile-erp",
			CompanyName:        "Company A",
			FinancialCompanyID: 1,
			Username:           "shared_manager",
		},
	}

	if !accessUsernameTaken(items, projectAccess{
		ProjectKey:         "textile-erp",
		CompanyName:        "Company B",
		FinancialCompanyID: 2,
	}, "shared_manager", 0) {
		t.Fatal("expected central textile usernames to be globally unique")
	}

	if !accessUsernameTaken(items, projectAccess{
		ProjectKey:         "textile-erp",
		CompanyName:        "Company A",
		FinancialCompanyID: 1,
	}, "shared_manager", 0) {
		t.Fatal("expected username collision inside the same textile tenant")
	}
}

func TestReadAccessesMigratesOnlyLegacyRecordsWithoutModuleFlags(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "portal-access.db")
	payload := `[
  {"id":1,"project_key":"textile-erp","company_name":"قدیمی","username":"legacy","access_token":"one","expires_at":"2099-01-01T00:00:00Z","is_active":true},
  {"id":2,"project_key":"textile-erp","company_name":"صریح","username":"explicit","access_token":"two","allow_financial":false,"allow_operational":false,"allow_weaving":true,"expires_at":"2099-01-01T00:00:00Z","is_active":true}
]`
	if err := os.WriteFile(path, []byte(payload), 0o600); err != nil {
		t.Fatal(err)
	}
	items, err := readAccesses(path)
	if err != nil {
		t.Fatal(err)
	}
	if !items[0].AllowFinancial || !items[0].AllowOperational || items[0].AllowWeaving {
		t.Fatalf("legacy module access was not preserved: %#v", items[0])
	}
	if items[1].AllowFinancial || items[1].AllowOperational || !items[1].AllowWeaving {
		t.Fatalf("explicit module purchase was changed: %#v", items[1])
	}
}

func TestVerifyAccessPasswordBackfillsLegacyHash(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	accessFile := filepath.Join(tempDir, "portal-access.db")
	app := &portalApp{
		accessFile:    accessFile,
		sessionSecret: "legacy-secret",
	}

	enc, err := app.encryptPassword("Legacy123!")
	if err != nil {
		t.Fatalf("encrypt password: %v", err)
	}

	payload := `[
  {
    "id": 1,
    "project_key": "textile-erp",
    "company_name": "legacy",
    "contact_name": "legacy",
    "username": "legacy_user",
    "expires_at": "2030-01-01T00:00:00Z",
    "access_token": "legacy-token",
    "password_enc": "` + enc + `",
    "notes": "",
    "is_active": true,
    "created_at": "2026-07-05T00:00:00Z",
    "last_used_at": "0001-01-01T00:00:00Z"
  }
]
`
	if err := os.WriteFile(accessFile, []byte(payload), 0o644); err != nil {
		t.Fatalf("write legacy access file: %v", err)
	}

	if err := app.verifyAccessPassword("legacy-token", "Legacy123!"); err != nil {
		t.Fatalf("verify legacy password: %v", err)
	}

	items, err := readAccesses(accessFile)
	if err != nil {
		t.Fatalf("read accesses: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 access, got %d", len(items))
	}
	if items[0].PasswordHash == "" {
		t.Fatal("expected missing legacy hash to be backfilled")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(items[0].PasswordHash), []byte("Legacy123!")); err != nil {
		t.Fatalf("backfilled password hash does not match: %v", err)
	}
}

func TestCustomerLoginUsesStableUsernameAndPassword(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	accessFile := filepath.Join(tempDir, "portal-access.db")
	if err := os.WriteFile(accessFile, []byte("[]\n"), 0o644); err != nil {
		t.Fatalf("write access file: %v", err)
	}
	app := &portalApp{
		accessFile:    accessFile,
		publicBase:    "https://textile.example.com",
		sessionSecret: "login-secret",
	}
	access, err := app.createAccess(
		"textile-erp",
		"Customer",
		"Owner",
		"customer_user",
		"Customer123!",
		7,
		time.Now().Add(48*time.Hour),
		"",
	)
	if err != nil {
		t.Fatalf("create access: %v", err)
	}

	form := url.Values{"username": {"customer_user"}, "password": {"Customer123!"}}
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	app.customerLogin(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d: %s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "/" {
		t.Fatalf("unexpected redirect: %s", location)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != accessCookieName || cookies[0].Value != access.AccessToken {
		t.Fatalf("expected portal access cookie, got %#v", cookies)
	}
}

func TestCustomerLoginRejectsWrongPassword(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	accessFile := filepath.Join(tempDir, "portal-access.db")
	if err := os.WriteFile(accessFile, []byte("[]\n"), 0o644); err != nil {
		t.Fatalf("write access file: %v", err)
	}
	app := &portalApp{accessFile: accessFile, sessionSecret: "login-secret"}
	if _, err := app.createAccess("textile-erp", "Customer", "Owner", "customer_user", "Customer123!", 7, time.Now().Add(48*time.Hour), ""); err != nil {
		t.Fatalf("create access: %v", err)
	}

	form := url.Values{"username": {"customer_user"}, "password": {"wrong-password"}}
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	app.customerLogin(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Fatal("wrong password must not create an access cookie")
	}
}

func TestModuleLoginCreatesOnlyRequestedModuleSession(t *testing.T) {
	t.Parallel()

	accessFile := filepath.Join(t.TempDir(), "portal-access.db")
	if err := os.WriteFile(accessFile, []byte("[]\n"), 0o600); err != nil {
		t.Fatalf("create access store: %v", err)
	}
	app := &portalApp{accessFile: accessFile, sessionSecret: "module-login-secret", publicBase: "http://127.0.0.1:28080"}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("Finance123!"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	access := projectAccess{ID: 1, ProjectKey: "textile-erp", CompanyName: "Test Company", ContactName: "Financial User", Username: "finance_user", FinancialCompanyID: 2, AccessRole: "accountant", AllowFinancial: true, AllowOperational: false, ExpiresAt: time.Now().Add(48 * time.Hour), AccessToken: "financial-user-token", PasswordHash: string(passwordHash), IsActive: true, CreatedAt: time.Now()}
	payload, _ := json.Marshal([]projectAccess{access})
	if err := os.WriteFile(accessFile, payload, 0o600); err != nil {
		t.Fatal(err)
	}

	form := url.Values{
		"module":   {"financial"},
		"next":     {"/financial/"},
		"username": {"finance_user"},
		"password": {"Finance123!"},
	}
	req := httptest.NewRequest(http.MethodPost, "/module-login?module=financial", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	app.moduleLogin(rec, req)

	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/financial/" {
		t.Fatalf("unexpected module login response: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	cookies := map[string]*http.Cookie{}
	for _, cookie := range rec.Result().Cookies() {
		cookies[cookie.Name] = cookie
	}
	if cookies[accessCookieName] == nil || cookies[accessCookieName].Value != access.AccessToken {
		t.Fatal("expected portal identity cookie")
	}
	if cookies[financialAccessCookieName] == nil {
		t.Fatal("expected financial module cookie")
	}
	claims, err := app.verifyModuleSession(cookies[financialAccessCookieName].Value, "financial")
	if err != nil || claims.AccessToken != access.AccessToken || claims.AuthMode != "password" {
		t.Fatalf("unexpected financial module session: %#v err=%v", claims, err)
	}
	if cookies[operationalAccessCookieName] != nil {
		t.Fatal("financial login must not create an operational module cookie")
	}
}

func TestOperationalModuleLoginPreservesLoadingNextFromForm(t *testing.T) {
	t.Parallel()

	accessFile := filepath.Join(t.TempDir(), "portal-access.db")
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("Operational123!"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	access := projectAccess{
		ID: 1, ProjectKey: "textile-erp", CompanyName: "Test Company",
		ContactName: "Operator", Username: "operational_user",
		AccessRole: "operator", AllowOperational: true,
		ExpiresAt: time.Now().Add(48 * time.Hour), AccessToken: "operational-user-token",
		PasswordHash: string(passwordHash), IsActive: true, CreatedAt: time.Now(),
	}
	payload, _ := json.Marshal([]projectAccess{access})
	if err := os.WriteFile(accessFile, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	app := &portalApp{accessFile: accessFile, sessionSecret: "operational-next-secret", publicBase: "http://127.0.0.1:28080"}

	form := url.Values{
		"module":   {"operational"},
		"next":     {"/operational/loading/test-token"},
		"username": {"operational_user"},
		"password": {"Operational123!"},
	}
	req := httptest.NewRequest(http.MethodPost, "/module-login?module=operational", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	app.moduleLogin(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d: %s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "/operational/loading/test-token" {
		t.Fatalf("loading next was lost: got %q", location)
	}
	if cookies := rec.Result().Cookies(); len(cookies) == 0 {
		t.Fatal("expected operational session cookies")
	}
}

func TestOperationalModuleLoginRejectsUnsafeNextFromForm(t *testing.T) {
	t.Parallel()

	accessFile := filepath.Join(t.TempDir(), "portal-access.db")
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("Operational123!"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal([]projectAccess{{
		ID: 1, ProjectKey: "textile-erp", Username: "operational_user",
		AllowOperational: true, ExpiresAt: time.Now().Add(time.Hour),
		AccessToken: "operational-user-token", PasswordHash: string(passwordHash), IsActive: true,
	}})
	if err := os.WriteFile(accessFile, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	app := &portalApp{accessFile: accessFile, sessionSecret: "operational-next-secret"}
	form := url.Values{
		"module": {"operational"}, "next": {"https://evil.example/steal"},
		"username": {"operational_user"}, "password": {"Operational123!"},
	}
	req := httptest.NewRequest(http.MethodPost, "/module-login?module=operational", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	app.moduleLogin(rec, req)

	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/operational/" {
		t.Fatalf("unsafe next must fall back to module root: %d %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestModuleLoginRejectsUserWithoutModulePermission(t *testing.T) {
	t.Parallel()

	accessFile := filepath.Join(t.TempDir(), "portal-access.db")
	if err := os.WriteFile(accessFile, []byte("[]\n"), 0o600); err != nil {
		t.Fatalf("create access store: %v", err)
	}
	app := &portalApp{accessFile: accessFile, sessionSecret: "module-denied-secret", publicBase: "http://127.0.0.1:28080"}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("Finance123!"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	access := projectAccess{ID: 1, ProjectKey: "textile-erp", CompanyName: "Test Company", ContactName: "Financial User", Username: "finance_only", FinancialCompanyID: 2, AccessRole: "accountant", AllowFinancial: true, AllowOperational: false, ExpiresAt: time.Now().Add(48 * time.Hour), AccessToken: "financial-only-token", PasswordHash: string(passwordHash), IsActive: true, CreatedAt: time.Now()}
	payload, _ := json.Marshal([]projectAccess{access})
	if err := os.WriteFile(accessFile, payload, 0o600); err != nil {
		t.Fatal(err)
	}

	form := url.Values{"module": {"operational"}, "username": {"finance_only"}, "password": {"Finance123!"}}
	req := httptest.NewRequest(http.MethodPost, "/module-login?module=operational", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	app.moduleLogin(rec, req)

	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "اجازه ورود") {
		t.Fatalf("expected a Persian permission error, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Fatal("denied module login must not create cookies")
	}
}

func TestModuleRouteCannotUseGeneralPortalCookie(t *testing.T) {
	t.Parallel()

	accessFile := filepath.Join(t.TempDir(), "portal-access.db")
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal([]projectAccess{{ID: 1, ProjectKey: "textile-erp", Username: "user", AccessToken: "portal-only", PasswordHash: string(passwordHash), AllowFinancial: true, IsActive: true, ExpiresAt: time.Now().Add(time.Hour)}})
	if err := os.WriteFile(accessFile, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	app := &portalApp{accessFile: accessFile, sessionSecret: "module-route-secret"}
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	handler := app.requireModuleAccess("financial", next)

	req := httptest.NewRequest(http.MethodGet, "/financial/", nil)
	req.AddCookie(&http.Cookie{Name: accessCookieName, Value: "portal-only"})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "/module-login?module=financial") {
		t.Fatalf("portal-only cookie bypassed module gate: %d %s", rec.Code, rec.Header().Get("Location"))
	}

	req = httptest.NewRequest(http.MethodGet, "/financial/", nil)
	req.AddCookie(signedModuleCookie(t, app, "financial", "password", projectAccess{
		AccessToken: "portal-only",
		ExpiresAt:   time.Now().Add(time.Hour),
	}))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("valid financial module cookie was rejected: %d", rec.Code)
	}
}

func TestModuleLoginPromotesValidPortalSessionWithoutSecondPassword(t *testing.T) {
	t.Parallel()

	accessFile := filepath.Join(t.TempDir(), "portal-access.db")
	payload, _ := json.Marshal([]projectAccess{{
		ID:               1,
		ProjectKey:       "textile-erp",
		Username:         "portal-user",
		AccessToken:      "portal-sso-token",
		PasswordHash:     "stored-password-hash",
		AllowFinancial:   true,
		AllowOperational: false,
		IsActive:         true,
		ExpiresAt:        time.Now().Add(time.Hour),
	}})
	if err := os.WriteFile(accessFile, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	app := &portalApp{accessFile: accessFile, sessionSecret: "single-user-sso-secret"}

	req := httptest.NewRequest(http.MethodGet, "/module-login?module=financial", nil)
	req.AddCookie(&http.Cookie{Name: accessCookieName, Value: "portal-sso-token"})
	rec := httptest.NewRecorder()
	app.moduleLogin(rec, req)

	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/financial/" {
		t.Fatalf("expected automatic module entry, got %d %s", rec.Code, rec.Header().Get("Location"))
	}
	if !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") || rec.Header().Get("Vary") != "Cookie" {
		t.Fatalf("module entry response may be cached: %#v", rec.Header())
	}
	cookies := map[string]*http.Cookie{}
	for _, cookie := range rec.Result().Cookies() {
		cookies[cookie.Name] = cookie
	}
	if cookies[financialAccessCookieName] == nil {
		t.Fatalf("expected financial module cookie, got %#v", cookies)
	}
	claims, err := app.verifyModuleSession(cookies[financialAccessCookieName].Value, "financial")
	if err != nil || claims.AccessToken != "portal-sso-token" || claims.AuthMode != "portal" {
		t.Fatalf("unexpected portal module session: %#v err=%v", claims, err)
	}
	if cookies[operationalAccessCookieName] != nil {
		t.Fatal("financial SSO must not grant the operational module")
	}
}

func TestModuleLoginRedirectsPurchasedWeavingToTenantSSO(t *testing.T) {
	t.Parallel()
	accessFile := filepath.Join(t.TempDir(), "portal-access.db")
	record := projectAccess{
		ID: 9, ProjectKey: "textile-erp", CompanyName: "سالن آزمون", Username: "weaving_manager",
		AccessToken: "weaving-portal-token", AllowWeaving: true, FinancialCompanyID: 9,
		WeavingTenantID: "11111111-1111-4111-8111-111111111111",
		PasswordHash:    "stored-password-hash", IsActive: true, ExpiresAt: time.Now().Add(time.Hour),
	}
	payload, _ := json.Marshal([]projectAccess{record})
	if err := os.WriteFile(accessFile, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	app := &portalApp{
		accessFile:          accessFile,
		weavingAppURL:       "https://weaving.example.test",
		weavingMonitorToken: "weaving-shared-secret-that-is-long-enough",
	}
	req := httptest.NewRequest(http.MethodGet, "/module-login?module=weaving", nil)
	req.AddCookie(&http.Cookie{Name: accessCookieName, Value: record.AccessToken})
	rec := httptest.NewRecorder()
	app.moduleLogin(rec, req)
	if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "https://weaving.example.test/api/auth/portal-sso?ticket=") {
		t.Fatalf("expected tenant SSO redirect, got %d %s", rec.Code, rec.Header().Get("Location"))
	}
}

func TestModuleLoginUsesCentralSessionWhenTeamMembersExist(t *testing.T) {
	t.Parallel()

	accessFile := filepath.Join(t.TempDir(), "portal-access.db")
	expiresAt := time.Now().Add(time.Hour)
	owner := projectAccess{
		ID: 1, ProjectKey: "textile-erp", CompanyName: "Team Company", Username: "owner",
		FinancialCompanyID: 7, AccessRole: "owner", AccessToken: "owner-token",
		PasswordHash: "stored-password-hash", AllowFinancial: true, AllowOperational: true,
		IsActive: true, ExpiresAt: expiresAt,
	}
	employee := projectAccess{
		ID: 2, ProjectKey: "textile-erp", CompanyName: "Team Company", Username: "employee",
		FinancialCompanyID: 7, AccessRole: "viewer", AccessToken: "employee-token",
		PasswordHash: "stored-password-hash", AllowOperational: true,
		IsActive: true, ExpiresAt: expiresAt,
	}
	payload, _ := json.Marshal([]projectAccess{owner, employee})
	if err := os.WriteFile(accessFile, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	app := &portalApp{accessFile: accessFile, sessionSecret: "team-mode-secret"}

	req := httptest.NewRequest(http.MethodGet, "/module-login?module=operational", nil)
	req.AddCookie(&http.Cookie{Name: accessCookieName, Value: owner.AccessToken})
	rec := httptest.NewRecorder()
	app.moduleLogin(rec, req)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/operational/" {
		t.Fatalf("central session must enter the operational module, got %d %s", rec.Code, rec.Header().Get("Location"))
	}
	foundPortalSession := false
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == operationalAccessCookieName && cookie.Value != "" {
			claims, err := app.verifyModuleSession(cookie.Value, "operational")
			foundPortalSession = err == nil && claims.AuthMode == "portal"
		}
	}
	if !foundPortalSession {
		t.Fatal("expected an operational session derived from the central login")
	}

	legacySingleUserCookie := signedModuleCookie(t, app, "operational", "single-user", owner)
	req = httptest.NewRequest(http.MethodGet, "/operational/", nil)
	req.AddCookie(legacySingleUserCookie)
	rec = httptest.NewRecorder()
	app.requireModuleAccess("operational", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "/module-login?module=operational") {
		t.Fatalf("a pre-team single-user session remained valid: %d %s", rec.Code, rec.Header().Get("Location"))
	}
}

func TestModuleSwitchUserClearsCentralAndModuleSessions(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, "/module-logout?module=financial&login=1", nil)
	rec := httptest.NewRecorder()
	(&portalApp{}).moduleLogout(rec, req)

	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/module-login?module=financial" {
		t.Fatalf("unexpected switch-user response: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	cookies := map[string]*http.Cookie{}
	for _, cookie := range rec.Result().Cookies() {
		cookies[cookie.Name] = cookie
	}
	for _, name := range []string{accessCookieName, financialAccessCookieName, "operational_session"} {
		cookie := cookies[name]
		if cookie == nil || cookie.MaxAge != -1 || cookie.Value != "" {
			t.Fatalf("expected %s to be cleared, got %#v", name, cookie)
		}
	}
}

func TestOwnerAlwaysReceivesEveryFinancialPermission(t *testing.T) {
	t.Parallel()

	got := effectivePermissions(projectAccess{
		ProjectKey:  "textile-erp",
		AccessRole:  "owner",
		Permissions: []string{"dashboard"},
	})
	allowed := make(map[string]bool, len(got))
	for _, permission := range got {
		allowed[permission] = true
	}
	for _, permission := range financialPermissionCatalog {
		if !allowed[permission] {
			t.Fatalf("owner is missing financial permission %q: %#v", permission, got)
		}
	}
	if len(got) != len(financialPermissionCatalog) {
		t.Fatalf("owner permissions must match the catalog: got=%d want=%d", len(got), len(financialPermissionCatalog))
	}
}

func TestOperationalPortalMenusRespectCentralRoleAndExcludeUserManagement(t *testing.T) {
	t.Parallel()

	manager := projectAccess{ProjectKey: "textile-erp", AccessRole: "manager"}
	menus := operationalPortalMenusForKeys(operationalMenuKeys(manager))
	keys := map[string]bool{}
	for _, menu := range menus {
		key, _ := menu["menu_key"].(string)
		keys[key] = true
	}
	if !keys["expenses"] || !keys["v-kh-moto"] || !keys["machinery-services"] || !keys["spare-parts"] {
		t.Fatalf("manager operational menus are incomplete: %#v", keys)
	}
	if keys["database"] || keys["users"] {
		t.Fatalf("manager received a central-only or owner-only menu: %#v", keys)
	}

	for _, menu := range operationalPortalMenus() {
		if menu["menu_key"] == "users" {
			t.Fatal("portal users must be managed only from /team")
		}
	}
}

func TestOneTimeLaunchTicketCreatesPortalSessionAndCannotBeReused(t *testing.T) {
	t.Parallel()

	accessFile := filepath.Join(t.TempDir(), "portal-access.db")
	payload, _ := json.Marshal([]projectAccess{{
		ID:                 1,
		ProjectKey:         "textile-erp",
		Username:           "launch-user",
		AccessToken:        "launch-access-token",
		PasswordHash:       "stored-password-hash",
		MustChangePassword: true,
		RequiresSetup:      true,
		AllowFinancial:     true,
		IsActive:           true,
		ExpiresAt:          time.Now().Add(time.Hour),
	}})
	if err := os.WriteFile(accessFile, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	app := &portalApp{
		accessFile:    accessFile,
		sessionSecret: "launch-session-secret",
		launchTickets: make(map[string]launchTicket),
	}

	body := strings.NewReader(`{"accessToken":"launch-access-token"}`)
	createReq := httptest.NewRequest(http.MethodPost, "/admin/api/launch-ticket", body)
	createReq.Header.Set("Content-Type", "application/json")
	createReq.AddCookie(&http.Cookie{
		Name:  adminCookieName,
		Value: app.signAdminSession(time.Now().Add(time.Hour)),
	})
	createRec := httptest.NewRecorder()
	app.adminLaunchTicket(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected ticket creation, got %d: %s", createRec.Code, createRec.Body.String())
	}
	var created struct {
		Ticket string `json:"ticket"`
	}
	if err := json.NewDecoder(createRec.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(created.Ticket) == "" {
		t.Fatal("launch ticket was not returned")
	}

	launchReq := httptest.NewRequest(http.MethodGet, "/launch/"+created.Ticket, nil)
	launchRec := httptest.NewRecorder()
	app.launchEntry(launchRec, launchReq)
	if launchRec.Code != http.StatusSeeOther || launchRec.Header().Get("Location") != "/financial/" {
		t.Fatalf("expected portal redirect, got %d %s", launchRec.Code, launchRec.Header().Get("Location"))
	}
	var accessCookie *http.Cookie
	for _, cookie := range launchRec.Result().Cookies() {
		if cookie.Name == accessCookieName {
			accessCookie = cookie
		}
	}
	if accessCookie == nil || accessCookie.Value != "launch-access-token" {
		t.Fatalf("expected portal access cookie, got %#v", launchRec.Result().Cookies())
	}

	reuseReq := httptest.NewRequest(http.MethodGet, "/launch/"+created.Ticket, nil)
	reuseRec := httptest.NewRecorder()
	app.launchEntry(reuseRec, reuseReq)
	if reuseRec.Code != http.StatusSeeOther || reuseRec.Header().Get("Location") != "/login" {
		t.Fatalf("reused launch ticket was accepted: %d %s", reuseRec.Code, reuseRec.Header().Get("Location"))
	}
}

func TestOneTimeLaunchTicketCanOpenWeavingDirectly(t *testing.T) {
	t.Parallel()

	accessFile := filepath.Join(t.TempDir(), "portal-access.db")
	payload, _ := json.Marshal([]projectAccess{{
		ID:                 23,
		ProjectKey:         "textile-erp",
		Username:           "weaving-owner",
		AccessToken:        "weaving-launch-token",
		PasswordHash:       "stored-password-hash",
		AllowFinancial:     true,
		AllowOperational:   true,
		AllowWeaving:       true,
		ModuleAccessSet:    true,
		FinancialCompanyID: 23,
		WeavingTenantID:    "11111111-1111-4111-8111-111111111111",
		IsActive:           true,
		ExpiresAt:          time.Now().Add(time.Hour),
	}})
	if err := os.WriteFile(accessFile, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	app := &portalApp{
		accessFile:          accessFile,
		sessionSecret:       "launch-session-secret",
		launchTickets:       make(map[string]launchTicket),
		weavingAppURL:       "https://weaving.example.test",
		weavingMonitorToken: "weaving-launch-secret-that-is-long-enough",
	}

	body := strings.NewReader(`{"accessToken":"weaving-launch-token","module":"weaving"}`)
	createReq := httptest.NewRequest(http.MethodPost, "/admin/api/launch-ticket", body)
	createReq.Header.Set("Content-Type", "application/json")
	createReq.AddCookie(&http.Cookie{
		Name:  adminCookieName,
		Value: app.signAdminSession(time.Now().Add(time.Hour)),
	})
	createRec := httptest.NewRecorder()
	app.adminLaunchTicket(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected ticket creation, got %d: %s", createRec.Code, createRec.Body.String())
	}
	var created struct {
		Ticket string `json:"ticket"`
	}
	if err := json.NewDecoder(createRec.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}

	launchReq := httptest.NewRequest(http.MethodGet, "/launch/"+created.Ticket, nil)
	launchRec := httptest.NewRecorder()
	app.launchEntry(launchRec, launchReq)
	location := launchRec.Header().Get("Location")
	if launchRec.Code != http.StatusSeeOther || !strings.HasPrefix(location, "https://weaving.example.test/api/auth/portal-sso?ticket=") {
		t.Fatalf("expected direct weaving SSO redirect, got %d %s", launchRec.Code, location)
	}
	parsed, err := url.Parse(location)
	if err != nil || len(parsed.Query().Get("ticket")) < 40 {
		t.Fatalf("expected opaque one-time weaving ticket, got %s", location)
	}
	var accessCookie *http.Cookie
	for _, cookie := range launchRec.Result().Cookies() {
		if cookie.Name == accessCookieName {
			accessCookie = cookie
		}
	}
	if accessCookie == nil || accessCookie.Value != "weaving-launch-token" {
		t.Fatalf("expected portal access cookie, got %#v", launchRec.Result().Cookies())
	}
}

func TestWeavingBridgeTicketIsOneTime(t *testing.T) {
	t.Parallel()
	accessFile := filepath.Join(t.TempDir(), "portal-access.db")
	record := projectAccess{
		ID: 24, ProjectKey: "textile-erp", CompanyName: "Acme Weaving",
		ContactName: "Owner", Username: "weaving-owner", PasswordHash: "legacy-hash",
		AccessToken: "lazy-weaving-token", FinancialCompanyID: 88, AccessRole: "owner",
		AllowWeaving: true, ModuleAccessSet: true, IsActive: true,
		ExpiresAt: time.Now().Add(time.Hour), CreatedAt: time.Now(),
	}
	payload, _ := json.Marshal([]projectAccess{record})
	if err := os.WriteFile(accessFile, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	app := &portalApp{
		accessFile: accessFile, sessionSecret: "lazy-session-secret",
		weavingAppURL: "https://weaving.example.test", weavingTickets: make(map[string]weavingBridgeTicket),
	}

	req := httptest.NewRequest(http.MethodGet, "/module-login?module=weaving", nil)
	rec := httptest.NewRecorder()
	app.redirectToWeavingSSO(rec, req, record)
	if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "https://weaving.example.test/api/auth/portal-sso?ticket=") {
		t.Fatalf("expected direct weaving SSO redirect, got %d %s", rec.Code, rec.Header().Get("Location"))
	}
	location, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	ticket := location.Query().Get("ticket")
	consumeReq := httptest.NewRequest(http.MethodGet, "/api/weaving/sso-ticket/"+ticket, nil)
	consumeRec := httptest.NewRecorder()
	app.weavingSSOTicket(consumeRec, consumeReq)
	if consumeRec.Code != http.StatusOK {
		t.Fatalf("expected bridge ticket payload, got %d %s", consumeRec.Code, consumeRec.Body.String())
	}
	var bridge struct {
		ExternalTenantKey string `json:"externalTenantKey"`
		ExternalUserID    string `json:"externalUserId"`
		Role              string `json:"role"`
	}
	if err := json.NewDecoder(consumeRec.Body).Decode(&bridge); err != nil {
		t.Fatal(err)
	}
	if bridge.ExternalTenantKey != "textile-company:88" || bridge.ExternalUserID != "textile-access:24" || bridge.Role != "manager" {
		t.Fatalf("unexpected bridge payload: %#v", bridge)
	}
	replayRec := httptest.NewRecorder()
	app.weavingSSOTicket(replayRec, consumeReq)
	if replayRec.Code != http.StatusUnauthorized {
		t.Fatalf("one-time ticket replay was accepted: %d", replayRec.Code)
	}
}

func TestTeamUpdateRepairsMissingOwnerWeavingTenantBeforeGrantingEmployee(t *testing.T) {
	t.Parallel()

	const tenantID = "11111111-1111-4111-8111-111111111111"
	var provisionedUser, syncedUser string
	weaving := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode weaving payload: %v", err)
		}
		switch r.URL.Path {
		case "/api/internal/provision":
			provisionedUser, _ = payload["externalUserId"].(string)
			_ = json.NewEncoder(w).Encode(map[string]any{"tenantId": tenantID})
		case "/api/internal/users/sync":
			syncedUser, _ = payload["externalUserId"].(string)
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer weaving.Close()

	accessFile := filepath.Join(t.TempDir(), "portal-access.db")
	expiresAt := time.Now().Add(24 * time.Hour)
	owner := projectAccess{
		ID: 1, ProjectKey: "textile-erp", CompanyName: "Legacy Company", ContactName: "Owner",
		Username: "owner", AccessToken: "owner-token", PasswordHash: "stored-owner-hash",
		FinancialCompanyID: 77, AccessRole: "owner", AllowWeaving: true, ModuleAccessSet: true,
		IsActive: true, ExpiresAt: expiresAt,
	}
	employee := projectAccess{
		ID: 2, ProjectKey: "textile-erp", CompanyName: "Legacy Company", ContactName: "Employee",
		Username: "employee", AccessToken: "employee-token", PasswordHash: "stored-employee-hash",
		FinancialCompanyID: 77, AccessRole: "viewer", AllowOperational: true, ModuleAccessSet: true,
		IsActive: true, ExpiresAt: expiresAt,
	}
	payload, _ := json.Marshal([]projectAccess{owner, employee})
	if err := os.WriteFile(accessFile, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	app := &portalApp{
		accessFile: accessFile, weavingAppURL: weaving.URL,
		weavingMonitorToken: "weaving-team-secret-that-is-long-enough",
	}

	body := strings.NewReader(`{"contactName":"Employee","username":"employee","accessRole":"viewer","allowFinancial":false,"allowOperational":false,"allowWeaving":true}`)
	req := httptest.NewRequest(http.MethodPut, "/api/portal/team/2", body)
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: accessCookieName, Value: owner.AccessToken})
	rec := httptest.NewRecorder()
	app.portalTeamByID(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected weaving access update, got %d: %s", rec.Code, rec.Body.String())
	}
	if provisionedUser != "textile-access:1" {
		t.Fatalf("weaving tenant must be provisioned by owner, got %q", provisionedUser)
	}
	if syncedUser != "textile-access:2" {
		t.Fatalf("employee must be synced after tenant repair, got %q", syncedUser)
	}
	items, err := readAccesses(accessFile)
	if err != nil {
		t.Fatal(err)
	}
	if items[0].WeavingTenantID != tenantID || items[1].WeavingTenantID != tenantID || !items[1].AllowWeaving {
		t.Fatalf("tenant repair was not persisted for owner and employee: %#v", items)
	}
}

func TestLocalAdminLoginCreatesOwnerWorkspace(t *testing.T) {
	tempDir := t.TempDir()
	accessFile := filepath.Join(tempDir, "portal-access.db")
	if err := os.WriteFile(accessFile, []byte("[]\n"), 0o600); err != nil {
		t.Fatalf("create access store: %v", err)
	}
	provision := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/portal/provision" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("X-Operational-Portal-Secret") != "local-operational-secret" {
			http.Error(w, "bad secret", http.StatusUnauthorized)
			return
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode provision payload: %v", err)
		}
		if payload["username"] != "admin" || int64(payload["company_id"].(float64)) != 2 {
			t.Fatalf("unexpected local owner provision payload: %#v", payload)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "company_id": 2})
	}))
	defer provision.Close()

	app := &portalApp{
		accessFile:               accessFile,
		publicBase:               "http://127.0.0.1:28080",
		operationalAPI:           provision.URL,
		operationalSessionSecret: "local-operational-secret",
		adminUsername:            "admin",
		adminPassword:            "admin123",
		sessionSecret:            "local-session-secret-for-tests",
		localMode:                true,
		localCompanyID:           2,
		localCompanyName:         "پرگل",
	}
	form := url.Values{"username": {"admin"}, "password": {"admin123"}}
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	app.customerLogin(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected local admin redirect, got %d: %s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "/" {
		t.Fatalf("unexpected local admin target: %s", location)
	}
	var accessCookie *http.Cookie
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == accessCookieName {
			accessCookie = cookie
		}
	}
	if accessCookie == nil {
		t.Fatal("local admin login must create an access cookie")
	}
	items, err := readAccesses(accessFile)
	if err != nil {
		t.Fatalf("read local owner access: %v", err)
	}
	if len(items) != 1 || items[0].Username != "admin" || items[0].FinancialCompanyID != 2 {
		t.Fatalf("unexpected local owner access: %#v", items)
	}
	if !items[0].AllowFinancial || !items[0].AllowOperational || !effectiveCanManageTeam(items[0]) || items[0].MustChangePassword {
		t.Fatalf("local owner permissions are incomplete: %#v", items[0])
	}
	if err := bcrypt.CompareHashAndPassword([]byte(items[0].PasswordHash), []byte("admin123")); err != nil {
		t.Fatalf("local owner password is not admin123: %v", err)
	}
}

func TestPortalFinancialSessionReturnsJWT(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	accessFile := filepath.Join(tempDir, "portal-access.db")
	payload := `[
  {
    "id": 4,
    "project_key": "textile-erp",
    "company_name": "ماهان بافت",
    "contact_name": "test",
    "username": "MAJID_1988",
    "financial_company_id": 7,
    "allow_financial": true,
    "allow_operational": true,
    "expires_at": "2030-08-04T20:29:00Z",
    "access_token": "session-token",
    "password_hash": "$2a$10$abcdefghijklmnopqrstuv",
    "notes": "",
    "is_active": true,
    "created_at": "2026-07-05T00:00:00Z",
    "last_used_at": "0001-01-01T00:00:00Z"
  }
]` + "\n"
	if err := os.WriteFile(accessFile, []byte(payload), 0o644); err != nil {
		t.Fatalf("write access file: %v", err)
	}

	app := &portalApp{
		accessFile:      accessFile,
		sessionSecret:   "portal-secret",
		financialJWTKey: "shared-jwt-secret",
	}
	record, err := app.findAccessByToken("session-token")
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/portal/financial-session", nil)
	req.AddCookie(signedModuleCookie(t, app, "financial", "password", record))
	rec := httptest.NewRecorder()

	app.portalFinancialSession(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var body struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Token == "" {
		t.Fatal("expected financial token in response")
	}

	claims, err := verifyJWTForTest(body.Token, "shared-jwt-secret")
	if err != nil {
		t.Fatalf("verify returned jwt: %v", err)
	}
	if got := claims["username"]; got != "MAJID_1988" {
		t.Fatalf("expected username claim, got %#v", got)
	}
	if got := claims["project_key"]; got != "textile-erp" {
		t.Fatalf("expected project_key claim, got %#v", got)
	}
	if got := claims["company_name"]; got != "ماهان بافت" {
		t.Fatalf("expected company_name claim, got %#v", got)
	}
	if got := claims["company_id"]; got != float64(7) {
		t.Fatalf("expected company_id claim, got %#v", got)
	}
}

func TestPortalFinancialSessionRequiresAccessCookie(t *testing.T) {
	t.Parallel()

	app := &portalApp{financialJWTKey: "shared-jwt-secret"}
	req := httptest.NewRequest(http.MethodGet, "/api/portal/financial-session", nil)
	rec := httptest.NewRecorder()

	app.portalFinancialSession(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestMobileAppBridgeIsCoreForFinancialRoles(t *testing.T) {
	t.Parallel()

	for _, role := range []string{"owner", "manager", "accountant"} {
		permissions := normalizePermissions([]string{"dashboard"}, role)
		found := false
		for _, permission := range permissions {
			if permission == "mobileApp" {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("mobile app bridge is missing for %s: %#v", role, permissions)
		}
	}
	for _, permission := range normalizePermissions([]string{"dashboard"}, "viewer") {
		if permission == "mobileApp" {
			t.Fatal("viewer must not receive the mobile app bridge implicitly")
		}
	}
}

func TestOperationalAdvisorIsAvailableToPortalRoles(t *testing.T) {
	t.Parallel()

	for _, role := range []string{"manager", "accountant", "viewer"} {
		found := false
		for _, menuKey := range operationalMenuKeys(projectAccess{ProjectKey: "textile-erp", AccessRole: role}) {
			if menuKey == "advisor" {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("operational advisor is missing for %s", role)
		}
	}
	fallbackHasAdvisor := false
	for _, menu := range operationalPortalMenus() {
		if menu["menu_key"] == "advisor" {
			fallbackHasAdvisor = true
			break
		}
	}
	if !fallbackHasAdvisor {
		t.Fatal("operational portal fallback menus are missing the advisor")
	}
}

func TestPortalOperationalSessionReturnsPortalUser(t *testing.T) {
	t.Parallel()
	operationalServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/portal/session" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("X-Operational-Portal-Secret") != "operational-secret" {
			http.Error(w, "invalid portal secret", http.StatusUnauthorized)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "operational_session", Value: "test-session", Path: "/", HttpOnly: true})
		respondJSON(w, http.StatusOK, map[string]any{
			"success": true,
			"menus":   operationalPortalMenus(),
		})
	}))
	defer operationalServer.Close()

	tempDir := t.TempDir()
	accessFile := filepath.Join(tempDir, "portal-access.db")
	payload := `[
  {
    "id": 4,
    "project_key": "textile-erp",
    "company_name": "ماهان بافت",
    "contact_name": "test",
    "username": "MAJID_1988",
    "financial_company_id": 7,
    "allow_financial": true,
    "allow_operational": true,
    "expires_at": "2030-08-04T20:29:00Z",
    "access_token": "session-token",
    "password_hash": "$2a$10$abcdefghijklmnopqrstuv",
    "notes": "",
    "is_active": true,
    "created_at": "2026-07-05T00:00:00Z",
    "last_used_at": "0001-01-01T00:00:00Z"
  }
]` + "\n"
	if err := os.WriteFile(accessFile, []byte(payload), 0o644); err != nil {
		t.Fatalf("write access file: %v", err)
	}

	app := &portalApp{
		accessFile:                     accessFile,
		allowOperationalCustomerAccess: true,
		operationalAPI:                 operationalServer.URL,
		operationalSessionSecret:       "operational-secret",
		sessionSecret:                  "portal-secret",
	}
	record, err := app.findAccessByToken("session-token")
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/portal/operational-session", nil)
	req.AddCookie(signedModuleCookie(t, app, "operational", "password", record))
	rec := httptest.NewRecorder()

	app.portalOperationalSession(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var body struct {
		User  map[string]any   `json:"user"`
		Menus []map[string]any `json:"menus"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.User["username"] != "MAJID_1988" {
		t.Fatalf("expected username, got %#v", body.User["username"])
	}
	if body.User["role"] != "owner" {
		t.Fatalf("expected owner role for a legacy textile owner access, got %#v", body.User["role"])
	}
	if len(body.Menus) == 0 {
		t.Fatal("expected operational menus in response")
	}
}

func TestPortalOperationalSessionDisabledByDefault(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	accessFile := filepath.Join(tempDir, "portal-access.db")
	payload := `[
  {
    "id": 5,
    "project_key": "textile-erp",
    "company_name": "demo",
    "contact_name": "test",
    "username": "demo_user",
    "financial_company_id": 2,
    "allow_financial": true,
    "allow_operational": true,
    "expires_at": "2030-08-04T20:29:00Z",
    "access_token": "disabled-token",
    "password_hash": "$2a$10$abcdefghijklmnopqrstuv",
    "notes": "",
    "is_active": true,
    "created_at": "2026-07-05T00:00:00Z",
    "last_used_at": "0001-01-01T00:00:00Z"
  }
]` + "\n"
	if err := os.WriteFile(accessFile, []byte(payload), 0o644); err != nil {
		t.Fatalf("write access file: %v", err)
	}

	app := &portalApp{accessFile: accessFile}
	req := httptest.NewRequest(http.MethodGet, "/api/portal/operational-session", nil)
	req.AddCookie(&http.Cookie{Name: accessCookieName, Value: "disabled-token"})
	rec := httptest.NewRecorder()

	app.portalOperationalSession(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestAccessEntryWithValidCookieRedirects(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	accessFile := filepath.Join(tempDir, "portal-access.db")
	payload := `[
  {
    "id": 7,
    "project_key": "textile-erp",
    "company_name": "demo",
    "contact_name": "demo",
    "username": "demo_user",
    "financial_company_id": 9,
    "allow_financial": true,
    "allow_operational": true,
    "expires_at": "2030-08-04T20:29:00Z",
    "access_token": "auto-token",
    "password_hash": "$2a$10$abcdefghijklmnopqrstuv",
    "notes": "",
    "is_active": true,
    "created_at": "2026-07-05T00:00:00Z",
    "last_used_at": "0001-01-01T00:00:00Z"
  }
]` + "\n"
	if err := os.WriteFile(accessFile, []byte(payload), 0o644); err != nil {
		t.Fatalf("write access file: %v", err)
	}

	app := &portalApp{
		accessFile:    accessFile,
		publicBase:    "http://62.60.204.237",
		sessionSecret: "portal-secret",
	}

	req := httptest.NewRequest(http.MethodGet, "/access/auto-token", nil)
	req.AddCookie(&http.Cookie{Name: accessCookieName, Value: "auto-token"})
	rec := httptest.NewRecorder()

	app.accessEntry(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303, got %d", rec.Code)
	}
	if got := rec.Header().Get("Location"); got != "/" {
		t.Fatalf("unexpected redirect target: %s", got)
	}
}

func TestAccessTargetForCoolerStoreIncludesSignedLogin(t *testing.T) {
	t.Parallel()

	app := &portalApp{
		coolerStoreURL:    "http://62.60.204.237:8088",
		coolerStoreSecret: "cooler-secret",
	}
	record := projectAccess{
		ProjectKey:  "cooler-store",
		CompanyName: "کولر سجادی",
		Username:    "TEST_AC_100",
		ExpiresAt:   time.Now().Add(2 * time.Hour),
	}

	target := app.accessTarget(record)
	parsed, err := url.Parse(target)
	if err != nil {
		t.Fatalf("parse target: %v", err)
	}
	if parsed.Path != "/api/portal-login" {
		t.Fatalf("expected cooler-store portal login path, got %s", parsed.Path)
	}
	token := parsed.Query().Get("token")
	if token == "" {
		t.Fatal("expected signed portal token in redirect url")
	}
	claims, err := verifyCoolerPortalTokenForTest(token, "cooler-secret")
	if err != nil {
		t.Fatalf("verify cooler-store token: %v", err)
	}
	if claims["username"] != "TEST_AC_100" {
		t.Fatalf("expected username claim, got %#v", claims["username"])
	}
	if claims["project_key"] != "cooler-store" {
		t.Fatalf("expected project_key claim, got %#v", claims["project_key"])
	}
}

func verifyJWTForTest(token, secret string) (map[string]any, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, os.ErrInvalid
	}
	unsigned := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(unsigned))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expected), []byte(parts[2])) {
		return nil, os.ErrPermission
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, err
	}
	claims := map[string]any{}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return nil, err
	}
	return claims, nil
}

func verifyCoolerPortalTokenForTest(token, secret string) (map[string]any, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return nil, os.ErrInvalid
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(parts[0]))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expected), []byte(parts[1])) {
		return nil, os.ErrPermission
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, err
	}
	claims := map[string]any{}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return nil, err
	}
	return claims, nil
}

func TestExternalOrgRefIsolatesSameNameOrganizations(t *testing.T) {
	app := newPurchaseOrderTestApp(t)
	var companySeq int64 = 300
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/portal/provision":
			var payload map[string]any
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				http.Error(w, "bad payload", http.StatusBadRequest)
				return
			}
			if id, ok := payload["company_id"].(float64); ok && id > 0 {
				_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "company_id": int64(id)})
				return
			}
			companySeq++
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "company_id": companySeq})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	app.operationalAPI = server.URL
	app.operationalSessionSecret = "operational-tenant-isolation-secret"

	expiresAt := time.Now().Add(24 * time.Hour)
	first, _, err := app.createManagedAccess(
		"textile-erp", "کارگاه نمونه", "مدیر الف", "orgA_owner", "Secure123!", 0,
		expiresAt, time.Time{}, "", "owner", financialPermissionCatalog,
		true, false, true, true, false, "viora-org-A",
	)
	if err != nil {
		t.Fatalf("create first organization access: %v", err)
	}
	second, _, err := app.createManagedAccess(
		"textile-erp", "کارگاه نمونه", "مدیر ب", "orgB_owner", "Secure123!", 0,
		expiresAt, time.Time{}, "", "owner", financialPermissionCatalog,
		true, false, true, true, false, "viora-org-B",
	)
	if err != nil {
		t.Fatalf("create second organization access: %v", err)
	}
	if first.FinancialCompanyID <= 0 || second.FinancialCompanyID <= 0 {
		t.Fatalf("companies must be provisioned: first=%d second=%d", first.FinancialCompanyID, second.FinancialCompanyID)
	}
	if first.FinancialCompanyID == second.FinancialCompanyID {
		t.Fatalf("two distinct organizations sharing a display name must not share a financial company: %d", first.FinancialCompanyID)
	}
	if first.ExternalOrgRef != "viora-org-A" || second.ExternalOrgRef != "viora-org-B" {
		t.Fatalf("external org refs must be persisted: first=%q second=%q", first.ExternalOrgRef, second.ExternalOrgRef)
	}

	again, _, err := app.createManagedAccess(
		"textile-erp", "کارگاه نمونه", "مدیر الف ۲", "orgA_member", "Secure123!", 0,
		expiresAt, time.Time{}, "", "owner", financialPermissionCatalog,
		true, false, true, true, false, "viora-org-A",
	)
	if err != nil {
		t.Fatalf("re-provision first organization: %v", err)
	}
	if again.FinancialCompanyID != first.FinancialCompanyID {
		t.Fatalf("the same organization ref must reuse its financial company: got %d want %d", again.FinancialCompanyID, first.FinancialCompanyID)
	}

	// A ref-scoped organization must not adopt a legacy no-ref company that
	// happens to share its display name (pre-existing accesses predate refs).
	legacy, _, err := app.createManagedAccess(
		"textile-erp", "کارگاه نمونه", "مدیر قدیم", "legacy_owner", "Secure123!", 0,
		expiresAt, time.Time{}, "", "owner", financialPermissionCatalog,
		true, false, true, true, false, "",
	)
	if err != nil {
		t.Fatalf("create legacy access: %v", err)
	}
	refDoesNotAdoptLegacy, _, err := app.createManagedAccess(
		"textile-erp", "کارگاه نمونه", "مدیر ج", "orgC_owner", "Secure123!", 0,
		expiresAt, time.Time{}, "", "owner", financialPermissionCatalog,
		true, false, true, true, false, "viora-org-C",
	)
	if err != nil {
		t.Fatalf("create third organization access: %v", err)
	}
	if refDoesNotAdoptLegacy.FinancialCompanyID == legacy.FinancialCompanyID {
		t.Fatalf("a ref-scoped organization must not adopt a legacy no-ref company: %d", refDoesNotAdoptLegacy.FinancialCompanyID)
	}
	if refDoesNotAdoptLegacy.FinancialCompanyID == first.FinancialCompanyID || refDoesNotAdoptLegacy.FinancialCompanyID == second.FinancialCompanyID {
		t.Fatalf("a new organization ref must allocate a fresh company: %d", refDoesNotAdoptLegacy.FinancialCompanyID)
	}
}

func TestDelegatedTeamManagerCannotDeleteOrEditTenantOwner(t *testing.T) {
	t.Parallel()
	accessFile := filepath.Join(t.TempDir(), "portal-access.db")
	expiresAt := time.Now().Add(time.Hour)
	owner := projectAccess{
		ID: 1, ProjectKey: "textile-erp", CompanyName: "Owner Guard Test",
		FinancialCompanyID: 71, Username: "owner", ContactName: "Owner",
		AccessRole: "owner", AccessToken: "owner-token", PasswordHash: "owner-hash",
		AllowFinancial: true, AllowOperational: true, IsActive: true, ExpiresAt: expiresAt,
	}
	manager := projectAccess{
		ID: 2, ProjectKey: "textile-erp", CompanyName: "Owner Guard Test",
		FinancialCompanyID: 71, Username: "delegated-manager", ContactName: "Manager",
		AccessRole: "manager", AccessToken: "manager-token", PasswordHash: "manager-hash",
		CanManageTeam: true, AllowFinancial: true, AllowOperational: true,
		IsActive: true, ExpiresAt: expiresAt,
	}
	if err := writeAccesses(accessFile, []projectAccess{owner, manager}); err != nil {
		t.Fatal(err)
	}
	app := &portalApp{accessFile: accessFile}

	call := func(method string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/api/portal/team/1", strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: accessCookieName, Value: manager.AccessToken})
		rec := httptest.NewRecorder()
		app.portalTeamByID(rec, req)
		return rec
	}

	deleted := call(http.MethodDelete)
	if deleted.Code != http.StatusForbidden {
		t.Fatalf("delegated team manager must not delete tenant owner: got %d body=%s", deleted.Code, deleted.Body.String())
	}
	edited := call(http.MethodPut)
	if edited.Code != http.StatusForbidden {
		t.Fatalf("delegated team manager must not edit/demote tenant owner: got %d body=%s", edited.Code, edited.Body.String())
	}

	items, err := readAccesses(accessFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("owner access record was changed or removed: got %d records", len(items))
	}
	var storedOwner *projectAccess
	for i := range items {
		if items[i].ID == owner.ID {
			storedOwner = &items[i]
			break
		}
	}
	if storedOwner == nil || effectiveAccessRole(*storedOwner) != "owner" {
		t.Fatalf("tenant owner role must remain unchanged after delegated manager requests: %#v", items)
	}
}

