package main

import (
	"database/sql"
	"net/http"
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
		DeviceID  string `json:"device_id"`
		SessionID string `json:"session_id"`
		Username  string `json:"username"`
		Action    string `json:"action"`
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
		}
		if !decode(w, r, &input) {
			return
		}
		if input.Action == "close_all" && input.SessionID == "" {
			closeScope := "state IN ('open','paused')"
			closeArgs := []any{session.Username}
			if !manager {
				closeScope += " AND username=?"
				closeArgs = append(closeArgs, session.Username)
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
		scope = "state IN ('open','paused')"
		if !manager {
			scope += " AND username=?"
		}
		rows, err := a.query(`SELECT session_id,device_id,username,last_seen_at,state FROM offline_salon_sessions WHERE `+scope+` ORDER BY last_seen_at DESC`, args...)
		if err != nil {
			fail(w, http.StatusInternalServerError, "دریافت وضعیت نشست‌ها انجام نشد")
			return
		}
		defer rows.Close()
		cutoff := time.Now().UTC().Add(-offlinePresenceWindow).Format(time.RFC3339)
		items := []record{}
		connected := map[string]bool{}
		stale := 0
		for rows.Next() {
			var id, device, user, seen, state string
			if err := rows.Scan(&id, &device, &user, &seen, &state); err != nil {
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
			items = append(items, record{"session_id": id, "device_id": device, "username": user, "last_seen_at": seen,
				"recent": recent, "active": active, "stale": state == "open" && !recent, "stopping": state == "paused"})
		}
		if rows.Err() != nil {
			fail(w, http.StatusInternalServerError, "خواندن نشست‌ها کامل نشد")
			return
		}
		writeJSON(w, record{"success": true, "sessions": items, "manager": manager, "recent_devices": len(connected),
			"stale_sessions": stale, "window_seconds": int(offlinePresenceWindow.Seconds())})
	default:
		fail(w, http.StatusMethodNotAllowed, "روش درخواست معتبر نیست")
	}
}
