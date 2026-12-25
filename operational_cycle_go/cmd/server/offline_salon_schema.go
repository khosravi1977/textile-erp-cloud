package main

import (
	"crypto/rand"
	"database/sql"
	"fmt"
	"time"
)

// offlineContractVersion identifies the JSON envelope contract shared with the
// standalone offline salon PWA.
const offlineContractVersion = 1

const offlineEntityProductionRoll = "production_roll"

// offlineNextSalonCodeSQL returns the next unreserved roll code. Reserved
// lease ranges are permanent watermark evidence: even exhausted or revoked
// blocks are never handed out again.
const offlineNextSalonCodeSQL = `SELECT MAX(code_value)+1 FROM (
	SELECT COALESCE(MAX(id_salon),0) AS code_value FROM salon
	UNION ALL
	SELECT COALESCE(MAX(end_code),0) AS code_value FROM offline_code_leases
	UNION ALL
	SELECT COALESCE(MAX(code),0) AS code_value FROM salon_code_history
) offline_code_watermark`

func (a *app) migrateOfflineSalon() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS offline_salon_sessions (
			session_id TEXT PRIMARY KEY, device_id TEXT NOT NULL, username TEXT NOT NULL,
			last_seen_at TEXT NOT NULL, state TEXT NOT NULL, stopped_by TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_salon_session_presence ON offline_salon_sessions(state, last_seen_at)`,
		`CREATE TABLE IF NOT EXISTS offline_salon_device_queue_reports (
			device_id TEXT PRIMARY KEY,
			session_id TEXT NOT NULL,
			username TEXT NOT NULL,
			pending INTEGER NOT NULL DEFAULT 0,
			sending INTEGER NOT NULL DEFAULT 0,
			rejected INTEGER NOT NULL DEFAULT 0,
			reported_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS offline_salon_queue_exceptions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			device_id TEXT NOT NULL,
			session_id TEXT NOT NULL,
			username TEXT NOT NULL,
			pending INTEGER NOT NULL,
			sending INTEGER NOT NULL,
			rejected INTEGER NOT NULL,
			resolved_by TEXT NOT NULL,
			resolved_at TEXT NOT NULL,
			note TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_salon_queue_exceptions_device ON offline_salon_queue_exceptions(device_id, resolved_at)`,
		`CREATE TABLE IF NOT EXISTS salon_code_history (code INTEGER PRIMARY KEY, first_seen_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS salon_code_gap_approvals (start_code INTEGER NOT NULL, end_code INTEGER NOT NULL, approved_by TEXT NOT NULL, approved_at TEXT NOT NULL, PRIMARY KEY(start_code,end_code))`,
		`CREATE TABLE IF NOT EXISTS offline_devices (
			device_id TEXT PRIMARY KEY,
			username TEXT NOT NULL,
			label TEXT,
			app_version TEXT,
			first_seen_at TEXT NOT NULL,
			last_seen_at TEXT NOT NULL,
			last_sync_at TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS offline_code_leases (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			lease_id TEXT NOT NULL UNIQUE,
			device_id TEXT NOT NULL,
			username TEXT NOT NULL,
			entity_type TEXT NOT NULL DEFAULT 'production_roll',
			start_code INTEGER NOT NULL,
			end_code INTEGER NOT NULL,
			next_code INTEGER NOT NULL,
			status TEXT NOT NULL DEFAULT 'active',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_offline_code_leases_device ON offline_code_leases(device_id, entity_type, status)`,
		`CREATE INDEX IF NOT EXISTS idx_offline_code_leases_range ON offline_code_leases(start_code, end_code)`,
		`CREATE TABLE IF NOT EXISTS offline_sync_receipts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			client_uuid TEXT NOT NULL UNIQUE,
			entity_type TEXT NOT NULL,
			device_id TEXT NOT NULL,
			username TEXT NOT NULL,
			status TEXT NOT NULL,
			server_id INTEGER,
			error_code TEXT,
			error_message TEXT,
			payload_hash TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_offline_sync_receipts_device ON offline_sync_receipts(device_id, status)`,
		`CREATE INDEX IF NOT EXISTS idx_offline_sync_receipts_entity ON offline_sync_receipts(entity_type, server_id)`,
		`CREATE TABLE IF NOT EXISTS offline_weft_reservations (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			device_id TEXT NOT NULL,
			machine TEXT NOT NULL,
			chelle_id INTEGER NOT NULL,
			shom_chelle TEXT NOT NULL,
			hambaft TEXT NOT NULL,
			locked_kg REAL NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_offline_weft_reservations_key
			ON offline_weft_reservations(device_id, machine, chelle_id, shom_chelle, hambaft)`,
		`CREATE INDEX IF NOT EXISTS idx_offline_weft_reservations_scope
			ON offline_weft_reservations(machine, chelle_id, hambaft)`,
	}
	for _, stmt := range stmts {
		if _, err := a.exec(ddl(a.dialect, stmt)); err != nil {
			return err
		}
	}
	return a.seedSalonCodeHistory()
}

// lockOfflineCodesTx serialises roll code allocation with salon production
// writes on PostgreSQL (same advisory lock as POST /api/salon).
func (a *app) lockOfflineCodesTx(tx *sql.Tx) error {
	return a.lockSalonMaterials(tx)
}

func (a *app) nextSalonCode() (int64, error) {
	return a.onlineNextSalonCode(nil)
}

func nextSalonCodeTx(a *app, tx *sql.Tx) (int64, error) {
	start, err := a.onlineNextSalonCode(tx)
	if err == nil {
		_, err = txExec(a.dialect, tx, `INSERT INTO salon_code_history(code,first_seen_at) VALUES (?,?) ON CONFLICT(code) DO NOTHING`, start, offlineNow())
	}
	return start, err
}

func offlineNow() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func newOfflineUUID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	buf[6] = (buf[6] & 0x0f) | 0x40
	buf[8] = (buf[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", buf[0:4], buf[4:6], buf[6:8], buf[8:10], buf[10:16]), nil
}
