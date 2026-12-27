package handler

import (
	"context"
	"database/sql"
	"fmt"
	"log"
)

func workspaceLedgerSyncEntries(ctx context.Context, tx *sql.Tx, companyID int64, oldState, newState map[string]any) (map[string]ledgerEntry, map[string]ledgerEntry, error) {
	var existingEntries int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM journal_vouchers WHERE company_id=$1 AND external_key LIKE 'WS:%'`, companyID).Scan(&existingEntries); err != nil {
		return nil, nil, err
	}
	oldEntries := map[string]ledgerEntry{}
	var err error
	if existingEntries > 0 {
		oldEntries, err = deriveWorkspaceLedger(oldState)
		if err != nil {
			return nil, nil, fmt.Errorf("derive previous ledger: %w", err)
		}
	}
	newEntries, err := deriveWorkspaceLedger(newState)
	if err != nil {
		return nil, nil, fmt.Errorf("derive ledger: %w", err)
	}
	if existingEntries > 0 {
		postedEntries, err := workspacePostedLedgerEntries(ctx, tx, companyID)
		if err != nil {
			return nil, nil, fmt.Errorf("read posted workspace ledger: %w", err)
		}
		if changed := reconcileOldEntriesWithPostedLedger(oldEntries, newEntries, postedEntries); changed > 0 {
			log.Printf("workspace ledger reconciled with posted entries company=%d keys=%d", companyID, changed)
		}
	}
	return oldEntries, newEntries, nil
}

// workspacePostedLedgerEntries returns the net effect of every posted
// workspace voucher, grouped by its source-reference key. Reversed vouchers
// cancel out, so the result represents what is actually in the ledger now,
// not what the previous workspace state claimed should have been posted.
func workspacePostedLedgerEntries(ctx context.Context, tx *sql.Tx, companyID int64) (map[string]ledgerEntry, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT v.source_reference, a.code, a.name, a.type, COALESCE(p.name, ''),
		       COALESCE(SUM(l.debit - l.credit), 0), COALESCE(MAX(v.voucher_date)::text, '')
		FROM journal_vouchers v
		JOIN journal_voucher_lines l ON l.journal_voucher_id = v.id AND l.company_id = v.company_id
		JOIN accounts a ON a.id = l.account_id AND a.company_id = l.company_id
		LEFT JOIN parties p ON p.id = l.party_id AND p.company_id = l.company_id
		WHERE v.company_id = $1 AND v.status = 'Posted' AND v.external_key LIKE 'WS:%'
		  AND v.source_reference IS NOT NULL AND v.source_reference <> ''
		GROUP BY v.source_reference, a.code, a.name, a.type, COALESCE(p.name, '')
		ORDER BY v.source_reference, a.code, COALESCE(p.name, '')
	`, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := map[string]ledgerEntry{}
	for rows.Next() {
		var key, accountCode, accountName, accountType, party, date string
		var net float64
		if err := rows.Scan(&key, &accountCode, &accountName, &accountType, &party, &net, &date); err != nil {
			return nil, err
		}
		net = moneyRound(net)
		if amountsEqual(net, 0) {
			continue
		}
		entry, found := entries[key]
		if !found {
			entry = ledgerEntry{
				Key:         key,
				Description: "بازخوانی مانده واقعی دفتر",
				SourceType:  "WorkspaceLedgerReconciliation",
			}
		}
		line := ledgerLine{
			AccountCode: accountCode,
			AccountName: accountName,
			AccountType: accountType,
			Party:       party,
			Description: "بازخوانی مانده واقعی دفتر",
		}
		if net > 0 {
			line.Debit = net
		} else {
			line.Credit = -net
		}
		entry.Lines = append(entry.Lines, line)
		if date > entry.Date {
			entry.Date = date
		}
		entries[key] = entry
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for key, entry := range entries {
		debit, credit := 0.0, 0.0
		for _, line := range entry.Lines {
			debit += line.Debit
			credit += line.Credit
		}
		if len(entry.Lines) < 2 || !amountsEqual(debit, credit) {
			return nil, fmt.Errorf("دفتر ثبت‌شده برای سند %s تراز نیست؛ اصلاح خودکار ممکن نیست", key)
		}
	}
	return entries, nil
}

func ledgerEntryNet(entry ledgerEntry) map[string]float64 {
	net := map[string]float64{}
	for _, line := range entry.Lines {
		net[line.AccountCode+"|"+line.Party] += line.Debit - line.Credit
	}
	for key, amount := range net {
		amount = moneyRound(amount)
		if amountsEqual(amount, 0) {
			delete(net, key)
		} else {
			net[key] = amount
		}
	}
	return net
}

func ledgerEntriesHaveSameNet(left, right ledgerEntry) bool {
	leftNet, rightNet := ledgerEntryNet(left), ledgerEntryNet(right)
	if len(leftNet) != len(rightNet) {
		return false
	}
	for key, amount := range leftNet {
		if other, exists := rightNet[key]; !exists || !amountsEqual(amount, other) {
			return false
		}
	}
	return true
}

// reconcileOldEntriesWithPostedLedger replaces the "what the old state said"
// baseline with the ledger's real current net whenever they differ. Without
// this, a broken-date entry that was never posted (or a previously posted
// entry that was already reversed) is treated as an active voucher and gets a
// second, phantom reversal the next time it is corrected. The function mutates
// oldEntries in place and returns how many keys changed.
func reconcileOldEntriesWithPostedLedger(oldEntries, newEntries, postedEntries map[string]ledgerEntry) int {
	changed := 0
	for key, oldEntry := range oldEntries {
		posted, exists := postedEntries[key]
		if !exists {
			delete(oldEntries, key)
			changed++
			continue
		}
		if ledgerEntriesHaveSameNet(oldEntry, posted) {
			continue
		}
		if newEntry, exists := newEntries[key]; exists && ledgerEntriesHaveSameNet(newEntry, posted) {
			// The ledger already has the desired net; keep the hash equal so
			// the normal diff does not churn a reversal and repost.
			oldEntries[key] = newEntry
			changed++
			continue
		}
		oldEntries[key] = posted
		changed++
	}
	for key, posted := range postedEntries {
		if _, exists := oldEntries[key]; exists {
			continue
		}
		if newEntry, exists := newEntries[key]; exists && ledgerEntriesHaveSameNet(newEntry, posted) {
			oldEntries[key] = newEntry
			changed++
			continue
		}
		oldEntries[key] = posted
		changed++
	}
	return changed
}
