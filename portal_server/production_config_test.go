package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func portalProductionConfigArgs() []string {
	return []string{
		"production",
		strings.Repeat("A", 16),
		strings.Repeat("S", 32),
		strings.Repeat("J", 32),
		strings.Repeat("O", 32),
		strings.Repeat("P", 16),
		strings.Repeat("C", 32),
	}
}

func validatePortalConfigArgs(args []string) error {
	return validatePortalProductionConfig(args[0], args[1], args[2], args[3], args[4], args[5], args[6])
}

func TestValidatePortalProductionConfigFailClosed(t *testing.T) {
	t.Parallel()

	for _, appEnv := range []string{"development", "test"} {
		args := []string{appEnv, "", "", "", "", "", ""}
		if err := validatePortalConfigArgs(args); err != nil {
			t.Fatalf("explicit %s config should be allowed without production credentials: %v", appEnv, err)
		}
	}

	if err := validatePortalConfigArgs(portalProductionConfigArgs()); err != nil {
		t.Fatalf("secure production config should be accepted: %v", err)
	}
	unsetProduction := portalProductionConfigArgs()
	unsetProduction[0] = ""
	if err := validatePortalConfigArgs(unsetProduction); err != nil {
		t.Fatalf("unset APP_ENV must not bypass strict checks for secure credentials: %v", err)
	}

	names := []string{"APP_ENV", "PORTAL_ADMIN_PASSWORD", "PORTAL_SESSION_SECRET", "PORTAL_FINANCIAL_JWT_SECRET", "PORTAL_OPERATIONAL_SECRET", "OPERATIONAL_ADMIN_PASSWORD", "PORTAL_COOLER_STORE_SECRET"}
	cases := []struct {
		name       string
		edits      map[int]string
		wantErrKey string
	}{
		{name: "missing APP_ENV rejects weak credentials", edits: map[int]string{0: "", 1: "short"}, wantErrKey: "PORTAL_ADMIN_PASSWORD"},
		{name: "unknown APP_ENV rejects weak credentials", edits: map[int]string{0: "staging", 1: "short"}, wantErrKey: "PORTAL_ADMIN_PASSWORD"},
		{name: "short admin password", edits: map[int]string{1: "short"}, wantErrKey: names[1]},
		{name: "placeholder admin password", edits: map[int]string{1: "change_this_" + strings.Repeat("x", 20)}, wantErrKey: names[1]},
		{name: "short session secret", edits: map[int]string{2: "short"}, wantErrKey: names[2]},
		{name: "placeholder session secret", edits: map[int]string{2: "prefix-change_me-" + strings.Repeat("x", 32)}, wantErrKey: names[2]},
		{name: "short financial JWT secret", edits: map[int]string{3: "short"}, wantErrKey: names[3]},
		{name: "short operational session secret", edits: map[int]string{4: "short"}, wantErrKey: names[4]},
		{name: "short operational admin password", edits: map[int]string{5: "short"}, wantErrKey: names[5]},
		{name: "short cooler store secret", edits: map[int]string{6: "short"}, wantErrKey: names[6]},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args := portalProductionConfigArgs()
			for index, value := range tc.edits {
				args[index] = value
			}
			err := validatePortalConfigArgs(args)
			if err == nil {
				t.Fatal("expected production configuration to be rejected")
			}
			if !strings.Contains(err.Error(), tc.wantErrKey) {
				t.Fatalf("expected error to identify %s without exposing its value, got %q", tc.wantErrKey, err.Error())
			}
			for _, value := range tc.edits {
				if value != "" && strings.Contains(err.Error(), value) {
					t.Fatalf("error must not expose a rejected credential value")
				}
			}
		})
	}
}

func TestProductionComposeSetsAppEnvProductionForPortalServices(t *testing.T) {
	t.Parallel()

	payload, err := os.ReadFile(filepath.Join("..", "deploy", "docker-compose.vps.yml"))
	if err != nil {
		t.Fatalf("read production compose file: %v", err)
	}
	source := string(payload)
	for _, service := range []string{"operational-app", "portal"} {
		block, ok := composeServiceBlock(source, service)
		if !ok {
			t.Fatalf("production compose is missing service %s", service)
		}
		if !strings.Contains(block, "APP_ENV: production") {
			t.Fatalf("production compose service %s must set APP_ENV: production", service)
		}
	}
}

func composeServiceBlock(source, service string) (string, bool) {
	lines := strings.Split(source, "\n")
	header := "  " + service + ":"
	start := -1
	for i, line := range lines {
		if strings.TrimRight(line, "\r") == header {
			start = i
			break
		}
	}
	if start < 0 {
		return "", false
	}
	var block strings.Builder
	for i := start + 1; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], "\r")
		if line != "" && !strings.HasPrefix(line, " ") {
			break
		}
		if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "    ") && strings.HasSuffix(strings.TrimSpace(line), ":") {
			break
		}
		block.WriteString(line)
		block.WriteByte('\n')
	}
	return block.String(), true
}
