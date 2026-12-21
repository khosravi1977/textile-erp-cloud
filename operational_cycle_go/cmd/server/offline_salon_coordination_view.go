package main

import (
	"database/sql"
	"math"
	"net/http"
)

func (a *app) offlineSalonCoordination(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		fail(w, http.StatusMethodNotAllowed, "این روش درخواست پشتیبانی نمی‌شود")
		return
	}
	session, ok := a.currentSession(r)
	if !ok {
		fail(w, http.StatusUnauthorized, "نشست کاربر معتبر نیست")
		return
	}
	if session.Role != "admin" && session.Role != "manager" {
		fail(w, http.StatusForbidden, "این گزارش مخصوص مدیر سالن است")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	tx, err := a.db.Begin()
	if err != nil {
		fail(w, http.StatusInternalServerError, "بررسی هماهنگی سالن انجام نشد")
		return
	}
	defer tx.Rollback()
	if err := a.lockOfflineCodesTx(tx); err != nil {
		fail(w, http.StatusInternalServerError, "بررسی هماهنگی سالن انجام نشد")
		return
	}
	if r.Method == http.MethodPost {
		a.offlineApproveCodeGap(w, r, tx, session.Username)
		return
	}
	leases, err := a.offlineCoordinationLeases(tx)
	if err != nil {
		fail(w, http.StatusInternalServerError, "بررسی کدهای شعب انجام نشد")
		return
	}
	stock, err := a.offlineCoordinationStock(tx)
	if err != nil {
		fail(w, http.StatusInternalServerError, "بررسی موجودی نخ ماشین‌ها انجام نشد")
		return
	}
	start, end, err := a.offlineFreeCodeRange(tx, offlineLeaseMaxCount)
	if err != nil {
		fail(w, http.StatusInternalServerError, "بررسی ترتیب کدها انجام نشد")
		return
	}
	var reviewStart, reviewEnd int64
	if err := tx.QueryRow(offlineReviewCodeGapSQL).Scan(&reviewStart, &reviewEnd); err != nil && err != sql.ErrNoRows {
		fail(w, http.StatusInternalServerError, "بررسی شکاف‌های تاریخی انجام نشد")
		return
	}
	if err := tx.Commit(); err != nil {
		fail(w, http.StatusInternalServerError, "بررسی هماهنگی سالن انجام نشد")
		return
	}
	writeJSON(w, record{"success": true, "generated_at": offlineNow(), "next_free_code": start,
		"available_range_end": end, "review_gap_start": reviewStart, "review_gap_end": reviewEnd, "leases": leases, "stock": stock})
}

func (a *app) offlineApproveCodeGap(w http.ResponseWriter, r *http.Request, tx *sql.Tx, username string) {
	var request struct {
		Start int64 `json:"start_code"`
		End   int64 `json:"end_code"`
	}
	if !decode(w, r, &request) {
		return
	}
	if request.Start < 1 || request.End < request.Start {
		fail(w, http.StatusBadRequest, "بازه کد معتبر نیست")
		return
	}
	var count int
	if err := txQueryRow(a.dialect, tx, offlineCodeGapsCTE+`SELECT COUNT(*) FROM gaps WHERE free_start<=? AND free_end>=?`, request.Start, request.End).Scan(&count); err != nil {
		fail(w, http.StatusInternalServerError, "بررسی آزاد بودن کدها انجام نشد")
		return
	}
	if count != 1 {
		fail(w, http.StatusConflict, "این بازه دیگر کاملاً آزاد نیست؛ گزارش را تازه کنید")
		return
	}
	if _, err := txExec(a.dialect, tx, `INSERT INTO salon_code_gap_approvals(start_code,end_code,approved_by,approved_at)
		VALUES (?,?,?,?) ON CONFLICT(start_code,end_code) DO NOTHING`, request.Start, request.End, username, offlineNow()); err != nil {
		fail(w, http.StatusInternalServerError, "ثبت بررسی مدیر انجام نشد")
		return
	}
	writeSave(w, tx.Commit())
}

