package main

import (
	"database/sql"
	"fmt"
	"strings"
)

const offlineQueueReportMaxCount = 1000000

func validOfflineQueueCount(value *int) bool {
	return value == nil || (*value >= 0 && *value <= offlineQueueReportMaxCount)
}

// offlineSalonSaveQueueReport records the PWA's local outbox snapshot. These
// counts are advisory evidence from the device, not a server-side ledger.
func (a *app) offlineSalonSaveQueueReport(sessionID string, pending, sending, rejected *int) error {
	if !validOfflineQueueCount(pending) || !validOfflineQueueCount(sending) || !validOfflineQueueCount(rejected) {
		return fmt.Errorf("invalid queue report")
	}
	if pending == nil && sending == nil && rejected == nil {
		return nil
	}
	var existing struct{ pending, sending, rejected int }
	err := a.queryRow(`SELECT pending,sending,rejected FROM offline_salon_queue_reports WHERE session_id=?`, sessionID).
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
	_, err = a.exec(`INSERT INTO offline_salon_queue_reports(session_id,pending,sending,rejected,reported_at)
		VALUES (?,?,?,?,?) ON CONFLICT(session_id) DO UPDATE SET
		pending=excluded.pending,sending=excluded.sending,rejected=excluded.rejected,reported_at=excluded.reported_at`,
		sessionID, pendingValue, sendingValue, rejectedValue, offlineNow())
	return err
}

func (a *app) offlineSalonQueueBlockedCount(scope string, args []any) (int, error) {
	var count int
	err := a.queryRow(`SELECT COUNT(*) FROM offline_salon_sessions s
		JOIN offline_salon_queue_reports q ON q.session_id=s.session_id
		WHERE `+strings.ReplaceAll(scope, "state", "s.state")+`
		AND (q.pending>0 OR q.sending>0 OR q.rejected>0)`, args...).Scan(&count)
	return count, err
}
