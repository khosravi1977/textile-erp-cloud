package main

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

type yarnStockKey struct {
	owner   string
	hambaft string
	yarn    string
}

func (key yarnStockKey) normalized() yarnStockKey {
	return yarnStockKey{owner: strings.TrimSpace(key.owner), hambaft: strings.TrimSpace(key.hambaft), yarn: strings.TrimSpace(key.yarn)}
}

func (key yarnStockKey) valid() bool {
	key = key.normalized()
	return key.owner != "" && key.hambaft != "" && key.yarn != ""
}

func (key yarnStockKey) equal(other yarnStockKey) bool {
	return key.normalized() == other.normalized()
}

func lockableYarnRowQuery(dialect, query string) string {
	if dialect == "postgres" {
		return query + " FOR UPDATE"
	}
	return query
}

// warehouseYarnBalanceTx returns the projected stock for one exact
// owner+hambaft+yarn key inside the caller's locked transaction.
func (a *app) warehouseYarnBalanceTx(tx *sql.Tx, key yarnStockKey, excludeInboundID, excludeOutID int64) (float64, error) {
	key = key.normalized()
	var inbound, outbound, salonNet float64
	if err := txQueryRow(a.dialect, tx, `SELECT COALESCE(SUM(w_vor_nakh_vor),0) FROM nakh_vor
		WHERE moshname_nakh_vor=? AND hambaft_nakh_vor=? AND nakh_name_nakh_vor=? AND id_nakh_vor<>?`,
		key.owner, key.hambaft, key.yarn, excludeInboundID).Scan(&inbound); err != nil {
		return 0, err
	}
	if err := txQueryRow(a.dialect, tx, `SELECT COALESCE(SUM(ABS(w_vor_nakh_khor)),0) FROM nakh_khor
		WHERE COALESCE(NULLIF(owner_mosh_nakh_khor,''),moshname_nakh_khor)=?
		AND hambaft_nakh_khor=? AND nakh_name_nakh_khor=? AND id_nakh_khor<>?`,
		key.owner, key.hambaft, key.yarn, excludeOutID).Scan(&outbound); err != nil {
		return 0, err
	}
	if err := txQueryRow(a.dialect, tx, `SELECT COALESCE(SUM(w_nakh_salon),0) FROM nakh_salon
		WHERE mosh_name_nakh_salon=? AND ham_nakh_salon=? AND COALESCE(nakh_name_nakh_salon,'')=?`,
		key.owner, key.hambaft, key.yarn).Scan(&salonNet); err != nil {
		return 0, err
	}
	return inbound - outbound - salonNet, nil
}

func (a *app) warperPositionTx(tx *sql.Tx, warper string, key yarnStockKey, excludeIssueID int64) (sent, returned float64, err error) {
	key = key.normalized()
	err = txQueryRow(a.dialect, tx, `SELECT COALESCE(SUM(ABS(w_vor_nakh_khor)),0) FROM nakh_khor
		WHERE id_nakh_khor<>? AND moshname_nakh_khor=?
		AND COALESCE(NULLIF(destination_type_nakh_khor,''),'warper')='warper'
		AND COALESCE(NULLIF(owner_mosh_nakh_khor,''),moshname_nakh_khor)=?
		AND hambaft_nakh_khor=? AND nakh_name_nakh_khor=?`,
		excludeIssueID, strings.TrimSpace(warper), key.owner, key.hambaft, key.yarn).Scan(&sent)
	if err != nil {
		return
	}
	err = txQueryRow(a.dialect, tx, `SELECT COALESCE(SUM(w_chelle),0) FROM chelle
		WHERE pich_chelle=? AND mosh_chelle=? AND hambaft_chelle=? AND nakh_chelle=?`,
		strings.TrimSpace(warper), key.owner, key.hambaft, key.yarn).Scan(&returned)
	return
}

