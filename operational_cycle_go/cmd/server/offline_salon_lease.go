package main

import (
	"database/sql"
	"net/http"
	"regexp"
	"strings"
)

const (
	offlineLeaseDefaultCount = 25
	offlineLeaseMaxCount     = 100
)

var (
	offlineDeviceIDRe = regexp.MustCompile(`^[A-Za-z0-9_.:-]{8,80}$`)
	offlineLeaseIDRe  = regexp.MustCompile(`^[A-Za-z0-9-]{8,64}$`)
)

type offlineLeaseRow struct {
	LeaseID    string
	DeviceID   string
	Username   string
	EntityType string
	StartCode  int64
	EndCode    int64
	NextCode   int64
	Status     string
	CreatedAt  string
	UpdatedAt  string
}

func (lease offlineLeaseRow) view() record {
	return record{
		"lease_id":    lease.LeaseID,
		"entity_type": lease.EntityType,
		"device_id":   lease.DeviceID,
		"username":    lease.Username,
		"start_code":  lease.StartCode,
		"end_code":    lease.EndCode,
		"next_code":   lease.NextCode,
		"status":      lease.Status,
		"issued_at":   lease.CreatedAt,
		"updated_at":  lease.UpdatedAt,
	}
}

func (lease offlineLeaseRow) remaining() int64 {
	if lease.EndCode < lease.NextCode {
		return 0
	}
	return lease.EndCode - lease.NextCode + 1
}

func offlineValidDeviceID(deviceID string) bool {
	return offlineDeviceIDRe.MatchString(deviceID)
}

// offlineSalonDeviceTouch records device presence without lowering stored
// labels/versions when the caller did not provide them.
func (a *app) offlineSalonDeviceTouch(deviceID, username, label, appVersion string) error {
	now := offlineNow()
	_, err := a.exec(`INSERT INTO offline_devices
		(device_id, username, label, app_version, first_seen_at, last_seen_at, last_sync_at)
		VALUES (?,?,?,?,?,?,NULL)
		ON CONFLICT(device_id) DO UPDATE SET
			username=excluded.username,
			label=CASE WHEN excluded.label<>'' THEN excluded.label ELSE offline_devices.label END,
			app_version=CASE WHEN excluded.app_version<>'' THEN excluded.app_version ELSE offline_devices.app_version END,
			last_seen_at=excluded.last_seen_at`,
		deviceID, username, label, appVersion, now, now)
	return err
}

func (a *app) offlineSalonLeaseByID(tx *sql.Tx, leaseID string) (offlineLeaseRow, error) {
	var lease offlineLeaseRow
	query := `SELECT lease_id,device_id,username,entity_type,start_code,end_code,next_code,status,created_at,updated_at
		FROM offline_code_leases WHERE lease_id=?`
	var row *sql.Row
	if tx != nil {
		row = txQueryRow(a.dialect, tx, query, leaseID)
	} else {
		row = a.queryRow(query, leaseID)
	}
	err := row.Scan(&lease.LeaseID, &lease.DeviceID, &lease.Username, &lease.EntityType,
		&lease.StartCode, &lease.EndCode, &lease.NextCode, &lease.Status, &lease.CreatedAt, &lease.UpdatedAt)
	return lease, err
}

func (a *app) offlineSalonCodeLease(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		fail(w, http.StatusMethodNotAllowed, "این روش درخواست پشتیبانی نمی‌شود")
		return
	}
	var p struct {
		DeviceID        string `json:"device_id"`
		EntityType      string `json:"entity_type"`
		Need            string `json:"need"`
		ExistingLeaseID string `json:"existing_lease_id"`
		ClientNextCode  int64  `json:"client_next_code"`
		Count           int    `json:"count"`
		Label           string `json:"label"`
		AppVersion      string `json:"app_version"`
	}
	if !decode(w, r, &p) {
		return
	}
	p.DeviceID = strings.TrimSpace(p.DeviceID)
	p.EntityType = strings.TrimSpace(p.EntityType)
	p.Need = strings.ToLower(strings.TrimSpace(p.Need))
	p.ExistingLeaseID = strings.TrimSpace(p.ExistingLeaseID)
	if !offlineValidDeviceID(p.DeviceID) {
		fail(w, http.StatusBadRequest, "شناسه دستگاه معتبر نیست")
		return
	}
	if p.EntityType != offlineEntityProductionRoll {
		fail(w, http.StatusBadRequest, "نوع موجودیت پشتیبانی نمی‌شود")
		return
	}
	if p.Need == "" {
		p.Need = "ensure"
	}
	if p.Need != "ensure" && p.Need != "more" {
		fail(w, http.StatusBadRequest, "نوع درخواست بازه کد معتبر نیست")
		return
	}
	count := p.Count
	if count == 0 {
		count = offlineLeaseDefaultCount
	}
	if count < 1 {
		count = 1
	}
	if count > offlineLeaseMaxCount {
		count = offlineLeaseMaxCount
	}
	session, ok := a.currentSession(r)
	if !ok || strings.TrimSpace(session.Username) == "" {
		fail(w, http.StatusUnauthorized, "نشست کاربر معتبر نیست؛ دوباره وارد سامانه شوید")
		return
	}
	if err := a.offlineSalonDeviceTouch(p.DeviceID, session.Username, strings.TrimSpace(p.Label), strings.TrimSpace(p.AppVersion)); err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	tx, err := a.db.Begin()
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback()
	if err := a.lockOfflineCodesTx(tx); err != nil {
		fail(w, http.StatusInternalServerError, "آماده‌سازی تخصیص کد طاقه انجام نشد")
		return
	}
	now := offlineNow()
	remainingLease, found, err := a.offlineRemainingLeaseTx(tx, p.DeviceID, session.Username, p.EntityType, p.ExistingLeaseID, p.ClientNextCode)
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if found {
		if err := tx.Commit(); err != nil {
			fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, record{
			"success": true, "contract_version": offlineContractVersion, "reused": true,
			"lease": remainingLease.view(), "remaining": remainingLease.remaining(),
		})
		return
	}
	start, end, err := a.offlineFreeCodeRange(tx, count)
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	leaseID, err := newOfflineUUID()
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	lease := offlineLeaseRow{
		LeaseID: leaseID, DeviceID: p.DeviceID, Username: session.Username, EntityType: p.EntityType,
		StartCode: start, EndCode: end, NextCode: start,
		Status: "active", CreatedAt: now, UpdatedAt: now,
	}
	if _, err := txExec(a.dialect, tx, `INSERT INTO offline_code_leases
		(lease_id, device_id, username, entity_type, start_code, end_code, next_code, status, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?)`,
		lease.LeaseID, lease.DeviceID, lease.Username, lease.EntityType,
		lease.StartCode, lease.EndCode, lease.NextCode, lease.Status, lease.CreatedAt, lease.UpdatedAt); err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := tx.Commit(); err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, record{
		"success":          true,
		"contract_version": offlineContractVersion,
		"reused":           false,
		"lease":            lease.view(),
		"remaining":        lease.remaining(),
	})
}
