package main

import (
	"database/sql"
	"errors"
	"math"
	"net/http"
)

const salonWeftEpsilon = 0.000001
const salonWeightToleranceKg = 0.01

func salonWeftRollScope(machine string, chelleID int64, shom string) (string, []any) {
	where, args := machineWhere("machin_salon", machine)
	return where + ` AND ((chelle_id_salon>0 AND chelle_id_salon=?) OR
		(COALESCE(chelle_id_salon,0)=0 AND TRIM(shom_chelle_salon)=?))`, append(args, chelleID, shom)
}

const salonWeftRollUsage = `ROUND(COALESCE(w_salon,0)*COALESCE(pod_percent_salon,50)/100.0*100)/100.0`
const salonWarpRollUsage = `ROUND(COALESCE(w_salon,0)*COALESCE(tar_percent_salon,50)/100.0*100)/100.0`

func salonWeftBalances(machine string, chelleID int64, shom string) (string, []any) {
	whereAlloc, allocArgs := machineWhere("shom_machin_nakh_salon", machine)
	whereRoll, rollArgs := salonWeftRollScope(machine, chelleID, shom)
	args := append(append(allocArgs, chelleID, shom), rollArgs...)
	query := `WITH allocated AS (
		SELECT TRIM(COALESCE(ham_nakh_salon,'')) AS hambaft,
			CASE WHEN COUNT(DISTINCT COALESCE(nakh_name_nakh_salon,''))=1 THEN COALESCE(MAX(nakh_name_nakh_salon),'') ELSE '' END AS yarn,
			CASE WHEN COUNT(DISTINCT COALESCE(mosh_name_nakh_salon,''))=1 THEN COALESCE(MAX(mosh_name_nakh_salon),'') ELSE '' END AS owner,
			COALESCE(SUM(w_nakh_salon),0) AS kg,
			MAX(id_nakh_salon) AS last_entry
		FROM nakh_salon WHERE ` + whereAlloc + `
			AND ((chelle_id_nakh_salon>0 AND chelle_id_nakh_salon=?) OR
				(COALESCE(chelle_id_nakh_salon,0)=0 AND TRIM(shom_chelle_nakh_salon)=?))
		GROUP BY TRIM(COALESCE(ham_nakh_salon,''))
	), woven AS (
		SELECT TRIM(COALESCE(ham_pod_salon,'')) AS hambaft, SUM(` + salonWeftRollUsage + `) AS kg
		FROM salon WHERE ` + whereRoll + `
		GROUP BY TRIM(COALESCE(ham_pod_salon,''))
	), codes AS (
		SELECT hambaft FROM allocated UNION SELECT hambaft FROM woven
	), balances AS (
		SELECT codes.hambaft, COALESCE(yarn,'') AS yarn, COALESCE(owner,'') AS owner,
			COALESCE(allocated.kg,0)-COALESCE(woven.kg,0) AS balance, COALESCE(last_entry,0) AS last_entry
		FROM codes LEFT JOIN allocated ON allocated.hambaft=codes.hambaft LEFT JOIN woven ON woven.hambaft=codes.hambaft
	) `
	return query, args
}

