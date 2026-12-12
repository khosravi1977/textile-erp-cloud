package main

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
)

// rejectOperationalExpenseMutation prevents source changes until the matching
// workspace and typed-core ledger reversal lifecycle is implemented.
func (a *app) rejectOperationalExpenseMutation(w http.ResponseWriter, id int64) bool {
	var existing int
	err := a.queryRow(`SELECT 1 FROM h_rozmare WHERE id_h_rozmare=?`, id).Scan(&existing)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, http.StatusNotFound, "رکورد هزینه پیدا نشد")
		return true
	}
	if err != nil {
		writeSave(w, err)
		return true
	}
	fail(w, http.StatusConflict, "ویرایش و حذف هزینه عملیاتی موقتاً غیرفعال است؛ ابتدا باید سند متناظر در حسابداری با ثبت برگشت کنترل‌شده اصلاح شود")
	return true
}

// expenseByID fails closed because deleting the source row without reversing
// the financial workspace and typed-core postings would orphan ledger history.
func (a *app) expenseByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	id, parseErr := strconv.ParseInt(pathLast(r.URL.Path), 10, 64)
	if parseErr != nil || id <= 0 {
		fail(w, http.StatusBadRequest, "شناسه هزینه معتبر نیست")
		return
	}
	a.rejectOperationalExpenseMutation(w, id)
}
