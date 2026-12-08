package main

import (
	"database/sql"
	"errors"
	"math"
	"net/http"
)

const salonWeftEpsilon = 0.000001

func salonWeftRollScope(machine string, chelleID int64, shom string) (string, []any) {
	where, args := machineWhere("machin_salon", machine)
	return where + ` AND ((chelle_id_salon>0 AND chelle_id_salon=?) OR
		(COALESCE(chelle_id_salon,0)=0 AND TRIM(shom_chelle_salon)=?))`, append(args, chelleID, shom)
}

const salonWeftRollUsage = `COALESCE(w_salon,0)*COALESCE(pod_percent_salon,50)/100.0`

func salonWeftBalances(machine string, chelleID int64, shom string) (string, []any) {
	whereAlloc, allocArgs := machineWhere("shom_machin_nakh_salon", machine)
	whereRoll, rollArgs := salonWeftRollScope(machine, chelleID, shom)
	args := append(append(allocArgs, chelleID, shom), rollArgs...)
	query := `WITH allocated AS (
		SELECT TRIM(ham_nakh_salon) AS hambaft, COALESCE(MAX(nakh_name_nakh_salon),'') AS yarn,
			COALESCE(MAX(mosh_name_nakh_salon),'') AS owner, COALESCE(SUM(w_nakh_salon),0) AS kg,
			MAX(id_nakh_salon) AS last_entry
		FROM nakh_salon WHERE ` + whereAlloc + `
			AND ((chelle_id_nakh_salon>0 AND chelle_id_nakh_salon=?) OR
				(COALESCE(chelle_id_nakh_salon,0)=0 AND TRIM(shom_chelle_nakh_salon)=?))
			AND TRIM(COALESCE(ham_nakh_salon,''))<>''
		GROUP BY TRIM(ham_nakh_salon)
	), woven AS (
		SELECT TRIM(ham_pod_salon) AS hambaft, SUM(` + salonWeftRollUsage + `) AS kg
		FROM salon WHERE ` + whereRoll + `
		GROUP BY TRIM(ham_pod_salon)
	), balances AS (
		SELECT allocated.hambaft, yarn, owner, allocated.kg-COALESCE(woven.kg,0) AS balance, last_entry
		FROM allocated LEFT JOIN woven ON woven.hambaft=allocated.hambaft
	) `
	return query, args
}

func (a *app) writeSalonPodOptions(w http.ResponseWriter, machine string, chelleID int64, shom string) {
	query, args := salonWeftBalances(machine, chelleID, shom)
	rows, err := a.query(query+`SELECT hambaft,yarn,owner,balance FROM balances
		WHERE balance>? ORDER BY last_entry DESC LIMIT 2`, append(args, salonWeftEpsilon)...)
	if err != nil {
		fail(w, http.StatusInternalServerError, "خواندن مانده هم‌بافت‌های پود انجام نشد")
		return
	}
	defer rows.Close()
	items := []record{}
	for rows.Next() {
		var hambaft, yarn, owner string
		var balance float64
		if err := rows.Scan(&hambaft, &yarn, &owner, &balance); err != nil {
			fail(w, http.StatusInternalServerError, "خواندن مانده هم‌بافت‌های پود انجام نشد")
			return
		}
		items = append(items, record{"hambaft": hambaft, "yarn": yarn, "owner": owner, "balance": balance})
	}
	if rows.Err() != nil {
		fail(w, http.StatusInternalServerError, "خواندن مانده هم‌بافت‌های پود انجام نشد")
		return
	}
	writeJSON(w, record{"success": true, "items": items})
}

func (a *app) checkSalonWeftTx(tx *sql.Tx, machine string, chelleID int64, shom, hambaft string, rollID int64, required float64) (bool, float64, error) {
	query, args := salonWeftBalances(machine, chelleID, shom)
	var balance float64
	err := txQueryRow(a.dialect, tx, query+`SELECT balance FROM balances WHERE hambaft=?`, append(args, hambaft)...).Scan(&balance)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, 0, err
	}
	available := math.Max(balance, 0)
	if rollID > 0 {
		where, rollArgs := salonWeftRollScope(machine, chelleID, shom)
		var previous float64
		err := txQueryRow(a.dialect, tx, `SELECT `+salonWeftRollUsage+` FROM salon WHERE `+where+
			` AND id_salon=? AND TRIM(ham_pod_salon)=?`, append(rollArgs, rollID, hambaft)...).Scan(&previous)
		if err == nil {
			available += previous
			return required <= available+salonWeftEpsilon, available, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return false, 0, err
		}
	}
	return available > salonWeftEpsilon && required <= available+salonWeftEpsilon, available, nil
}
