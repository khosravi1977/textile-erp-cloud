package main

import (
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"
)

const offlineCodeGapsCTE = `WITH occupied AS (
	SELECT id_salon AS start_code, id_salon AS end_code FROM salon WHERE id_salon>0
	UNION ALL SELECT start_code, end_code FROM offline_code_leases WHERE start_code>0 AND end_code>=start_code
	UNION ALL SELECT code, code FROM salon_code_history WHERE code>0
), running AS (
	SELECT start_code, end_code, MAX(end_code) OVER (ORDER BY start_code,end_code ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS occupied_until
	FROM occupied
), gaps AS (
	SELECT occupied_until+1 AS free_start, LEAD(start_code) OVER (ORDER BY start_code,end_code)-1 AS free_end FROM running
)`

const offlineFreeCodeGapSQL = offlineCodeGapsCTE + `, approved_gaps AS (
	SELECT CASE WHEN g.free_start>a.start_code THEN g.free_start ELSE a.start_code END AS free_start,
		CASE WHEN g.free_end<a.end_code THEN g.free_end ELSE a.end_code END AS free_end
	FROM gaps g JOIN salon_code_gap_approvals a ON a.start_code<=g.free_end AND a.end_code>=g.free_start
	WHERE g.free_end>=g.free_start
)
SELECT free_start,free_end FROM approved_gaps WHERE free_end>=free_start ORDER BY free_start LIMIT 1`

const offlineReviewCodeGapSQL = offlineCodeGapsCTE + `
SELECT free_start,free_end FROM gaps WHERE free_end>=free_start
AND NOT EXISTS (SELECT 1 FROM salon_code_gap_approvals a WHERE a.start_code<=free_start AND a.end_code>=free_end)
ORDER BY free_start LIMIT 1`

const firstEmptySalonCodeSQL = `WITH occupied AS (
	SELECT id_salon AS start_code, id_salon AS end_code FROM salon WHERE id_salon>0
), running AS (
	SELECT start_code, end_code, MAX(end_code) OVER (ORDER BY start_code,end_code ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS occupied_until
	FROM occupied
), gaps AS (
	SELECT occupied_until+1 AS free_start, LEAD(start_code) OVER (ORDER BY start_code,end_code)-1 AS free_end FROM running
)
SELECT free_start FROM gaps WHERE free_end>=free_start ORDER BY free_start LIMIT 1`

func (a *app) hasOpenOfflineSalonSession(tx *sql.Tx) (bool, error) {
	var count int
	cutoff := time.Now().UTC().Add(-offlinePresenceWindow).Format(time.RFC3339)
	err := a.materialRow(tx, `SELECT COUNT(*) FROM offline_salon_sessions WHERE state IN ('open','paused') AND last_seen_at>=?`, cutoff).Scan(&count)
	return count > 0, err
}

func (a *app) firstEmptySalonCode(tx *sql.Tx) (int64, error) {
	var code int64
	err := a.materialRow(tx, firstEmptySalonCodeSQL).Scan(&code)
	if errors.Is(err, sql.ErrNoRows) {
		err = a.materialRow(tx, `SELECT COALESCE(MAX(id_salon),0)+1 FROM salon`).Scan(&code)
	}
	return code, err
}

func (a *app) onlineNextSalonCode(tx *sql.Tx) (int64, error) {
	hasSession, err := a.hasOpenOfflineSalonSession(tx)
	if err != nil {
		return 0, err
	}
	if !hasSession {
		return a.firstEmptySalonCode(tx)
	}
	start, _, err := a.offlineFreeCodeRange(tx, 1)
	return start, err
}

func (a *app) offlineFreeCodeRange(tx *sql.Tx, count int) (int64, int64, error) {
	if count < 1 || count > offlineLeaseMaxCount {
		return 0, 0, errors.New("تعداد کد درخواستی معتبر نیست")
	}
	var start, end int64
	err := a.materialRow(tx, offlineFreeCodeGapSQL).Scan(&start, &end)
	if errors.Is(err, sql.ErrNoRows) {
		err = a.materialRow(tx, offlineNextSalonCodeSQL).Scan(&start)
		end = start + int64(count) - 1
	}
	if err != nil {
		return 0, 0, err
	}
	if end-start+1 > int64(count) {
		end = start + int64(count) - 1
	}
	return start, end, nil
}

