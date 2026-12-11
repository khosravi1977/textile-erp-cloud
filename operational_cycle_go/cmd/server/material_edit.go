package main

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

const operationalStockEpsilon = 0.001

type yarnReceiptPayload struct {
	ID      int64   `json:"id"`
	Hambaft string  `json:"hambaft"`
	Weight  float64 `json:"weight"`
	MoshID  int64   `json:"mosh_id"`
	NakhID  int64   `json:"nakh_id"`
}

type yarnIssuePayload struct {
	ID              int64   `json:"id"`
	Hambaft         string  `json:"hambaft"`
	Weight          float64 `json:"weight"`
	MoshName        string  `json:"mosh_name"`
	OwnerMosh       string  `json:"owner_mosh"`
	NakhName        string  `json:"nakh_name"`
	DestinationType string  `json:"destination_type"`
}

type yarnStockKey struct {
	owner  string
	hambaft string
	yarn   string
}

func (key yarnStockKey) valid() bool {
	return strings.TrimSpace(key.owner) != "" &&
		strings.TrimSpace(key.hambaft) != "" &&
		strings.TrimSpace(key.yarn) != ""
}

func sameYarnStockKey(left, right yarnStockKey) bool {
	return left.owner == right.owner && left.hambaft == right.hambaft && left.yarn == right.yarn
}

// warehouseYarnBalanceTx reads the same composite stock key as the operational
// inventory report, but keeps every read inside the caller's transaction.
func (a *app) warehouseYarnBalanceTx(tx *sql.Tx, owner, hambaft, yarn string, excludeOutID, excludeSalonID int64) (float64, error) {
	var inbound, outbound, salonNet float64
	if err := txQueryRow(a.dialect, tx, `SELECT COALESCE(SUM(w_vor_nakh_vor),0)
		FROM nakh_vor WHERE moshname_nakh_vor=? AND hambaft_nakh_vor=? AND nakh_name_nakh_vor=?`,
		owner, hambaft, yarn).Scan(&inbound); err != nil {
		return 0, err
	}
	if err := txQueryRow(a.dialect, tx, `SELECT COALESCE(SUM(ABS(COALESCE(w_vor_nakh_khor,0))),0)
		FROM nakh_khor
		WHERE COALESCE(NULLIF(owner_mosh_nakh_khor,''),moshname_nakh_khor)=?
		  AND hambaft_nakh_khor=? AND nakh_name_nakh_khor=? AND id_nakh_khor<>?`,
		owner, hambaft, yarn, excludeOutID).Scan(&outbound); err != nil {
		return 0, err
	}
	if err := txQueryRow(a.dialect, tx, `SELECT COALESCE(SUM(w_nakh_salon),0)
		FROM nakh_salon
		WHERE mosh_name_nakh_salon=? AND ham_nakh_salon=?
		  AND COALESCE(nakh_name_nakh_salon,'')=? AND id_nakh_salon<>?`,
		owner, hambaft, yarn, excludeSalonID).Scan(&salonNet); err != nil {
		return 0, err
	}
	return inbound - outbound - salonNet, nil
}