func (a *app) offlineCoordinationLeases(tx *sql.Tx) ([]record, error) {
	rows, err := tx.Query(`SELECT l.lease_id,l.device_id,l.username,COALESCE(d.label,''),
		l.start_code,l.end_code,l.next_code,l.status,l.updated_at,
		(SELECT COUNT(*) FROM salon s WHERE s.id_salon BETWEEN l.start_code AND l.end_code)
		FROM offline_code_leases l LEFT JOIN offline_devices d ON d.device_id=l.device_id
		WHERE l.entity_type='production_roll' ORDER BY l.start_code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	leases := []record{}
	for rows.Next() {
		var leaseID, deviceID, username, label, status, updated string
		var start, end, next, registered int64
		if err := rows.Scan(&leaseID, &deviceID, &username, &label, &start, &end, &next, &status, &updated, &registered); err != nil {
			return nil, err
		}
		missing := end - start + 1 - registered
		if missing < 0 {
			missing = 0
		}
		leases = append(leases, record{"lease_id": leaseID, "device_id": deviceID, "username": username, "label": label,
			"start_code": start, "end_code": end, "next_code": next, "status": status, "updated_at": updated,
			"registered": registered, "without_current_roll": missing})
	}
	return leases, rows.Err()
}

func (a *app) offlineCoordinationStock(tx *sql.Tx) ([]record, error) {
	rows, err := tx.Query(`SELECT TRIM(COALESCE(machine,'')),COALESCE(chelle_id,0),TRIM(COALESCE(shom_chelle,'')) FROM (
		SELECT machine,chelle_id,shom_chelle FROM offline_weft_reservations
		UNION SELECT shom_machin_nakh_salon,chelle_id_nakh_salon,shom_chelle_nakh_salon FROM nakh_salon
		UNION SELECT machin_chelle,id_chelle,shom_chelle FROM chelle WHERE TRIM(COALESCE(machin_chelle,''))<>''
		UNION SELECT g.machin_gere,c.id_chelle,c.shom_chelle FROM gere g JOIN chelle c ON c.id_chelle=g.chelle_id_gere
		) assigned_scopes ORDER BY 1,2`)
	if err != nil {
		return nil, err
	}
	type scope struct {
		machine  string
		chelleID int64
		shom     string
	}
	scopes := []scope{}
	for rows.Next() {
		var item scope
		if err := rows.Scan(&item.machine, &item.chelleID, &item.shom); err != nil {
			_ = rows.Close()
			return nil, err
		}
		scopes = append(scopes, item)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	items := []record{}
	seen := map[scope]bool{}
	for _, item := range scopes {
		item.machine = normalizeStoredMachine(item.machine)
		if seen[item] {
			continue
		}
		seen[item] = true
		if item.chelleID <= 0 || item.machine == "" {
			items = append(items, record{"machine": item.machine, "chelle_id": item.chelleID, "shom_chelle": item.shom, "balanced": false, "issue": "تخصیص قدیمی به ماشین و چله معتبر متصل نیست؛ ابتدا اطلاعات مبدا اصلاح شود"})
			continue
		}
		stock, err := a.readSalonMaterialStock(tx, item.machine, item.chelleID, item.shom)
		if err == sql.ErrNoRows {
			items = append(items, record{"machine": item.machine, "chelle_id": item.chelleID, "shom_chelle": item.shom, "balanced": false, "issue": "چله تخصیص‌یافته در مبدا پیدا نشد"})
			continue
		}
		if err != nil {
			return nil, err
		}
		locks, err := a.readSalonWeftLocks(tx, item.machine, item.chelleID, item.shom, "")
		if err != nil {
			return nil, err
		}
		conflict, err := a.checkMachineWeftLocksTx(tx, item.machine)
		if err != nil {
			return nil, err
		}
		var shortages []record
		if stock.weftShortage > salonWeftEpsilon {
			shortages, err = a.offlineBatchShortages(tx, item.machine, item.chelleID, item.shom)
			if err != nil {
				return nil, err
			}
		}
		items = append(items, record{"machine": item.machine, "chelle_id": item.chelleID, "shom_chelle": item.shom,
			"batch_shortages": shortages,
			"warp_balance":    roundKilogram(stock.warpBalance), "weft_balance": roundKilogram(stock.weftBalance()),
			"weft_shortage": roundKilogram(stock.weftShortage),
			"weft_locked":   roundKilogram(locks.Total), "weft_unreserved": roundKilogram(math.Max(0, stock.weftBalance()-locks.Total)),
			"balanced": !conflict && stock.weftShortage <= salonWeightToleranceKg && stock.warpBalance >= -salonWeightToleranceKg && stock.weftBalance() >= -salonWeightToleranceKg})
	}
	return items, nil
}

func (a *app) offlineBatchShortages(tx *sql.Tx, machine string, chelleID int64, shom string) ([]record, error) {
	query, args := salonWeftBalances(machine, chelleID, shom)
	rows, err := a.salonWeftLockRows(tx, query+`SELECT hambaft, -balance FROM balances WHERE balance < ? ORDER BY balance, hambaft`, append(args, -salonWeftEpsilon)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var shortages []record
	for rows.Next() {
		var batch string
		var kg float64
		if err := rows.Scan(&batch, &kg); err != nil {
			return nil, err
		}
		shortages = append(shortages, record{"hambaft": batch, "kg": roundKilogram(kg)})
	}
	return shortages, rows.Err()
}