func (a *app) seedSalonCodeHistory() error {
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := a.lockOfflineCodesTx(tx); err != nil {
		return err
	}
	if _, err := txExec(a.dialect, tx, `INSERT INTO salon_code_history(code,first_seen_at)
		SELECT id_salon,? FROM salon WHERE id_salon>0 ON CONFLICT(code) DO NOTHING`, offlineNow()); err != nil {
		return err
	}
	if _, err := txExec(a.dialect, tx, `INSERT INTO salon_code_history(code,first_seen_at)
		SELECT server_id,? FROM offline_sync_receipts WHERE entity_type='production_roll' AND status='synced' AND server_id>0
		ON CONFLICT(code) DO NOTHING`, offlineNow()); err != nil {
		return err
	}
	rows, err := tx.Query(`SELECT raw_code FROM (
		SELECT taghe_cod_f_khor AS raw_code FROM f_khor
		UNION SELECT taghe_code FROM loading_reservations
		UNION SELECT taghe_code FROM loading_session_items
	) referenced_codes WHERE NOT EXISTS (SELECT 1 FROM salon_code_history WHERE CAST(code AS TEXT)=TRIM(raw_code))`)
	if err != nil {
		return err
	}
	codes := []int64{}
	for rows.Next() {
		var raw sql.NullString
		if err := rows.Scan(&raw); err != nil {
			_ = rows.Close()
			return err
		}
		code, err := strconv.ParseInt(strings.TrimSpace(machineDigits(raw.String)), 10, 64)
		if err == nil && code > 0 {
			codes = append(codes, code)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, code := range codes {
		if _, err := txExec(a.dialect, tx, `INSERT INTO salon_code_history(code,first_seen_at) VALUES (?,?) ON CONFLICT(code) DO NOTHING`, code, offlineNow()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (a *app) deleteSalonRollTx(tx *sql.Tx, code int) error {
	if _, err := txExec(a.dialect, tx, `INSERT INTO salon_code_history(code,first_seen_at)
		SELECT id_salon,? FROM salon WHERE id_salon=? ON CONFLICT(code) DO NOTHING`, offlineNow(), code); err != nil {
		return err
	}
	_, err := txExec(a.dialect, tx, `DELETE FROM salon WHERE id_salon=?`, code)
	return err
}

func (a *app) offlineRemainingLeaseTx(tx *sql.Tx, deviceID, username, entityType, existingID string, clientNext int64) (offlineLeaseRow, bool, error) {
	if existingID != "" {
		lease, err := a.offlineSalonLeaseByID(tx, existingID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return offlineLeaseRow{}, false, err
		}
		if err == nil && lease.DeviceID == deviceID && lease.Username == username && lease.EntityType == entityType && lease.Status == "active" {
			if clientNext > lease.NextCode && clientNext >= lease.StartCode && clientNext <= lease.EndCode+1 {
				lease.NextCode = clientNext
				lease.UpdatedAt = offlineNow()
				if clientNext > lease.EndCode {
					lease.Status = "exhausted"
				}
				if _, err := txExec(a.dialect, tx, `UPDATE offline_code_leases SET next_code=?, status=?, updated_at=? WHERE lease_id=?`,
					lease.NextCode, lease.Status, lease.UpdatedAt, lease.LeaseID); err != nil {
					return offlineLeaseRow{}, false, err
				}
			}
		}
	}
	var leaseID string
	err := txQueryRow(a.dialect, tx, `SELECT lease_id FROM offline_code_leases
		WHERE device_id=? AND username=? AND entity_type=? AND status='active' AND next_code<=end_code
		ORDER BY next_code, id LIMIT 1`, deviceID, username, entityType).Scan(&leaseID)
	if errors.Is(err, sql.ErrNoRows) {
		return offlineLeaseRow{}, false, nil
	}
	if err != nil {
		return offlineLeaseRow{}, false, err
	}
	lease, err := a.offlineSalonLeaseByID(tx, leaseID)
	return lease, err == nil, err
}