func (a *app) writeSalonPodOptions(w http.ResponseWriter, machine string, chelleID int64, shom string) {
	stock, err := a.readSalonMaterialStock(nil, machine, chelleID, shom)
	if err != nil {
		fail(w, http.StatusInternalServerError, "بررسی مانده پود انجام نشد")
		return
	}
	locks, err := a.readSalonWeftLocks(nil, machine, chelleID, shom, "")
	if err != nil {
		fail(w, http.StatusInternalServerError, "بررسی رزرو پود آفلاین انجام نشد")
		return
	}
	query, args := salonWeftBalances(machine, chelleID, shom)
	rows, err := a.query(query+`SELECT hambaft,yarn,owner,balance FROM balances
		WHERE hambaft<>'' AND (balance>? OR balance<?)
		ORDER BY (balance>?) DESC, last_entry DESC LIMIT 2`, append(args, salonWeftEpsilon, -salonWeftEpsilon, salonWeftEpsilon)...)
	if err != nil {
		fail(w, http.StatusInternalServerError, "خواندن مانده هم‌بافت‌های پود انجام نشد")
		return
	}
	defer rows.Close()
	totalUnreserved := math.Max(0, stock.weftBalance()-locks.Total)
	items := []record{}
	for rows.Next() {
		var hambaft, yarn, owner string
		var balance float64
		if err := rows.Scan(&hambaft, &yarn, &owner, &balance); err != nil {
			fail(w, http.StatusInternalServerError, "خواندن مانده هم‌بافت‌های پود انجام نشد")
			return
		}
		lock := locks.forBatch(hambaft)
		available := math.Max(0, math.Min(balance-lock, totalUnreserved))
		items = append(items, record{
			"hambaft": hambaft, "yarn": yarn, "owner": owner,
			"balance":    roundKilogram(balance),
			"locked":     roundKilogram(math.Min(math.Max(lock, 0), math.Max(balance, 0))),
			"available":  roundKilogram(available),
			"selectable": available > salonWeftEpsilon,
		})
	}
	if rows.Err() != nil {
		fail(w, http.StatusInternalServerError, "خواندن مانده هم‌بافت‌های پود انجام نشد")
		return
	}
	writeJSON(w, record{
		"success":         true,
		"items":           items,
		"weft_balance":    roundKilogram(stock.weftBalance()),
		"weft_locked":     roundKilogram(locks.Total),
		"weft_unreserved": roundKilogram(totalUnreserved),
		"weft_shortage":   roundKilogram(stock.weftShortage),
	})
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
			available = math.Max(balance+previous, previous)
			return required <= available+salonWeightToleranceKg, available, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return false, 0, err
		}
	}
	return available > salonWeftEpsilon && required <= available+salonWeightToleranceKg, available, nil
}

// checkOnlineSalonWeftTx checks a new or edited online roll against the
// unreserved weft only. Quantities reserved for offline devices are treated
// as unavailable until the operator assigns more weft yarn to the machine.
func (a *app) checkOnlineSalonWeftTx(tx *sql.Tx, stock salonMaterialStock, machine string, chelleID int64, shom, hambaft string, rollID int64, required float64) (bool, float64, float64, error) {
	locks, err := a.readSalonWeftLocks(tx, machine, chelleID, shom, "")
	if err != nil {
		return false, 0, 0, err
	}
	query, args := salonWeftBalances(machine, chelleID, shom)
	var balance, previous float64
	err = txQueryRow(a.dialect, tx, query+`SELECT balance FROM balances WHERE hambaft=?`, append(args, hambaft)...).Scan(&balance)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, 0, 0, err
	}
	hasPrevious := false
	if rollID > 0 {
		where, rollArgs := salonWeftRollScope(machine, chelleID, shom)
		err = txQueryRow(a.dialect, tx, `SELECT `+salonWeftRollUsage+` FROM salon WHERE `+where+
			` AND id_salon=? AND TRIM(ham_pod_salon)=?`, append(rollArgs, rollID, hambaft)...).Scan(&previous)
		if err == nil {
			hasPrevious = true
		} else if !errors.Is(err, sql.ErrNoRows) {
			return false, 0, 0, err
		}
	}
	if locks.Total <= salonWeftEpsilon {
		available := math.Max(balance, 0)
		if hasPrevious {
			available = math.Max(balance+previous, previous)
			return required <= available+salonWeightToleranceKg, available, 0, nil
		}
		return available > salonWeftEpsilon && required <= available+salonWeightToleranceKg, available, 0, nil
	}
	lockBatch := locks.forBatch(hambaft)
	batchBalance, totalBalance := balance, stock.weftBalance()
	batchAvail := math.Max(0, batchBalance-lockBatch)
	if hasPrevious {
		batchBalance += previous
		totalBalance += previous
		if lockBatch <= salonWeftEpsilon {
			batchAvail = math.Max(math.Max(balance+previous, previous), 0)
		} else {
			batchAvail = math.Max(0, batchBalance-lockBatch)
		}
	}
	totalAvail := math.Max(0, totalBalance-locks.Total)
	available := math.Min(batchAvail, totalAvail)
	if hasPrevious {
		return required <= available+salonWeightToleranceKg, available, locks.Total, nil
	}
	return available > salonWeftEpsilon && required <= available+salonWeightToleranceKg, available, locks.Total, nil
}
