package main

import (
	"database/sql"
	"strings"
)

const loadingSessionForUpdateSelect = `SELECT id,token_hash,invoice_no,COALESCE(sanad_no,''),customer,kala,status,created_by,COALESCE(created_by_username,''),created_at,expires_at FROM loading_sessions`

func (a *app) loadingSessionByIDForUpdate(tx *sql.Tx, id string) (loadingSession, error) {
	return a.loadingSessionForUpdate(tx, "id", strings.TrimSpace(id))
}

func (a *app) loadingSessionByTokenForUpdate(tx *sql.Tx, token string) (loadingSession, error) {
	return a.loadingSessionForUpdate(tx, "token_hash", loadingTokenHash(token))
}

func (a *app) loadingSessionForUpdate(tx *sql.Tx, key, value string) (loadingSession, error) {
	if tx == nil || (key != "id" && key != "token_hash") || strings.TrimSpace(value) == "" {
		return loadingSession{}, sql.ErrNoRows
	}
	query := loadingSessionForUpdateSelect + " WHERE " + key + "=?"
	if a.dialect == "postgres" {
		query += " FOR UPDATE"
	}
	var session loadingSession
	err := txQueryRow(a.dialect, tx, query, value).Scan(
		&session.ID, &session.TokenHash, &session.InvoiceNo, &session.SanadNo,
		&session.Customer, &session.Kala, &session.Status, &session.CreatedBy,
		&session.CreatedByUsername, &session.CreatedAt, &session.ExpiresAt,
	)
	return session, err
}
