package main

import (
	"database/sql"
	"strings"
)

// loadingInvoiceStatusForMutationTx returns an active or completed physical
// loading session for an invoice while locking the session row on PostgreSQL.
// The caller may exclude the active session it is currently finalizing.
func (a *app) loadingInvoiceStatusForMutationTx(tx *sql.Tx, invoiceNo, excludedSessionID string) (string, error) {
	if strings.TrimSpace(invoiceNo) == "" {
		return "", nil
	}
	query := `SELECT status
		FROM loading_sessions
		WHERE invoice_no=?
		  AND status IN ('active','completed')
		  AND (?='' OR id<>?)
		ORDER BY CASE status WHEN 'completed' THEN 0 ELSE 1 END, created_at DESC
		LIMIT 1`
	if a.dialect == "postgres" {
		query += " FOR UPDATE"
	}
	var status string
	err := txQueryRow(a.dialect, tx, query, strings.TrimSpace(invoiceNo), excludedSessionID, excludedSessionID).Scan(&status)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return status, err
}
