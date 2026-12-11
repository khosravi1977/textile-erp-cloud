package main

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
)

func parseDeleteID(w http.ResponseWriter, path string, label string) (int64, bool) {
	id, err := strconv.ParseInt(pathLast(path), 10, 64)
	if err != nil || id <= 0 {
		fail(w, http.StatusBadRequest, label+" معتبر نیست")
		return 0, false
	}
	return id, true
}

func (a *app) inboundWarehouseBalanceAfterDelete(tx *sql.Tx, owner, hambaft, yarn string, removeID int64) (float64, error) {
	var balance float64
	err := txQueryRow(a.dialect, tx, `SELECT
		COALESCE((SELECT SUM(w_vor_nakh_vor) FROM nakh_vor
			WHERE moshname_nakh_vor=? AND hambaft_nakh_vor=? AND nakh_name_nakh_vor=? AND id_nakh_vor<>?),0)
		- COALESCE((SELECT SUM(ABS(COALESCE(w_vor_nakh_khor,0))) FROM nakh_khor
			WHERE COALESCE(NULLIF(owner_mosh_nakh_khor,''),moshname_nakh_khor)=?
			  AND hambaft_nakh_khor=? AND nakh_name_nakh_khor=?),0)
		- COALESCE((SELECT SUM(w_nakh_salon) FROM nakh_salon
			WHERE mosh_name_nakh_salon=? AND ham_nakh_salon=? AND COALESCE(nakh_name_nakh_salon,'')=?),0)`,
		owner, hambaft, yarn, removeID,
		owner, hambaft, yarn,
		owner, hambaft, yarn,
	).Scan(&balance)
	return balance, err
}

func (a *app) nakhVorByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	id, ok := parseDeleteID(w, r.URL.Path, "شناسه رسید نخ")
	if !ok {
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeSave(w, err)
		return
	}
	defer tx.Rollback()
	if err := a.lockSalonMaterials(tx); err != nil {
		writeSave(w, err)
		return
	}

	query := `SELECT COALESCE(moshname_nakh_vor,''),COALESCE(hambaft_nakh_vor,''),COALESCE(nakh_name_nakh_vor,'')
		FROM nakh_vor WHERE id_nakh_vor=?`
	if a.dialect == "postgres" {
		query += " FOR UPDATE"
	}
	var owner, hambaft, yarn string
	err = txQueryRow(a.dialect, tx, query, id).Scan(&owner, &hambaft, &yarn)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, http.StatusNotFound, "رسید نخ پیدا نشد")
		return
	}
	if err != nil {
		writeSave(w, err)
		return
	}
	if strings.TrimSpace(owner) == "" || strings.TrimSpace(hambaft) == "" || strings.TrimSpace(yarn) == "" {
		fail(w, http.StatusConflict, "مشخصات مالک، هم‌بافت یا نوع نخ این رسید کامل نیست؛ حذف خودکار ایمن نیست")
		return
	}
	remaining, err := a.inboundWarehouseBalanceAfterDelete(tx, owner, hambaft, yarn, id)
	if err != nil {
		writeSave(w, err)
		return
	}
	if remaining < -0.001 {
		fail(w, http.StatusConflict, "این رسید در خروج نخ یا تخصیص سالن مصرف شده است؛ ابتدا گردش‌های وابسته را اصلاح کنید")
		return
	}
	result, err := txExec(a.dialect, tx, `DELETE FROM nakh_vor WHERE id_nakh_vor=?`, id)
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
		fail(w, http.StatusNotFound, "رسید نخ پیدا نشد")
		return
	}
	writeSave(w, tx.Commit())
}

func (a *app) warperBalanceAfterRemovingIssue(tx *sql.Tx, warper, owner, hambaft, yarn string, removeID int64) (sent, returned float64, err error) {
	err = txQueryRow(a.dialect, tx, `SELECT COALESCE(SUM(ABS(COALESCE(w_vor_nakh_khor,0))),0)
		FROM nakh_khor
		WHERE id_nakh_khor<>? AND moshname_nakh_khor=?
		  AND COALESCE(NULLIF(destination_type_nakh_khor,''),'warper')='warper'
		  AND COALESCE(NULLIF(owner_mosh_nakh_khor,''),moshname_nakh_khor)=?
		  AND hambaft_nakh_khor=? AND nakh_name_nakh_khor=?`,
		removeID, warper, owner, hambaft, yarn).Scan(&sent)
	if err != nil {
		return
	}
	err = txQueryRow(a.dialect, tx, `SELECT COALESCE(SUM(COALESCE(w_chelle,0)),0)
		FROM chelle WHERE pich_chelle=? AND mosh_chelle=? AND hambaft_chelle=? AND nakh_chelle=?`,
		warper, owner, hambaft, yarn).Scan(&returned)
	return
}

func (a *app) nakhKhorByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	id, ok := parseDeleteID(w, r.URL.Path, "شناسه خروج نخ")
	if !ok {
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeSave(w, err)
		return
	}
	defer tx.Rollback()
	if err := a.lockSalonMaterials(tx); err != nil {
		writeSave(w, err)
		return
	}

	query := `SELECT COALESCE(moshname_nakh_khor,''),COALESCE(owner_mosh_nakh_khor,''),
		COALESCE(hambaft_nakh_khor,''),COALESCE(nakh_name_nakh_khor,''),
		COALESCE(destination_type_nakh_khor,'warper')
		FROM nakh_khor WHERE id_nakh_khor=?`
	if a.dialect == "postgres" {
		query += " FOR UPDATE"
	}
	var warper, owner, hambaft, yarn, destination string
	err = txQueryRow(a.dialect, tx, query, id).Scan(&warper, &owner, &hambaft, &yarn, &destination)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, http.StatusNotFound, "سند خروج نخ پیدا نشد")
		return
	}
	if err != nil {
		writeSave(w, err)
		return
	}
	if strings.TrimSpace(owner) == "" {
		owner = warper
	}
	destination = strings.TrimSpace(destination)
	if destination == "" {
		destination = "warper"
	}
	if destination == "warper" {
		if strings.TrimSpace(warper) == "" || strings.TrimSpace(owner) == "" ||
			strings.TrimSpace(hambaft) == "" || strings.TrimSpace(yarn) == "" {
			fail(w, http.StatusConflict, "مشخصات مالک، چله‌پیچ، هم‌بافت یا نوع نخ این خروج کامل نیست؛ حذف خودکار ایمن نیست")
			return
		}
		sent, returned, err := a.warperBalanceAfterRemovingIssue(tx, warper, owner, hambaft, yarn, id)
		if err != nil {
			writeSave(w, err)
			return
		}
		if returned > sent+0.001 {
			fail(w, http.StatusConflict, "این خروج قبلاً به‌صورت چله برگشته است؛ حذف آن مانده نخ چله‌پیچ را منفی می‌کند")
			return
		}
	} else if destination != "other" {
		fail(w, http.StatusConflict, "نوع مقصد این خروج مشخص نیست؛ برای جلوگیری از مغایرت، حذف مسدود شد")
		return
	}

	result, err := txExec(a.dialect, tx, `DELETE FROM nakh_khor WHERE id_nakh_khor=?`, id)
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
		fail(w, http.StatusNotFound, "سند خروج نخ پیدا نشد")
		return
	}
	writeSave(w, tx.Commit())
}