func (a *app) nakhVor(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		rows, err := a.query(exportListQuery(r, `SELECT nv.id_nakh_vor,nv.tarikh_nakh_vor,nv.hambaft_nakh_vor,nv.w_vor_nakh_vor,nv.moshname_nakh_vor,nv.nakh_name_nakh_vor,COALESCE(m.id_mosh_name,0),COALESCE(n.id_nakh_name,0) FROM nakh_vor nv LEFT JOIN mosh_name m ON m.name_mosh=nv.moshname_nakh_vor LEFT JOIN nakh_name n ON n.name_nakh_name=nv.nakh_name_nakh_vor ORDER BY nv.id_nakh_vor DESC LIMIT 200`))
		writeRows(w, rows, err, []string{"id","tarikh","hambaft","weight","mosh","nakh","mosh_id","nakh_id"})
	case http.MethodPost:
		var p struct {
			ID int64 `json:"id"`
			Hambaft string `json:"hambaft"`
			Weight float64 `json:"weight"`
			MoshID int64 `json:"mosh_id"`
			NakhID int64 `json:"nakh_id"`
		}
		if !decode(w,r,&p) { return }
		if p.ID < 0 { fail(w,http.StatusBadRequest,"شناسه رسید نخ معتبر نیست"); return }
		p.Hambaft = strings.TrimSpace(p.Hambaft)
		if p.Hambaft=="" || p.Weight<=0 { fail(w,400,"همبافت و وزن را کامل وارد کنید"); return }
		owner,err:=a.nameByID("mosh_name","id_mosh_name","name_mosh",p.MoshID)
		if err!=nil { fail(w,400,"مشتری معتبر نیست"); return }
		yarn,err:=a.nameByID("nakh_name","id_nakh_name","name_nakh_name",p.NakhID)
		if err!=nil { fail(w,400,"نوع نخ معتبر نیست"); return }
		next:=yarnStockKey{owner:owner,hambaft:p.Hambaft,yarn:yarn}.normalized()
		tx,err:=a.db.BeginTx(r.Context(),nil)
		if err!=nil { writeSave(w,err); return }
		defer tx.Rollback()
		if err:=a.lockSalonMaterials(tx); err!=nil { writeSave(w,err); return }
		if p.ID>0 {
			query:=lockableYarnRowQuery(a.dialect,`SELECT COALESCE(moshname_nakh_vor,''),COALESCE(hambaft_nakh_vor,''),COALESCE(nakh_name_nakh_vor,'') FROM nakh_vor WHERE id_nakh_vor=?`)
			var old yarnStockKey
			err:=txQueryRow(a.dialect,tx,query,p.ID).Scan(&old.owner,&old.hambaft,&old.yarn)
			if errors.Is(err,sql.ErrNoRows) { fail(w,http.StatusNotFound,"رسید نخ پیدا نشد"); return }
			if err!=nil { writeSave(w,err); return }
			old=old.normalized()
			if !old.valid() { fail(w,http.StatusConflict,"کلید مالک/هم‌بافت/نوع نخ در رسید قدیمی کامل نیست؛ اصلاح خودکار مانده ایمن نیست"); return }
			oldBalance,err:=a.warehouseYarnBalanceTx(tx,old,p.ID,0)
			if err!=nil { writeSave(w,err); return }
			newBalance:=oldBalance
			if !old.equal(next) {
				newBalance,err=a.warehouseYarnBalanceTx(tx,next,0,0)
				if err!=nil { writeSave(w,err); return }
				if oldBalance < -0.001 {
					fail(w,http.StatusConflict,fmt.Sprintf("این رسید در گردش‌های پایین‌دست مصرف شده است؛ مانده کلید قبلی پس از تغییر %.3f کیلوگرم می‌شود",oldBalance))
					return
				}
			}
			if newBalance+p.Weight < -0.001 {
				fail(w,http.StatusConflict,fmt.Sprintf("وزن جدید رسید پس از مصرف‌های ثبت‌شده کافی نیست؛ مانده پس از ویرایش %.3f کیلوگرم",newBalance+p.Weight))
				return
			}
			result,err:=txExec(a.dialect,tx,`UPDATE nakh_vor SET hambaft_nakh_vor=?,w_vor_nakh_vor=?,moshname_nakh_vor=?,nakh_name_nakh_vor=? WHERE id_nakh_vor=?`,next.hambaft,p.Weight,next.owner,next.yarn,p.ID)
			if err!=nil { writeSave(w,err); return }
			affected,err:=result.RowsAffected()
			if err!=nil { writeSave(w,err); return }
			if affected!=1 { fail(w,http.StatusNotFound,"رسید نخ پیدا نشد"); return }
			if err:=tx.Commit(); err!=nil { writeSave(w,err); return }
			a.resolveMismatchReports("operational_yarn_in",p.ID)
			writeSave(w,nil)
			return
		}
		if _,err:=txExec(a.dialect,tx,`INSERT INTO nakh_vor(tarikh_nakh_vor,hambaft_nakh_vor,w_vor_nakh_vor,moshname_nakh_vor,nakh_name_nakh_vor) VALUES(?,?,?,?,?)`,jalaliToday(),next.hambaft,p.Weight,next.owner,next.yarn); err!=nil {
			writeSave(w,err); return
		}
		writeSave(w,tx.Commit())
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (a *app) nakhKhor(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if r.URL.Query().Get("inventory")=="1" { writeJSON(w,a.yarnInventory()); return }
		rows,err:=a.query(exportListQuery(r,`SELECT id_nakh_khor,tarikh_nakh_khor,hambaft_nakh_khor,ABS(COALESCE(w_vor_nakh_khor,0)),moshname_nakh_khor,nakh_name_nakh_khor,COALESCE(NULLIF(owner_mosh_nakh_khor,''),moshname_nakh_khor),COALESCE(destination_type_nakh_khor,'warper') FROM nakh_khor ORDER BY id_nakh_khor DESC LIMIT 300`))
		writeRows(w,rows,err,[]string{"id","tarikh","hambaft","weight","mosh","nakh","owner_mosh","destination_type"})
	case http.MethodPost:
		var p struct {
			ID int64 `json:"id"`
			Hambaft string `json:"hambaft"`
			Weight float64 `json:"weight"`
			MoshName string `json:"mosh_name"`
			OwnerMosh string `json:"owner_mosh"`
			NakhName string `json:"nakh_name"`
			DestinationType string `json:"destination_type"`
		}
		if !decode(w,r,&p) { return }
		if p.ID<0 { fail(w,400,"شناسه خروج نخ معتبر نیست"); return }
		p.Hambaft=strings.TrimSpace(p.Hambaft)
		p.MoshName=strings.TrimSpace(p.MoshName)
		p.OwnerMosh=strings.TrimSpace(p.OwnerMosh)
		p.NakhName=strings.TrimSpace(p.NakhName)
		p.DestinationType=strings.TrimSpace(p.DestinationType)
		if p.DestinationType=="" { p.DestinationType="warper" }
		if p.DestinationType!="warper" && p.DestinationType!="other" { fail(w,400,"نوع مقصد خروج نخ باید چله‌پیچ یا مشتری/مصرف دیگر باشد"); return }
		if p.Hambaft=="" || p.Weight<=0 || p.MoshName=="" || p.OwnerMosh=="" || p.NakhName=="" { fail(w,400,"اطلاعات خروج نخ کامل نیست"); return }
		next:=yarnStockKey{owner:p.OwnerMosh,hambaft:p.Hambaft,yarn:p.NakhName}.normalized()
		tx,err:=a.db.BeginTx(r.Context(),nil)
		if err!=nil { writeSave(w,err); return }
		defer tx.Rollback()
		if err:=a.lockSalonMaterials(tx); err!=nil { writeSave(w,err); return }
		var oldWarper,oldDestination string
		var old yarnStockKey
		if p.ID>0 {
			query:=lockableYarnRowQuery(a.dialect,`SELECT COALESCE(moshname_nakh_khor,''),COALESCE(NULLIF(owner_mosh_nakh_khor,''),moshname_nakh_khor),COALESCE(hambaft_nakh_khor,''),COALESCE(nakh_name_nakh_khor,''),COALESCE(NULLIF(destination_type_nakh_khor,''),'warper') FROM nakh_khor WHERE id_nakh_khor=?`)
			err:=txQueryRow(a.dialect,tx,query,p.ID).Scan(&oldWarper,&old.owner,&old.hambaft,&old.yarn,&oldDestination)
			if errors.Is(err,sql.ErrNoRows) { fail(w,http.StatusNotFound,"سند خروج نخ پیدا نشد"); return }
			if err!=nil { writeSave(w,err); return }
			old=old.normalized()
			if oldDestination != "warper" && oldDestination != "other" {
				fail(w, http.StatusConflict, "نوع مقصد سند خروج قدیمی مشخص نیست؛ برای جلوگیری از مغایرت، ویرایش مسدود شد")
				return
			}
			if oldDestination == "warper" && (!old.valid() || strings.TrimSpace(oldWarper) == "") {
				fail(w, http.StatusConflict, "کلید خروج قدیمی برای چله‌پیچی کامل نیست؛ اصلاح خودکار ایمن نیست")
				return
			}
		}
		available,err:=a.warehouseYarnBalanceTx(tx,next,0,p.ID)
		if err!=nil { writeSave(w,err); return }
		if p.Weight>available+0.001 { fail(w,http.StatusConflict,fmt.Sprintf("موجودی انبار این نخ کافی نیست؛ موجودی قابل خروج %.3f کیلوگرم",available)); return }
		if p.ID>0 && oldDestination=="warper" {
			if !old.valid() || strings.TrimSpace(oldWarper)=="" { fail(w,http.StatusConflict,"کلید خروج قدیمی برای چله‌پیچی کامل نیست؛ اصلاح خودکار ایمن نیست"); return }
			oldSent,oldReturned,err:=a.warperPositionTx(tx,oldWarper,old,p.ID)
			if err!=nil { writeSave(w,err); return }
			oldProjected:=oldSent
			if p.DestinationType=="warper" && strings.TrimSpace(p.MoshName)==strings.TrimSpace(oldWarper) && next.equal(old) { oldProjected+=p.Weight }
			if oldReturned>oldProjected+0.001 { fail(w,http.StatusConflict,fmt.Sprintf("ویرایش این خروج، نخ ارسالی چله‌پیچ قبلی را از وزن چله‌های برگشتی کمتر می‌کند؛ ارسالی %.3f، برگشتی %.3f کیلوگرم",oldProjected,oldReturned)); return }
		}
		if p.DestinationType=="warper" {
			newSent,newReturned,err:=a.warperPositionTx(tx,p.MoshName,next,p.ID)
			if err!=nil { writeSave(w,err); return }
			if newSent+p.Weight<newReturned-0.001 { fail(w,http.StatusConflict,fmt.Sprintf("تخصیص جدید با چله‌های برگشتی چله‌پیچ سازگار نیست؛ ارسالی پس از ویرایش %.3f، برگشتی %.3f کیلوگرم",newSent+p.Weight,newReturned)); return }
		}
		if p.ID>0 {
			result,err:=txExec(a.dialect,tx,`UPDATE nakh_khor SET hambaft_nakh_khor=?,w_vor_nakh_khor=?,moshname_nakh_khor=?,nakh_name_nakh_khor=?,owner_mosh_nakh_khor=?,destination_type_nakh_khor=? WHERE id_nakh_khor=?`,next.hambaft,-p.Weight,p.MoshName,next.yarn,next.owner,p.DestinationType,p.ID)
			if err!=nil { writeSave(w,err); return }
			affected,err:=result.RowsAffected()
			if err!=nil { writeSave(w,err); return }
			if affected!=1 { fail(w,http.StatusNotFound,"سند خروج نخ پیدا نشد"); return }
			if err:=tx.Commit(); err!=nil { writeSave(w,err); return }
			a.resolveMismatchReports("operational_yarn_out",p.ID)
			writeSave(w,nil)
			return
		}
		if _,err:=txExec(a.dialect,tx,`INSERT INTO nakh_khor(tarikh_nakh_khor,hambaft_nakh_khor,w_vor_nakh_khor,moshname_nakh_khor,nakh_name_nakh_khor,owner_mosh_nakh_khor,destination_type_nakh_khor) VALUES(?,?,?,?,?,?,?)`,jalaliToday(),next.hambaft,-p.Weight,p.MoshName,next.yarn,next.owner,p.DestinationType); err!=nil {
			writeSave(w,err); return
		}
		writeSave(w,tx.Commit())
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}
