package handler

import (
	"fmt"
	"strings"
)

// validateAccountingUniqueness blocks a change only when it introduces a new
// duplicate identity. Duplicates that already exist in the stored workspace
// must not freeze the whole document — the accountant still needs working
// saves while the legacy rows are being cleaned up. This mirrors how the
// supervisor findings guard compares old and new evidence.
func validateAccountingUniqueness(oldState, newState map[string]any) error {
	for _, key := range []string{"invoices", "incomingInvoices", "yarnOutInvoices"} {
		counts := func(state map[string]any) map[string]int {
			result := map[string]int{}
			for index, row := range rowsFrom(state, key) {
				result[accountingRowIdentity(key, row, index)]++
			}
			return result
		}
		oldCounts, newCounts := counts(oldState), counts(newState)
		for identity, count := range newCounts {
			if count > 1 && count > oldCounts[identity] {
				return fmt.Errorf("شناسه تکراری در %s: %s", key, identity)
			}
		}
	}
	for _, key := range []string{"receivableDocs", "payableDocs"} {
		counts := func(state map[string]any) map[string]int {
			result := map[string]int{}
			for _, row := range rowsFrom(state, key) {
				if checkNo := strings.TrimSpace(stringValue(row["checkNo"])); checkNo != "" {
					result[checkNo]++
				}
			}
			return result
		}
		oldCounts, newCounts := counts(oldState), counts(newState)
		for checkNo, count := range newCounts {
			if count > 1 && count > oldCounts[checkNo] {
				return fmt.Errorf("شماره چک %s در یک دفتر تکراری است", checkNo)
			}
		}
	}
	return nil
}
