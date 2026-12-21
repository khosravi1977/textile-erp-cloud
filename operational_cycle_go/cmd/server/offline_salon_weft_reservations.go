package main

import (
	"database/sql"
	"errors"
	"math"
	"strings"
)

// salonWeftLocks is the sum of weft kilograms reserved for offline rolls in
// one machine/chelle scope, grouped by weft hambaft.
type salonWeftLocks struct {
	ByHambaft map[string]float64
	Total     float64
}

func (locks salonWeftLocks) forBatch(hambaft string) float64 {
	if locks.ByHambaft == nil {
		return 0
	}
	return locks.ByHambaft[strings.TrimSpace(hambaft)]
}

func (a *app) salonWeftLockRows(tx *sql.Tx, query string, args ...any) (*sql.Rows, error) {
	if tx != nil {
		return tx.Query(rebind(a.dialect, query), args...)
	}
	return a.query(query, args...)
}

// readSalonWeftLocks returns active offline reservations for a scope. When
// excludeDeviceID is set, that device's own reservation is omitted so a
// bootstrap refresh can replace its hold without treating the old hold as
// someone else's.
func (a *app) readSalonWeftLocks(tx *sql.Tx, machine string, chelleID int64, shom, excludeDeviceID string) (salonWeftLocks, error) {
	locks := salonWeftLocks{ByHambaft: map[string]float64{}}
	machine = normalizeStoredMachine(machine)
	if machine == "" {
		return locks, nil
	}
	where, whereArgs := machineWhere("machine", machine)
	query := `SELECT TRIM(COALESCE(hambaft,'')), COALESCE(SUM(locked_kg),0)
		FROM offline_weft_reservations WHERE ` + where + `
		AND (chelle_id=? OR (chelle_id=0 AND TRIM(COALESCE(shom_chelle,''))=?))`
	args := append(append([]any{}, whereArgs...), chelleID, strings.TrimSpace(shom))
	if excludeDeviceID != "" {
		query += ` AND device_id<>?`
		args = append(args, excludeDeviceID)
	}
	query += ` GROUP BY TRIM(COALESCE(hambaft,''))`
	rows, err := a.salonWeftLockRows(tx, query, args...)
	if err != nil {
		return locks, err
	}
	defer rows.Close()
	for rows.Next() {
		var hambaft string
		var kg float64
		if err := rows.Scan(&hambaft, &kg); err != nil {
			return locks, err
		}
		hambaft = strings.TrimSpace(hambaft)
		if hambaft == "" || kg <= salonWeftEpsilon {
			continue
		}
		locks.ByHambaft[hambaft] += kg
		locks.Total += kg
	}
	return locks, rows.Err()
}

func (a *app) readSalonWeftLocksForDevice(tx *sql.Tx, deviceID, machine string, chelleID int64, shom string) (salonWeftLocks, error) {
	locks := salonWeftLocks{ByHambaft: map[string]float64{}}
	if strings.TrimSpace(deviceID) == "" {
		return locks, nil
	}
	machine = normalizeStoredMachine(machine)
	if machine == "" {
		return locks, nil
	}
	where, whereArgs := machineWhere("machine", machine)
	query := `SELECT TRIM(COALESCE(hambaft,'')), COALESCE(SUM(locked_kg),0)
		FROM offline_weft_reservations WHERE device_id=? AND ` + where + `
		AND (chelle_id=? OR (chelle_id=0 AND TRIM(COALESCE(shom_chelle,''))=?))
		GROUP BY TRIM(COALESCE(hambaft,''))`
	args := append(append([]any{strings.TrimSpace(deviceID)}, whereArgs...), chelleID, strings.TrimSpace(shom))
	rows, err := a.salonWeftLockRows(tx, query, args...)
	if err != nil {
		return locks, err
	}
	defer rows.Close()
	for rows.Next() {
		var hambaft string
		var kg float64
		if err := rows.Scan(&hambaft, &kg); err != nil {
			return locks, err
		}
		hambaft = strings.TrimSpace(hambaft)
		if hambaft == "" || kg <= salonWeftEpsilon {
			continue
		}
		locks.ByHambaft[hambaft] += kg
		locks.Total += kg
	}
	return locks, rows.Err()
}

