package main

import (
	"fmt"
	"os"
	"strings"
)

func validatePortalProductionConfig(appEnv, adminPassword, sessionSecret, financialJWTKey, operationalSessionSecret, operationalAdminPassword, coolerStoreSecret string) error {
	if isPortalDevOrTestEnv(appEnv) {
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

func isPortalDevOrTestEnv(appEnv string) bool {
	appEnv = strings.ToLower(strings.TrimSpace(appEnv))
	return appEnv == "development" || appEnv == "test"
}

func portalRuntimeCredentials(appEnv string) (adminUsername, adminPassword, sessionSecret, coolerStoreSecret, financialJWTKey, operationalAdminPassword, operationalSessionSecret string) {
	adminUsername = strings.TrimSpace(os.Getenv("PORTAL_ADMIN_USERNAME"))
	adminPassword = strings.TrimSpace(os.Getenv("PORTAL_ADMIN_PASSWORD"))
	sessionSecret = strings.TrimSpace(os.Getenv("PORTAL_SESSION_SECRET"))
	coolerStoreSecret = strings.TrimSpace(os.Getenv("PORTAL_COOLER_STORE_SECRET"))
	financialJWTKey = strings.TrimSpace(os.Getenv("PORTAL_FINANCIAL_JWT_SECRET"))
	operationalAdminPassword = strings.TrimSpace(os.Getenv("OPERATIONAL_ADMIN_PASSWORD"))
	operationalSessionSecret = strings.TrimSpace(os.Getenv("PORTAL_OPERATIONAL_SECRET"))
	if !isPortalDevOrTestEnv(appEnv) {
		return
	}
	adminUsername = env("PORTAL_ADMIN_USERNAME", "admin")
	adminPassword = env("PORTAL_ADMIN_PASSWORD", "change_this_portal_admin_password")
	sessionSecret = env("PORTAL_SESSION_SECRET", "change_this_portal_session_secret")
	coolerStoreSecret = env("PORTAL_COOLER_STORE_SECRET", sessionSecret)
	financialJWTKey = env("PORTAL_FINANCIAL_JWT_SECRET", env("JWT_SECRET", ""))
	operationalAdminPassword = env("OPERATIONAL_ADMIN_PASSWORD", "admin123")
	operationalSessionSecret = env("PORTAL_OPERATIONAL_SECRET", sessionSecret)
	return
}

func validatePortalProductionAdminUsername(appEnv, adminUsername string) error {
	if isPortalDevOrTestEnv(appEnv) {
		return nil
	}
	if strings.TrimSpace(adminUsername) == "" {
		return fmt.Errorf("PORTAL_ADMIN_USERNAME must be configured in production")
	}
	return nil
}
