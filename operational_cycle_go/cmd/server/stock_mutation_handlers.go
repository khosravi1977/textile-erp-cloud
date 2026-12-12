package main

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

func (a *app) nakhVor(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		rows, err := a.query(exportListQuery(r, `SELECT nv.id_nakh_vor, nv.tarikh_nakh_vor, nv.hambaft_nakh_vor, nv.w_vor_nakh_vor, nv.moshname_nakh_vor, nv.nakh_name_nakh_vor, COALESCE(m.id_mosh_name,0), COALESCE(n.id_nakh_name,0) FROM nakh_vor nv LEFT JOIN mosh_name m ON m.name_mosh=nv.moshname_nakh_vor LEFT JOIN nakh_name n ON n.name_nakh_name=nv.nakh_name_nakh_vor ORDER BY nv.id_nakh_vor DESC LIMIT 200`))
		writeRows(w, rows, err, []string{"id", "tarikh", "hambaft", "weight", "mosh", "nakh", "mosh_id", "nakh_id"})
	case http.MethodPost:
		var p struct {
			ID      int64   `json:"id"`
			Hambaft string  `json:"hambaft"`
			Weight  float64 `json:"weight"`
			MoshID  int64   `json:"mosh_id"`
			NakhID  int64   `json:"nakh_id"`
		}
		if !decode(w, r, &p) {
			return
		}
		mosh, err := a.nameByID("mosh_name", "id_mosh_name", "name_mosh", p.MoshID)
		if err != nil {
			fail(w, 400, "مشتری معتبر نیست")
			return
		}
		nakh, err := a.nameByID("nakh_name", "id_nakh_name", "name_nakh_name", p.NakhID)
		if err != nil {
			fail(w, 400, "نوع نخ معتبر نیست")
			return
		}
		if p.Hambaft == "" || p.Weight <= 0 {
			fail(w, 400, "همبافت و وزن را کامل وارد کنید")
			return
		}
		p.Hambaft = strings.TrimSpace(p.Hambaft)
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
		if p.ID > 0 {
			var oldOwner, oldHambaft, oldYarn string
			var oldWeight float64
			if err := txQueryRow(a.dialect, tx, `SELECT COALESCE(moshname_nakh_vor,''),COALESCE(hambaft_nakh_vor,''),COALESCE(nakh_name_nakh_vor,''),COALESCE(w_vor_nakh_vor,0) FROM nakh_vor WHERE id_nakh_vor=?`, p.ID).Scan(&oldOwner, &oldHambaft, &oldYarn, &oldWeight); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					fail(w, http.StatusNotFound, "رکورد ورود نخ پیدا نشد")
				} else {
					writeSave(w, err)
				}
				return
			}
			oldBalance, err := a.warehouseYarnBalanceTx(tx, oldOwner, oldHambaft, oldYarn, 0, 0)
			if err != nil {
				writeSave(w, err)
				return
			}
			balanceAfterEdit := oldBalance - oldWeight
			if oldOwner == mosh && strings.TrimSpace(oldHambaft) == p.Hambaft && oldYarn == nakh {
				balanceAfterEdit += p.Weight
			}
			if balanceAfterEdit < -0.001 {
				fail(w, http.StatusConflict, "کاهش یا تغییر این ورود نخ باعث منفی شدن موجودیِ قبلاً تخصیص‌یافته می‌شود")
				return
			}
			result, updateErr := txExec(a.dialect, tx, `UPDATE nakh_vor SET hambaft_nakh_vor=?, w_vor_nakh_vor=?, moshname_nakh_vor=?, nakh_name_nakh_vor=? WHERE id_nakh_vor=?`, p.Hambaft, p.Weight, mosh, nakh, p.ID)
			if updateErr != nil {
				writeSave(w, updateErr)
				return
			}
			if affected, rowsErr := result.RowsAffected(); rowsErr != nil || affected != 1 {
				if rowsErr != nil {
					writeSave(w, rowsErr)
				} else {
					fail(w, http.StatusNotFound, "رکورد ورود نخ پیدا نشد")
				}
				return
			}
		} else {
			if _, err := txExec(a.dialect, tx, `INSERT INTO nakh_vor (tarikh_nakh_vor,hambaft_nakh_vor,w_vor_nakh_vor,moshname_nakh_vor,nakh_name_nakh_vor) VALUES (?,?,?,?,?)`, jalaliToday(), p.Hambaft, p.Weight, mosh, nakh); err != nil {
				writeSave(w, err)
				return
			}
		}
		if err := tx.Commit(); err != nil {
			writeSave(w, err)
			return
		}
		if p.ID > 0 {
			a.resolveMismatchReports("operational_yarn_in", p.ID)
		}
		writeSave(w, nil)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}