// offlineReserveWeftSnapshot locks the weft that the offline device is about
// to see. The device's previous reservation is replaced in the same
// transaction so a refresh never double-locks stock. The reservation is
// apportioned after other devices' holds and capped by the same batch and
// aggregate balances the snapshot exposes.
func (a *app) offlineReserveWeftSnapshot(snapshot *offlineSnapshot, deviceID string) error {
	deviceID = strings.TrimSpace(deviceID)
	if deviceID == "" {
		return nil
	}
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := a.lockSalonMaterials(tx); err != nil {
		return err
	}
	now := offlineNow()
	if _, err := txExec(a.dialect, tx, `DELETE FROM offline_weft_reservations WHERE device_id=?`, deviceID); err != nil {
		return err
	}
	for i := range snapshot.Chelles {
		chelle := &snapshot.Chelles[i]
		if chelle.ChelleID <= 0 {
			continue
		}
		machine := normalizeStoredMachine(chelle.Machine)
		shom := strings.TrimSpace(chelle.ShomChelle)
		if machine == "" {
			continue
		}
		stock, err := a.readSalonMaterialStock(tx, machine, chelle.ChelleID, shom)
		if err != nil {
			return err
		}
		other, err := a.readSalonWeftLocks(tx, machine, chelle.ChelleID, shom, deviceID)
		if err != nil {
			return err
		}
		remaining := math.Max(0, stock.weftBalance()-other.Total)
		query, args := salonWeftBalances(machine, chelle.ChelleID, shom)
		rows, err := a.salonWeftLockRows(tx, query+`SELECT hambaft,yarn,owner,balance FROM balances
			WHERE hambaft<>'' AND (balance>? OR balance<?)
			ORDER BY (balance>?) DESC, last_entry DESC`,
			append(args, salonWeftEpsilon, -salonWeftEpsilon, salonWeftEpsilon)...)
		if err != nil {
			return err
		}
		options := []offlinePodOption{}
		type pendingReservation struct {
			hambaft string
			kg      float64
		}
		pending := []pendingReservation{}
		reservedTotal := 0.0
		for rows.Next() {
			var hambaft, yarn, owner string
			var balance float64
			if err := rows.Scan(&hambaft, &yarn, &owner, &balance); err != nil {
				_ = rows.Close()
				return err
			}
			hambaft = strings.TrimSpace(hambaft)
			if balance > salonWeftEpsilon {
				capacity := math.Max(0, balance-other.forBatch(hambaft))
				reserved := math.Min(capacity, remaining)
				if reserved < 0 || reserved <= salonWeftEpsilon {
					reserved = 0
				} else {
					remaining -= reserved
					reservedTotal += reserved
					pending = append(pending, pendingReservation{hambaft: hambaft, kg: reserved})
				}
				options = append(options, offlinePodOption{
					Hambaft: hambaft, Yarn: yarn, Owner: owner,
					Balance: roundKilogram(reserved), Available: roundKilogram(reserved),
					Selectable: reserved > salonWeftEpsilon,
				})
				continue
			}
			options = append(options, offlinePodOption{
				Hambaft: hambaft, Yarn: yarn, Owner: owner,
				Balance: roundKilogram(balance), Available: 0, Selectable: false,
			})
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}
		for _, item := range pending {
			if _, err := txExec(a.dialect, tx, `INSERT INTO offline_weft_reservations
				(device_id, machine, chelle_id, shom_chelle, hambaft, locked_kg, created_at, updated_at)
				VALUES (?,?,?,?,?,?,?,?)`,
				deviceID, machine, chelle.ChelleID, shom, item.hambaft, item.kg, now, now); err != nil {
				return err
			}
		}
		chelle.PodOptions = options
		chelle.WarpBalance = roundKilogram(stock.warpBalance)
		chelle.WeftBalance = roundKilogram(reservedTotal)
		chelle.WeftShortage = roundKilogram(stock.weftShortage)
	}
	return tx.Commit()
}

// decrementOfflineWeftLock releases the consumed portion of a device's hold
// after an offline roll commits. Unused reserved stock stays locked for the
// device's remaining offline rolls.
func (a *app) decrementOfflineWeftLock(tx *sql.Tx, deviceID, machine string, chelleID int64, shom, hambaft string, used float64) error {
	deviceID = strings.TrimSpace(deviceID)
	machine = normalizeStoredMachine(machine)
	hambaft = strings.TrimSpace(hambaft)
	if deviceID == "" || machine == "" || hambaft == "" || used <= salonWeftEpsilon {
		return nil
	}
	where, whereArgs := machineWhere("machine", machine)
	query := `SELECT COALESCE(SUM(locked_kg),0) FROM offline_weft_reservations
		WHERE device_id=? AND ` + where + `
		AND (chelle_id=? OR (chelle_id=0 AND TRIM(COALESCE(shom_chelle,''))=?))
		AND TRIM(COALESCE(hambaft,''))=?`
	args := append(append(append([]any{deviceID}, whereArgs...), chelleID, strings.TrimSpace(shom)), hambaft)
	var current float64
	if err := txQueryRow(a.dialect, tx, query, args...).Scan(&current); err != nil {
		return err
	}
	if current <= salonWeftEpsilon {
		return nil
	}
	remaining := current - used
	if remaining <= salonWeftEpsilon {
		_, err := txExec(a.dialect, tx, `DELETE FROM offline_weft_reservations
			WHERE device_id=? AND `+where+`
			AND (chelle_id=? OR (chelle_id=0 AND TRIM(COALESCE(shom_chelle,''))=?))
			AND TRIM(COALESCE(hambaft,''))=?`, args...)
		return err
	}
	args = make([]any, 0, 8+len(whereArgs))
	args = append(args, remaining, offlineNow(), deviceID)
	args = append(args, whereArgs...)
	args = append(args, chelleID, strings.TrimSpace(shom), hambaft)
	_, err := txExec(a.dialect, tx, `UPDATE offline_weft_reservations SET locked_kg=?, updated_at=?
		WHERE device_id=? AND `+where+`
		AND (chelle_id=? OR (chelle_id=0 AND TRIM(COALESCE(shom_chelle,''))=?))
		AND TRIM(COALESCE(hambaft,''))=?`, args...)
	return err
}

