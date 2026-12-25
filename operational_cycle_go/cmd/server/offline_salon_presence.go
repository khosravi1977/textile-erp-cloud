package main

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const offlinePresenceWindow = 100 * time.Second

func (a *app) offlineSalonPresence(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		fail(w, http.StatusMethodNotAllowed, "روش درخواست معتبر نیست")
		return
	}
	session, ok := a.currentSession(r)
	if !ok || session.Username == "" {
		fail(w, http.StatusUnauthorized, "نشست کاربر معتبر نیست")
		return
	}
	var input struct {
		DeviceID      string `json:"device_id"`
		SessionID     string `json:"session_id"`
		Username      string `json:"username"`
		Action        string `json:"action"`
		QueuePending  *int   `json:"queue_pending"`
		QueueSending  *int   `json:"queue_sending"`
		QueueRejected *int   `json:"queue_rejected"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.Username != session.Username {
		fail(w, http.StatusForbidden, "کاربر فعال تغییر کرده است")
		return
	}
	if !offlineValidDeviceID(input.DeviceID) || !offlineValidDeviceID(input.SessionID) || (input.Action != "heartbeat" && input.Action != "close") {
		fail(w, http.StatusBadRequest, "مشخصات نشست معتبر نیست")
		return
	}
	if !validOfflineQueueCount(input.QueuePending) || !validOfflineQueueCount(input.QueueSending) || !validOfflineQueueCount(input.QueueRejected) {
		fail(w, http.StatusBadRequest, "گزارش صف محلی معتبر نیست")
		return
	}
	state := "open"
	if input.Action == "close" {
		state = "closed"
	}
	var current string
	err := a.queryRow(`INSERT INTO offline_salon_sessions(session_id,device_id,username,last_seen_at,state)
		VALUES(?,?,?,?,?) ON CONFLICT(session_id) DO UPDATE SET
		last_seen_at=CASE WHEN offline_salon_sessions.state='open' THEN excluded.last_seen_at ELSE offline_salon_sessions.last_seen_at END,
		state=CASE WHEN offline_salon_sessions.state='open' THEN excluded.state ELSE 'closed' END
		WHERE offline_salon_sessions.username=excluded.username AND offline_salon_sessions.device_id=excluded.device_id
		RETURNING state`, input.SessionID, input.DeviceID, session.Username, offlineNow(), state).Scan(&current)
	if err == sql.ErrNoRows {
		fail(w, http.StatusForbidden, "این نشست به دستگاه یا کاربر دیگری تعلق دارد")
		return
	}
	if err != nil {
		fail(w, http.StatusInternalServerError, "ثبت وضعیت برنامه انجام نشد")
		return
	}
	if err := a.offlineSalonSaveQueueReport(input.SessionID, input.DeviceID, session.Username, input.QueuePending, input.QueueSending, input.QueueRejected); err != nil {
		fail(w, http.StatusInternalServerError, "ثبت وضعیت صف برنامه انجام نشد")
		return
	}
	writeJSON(w, record{"success": true, "pause": current != "open"})
}

func (a *app) offlineSalonSessions(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	session, ok := a.currentSession(r)
	if !ok || session.Username == "" {
		fail(w, http.StatusUnauthorized, "نشست کاربر معتبر نیست")
		return
	}
	manager := session.Role == "admin" || session.Role == "manager"
	scope := "state='open'"
	args := []any{}
	if !manager {
		scope += " AND username=?"
		args = append(args, session.Username)
	}
	switch r.Method {
	case http.MethodPost:
		var input struct {
			Action    string `json:"action"`
			SessionID string `json:"session_id"`
			DeviceID  string `json:"device_id"`
			Note      string `json:"note"`
		}
		if !decode(w, r, &input) {
			return
		}
		if input.Action == "resolve_queue" {
			if !manager {
				fail(w, http.StatusForbidden, "ثبت بررسی صف دستگاه فقط توسط مدیر مجاز است")
				return
			}
			deviceID := strings.TrimSpace(input.DeviceID)
			note := strings.TrimSpace(input.Note)
			if !offlineValidDeviceID(deviceID) || len(note) < 3 || len(note) > 500 {
				fail(w, http.StatusBadRequest, "شناسه دستگاه و توضیح بررسی معتبر نیست")
				return
			}
			pending, sending, rejected, err := a.offlineSalonResolveDeviceQueue(deviceID, session.Username, note)
			if errors.Is(err, errOfflineQueueNotResolvable) {
				fail(w, http.StatusNotFound, "برای این دستگاه صف حل‌نشده‌ای ثبت نشده است")
				return
			}
			if err != nil {
				fail(w, http.StatusInternalServerError, "ثبت بررسی صف دستگاه انجام نشد")
				return
			}
			writeJSON(w, record{"success": true, "device_id": deviceID, "resolved": true,
				"pending": pending, "sending": sending, "rejected": rejected})
			return
		}
		if input.Action == "close_all" && input.SessionID == "" {
			closeScope := "state IN ('open','paused')"
			closeArgs := []any{session.Username}
			if !manager {
				closeScope += " AND username=?"
				closeArgs = append(closeArgs, session.Username)
			}
			blocked, err := a.offlineSalonQueueBlockedCount(session.Username, manager)
			if err != nil {
				fail(w, http.StatusInternalServerError, "بررسی صف محلی پیش از پایان شیفت انجام نشد")
				return
			}
			if blocked > 0 {
				fail(w, http.StatusConflict, fmt.Sprintf("پایان شیفت مسدود است؛ %d دستگاه صف محلی بررسی‌نشده یا کد ردشده دارد", blocked))
				return
			}
			result, err := a.exec(`UPDATE offline_salon_sessions SET state='closed',stopped_by=? WHERE `+closeScope, closeArgs...)
			if err != nil {
				fail(w, http.StatusInternalServerError, "بستن نشست‌های پایان شیفت انجام نشد")
				return
			}
			count, err := result.RowsAffected()
			if err != nil {
				fail(w, http.StatusInternalServerError, "بستن نشست‌های پایان شیفت انجام نشد")
				return
			}
			writeJSON(w, record{"success": true, "closed": count})
			return
		}
		if input.Action == "close_stale" && input.SessionID == "" && manager {
			cutoff := time.Now().UTC().Add(-offlinePresenceWindow).Format(time.RFC3339)
			result, err := a.exec(`UPDATE offline_salon_sessions SET state='closed',stopped_by=?
				WHERE state='open' AND last_seen_at<?`, session.Username, cutoff)
			if err != nil {
				fail(w, http.StatusInternalServerError, "بستن نشست‌های قطع‌شده انجام نشد")
				return
			}
			count, err := result.RowsAffected()
			if err != nil {
				fail(w, http.StatusInternalServerError, "بستن نشست‌های قطع‌شده انجام نشد")
				return
			}
			writeJSON(w, record{"success": true, "closed": count})
			return
		}
		if input.Action == "pause" && offlineValidDeviceID(input.SessionID) {
			scope += " AND session_id=?"
			args = append(args, input.SessionID)
		} else if input.Action != "pause_all" || input.SessionID != "" {
			fail(w, http.StatusBadRequest, "درخواست توقف معتبر نیست")
			return
		}
		result, err := a.exec(`UPDATE offline_salon_sessions SET state='paused',stopped_by=? WHERE `+scope, append([]any{session.Username}, args...)...)
		if err != nil {
			fail(w, http.StatusInternalServerError, "ثبت درخواست توقف انجام نشد")
			return
		}
		count, err := result.RowsAffected()
		if err != nil || (input.Action == "pause" && count == 0) {
			fail(w, http.StatusConflict, "نشست در دسترس نیست؛ فهرست را تازه کنید")
			return
		}
		writeJSON(w, record{"success": true, "requested": count})
	case http.MethodGet:
		getScope := "s.state IN ('open','paused')"
		getArgs := []any{}
		if !manager {
			getScope += " AND s.username=?"
			getArgs = append(getArgs, session.Username)
		}
		rows, err := a.query(`SELECT s.session_id,s.device_id,s.username,s.last_seen_at,s.state,
			COALESCE(q.pending,0),COALESCE(q.sending,0),COALESCE(q.rejected,0)
			FROM offline_salon_sessions s
			LEFT JOIN offline_salon_device_queue_reports q ON q.device_id=s.device_id
			WHERE `+getScope+` ORDER BY s.last_seen_at DESC`, getArgs...)
		if err != nil {
			fail(w, http.StatusInternalServerError, "دریافت وضعیت نشست‌ها انجام نشد")
			return
		}
		defer rows.Close()
		cutoff := time.Now().UTC().Add(-offlinePresenceWindow).Format(time.RFC3339)
		items := []record{}
		connected := map[string]bool{}
		stale := 0
		queueBlocked := 0
		queuePending := 0
		queueRejected := 0
		for rows.Next() {
			var id, device, user, seen, state string
			var pending, sending, rejected int
			if err := rows.Scan(&id, &device, &user, &seen, &state, &pending, &sending, &rejected); err != nil {
				fail(w, http.StatusInternalServerError, "خواندن نشست انجام نشد")
				return
			}
			if seen >= cutoff {
				connected[device] = true
			}
			recent := seen >= cutoff
			active := state == "open" && recent
			if state == "open" && !recent {
				stale++
			}
			if pending+sending+rejected > 0 {
				queueBlocked++
			}
			queuePending += pending + sending
			queueRejected += rejected
			items = append(items, record{"session_id": id, "device_id": device, "username": user, "last_seen_at": seen,
				"recent": recent, "active": active, "stale": state == "open" && !recent, "stopping": state == "paused",
				"queue_pending": pending, "queue_sending": sending, "queue_rejected": rejected,
				"queue_blocked": pending+sending+rejected > 0})
		}
		if rows.Err() != nil {
			fail(w, http.StatusInternalServerError, "خواندن نشست‌ها کامل نشد")
			return
		}
		blockedDevices, err := a.offlineSalonBlockedQueueDevices(session.Username, manager)
		if err != nil {
			fail(w, http.StatusInternalServerError, "خواندن گزارش صف دستگاه‌ها انجام نشد")
			return
		}
		writeJSON(w, record{"success": true, "sessions": items, "manager": manager, "recent_devices": len(connected),
			"stale_sessions": stale, "queue_blocked_sessions": queueBlocked,
			"queue_blocked_device_count": len(blockedDevices), "queue_blocked_devices": blockedDevices,
			"queue_pending_total": queuePending, "queue_rejected_total": queueRejected,
			"window_seconds": int(offlinePresenceWindow.Seconds())})
	default:
		fail(w, http.StatusMethodNotAllowed, "روش درخواست معتبر نیست")
	}
}
