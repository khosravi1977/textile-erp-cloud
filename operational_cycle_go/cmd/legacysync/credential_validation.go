package main

import (
	"errors"
	"net/url"
	"os"
	"regexp"
	"strings"
)

func legacySyncDBPassword() (string, error) {
	appEnv := strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV")))
	if appEnv == "development" || appEnv == "test" {
		return env("DB_PASSWORD", "change_me"), nil
	}
	password := strings.TrimSpace(os.Getenv("DB_PASSWORD"))
	if isInsecureLegacySyncDBPassword(password) {
		return "", errors.New("DB_PASSWORD must contain at least 16 secure characters in production")
	}
	return password, nil
}

func isInsecureLegacySyncDBPassword(password string) bool {
	password = strings.TrimSpace(password)
	for _, marker := range []string{"change_this", "change_me", "admin123", "local-secret", "secret-change", "password123"} {
		if len(password) < 16 || strings.Contains(strings.ToLower(password), marker) {
			return true
		}
	}
	return false
}

var operationalDSNPasswordPattern = regexp.MustCompile(`(?i)(?:^|\s)password\s*=\s*(?:'((?:[^'\\]|\\.)*)'|([^\s]+))`)

func postgresDSNPassword(dsn string) (string, bool) {
	dsn = strings.TrimSpace(dsn)
	lower := strings.ToLower(dsn)
	if strings.HasPrefix(lower, "postgres://") || strings.HasPrefix(lower, "postgresql://") {
		parsed, err := url.Parse(dsn)
		if err != nil || parsed.User == nil {
			return "", false
		}
		password, ok := parsed.User.Password()
		return password, ok && password != ""
	}
	match := operationalDSNPasswordPattern.FindStringSubmatch(dsn)
	if len(match) == 0 {
		return "", false
	}
	if match[1] != "" {
		password := strings.ReplaceAll(match[1], `\'`, `'`)
		password = strings.ReplaceAll(password, `\\`, `\`)
		return password, password != ""
	}
	return match[2], match[2] != ""
}

func validateOperationalDatabaseDSN(appEnv, dsn string) error {
	appEnv = strings.ToLower(strings.TrimSpace(appEnv))
	if appEnv == "development" || appEnv == "test" {
		return nil
	}
	password, ok := postgresDSNPassword(dsn)
	if !ok || isInsecureLegacySyncDBPassword(password) {
		return errors.New("OPERATIONAL_DATABASE_URL must contain a secure database password in production")
	}
	return nil
}
