package operationalbridge

import (
	"strings"
	"testing"
)

func TestOperationalBridgeDBPasswordKeepsFallbackOnlyInDevAndTest(t *testing.T) {
	for _, appEnv := range []string{"development", "test", " Development ", "TEST"} {
		t.Run("env="+appEnv, func(t *testing.T) {
			t.Setenv("APP_ENV", appEnv)
			for _, value := range []string{"", "   "} {
				t.Setenv("DB_PASSWORD", value)
				password, err := operationalBridgeDBPassword()
				if err != nil {
					t.Fatalf("expected dev/test fallback without error, got %v", err)
				}
				if password != "change_me" {
					t.Fatal("expected dev/test fallback default password")
				}
			}
			t.Setenv("DB_PASSWORD", " local-dev-password ")
			password, err := operationalBridgeDBPassword()
			if err != nil {
				t.Fatalf("expected explicit dev/test password without error, got %v", err)
			}
			if password != "local-dev-password" {
				t.Fatal("expected explicit dev/test password to be preserved")
			}
		})
	}
}

func TestOperationalBridgeDBPasswordFailsClosedOutsideDevAndTest(t *testing.T) {
	insecureValues := []string{
		"",
		"   ",
		"short",
		"change_me",
		"change_me_longer_than_16",
		"Change_This_Longer_Than_16",
		"admin1234567890123",
		"local-secret-123456789",
		"secret-change-1234567",
		"password1234567890",
	}
	for _, appEnv := range []string{"", "production", "staging", "preprod", "unknown"} {
		t.Run("env="+appEnv, func(t *testing.T) {
			t.Setenv("APP_ENV", appEnv)
			for _, value := range insecureValues {
				t.Setenv("DB_PASSWORD", value)
				password, err := operationalBridgeDBPassword()
				if err == nil {
					t.Fatalf("expected insecure production credential in app env %q to fail closed", appEnv)
				}
				if password != "" {
					t.Fatal("expected empty password on fail-closed error")
				}
				if strings.Contains(err.Error(), "change_me") || (value != "" && strings.Contains(err.Error(), value)) {
					t.Fatal("validation error leaked credential value")
				}
			}
			const secureValue = "S3cure-Local-Test-Value-42"
			t.Setenv("DB_PASSWORD", " "+secureValue+" ")
			password, err := operationalBridgeDBPassword()
			if err != nil {
				t.Fatalf("expected secure production credential to pass in app env %q", appEnv)
			}
			if password != secureValue {
				t.Fatal("expected secure production credential to be returned trimmed")
			}
		})
	}
}

func TestIsInsecureProductionCredentialRejectsWeakValues(t *testing.T) {
	cases := []struct {
		name  string
		value string
		min   int
		want  bool
	}{
		{name: "too short", value: "abcdefghijklmno", min: 16, want: true},
		{name: "exact length", value: "abcdefghijklmnop", min: 16, want: false},
		{name: "change_me marker", value: "change_me_longer_than_16", min: 16, want: true},
		{name: "change_this marker", value: "CHANGE_THIS_LONGER_THAN_16", min: 16, want: true},
		{name: "admin123 marker", value: "admin1234567890123", min: 16, want: true},
		{name: "password123 marker", value: "PASSWORD1234567890", min: 16, want: true},
		{name: "whitespace only", value: "                 ", min: 16, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isInsecureProductionCredential(tc.value, tc.min); got != tc.want {
				t.Fatalf("isInsecureProductionCredential() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestNewFromEnvRejectsInsecureProductionPasswordBeforeConnecting(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("OPERATIONAL_DATABASE_URL", "")
	t.Setenv("OPERATIONAL_DB_DRIVER", "postgres")
	t.Setenv("DB_PASSWORD", "change_me")
	bridge, err := NewFromEnv()
	if bridge != nil {
		t.Fatal("expected no bridge on fail-closed production validation")
	}
	if err == nil || !strings.Contains(err.Error(), "DB_PASSWORD must contain at least 16 secure characters in production") {
		t.Fatal("expected production DB_PASSWORD validation error before connecting")
	}
	if strings.Contains(err.Error(), "change_me") {
		t.Fatal("bridge validation error leaked credential value")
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

func TestNewFromEnvRejectsInsecureProductionDatabaseURLBeforeConnecting(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("OPERATIONAL_DATABASE_URL", "postgres://erp_user:change_me@127.0.0.1:5432/textile_erp?sslmode=disable")
	bridge, err := NewFromEnv()
	if bridge != nil {
		t.Fatal("expected no bridge on insecure production URL")
	}
	if err == nil || !strings.Contains(err.Error(), "OPERATIONAL_DATABASE_URL") {
		t.Fatal("expected production DSN validation error before connecting")
	}
	if strings.Contains(err.Error(), "change_me") {
		t.Fatal("bridge URL validation error leaked credential value")
	}
}
