package main

import (
	"database/sql"
	"errors"
	"math"
	"net/http"
	"strconv"
)

type chelleEntry struct {
	ID          int64   `json:"id"`
	ShomChelle  string  `json:"shom_chelle"`
	NakhID      int64   `json:"nakh_id"`
	Weight      float64 `json:"weight"`
	PichID      int64   `json:"pich_id"`
	MoshID      int64   `json:"mosh_id"`
	Hambaft     string  `json:"hambaft"`
	KodNavardID int64   `json:"kod_navard_id"`
	BeamExitID  int64   `json:"beam_exit_id"`
}

const chelleReturnableExits = `FROM empty_beam_out e LEFT JOIN chelle existing ON existing.id_chelle=?
	WHERE e.chellepich_name=? AND ` + emptyBeamPendingMatch + `
	AND (existing.id_chelle IS NULL OR (
		COALESCE(existing.tarikh_chelle,'')>=COALESCE(e.tarikh_empty_beam_out,'')
		AND (e.chelle_id_at_exit IS NULL OR existing.id_chelle>e.chelle_id_at_exit)))`

func (a *app) chelleReturnableBeams(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	params := r.URL.Query()
	warperID, _ := strconv.ParseInt(params.Get("pich_id"), 10, 64)
	entryID, _ := strconv.ParseInt(params.Get("chelle_id"), 10, 64)
	warper, err := a.nameByID("chellepich", "id_chellepich", "name_chellepich", warperID)
	if err != nil {
		fail(w, http.StatusBadRequest, "چله‌پیچ معتبر را انتخاب کنید")
		return
	}
	rows, err := a.query(`SELECT e.id_empty_beam_out, k.id_kod_navard, e.kod_navard,
		COALESCE(e.tarikh_empty_beam_out,''), COALESCE(e.description,'') FROM kod_navard k
		JOIN (SELECT e.* `+chelleReturnableExits+`) e ON e.kod_navard=k.kod_kod_navard
		ORDER BY e.id_empty_beam_out DESC`, entryID, warper)
	writeRows(w, rows, err, []string{"exit_id", "beam_id", "beam", "date", "description"})
}

func (a *app) saveChelleReturn(w http.ResponseWriter, r *http.Request, entry chelleEntry, yarn, warper, owner, beam string) {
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
	var oldBeam, oldWarper string
	if entry.ID > 0 {
		if err := txQueryRow(a.dialect, tx, `SELECT COALESCE(codnavard_chelle,''),COALESCE(pich_chelle,'')
			FROM chelle WHERE id_chelle=?`, entry.ID).Scan(&oldBeam, &oldWarper); errors.Is(err, sql.ErrNoRows) {
			fail(w, http.StatusNotFound, "چلهٔ موردنظر پیدا نشد")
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
	if entry.ID > 0 {
		query := `SELECT COALESCE(codnavard_chelle,''),COALESCE(pich_chelle,''),
			COALESCE(machin_chelle,''),COALESCE(shom_chelle,''),COALESCE(w_chelle,0)
			FROM chelle WHERE id_chelle=?`
		if a.dialect == "postgres" {
			query += " FOR UPDATE"
		}
		var lockedBeam, lockedWarper, machine, shom string
		var oldWeight float64
		err = txQueryRow(a.dialect, tx, query, entry.ID).Scan(&lockedBeam, &lockedWarper, &machine, &shom, &oldWeight)
		if errors.Is(err, sql.ErrNoRows) {
			fail(w, http.StatusNotFound, "چلهٔ موردنظر پیدا نشد")
			return
		}
		if err != nil {
			writeSave(w, err)
			return
		}
		if lockedBeam != oldBeam || lockedWarper != oldWarper {
			fail(w, http.StatusConflict, "سابقه برگشت چله هم‌زمان تغییر کرده است؛ فهرست را تازه‌سازی و دوباره تلاش کنید")
			return
		}
		if entry.Weight < oldWeight-salonWeftEpsilon {
			stock, err := a.readSalonMaterialStock(tx, machine, entry.ID, shom)
			if err != nil {
				writeSave(w, err)
				return
			}
			if oldWeight-entry.Weight > math.Max(stock.warpBalance, 0)+salonWeftEpsilon {
				fail(w, http.StatusConflict, "وزن چله را نمی‌توان به کمتر از تار مصرف‌شده و ضایعات ثبت‌شده کاهش داد")
				return
			}
		}
	}
	if entry.ID == 0 || beam != oldBeam || warper != oldWarper || entry.BeamExitID > 0 {
		query := `SELECT e.id_empty_beam_out ` + chelleReturnableExits + ` AND e.kod_navard=?`
		args := []any{entry.ID, warper, beam}
		if entry.BeamExitID > 0 {
			query += ` AND e.id_empty_beam_out=?`
			args = append(args, entry.BeamExitID)
		}
		var exitID int64
		err = txQueryRow(a.dialect, tx, query+` LIMIT 1`, args...).Scan(&exitID)
		if errors.Is(err, sql.ErrNoRows) {
			fail(w, http.StatusConflict, "این نورد خروجِ باز برای چله‌پیچ انتخاب‌شده ندارد؛ فهرست نوردها را دوباره بررسی کنید")
			return
		}
		if err != nil {
			writeSave(w, err)
			return
		}
	}
	if entry.ID > 0 {
		_, err = txExec(a.dialect, tx, `UPDATE chelle SET shom_chelle=?, nakh_chelle=?, w_chelle=?, pich_chelle=?, mosh_chelle=?, hambaft_chelle=?, codnavard_chelle=? WHERE id_chelle=?`, entry.ShomChelle, yarn, entry.Weight, warper, owner, entry.Hambaft, beam, entry.ID)
	} else {
		_, err = txExec(a.dialect, tx, `INSERT INTO chelle (tarikh_chelle,shom_chelle,nakh_chelle,w_chelle,pich_chelle,mosh_chelle,hambaft_chelle,codnavard_chelle,machin_chelle) VALUES (?,?,?,?,?,?,?,?,?)`, jalaliToday(), entry.ShomChelle, yarn, entry.Weight, warper, owner, entry.Hambaft, beam, "")
	}
	if err != nil {
		writeSave(w, err)
		return
	}
	if err = tx.Commit(); err == nil && entry.ID > 0 {
		a.resolveMismatchReports("operational_chelle_in", entry.ID)
	}
	writeSave(w, err)
}