func (a *app) saveNakhVorMovement(w http.ResponseWriter, r *http.Request, p yarnReceiptPayload) {
	mosh, err := a.nameByID("mosh_name", "id_mosh_name", "name_mosh", p.MoshID)
	if err != nil {
		fail(w, http.StatusBadRequest, "مشتری معتبر نیست")
		return
	}
	yarn, err := a.nameByID("nakh_name", "id_nakh_name", "name_nakh_name", p.NakhID)
	if err != nil {
		fail(w, http.StatusBadRequest, "نوع نخ معتبر نیست")
		return
	}
	p.Hambaft = strings.TrimSpace(p.Hambaft)
	if p.Hambaft == "" || p.Weight <= 0 {
		fail(w, http.StatusBadRequest, "همبافت و وزن را کامل وارد کنید")
		return
	}
	newKey := yarnStockKey{owner: mosh, hambaft: p.Hambaft, yarn: yarn}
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
		query := `SELECT COALESCE(moshname_nakh_vor,''),COALESCE(hambaft_nakh_vor,''),
			COALESCE(nakh_name_nakh_vor,''),COALESCE(w_vor_nakh_vor,0)
			FROM nakh_vor WHERE id_nakh_vor=?`
		if a.dialect == "postgres" {
			query += " FOR UPDATE"
		}
		var oldKey yarnStockKey
		var oldWeight float64
		err = txQueryRow(a.dialect, tx, query, p.ID).Scan(&oldKey.owner, &oldKey.hambaft, &oldKey.yarn, &oldWeight)
		if errors.Is(err, sql.ErrNoRows) {
			fail(w, http.StatusNotFound, "رسید نخ پیدا نشد")
			return
		}
		if err != nil {
			writeSave(w, err)
			return
		}
		if !oldKey.valid() || oldWeight <= 0 {
			fail(w, http.StatusConflict, "مشخصات رسید قبلی برای محاسبه مانده کافی نیست؛ ویرایش خودکار مسدود شد")
			return
		}
		oldBalance, err := a.warehouseYarnBalanceTx(tx, oldKey.owner, oldKey.hambaft, oldKey.yarn, 0, 0)
		if err != nil {
			writeSave(w, err)
			return
		}
		if sameYarnStockKey(oldKey, newKey) {
			projected := oldBalance - oldWeight + p.Weight
			if projected < -operationalStockEpsilon {
				fail(w, http.StatusConflict, fmt.Sprintf("این رسید در گردش‌های بعدی مصرف شده است؛ مانده پس از ویرایش %.3f کیلوگرم منفی می‌شود", projected))
				return
			}
		} else {
			newBalance, err := a.warehouseYarnBalanceTx(tx, newKey.owner, newKey.hambaft, newKey.yarn, 0, 0)
			if err != nil {
				writeSave(w, err)
				return
			}
			oldProjected := oldBalance - oldWeight
			newProjected := newBalance + p.Weight
			if oldProjected < -operationalStockEpsilon {
				fail(w, http.StatusConflict, fmt.Sprintf("تغییر مالک/هم‌بافت/نوع نخ، گردش‌های قبلی رسید را بی‌پشتوانه می‌کند؛ مانده کلید قبلی %.3f کیلوگرم می‌شود", oldProjected))
				return
			}
			if newProjected < -operationalStockEpsilon {
				fail(w, http.StatusConflict, "مانده کلید جدید نخ معتبر نیست؛ ویرایش انجام نشد")
				return
			}
		}
		result, err := txExec(a.dialect, tx, `UPDATE nakh_vor SET hambaft_nakh_vor=?,w_vor_nakh_vor=?,
			moshname_nakh_vor=?,nakh_name_nakh_vor=? WHERE id_nakh_vor=?`,
			p.Hambaft, p.Weight, mosh, yarn, p.ID)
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
	} else {
		if _, err := txExec(a.dialect, tx, `INSERT INTO nakh_vor
			(tarikh_nakh_vor,hambaft_nakh_vor,w_vor_nakh_vor,moshname_nakh_vor,nakh_name_nakh_vor)
			VALUES (?,?,?,?,?)`, jalaliToday(), p.Hambaft, p.Weight, mosh, yarn); err != nil {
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
	writeJSON(w, record{"success": true})
}

func (a *app) saveNakhKhorMovement(w http.ResponseWriter, r *http.Request, p yarnIssuePayload) {
	p.Hambaft = strings.TrimSpace(p.Hambaft)
	p.MoshName = strings.TrimSpace(p.MoshName)
	p.OwnerMosh = strings.TrimSpace(p.OwnerMosh)
	p.NakhName = strings.TrimSpace(p.NakhName)
	p.DestinationType = strings.TrimSpace(p.DestinationType)
	if p.DestinationType == "" {
		p.DestinationType = "warper"
	}
	if p.DestinationType != "warper" && p.DestinationType != "other" {
		fail(w, http.StatusBadRequest, "نوع مقصد خروج نخ باید چله‌پیچ یا مشتری/مصرف دیگر باشد")
		return
	}
	if p.Hambaft == "" || p.Weight <= 0 || p.MoshName == "" || p.OwnerMosh == "" || p.NakhName == "" {
		fail(w, http.StatusBadRequest, "اطلاعات خروج نخ کامل نیست")
		return
	}
	newKey := yarnStockKey{owner: p.OwnerMosh, hambaft: p.Hambaft, yarn: p.NakhName}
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

	oldKey := yarnStockKey{}
	oldWarper, oldDestination := "", ""
	if p.ID > 0 {
		query := `SELECT COALESCE(moshname_nakh_khor,''),COALESCE(NULLIF(owner_mosh_nakh_khor,''),moshname_nakh_khor),
			COALESCE(hambaft_nakh_khor,''),COALESCE(nakh_name_nakh_khor,''),
			COALESCE(destination_type_nakh_khor,'warper')
			FROM nakh_khor WHERE id_nakh_khor=?`
		if a.dialect == "postgres" {
			query += " FOR UPDATE"
		}
		err = txQueryRow(a.dialect, tx, query, p.ID).Scan(&oldWarper, &oldKey.owner, &oldKey.hambaft, &oldKey.yarn, &oldDestination)
		if errors.Is(err, sql.ErrNoRows) {
			fail(w, http.StatusNotFound, "سند خروج نخ پیدا نشد")
			return
		}
		if err != nil {
			writeSave(w, err)
			return
		}
		oldDestination = strings.TrimSpace(oldDestination)
		if oldDestination == "" {
			oldDestination = "warper"
		}
		if oldDestination != "warper" && oldDestination != "other" {
			fail(w, http.StatusConflict, "نوع مقصد سند قبلی مشخص نیست؛ ویرایش خودکار مسدود شد")
			return
		}
		if oldDestination == "warper" && (!oldKey.valid() || strings.TrimSpace(oldWarper) == "") {
			fail(w, http.StatusConflict, "مشخصات خروج قبلی برای تطبیق چله‌های برگشتی کافی نیست؛ ویرایش خودکار مسدود شد")
			return
		}
	}

	available, err := a.warehouseYarnBalanceTx(tx, newKey.owner, newKey.hambaft, newKey.yarn, p.ID, 0)
	if err != nil {
		writeSave(w, err)
		return
	}
	if p.Weight > available+operationalStockEpsilon {
		fail(w, http.StatusConflict, fmt.Sprintf("موجودی انبار این نخ کافی نیست؛ موجودی قابل خروج %.3f کیلوگرم", available))
		return
	}

	newIsWarper := p.DestinationType == "warper"
	oldIsWarper := oldDestination == "warper"
	if oldIsWarper {
		oldSent, oldReturned, err := a.warperBalanceAfterRemovingIssue(tx, oldWarper, oldKey.owner, oldKey.hambaft, oldKey.yarn, p.ID)
		if err != nil {
			writeSave(w, err)
			return
		}
		projectedOldSent := oldSent
		if newIsWarper && oldWarper == p.MoshName && sameYarnStockKey(oldKey, newKey) {
			projectedOldSent += p.Weight
		}
		if oldReturned > projectedOldSent+operationalStockEpsilon {
			fail(w, http.StatusConflict, "ویرایش این خروج، نخ ثبت‌شده برای چله‌های برگشتی را بی‌پشتوانه می‌کند؛ ابتدا گردش چله را اصلاح کنید")
			return
		}
	}
	if newIsWarper && (!oldIsWarper || oldWarper != p.MoshName || !sameYarnStockKey(oldKey, newKey)) {
		newSent, newReturned, err := a.warperBalanceAfterRemovingIssue(tx, p.MoshName, newKey.owner, newKey.hambaft, newKey.yarn, p.ID)
		if err != nil {
			writeSave(w, err)
			return
		}
		if newReturned > newSent+p.Weight+operationalStockEpsilon {
			fail(w, http.StatusConflict, "چله برگشتی برای کلید جدید وجود دارد اما خروج نخ کافی برای پشتیبانی از آن ثبت نشده است")
			return
		}
	}

	if p.ID > 0 {
		result, err := txExec(a.dialect, tx, `UPDATE nakh_khor SET hambaft_nakh_khor=?,w_vor_nakh_khor=?,
			moshname_nakh_khor=?,nakh_name_nakh_khor=?,owner_mosh_nakh_khor=?,destination_type_nakh_khor=?
			WHERE id_nakh_khor=?`,
			p.Hambaft, -p.Weight, p.MoshName, p.NakhName, p.OwnerMosh, p.DestinationType, p.ID)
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
	} else {
		if _, err := txExec(a.dialect, tx, `INSERT INTO nakh_khor
			(tarikh_nakh_khor,hambaft_nakh_khor,w_vor_nakh_khor,moshname_nakh_khor,nakh_name_nakh_khor,owner_mosh_nakh_khor,destination_type_nakh_khor)
			VALUES (?,?,?,?,?,?,?)`,
			jalaliToday(), p.Hambaft, -p.Weight, p.MoshName, p.NakhName, p.OwnerMosh, p.DestinationType); err != nil {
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
	writeJSON(w, record{"success": true})
}

func (a *app) lockEmptyBeamKeys(tx *sql.Tx, keys ...string) error {
	unique := map[string]bool{}
	ordered := make([]string, 0, len(keys))
	for _, key := range keys {
		key = strings.TrimSpace(key)
		if key != "" && !unique[key] {
			unique[key] = true
			ordered = append(ordered, key)
		}
	}
	sort.Strings(ordered)
	for _, key := range ordered {
		if err := a.lockEmptyBeamTx(tx, key); err != nil {
			return err
		}
	}
	return nil
}

func (a *app) emptyBeamHasReturn(tx *sql.Tx, id int64) (bool, error) {
	var matched bool
	err := txQueryRow(a.dialect, tx, `SELECT EXISTS(
		SELECT 1 FROM empty_beam_out e JOIN chelle c ON `+emptyBeamReturnMatch+`
		WHERE e.id_empty_beam_out=?
	)`, id).Scan(&matched)
	return matched, err
}

func (a *app) saveEmptyBeamOut(w http.ResponseWriter, r *http.Request) {
	var p struct {
		ID          int64  `json:"id"`
		BeamID      int64  `json:"beam_id"`
		WarperID    int64  `json:"warper_id"`
		BeamCode    string `json:"beam"`
		WarperName  string `json:"warper"`
		Description string `json:"description"`
	}
	if !decode(w, r, &p) {
		return
	}
	beam := strings.TrimSpace(p.BeamCode)
	warper := strings.TrimSpace(p.WarperName)
	var err error
	if p.BeamID > 0 {
		beam, err = a.nameByID("kod_navard", "id_kod_navard", "kod_kod_navard", p.BeamID)
	}
	if err == nil && p.WarperID > 0 {
		warper, err = a.nameByID("chellepich", "id_chellepich", "name_chellepich", p.WarperID)
	}
	if err != nil || strings.TrimSpace(beam) == "" || strings.TrimSpace(warper) == "" {
		fail(w, http.StatusBadRequest, "اطلاعات خروج نورد خالی کامل نیست")
		return
	}
	beam, warper = strings.TrimSpace(beam), strings.TrimSpace(warper)

	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeSave(w, err)
		return
	}
	defer tx.Rollback()

	oldBeam, oldWarper := "", ""
	if p.ID > 0 {
		if err := txQueryRow(a.dialect, tx, `SELECT COALESCE(kod_navard,''),COALESCE(chellepich_name,'')
			FROM empty_beam_out WHERE id_empty_beam_out=?`, p.ID).Scan(&oldBeam, &oldWarper); errors.Is(err, sql.ErrNoRows) {
			fail(w, http.StatusNotFound, "سند خروج نورد خالی پیدا نشد")
			return
		} else if err != nil {
			writeSave(w, err)
			return
		}
	}
	if err := a.lockEmptyBeamKeys(tx, oldBeam, beam); err != nil {
		writeSave(w, err)
		return
	}

	if p.ID > 0 {
		query := `SELECT COALESCE(kod_navard,''),COALESCE(chellepich_name,'')
			FROM empty_beam_out WHERE id_empty_beam_out=?`
		if a.dialect == "postgres" {
			query += " FOR UPDATE"
		}
		var lockedBeam, lockedWarper string
		if err := txQueryRow(a.dialect, tx, query, p.ID).Scan(&lockedBeam, &lockedWarper); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				fail(w, http.StatusNotFound, "سند خروج نورد خالی پیدا نشد")
			} else {
				writeSave(w, err)
			}
			return
		}
		if lockedBeam != oldBeam || lockedWarper != oldWarper {
			fail(w, http.StatusConflict, "سند نورد هم‌زمان تغییر کرده است؛ فهرست را تازه‌سازی و دوباره تلاش کنید")
			return
		}
		returned, err := a.emptyBeamHasReturn(tx, p.ID)
		if err != nil {
			writeSave(w, err)
			return
		}
		if returned && (oldBeam != beam || oldWarper != warper) {
			fail(w, http.StatusConflict, "این نورد با یک چله برگشتی مرتبط است؛ تغییر شماره نورد یا چله‌پیچ، سابقه برگشت را مخدوش می‌کند")
			return
		}
	}

	var unresolved int
	if err := txQueryRow(a.dialect, tx, `SELECT COUNT(*) FROM empty_beam_out e
		WHERE e.kod_navard=? AND e.id_empty_beam_out<>? AND `+emptyBeamPendingMatch, beam, p.ID).Scan(&unresolved); err != nil {
		writeSave(w, err)
		return
	}
	if unresolved > 0 {
		fail(w, http.StatusConflict, "این نورد هنوز نزد چله‌پیچ است و خروج تکراری مجاز نیست")
		return
	}
	if p.ID > 0 {
		result, err := txExec(a.dialect, tx, `UPDATE empty_beam_out SET kod_navard=?,chellepich_name=?,description=? WHERE id_empty_beam_out=?`,
			beam, warper, strings.TrimSpace(p.Description), p.ID)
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
			fail(w, http.StatusNotFound, "سند خروج نورد خالی پیدا نشد")
			return
		}
	} else {
		if _, err := txExec(a.dialect, tx, `INSERT INTO empty_beam_out
			(tarikh_empty_beam_out,kod_navard,chellepich_name,description,chelle_id_at_exit)
			VALUES (?,?,?,?,(SELECT COALESCE(MAX(id_chelle),0) FROM chelle))`,
			jalaliToday(), beam, warper, strings.TrimSpace(p.Description)); err != nil {
			writeSave(w, err)
			return
		}
	}
	writeSave(w, tx.Commit())
}

