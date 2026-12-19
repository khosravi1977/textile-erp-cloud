package main

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
)

type salonMaterialStock struct {
	warpBalance, warpUsed            float64
	weftPositive, weftShortage       float64
	warpWaste, weftWaste, mixedWaste float64
	mixedWeftCharge                  float64
}

func (stock salonMaterialStock) weftBalance() float64 {
	return stock.weftPositive - stock.weftWaste - stock.mixedWeftCharge
}

func (a *app) lockSalonMaterials(tx *sql.Tx) error {
	if a.dialect != "postgres" {
		return nil
	}
	_, err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtext(current_schema()), 18370)`)
	return err
}

func (a *app) materialRow(tx *sql.Tx, query string, args ...any) *sql.Row {
	if tx != nil {
		return txQueryRow(a.dialect, tx, query, args...)
	}
	return a.queryRow(query, args...)
}

func (a *app) salonWarpUsage(tx *sql.Tx, machine string, chelleID int64, shom string) (used, waste float64, err error) {
	rollMachine, rollArgs := machineWhere("machin_salon", machine)
	wasteMachine, wasteArgs := machineWhere("machine", machine)
	err = a.materialRow(tx, `SELECT COALESCE(SUM(`+salonWarpRollUsage+`),0)
		FROM salon WHERE chelle_id_salon=? OR (COALESCE(chelle_id_salon,0)=0 AND `+rollMachine+` AND TRIM(shom_chelle_salon)=?)`,
		append(append([]any{chelleID}, rollArgs...), shom)...).Scan(&used)
	if err != nil {
		return
	}
	err = a.materialRow(tx, `SELECT COALESCE(SUM(weight),0) FROM production_waste WHERE waste_type='tar'
		AND (chelle_id_waste=? OR (COALESCE(chelle_id_waste,0)=0 AND `+wasteMachine+` AND TRIM(shom_chelle)=?))`,
		append(append([]any{chelleID}, wasteArgs...), shom)...).Scan(&waste)
	return
}

func (a *app) readSalonMaterialStock(tx *sql.Tx, machine string, chelleID int64, shom string) (salonMaterialStock, error) {
	var stock salonMaterialStock
	var initial, wovenWarp, wovenWeft float64
	if err := a.materialRow(tx, `SELECT COALESCE(w_chelle,0) FROM chelle WHERE id_chelle=?`, chelleID).Scan(&initial); err != nil {
		return stock, err
	}
	var err error
	stock.warpUsed, stock.warpWaste, err = a.salonWarpUsage(tx, machine, chelleID, shom)
	if err != nil {
		return stock, err
	}
	query, args := salonWeftBalances(machine, chelleID, shom)
	if err := a.materialRow(tx, query+`SELECT
		COALESCE(SUM(CASE WHEN balance>0 AND hambaft<>'' THEN balance ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN balance<0 THEN -balance ELSE 0 END),0) FROM balances`, args...).
		Scan(&stock.weftPositive, &stock.weftShortage); err != nil {
		return stock, err
	}
	where, rollArgs := salonWeftRollScope(machine, chelleID, shom)
	if err := a.materialRow(tx, `SELECT COALESCE(SUM(`+salonWarpRollUsage+`),0),
		COALESCE(SUM(`+salonWeftRollUsage+`),0) FROM salon WHERE `+where, rollArgs...).Scan(&wovenWarp, &wovenWeft); err != nil {
		return stock, err
	}
	where, args = machineWhere("machine", machine)
	if err := a.materialRow(tx, `SELECT COALESCE(SUM(CASE WHEN waste_type='pod' THEN weight ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN waste_type NOT IN ('tar','pod') THEN weight ELSE 0 END),0)
		FROM production_waste WHERE `+where+` AND (chelle_id_waste=? OR (COALESCE(chelle_id_waste,0)=0 AND TRIM(shom_chelle)=?))`,
		append(args, chelleID, shom)...).Scan(&stock.weftWaste, &stock.mixedWaste); err != nil {
		return stock, err
	}
	stock.mixedWeftCharge = stock.mixedWaste / 2
	if total := wovenWarp + wovenWeft; total > 0 {
		stock.mixedWeftCharge = stock.mixedWaste * wovenWeft / total
	}
	stock.warpBalance = initial - stock.warpUsed - stock.warpWaste - (stock.mixedWaste - stock.mixedWeftCharge)
	return stock, nil
}

func (stock salonMaterialStock) rollConflict(after salonMaterialStock) string {
	if after.warpBalance < math.Min(0, stock.warpBalance)-salonWeightToleranceKg {
		return fmt.Sprintf("مانده تار این چله کافی نیست؛ پیش از ثبت، وزن چله و مصرف قبلی را بررسی کنید. مانده تار %.3f کیلوگرم", math.Max(stock.warpBalance, 0))
	}
	if after.weftBalance() < math.Min(0, stock.weftBalance())-salonWeightToleranceKg {
		return fmt.Sprintf("مانده پود روی ماشین پس از کسر ضایعات ثبت‌شده کافی نیست؛ مانده %.3f کیلوگرم", math.Max(stock.weftBalance(), 0))
	}
	return ""
}

type hallStockKey struct {
	machine, shom, code string
	chelleID            int64
}

func (a *app) readHallStockEntry(tx *sql.Tx, id int64) (hallStockKey, float64, error) {
	var key hallStockKey
	var weight float64
	err := a.materialRow(tx, `SELECT COALESCE(shom_machin_nakh_salon,''),TRIM(COALESCE(shom_chelle_nakh_salon,'')),
		TRIM(COALESCE(ham_nakh_salon,'')),
		COALESCE(chelle_id_nakh_salon,0),COALESCE(w_nakh_salon,0) FROM nakh_salon WHERE id_nakh_salon=?`, id).
		Scan(&key.machine, &key.shom, &key.code, &key.chelleID, &weight)
	key.machine = normalizeStoredMachine(key.machine)
	if err == nil && key.chelleID == 0 && key.shom != "" {
		err = a.materialRow(tx, `SELECT COALESCE(MAX(id_chelle),0) FROM chelle WHERE TRIM(shom_chelle)=?`, key.shom).Scan(&key.chelleID)
	}
	return key, weight, err
}

func (key hallStockKey) sameBatch(other hallStockKey) bool {
	return key.machine == other.machine && key.chelleID == other.chelleID &&
		strings.TrimSpace(key.shom) == strings.TrimSpace(other.shom) && key.code == other.code
}

func (a *app) hallReductionConflict(tx *sql.Tx, key hallStockKey, reduction float64) (string, error) {
	if reduction <= salonWeightToleranceKg {
		return "", nil
	}
	if key.chelleID == 0 || key.machine == "" || key.code == "" {
		return "گردش قدیمی نخ به ماشین، چله و هم‌بافت معتبر متصل نیست؛ ابتدا ثبت آن را اصلاح کنید", nil
	}
	query, args := salonWeftBalances(key.machine, key.chelleID, key.shom)
	var batch float64
	if err := a.materialRow(tx, query+`SELECT COALESCE(MAX(balance),0) FROM balances WHERE hambaft=?`,
		append(args, key.code)...).Scan(&batch); err != nil {
		return "", err
	}
	stock, err := a.readSalonMaterialStock(tx, key.machine, key.chelleID, key.shom)
	if err != nil {
		return "", err
	}
	locks, err := a.readSalonWeftLocks(tx, key.machine, key.chelleID, key.shom, "")
	if err != nil {
		return "", err
	}
	available := math.Max(0, math.Min(batch, stock.weftBalance()))
	if locks.Total > salonWeftEpsilon {
		batchAvail := math.Max(0, batch-locks.forBatch(key.code))
		totalAvail := math.Max(0, stock.weftBalance()-locks.Total)
		available = math.Min(batchAvail, totalAvail)
	}
	if reduction > available+salonWeftEpsilon {
		if locks.Total > salonWeftEpsilon {
			return fmt.Sprintf("این تغییر با موجودی رزروشده برای طاقه‌های آفلاین تداخل دارد؛ مانده قابل استفاده آنلاین هم‌بافت %s %.3f کیلوگرم", key.code, available), nil
		}
		return fmt.Sprintf("این تغییر از مانده قابل استفاده هم‌بافت %s بیشتر است؛ مانده %.3f کیلوگرم", key.code, available), nil
	}
	return "", nil
}

func (a *app) hallChangeConflict(tx *sql.Tx, id int64, next hallStockKey, weight float64) (string, error) {
	if id > 0 {
		old, oldWeight, err := a.readHallStockEntry(tx, id)
		if err != nil {
			return "", err
		}
		if old.sameBatch(next) {
			return a.hallReductionConflict(tx, old, oldWeight-weight)
		}
		if message, err := a.hallReductionConflict(tx, old, oldWeight); message != "" || err != nil {
			return message, err
		}
	}
	return a.hallReductionConflict(tx, next, -weight)
}

var errAmbiguousWeftCarryover = errors.New("مانده پود به‌تفکیک هم‌بافت، مالک یا ضایعات مشخص نیست؛ انتقال خودکار انجام نشد")

type carryoverBatch struct {
	code, yarn, owner string
	weight            float64
}

func (a *app) carryoverChelleID(tx *sql.Tx, shom string) (int64, error) {
	var id int64
	err := a.materialRow(tx, `SELECT MIN(id_chelle) FROM chelle WHERE TRIM(shom_chelle)=? HAVING COUNT(*)=1`, shom).Scan(&id)
	return id, err
}

func (a *app) carryoverBatches(tx *sql.Tx, machine string, chelleID int64, shom string) ([]carryoverBatch, error) {
	stock, err := a.readSalonMaterialStock(tx, machine, chelleID, shom)
	if err != nil || stock.weftBalance() <= salonWeftEpsilon {
		return nil, err
	}
	locks, err := a.readSalonWeftLocks(tx, machine, chelleID, shom, "")
	if err != nil {
		return nil, err
	}
	if locks.Total >= stock.weftBalance()-salonWeftEpsilon {
		return nil, nil
	}
	query, args := salonWeftBalances(machine, chelleID, shom)
	rows, err := tx.Query(rebind(a.dialect, query+`SELECT hambaft,yarn,owner,balance FROM balances
		WHERE hambaft<>'' AND balance>? AND last_entry>0`), append(args, salonWeftEpsilon)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var batches []carryoverBatch
	for rows.Next() {
		var batch carryoverBatch
		if err := rows.Scan(&batch.code, &batch.yarn, &batch.owner, &batch.weight); err != nil {
			return nil, err
		}
		batch.weight = roundKilogram(math.Max(0, batch.weight-locks.forBatch(batch.code)))
		if batch.weight <= 0 {
			continue
		}
		if batch.owner == "" || batch.yarn == "" {
			return nil, errAmbiguousWeftCarryover
		}
		batches = append(batches, batch)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sharedCharge := stock.weftWaste + stock.mixedWeftCharge
	if len(batches) > 1 && sharedCharge > salonWeftEpsilon {
		return nil, errAmbiguousWeftCarryover
	}
	if len(batches) == 1 {
		batches[0].weight = roundKilogram(batches[0].weight - sharedCharge)
		if batches[0].weight <= 0 {
			batches = nil
		}
	}
	return batches, nil
}
