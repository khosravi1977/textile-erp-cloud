package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMobilePairingRequiresExplicitPermission(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/mobile/pairing", nil)
	identity := resolvedIdentity{companyID: 2, userID: 10, role: "accountant", portal: true, permissions: []string{"reports"}, claims: map[string]any{"allow_financial": true, "portal_role": "accountant"}}
	if authorizeRequest(req, identity) {
		t.Fatal("reports-only user must not create a mobile pairing")
	}
	identity.permissions = append(identity.permissions, "mobileApp")
	if !authorizeRequest(req, identity) {
		t.Fatal("user with mobileApp permission should create a mobile pairing")
	}
}

func TestSupervisorReadDoesNotGrantInvoiceWrite(t *testing.T) {
	identity := resolvedIdentity{companyID: 2, userID: 10, role: "accountant", portal: true, permissions: []string{"financialSupervisor"}, claims: map[string]any{"allow_financial": true, "portal_role": "accountant"}}
	if !authorizeRequest(httptest.NewRequest(http.MethodGet, "/api/supervisor/report", nil), identity) {
		t.Fatal("supervisor permission cannot read report")
	}
	for _, path := range []string{"/api/supervisor/preview", "/api/supervisor/commit"} {
		if authorizeRequest(httptest.NewRequest(http.MethodPost, path, nil), identity) {
			t.Fatal("read-only supervisor permission authorized write")
		}
	}
	identity.permissions = []string{"incomingInvoices"}
	if !authorizeRequest(httptest.NewRequest(http.MethodPost, "/api/supervisor/commit", nil), identity) {
		t.Fatal("invoice writer cannot approve invoice")
	}
}

func TestFinanceJojoAskIsPortalOnlyReadPermissionPost(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/jojo-finance/ask", nil)
	viewer := resolvedIdentity{companyID: 2, userID: 10, role: "viewer", portal: true, permissions: []string{"dashboard"}, claims: map[string]any{"allow_financial": true, "portal_role": "viewer"}}
	if !authorizeRequest(req, viewer) {
		t.Fatal("portal viewer with dashboard read permission should ask finance JoJo")
	}
	noReadPermission := viewer
	noReadPermission.permissions = []string{"telegramReports", "mobileApp"}
	if authorizeRequest(req, noReadPermission) {
		t.Fatal("permissions outside finance read scope must not access finance JoJo")
	}
	deniedModule := viewer
	deniedModule.claims = map[string]any{"allow_financial": false, "portal_role": "viewer"}
	if authorizeRequest(req, deniedModule) {
		t.Fatal("user without allow_financial must not access finance JoJo")
	}
	missingModule := viewer
	missingModule.claims = map[string]any{"portal_role": "viewer"}
	if authorizeRequest(req, missingModule) {
		t.Fatal("missing allow_financial must fail closed for finance JoJo")
	}
	wrongTypeModule := viewer
	wrongTypeModule.claims = map[string]any{"allow_financial": "true", "portal_role": "viewer"}
	if authorizeRequest(req, wrongTypeModule) {
		t.Fatal("non-boolean allow_financial must fail closed for finance JoJo")
	}
	legacy := viewer
	legacy.portal = false
	legacy.role = "admin"
	legacy.claims = nil
	if authorizeRequest(req, legacy) {
		t.Fatal("legacy non-portal identity must not use the new finance JoJo path")
	}
	if authorizeRequest(httptest.NewRequest(http.MethodGet, "/api/jojo-finance/ask", nil), viewer) {
		t.Fatal("GET must not bypass the read-only POST policy for this path")
	}
}
