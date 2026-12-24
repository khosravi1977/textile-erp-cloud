package middleware

import (
	"strings"
	"testing"
)

func TestValidateProductionJWTSecretFailClosed(t *testing.T) {
	for _, appEnv := range []string{"development", "test"} {
		t.Setenv("JWT_SECRET", "")
		if err := ValidateProductionJWTSecret(appEnv); err != nil {
			t.Fatalf("development/test without production JWT secret should be allowed: %v", err)
		}
	}

	t.Setenv("JWT_SECRET", strings.Repeat("J", 32))
	if err := ValidateProductionJWTSecret("production"); err != nil {
		t.Fatalf("secure production JWT secret should be accepted: %v", err)
	}
	if err := ValidateProductionJWTSecret(""); err != nil {
		t.Fatalf("unset APP_ENV must not bypass strict checks for secure JWT secret: %v", err)
	}

	for _, tc := range []struct {
		name   string
		appEnv string
		secret string
	}{
		{name: "missing production", appEnv: "production", secret: ""},
		{name: "missing unset", appEnv: "", secret: ""},
		{name: "missing unknown", appEnv: "staging", secret: ""},
		{name: "short production", appEnv: "production", secret: "short"},
		{name: "placeholder production", appEnv: "", secret: "prefix-change_me-" + strings.Repeat("x", 32)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("JWT_SECRET", tc.secret)
			err := ValidateProductionJWTSecret(tc.appEnv)
			if err == nil {
				t.Fatal("expected JWT secret to be rejected")
			}
			if !strings.Contains(err.Error(), "JWT_SECRET") {
				t.Fatalf("expected error to identify JWT_SECRET, got %q", err.Error())
			}
			if tc.secret != "" && strings.Contains(err.Error(), tc.secret) {
				t.Fatal("error must not expose a rejected JWT secret value")
			}
		})
	}
}

func TestJWTSecretFallbackRestrictedToDevAndTest(t *testing.T) {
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
			t.Setenv("JWT_SECRET", "")
			if got := jwtSecret(); got != "" {
				t.Fatal("JWT_SECRET must not use a fallback outside development/test")
			}
		})
	}

	for _, appEnv := range []string{"development", "test"} {
		t.Run(appEnv, func(t *testing.T) {
			t.Setenv("APP_ENV", appEnv)
			t.Setenv("JWT_SECRET", "")
			if got := jwtSecret(); got == "" {
				t.Fatal("development/test must keep a local JWT secret fallback")
			}
		})
	}

	t.Run("explicit production value", func(t *testing.T) {
		explicit := strings.Repeat("J", 32)
		t.Setenv("APP_ENV", "production")
		t.Setenv("JWT_SECRET", explicit)
		if got := jwtSecret(); got != explicit {
			t.Fatal("explicit production JWT_SECRET must be preserved")
		}
	})
}