// checkOfflineSalonWeftTx validates an offline sync against the device's own
// reservation plus any genuinely unreserved stock, never against quantities
// reserved for another offline device. With no reservations it keeps the
// original physical-balance check.
func (a *app) checkOfflineSalonWeftTx(tx *sql.Tx, stock salonMaterialStock, deviceID, machine string, chelleID int64, shom, hambaft string, required float64) (bool, float64, error) {
	allLocks, err := a.readSalonWeftLocks(tx, machine, chelleID, shom, "")
	if err != nil {
		return false, 0, err
	}
	if allLocks.Total <= salonWeftEpsilon {
		return a.checkSalonWeftTx(tx, machine, chelleID, shom, hambaft, 0, required)
	}
	ownLocks, err := a.readSalonWeftLocksForDevice(tx, deviceID, machine, chelleID, shom)
	if err != nil {
		return false, 0, err
	}
	query, args := salonWeftBalances(machine, chelleID, shom)
	var balance float64
	err = txQueryRow(a.dialect, tx, query+`SELECT balance FROM balances WHERE hambaft=?`, append(args, hambaft)...).Scan(&balance)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, 0, err
	}
	otherTotal := math.Max(0, allLocks.Total-ownLocks.Total)
	otherBatch := math.Max(0, allLocks.forBatch(hambaft)-ownLocks.forBatch(hambaft))
	batchAvail := math.Max(0, balance-otherBatch)
	totalAvail := math.Max(0, stock.weftBalance()-otherTotal)
	available := math.Min(batchAvail, totalAvail)
	return available > salonWeftEpsilon && required <= available+salonWeightToleranceKg, available, nil
}

// checkMachineWeftLocksTx verifies that every offline reservation on a machine
// is still backed by physical weft after an online change involving existing
// rolls (for example reapplying a machine formula to historical rolls).
func (a *app) checkMachineWeftLocksTx(tx *sql.Tx, machine string) (bool, error) {
	machine = normalizeStoredMachine(machine)
	if machine == "" {
		return false, nil
	}
	where, args := machineWhere("machine", machine)
	rows, err := tx.Query(rebind(a.dialect, `SELECT DISTINCT chelle_id, TRIM(COALESCE(shom_chelle,''))
		FROM offline_weft_reservations WHERE `+where), args...)
	if err != nil {
		return false, err
	}
	type weftScope struct {
		chelleID int64
		shom     string
	}
	scopes := []weftScope{}
	for rows.Next() {
		var scope weftScope
		if err := rows.Scan(&scope.chelleID, &scope.shom); err != nil {
			_ = rows.Close()
			return false, err
		}
		scopes = append(scopes, scope)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return false, err
	}
	if err := rows.Close(); err != nil {
		return false, err
	}
	for _, scope := range scopes {
		locks, err := a.readSalonWeftLocks(tx, machine, scope.chelleID, scope.shom, "")
		if err != nil {
			return false, err
		}
		if locks.Total <= salonWeftEpsilon {
			continue
		}
		stock, err := a.readSalonMaterialStock(tx, machine, scope.chelleID, scope.shom)
		if err != nil {
			return false, err
		}
		if stock.weftBalance() < locks.Total-salonWeightToleranceKg {
			return true, nil
		}
		query, queryArgs := salonWeftBalances(machine, scope.chelleID, scope.shom)
		for hambaft, locked := range locks.ByHambaft {
			if locked <= salonWeftEpsilon {
				continue
			}
			var batch float64
			err := txQueryRow(a.dialect, tx, query+`SELECT balance FROM balances WHERE hambaft=?`,
				append(queryArgs, hambaft)...).Scan(&batch)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return false, err
			}
			if batch+salonWeightToleranceKg < locked {
				return true, nil
			}
		}
	}
	return false, nil
}

// checkOnlineWeftLocks verifies that an online weft reduction leaves every
// active offline reservation backed by physical weft balance. Used by online
// waste entry where consumption is aggregate rather than per hambaft.
func (a *app) checkOnlineWeftLocks(tx *sql.Tx, machine string, chelleID int64, shom string, after salonMaterialStock) (bool, float64, error) {
	locks, err := a.readSalonWeftLocks(tx, machine, chelleID, shom, "")
	if err != nil {
		return false, 0, err
	}
	if locks.Total <= salonWeftEpsilon {
		return false, locks.Total, nil
	}
	return after.weftBalance() < locks.Total-salonWeightToleranceKg, locks.Total, nil
}
