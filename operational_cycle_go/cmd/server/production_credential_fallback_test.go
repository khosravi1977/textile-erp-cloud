package main

import (
	"strings"
	"testing"
)

func TestOperationalCredentialFallbacksRestrictedToDevAndTest(t *testing.T) {
	for _, tc := range []struct {
		name   string
		appEnv string
	}{
		{name: "unset", appEnv: ""},
		{name: "production", appEnv: "production"},
		{name: "unknown", appEnv: "staging"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("APP_ENV", tc.appEnv)
			t.Setenv("DB_PASSWORD", "")
			t.Setenv("OPERATIONAL_ADMIN_PASSWORD", "")
			if got := operationalDBPassword(); got != "" {
				t.Fatal("DB_PASSWORD must not use a fallback outside development/test")
			}
			if got := operationalAdminInitialPassword(); got != "" {
				t.Fatal("OPERATIONAL_ADMIN_PASSWORD must not use a fallback outside development/test")
			}
		})
	}

	for _, appEnv := range []string{"development", "test"} {
		t.Run(appEnv, func(t *testing.T) {
			t.Setenv("APP_ENV", appEnv)
			t.Setenv("DB_PASSWORD", "")
			t.Setenv("OPERATIONAL_ADMIN_PASSWORD", "")
			if got := operationalDBPassword(); got == "" {
				t.Fatal("development/test must keep a local DB_PASSWORD fallback")
			}
			if got := operationalAdminInitialPassword(); got == "" {
				t.Fatal("development/test must keep a local OPERATIONAL_ADMIN_PASSWORD fallback")
			}
		})
	}
}

func TestOperationalCredentialFallbacksPreserveExplicitProductionValues(t *testing.T) {
	dbPassword := strings.Repeat("D", 24)
	adminPassword := strings.Repeat("A", 24)
	t.Setenv("APP_ENV", "production")
	t.Setenv("DB_PASSWORD", dbPassword)
	t.Setenv("OPERATIONAL_ADMIN_PASSWORD", adminPassword)
	if got := operationalDBPassword(); got != dbPassword {
		t.Fatal("explicit production DB_PASSWORD must be preserved")
	}
	if got := operationalAdminInitialPassword(); got != adminPassword {
		t.Fatal("explicit production OPERATIONAL_ADMIN_PASSWORD must be preserved")
	}
}

func TestValidateOperationalProductionConfigRejectsMissingSecrets(t *testing.T) {
	secureAdmin := strings.Repeat("A", 16)
	securePortal := strings.Repeat("S", 32)
	secureDB := strings.Repeat("D", 16)
	cases := []struct {
		name         string
		appEnv       string
		admin        string
		portalSecret string
		dbPassword   string
		wantErrKey   string
	}{
		{name: "missing admin password", appEnv: "", admin: "", portalSecret: securePortal, dbPassword: secureDB, wantErrKey: "OPERATIONAL_ADMIN_PASSWORD"},
		{name: "missing portal secret", appEnv: "production", admin: secureAdmin, portalSecret: "", dbPassword: secureDB, wantErrKey: "OPERATIONAL_PORTAL_SECRET"},
		{name: "missing database password", appEnv: "production", admin: secureAdmin, portalSecret: securePortal, dbPassword: "", wantErrKey: "DB_PASSWORD"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateOperationalProductionConfig(tc.appEnv, tc.admin, tc.portalSecret, tc.dbPassword, true)
			if err == nil {
				t.Fatal("expected production configuration to be rejected")
			}
			if !strings.Contains(err.Error(), tc.wantErrKey) {
				t.Fatalf("expected error to identify %s without exposing its value, got %q", tc.wantErrKey, err.Error())
			}
		})
	}
}