func (a *app) nakhVorByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	id, parseErr := strconv.ParseInt(pathLast(r.URL.Path), 10, 64)
	if parseErr != nil || id <= 0 {
		fail(w, http.StatusBadRequest, "شناسه ورود نخ معتبر نیست")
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
	var owner, hambaft, yarn string
	var weight float64
	if err := txQueryRow(a.dialect, tx, `SELECT COALESCE(moshname_nakh_vor,''),COALESCE(hambaft_nakh_vor,''),COALESCE(nakh_name_nakh_vor,''),COALESCE(w_vor_nakh_vor,0) FROM nakh_vor WHERE id_nakh_vor=?`, id).Scan(&owner, &hambaft, &yarn, &weight); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			fail(w, http.StatusNotFound, "رکورد ورود نخ پیدا نشد")
		} else {
			writeSave(w, err)
		}
		return
	}
	balance, err := a.warehouseYarnBalanceTx(tx, owner, hambaft, yarn, 0, 0)
	if err != nil {
		writeSave(w, err)
		return
	}
	if balance-weight < -0.001 {
		fail(w, http.StatusConflict, "این ورود نخ قبلاً مصرف یا تخصیص یافته است؛ ابتدا گردش‌های وابسته را اصلاح کنید")
		return
	}
	result, err := txExec(a.dialect, tx, `DELETE FROM nakh_vor WHERE id_nakh_vor=?`, id)
	if err != nil {
		writeSave(w, err)
		return
	}
	if affected, err := result.RowsAffected(); err != nil || affected != 1 {
		if err != nil {
			writeSave(w, err)
		} else {
			fail(w, http.StatusNotFound, "رکورد ورود نخ پیدا نشد")
		}
		return
	}
	writeSave(w, tx.Commit())
}


func (a *app) warehouseYarnBalance(owner, hambaft, yarn string, excludeOutID, excludeSalonID int64) float64 {
	balance, _ := a.warehouseYarnBalanceTx(nil, owner, hambaft, yarn, excludeOutID, excludeSalonID)
	return balance
}

// warehouseYarnBalanceTx must be called after lockSalonMaterials for stock-changing
// writes. Reading through tx ensures the check and write share one serialized view.

func (a *app) warehouseYarnBalanceTx(tx *sql.Tx, owner, hambaft, yarn string, excludeOutID, excludeSalonID int64) (float64, error) {
	var inbound, outbound, salonNet float64
	if err := a.materialRow(tx, `SELECT COALESCE(SUM(w_vor_nakh_vor),0) FROM nakh_vor
		WHERE moshname_nakh_vor=? AND hambaft_nakh_vor=? AND nakh_name_nakh_vor=?`, owner, hambaft, yarn).Scan(&inbound); err != nil {
		return 0, err
	}
	if err := a.materialRow(tx, `SELECT COALESCE(SUM(ABS(w_vor_nakh_khor)),0) FROM nakh_khor
		WHERE COALESCE(NULLIF(owner_mosh_nakh_khor,''),moshname_nakh_khor)=? AND hambaft_nakh_khor=? AND nakh_name_nakh_khor=? AND id_nakh_khor<>?`, owner, hambaft, yarn, excludeOutID).Scan(&outbound); err != nil {
		return 0, err
	}
	if err := a.materialRow(tx, `SELECT COALESCE(SUM(w_nakh_salon),0) FROM nakh_salon
		WHERE mosh_name_nakh_salon=? AND ham_nakh_salon=? AND COALESCE(nakh_name_nakh_salon,'')=? AND id_nakh_salon<>?`, owner, hambaft, yarn, excludeSalonID).Scan(&salonNet); err != nil {
		return 0, err
	}
	return inbound - outbound - salonNet, nil
}


