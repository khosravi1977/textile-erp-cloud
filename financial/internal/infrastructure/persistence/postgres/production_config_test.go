package postgres

import (
	"os"
	"strings"
	"testing"
)

func clearFinancialCredentialEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{"APP_ENV", "DB_PASSWORD", "DB_READ_PASSWORD", "DB_READ_HOST", "FINANCIAL_ADMIN_PASSWORD"} {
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

func secureFinancialTestConfig() Config {
	return Config{
		Host:       "localhost",
		Port:       "5432",
		User:       "test_user",
		Password:   strings.Repeat("D", 16),
		DBName:     "test_db",
		SSLMode:    "disable",
		ReadHost:   "",
		ReadPort:   "5432",
		ReadUser:   "test_user",
		ReadPass:   strings.Repeat("R", 16),
		ReadDBName: "test_db",
	}
}

func TestFinancialLoadConfigCredentialFallbacksRestrictedToDevAndTest(t *testing.T) {
	for _, tc := range []struct {
		name   string
		appEnv string
	}{
		{name: "unset", appEnv: ""},
		{name: "production", appEnv: "production"},
		{name: "unknown", appEnv: "staging"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearFinancialCredentialEnv(t)
			t.Setenv("APP_ENV", tc.appEnv)
			cfg := LoadConfig()
			if cfg.Password != "" {
				t.Fatal("DB_PASSWORD must not use a fallback outside development/test")
			}
			if cfg.ReadPass != "" {
				t.Fatal("DB_READ_PASSWORD must not fall back to DB_PASSWORD outside development/test")
			}
		})
	}

	for _, appEnv := range []string{"development", "test"} {
		t.Run(appEnv, func(t *testing.T) {
			clearFinancialCredentialEnv(t)
			t.Setenv("APP_ENV", appEnv)
			cfg := LoadConfig()
			if cfg.Password == "" {
				t.Fatal("development/test must keep a local DB_PASSWORD fallback")
			}
			if cfg.ReadPass == "" {
				t.Fatal("development/test must keep a local DB_READ_PASSWORD fallback")
			}
		})
	}
}

func TestFinancialLoadConfigKeepsExplicitProductionValues(t *testing.T) {
	dbPassword := strings.Repeat("D", 24)
	readPassword := strings.Repeat("R", 24)
	clearFinancialCredentialEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("DB_PASSWORD", dbPassword)
	t.Setenv("DB_READ_PASSWORD", readPassword)
	cfg := LoadConfig()
	if cfg.Password != dbPassword || cfg.ReadPass != readPassword {
		t.Fatal("explicit production DB passwords must be preserved")
	}
}

func TestFinancialLoadConfigReadReplicaReusesExplicitPrimaryCredential(t *testing.T) {
	dbPassword := strings.Repeat("D", 24)
	clearFinancialCredentialEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("DB_PASSWORD", dbPassword)
	t.Setenv("DB_READ_HOST", "replica-fixture")
	t.Setenv("FINANCIAL_ADMIN_PASSWORD", strings.Repeat("A", 24))
	cfg := LoadConfig()
	if cfg.ReadPass != dbPassword {
		t.Fatal("an unset DB_READ_PASSWORD should reuse the explicit primary DB_PASSWORD")
	}
	if err := ValidateProductionConfig("production", cfg); err != nil {
		t.Fatalf("read replica using the explicit strong primary password should pass validation: %v", err)
	}
}

func TestFinancialLoadConfigExplicitEmptyReadPasswordFailsClosedInProduction(t *testing.T) {
	clearFinancialCredentialEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("DB_PASSWORD", strings.Repeat("D", 24))
	t.Setenv("DB_READ_HOST", "replica-fixture")
	t.Setenv("DB_READ_PASSWORD", "")
	t.Setenv("FINANCIAL_ADMIN_PASSWORD", strings.Repeat("A", 24))
	cfg := LoadConfig()
	if cfg.ReadPass != "" {
		t.Fatal("an explicitly empty DB_READ_PASSWORD should not silently reuse another secret")
	}
	if err := ValidateProductionConfig("production", cfg); err == nil {
		t.Fatal("an explicitly empty read-replica password must fail closed when a read host is configured")
	}
}

