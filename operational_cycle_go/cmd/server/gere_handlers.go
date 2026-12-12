package main

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (a *app) gere(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if r.URL.Query().Get("available") == "1" {
			rows, err := a.query(`SELECT id_chelle, shom_chelle, w_chelle, hambaft_chelle FROM chelle WHERE COALESCE(machin_chelle,'')='' ORDER BY id_chelle DESC`)
			writeRows(w, rows, err, []string{"id", "shom_chelle", "weight", "hambaft"})
			return
		}
		rows, err := a.query(exportListQuery(r, `SELECT g.id_gere, g.tarikh_gere, g.name_gere, g.shom_chelle_gere, g.machin_gere, COALESCE(gr.id_gerezan,0), COALESCE(g.chelle_id_gere,0) FROM gere g LEFT JOIN gerezan gr ON gr.name_gerezan=g.name_gere ORDER BY COALESCE(g.tarikh_gere,'') DESC, g.id_gere DESC LIMIT 200`))
		writeRows(w, rows, err, []string{"id", "tarikh", "name_gere", "shom_chelle", "machine", "gerezan_id", "chelle_id"})
	case http.MethodPost:
		var p struct {
			ID        int64  `json:"id"`
			GerezanID int64  `json:"gerezan_id"`
			ChelleID  int64  `json:"chelle_id"`
			Machine   string `json:"machine"`
		}
		if !decode(w, r, &p) {
			return
		}
		machine, machineErr := canonicalMachineNumber(p.Machine)
		if machineErr != nil {
			fail(w, http.StatusBadRequest, machineErr.Error())
			return
		}
		p.Machine = machine
		gerezan, err := a.nameByID("gerezan", "id_gerezan", "name_gerezan", p.GerezanID)
		if err != nil || p.ChelleID <= 0 || p.Machine == "" || p.ID < 0 {
			fail(w, http.StatusBadRequest, "اطلاعات گره کامل نیست")
			return
		}

		// Beam assignment changes participate in the same tenant-scoped stock
		// lock as yarn allocations and production. Read both the old assignment
		// and the proposed beam only after acquiring that lock.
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

		var shom string
		var oldChelleID int64
		var oldMachine string
		if p.ID > 0 {
			if err := txQueryRow(a.dialect, tx, `SELECT COALESCE(chelle_id_gere,0),COALESCE(machin_gere,'') FROM gere WHERE id_gere=?`, p.ID).Scan(&oldChelleID, &oldMachine); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					fail(w, http.StatusNotFound, "رکورد گره برای ویرایش پیدا نشد")
				} else {
					writeSave(w, err)
				}
				return
			}
			oldMachine = normalizeStoredMachine(oldMachine)
		}

		var assignedMachine string
		if err := txQueryRow(a.dialect, tx, `SELECT shom_chelle,COALESCE(machin_chelle,'') FROM chelle WHERE id_chelle=?`, p.ChelleID).Scan(&shom, &assignedMachine); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				fail(w, http.StatusBadRequest, "چله معتبر نیست")
			} else {
				writeSave(w, err)
			}
			return
		}
		assignedMachine = normalizeStoredMachine(assignedMachine)
		if assignedMachine != "" && assignedMachine != p.Machine && oldChelleID != p.ChelleID {
			fail(w, http.StatusConflict, "این چله هم‌اکنون روی ماشین دیگری فعال است")
			return
		}

		// A used beam cannot be reassigned to another machine because the
		// machine/beam identity is part of every downstream material movement.
		if p.ID > 0 && oldChelleID == p.ChelleID && oldMachine != "" && oldMachine != p.Machine {
			var downstreamUse bool
			if err := txQueryRow(a.dialect, tx, `SELECT
				EXISTS(SELECT 1 FROM nakh_salon n WHERE n.chelle_id_nakh_salon=? OR (COALESCE(n.chelle_id_nakh_salon,0)=0 AND n.shom_chelle_nakh_salon=?))
				OR EXISTS(SELECT 1 FROM salon s WHERE s.chelle_id_salon=? OR (COALESCE(s.chelle_id_salon,0)=0 AND s.shom_chelle_salon=?))
				OR EXISTS(SELECT 1 FROM production_waste w WHERE w.chelle_id_waste=? OR (COALESCE(w.chelle_id_waste,0)=0 AND w.shom_chelle=?))
				OR EXISTS(SELECT 1 FROM empty_beam_out e WHERE e.chelle_id_at_exit=?)`,
				p.ChelleID, shom, p.ChelleID, shom, p.ChelleID, shom, p.ChelleID).Scan(&downstreamUse); err != nil {
				writeSave(w, err)
				return
			}
			if downstreamUse {
				fail(w, http.StatusConflict, "چله‌ای که در گردش نخ، تولید، ضایعات یا سابقه نورد استفاده شده است، به ماشین دیگری منتقل نمی‌شود")
				return
			}
		}

		var result sql.Result
		if p.ID > 0 {
			if oldChelleID > 0 && oldChelleID != p.ChelleID {
				if _, err = txExec(a.dialect, tx, `UPDATE chelle SET machin_chelle='' WHERE id_chelle=? AND COALESCE(machin_chelle,'')=?`, oldChelleID, oldMachine); err != nil {
					writeSave(w, err)
					return
				}
			}
			result, err = txExec(a.dialect, tx, `UPDATE gere SET name_gere=?, shom_chelle_gere=?, machin_gere=?, tarikh_gere=?, chelle_id_gere=? WHERE id_gere=?`, gerezan, shom, p.Machine, jalaliToday(), p.ChelleID, p.ID)
		} else {
			result, err = txExec(a.dialect, tx, `INSERT INTO gere (name_gere, shom_chelle_gere, machin_gere, tarikh_gere, chelle_id_gere) VALUES (?,?,?,?,?)`, gerezan, shom, p.Machine, jalaliToday(), p.ChelleID)
		}
		if err != nil {
			writeSave(w, err)
			return
		}
		if p.ID > 0 {
			if affected, err := result.RowsAffected(); err != nil || affected != 1 {
				if err != nil {
					writeSave(w, err)
				} else {
					fail(w, http.StatusNotFound, "رکورد گره برای ویرایش پیدا نشد")
				}
				return
			}
		}
		if oldMachine != "" && oldMachine != p.Machine {
			if err := a.activateLatestChelleForMachineTx(tx, oldMachine, 0); err != nil {
				writeSave(w, err)
				return
			}
		}
		if err := a.activateLatestChelleForMachineTx(tx, p.Machine, p.ChelleID); err != nil {
			writeSave(w, err)
			return
		}
		if _, err := txExec(a.dialect, tx, `UPDATE chelle_formul SET machine=?,shom_chelle=?,updated_at=? WHERE chelle_id=?`, p.Machine, shom, time.Now().UTC().Format(time.RFC3339Nano), p.ChelleID); err != nil {
			writeSave(w, err)
			return
		}
		writeSave(w, tx.Commit())
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (a *app) gereByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		w.Header().Set("Allow", http.MethodDelete)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	id, parseErr := strconv.ParseInt(pathLast(r.URL.Path), 10, 64)
	if parseErr != nil || id <= 0 {
		fail(w, http.StatusBadRequest, "شناسه گره معتبر نیست")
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
	var chelleID int64
	if err := txQueryRow(a.dialect, tx, `SELECT COALESCE(machin_gere,''),COALESCE(shom_chelle_gere,''),COALESCE(chelle_id_gere,0) FROM gere WHERE id_gere=?`, id).Scan(&machine, &shom, &chelleID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			fail(w, http.StatusNotFound, "رکورد گره پیدا نشد")
		} else {
			writeSave(w, err)
		}
		return
	}
	var referenced bool
	if err := txQueryRow(a.dialect, tx, `SELECT
		EXISTS(SELECT 1 FROM salon s WHERE (COALESCE(?,0)>0 AND s.chelle_id_salon=?) OR (COALESCE(?,0)=0 AND s.shom_chelle_salon=?))
		OR EXISTS(SELECT 1 FROM nakh_salon n WHERE (COALESCE(?,0)>0 AND n.chelle_id_nakh_salon=?) OR (COALESCE(?,0)=0 AND n.shom_chelle_nakh_salon=?))
		OR EXISTS(SELECT 1 FROM production_waste w WHERE (COALESCE(?,0)>0 AND w.chelle_id_waste=?) OR (COALESCE(?,0)=0 AND w.shom_chelle=?))`,
		chelleID, chelleID, chelleID, shom,
		chelleID, chelleID, chelleID, shom,
		chelleID, chelleID, chelleID, shom).Scan(&referenced); err != nil {
		writeSave(w, err)
		return
	}
	if referenced {
		fail(w, http.StatusConflict, "این تخصیص چله به ماشین دارای گردش نخ، تولید یا ضایعات ثبت‌شده است و قابل حذف نیست")
		return
	}
	result, err := txExec(a.dialect, tx, `DELETE FROM gere WHERE id_gere=?`, id)
	if err != nil {
		writeSave(w, err)
		return
	}
	if affected, err := result.RowsAffected(); err != nil || affected != 1 {
		if err != nil {
			writeSave(w, err)
		} else {
			fail(w, http.StatusNotFound, "رکورد گره پیدا نشد")
		}
		return
	}
	if err := a.activateLatestChelleForMachineTx(tx, machine, 0); err != nil {
		writeSave(w, err)
		return
	}
	writeSave(w, tx.Commit())
}
