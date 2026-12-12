package main

import (
	"errors"
	"strings"
	"testing"
)

func TestRunRequiredStartupTasksRunsMigrationsBeforeUserBootstrap(t *testing.T) {
	var calls []string
	err := runRequiredStartupTasks(
		func() error {
			calls = append(calls, "migrations")
			return nil
		},
		func() error {
			calls = append(calls, "financial-users")
			return nil
		},
	)
	if err != nil {
		t.Fatalf("run required startup tasks: %v", err)
	}
	if len(calls) != 2 || calls[0] != "migrations" || calls[1] != "financial-users" {
		t.Fatalf("startup task order = %v, want [migrations financial-users]", calls)
	}
}

func TestRunRequiredStartupTasksStopsWhenMigrationsFail(t *testing.T) {
	migrationFailure := errors.New("migration failed")
	userBootstrapCalled := false
	err := runRequiredStartupTasks(
		func() error { return migrationFailure },
		func() error {
			userBootstrapCalled = true
			return nil
		},
	)
	if !errors.Is(err, migrationFailure) {
		t.Fatalf("error = %v, want wrapped migration failure", err)
	}
	if !strings.Contains(err.Error(), "required database migrations failed") {
		t.Fatalf("error does not identify migration stage: %v", err)
	}
	if userBootstrapCalled {
		t.Fatal("financial-user bootstrap ran after migrations failed")
	}
}

func TestRunRequiredStartupTasksFailsWhenFinancialUserBootstrapFails(t *testing.T) {
	bootstrapFailure := errors.New("user bootstrap failed")
	migrationsCalled := false
	err := runRequiredStartupTasks(
		func() error {
			migrationsCalled = true
			return nil
		},
		func() error { return bootstrapFailure },
	)
	if !migrationsCalled {
		t.Fatal("database migrations did not run before user bootstrap")
	}
	if !errors.Is(err, bootstrapFailure) {
		t.Fatalf("error = %v, want wrapped bootstrap failure", err)
	}
	if !strings.Contains(err.Error(), "required financial-user bootstrap failed") {
		t.Fatalf("error does not identify bootstrap stage: %v", err)
	}
}

func TestRunRequiredStartupTasksRejectsMissingRequiredFunctions(t *testing.T) {
	if err := runRequiredStartupTasks(nil, func() error { return nil }); err == nil {
		t.Fatal("nil migration runner was accepted")
	}
	if err := runRequiredStartupTasks(func() error { return nil }, nil); err == nil {
		t.Fatal("nil financial-user bootstrap was accepted")
	}
}
