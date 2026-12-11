package main

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (a *app) salonTagheDeletionConflict(tx *sql.Tx, id int64) (string, error) {
	code := strconv.FormatInt(id, 10)
	var invoice string
	err := txQueryRow(a.dialect, tx, `SELECT COALESCE(shom_f_khor,'') FROM f_khor
		WHERE TRIM(COALESCE(taghe_cod_f_khor,''))=? LIMIT 1`, code).Scan(&invoice)
	if err == nil {
		return "این طاقه در فاکتور خروج ثبت شده است؛ ابتدا سند خروج را اصلاح یا ابطال کنید.", nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	// Expired or cancelled sessions no longer own a reservation. Clear only
	// their temporary reservation; keep the session-item audit history intact.
	if _, err := txExec(a.dialect, tx, `DELETE FROM loading_reservations
		WHERE taghe_code=? AND session_id IN (
			SELECT id FROM loading_sessions WHERE status<>'active' OR expires_at<=?
		)`, code, now); err != nil {
		return "", err
	}
	var active int64
	err = txQueryRow(a.dialect, tx, `SELECT 1 FROM loading_reservations lr
		JOIN loading_sessions ls ON ls.id=lr.session_id
		WHERE lr.taghe_code=? AND ls.status='active' AND ls.expires_at>?
		UNION ALL
		SELECT 1 FROM loading_session_items li
		JOIN loading_sessions ls ON ls.id=li.session_id
		WHERE li.taghe_code=? AND ((ls.status='active' AND ls.expires_at>?) OR ls.status='completed')
		LIMIT 1`, code, now, code, now).Scan(&active)
	if err == nil {
		return "این طاقه در تاریخچه بارگیری فعال یا تکمیل‌شده ثبت شده است؛ حذف آن بدون فرآیند لغو/اصلاح کنترل‌شده مجاز نیست.", nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	return "", nil
}

func (a *app) salonByPath(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/salon/")
	if path == "formula" {
		a.salonFormula(w, r)
		return
	}
	if strings.HasPrefix(path, "recent-chelles/") {
		a.recentChelles(w, strings.TrimPrefix(path, "recent-chelles/"))
		return
	}
	if strings.HasPrefix(path, "defaults/") {
		a.salonDefaults(w, strings.TrimPrefix(path, "defaults/"))
		return
	}
	if strings.HasPrefix(path, "pod-options/") {
		rest := strings.TrimPrefix(path, "pod-options/")
		parts := strings.Split(rest, "/")
		if len(parts) >= 2 {
			chelleID, _ := strconv.ParseInt(parts[1], 10, 64)
			a.salonPodOptionsForRoll(w, r, parts[0], chelleID)
			return
		}
	}
	if strings.HasPrefix(path, "pod-carryover-info/") {
		rest := strings.TrimPrefix(path, "pod-carryover-info/")
		parts := strings.Split(rest, "/")
		if len(parts) >= 2 {
			a.podCarryoverInfo(w, parts[0], parts[1])
			return
		}
	}
	if path == "pod-carryover" && r.Method == http.MethodPost {
		a.podCarryover(w, r)
		return
	}
	if r.Method == http.MethodDelete {
		id, parseErr := strconv.ParseInt(pathLast(r.URL.Path), 10, 64)
		if parseErr != nil || id <= 0 {
			fail(w, http.StatusBadRequest, "کد طاقه معتبر نیست")
			return
		}
		tx, err := a.db.BeginTx(r.Context(), nil)
		if err != nil {
			fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		defer tx.Rollback()
		if err := a.lockSalonMaterials(tx); err != nil {
			writeSave(w, err)
			return
		}
		// Read and lock the roll inside the same transaction used for deletion.
		// Invoice creation and loading confirmation use the same row-lock path.
		taghe, err := a.tagheForUpdate(tx, strconv.FormatInt(id, 10))
		if errors.Is(err, sql.ErrNoRows) {
			fail(w, http.StatusNotFound, "طاقه موردنظر پیدا نشد")
			return
		}
		if err != nil {
			writeSave(w, err)
			return
		}
		if message, err := a.salonTagheDeletionConflict(tx, taghe.ID); err != nil {
			writeSave(w, err)
			return
		} else if message != "" {
			fail(w, http.StatusConflict, message)
			return
		}
		result, err := txExec(a.dialect, tx, `DELETE FROM salon WHERE id_salon=?`, id)
		if err != nil {
			writeSave(w, err)
			return
		}
		affected, err := result.RowsAffected()
		if err != nil {
			writeSave(w, err)
			return
		}
		if affected != 1 {
			fail(w, http.StatusNotFound, "طاقه موردنظر پیدا نشد")
			return
		}
		machine := normalizeStoredMachine(taghe.Machine)
		if err := a.rebuildConsumptionTx(tx, machine, taghe.ShomChelle); err != nil {
			writeSave(w, err)
			return
		}
		writeSave(w, tx.Commit())
		return
	}
	w.WriteHeader(http.StatusNotFound)
}
