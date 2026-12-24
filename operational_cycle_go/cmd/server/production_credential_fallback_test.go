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

func TestOperationalCredentialHelpersTrimProductionValues(t *testing.T) {
	dbPassword := strings.Repeat("D", 24)
	adminPassword := strings.Repeat("A", 24)
	t.Setenv("APP_ENV", "production")
	t.Setenv("DB_PASSWORD", "  "+dbPassword+"  ")
	t.Setenv("OPERATIONAL_ADMIN_PASSWORD", "\t"+adminPassword+"\n")
	if got := operationalDBPassword(); got != dbPassword {
		t.Fatal("production DB_PASSWORD must be trimmed consistently with validation and DSN use")
	}
	if got := operationalAdminInitialPassword(); got != adminPassword {
		t.Fatal("production OPERATIONAL_ADMIN_PASSWORD must be trimmed before hashing")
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

func TestValidateOperationalDatabaseDSNFailsClosedOutsideDevAndTest(t *testing.T) {
	securePassword := strings.Repeat("D", 24)
	for _, appEnv := range []string{"development", "test"} {
		t.Setenv("APP_ENV", appEnv)
		for _, dsn := range []string{
			"postgres://erp_user:change_me@127.0.0.1:5432/textile_erp?sslmode=disable",
			"host=127.0.0.1 user=erp_user password=change_me dbname=textile_erp sslmode=disable",
		} {
			if err := validateOperationalDatabaseDSN(appEnv, dsn); err != nil {
				t.Fatalf("development/test should keep accepting local DSNs: %v", err)
			}
		}
	}
	for _, appEnv := range []string{"", "production", "staging", "unknown"} {
		t.Run("env="+appEnv, func(t *testing.T) {
			for _, dsn := range []string{
				"postgres://erp_user@127.0.0.1:5432/textile_erp?sslmode=disable",
				"postgres://erp_user:change_me@127.0.0.1:5432/textile_erp?sslmode=disable",
				"postgres://erp_user:short-secret@127.0.0.1:5432/textile_erp?sslmode=disable",
				"host=127.0.0.1 user=erp_user dbname=textile_erp sslmode=disable",
				"host=127.0.0.1 user=erp_user password=short dbname=textile_erp sslmode=disable",
				"host=127.0.0.1 user=erp_user password='change_me_longer_than_16' dbname=textile_erp sslmode=disable",
			} {
				err := validateOperationalDatabaseDSN(appEnv, dsn)
				if err == nil {
					t.Fatalf("insecure production DSN in app env %q should be rejected", appEnv)
				}
				if strings.Contains(err.Error(), "change_me") || strings.Contains(err.Error(), "short-secret") || strings.Contains(err.Error(), "short") {
					t.Fatal("DSN validation error leaked credential material")
				}
			}
			for _, dsn := range []string{
				"postgres://erp_user:" + securePassword + "@127.0.0.1:5432/textile_erp?sslmode=disable",
				"host=127.0.0.1 user=erp_user password=" + securePassword + " dbname=textile_erp sslmode=disable",
				"host=127.0.0.1 user=erp_user password='" + securePassword + "' dbname=textile_erp sslmode=disable",
			} {
				if err := validateOperationalDatabaseDSN(appEnv, dsn); err != nil {
					t.Fatalf("secure production DSN should be accepted: %v", err)
				}
			}
		})
	}
}

func TestOpenOperationalDBRejectsInsecureProductionDatabaseURLBeforeConnecting(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("OPERATIONAL_DATABASE_URL", "postgres://erp_user:change_me@127.0.0.1:5432/textile_erp?sslmode=disable")
	db, driver, target, err := openOperationalDB()
	if db != nil || driver != "" || target != "" {
		t.Fatal("expected fail-closed operational DB without opening a connection")
	}
	if err == nil || !strings.Contains(err.Error(), "OPERATIONAL_DATABASE_URL") {
		t.Fatal("expected production DSN validation error before connecting")
	}
	if strings.Contains(err.Error(), "change_me") {
		t.Fatal("operational URL validation error leaked credential value")
	}
}