func (a *app) machineYarnBalance(machine string, chelleID int64, owner, hambaft, yarn string, excludeID int64) float64 {
	balance, _ := a.machineYarnBalanceTx(nil, machine, chelleID, owner, hambaft, yarn, excludeID)
	return balance
}


func (a *app) machineYarnBalanceTx(tx *sql.Tx, machine string, chelleID int64, owner, hambaft, yarn string, excludeID int64) (float64, error) {
	var balance float64
	if err := a.materialRow(tx, `SELECT COALESCE(SUM(w_nakh_salon),0) FROM nakh_salon
		WHERE shom_machin_nakh_salon=? AND chelle_id_nakh_salon=? AND mosh_name_nakh_salon=?
		AND ham_nakh_salon=? AND COALESCE(nakh_name_nakh_salon,'')=? AND id_nakh_salon<>?`,
		machine, chelleID, owner, hambaft, yarn, excludeID).Scan(&balance); err != nil {
		return 0, err
	}
	return balance, nil
}


func (a *app) nakhSalon(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if r.URL.Query().Get("chelles") == "1" {
			rows, err := a.query(`SELECT id_chelle, shom_chelle, machin_chelle, w_chelle, hambaft_chelle, COALESCE(mosh_chelle,''), COALESCE(nakh_chelle,'') FROM chelle WHERE COALESCE(machin_chelle,'')<>'' ORDER BY id_chelle DESC`)
			writeRows(w, rows, err, []string{"id", "shom_chelle", "machine", "weight", "hambaft", "mosh_name", "nakh_name"})
			return
		}
		rows, err := a.query(exportListQuery(r, `SELECT ns.id_nakh_salon, ns.tarikh_nakh_salon, ns.shom_machin_nakh_salon, ns.ham_nakh_salon, ns.w_nakh_salon, ns.shom_chelle_nakh_salon, ns.mosh_name_nakh_salon, ns.vor_khor_nakh_salon, COALESCE(ns.chelle_id_nakh_salon,0), COALESCE(ns.nakh_name_nakh_salon,'') FROM nakh_salon ns ORDER BY ns.id_nakh_salon DESC LIMIT 200`))
		writeRows(w, rows, err, []string{"id", "tarikh", "machine", "ham_nakh", "weight", "shom_chelle", "mosh_name", "vor_khor", "chelle_id", "nakh_name"})
	case http.MethodPost:
		var p struct {
			ID                 int64   `json:"id"`
			Machine            string  `json:"machine"`
			HamNakh            string  `json:"ham_nakh"`
			Weight             float64 `json:"weight"`
			ChelleID           int64   `json:"chelle_id"`
			MoshName           string  `json:"mosh_name"`
			NakhName           string  `json:"nakh_name"`
			VorKhor            string  `json:"vor_khor"`
			AllowOwnerMismatch bool    `json:"allow_owner_mismatch"`
		}
		if !decode(w, r, &p) {
			return
		}
		machine, machineErr := canonicalMachineNumber(p.Machine)
		if machineErr != nil {
			fail(w, 400, machineErr.Error())
			return
		}
		p.Machine = machine
		p.HamNakh = strings.TrimSpace(p.HamNakh)
		p.MoshName = strings.TrimSpace(p.MoshName)
		p.NakhName = strings.TrimSpace(p.NakhName)
		if p.ID < 0 || p.Machine == "" || p.HamNakh == "" || p.Weight <= 0 || p.ChelleID <= 0 || p.MoshName == "" || p.NakhName == "" || (p.VorKhor != "vorud" && p.VorKhor != "khoroj") {
			fail(w, 400, "اطلاعات نخ سالن کامل نیست")
			return
		}
		finalWeight := p.Weight
		if p.VorKhor == "khoroj" {
			finalWeight = -p.Weight
		}
		tx, err := a.db.BeginTx(r.Context(), nil)
		if err != nil {
			writeSave(w, err)
			return
		}
		defer tx.Rollback()
		if err = a.lockSalonMaterials(tx); err != nil {
			writeSave(w, err)
			return
		}

		// Re-read the selected beam and master-data references after the shared
		// lock. A concurrent gere assignment on another API instance must not
		// invalidate a pre-transaction machine/beam check.
		var shom, activeMachine, chelleOwner string
		if err := txQueryRow(a.dialect, tx, `SELECT shom_chelle,COALESCE(machin_chelle,''),COALESCE(mosh_chelle,'') FROM chelle WHERE id_chelle=?`, p.ChelleID).Scan(&shom, &activeMachine, &chelleOwner); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				fail(w, http.StatusBadRequest, "چله معتبر نیست")
			} else {
				writeSave(w, err)
			}
			return
		}
		activeMachine = normalizeStoredMachine(activeMachine)
		if activeMachine == "" || activeMachine != p.Machine {
			fail(w, http.StatusConflict, "چله انتخاب‌شده پس از شروع درخواست روی این ماشین فعال نیست؛ فهرست را تازه‌سازی کنید")
			return
		}
		if strings.TrimSpace(chelleOwner) != "" && strings.TrimSpace(chelleOwner) != p.MoshName && !p.AllowOwnerMismatch {
			fail(w, http.StatusConflict, fmt.Sprintf("مالک نخ با مالک چله متفاوت است؛ تأیید مغایرت لازم است (مالک چله: %s)", chelleOwner))
			return
		}
		// Hall yarn is weft yarn. Its hambaft is an independent inventory
		// dimension and must not be forced to match the warp/beam hambaft.
		var ownerExists, yarnExists int64
		if err := txQueryRow(a.dialect, tx, `SELECT COUNT(*) FROM mosh_name WHERE name_mosh=?`, p.MoshName).Scan(&ownerExists); err != nil {
			writeSave(w, err)
			return
		}
		if err := txQueryRow(a.dialect, tx, `SELECT COUNT(*) FROM nakh_name WHERE name_nakh_name=?`, p.NakhName).Scan(&yarnExists); err != nil {
			writeSave(w, err)
			return
		}
		if ownerExists == 0 || yarnExists == 0 {
			fail(w, http.StatusBadRequest, "مالک نخ یا نوع نخ در اطلاعات اولیه معتبر نیست")
			return
		}
		// Check stock inside the locked transaction, not before acquiring it.
		if p.VorKhor == "vorud" {
			available, balanceErr := a.warehouseYarnBalanceTx(tx, p.MoshName, p.HamNakh, p.NakhName, 0, p.ID)
			if balanceErr != nil {
				writeSave(w, balanceErr)
				return
			}
			if p.Weight > available+0.001 {
				fail(w, http.StatusBadRequest, fmt.Sprintf("موجودی انبار این نخ کافی نیست؛ موجودی قابل تخصیص %.3f کیلوگرم", available))
				return
			}
		} else {
			assigned, balanceErr := a.machineYarnBalanceTx(tx, p.Machine, p.ChelleID, p.MoshName, p.HamNakh, p.NakhName, p.ID)
			if balanceErr != nil {
				writeSave(w, balanceErr)
				return
			}
			if p.Weight > assigned+0.001 {
				fail(w, http.StatusBadRequest, fmt.Sprintf("وزن مرجوعی از مانده پود روی ماشین بیشتر است؛ مانده قابل مرجوع %.3f کیلوگرم", assigned))
				return
			}
		}
		key := hallStockKey{
			machine: p.Machine, shom: shom, code: p.HamNakh, chelleID: p.ChelleID,
			owner: p.MoshName, yarn: p.NakhName,
		}
		message, err := a.hallChangeConflict(tx, p.ID, key, finalWeight)
		if err != nil {
			writeSave(w, err)
			return
		}
		if message != "" {
			fail(w, http.StatusConflict, message)
			return
		}
		if p.ID > 0 {
			_, err = txExec(a.dialect, tx, `UPDATE nakh_salon SET shom_machin_nakh_salon=?, ham_nakh_salon=?, w_nakh_salon=?, shom_chelle_nakh_salon=?, mosh_name_nakh_salon=?, vor_khor_nakh_salon=?, nakh_name_nakh_salon=?, chelle_id_nakh_salon=? WHERE id_nakh_salon=?`, p.Machine, p.HamNakh, finalWeight, shom, p.MoshName, p.VorKhor, p.NakhName, p.ChelleID, p.ID)
		} else {
			_, err = txExec(a.dialect, tx, `INSERT INTO nakh_salon (tarikh_nakh_salon, shom_machin_nakh_salon, ham_nakh_salon, w_nakh_salon, shom_chelle_nakh_salon, mosh_name_nakh_salon, vor_khor_nakh_salon, nakh_name_nakh_salon, chelle_id_nakh_salon) VALUES (?,?,?,?,?,?,?,?,?)`, jalaliToday(), p.Machine, p.HamNakh, finalWeight, shom, p.MoshName, p.VorKhor, p.NakhName, p.ChelleID)
		}
		if err == nil {
			err = tx.Commit()
		}
		writeSave(w, err)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}


