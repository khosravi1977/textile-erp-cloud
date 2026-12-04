package telegramreport

import (
	"strings"
	"testing"
	"time"
)

func TestLowStockNeedsAlertOnNewDropAndDailyReminder(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	fresh := now.Add(-2 * time.Hour)
	stale := now.Add(-25 * time.Hour)

	items := []lowStockItem{
		{ID: 7, Name: "تارل کمکی ۱۹ سوراخ", Number: "19", Quantity: 1},
	}

	if lowStockNeedsAlert(nil, nil, now) {
		t.Fatalf("an empty inventory must not alert")
	}
	if !lowStockNeedsAlert(items, nil, now) {
		t.Fatalf("a part that just fell below the threshold must alert")
	}
	if lowStockNeedsAlert(items, map[int64]lowStockState{7: {Quantity: 1, AlertedAt: fresh}}, now) {
		t.Fatalf("an unchanged, freshly reported shortage must stay quiet")
	}
	if !lowStockNeedsAlert(items, map[int64]lowStockState{7: {Quantity: 1, AlertedAt: stale}}, now) {
		t.Fatalf("a shortage reported more than a day ago must remind the manager")
	}
	if !lowStockNeedsAlert(items, map[int64]lowStockState{7: {Quantity: 2, AlertedAt: fresh}}, now) {
		t.Fatalf("stock that dropped further must alert again")
	}
	if lowStockNeedsAlert(items, map[int64]lowStockState{7: {Quantity: 0, AlertedAt: fresh}}, now) {
		t.Fatalf("a partially restocked part that is still low must not alert again")
	}
}

func TestFormatLowStockAlertListsPartsToOrder(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 30, 0, 0, time.UTC)
	text := formatLowStockAlert("paregol", []lowStockItem{
		{ID: 1, Name: "تارل کمکی ۱۹ سوراخ", Number: "19", Quantity: 1},
		{ID: 2, Name: "FD", Number: "", Quantity: 0},
	}, now)

	for _, expected := range []string{
		"paregol",
		"2026-12-04 12:30",
		"کمتر از ۲ عدد",
		"تارل کمکی ۱۹ سوراخ",
		"شماره: 19",
		"موجودی: 1",
		"شماره: -",
		"موجودی: 0",
		"تأمین این قطعات",
	} {
		if !strings.Contains(text, expected) {
			t.Fatalf("report does not contain %q:\n%s", expected, text)
		}
	}
	if strings.Count(text, "موجودی:") != 2 {
		t.Fatalf("report must list exactly the low parts:\n%s", text)
	}
}
