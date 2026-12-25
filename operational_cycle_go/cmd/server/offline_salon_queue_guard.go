package main

import (
	"database/sql"
	"errors"
	"fmt"
)

const offlineQueueReportMaxCount = 1000000

var errOfflineQueueNotResolvable = errors.New("no unresolved queue for device")

func validOfflineQueueCount(value *int) bool {
	return value == nil || (*value >= 0 && *value <= offlineQueueReportMaxCount)
}

// offlineSalonSaveQueueReport records the latest PWA local outbox snapshot per
// device. It intentionally survives normal session close/restart: a closed
// browser page must not erase evidence of an unresolved local queue.
func (a *app) offlineSalonSaveQueueReport(sessionID, deviceID, username string, pending, sending, rejected *int) error {
	if !validOfflineQueueCount(pending) || !validOfflineQueueCount(sending) || !validOfflineQueueCount(rejected) {
		return fmt.Errorf("invalid queue report")
	}
	if pending == nil && sending == nil && rejected == nil {
		return nil
	}
	var existing struct{ pending, sending, rejected int }
	err := a.queryRow(`SELECT pending,sending,rejected FROM offline_salon_device_queue_reports WHERE device_id=?`, deviceID).
		Scan(&existing.pending, &existing.sending, &existing.rejected)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	value := func(source *int, previous int) int {
		if source == nil {
			return previous
		}
		return *source
	}
	pendingValue := value(pending, existing.pending)
	sendingValue := value(sending, existing.sending)
	rejectedValue := value(rejected, existing.rejected)
	_, err = a.exec(`INSERT INTO offline_salon_device_queue_reports(device_id,session_id,username,pending,sending,rejected,reported_at)
		VALUES (?,?,?,?,?,?,?) ON CONFLICT(device_id) DO UPDATE SET
		session_id=excluded.session_id,username=excluded.username,pending=excluded.pending,sending=excluded.sending,
		rejected=excluded.rejected,reported_at=excluded.reported_at`,
		deviceID, sessionID, username, pendingValue, sendingValue, rejectedValue, offlineNow())
	return err
}

func offlineSalonQueueUnresolved(pending, sending, rejected int) bool {
	return pending > 0 || sending > 0 || rejected > 0
}

func (a *app) offlineSalonQueueBlockedCount(username string, allUsers bool) (int, error) {
	var count int
	query := `SELECT COUNT(*) FROM offline_salon_device_queue_reports
		WHERE (pending>0 OR sending>0 OR rejected>0)`
	args := []any{}
	if !allUsers {
		query += ` AND username=?`
		args = append(args, username)
	}
	err := a.queryRow(query, args...).Scan(&count)
	return count, err
}

func (a *app) offlineSalonBlockedQueueDevices(username string, allUsers bool) ([]record, error) {
	query := `SELECT device_id,username,pending,sending,rejected FROM offline_salon_device_queue_reports
		WHERE (pending>0 OR sending>0 OR rejected>0)`
	args := []any{}
	if !allUsers {
		query += ` AND username=?`
		args = append(args, username)
	}
	query += ` ORDER BY device_id`
	rows, err := a.query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []record{}
	for rows.Next() {
		var device, user string
		var pending, sending, rejected int
		if err := rows.Scan(&device, &user, &pending, &sending, &rejected); err != nil {
			return nil, err
		}
		result = append(result, record{
			"device_id": device, "username": user,
			"queue_pending": pending, "queue_sending": sending, "queue_rejected": rejected,
		})
	}
	return result, rows.Err()
}

// offlineSalonResolveDeviceQueue records a manager's explicit review of a
// lost/stale device's reported queue in an append-only exception ledger, then
// clears only the live blocking warning. It never deletes the device's local
// queue and never edits production salon rows.
func (a *app) offlineSalonResolveDeviceQueue(deviceID, resolvedBy, note string) (pending, sending, rejected int, err error) {
	tx, err := a.db.Begin()
	if err != nil {
		return 0, 0, 0, err
	}
	defer tx.Rollback()
	var sessionID, username string
	err = txQueryRow(a.dialect, tx, `SELECT session_id,username,pending,sending,rejected
		FROM offline_salon_device_queue_reports WHERE device_id=?`, deviceID).
		Scan(&sessionID, &username, &pending, &sending, &rejected)
	if errors.Is(err, sql.ErrNoRows) || err == nil && !offlineSalonQueueUnresolved(pending, sending, rejected) {
		return 0, 0, 0, errOfflineQueueNotResolvable
	}
	if err != nil {
		return 0, 0, 0, err
	}
	now := offlineNow()
	if _, err := txExec(a.dialect, tx, `INSERT INTO offline_salon_queue_exceptions
		(device_id,session_id,username,pending,sending,rejected,resolved_by,resolved_at,note)
		VALUES (?,?,?,?,?,?,?,?,?)`,
		deviceID, sessionID, username, pending, sending, rejected, resolvedBy, now, note); err != nil {
		return 0, 0, 0, err
	}
	if _, err := txExec(a.dialect, tx, `UPDATE offline_salon_device_queue_reports
		SET pending=0,sending=0,rejected=0,reported_at=? WHERE device_id=?`, now, deviceID); err != nil {
		return 0, 0, 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, 0, err
	}
	return pending, sending, rejected, nil
}