func (a *app) nakhSalonByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	id, parseErr := strconv.ParseInt(pathLast(r.URL.Path), 10, 64)
	if parseErr != nil || id <= 0 {
		fail(w, http.StatusBadRequest, "شناسه گردش نخ سالن معتبر نیست")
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
	if _, _, err := a.readHallStockEntry(tx, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			fail(w, http.StatusNotFound, "رکورد گردش نخ سالن پیدا نشد")
		} else {
			writeSave(w, err)
		}
		return
	}
	message, err := a.hallChangeConflict(tx, id, hallStockKey{}, 0)
	if err != nil {
		writeSave(w, err)
		return
	}
	if message != "" {
		fail(w, http.StatusConflict, message)
		return
	}
	result, err := txExec(a.dialect, tx, `DELETE FROM nakh_salon WHERE id_nakh_salon=?`, id)
	if err != nil {
		writeSave(w, err)
		return
	}
	if affected, err := result.RowsAffected(); err != nil || affected != 1 {
		if err != nil {
			writeSave(w, err)
		} else {
			fail(w, http.StatusNotFound, "رکورد گردش نخ سالن پیدا نشد")
		}
		return
	}
	writeSave(w, tx.Commit())
}


func (a *app) nakhKhor(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if r.URL.Query().Get("inventory") == "1" {
			writeJSON(w, a.yarnInventory())
			return
		}
		rows, err := a.query(exportListQuery(r, `SELECT id_nakh_khor, tarikh_nakh_khor, hambaft_nakh_khor, ABS(COALESCE(w_vor_nakh_khor,0)), moshname_nakh_khor, nakh_name_nakh_khor, COALESCE(NULLIF(owner_mosh_nakh_khor,''),moshname_nakh_khor), COALESCE(destination_type_nakh_khor,'warper') FROM nakh_khor ORDER BY id_nakh_khor DESC LIMIT 300`))
		writeRows(w, rows, err, []string{"id", "tarikh", "hambaft", "weight", "mosh", "nakh", "owner_mosh", "destination_type"})
	case http.MethodPost:
		var p struct {
			ID              int64   `json:"id"`
			Hambaft         string  `json:"hambaft"`
			Weight          float64 `json:"weight"`
			MoshName        string  `json:"mosh_name"`
			OwnerMosh       string  `json:"owner_mosh"`
			NakhName        string  `json:"nakh_name"`
			DestinationType string  `json:"destination_type"`
		}
		if !decode(w, r, &p) {
			return
		}
		p.Hambaft = strings.TrimSpace(p.Hambaft)
		p.MoshName = strings.TrimSpace(p.MoshName)
		p.OwnerMosh = strings.TrimSpace(p.OwnerMosh)
		p.NakhName = strings.TrimSpace(p.NakhName)
		p.DestinationType = strings.TrimSpace(p.DestinationType)
		if p.DestinationType == "" {
			p.DestinationType = "warper"
		}
		if p.DestinationType != "warper" && p.DestinationType != "other" {
			fail(w, 400, "نوع مقصد خروج نخ باید چله‌پیچ یا مشتری/مصرف دیگر باشد")
			return
		}
		if p.Hambaft == "" || p.Weight <= 0 || p.MoshName == "" || p.OwnerMosh == "" || p.NakhName == "" {
			fail(w, 400, "اطلاعات خروج نخ کامل نیست")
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
		available, err := a.warehouseYarnBalanceTx(tx, p.OwnerMosh, p.Hambaft, p.NakhName, p.ID, 0)
		if err != nil {
			writeSave(w, err)
			return
		}
		if p.Weight > available+0.001 {
			fail(w, http.StatusBadRequest, fmt.Sprintf("موجودی انبار این نخ کافی نیست؛ موجودی قابل خروج %.3f کیلوگرم", available))
			return
		}
		if p.ID > 0 {
			old, readErr := a.readWarperExitTx(tx, p.ID)
			if readErr != nil {
				if errors.Is(readErr, sql.ErrNoRows) {
					fail(w, http.StatusNotFound, "رکورد خروج نخ پیدا نشد")
				} else {
					writeSave(w, readErr)
				}
				return
			}
			next := warperExitMovement{
				ID: p.ID, Warper: p.MoshName, Owner: p.OwnerMosh, Hambaft: p.Hambaft,
				Yarn: p.NakhName, Destination: p.DestinationType, Weight: p.Weight,
			}
			if err := a.ensureWarperExitPreservesReturnsTx(tx, old, &next); err != nil {
				fail(w, http.StatusConflict, err.Error())
				return
			}
			result, updateErr := txExec(a.dialect, tx, `UPDATE nakh_khor SET hambaft_nakh_khor=?, w_vor_nakh_khor=?, moshname_nakh_khor=?, nakh_name_nakh_khor=?, owner_mosh_nakh_khor=?, destination_type_nakh_khor=? WHERE id_nakh_khor=?`, p.Hambaft, -p.Weight, p.MoshName, p.NakhName, p.OwnerMosh, p.DestinationType, p.ID)
			if updateErr != nil {
				writeSave(w, updateErr)
				return
			}
			if affected, rowsErr := result.RowsAffected(); rowsErr != nil || affected != 1 {
				if rowsErr != nil {
					writeSave(w, rowsErr)
				} else {
					fail(w, http.StatusNotFound, "رکورد خروج نخ پیدا نشد")
				}
				return
			}
		} else {
			if _, err := txExec(a.dialect, tx, `INSERT INTO nakh_khor (tarikh_nakh_khor,hambaft_nakh_khor,w_vor_nakh_khor,moshname_nakh_khor,nakh_name_nakh_khor,owner_mosh_nakh_khor,destination_type_nakh_khor) VALUES (?,?,?,?,?,?,?)`, jalaliToday(), p.Hambaft, -p.Weight, p.MoshName, p.NakhName, p.OwnerMosh, p.DestinationType); err != nil {
				writeSave(w, err)
				return
			}
		}
		if err := tx.Commit(); err != nil {
			writeSave(w, err)
			return
		}
		if p.ID > 0 {
			a.resolveMismatchReports("operational_yarn_out", p.ID)
		}
		writeSave(w, nil)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}


func (a *app) nakhKhorByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	id, parseErr := strconv.ParseInt(pathLast(r.URL.Path), 10, 64)
	if parseErr != nil || id <= 0 {
		fail(w, http.StatusBadRequest, "شناسه خروج نخ معتبر نیست")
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
	old, err := a.readWarperExitTx(tx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			fail(w, http.StatusNotFound, "رکورد خروج نخ پیدا نشد")
		} else {
			writeSave(w, err)
		}
		return
	}
	if err := a.ensureWarperExitPreservesReturnsTx(tx, old, nil); err != nil {
		fail(w, http.StatusConflict, err.Error())
		return
	}
	result, err := txExec(a.dialect, tx, `DELETE FROM nakh_khor WHERE id_nakh_khor=?`, id)
	if err != nil {
		writeSave(w, err)
		return
	}
	if affected, err := result.RowsAffected(); err != nil || affected != 1 {
		if err != nil {
			writeSave(w, err)
		} else {
			fail(w, http.StatusNotFound, "رکورد خروج نخ پیدا نشد")
		}
		return
	}
	writeSave(w, tx.Commit())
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
		id, parseErr := strconv.ParseInt(strings.Trim(path, "/"), 10, 64)
		if parseErr != nil || id <= 0 {
			fail(w, http.StatusBadRequest, "شناسه طاقه معتبر نیست")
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
		var machine, shom string
		rollQuery := `SELECT COALESCE(machin_salon,''),COALESCE(shom_chelle_salon,'') FROM salon WHERE id_salon=?`
		if a.dialect == "postgres" {
			// Invoice creation and loading confirmation lock this same roll row.
			// The delete path must participate in that lock protocol before it
			// checks downstream invoice/loading dependencies.
			rollQuery += " FOR UPDATE"
		}
		if err := txQueryRow(a.dialect, tx, rollQuery, id).Scan(&machine, &shom); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				fail(w, http.StatusNotFound, "طاقه موردنظر پیدا نشد")
			} else {
				writeSave(w, err)
			}
			return
		}
		code := strconv.FormatInt(id, 10)
		for _, dependency := range []struct {
			query string
			label string
		}{
			{`SELECT EXISTS(SELECT 1 FROM f_khor WHERE TRIM(COALESCE(taghe_cod_f_khor,''))=? OR LTRIM(TRIM(COALESCE(taghe_cod_f_khor,'')),'0')=LTRIM(?,'0'))`, "این طاقه در فاکتور خروج ثبت شده است؛ ابتدا سند خروج را تعیین تکلیف کنید"},
			{`SELECT EXISTS(SELECT 1 FROM loading_session_items WHERE TRIM(COALESCE(taghe_code,''))=? OR LTRIM(TRIM(COALESCE(taghe_code,'')),'0')=LTRIM(?,'0'))`, "این طاقه در سابقه بارگیری ثبت شده است و حذف مستقیم آن مجاز نیست"},
			{`SELECT EXISTS(SELECT 1 FROM loading_reservations WHERE TRIM(COALESCE(taghe_code,''))=? OR LTRIM(TRIM(COALESCE(taghe_code,'')),'0')=LTRIM(?,'0'))`, "این طاقه برای بارگیری رزرو شده است؛ ابتدا رزرو را لغو کنید"},
		} {
			var linked bool
			if err := txQueryRow(a.dialect, tx, dependency.query, code, code).Scan(&linked); err != nil {
				writeSave(w, err)
				return
			}
			if linked {
				fail(w, http.StatusConflict, dependency.label)
				return
			}
		}
		result, err := txExec(a.dialect, tx, `DELETE FROM salon WHERE id_salon=?`, id)
		if err != nil {
			writeSave(w, err)
			return
		}
		if affected, err := result.RowsAffected(); err != nil || affected != 1 {
			if err != nil {
				writeSave(w, err)
			} else {
				fail(w, http.StatusNotFound, "طاقه موردنظر پیدا نشد")
			}
			return
		}
		if err := a.rebuildConsumptionTx(tx, machine, shom); err != nil {
			writeSave(w, err)
			return
		}
		writeSave(w, tx.Commit())
		return
	}
	w.WriteHeader(http.StatusNotFound)
}