func (a *app) deleteEmptyBeamOut(w http.ResponseWriter, r *http.Request) {
	id, ok := parseDeleteID(w, r.URL.Path, "شناسه خروج نورد خالی")
	if !ok {
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeSave(w, err)
		return
	}
	defer tx.Rollback()
	var observedBeam string
	err = txQueryRow(a.dialect, tx, `SELECT COALESCE(kod_navard,'') FROM empty_beam_out WHERE id_empty_beam_out=?`, id).Scan(&observedBeam)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, http.StatusNotFound, "سند خروج نورد خالی پیدا نشد")
		return
	}
	if err != nil {
		writeSave(w, err)
		return
	}
	if err := a.lockEmptyBeamKeys(tx, observedBeam); err != nil {
		writeSave(w, err)
		return
	}
	query := `SELECT COALESCE(kod_navard,'') FROM empty_beam_out WHERE id_empty_beam_out=?`
	if a.dialect == "postgres" {
		query += " FOR UPDATE"
	}
	var lockedBeam string
	if err := txQueryRow(a.dialect, tx, query, id).Scan(&lockedBeam); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			fail(w, http.StatusNotFound, "سند خروج نورد خالی پیدا نشد")
		} else {
			writeSave(w, err)
		}
		return
	}
	if lockedBeam != observedBeam {
		fail(w, http.StatusConflict, "سند نورد هم‌زمان تغییر کرده است؛ دوباره تلاش کنید")
		return
	}
	returned, err := a.emptyBeamHasReturn(tx, id)
	if err != nil {
		writeSave(w, err)
		return
	}
	if returned {
		fail(w, http.StatusConflict, "این نورد با یک چله برگشتی مرتبط است؛ حذف آن سابقه گردش نورد را از بین می‌برد")
		return
	}
	result, err := txExec(a.dialect, tx, `DELETE FROM empty_beam_out WHERE id_empty_beam_out=?`, id)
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
		fail(w, http.StatusNotFound, "سند خروج نورد خالی پیدا نشد")
		return
	}
	writeSave(w, tx.Commit())
}

