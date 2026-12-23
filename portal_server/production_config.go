package main

import (
	"fmt"
	"strings"
)

func validatePortalProductionConfig(appEnv, adminPassword, sessionSecret, financialJWTKey, operationalSessionSecret, operationalAdminPassword, coolerStoreSecret string) error {
	appEnv = strings.ToLower(strings.TrimSpace(appEnv))
	if appEnv == "development" || appEnv == "test" {
		return nil
	}
	values := []struct {
		key    string
		value  string
		minLen int
	}{
		{"PORTAL_ADMIN_PASSWORD", adminPassword, 16},
		{"PORTAL_SESSION_SECRET", sessionSecret, 32},
		{"PORTAL_FINANCIAL_JWT_SECRET", financialJWTKey, 32},
		{"PORTAL_OPERATIONAL_SECRET", operationalSessionSecret, 32},
		{"OPERATIONAL_ADMIN_PASSWORD", operationalAdminPassword, 16},
		{"PORTAL_COOLER_STORE_SECRET", coolerStoreSecret, 32},
	}
	for _, item := range values {
		if isInsecureProductionCredential(item.value, item.minLen) {
			return fmt.Errorf("%s must contain at least %d secure characters in production", item.key, item.minLen)
		}
	}
	return nil
}

func isInsecureProductionCredential(value string, minLen int) bool {
	value = strings.TrimSpace(value)
	if len(value) < minLen {
		return true
	}
	lower := strings.ToLower(value)
	for _, marker := range []string{"change_this", "change_me", "admin123", "local-secret", "secret-change", "password123"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}