func TestValidateFinancialProductionConfigFailClosed(t *testing.T) {
	for _, appEnv := range []string{"development", "test"} {
		clearFinancialCredentialEnv(t)
		if err := ValidateProductionConfig(appEnv, Config{}); err != nil {
			t.Fatalf("development/test without production credentials should be allowed: %v", err)
		}
	}

	clearFinancialCredentialEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("FINANCIAL_ADMIN_PASSWORD", strings.Repeat("A", 16))
	if err := ValidateProductionConfig("production", secureFinancialTestConfig()); err != nil {
		t.Fatalf("secure production configuration should be accepted: %v", err)
	}
	if err := ValidateProductionConfig("", secureFinancialTestConfig()); err != nil {
		t.Fatalf("unset APP_ENV must not bypass strict checks for secure credentials: %v", err)
	}

	cases := []struct {
		name          string
		appEnv        string
		mutate        func(*Config)
		adminPassword string
		wantErrKey    string
		rejectedValue string
	}{
		{
			name:          "missing database password",
			appEnv:        "production",
			mutate:        func(cfg *Config) { cfg.Password = "" },
			adminPassword: strings.Repeat("A", 16),
			wantErrKey:    "DB_PASSWORD",
		},
		{
			name:          "short database password",
			appEnv:        "",
			mutate:        func(cfg *Config) { cfg.Password = "short" },
			adminPassword: strings.Repeat("A", 16),
			wantErrKey:    "DB_PASSWORD",
			rejectedValue: "short",
		},
		{
			name:          "placeholder database password",
			appEnv:        "staging",
			mutate:        func(cfg *Config) { cfg.Password = "prefix-change_me-" + strings.Repeat("x", 20) },
			adminPassword: strings.Repeat("A", 16),
			wantErrKey:    "DB_PASSWORD",
			rejectedValue: "prefix-change_me-" + strings.Repeat("x", 20),
		},
		{
			name:          "short read replica password",
			appEnv:        "production",
			mutate:        func(cfg *Config) { cfg.ReadHost = "replica-fixture"; cfg.ReadPass = "short" },
			adminPassword: strings.Repeat("A", 16),
			wantErrKey:    "DB_READ_PASSWORD",
			rejectedValue: "short",
		},
		{
			name:          "missing financial admin password",
			appEnv:        "production",
			mutate:        func(cfg *Config) {},
			adminPassword: "",
			wantErrKey:    "FINANCIAL_ADMIN_PASSWORD",
		},
		{
			name:          "placeholder financial admin password",
			appEnv:        "production",
			mutate:        func(cfg *Config) {},
			adminPassword: "prefix-admin123-" + strings.Repeat("x", 20),
			wantErrKey:    "FINANCIAL_ADMIN_PASSWORD",
			rejectedValue: "prefix-admin123-" + strings.Repeat("x", 20),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clearFinancialCredentialEnv(t)
			t.Setenv("FINANCIAL_ADMIN_PASSWORD", tc.adminPassword)
			cfg := secureFinancialTestConfig()
			tc.mutate(&cfg)
			err := ValidateProductionConfig(tc.appEnv, cfg)
			if err == nil {
				t.Fatal("expected production configuration to be rejected")
			}
			if !strings.Contains(err.Error(), tc.wantErrKey) {
				t.Fatalf("expected error to identify %s, got %q", tc.wantErrKey, err.Error())
			}
			if tc.rejectedValue != "" && strings.Contains(err.Error(), tc.rejectedValue) {
				t.Fatal("error must not expose a rejected credential value")
			}
		})
	}
}

func TestEnsureFinancialUsersRejectsInsecureProductionAdminPassword(t *testing.T) {
	for _, tc := range []struct {
		name     string
		appEnv   string
		password string
	}{
		{name: "missing", appEnv: "production", password: ""},
		{name: "short", appEnv: "", password: "short"},
		{name: "placeholder", appEnv: "staging", password: "prefix-change_me-" + strings.Repeat("x", 20)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearFinancialCredentialEnv(t)
			t.Setenv("APP_ENV", tc.appEnv)
			t.Setenv("FINANCIAL_ADMIN_PASSWORD", tc.password)
			err := EnsureFinancialUsers(nil)
			if err == nil {
				t.Fatal("expected insecure production admin password to be rejected")
			}
			if !strings.Contains(err.Error(), "FINANCIAL_ADMIN_PASSWORD") {
				t.Fatalf("expected error to identify FINANCIAL_ADMIN_PASSWORD, got %q", err.Error())
			}
			if tc.password != "" && strings.Contains(err.Error(), tc.password) {
				t.Fatal("error must not expose a rejected credential value")
			}
		})
	}
}
