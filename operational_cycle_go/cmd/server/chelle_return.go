package main

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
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

	oldBeam, oldWarper := "", ""
	oldMachine, oldShom, oldYarn, oldOwner, oldHambaft := "", "", "", "", ""
	var oldWeight float64
	if entry.ID > 0 {
		if err := txQueryRow(a.dialect, tx, `SELECT COALESCE(codnavard_chelle,''),COALESCE(pich_chelle,''),
			COALESCE(machin_chelle,''),COALESCE(shom_chelle,''),COALESCE(w_chelle,0),
			COALESCE(nakh_chelle,''),COALESCE(mosh_chelle,''),COALESCE(hambaft_chelle,'')
			FROM chelle WHERE id_chelle=?`, entry.ID).Scan(
			&oldBeam, &oldWarper, &oldMachine, &oldShom, &oldWeight, &oldYarn, &oldOwner, &oldHambaft,
		); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				fail(w, http.StatusNotFound, "چلهٔ موردنظر پیدا نشد")
			} else {
				writeSave(w, err)
			}
			return
		}
	}

	// Lock both the previous and proposed beam in a deterministic order. This
	// serializes changes to one beam and prevents deadlocks when a return is
	// moved from one beam to another.
	beamLocks := []string{}
	if oldBeam != "" {
		beamLocks = append(beamLocks, oldBeam)
	}
	if beam != "" && beam != oldBeam {
		beamLocks = append(beamLocks, beam)
	}
	sort.Strings(beamLocks)
	for i, lockKey := range beamLocks {
		if i > 0 && lockKey == beamLocks[i-1] {
			continue
		}
		if err := a.lockEmptyBeamTx(tx, lockKey); err != nil {
			writeSave(w, err)
			return
		}
	}

	// Enforce the unique chelle number under the shared material lock for
	// both inserts and edits. The earlier UI-side check is advisory only.
	var duplicate int64
	if err := txQueryRow(a.dialect, tx, `SELECT COUNT(*) FROM chelle WHERE TRIM(COALESCE(shom_chelle,''))=TRIM(?) AND id_chelle<>?`, entry.ShomChelle, entry.ID).Scan(&duplicate); err != nil {
		writeSave(w, err)
		return
	}
	if duplicate > 0 {
		fail(w, http.StatusBadRequest, "شماره چله تکراری است؛ برای ردیابی صحیح یک شماره یکتا وارد کنید")
		return
	}

	if entry.ID > 0 {
		var currentBeam, currentWarper, currentMachine, currentShom, currentYarn, currentOwner, currentHambaft string
		var currentWeight float64
		if err := txQueryRow(a.dialect, tx, `SELECT COALESCE(codnavard_chelle,''),COALESCE(pich_chelle,''),
			COALESCE(machin_chelle,''),COALESCE(shom_chelle,''),COALESCE(w_chelle,0),
			COALESCE(nakh_chelle,''),COALESCE(mosh_chelle,''),COALESCE(hambaft_chelle,'')
			FROM chelle WHERE id_chelle=?`, entry.ID).Scan(
			&currentBeam, &currentWarper, &currentMachine, &currentShom, &currentWeight, &currentYarn, &currentOwner, &currentHambaft,
		); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				fail(w, http.StatusNotFound, "چلهٔ موردنظر پیدا نشد")
			} else {
				writeSave(w, err)
			}
			return
		}
		if currentBeam != oldBeam || currentWarper != oldWarper || currentMachine != oldMachine ||
			currentShom != oldShom || currentYarn != oldYarn || currentOwner != oldOwner ||
			currentHambaft != oldHambaft || math.Abs(currentWeight-oldWeight) > salonWeftEpsilon {
			fail(w, http.StatusConflict, "اطلاعات چله هم‌زمان تغییر کرده است؛ فهرست را تازه‌سازی کنید")
			return
		}

		identityChanged := oldBeam != beam || oldWarper != warper || oldShom != entry.ShomChelle ||
			oldYarn != yarn || oldOwner != owner || oldHambaft != entry.Hambaft
		weightChanged := math.Abs(oldWeight-entry.Weight) > salonWeftEpsilon
		if identityChanged || weightChanged {
			var downstreamUse bool
			if err := txQueryRow(a.dialect, tx, `SELECT
				EXISTS(SELECT 1 FROM gere g WHERE g.chelle_id_gere=? OR (COALESCE(g.chelle_id_gere,0)=0 AND g.shom_chelle_gere=?))
				OR EXISTS(SELECT 1 FROM salon s WHERE s.chelle_id_salon=? OR (COALESCE(s.chelle_id_salon,0)=0 AND s.shom_chelle_salon=?))
				OR EXISTS(SELECT 1 FROM nakh_salon n WHERE n.chelle_id_nakh_salon=? OR (COALESCE(n.chelle_id_nakh_salon,0)=0 AND n.shom_chelle_nakh_salon=?))
				OR EXISTS(SELECT 1 FROM production_waste w WHERE w.chelle_id_waste=? OR (COALESCE(w.chelle_id_waste,0)=0 AND w.shom_chelle=?))`,
				entry.ID, oldShom, entry.ID, oldShom, entry.ID, oldShom, entry.ID, oldShom,
			).Scan(&downstreamUse); err != nil {
				writeSave(w, err)
				return
			}
			if downstreamUse {
				fail(w, http.StatusConflict, "این چله در تخصیص ماشین، گردش نخ سالن، تولید یا ضایعات استفاده شده است؛ اصلاح مستقیم آن مجاز نیست")
				return
			}
		}
		if identityChanged {
			var returnedBeam bool
			if err := txQueryRow(a.dialect, tx, `SELECT EXISTS(SELECT 1 FROM chelle c WHERE c.id_chelle=? AND EXISTS(
				SELECT 1 FROM empty_beam_out e WHERE `+emptyBeamReturnMatch+`))`, entry.ID).Scan(&returnedBeam); err != nil {
				writeSave(w, err)
				return
			}
			if returnedBeam {
				fail(w, http.StatusConflict, "هویت این چله به سابقه برگشت نورد متصل است و قابل تغییر نیست")
				return
			}
		}
		if entry.Weight < oldWeight-salonWeftEpsilon {
			stock, err := a.readSalonMaterialStock(tx, oldMachine, entry.ID, oldShom)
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

	// The authoritative warper-yarn check is inside the same transaction and
	// after the stock lock. A prior UI/API pre-check alone is race-prone.
	sent, returned, err := a.warperYarnAmountsTx(tx, warper, owner, entry.Hambaft, yarn, entry.ID)
	if err != nil {
		writeSave(w, err)
		return
	}
	if sent <= 0 {
		fail(w, http.StatusBadRequest, "برای این مالک، هم‌بافت و نوع نخ هیچ خروجی به چله‌پیچ انتخاب‌شده ثبت نشده است")
		return
	}
	if returned+entry.Weight > sent+salonWeftEpsilon {
		fail(w, http.StatusBadRequest, fmt.Sprintf("وزن چله از مانده نخ نزد چله‌پیچ بیشتر است؛ مانده قابل ثبت %.3f کیلوگرم", sent-returned))
		return
	}

	if entry.ID == 0 || beam != oldBeam || warper != oldWarper || entry.BeamExitID > 0 {
		query := `SELECT e.id_empty_beam_out ` + chelleReturnableExits + ` AND e.kod_navard=?`
		args := []any{entry.ID, warper, beam}
		if entry.BeamExitID > 0 {
			query += ` AND e.id_empty_beam_out=?`
			args = append(args, entry.BeamExitID)
		}
		var exitID int64
		if err := txQueryRow(a.dialect, tx, query+` LIMIT 1`, args...).Scan(&exitID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				fail(w, http.StatusConflict, "این نورد خروجِ باز برای چله‌پیچ انتخاب‌شده ندارد؛ فهرست نوردها را دوباره بررسی کنید")
			} else {
				writeSave(w, err)
			}
			return
		}
	}

	var result sql.Result
	if entry.ID > 0 {
		result, err = txExec(a.dialect, tx, `UPDATE chelle SET shom_chelle=?, nakh_chelle=?, w_chelle=?, pich_chelle=?, mosh_chelle=?, hambaft_chelle=?, codnavard_chelle=? WHERE id_chelle=?`, entry.ShomChelle, yarn, entry.Weight, warper, owner, entry.Hambaft, beam, entry.ID)
	} else {
		result, err = txExec(a.dialect, tx, `INSERT INTO chelle (tarikh_chelle,shom_chelle,nakh_chelle,w_chelle,pich_chelle,mosh_chelle,hambaft_chelle,codnavard_chelle,machin_chelle) VALUES (?,?,?,?,?,?,?,?,?)`, jalaliToday(), entry.ShomChelle, yarn, entry.Weight, warper, owner, entry.Hambaft, beam, "")
	}
	if err != nil {
		writeSave(w, err)
		return
	}
	if entry.ID > 0 {
		if affected, err := result.RowsAffected(); err != nil || affected != 1 {
			if err != nil {
				writeSave(w, err)
			} else {
				fail(w, http.StatusNotFound, "چلهٔ موردنظر پیدا نشد")
			}
			return
		}
	}
	if err = tx.Commit(); err == nil && entry.ID > 0 {
		a.resolveMismatchReports("operational_chelle_in", entry.ID)
	}
	writeSave(w, err)
}

