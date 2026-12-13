package main

import (
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const (
	formulaApplyNone     = "none"
	formulaApplyMatching = "matching"
	formulaApplyAll      = "all"
)

func (a *app) formulas(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		// Machine identifiers are free text in this cycle (for example 5, M-1 or
		// a loom name), so the numeric prefix is only a sort key. Casting the raw
		// column to a number fails on every list request once one named machine
		// exists, which made saved formulas disappear from this page.
		rows, err := a.query(`SELECT mf.id_formul, mf.machine, COALESCE(mf.tar_percent,50), COALESCE(mf.pod_percent,50), COALESCE(mf.tozih_formul,''),
			(SELECT COUNT(DISTINCT cf.shom_chelle) FROM chelle_formul cf WHERE cf.machine=mf.machine),
			(SELECT COUNT(*) FROM salon s WHERE s.machin_salon=mf.machine)
			FROM machine_formul mf ORDER BY ` + machineOrder(a.dialect, "mf.machine"))
		writeRows(w, rows, err, []string{"id", "machine", "tar_percent", "pod_percent", "tozih", "beams", "rolls"})
	case http.MethodPost:
		var p struct {
			ID         int64   `json:"id"`
			Machine    string  `json:"machine"`
			TarPercent float64 `json:"tar_percent"`
			PodPercent float64 `json:"pod_percent"`
			Tozih      string  `json:"tozih"`
			// ApplyExisting asks this save to also rewrite the percentages that are
			// already recorded for this machine: "matching" only touches beams and
			// rolls still on the previous machine default, "all" every one of them.
			ApplyExisting string `json:"apply_existing"`
		}
		if !decode(w, r, &p) {
			return
		}
		machine, machineErr := canonicalMachineNumber(p.Machine)
		if machineErr != nil {
			fail(w, 400, machineErr.Error())
			return
		}
		p.Machine = machine
		if p.Machine == "" || p.TarPercent < 0 || p.PodPercent < 0 || absFloat((p.TarPercent+p.PodPercent)-100) > 0.001 {
			fail(w, 400, "جمع درصد تار و پود باید دقیقاً ۱۰۰ باشد")
			return
		}
		scope := normalizeFormulaApplyScope(p.ApplyExisting)
		tx, err := a.db.Begin()
		if err != nil {
			fail(w, 500, err.Error())
			return
		}
		defer tx.Rollback()
		oldMachine := ""
		previousTar, previousPod := 50.0, 50.0
		previousTozih := ""
		hasPrevious := false
		if p.ID > 0 {
			if scanErr := txQueryRow(a.dialect, tx, `SELECT COALESCE(machine,''),COALESCE(tar_percent,50),COALESCE(pod_percent,50),COALESCE(tozih_formul,'') FROM machine_formul WHERE id_formul=?`, p.ID).
				Scan(&oldMachine, &previousTar, &previousPod, &previousTozih); scanErr == nil {
				hasPrevious = true
			}
		} else if scanErr := txQueryRow(a.dialect, tx, `SELECT COALESCE(machine,''),COALESCE(tar_percent,50),COALESCE(pod_percent,50),COALESCE(tozih_formul,'') FROM machine_formul WHERE machine=?`, p.Machine).
			Scan(&oldMachine, &previousTar, &previousPod, &previousTozih); scanErr == nil {
			hasPrevious = true
		}
		percentagesChanged := absFloat(previousTar-p.TarPercent) > 0.001 || absFloat(previousPod-p.PodPercent) > 0.001
		sameMachine := !hasPrevious || oldMachine == p.Machine
		if hasPrevious && (percentagesChanged || oldMachine != p.Machine) {
			if err = a.archiveMachineFormulaTx(tx, oldMachine, previousTar, previousPod, previousTozih, "فرمول پیش‌فرض ماشین بازنویسی شد"); err != nil {
				fail(w, 500, err.Error())
				return
			}
		}
		if p.ID > 0 {
			_, err = txExec(a.dialect, tx, `UPDATE machine_formul SET machine=?, tar_percent=?, pod_percent=?, tozih_formul=? WHERE id_formul=?`, p.Machine, p.TarPercent, p.PodPercent, p.Tozih, p.ID)
		} else {
			_, err = txExec(a.dialect, tx, `INSERT INTO machine_formul (machine, tar_percent, pod_percent, tozih_formul) VALUES (?,?,?,?)
				ON CONFLICT(machine) DO UPDATE SET tar_percent=excluded.tar_percent, pod_percent=excluded.pod_percent, tozih_formul=excluded.tozih_formul`, p.Machine, p.TarPercent, p.PodPercent, p.Tozih)
		}
		beams, rolls := int64(0), int64(0)
		// The apply scope is an explicit, confirmed instruction from the user, so
		// it must run even when the percentages were already saved unchanged in an
		// earlier request. Tying it to percentagesChanged silently ignored the
		// roll-out after a first plain save stored the new values.
		if err == nil && scope != formulaApplyNone && sameMachine {
			beams, rolls, err = a.applyMachineFormulaTx(tx, p.Machine, previousTar, previousPod, p.TarPercent, p.PodPercent, scope)
		}
		if err == nil {
			err = a.rebuildMachineConsumptionTx(tx, p.Machine)
		}
		if err == nil && oldMachine != "" && oldMachine != p.Machine {
			err = a.rebuildMachineConsumptionTx(tx, oldMachine)
		}
		if err != nil {
			fail(w, 500, err.Error())
			return
		}
		if err = tx.Commit(); err != nil {
			fail(w, 500, err.Error())
			return
		}
		writeJSON(w, record{"success": true, "message": formulaSaveMessage(scope, beams, rolls), "beams": beams, "rolls": rolls})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// machineOrder builds an ORDER BY fragment for a free-text machine column.
// SQLite silently treats non-numeric text as 0 when casting to a number, but
// PostgreSQL rejects the whole statement, so the numeric branch is guarded
// there and named machines keep their place after the numbered ones.
func machineOrder(dialect, column string) string {
	if dialect == "postgres" {
		return fmt.Sprintf("CASE WHEN %[1]s ~ '^[0-9]+$' THEN CAST(%[1]s AS BIGINT) END NULLS LAST, %[1]s", column)
	}
	return fmt.Sprintf("CAST(%[1]s AS REAL), %[1]s", column)
}

func normalizeFormulaApplyScope(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case formulaApplyAll:
		return formulaApplyAll
	case formulaApplyMatching, "previous", "old_default", "same":
		return formulaApplyMatching
	default:
		return formulaApplyNone
	}
}

func formulaSaveMessage(scope string, beams, rolls int64) string {
	if scope == formulaApplyNone {
		return "فرمول پیش‌فرض ماشین ذخیره شد"
	}
	if beams == 0 && rolls == 0 {
		return "فرمول پیش‌فرض ماشین ذخیره شد؛ چله یا طاقه‌ای برای اعمال پیدا نشد"
	}
	return fmt.Sprintf("فرمول پیش‌فرض ماشین ذخیره شد و روی %d چله و %d طاقه ثبت‌شده اعمال شد", beams, rolls)
}

func (a *app) archiveMachineFormulaTx(tx *sql.Tx, machine string, tar, pod float64, tozih, reason string) error {
	_, err := txExec(a.dialect, tx, `INSERT INTO machine_formul_archive (machine,canonical_machine,tar_percent,pod_percent,tozih_formul,reason)
		VALUES (?,?,?,?,?,?)`, machine, machine, tar, pod, tozih, reason)
	return err
}

func (a *app) machineFormulaTargetsTx(tx *sql.Tx, machine string, oldTar, oldPod float64, scope string) (int64, int64, error) {
	machine = strings.TrimSpace(machine)
	if machine == "" || scope == formulaApplyNone {
		return 0, 0, nil
	}
	beamWhere, beamArgs := "machine=?", []any{machine}
	rollWhere, rollArgs := "machin_salon=?", []any{machine}
	if scope == formulaApplyMatching {
		beamWhere += " AND ABS(COALESCE(tar_percent,50)-?)<=0.001 AND ABS(COALESCE(pod_percent,50)-?)<=0.001"
		beamArgs = append(beamArgs, oldTar, oldPod)
		rollWhere += " AND ABS(COALESCE(tar_percent_salon,50)-?)<=0.001 AND ABS(COALESCE(pod_percent_salon,50)-?)<=0.001"
		rollArgs = append(rollArgs, oldTar, oldPod)
	}
	var beams, rolls int64
	if err := txQueryRow(a.dialect, tx, `SELECT COUNT(DISTINCT shom_chelle) FROM chelle_formul WHERE `+beamWhere, beamArgs...).Scan(&beams); err != nil {
		return 0, 0, err
	}
	if err := txQueryRow(a.dialect, tx, `SELECT COUNT(*) FROM salon WHERE `+rollWhere, rollArgs...).Scan(&rolls); err != nil {
		return 0, 0, err
	}
	return beams, rolls, nil
}

// applyMachineFormulaTx rewrites the percentages already recorded for a machine
// after the user (or the customer) explicitly approved the new formula. It never
// runs on its own: the save handler passes the scope that the form confirmed.
func (a *app) applyMachineFormulaTx(tx *sql.Tx, machine string, oldTar, oldPod, newTar, newPod float64, scope string) (int64, int64, error) {
	beams, rolls, err := a.machineFormulaTargetsTx(tx, machine, oldTar, oldPod, scope)
	if err != nil || scope == formulaApplyNone || (beams == 0 && rolls == 0) {
		return beams, rolls, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	beamWhere, beamArgs := "machine=?", []any{newTar, newPod, now, machine}
	rollWhere, rollArgs := "machin_salon=?", []any{newTar, newPod, machine}
	if scope == formulaApplyMatching {
		beamWhere += " AND ABS(COALESCE(tar_percent,50)-?)<=0.001 AND ABS(COALESCE(pod_percent,50)-?)<=0.001"
		beamArgs = append(beamArgs, oldTar, oldPod)
		rollWhere += " AND ABS(COALESCE(tar_percent_salon,50)-?)<=0.001 AND ABS(COALESCE(pod_percent_salon,50)-?)<=0.001"
		rollArgs = append(rollArgs, oldTar, oldPod)
	}
	if _, err := txExec(a.dialect, tx, `UPDATE chelle_formul SET tar_percent=?,pod_percent=?,updated_at=? WHERE `+beamWhere, beamArgs...); err != nil {
		return 0, 0, err
	}
	if _, err := txExec(a.dialect, tx, `UPDATE salon SET tar_percent_salon=?,pod_percent_salon=? WHERE `+rollWhere, rollArgs...); err != nil {
		return 0, 0, err
	}
	return beams, rolls, nil
}
