package handler

import "testing"

func reconciliationOpening(key, date string, amount float64) ledgerEntry {
	return ledgerEntry{
		Key: key, Date: date, Description: "مانده افتتاحیه",
		Lines: []ledgerLine{
			{AccountCode: "112ABC", AccountName: "بانک", AccountType: "Asset", Debit: amount},
			{AccountCode: "3100", AccountName: "سرمایه", AccountType: "Equity", Credit: amount},
		},
	}
}

func reconciliationNetAfterPlan(start map[string]float64, ops []ledgerSyncOp) map[string]float64 {
	after := map[string]float64{}
	for account, amount := range start {
		after[account] = amount
	}
	for _, op := range ops {
		for _, entry := range []*ledgerEntry{op.reversal, op.posted} {
			if entry == nil {
				continue
			}
			for account, amount := range ledgerEntryNet(*entry) {
				after[account] += amount
			}
		}
	}
	return after
}

func reconciliationNetEqual(left, right map[string]float64) bool {
	if len(left) != len(right) {
		return false
	}
	for key, amount := range left {
		if other, exists := right[key]; !exists || !amountsEqual(amount, other) {
			return false
		}
	}
	return true
}

func TestReconcileUnpostedBrokenDateEntryIsNotPhantomReversed(t *testing.T) {
	const key = "account-opening:bank-1"
	oldEntries := map[string]ledgerEntry{key: reconciliationOpening(key, "1405/05/00", 100)}
	newEntries := map[string]ledgerEntry{key: reconciliationOpening(key, "2026-08-03", 100)}
	postedEntries := map[string]ledgerEntry{}

	if changed := reconcileOldEntriesWithPostedLedger(oldEntries, newEntries, postedEntries); changed != 1 {
		t.Fatalf("expected one reconciled old key, got %d", changed)
	}
	if _, exists := oldEntries[key]; exists {
		t.Fatal("never-posted broken-date entry must not remain an old voucher baseline")
	}
	ops := planWorkspaceLedgerSync(oldEntries, newEntries)
	if len(ops) != 1 || ops[0].reversal != nil || ops[0].posted == nil {
		t.Fatalf("fixing a never-posted broken-date entry must only post the valid entry; got %#v", ops)
	}
}

func TestReconcileUsesActualPostedNetAndRepairsMismatch(t *testing.T) {
	const key = "account-opening:bank-1"
	oldDerived := reconciliationOpening(key, "1405/05/00", 486)
	newDesired := reconciliationOpening(key, "2026-08-03", 436)
	actualWrong := reconciliationOpening(key, "2026-12-27", 486)
	actualWrong = reverseLedgerEntry(actualWrong)
	actualWrong.Date = "2026-12-27"
	oldEntries := map[string]ledgerEntry{key: oldDerived}
	newEntries := map[string]ledgerEntry{key: newDesired}
	postedEntries := map[string]ledgerEntry{key: actualWrong}

	reconcileOldEntriesWithPostedLedger(oldEntries, newEntries, postedEntries)
	startingNet := ledgerEntryNet(actualWrong)
	ops := planWorkspaceLedgerSync(oldEntries, newEntries)
	if len(ops) != 1 || ops[0].reversal == nil || ops[0].posted == nil {
		t.Fatalf("mismatched actual ledger needs an actual-net reversal plus the valid entry, got %#v", ops)
	}
	after := reconciliationNetAfterPlan(startingNet, ops)
	if !reconciliationNetEqual(after, ledgerEntryNet(newDesired)) {
		t.Fatalf("repair does not converge to desired net: after=%v desired=%v", after, ledgerEntryNet(newDesired))
	}
}

func TestReconcileRemovesLedgerGhostWhenStateHasNoEntry(t *testing.T) {
	const key = "account-opening:bank-1"
	ghost := reconciliationOpening(key, "2026-12-27", 486)
	oldEntries := map[string]ledgerEntry{}
	newEntries := map[string]ledgerEntry{}
	postedEntries := map[string]ledgerEntry{key: ghost}

	if changed := reconcileOldEntriesWithPostedLedger(oldEntries, newEntries, postedEntries); changed != 1 {
		t.Fatalf("expected one ghost ledger key to be reconciled, got %d", changed)
	}
	startingNet := ledgerEntryNet(ghost)
	ops := planWorkspaceLedgerSync(oldEntries, newEntries)
	if len(ops) != 1 || ops[0].reversal == nil || ops[0].posted != nil {
		t.Fatalf("an orphan ledger net must be reversed with no replacement posting, got %#v", ops)
	}
	after := reconciliationNetAfterPlan(startingNet, ops)
	for key, amount := range after {
		if !amountsEqual(amount, 0) {
			t.Fatalf("ghost accounts should net to zero after reconciliation, %s=%v", key, amount)
		}
	}
}

func TestReconcileAvoidsChurnWhenPostedNetAlreadyMatchesDesired(t *testing.T) {
	const key = "account-opening:bank-1"
	oldDerived := reconciliationOpening(key, "1405/05/00", 486)
	newDesired := reconciliationOpening(key, "2026-08-03", 436)
	postedDesired := reconciliationOpening(key, "2026-08-03", 436)
	oldEntries := map[string]ledgerEntry{key: oldDerived}
	newEntries := map[string]ledgerEntry{key: newDesired}
	postedEntries := map[string]ledgerEntry{key: postedDesired}

	reconcileOldEntriesWithPostedLedger(oldEntries, newEntries, postedEntries)
	if ops := planWorkspaceLedgerSync(oldEntries, newEntries); len(ops) != 0 {
		t.Fatalf("when the ledger already equals the desired net, no reversal/repost is needed: %#v", ops)
	}
}

func TestReconcileKeepsPreviouslyPostedBrokenDateEntryForReversal(t *testing.T) {
	const key = "account-opening:bank-1"
	oldBroken := reconciliationOpening(key, "1405/05/00", 100)
	newValid := reconciliationOpening(key, "2026-08-03", 100)
	oldEntries := map[string]ledgerEntry{key: oldBroken}
	newEntries := map[string]ledgerEntry{key: newValid}
	postedEntries := map[string]ledgerEntry{key: oldBroken}

	reconcileOldEntriesWithPostedLedger(oldEntries, newEntries, postedEntries)
	ops := planWorkspaceLedgerSync(oldEntries, newEntries)
	if len(ops) != 1 || ops[0].reversal == nil || ops[0].posted == nil {
		t.Fatalf("a legacy posted broken-date entry still needs its real reversal before reposting, got %#v", ops)
	}
}
