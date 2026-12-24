package main

import (
	"strings"
	"testing"
)

func clearPortalCredentialEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"APP_ENV",
		"PORTAL_ADMIN_USERNAME",
		"PORTAL_ADMIN_PASSWORD",
		"PORTAL_SESSION_SECRET",
		"PORTAL_COOLER_STORE_SECRET",
		"PORTAL_FINANCIAL_JWT_SECRET",
		"JWT_SECRET",
		"PORTAL_OPERATIONAL_SECRET",
		"OPERATIONAL_ADMIN_PASSWORD",
	} {
		t.Setenv(key, "")
	}
}

func TestPortalRuntimeCredentialsDoNotFallbackOutsideDevOrTest(t *testing.T) {
	for _, tc := range []struct {
		name   string
		appEnv string
	}{
		{name: "unset", appEnv: ""},
		{name: "production", appEnv: "production"},
		{name: "unknown", appEnv: "staging"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearPortalCredentialEnv(t)
			t.Setenv("APP_ENV", tc.appEnv)
			t.Setenv("JWT_SECRET", strings.Repeat("J", 32))
			username, adminPassword, sessionSecret, coolerStoreSecret, financialJWTKey, operationalAdminPassword, operationalSessionSecret := portalRuntimeCredentials(tc.appEnv)
			values := map[string]string{
				"PORTAL_ADMIN_USERNAME":       username,
				"PORTAL_ADMIN_PASSWORD":       adminPassword,
				"PORTAL_SESSION_SECRET":       sessionSecret,
				"PORTAL_COOLER_STORE_SECRET":  coolerStoreSecret,
				"PORTAL_FINANCIAL_JWT_SECRET": financialJWTKey,
				"OPERATIONAL_ADMIN_PASSWORD":  operationalAdminPassword,
				"PORTAL_OPERATIONAL_SECRET":   operationalSessionSecret,
			}
			for key, value := range values {
				if value != "" {
					t.Fatalf("%s must not use a credential fallback outside development/test", key)
				}
			}
		})
	}
}

func TestPortalRuntimeCredentialsKeepDevAndTestFallbacks(t *testing.T) {
	for _, appEnv := range []string{"development", "test"} {
		t.Run(appEnv, func(t *testing.T) {
			clearPortalCredentialEnv(t)
			t.Setenv("APP_ENV", appEnv)
			username, adminPassword, sessionSecret, coolerStoreSecret, financialJWTKey, operationalAdminPassword, operationalSessionSecret := portalRuntimeCredentials(appEnv)
			if username == "" {
				t.Fatal("development/test must keep a local admin username fallback")
			}
			if adminPassword == "" {
				t.Fatal("development/test must keep a local admin password fallback")
			}
			if sessionSecret == "" {
				t.Fatal("development/test must keep a local session secret fallback")
			}
			if coolerStoreSecret != sessionSecret {
				t.Fatal("development/test must keep the local cooler store secret fallback")
			}
			if financialJWTKey != "" {
				t.Fatal("unexpected financial JWT fallback when no JWT_SECRET is configured")
			}
			if operationalAdminPassword == "" {
				t.Fatal("development/test must keep a local operational admin password fallback")
			}
			if operationalSessionSecret != sessionSecret {
				t.Fatal("development/test must keep the local operational session secret fallback")
			}
			t.Setenv("JWT_SECRET", strings.Repeat("J", 32))
			if _, _, _, _, financialJWTKey, _, _ = portalRuntimeCredentials(appEnv); financialJWTKey != strings.Repeat("J", 32) {
				t.Fatal("development/test must keep the local financial JWT fallback")
			}
		})
	}
}

func TestPortalRuntimeCredentialsUseExplicitProductionValues(t *testing.T) {
	clearPortalCredentialEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("PORTAL_ADMIN_USERNAME", "ops-fixture-user")
	t.Setenv("PORTAL_ADMIN_PASSWORD", strings.Repeat("A", 16))
	t.Setenv("PORTAL_SESSION_SECRET", strings.Repeat("S", 32))
	t.Setenv("PORTAL_COOLER_STORE_SECRET", strings.Repeat("C", 32))
	t.Setenv("PORTAL_FINANCIAL_JWT_SECRET", strings.Repeat("F", 32))
	t.Setenv("OPERATIONAL_ADMIN_PASSWORD", strings.Repeat("P", 16))
	t.Setenv("PORTAL_OPERATIONAL_SECRET", strings.Repeat("O", 32))
	username, adminPassword, sessionSecret, coolerStoreSecret, financialJWTKey, operationalAdminPassword, operationalSessionSecret := portalRuntimeCredentials("production")
	if username != "ops-fixture-user" ||
		adminPassword != strings.Repeat("A", 16) ||
		sessionSecret != strings.Repeat("S", 32) ||
		coolerStoreSecret != strings.Repeat("C", 32) ||
		financialJWTKey != strings.Repeat("F", 32) ||
		operationalAdminPassword != strings.Repeat("P", 16) ||
		operationalSessionSecret != strings.Repeat("O", 32) {
		t.Fatal("explicit production credential environment variables must be preserved")
	}
}

func TestValidatePortalProductionAdminUsername(t *testing.T) {
	for _, appEnv := range []string{"", "production", "staging"} {
		if err := validatePortalProductionAdminUsername(appEnv, ""); err == nil {
			t.Fatalf("expected missing admin username to be rejected for APP_ENV %q", appEnv)
		}
		if err := validatePortalProductionAdminUsername(appEnv, "   "); err == nil {
			t.Fatalf("expected blank admin username to be rejected for APP_ENV %q", appEnv)
		}
	}
	for _, appEnv := range []string{"development", "test"} {
		if err := validatePortalProductionAdminUsername(appEnv, ""); err != nil {
			t.Fatalf("development/test without an admin username should be allowed: %v", err)
		}
	}
	if err := validatePortalProductionAdminUsername("production", "ops-fixture-user"); err != nil {
		t.Fatalf("explicit production admin username should be accepted: %v", err)
	}
}