func (a *app) resetCycle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	session, ok := a.currentSession(r)
	if !ok {
		fail(w, http.StatusUnauthorized, "نشست شما معتبر نیست. دوباره وارد شوید.")
		return
	}
	if !strings.EqualFold(strings.TrimSpace(session.Role), "admin") {
		fail(w, http.StatusForbidden, "پاک‌سازی سیکل فقط برای مدیر سامانه مجاز است")
		return
	}
	// This endpoint historically cleared only a subset of the operational
	// ledger. It left related yarn issues, beam history, waste, invoices and
	// loading records behind, so even an atomic delete could corrupt lineage.
	// Keep the API closed until a complete, recoverable maintenance workflow
	// with tenant-scoped backup, reconciliation and explicit release controls
	// has been designed and validated.
	fail(w, http.StatusGone, "پاک‌سازی کلی سیکل تولید فعلاً غیرفعال است؛ برای حفظ سوابق مواد، تولید، فاکتور و بارگیری، این عملیات تا طراحی و آزمون مسیر آرشیو و بازیابی کامل قابل اجرا نیست.")
}

type warperExitMovement struct {
	ID          int64
	Warper      string
	Owner       string
	Hambaft     string
	Yarn        string
	Destination string
	Weight      float64
}

func (a *app) readWarperExitTx(tx *sql.Tx, id int64) (warperExitMovement, error) {
	var item warperExitMovement
	err := txQueryRow(a.dialect, tx, `SELECT id_nakh_khor,COALESCE(moshname_nakh_khor,''),COALESCE(owner_mosh_nakh_khor,''),COALESCE(hambaft_nakh_khor,''),COALESCE(nakh_name_nakh_khor,''),COALESCE(destination_type_nakh_khor,'warper'),ABS(COALESCE(w_vor_nakh_khor,0)) FROM nakh_khor WHERE id_nakh_khor=?`, id).Scan(
		&item.ID, &item.Warper, &item.Owner, &item.Hambaft, &item.Yarn, &item.Destination, &item.Weight,
	)
	return item, err
}

