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
 
func TestMobileAppBridgePermissionDoesNotAuthorizeGenericFinancialWrites(t *testing.T) {
	identity := resolvedIdentity{
		companyID: 2,
		userID:    10,
		role:      "accountant",
		portal:    true,
		permissions: []string{"reports", "mobileApp"},
		claims: map[string]any{
			"allow_financial": true,
			"portal_role":     "accountant",
		},
	}

	// Read access remains available for a user whose only explicit financial
	// module is reports and whose mobileApp permission is the platform bridge.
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
		companyID: 2,
		userID:    10,
		role:      HesabyarLookupRole,
		portal:    false,
		claims: map[string]any{
			"allow_financial": true,
			"company_id":      float64(2),
			"user_id":         float64(10),
			"iat":             float64(now),
			"exp":             float64(now + 600),
			"aud":             "hesabyar-lookup",
		},
	}
	if authorizeRequest(httptest.NewRequest(http.MethodPost, "/api/v1/financial/transactions", nil), identity) {
		t.Fatal("restricted HesabYar lookup identity must not post generic financial transactions")
	}
	if authorizeRequest(httptest.NewRequest(http.MethodPost, "/api/v1/financial/transactions/reverse", nil), identity) {
		t.Fatal("restricted HesabYar lookup identity must not reverse generic financial transactions")
	}
}