func (a *app) warperYarnAmountsTx(tx *sql.Tx, warper, owner, hambaft, yarn string, excludeChelleID int64) (float64, float64, error) {
	var sent, returned float64
	if err := txQueryRow(a.dialect, tx, `SELECT COALESCE(SUM(ABS(w_vor_nakh_khor)),0) FROM nakh_khor
		WHERE moshname_nakh_khor=? AND hambaft_nakh_khor=? AND nakh_name_nakh_khor=?
		AND COALESCE(destination_type_nakh_khor,'warper')='warper'
		AND (COALESCE(NULLIF(owner_mosh_nakh_khor,''),moshname_nakh_khor)=? OR COALESCE(NULLIF(owner_mosh_nakh_khor,''),moshname_nakh_khor)=moshname_nakh_khor)`,
		warper, hambaft, yarn, owner).Scan(&sent); err != nil {
		return 0, 0, err
	}
	if err := txQueryRow(a.dialect, tx, `SELECT COALESCE(SUM(w_chelle),0) FROM chelle
		WHERE pich_chelle=? AND mosh_chelle=? AND hambaft_chelle=? AND nakh_chelle=? AND id_chelle<>?`,
		warper, owner, hambaft, yarn, excludeChelleID).Scan(&returned); err != nil {
		return 0, 0, err
	}
	return sent, returned, nil
}
