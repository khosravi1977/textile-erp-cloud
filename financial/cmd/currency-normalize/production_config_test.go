package main

import (
	"os"
	"strings"
	"testing"
)

func clearCurrencyNormalizeCredentialEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"APP_ENV",
		"DB_PASSWORD",
		"DB_READ_PASSWORD",
		"DB_READ_HOST",
		"FINANCIAL_ADMIN_PASSWORD",
	} {
		key := key
		original, existed := os.LookupEnv(key)
		if err := os.Unsetenv(key); err != nil {
			t.Fatalf("could not clear %s for test", key)
		}
		t.Cleanup(func() {
			if existed {
				_ = os.Setenv(key, original)
			} else {
				_ = os.Unsetenv(key)
			}
		})
	}
}

func TestLoadValidatedConfigKeepsDevelopmentAndTestOpen(t *testing.T) {
	for _, appEnv := range []string{"development", "test"} {
		t.Run(appEnv, func(t *testing.T) {
			clearCurrencyNormalizeCredentialEnv(t)
			t.Setenv("APP_ENV", appEnv)
			if _, err := loadValidatedConfig(); err != nil {
				t.Fatalf("development/test should keep working without production credentials: %v", err)
			}
		})
	}
}

func TestLoadValidatedConfigRejectsWeakProductionCredentials(t *testing.T) {
	for _, tc := range []struct {
		name     string
		appEnv   string
		password string
		admin    string
	}{
		{name: "missing password", appEnv: "production", password: "", admin: strings.Repeat("A", 16)},
		{name: "placeholder password", appEnv: "production", password: "change_me_longer_than_16", admin: strings.Repeat("A", 16)},
		{name: "missing admin password", appEnv: "production", password: strings.Repeat("D", 24), admin: ""},
		{name: "unknown app env", appEnv: "staging", password: "short", admin: strings.Repeat("A", 24)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearCurrencyNormalizeCredentialEnv(t)
			t.Setenv("APP_ENV", tc.appEnv)
			t.Setenv("DB_PASSWORD", tc.password)
			t.Setenv("FINANCIAL_ADMIN_PASSWORD", tc.admin)
			if _, err := loadValidatedConfig(); err == nil {
				t.Fatal("expected unsafe production configuration to be rejected before connecting")
			}
		})
	}
}

func TestLoadValidatedConfigAcceptsExplicitSecureProductionCredentials(t *testing.T) {
	clearCurrencyNormalizeCredentialEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("DB_PASSWORD", strings.Repeat("D", 24))
	t.Setenv("FINANCIAL_ADMIN_PASSWORD", strings.Repeat("A", 24))
	cfg, err := loadValidatedConfig()
	if err != nil {
		t.Fatalf("secure explicit production configuration should pass validation: %v", err)
	}
	if cfg.Password != strings.Repeat("D", 24) {
		t.Fatal("expected explicit production DB password to reach the connector unchanged")
	}
	if cfg.ReadPass != cfg.Password {
		t.Fatal("an unset explicit read password should reuse the strong primary DB password")
	}
}
