package main

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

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
	if isOperationalDevOrTestEnv(appEnv) {
		return nil
	}
	password, ok := postgresDSNPassword(dsn)
	if !ok || isInsecureProductionCredential(password, 16) {
		return errors.New("OPERATIONAL_DATABASE_URL must contain a secure database password in production")
	}
	return nil
}
