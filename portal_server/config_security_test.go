package main

import "testing"

func TestPortalProductionConfigRejectsMissingAndPlaceholderSecrets(t *testing.T) {
	valid := struct {
		admin, session, financial, operational string
	}{
		admin:       "A-secure-portal-admin-password-2026!",
		session:     "portal-session-random-key-32-bytes-2026",
		financial:   "financial-jwt-random-key-32-bytes-2026",
		operational: "operational-portal-random-key-32-bytes",
	}
	if err := portalProductionConfigError("production", valid.admin, valid.session, valid.financial, valid.operational); err != nil {
		t.Fatalf("secure production configuration rejected: %v", err)
	}

	tests := []struct {
		name, admin, session, financial, operational string
	}{
		{"missing portal admin password", "", valid.session, valid.financial, valid.operational},
		{"placeholder portal admin password", "change_this_admin_password_123456", valid.session, valid.financial, valid.operational},
		{"missing session secret", valid.admin, "", valid.financial, valid.operational},
		{"short session secret", valid.admin, "short", valid.financial, valid.operational},
		{"placeholder session secret", valid.admin, "replace_with_a_real_random_secret_key_long_enough", valid.financial, valid.operational},
		{"missing financial jwt secret", valid.admin, valid.session, "", valid.operational},
		{"placeholder financial jwt secret", valid.admin, valid.session, "change_this_to_a_long_random_secret_123456", valid.operational},
		{"missing operational secret", valid.admin, valid.session, valid.financial, ""},
		{"replace_with operational secret", valid.admin, valid.session, valid.financial, "replace_with_another_32_random_characters"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := portalProductionConfigError("production", test.admin, test.session, test.financial, test.operational); err == nil {
				t.Fatal("unsafe production configuration was accepted")
			}
		})
	}
}

func TestPortalProductionConfigDoesNotRequireProductionSecretsInDevelopment(t *testing.T) {
	if err := portalProductionConfigError("development", "", "", "", ""); err != nil {
		t.Fatalf("development config should not use production validation: %v", err)
	}
}
