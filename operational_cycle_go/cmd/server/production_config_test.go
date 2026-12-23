package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func operationalProductionConfigArgs() (string, string, string, string) {
	return "production",
		strings.Repeat("A", 16),
		strings.Repeat("S", 32),
		strings.Repeat("D", 16)
}

func TestValidateOperationalProductionConfigFailClosed(t *testing.T) {
	t.Parallel()

	for _, appEnv := range []string{"development", "test"} {
		if err := validateOperationalProductionConfig(appEnv, "", "", "", true); err != nil {
			t.Fatalf("explicit %s config should be allowed without production credentials: %v", appEnv, err)
		}
	}

	appEnv, adminPassword, portalSecret, dbPassword := operationalProductionConfigArgs()
	if err := validateOperationalProductionConfig(appEnv, adminPassword, portalSecret, dbPassword, true); err != nil {
		t.Fatalf("secure production config should be accepted: %v", err)
	}
	if err := validateOperationalProductionConfig("", adminPassword, portalSecret, dbPassword, true); err != nil {
		t.Fatalf("unset APP_ENV must not bypass strict checks for secure credentials: %v", err)
	}
	if err := validateOperationalProductionConfig(appEnv, adminPassword, portalSecret, "", false); err != nil {
		t.Fatalf("DB_PASSWORD should not be required when a database URL or non-PostgreSQL driver is used: %v", err)
	}

	cases := []struct {
		name              string
		appEnv            string
		adminPassword     string
		portalSecret      string
		dbPassword        string
		requireDBPassword bool
		wantErrKey        string
	}{
		{name: "missing APP_ENV rejects weak admin password", appEnv: "", adminPassword: "short", portalSecret: portalSecret, dbPassword: dbPassword, requireDBPassword: true, wantErrKey: "OPERATIONAL_ADMIN_PASSWORD"},
		{name: "unknown APP_ENV rejects weak admin password", appEnv: "staging", adminPassword: "short", portalSecret: portalSecret, dbPassword: dbPassword, requireDBPassword: true, wantErrKey: "OPERATIONAL_ADMIN_PASSWORD"},
		{name: "short admin password", appEnv: appEnv, adminPassword: "short", portalSecret: portalSecret, dbPassword: dbPassword, requireDBPassword: true, wantErrKey: "OPERATIONAL_ADMIN_PASSWORD"},
		{name: "placeholder admin password", appEnv: appEnv, adminPassword: "change_this_" + strings.Repeat("x", 20), portalSecret: portalSecret, dbPassword: dbPassword, requireDBPassword: true, wantErrKey: "OPERATIONAL_ADMIN_PASSWORD"},
		{name: "short portal secret", appEnv: appEnv, adminPassword: adminPassword, portalSecret: "short", dbPassword: dbPassword, requireDBPassword: true, wantErrKey: "OPERATIONAL_PORTAL_SECRET"},
		{name: "placeholder portal secret", appEnv: appEnv, adminPassword: adminPassword, portalSecret: "prefix-admin123-" + strings.Repeat("x", 32), dbPassword: dbPassword, requireDBPassword: true, wantErrKey: "OPERATIONAL_PORTAL_SECRET"},
		{name: "short database password", appEnv: appEnv, adminPassword: adminPassword, portalSecret: portalSecret, dbPassword: "short", requireDBPassword: true, wantErrKey: "DB_PASSWORD"},
		{name: "placeholder database password", appEnv: appEnv, adminPassword: adminPassword, portalSecret: portalSecret, dbPassword: "prefix-change_me-" + strings.Repeat("x", 20), requireDBPassword: true, wantErrKey: "DB_PASSWORD"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateOperationalProductionConfig(tc.appEnv, tc.adminPassword, tc.portalSecret, tc.dbPassword, tc.requireDBPassword)
			if err == nil {
				t.Fatal("expected production configuration to be rejected")
			}
			if !strings.Contains(err.Error(), tc.wantErrKey) {
				t.Fatalf("expected error to identify %s without exposing its value, got %q", tc.wantErrKey, err.Error())
			}
			for _, value := range []string{tc.adminPassword, tc.portalSecret, tc.dbPassword} {
				if value != "" && strings.Contains(err.Error(), value) {
					t.Fatalf("error must not expose a rejected credential value")
				}
			}
		})
	}
}

func TestProductionComposeSetsAppEnvProductionForOperational(t *testing.T) {
	t.Parallel()

	payload, err := os.ReadFile(filepath.Join("..", "..", "..", "deploy", "docker-compose.vps.yml"))
	if err != nil {
		t.Fatalf("read production compose file: %v", err)
	}
	if !operationalComposeServiceHasAppEnvProduction(string(payload), "operational-app") {
		t.Fatal("production compose service operational-app must set APP_ENV: production")
	}
}

func operationalComposeServiceHasAppEnvProduction(source, service string) bool {
	lines := strings.Split(source, "\n")
	header := "  " + service + ":"
	inService := false
	for _, line := range lines {
		line = strings.TrimRight(line, "\r")
		if line == header {
			inService = true
			continue
		}
		if !inService {
			continue
		}
		if line != "" && !strings.HasPrefix(line, " ") {
			return false
		}
		if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "    ") && strings.HasSuffix(strings.TrimSpace(line), ":") {
			return false
		}
		if strings.TrimSpace(line) == "APP_ENV: production" {
			return true
		}
	}
	return false
}
