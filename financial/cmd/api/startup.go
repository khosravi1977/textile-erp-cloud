package main

import (
	"errors"
	"fmt"
)

// runRequiredStartupTasks gates API startup on schema migrations and the
// financial-user bootstrap. A partially initialized financial database must
// never be exposed as a healthy API.
func runRequiredStartupTasks(runMigrations, ensureFinancialUsers func() error) error {
	if runMigrations == nil {
		return errors.New("required migration runner is nil")
	}
	if ensureFinancialUsers == nil {
		return errors.New("required financial-user bootstrap is nil")
	}
	if err := runMigrations(); err != nil {
		return fmt.Errorf("required database migrations failed: %w", err)
	}
	if err := ensureFinancialUsers(); err != nil {
		return fmt.Errorf("required financial-user bootstrap failed: %w", err)
	}
	return nil
}
