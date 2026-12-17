package main

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// gereAvailableQuery keeps chelles that have never been knotted out of the
// assignment form. A chelle may lose its active machine when a newer beam is
// tied to that machine, but its historical gere record still proves it belongs
// to one machine and must not be offered for another machine.
const gereAvailableQuery = `SELECT c.id_chelle, c.shom_chelle, c.w_chelle, c.hambaft_chelle
	FROM chelle c
	WHERE COALESCE(c.machin_chelle,'')=''
	  AND NOT EXISTS (
		SELECT 1 FROM gere g
		WHERE COALESCE(g.chelle_id_gere,0)=c.id_chelle
		   OR (COALESCE(g.chelle_id_gere,0)=0
		       AND LOWER(TRIM(COALESCE(g.shom_chelle_gere,'')))<>''
		       AND LOWER(TRIM(g.shom_chelle_gere))=LOWER(TRIM(COALESCE(c.shom_chelle,''))))
	  )
	ORDER BY c.id_chelle DESC`

type gereAssignmentError struct{ message string }

func (e *gereAssignmentError) Error() string { return e.message }

func canonicalGereMachine(value string) string {
	if canonical, err := canonicalMachineNumber(value); err == nil {
		return canonical
	}
	return normalizeStoredMachine(value)
}

func sameGereMachine(left, right string) bool {
	return sameText(canonicalGereMachine(left), canonicalGereMachine(right))
}

// validateGereAssignmentTx enforces one machine per chelle inside the write
// transaction. Locking the chelle row on Postgres serialises concurrent knot
// requests for the same chelle, so two machines cannot both pass the check and
// insert their own historical assignment.
func (a *app) validateGereAssignmentTx(tx *sql.Tx, chelleID int64, shom, machine string, oldChelleID int64, oldMachine string, gereID int64) error {
	lockQuery := `SELECT COALESCE(machin_chelle,'') FROM chelle WHERE id_chelle=?`
	if a.dialect == "postgres" {
		lockQuery += ` FOR UPDATE`
	}
	var assignedMachine string
	if err := txQueryRow(a.dialect, tx, lockQuery, chelleID).Scan(&assignedMachine); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return &gereAssignmentError{message: "چله انتخاب‌شده معتبر نیست"}
		}
		return err
	}
	if strings.TrimSpace(assignedMachine) != "" && !sameGereMachine(assignedMachine, machine) && oldChelleID != chelleID {
		return &gereAssignmentError{message: "چله انتخاب‌شده هم‌اکنون روی ماشین دیگری فعال است"}
	}

	rows, err := tx.Query(rebind(a.dialect, `SELECT COALESCE(g.machin_gere,''), COALESCE(g.shom_chelle_gere,''), COALESCE(g.chelle_id_gere,0)
		FROM gere g
		WHERE g.id_gere<>?
		  AND (COALESCE(g.chelle_id_gere,0)=?
		       OR (COALESCE(g.chelle_id_gere,0)=0
		           AND LOWER(TRIM(COALESCE(g.shom_chelle_gere,'')))<>''
		           AND LOWER(TRIM(g.shom_chelle_gere))=LOWER(TRIM(?))))`), gereID, chelleID, shom)
	if err != nil {
		return err
	}
	defer rows.Close()

	unchangedLegacyEdit := gereID > 0 && oldChelleID == chelleID && sameGereMachine(oldMachine, machine)
	for rows.Next() {
		var rowMachine, rowShom string
		var rowChelleID int64
		if err := rows.Scan(&rowMachine, &rowShom, &rowChelleID); err != nil {
			return err
		}
		if rowChelleID != chelleID && !sameText(rowShom, shom) {
			continue
		}
		rowMachine = strings.TrimSpace(rowMachine)
		if rowMachine == "" || sameGereMachine(rowMachine, machine) {
			continue
		}
		if unchangedLegacyEdit {
			continue
		}
		return &gereAssignmentError{message: fmt.Sprintf("این چله قبلاً روی ماشین %s گره خورده است و نمی‌توان آن را روی ماشین %s گره زد", canonicalGereMachine(rowMachine), machine)}
	}
	return rows.Err()
}
