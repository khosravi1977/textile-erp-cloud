package main

import (
	"os"
	"strings"
	"testing"
)

func TestDBTestPasswordKeepsLegacyFallbackOnlyInDevAndTest(t *testing.T) {
	for _, appEnv := range []string{"development", "test", " Development ", "TEST"} {
		t.Run("env="+appEnv, func(t *testing.T) {
			t.Setenv("APP_ENV", appEnv)
			t.Setenv("DB_PASSWORD", "")
			if err := os.Unsetenv("DB_PASSWORD"); err != nil {
				t.Fatal(err)
			}
			password, err := dbTestPassword()
			if err != nil {
				t.Fatalf("expected dev/test fallback without error, got %v", err)
			}
			if password != "change_me" {
				t.Fatal("expected dev/test fallback default password when DB_PASSWORD is unset")
			}
			t.Setenv("DB_PASSWORD", "")
			password, err = dbTestPassword()
			if err != nil || password != "" {
				t.Fatal("expected existing empty DB_PASSWORD behavior to be preserved in dev/test")
			}
			t.Setenv("DB_PASSWORD", "local-dev-password")
			password, err = dbTestPassword()
			if err != nil {
				t.Fatalf("expected explicit dev/test password without error, got %v", err)
			}
			if password != "local-dev-password" {
				t.Fatal("expected explicit dev/test password to be preserved")
			}
		})
	}
}

func TestDBTestPasswordFailsClosedOutsideDevAndTest(t *testing.T) {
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
				password, err := dbTestPassword()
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
			password, err := dbTestPassword()
			if err != nil {
				t.Fatalf("expected secure production credential to pass in app env %q", appEnv)
			}
			if password != secureValue {
				t.Fatal("expected secure production credential to be returned trimmed")
			}
		})
	}
}
