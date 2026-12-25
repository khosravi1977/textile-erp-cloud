package main

import (
	"database/sql"
	"net/http"
)

// salonDiscrepancies is a read-only manager view of records the server knows
// need human follow-up: rejected receipts and devices whose latest reported
// local queue is unresolved. It never converts a query error into an empty list.
func (a *app) salonDiscrepancies(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		fail(w, http.StatusMethodNotAllowed, "فقط خواندن گزارش مغایرت‌ها مجاز است")
		return
	}
	session, ok := a.currentSession(r)
	if !ok {
		fail(w, http.StatusUnauthorized, "نشست معتبر نیست")
		return
	}
	if session.Role != "admin" && session.Role != "manager" {
		fail(w, http.StatusForbidden, "گزارش مغایرت‌ها مخصوص مدیر سالن است")
		return
	}
	rows, err := a.query(`SELECT client_uuid,entity_type,device_id,username,error_code,error_message,
		created_at,updated_at FROM offline_sync_receipts
		WHERE status='rejected' ORDER BY updated_at DESC,id DESC LIMIT 100`)
	if err != nil {
		fail(w, http.StatusInternalServerError, "خواندن رکوردهای ردشده انجام نشد")
		return
	}
	defer rows.Close()
	rejected := []record{}
	for rows.Next() {
		var clientUUID, entityType, deviceID, username, createdAt, updatedAt string
		var errorCode, errorMessage sql.NullString
		if err := rows.Scan(&clientUUID, &entityType, &deviceID, &username, &errorCode, &errorMessage, &createdAt, &updatedAt); err != nil {
			fail(w, http.StatusInternalServerError, "خواندن رکوردهای ردشده کامل نشد")
			return
		}
		rejected = append(rejected, record{
			"client_uuid": clientUUID, "entity_type": entityType, "device_id": deviceID,
			"username": username, "error_code": errorCode.String, "error_message": errorMessage.String,
			"created_at": createdAt, "updated_at": updatedAt,
		})
	}
	if err := rows.Err(); err != nil {
		fail(w, http.StatusInternalServerError, "خواندن رکوردهای ردشده کامل نشد")
		return
	}
	blockedDevices, err := a.offlineSalonBlockedQueueDevices(session.Username, true)
	if err != nil {
		fail(w, http.StatusInternalServerError, "خواندن صف دستگاه‌های حل‌نشده انجام نشد")
		return
	}
	tx, err := a.db.Begin()
	if err != nil {
		fail(w, http.StatusInternalServerError, "بررسی موجودی ماشین‌ها انجام نشد")
		return
	}
	stock, err := a.offlineCoordinationStock(tx)
	leases, leasesErr := a.offlineCoordinationLeases(tx)
	_ = tx.Rollback()
	if err != nil {
		fail(w, http.StatusInternalServerError, "بررسی موجودی ماشین‌ها کامل نشد")
		return
	}
	if leasesErr != nil {
		fail(w, http.StatusInternalServerError, "بررسی رزروهای کد کامل نشد")
		return
	}
	stockDiscrepancies := filterSalonStockDiscrepancies(stock)
	revokedLeases := filterSalonRevokedLeaseDiscrepancies(leases)
	writeJSON(w, record{
		"version": 1, "generated_at": offlineNow(),
		"rejected_receipts": rejected, "rejected_count": len(rejected),
		"queue_blocked_devices": blockedDevices, "queue_blocked_device_count": len(blockedDevices),
		"stock_discrepancies": stockDiscrepancies, "stock_discrepancy_count": len(stockDiscrepancies),
		"revoked_lease_discrepancies": revokedLeases, "revoked_lease_discrepancy_count": len(revokedLeases),
	})
}

func filterSalonStockDiscrepancies(stock []record) []record {
	result := []record{}
	for _, item := range stock {
		balanced, ok := item["balanced"].(bool)
		if !ok || !balanced {
			result = append(result, item)
		}
	}
	return result
}

func filterSalonRevokedLeaseDiscrepancies(leases []record) []record {
	result := []record{}
	for _, item := range leases {
		status, _ := item["status"].(string)
		missing, _ := item["without_current_roll"].(int64)
		if status == "revoked" && missing > 0 {
			result = append(result, item)
		}
	}
	return result
}