// ensureWarperExitPreservesReturnsTx prevents deleting or changing a yarn exit
// after a beam (chelle) has already been registered against that warper/yarn.
// Legacy exits without owner_mosh retain the existing fallback semantics.
func (a *app) ensureWarperExitPreservesReturnsTx(tx *sql.Tx, old warperExitMovement, replacement *warperExitMovement) error {
	if old.Destination != "" && old.Destination != "warper" {
		return nil
	}
	owners, err := tx.Query(rebind(a.dialect, `SELECT DISTINCT COALESCE(mosh_chelle,'') FROM chelle
		WHERE pich_chelle=? AND hambaft_chelle=? AND nakh_chelle=?`), old.Warper, old.Hambaft, old.Yarn)
	if err != nil {
		return err
	}
	ownerNames := []string{}
	for owners.Next() {
		var owner string
		if err := owners.Scan(&owner); err != nil {
			owners.Close()
			return err
		}
		ownerNames = append(ownerNames, owner)
	}
	if err := owners.Err(); err != nil {
		owners.Close()
		return err
	}
	if err := owners.Close(); err != nil {
		return err
	}
	for _, owner := range ownerNames {
		var sent, returned float64
		if err := txQueryRow(a.dialect, tx, `SELECT COALESCE(SUM(ABS(w_vor_nakh_khor)),0) FROM nakh_khor
			WHERE moshname_nakh_khor=? AND hambaft_nakh_khor=? AND nakh_name_nakh_khor=?
			AND COALESCE(destination_type_nakh_khor,'warper')='warper'
			AND (COALESCE(NULLIF(owner_mosh_nakh_khor,''),moshname_nakh_khor)=? OR COALESCE(NULLIF(owner_mosh_nakh_khor,''),moshname_nakh_khor)=moshname_nakh_khor)
			AND id_nakh_khor<>?`, old.Warper, old.Hambaft, old.Yarn, owner, old.ID).Scan(&sent); err != nil {
			return err
		}
		if err := txQueryRow(a.dialect, tx, `SELECT COALESCE(SUM(w_chelle),0) FROM chelle
			WHERE pich_chelle=? AND mosh_chelle=? AND hambaft_chelle=? AND nakh_chelle=?`,
			old.Warper, owner, old.Hambaft, old.Yarn).Scan(&returned); err != nil {
			return err
		}
		if replacement != nil && replacement.Destination == "warper" &&
			replacement.Warper == old.Warper && replacement.Hambaft == old.Hambaft && replacement.Yarn == old.Yarn {
			effectiveOwner := strings.TrimSpace(replacement.Owner)
			if effectiveOwner == "" {
				effectiveOwner = replacement.Warper
			}
			if effectiveOwner == owner || effectiveOwner == replacement.Warper {
				sent += replacement.Weight
			}
		}
		if sent+0.001 < returned {
			return fmt.Errorf("این خروج نخ مبنای ثبت چله‌های برگشتی است؛ مانده خروج پس از این تغییر %.3f کیلوگرم و وزن چله‌های ثبت‌شده %.3f کیلوگرم خواهد بود", sent, returned)
		}
	}
	return nil
}