func (a *app) completedLoadingInvoiceConflict(tx *sql.Tx, invoiceNo string) (bool, error) {
	var found bool
	err := txQueryRow(a.dialect, tx, `SELECT EXISTS(
		SELECT 1 FROM loading_sessions ls
		WHERE ls.invoice_no=? AND (
			ls.status='active' OR (
				ls.status='completed' AND EXISTS(
					SELECT 1 FROM loading_session_items li WHERE li.session_id=ls.id
				)
			)
		)
	)`, strings.TrimSpace(invoiceNo)).Scan(&found)
	return found, err
}

func (a *app) deleteOutInvoice(w http.ResponseWriter, r *http.Request, invoiceNo string) {
	invoiceNo = strings.TrimSpace(invoiceNo)
	if invoiceNo == "" {
		fail(w, http.StatusBadRequest, "شماره فاکتور معتبر نیست")
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeSave(w, err)
		return
	}
	defer tx.Rollback()
	protected, err := a.completedLoadingInvoiceConflict(tx, invoiceNo)
	if err != nil {
		writeSave(w, err)
		return
	}
	if protected {
		fail(w, http.StatusConflict, "این فاکتور به جلسه بارگیری فعال یا تکمیل‌شده متصل است؛ ابتدا فرآیند لغو/اصلاح کنترل‌شده را انجام دهید")
		return
	}
	rows, err := txQueryRows(a.dialect, tx, `SELECT DISTINCT TRIM(COALESCE(taghe_cod_f_khor,'')) FROM f_khor
		WHERE shom_f_khor=? AND TRIM(COALESCE(taghe_cod_f_khor,''))<>'' ORDER BY 1`, invoiceNo)
	if err != nil {
		writeSave(w, err)
		return
	}
	codes := []string{}
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			rows.Close()
			writeSave(w, err)
			return
		}
		codes = append(codes, code)
	}
	if err := rows.Close(); err != nil {
		writeSave(w, err)
		return
	}
	if len(codes) == 0 {
		fail(w, http.StatusNotFound, "فاکتور خروج پیدا نشد")
		return
	}
	sort.Strings(codes)
	for _, code := range codes {
		if _, err := a.tagheForUpdate(tx, code); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				fail(w, http.StatusConflict, "این فاکتور به طاقه‌ای متصل است که دیگر در سالن تولید پیدا نمی‌شود؛ حذف خودکار ایمن نیست")
			} else {
				writeSave(w, err)
			}
			return
		}
	}
	protected, err = a.completedLoadingInvoiceConflict(tx, invoiceNo)
	if err != nil {
		writeSave(w, err)
		return
	}
	if protected {
		fail(w, http.StatusConflict, "جلسه بارگیری این فاکتور هم‌زمان فعال یا تکمیل شده است؛ حذف مسدود شد")
		return
	}
	result, err := txExec(a.dialect, tx, `DELETE FROM f_khor WHERE shom_f_khor=?`, invoiceNo)
	if err != nil {
		writeSave(w, err)
		return
	}
	affected, err := result.RowsAffected()
	if err != nil {
		writeSave(w, err)
		return
	}
	if affected == 0 {
		fail(w, http.StatusNotFound, "فاکتور خروج پیدا نشد")
		return
	}
	writeSave(w, tx.Commit())
}

func parsePathID(path, label string) (int64, error) {
	id, err := strconv.ParseInt(pathLast(path), 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("%s معتبر نیست", label)
	}
	return id, nil
}

func isNoRows(err error) bool {
	return errors.Is(err, sql.ErrNoRows)
}

var _ = time.Second
