package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

var offlineJalaliDateRe = regexp.MustCompile(`^\d{4}/\d{2}/\d{2}$`)

type offlineProductionPayload struct {
	Metr             float64 `json:"metr"`
	Weight           float64 `json:"weight"`
	Machine          string  `json:"machine"`
	KalaID           int64   `json:"kala_id"`
	Kala             string  `json:"kala"`
	HamPod           string  `json:"ham_pod"`
	HamChelle        string  `json:"ham_chelle"`
	ShomChelle       string  `json:"shom_chelle"`
	ChelleID         int64   `json:"chelle_id"`
	TarPercent       float64 `json:"tar_percent"`
	PodPercent       float64 `json:"pod_percent"`
	FormulaConfirmed bool    `json:"formula_confirmed"`
	FormulaSource    string  `json:"formula_source"`
	Tarikh           string  `json:"tarikh"`
}

// applyOfflineProductionRoll authoritatively validates a synced roll and
// writes it with its leased code. Deterministic business rejections return a
// rejected outcome and nil error; nil error with a synced outcome means the
// transaction committed with its receipt. Any returned error is transient and
// aborts the whole batch so the client can retry safely.
func applyOfflineProductionRoll(a *app, ctx offlineEntityContext, rec offlineSyncRecord, payloadHash string) (offlineRecordOutcome, error) {
	reject := func(code, msg string) (offlineRecordOutcome, error) {
		return offlineRecordOutcome{Status: "rejected", ErrorCode: code, ErrorMessage: msg}, nil
	}
	var p offlineProductionPayload
	if err := json.Unmarshal(rec.Payload, &p); err != nil {
		return reject("VALIDATION_FAILED", "داده ارسالی معتبر نیست")
	}
	username := ctx.Session.Username

	machine, machineErr := canonicalMachineNumber(p.Machine)
	if machineErr != nil {
		return reject("VALIDATION_FAILED", machineErr.Error())
	}
	kala, kalaErr := a.nameByID("kala_name", "id_kala_name", "name_kala_name", p.KalaID)
	p.HamPod = machineDigits(p.HamPod)
	p.HamChelle = machineDigits(p.HamChelle)
	p.ShomChelle = machineDigits(p.ShomChelle)
	if kalaErr != nil || !finiteSalonNumber(p.Metr) || !finiteSalonNumber(p.Weight) || p.Metr <= 0 || p.Weight <= 0 || machine == "" || p.HamPod == "" || p.HamChelle == "" || p.ShomChelle == "" {
		return reject("VALIDATION_FAILED", "اطلاعات تولید کامل نیست")
	}

	// The roll code must belong to an active or already-exhausted block that
	// was leased to this exact device and entity type.
	if rec.RollCode <= 0 {
		return reject("CODE_NOT_LEASED", "کد طاقه رزروشده برای این دستگاه معتبر نیست")
	}
	lease, leaseErr := a.offlineSalonLeaseByID(nil, strings.TrimSpace(rec.LeaseID))
	if errors.Is(leaseErr, sql.ErrNoRows) {
		return reject("CODE_NOT_LEASED", "کد طاقه رزروشده برای این دستگاه معتبر نیست")
	}
	if leaseErr != nil {
		return offlineRecordOutcome{}, leaseErr
	}
	if lease.DeviceID != ctx.DeviceID || lease.EntityType != offlineEntityProductionRoll ||
		rec.RollCode < lease.StartCode || rec.RollCode > lease.EndCode {
		return reject("CODE_NOT_LEASED", "کد طاقه رزروشده برای این دستگاه معتبر نیست")
	}
	if lease.Status == "revoked" {
		return reject("CODE_LEASE_REVOKED", "بازه کد طاقه این دستگاه لغو شده است")
	}
	if lease.Status != "active" && lease.Status != "exhausted" {
		return reject("CODE_NOT_LEASED", "کد طاقه رزروشده برای این دستگاه معتبر نیست")
	}
	if lease.Username != username {
		return reject("LEASE_OWNER_MISMATCH", "این طاقه با کاربر دیگری ثبت شده است؛ با همان کاربر وارد شوید و دوباره همگام‌سازی کنید")
	}

	var codeCount int64
	if err := a.queryRow(`SELECT COUNT(*) FROM salon WHERE id_salon=?`, rec.RollCode).Scan(&codeCount); err != nil {
		return offlineRecordOutcome{}, err
	}
	if codeCount > 0 {
		return reject("DUPLICATE_CODE", fmt.Sprintf("کد طاقه %d قبلاً ثبت شده است", rec.RollCode))
	}

	activeID, activeHambaft, activeShom, activeErr := a.productionChelleInfo(machine, p.ChelleID, p.ShomChelle)
	if errors.Is(activeErr, sql.ErrNoRows) {
		return reject("STALE_REFERENCE", "چله انتخاب‌شده روی این ماشین فعال نیست؛ ابتدا ثبت گره را کنترل کنید")
	}
	if activeErr != nil {
		return offlineRecordOutcome{}, activeErr
	}
	if !sameText(p.ShomChelle, activeShom) || !sameText(p.HamChelle, activeHambaft) {
		return reject("STALE_REFERENCE", "شماره یا هم‌بافت چله با چله انتخاب‌شده تطابق ندارد")
	}
	chelleID, shom, hamChelle := activeID, activeShom, activeHambaft

	known, formulaErr := a.resolveChelleFormula(machine, shom, kala, hamChelle, p.HamPod)
	if errors.Is(formulaErr, sql.ErrNoRows) {
		return reject("VALIDATION_FAILED", "فرمول تار و پود این چله قابل بررسی نیست")
	}
	if formulaErr != nil {
		return offlineRecordOutcome{}, formulaErr
	}
	if !formulaIsValid(p.TarPercent, p.PodPercent) {
		if p.TarPercent != 0 || p.PodPercent != 0 {
			return reject("VALIDATION_FAILED", "جمع درصد تار و پود باید دقیقاً ۱۰۰ باشد")
		}
		p.TarPercent, p.PodPercent = known.TarPercent, known.PodPercent
	}
	if !known.Configured && !p.FormulaConfirmed {
		return reject("FORMULA_REQUIRED", "هم‌بافت یا پارچه جدید است؛ درصد مصرف تار و پود را تأیید کنید")
	}
	if known.Configured && strings.TrimSpace(p.FormulaSource) != "manual" &&
		(math.Abs(p.TarPercent-known.TarPercent) > 0.001 || math.Abs(p.PodPercent-known.PodPercent) > 0.001) {
		return reject("FORMULA_STALE", "فرمول این چله پس از آخرین به‌روزرسانی تغییر کرده است؛ درصدها را بازبینی و دوباره ارسال کنید")
	}
	if !formulaIsValid(p.TarPercent, p.PodPercent) {
		return reject("VALIDATION_FAILED", "جمع درصد تار و پود باید دقیقاً ۱۰۰ باشد")
	}
	if !finiteSalonNumber(p.TarPercent) || !finiteSalonNumber(p.PodPercent) || p.TarPercent <= 0 || p.PodPercent <= 0 {
		return reject("VALIDATION_FAILED", "برای ثبت طاقه، درصد مصرف تار و پود هر دو باید بیشتر از صفر باشند")
	}

	tx, err := a.db.Begin()
	if err != nil {
		return offlineRecordOutcome{}, err
	}
	defer tx.Rollback()
	if err := a.lockSalonMaterials(tx); err != nil {
		return offlineRecordOutcome{}, err
	}
	if receipt, found, receiptErr := a.offlineReceiptBy(rec.ClientUUID, tx); receiptErr != nil {
		return offlineRecordOutcome{}, receiptErr
	} else if found {
		return offlineOutcomeFromReceipt(rec, receipt, payloadHash), nil
	}
	if err := txQueryRow(a.dialect, tx, `SELECT COUNT(*) FROM salon WHERE id_salon=?`, rec.RollCode).Scan(&codeCount); err != nil {
		return offlineRecordOutcome{}, err
	}
	if codeCount > 0 {
		return reject("DUPLICATE_CODE", fmt.Sprintf("کد طاقه %d قبلاً ثبت شده است", rec.RollCode))
	}

	before, err := a.readSalonMaterialStock(tx, machine, chelleID, shom)
	if err != nil {
		return offlineRecordOutcome{}, err
	}
	warpRequired, weftRequired, requirementsValid := salonMaterialRequirements(p.Weight, p.TarPercent, p.PodPercent)
	if !requirementsValid {
		return reject("VALIDATION_FAILED", "مقدار وزن یا فرمول مصرف معتبر نیست")
	}
	warpDecision := decideSalonStock(warpRequired, math.Max(before.warpBalance, 0), 0, salonWeftEpsilon)
	if !warpDecision.Allowed {
		return reject("STOCK_INSUFFICIENT", salonStockDeficitMessage("تار چله "+shom, warpDecision))
	}
	if before.weftBalance() <= salonWeftEpsilon {
		return reject("STOCK_INSUFFICIENT", "مانده پود این ماشین و چله صفر است؛ ابتدا نخ پود را تخصیص دهید")
	}
	allowed, available, err := a.checkOfflineSalonWeftTx(tx, before, ctx.DeviceID, machine, chelleID, shom, p.HamPod, weftRequired)
	if err != nil {
		return offlineRecordOutcome{}, err
	}
	weftDecision := decideSalonStock(weftRequired, available, 0, salonWeightToleranceKg)
	if !allowed || !weftDecision.Allowed {
		return reject("STOCK_INSUFFICIENT", salonStockDeficitMessage("هم‌بافت پود "+p.HamPod+" روی ماشین "+machine, weftDecision))
	}
	if err := a.saveChelleFormulaTx(tx, chelleFormula{
		ChelleID: chelleID, Machine: machine, ShomChelle: shom, Kala: kala,
		HamChelle: hamChelle, HamPod: p.HamPod, TarPercent: p.TarPercent, PodPercent: p.PodPercent,
	}); err != nil {
		return offlineRecordOutcome{}, err
	}
	tarikh := jalaliToday()
	if tarikhRaw := strings.TrimSpace(p.Tarikh); offlineJalaliDateRe.MatchString(tarikhRaw) {
		tarikh = tarikhRaw
	}
	if _, err := txExec(a.dialect, tx, `INSERT INTO salon (id_salon, metr_salon, w_salon, machin_salon, user_salon, tarikh_salon, kala_salon, ham_pod_salon, ham_chelle_salon, shom_chelle_salon, chelle_id_salon, tar_percent_salon, pod_percent_salon) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		rec.RollCode, p.Metr, p.Weight, machine, username, tarikh, kala, p.HamPod, hamChelle, shom, chelleID, p.TarPercent, p.PodPercent); err != nil {
		return offlineRecordOutcome{}, err
	}
	after, err := a.readSalonMaterialStock(tx, machine, chelleID, shom)
	if err != nil {
		return offlineRecordOutcome{}, err
	}
	if msg := before.rollConflict(after); msg != "" {
		return reject("STOCK_INSUFFICIENT", msg)
	}
	if err := a.rebuildConsumptionTx(tx, machine, shom); err != nil {
		return offlineRecordOutcome{}, err
	}
	usedWeft := roundKilogram(p.Weight * p.PodPercent / 100)
	if err := a.decrementOfflineWeftLock(tx, ctx.DeviceID, machine, chelleID, shom, p.HamPod, usedWeft); err != nil {
		return offlineRecordOutcome{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := txExec(a.dialect, tx, `UPDATE offline_code_leases
		SET next_code = CASE WHEN next_code < ? THEN ? ELSE next_code END,
			status = CASE WHEN end_code < ? THEN 'exhausted' ELSE status END,
			updated_at = ?
		WHERE lease_id=?`, rec.RollCode+1, rec.RollCode+1, rec.RollCode+1, now, lease.LeaseID); err != nil {
		return offlineRecordOutcome{}, err
	}
	if _, err := txExec(a.dialect, tx, `INSERT INTO offline_sync_receipts
		(client_uuid, entity_type, device_id, username, status, server_id, error_code, error_message, payload_hash, created_at, updated_at)
		VALUES (?,?,?,?, 'synced', ?, NULL, NULL, ?, ?, ?)`,
		rec.ClientUUID, rec.EntityType, ctx.DeviceID, username, rec.RollCode, payloadHash, now, now); err != nil {
		_ = tx.Rollback()
		if receipt, found, lookupErr := a.offlineReceiptBy(rec.ClientUUID, nil); lookupErr == nil && found {
			return offlineOutcomeFromReceipt(rec, receipt, payloadHash), nil
		}
		return offlineRecordOutcome{}, err
	}
	if err := tx.Commit(); err != nil {
		return offlineRecordOutcome{}, err
	}
	return offlineRecordOutcome{Status: "synced", ServerID: rec.RollCode, RollCode: rec.RollCode}, nil
}
