package middleware

import (
	"strings"
	"testing"
)

func TestProductionJWTRejectsMissingAndPlaceholderSecrets(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	for _, secret := range []string{
		"",
		"short-secret",
		"change_this_to_a_long_random_secret_value",
		"replace_with_a_real_random_secret_key",
		"textile-erp-dev-secret",
	} {
		t.Run(secret, func(t *testing.T) {
			t.Setenv("JWT_SECRET", secret)
			if err := ValidateJWTSecret(); err == nil {
				t.Fatal("unsafe production JWT secret was accepted")
			}
			if _, err := SignJWT(map[string]interface{}{"sub": "test"}); err == nil {
				t.Fatal("JWT signing must fail with unsafe production configuration")
			}
			if _, err := VerifyJWT("header.payload.signature"); err == nil {
				t.Fatal("JWT verification must fail closed with unsafe production configuration")
			}
		})
	}
}

func TestProductionJWTRoundTripRequiresStrongConfiguredSecret(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", strings.Repeat("secure-random-key-", 3))
	if err := ValidateJWTSecret(); err != nil {
		t.Fatalf("valid production key rejected: %v", err)
	}
	token, err := SignJWT(map[string]interface{}{"sub": "tenant-user", "company_id": 42})
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	claims, err := VerifyJWT(token)
	if err != nil {
		t.Fatalf("verify token: %v", err)
	}
	if claims["sub"] != "tenant-user" || claims["company_id"] != float64(42) {
		t.Fatalf("unexpected claims: %#v", claims)
	}
}

func TestDevelopmentJWTUsesLocalFallbackOnlyOutsideProduction(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("JWT_SECRET", "")
	token, err := SignJWT(map[string]interface{}{"sub": "local-dev"})
	if err != nil {
		t.Fatalf("development token signing failed: %v", err)
	}
	if _, err := VerifyJWT(token); err != nil {
		t.Fatalf("development token verification failed: %v", err)
	}
}
