package main

import (
	"net/http"
	"strconv"
	"strings"
)

func exportListQuery(r *http.Request, query string) string {
	if r.URL.Query().Get("all") == "1" {
		for _, limit := range []string{" LIMIT 200", " LIMIT 300", " LIMIT 500"} {
			query = strings.TrimSuffix(query, limit)
		}
	}
	return query
}

func (a *app) writeSalonList(w http.ResponseWriter, r *http.Request) {
	params := r.URL.Query()
	var rollID int64
	var args []any
	if params.Has("roll_code") {
		code := machineDigits(strings.Trim(params.Get("roll_code"), " \t\r\n\u200e\u200f"))
		var err error
		rollID, err = strconv.ParseInt(code, 10, 64)
		if err != nil || rollID <= 0 || strings.HasPrefix(code, "+") {
			fail(w, http.StatusBadRequest, "کد طاقه باید یک عدد صحیح مثبت باشد")
			return
		}
		args = append(args, rollID)
	}
	rows, err := a.query(salonListQuery(params.Get("all") == "1", rollID), args...)
	writeRows(w, rows, err, []string{"id", "tarikh", "metr", "weight", "machine", "user", "kala", "ham_pod", "ham_chelle", "shom_chelle", "kala_id", "chelle_id", "tar_percent", "pod_percent"})
}

func salonListQuery(all bool, rollID int64) string {
	query := `SELECT s.id_salon, s.tarikh_salon, s.metr_salon, s.w_salon, s.machin_salon, s.user_salon, s.kala_salon, s.ham_pod_salon, s.ham_chelle_salon, s.shom_chelle_salon, COALESCE(k.id_kala_name,0), COALESCE(s.chelle_id_salon,0), COALESCE(s.tar_percent_salon,50), COALESCE(s.pod_percent_salon,50) FROM salon s LEFT JOIN kala_name k ON k.name_kala_name=s.kala_salon`
	if rollID > 0 {
		query += ` WHERE s.id_salon=?`
	} else if all {
		query += ` ORDER BY s.id_salon ASC`
	} else {
		query += ` ORDER BY s.id_salon DESC LIMIT 200`
	}
	return query
}

func reportInvoiceLimit(r *http.Request) int {
	if r.URL.Query().Get("all") == "1" {
		return 0
	}
	return 200
}
