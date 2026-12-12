package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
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

func TestMobileRoutesRequireMobileAppPermissionForPortalUsers(t *testing.T) {
	paths := []string{
		"/api/mobile/pairing",
		"/api/mobile/bootstrap",
		"/api/mobile/settings",
		"/api/mobile/transactions",
		"/api/mobile/payable-documents",
		"/api/mobile/financial-transactions",
		"/api/mobile/parties",
	}
	withoutMobilePermission := resolvedIdentity{
		companyID: 2, userID: 10, role: "accountant", portal: true,
		permissions: []string{"reports"},
		claims: map[string]any{"allow_financial": true, "portal_role": "accountant"},
	}
	withMobilePermission := resolvedIdentity{
		companyID: 2, userID: 10, role: "accountant", portal: true,
		permissions: []string{"mobileApp"},
		claims: map[string]any{"allow_financial": true, "portal_role": "accountant"},
	}
	mobileDevice := resolvedIdentity{companyID: 2, userID: 10, role: "mobile"}
	for _, path := range paths {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		if authorizeRequest(req, withoutMobilePermission) {
			t.Errorf("portal user without mobileApp permission was authorized for %s", path)
		}
		if !authorizeRequest(req, withMobilePermission) {
			t.Errorf("portal user with mobileApp permission was denied for %s", path)
		}
		if path == "/api/mobile/pairing" {
			if authorizeRequest(req, mobileDevice) {
				t.Errorf("paired mobile identity must not create a new pairing at %s", path)
			}
			continue
		}
		if !authorizeRequest(req, mobileDevice) {
			t.Errorf("paired mobile identity was denied for %s", path)
		}
	}
}

func TestMobileIdentityIsRestrictedToRegisteredDeviceRoutes(t *testing.T) {
	identity := resolvedIdentity{companyID: 2, userID: 10, role: "mobile"}
	allowed := []string{
		"/api/mobile/bootstrap",
		"/api/mobile/settings",
		"/api/mobile/transactions",
		"/api/mobile/payable-documents",
		"/api/mobile/financial-transactions",
		"/api/mobile/parties",
	}
	for _, path := range allowed {
		if !authorizeRequest(httptest.NewRequest(http.MethodGet, path, nil), identity) {
			t.Errorf("mobile identity was denied for registered device route %s", path)
		}
	}
	for _, path := range []string{
		"/api/mobile/pairing",
		"/api/mobile/pair",
		"/api/mobile/unregistered-route",
	} {
		if authorizeRequest(httptest.NewRequest(http.MethodPost, path, nil), identity) {
			t.Errorf("mobile identity was allowed for non-device route %s", path)
		}
	}
}

func TestUnknownPortalAPIRouteFailsClosed(t *testing.T) {
	identity := resolvedIdentity{
		companyID: 2, userID: 10, role: "accountant", portal: true,
		permissions: []string{"reports"},
		claims: map[string]any{"allow_financial": true, "portal_role": "accountant"},
	}
	if authorizeRequest(httptest.NewRequest(http.MethodGet, "/api/new-unmapped-route", nil), identity) {
		t.Fatal("an unrelated page permission must not authorize an unmapped API route")
	}
}


func TestMobileAppBridgePermissionDoesNotAuthorizeGenericFinancialWrites(t *testing.T) {
	identity := resolvedIdentity{
		companyID: 2, userID: 10, role: "accountant", portal: true,
		permissions: []string{"reports", "mobileApp"},
		claims: map[string]any{"allow_financial": true, "portal_role": "accountant"},
	}
	if !authorizeRequest(httptest.NewRequest(http.MethodGet, "/api/v1/financial/transactions", nil), identity) {
		t.Fatal("mobileApp bridge should retain its intended financial read path")
	}
	for _, path := range []string{
		"/api/v1/financial/transactions",
		"/api/v1/financial/transactions/reverse",
	} {
		if authorizeRequest(httptest.NewRequest(http.MethodPost, path, nil), identity) {
			t.Fatalf("mobileApp-only user must not write through generic API: %s", path)
		}
	}
	identity.permissions = append(identity.permissions, "bankCash")
	if !authorizeRequest(httptest.NewRequest(http.MethodPost, "/api/v1/financial/transactions", nil), identity) {
		t.Fatal("bankCash permission should authorize the intended financial write")
	}
	if !authorizeRequest(httptest.NewRequest(http.MethodPost, "/api/v1/financial/transactions/reverse", nil), identity) {
		t.Fatal("bankCash permission should authorize the intended financial reversal")
	}
}

func TestHesabyarLookupRoleCannotReachGenericFinancialWrites(t *testing.T) {
	t.Setenv("HESABYAR_LOOKUP_ENABLED", "true")
	t.Setenv("JWT_SECRET", "test-secret-with-more-than-thirty-two-bytes")
	now := time.Now().Unix()
	identity := resolvedIdentity{
		companyID: 2, userID: 10, role: HesabyarLookupRole, portal: false,
		claims: map[string]any{
			"allow_financial": true,
			"company_id": float64(2), "user_id": float64(10),
			"iat": float64(now), "exp": float64(now + 600),
			"aud": "hesabyar-lookup",
		},
	}
	for _, path := range []string{
		"/api/v1/financial/transactions",
		"/api/v1/financial/transactions/reverse",
	} {
		if authorizeRequest(httptest.NewRequest(http.MethodPost, path, nil), identity) {
			t.Fatalf("restricted HesabYar lookup identity must not post generic transactions: %s", path)
		}
	}
}
