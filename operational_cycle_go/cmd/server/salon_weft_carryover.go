package main

import (
	"errors"
	"math"
	"net/http"
	"strings"
)

func (a *app) podCarryoverInfo(w http.ResponseWriter, machine, oldChelle string) {
	machine = normalizeStoredMachine(machine)
	oldChelle = strings.TrimSpace(oldChelle)
	oldID, err := a.carryoverChelleID(nil, oldChelle)
	if err != nil {
		fail(w, http.StatusBadRequest, "چله قبلی معتبر نیست")
		return
	}
	stock, err := a.readSalonMaterialStock(nil, machine, oldID, oldChelle)
	if err != nil {
		writeSave(w, err)
		return
	}
	locks, err := a.readSalonWeftLocks(nil, machine, oldID, oldChelle, "")
	if err != nil {
		writeSave(w, err)
		return
	}
	writeJSON(w, record{"success": true, "machine": machine, "old_chelle": oldChelle, "leftover_pod": math.Max(0, stock.weftBalance()-locks.Total)})
}

func (a *app) podCarryover(w http.ResponseWriter, r *http.Request) {
	var p struct {
		Machine   string `json:"machine"`
		OldChelle string `json:"old_chelle"`
		NewChelle string `json:"new_chelle"`
		Action    string `json:"action"`
	}
	if !decode(w, r, &p) {
		return
	}
	p.Machine = normalizeStoredMachine(p.Machine)
	p.OldChelle = strings.TrimSpace(p.OldChelle)
	p.NewChelle = strings.TrimSpace(p.NewChelle)
	if p.Machine == "" || p.OldChelle == "" || (p.Action != "assign_new" && p.Action != "return_inventory") {
		fail(w, http.StatusBadRequest, "اطلاعات انتقال پود کامل نیست")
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
	oldID, err := a.carryoverChelleID(tx, p.OldChelle)
	if err != nil {
		fail(w, http.StatusBadRequest, "چله قبلی معتبر نیست")
		return
	}
	var newID int64
	if p.Action == "assign_new" {
		scope, args := machineWhere("machin_chelle", p.Machine)
		err := a.materialRow(tx, `SELECT id_chelle FROM chelle WHERE TRIM(shom_chelle)=? AND `+scope,
			append([]any{p.NewChelle}, args...)...).Scan(&newID)
		if err != nil || newID == oldID {
			fail(w, http.StatusBadRequest, "چله مقصد باید چله دیگری روی همین ماشین باشد")
			return
		}
	}
	batches, err := a.carryoverBatches(tx, p.Machine, oldID, p.OldChelle)
	if errors.Is(err, errAmbiguousWeftCarryover) {
		fail(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		writeSave(w, err)
		return
	}
	var moved float64
	for _, batch := range batches {
		insert := func(weight float64, shom string, chelleID int64, direction string) error {
			_, err := txExec(a.dialect, tx, `INSERT INTO nakh_salon (tarikh_nakh_salon, shom_machin_nakh_salon, ham_nakh_salon, w_nakh_salon, shom_chelle_nakh_salon, mosh_name_nakh_salon, vor_khor_nakh_salon, nakh_name_nakh_salon, chelle_id_nakh_salon) VALUES (?,?,?,?,?,?,?,?,?)`,
				jalaliToday(), p.Machine, batch.code, weight, shom, batch.owner, direction, batch.yarn, chelleID)
			return err
		}
		if err := insert(-batch.weight, p.OldChelle, oldID, "khoroj"); err != nil {
			writeSave(w, err)
			return
		}
		if newID > 0 {
			if err := insert(batch.weight, p.NewChelle, newID, "vorud"); err != nil {
				writeSave(w, err)
				return
			}
		}
		moved += batch.weight
	}
	if err := tx.Commit(); err != nil {
		writeSave(w, err)
		return
	}
	writeJSON(w, record{"success": true, "leftover_pod": moved})
}
