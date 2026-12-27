package handler

import (
	"testing"
	"time"
)

func TestNormalizeAccountOpeningDatesAddsPersistentValidDate(t *testing.T) {
	state := testWorkspace(t, `{
		"accounts": [
			{"id":"new-bank","name":"بانک تازه","type":"بانک","opening":500},
			{"id":"legacy-bank","name":"بانک قدیمی","type":"بانک","opening":100,"createdAt":"2026-08-24"},
			{"id":"dated-bank","name":"بانک تاریخ‌دار","type":"بانک","opening":200,"date":"2026-08-01"},
			{"id":"zero-bank","name":"بانک بدون مانده","type":"بانک","opening":0}
		]
	}`)
	at := time.Date(2026, 12, 27, 20, 0, 0, 0, time.UTC)
	normalizeAccountOpeningDates(state, at)
	rows := rowsFrom(state, "accounts")
	if got := firstText(rows[0], "date", "createdAt"); got != "2026-12-27" {
		t.Fatalf("undated new opening should get the save date, got %q", got)
	}
	if rows[0]["openingDateBasis"] != "save_date_default" || rows[0]["sourceOpeningDateMissing"] != true {
		t.Fatalf("opening fallback should be auditable in the state: %#v", rows[0])
	}
	if got := firstText(rows[1], "date", "createdAt"); got != "2026-08-24" {
		t.Fatalf("existing createdAt must remain the opening date, got %q", got)
	}
	if got := firstText(rows[2], "date", "createdAt"); got != "2026-08-01" {
		t.Fatalf("explicit opening date must not change, got %q", got)
	}
	if got := firstText(rows[3], "date", "createdAt"); got != "" {
		t.Fatalf("zero opening should not get a date, got %q", got)
	}

	entries, err := deriveWorkspaceLedger(state)
	if err != nil {
		t.Fatalf("derive after date fallback failed: %v", err)
	}
	if entry, exists := entries["account-opening:new-bank"]; !exists || entry.Date != "2026-12-27" {
		t.Fatalf("new opening voucher is not derivable with a valid date: %#v", entry)
	}

	normalizeAccountOpeningDates(state, at.AddDate(0, 0, 1))
	if got := firstText(rows[0], "date", "createdAt"); got != "2026-12-27" {
		t.Fatalf("fallback date must persist and not churn on the next day: %q", got)
	}
}
