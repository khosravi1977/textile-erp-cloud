package handler

import (
	"time"

	"github.com/erpsystem/textile-erp/internal/application/financecore"
)

// normalizeAccountOpeningDates gives nonzero opening balances a valid date
// before validation and ledger sync. The account forms historically had no
// date field, so a newly added bank/cash account arrived without either date
// or createdAt and its opening voucher was silently skipped. Persist a
// deterministic fallback in the state so future saves and supervisor checks
// derive the same voucher.
func normalizeAccountOpeningDates(state map[string]any, processedAt time.Time) {
	fallback := processedAt.UTC().Format("2006-01-02")
	for _, row := range rowsFrom(state, "accounts") {
		if number(row["opening"]) == 0 {
			continue
		}
		if _, err := financecore.AccountingDate(firstText(row, "date", "createdAt")); err == nil {
			continue
		}
		row["date"] = fallback
		row["openingDateBasis"] = "save_date_default"
		row["sourceOpeningDateMissing"] = true
	}
}
