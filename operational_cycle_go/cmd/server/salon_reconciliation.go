package main

import (
	"context"
	"database/sql"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

const salonLedgerSQL = `
WITH outgoing AS (
 SELECT *, COALESCE(NULLIF(owner_mosh_nakh_khor,''),moshname_nakh_khor) AS yarn_owner
 FROM nakh_khor
)
SELECT 'warehouse','receipt',id_nakh_vor,tarikh_nakh_vor,w_vor_nakh_vor,
 moshname_nakh_vor,nakh_name_nakh_vor,hambaft_nakh_vor,'','',0,'',0 FROM nakh_vor
UNION ALL SELECT 'warehouse','dispatch',id_nakh_khor,tarikh_nakh_khor,-ABS(w_vor_nakh_khor),
 yarn_owner,nakh_name_nakh_khor,hambaft_nakh_khor,'','',0,'',
 CASE WHEN COALESCE(owner_mosh_nakh_khor,'')='' THEN 1 ELSE 0 END FROM outgoing
UNION ALL SELECT 'warper','dispatch',id_nakh_khor,tarikh_nakh_khor,ABS(w_vor_nakh_khor),
 yarn_owner,nakh_name_nakh_khor,hambaft_nakh_khor,moshname_nakh_khor,'',0,'',
 CASE WHEN COALESCE(owner_mosh_nakh_khor,'')='' THEN 1 ELSE 0 END FROM outgoing
 WHERE COALESCE(destination_type_nakh_khor,'warper')='warper'
UNION ALL SELECT 'warper','beam',id_chelle,tarikh_chelle,-w_chelle,
 mosh_chelle,nakh_chelle,hambaft_chelle,pich_chelle,'',0,shom_chelle,0 FROM chelle WHERE COALESCE(pich_chelle,'')<>''
UNION ALL SELECT 'warehouse','allocation',id_nakh_salon,tarikh_nakh_salon,-w_nakh_salon,
 mosh_name_nakh_salon,nakh_name_nakh_salon,ham_nakh_salon,'',shom_machin_nakh_salon,chelle_id_nakh_salon,shom_chelle_nakh_salon,0 FROM nakh_salon
UNION ALL SELECT 'weft','allocation',id_nakh_salon,tarikh_nakh_salon,w_nakh_salon,
 mosh_name_nakh_salon,nakh_name_nakh_salon,ham_nakh_salon,'',shom_machin_nakh_salon,chelle_id_nakh_salon,shom_chelle_nakh_salon,0 FROM nakh_salon
UNION ALL SELECT 'warp','beam',id_chelle,tarikh_chelle,w_chelle,
 '','','','','',id_chelle,shom_chelle,0 FROM chelle
UNION ALL SELECT 'warp','roll',id_salon,tarikh_salon,
 CASE WHEN w_salon IS NOT NULL AND tar_percent_salon BETWEEN 0 AND 100 THEN -(` + salonWarpRollUsage + `) END,
 '','','','',machin_salon,chelle_id_salon,shom_chelle_salon,
 CASE WHEN ABS(tar_percent_salon+pod_percent_salon-100)<0.000001 THEN 0 ELSE 1 END FROM salon
UNION ALL SELECT 'weft','roll',id_salon,tarikh_salon,
 CASE WHEN w_salon IS NOT NULL AND pod_percent_salon BETWEEN 0 AND 100 THEN -(` + salonWeftRollUsage + `) END,
 '','',ham_pod_salon,'',machin_salon,chelle_id_salon,shom_chelle_salon,
 CASE WHEN ABS(tar_percent_salon+pod_percent_salon-100)<0.000001 THEN 0 ELSE 1 END FROM salon
UNION ALL SELECT CASE WHEN waste_type='tar' THEN 'warp' ELSE 'waste' END,'waste',id_waste,waste_date,-weight,
 '','',waste_type,'',machine,chelle_id_waste,shom_chelle,CASE WHEN waste_type='tar' THEN 0 ELSE 1 END FROM production_waste`

type salonLedgerKey struct {
	Level   string `json:"level"`
	Owner   string `json:"owner,omitempty"`
	Yarn    string `json:"yarn,omitempty"`
	Batch   string `json:"batch,omitempty"`
	Warper  string `json:"warper,omitempty"`
	Machine string `json:"machine,omitempty"`
	Beam    int64  `json:"beam,omitempty"`
}

type salonMovement struct {
	Source     string   `json:"source"`
	ID         int64    `json:"id"`
	Date       string   `json:"date"`
	Change     *float64 `json:"change"`
	Machine    string   `json:"machine,omitempty"`
	BeamNumber string   `json:"beam_number,omitempty"`
	Issue      string   `json:"issue,omitempty"`
}

type salonLedgerDay struct {
	Date      string          `json:"date"`
	Before    *float64        `json:"before"`
	After     *float64        `json:"after"`
	Movements []salonMovement `json:"movements"`
}

type salonLedgerGroup struct {
	salonLedgerKey
	Balance       *float64         `json:"balance"`
	FirstNegative string           `json:"first_negative,omitempty"`
	Uncertain     bool             `json:"uncertain"`
	MovementCount int              `json:"movement_count"`
	LastDate      string           `json:"last_date,omitempty"`
	Abbreviated   bool             `json:"abbreviated"`
	Days          []salonLedgerDay `json:"days"`
}

func salonLedgerDate(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	date, err := normalizeExpenseTarikh(strings.NewReplacer("٠", "0", "١", "1", "٢", "2", "٣", "3", "٤", "4", "٥", "5", "٦", "6", "٧", "7", "٨", "8", "٩", "9").Replace(raw))
	if err != nil || len(date) != 10 || date[:4] < "1200" || date[:4] > "1699" || date[5:7] > "06" && date[8:] == "31" {
		return ""
	}
	return date
}

func readSalonLedger(ctx context.Context, tx *sql.Tx) (map[salonLedgerKey][]salonMovement, error) {
	rows, err := tx.QueryContext(ctx, salonLedgerSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := make(map[salonLedgerKey][]salonMovement)
	for rows.Next() {
		var movement salonMovement
		var key salonLedgerKey
		var date, owner, yarn, batch, warper, machine, number sql.NullString
		var beam sql.NullInt64
		var unknown int
		var kg sql.NullFloat64
		if err := rows.Scan(&key.Level, &movement.Source, &movement.ID, &date, &kg, &owner, &yarn, &batch, &warper, &machine, &beam, &number, &unknown); err != nil {
			return nil, err
		}
		movement.Date = salonLedgerDate(date.String)
		movement.Machine = normalizeStoredMachine(machine.String)
		movement.BeamNumber = strings.TrimSpace(number.String)
		if unknown != 0 {
			movement.Issue = "اطلاعات مالک یا فرمول نیازمند بررسی است"
		}
		switch key.Level {
		case "warehouse", "warper":
			key.Owner, key.Yarn, key.Batch, key.Warper = owner.String, yarn.String, batch.String, warper.String
			if strings.TrimSpace(key.Owner) == "" || strings.TrimSpace(key.Yarn) == "" || strings.TrimSpace(key.Batch) == "" || key.Level == "warper" && strings.TrimSpace(key.Warper) == "" {
				movement.Issue = "کلید مالک، نخ یا هم‌بافت ناقص است"
			}
		case "warp", "weft", "waste":
			key.Beam = beam.Int64
			if key.Level != "warp" {
				key.Machine, key.Batch = movement.Machine, strings.TrimSpace(batch.String)
				if key.Machine == "" || key.Batch == "" {
					movement.Issue = "ماشین یا هم‌بافت مشخص نیست"
				}
			}
			if key.Beam <= 0 {
				movement.Issue = "شناسه چله مشخص نیست"
			}
			if key.Level == "waste" {
				movement.Issue = "ضایعات پود یا مشترک؛ بدون انتساب قطعی به هم‌بافت"
			}
		}
		if movement.Date == "" {
			movement.Issue = "تاریخ سند نامعتبر یا نامشخص است"
		}
		if !kg.Valid || math.IsNaN(kg.Float64) || math.IsInf(kg.Float64, 0) {
			movement.Issue = "وزن یا درصد مصرف معتبر نیست"
		} else {
			movement.Change = &kg.Float64
		}
		entries[key] = append(entries[key], movement)
	}
	return entries, rows.Err()
}

func ledgerWeight(value float64) *float64 {
	rounded := roundKilogram(value)
	return &rounded
}

func summarizeSalonLedger(key salonLedgerKey, entries []salonMovement) salonLedgerGroup {
	group := salonLedgerGroup{salonLedgerKey: key}
	sort.Slice(entries, func(left, right int) bool {
		first, second := entries[left], entries[right]
		if first.Date != second.Date {
			return first.Date < second.Date
		}
		if first.Source != second.Source {
			return first.Source < second.Source
		}
		return first.ID < second.ID
	})
	var balance float64
	valid := true
	for _, entry := range entries {
		if entry.Issue != "" {
			group.Uncertain = true
		}
		if entry.Change == nil || entry.Date == "" {
			valid = false
		}
		if len(group.Days) == 0 || group.Days[len(group.Days)-1].Date != entry.Date {
			day := salonLedgerDay{Date: entry.Date}
			if valid {
				day.Before = ledgerWeight(balance)
			}
			group.Days = append(group.Days, day)
		}
		day := &group.Days[len(group.Days)-1]
		day.Movements = append(day.Movements, entry)
		if valid {
			balance += *entry.Change
			day.After = ledgerWeight(balance)
		} else {
			day.After = nil
		}
	}
	for _, day := range group.Days {
		if day.After != nil && *day.After < 0 {
			group.FirstNegative = day.Date
			break
		}
	}
	if valid {
		group.Balance = ledgerWeight(balance)
	}
	group.MovementCount = len(entries)
	if len(entries) > 0 {
		group.LastDate = entries[len(entries)-1].Date
	}
	group.Abbreviated = group.FirstNegative == "" && !group.Uncertain
	if group.Abbreviated {
		group.Days = nil
	}
	return group
}

func (application *app) salonReconciliation(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "no-store")
	if request.Method != http.MethodGet {
		fail(writer, http.StatusMethodNotAllowed, "فقط خواندن گزارش مجاز است")
		return
	}
	session, ok := application.currentSession(request)
	if !ok {
		fail(writer, http.StatusUnauthorized, "نشست معتبر نیست")
		return
	}
	if session.Role != "admin" && session.Role != "manager" {
		fail(writer, http.StatusForbidden, "گزارش گردش مخصوص مدیر سالن است")
		return
	}
	params := request.URL.Query()
	var roll int64
	if len(params) != 0 {
		var err error
		roll, err = strconv.ParseInt(params.Get("roll"), 10, 64)
		if err != nil || roll <= 0 || len(params) != 1 || len(params["roll"]) != 1 {
			fail(writer, http.StatusBadRequest, "شماره طاقه معتبر نیست")
			return
		}
	}
	ctx, cancel := context.WithTimeout(request.Context(), 15*time.Second)
	defer cancel()
	options := &sql.TxOptions{ReadOnly: true}
	if application.dialect == "postgres" {
		options.Isolation = sql.LevelRepeatableRead
	}
	tx, err := application.db.BeginTx(ctx, options)
	if err != nil {
		fail(writer, http.StatusInternalServerError, "خواندن دفتر گردش ممکن نشد")
		return
	}
	defer tx.Rollback()
	entries, err := readSalonLedger(ctx, tx)
	if err != nil {
		fail(writer, http.StatusInternalServerError, "خواندن اسناد کامل نشد؛ گزارش قابل استناد نیست")
		return
	}
	groups := []salonLedgerGroup{}
	negative, uncertain := 0, 0
	for key, movements := range entries {
		group := summarizeSalonLedger(key, movements)
		if group.Balance != nil && *group.Balance < 0 && key.Level != "waste" {
			negative++
		}
		if group.Uncertain {
			uncertain++
		}
		include := true
		if roll > 0 {
			include = false
			for _, entry := range movements {
				if entry.Source == "roll" && entry.ID == roll {
					include = true
					break
				}
			}
		}
		if include {
			groups = append(groups, group)
		}
	}
	sort.Slice(groups, func(left, right int) bool {
		first, second := groups[left], groups[right]
		if first.Level != second.Level {
			return first.Level < second.Level
		}
		if first.Machine != second.Machine {
			return first.Machine < second.Machine
		}
		if first.Beam != second.Beam {
			return first.Beam < second.Beam
		}
		if first.Batch != second.Batch {
			return first.Batch < second.Batch
		}
		if first.Owner != second.Owner {
			return first.Owner < second.Owner
		}
		if first.Yarn != second.Yarn {
			return first.Yarn < second.Yarn
		}
		return first.Warper < second.Warper
	})
	writeJSON(writer, record{"version": 1, "generated_at": offlineNow(), "groups": groups, "checked": len(entries), "negative": negative, "uncertain": uncertain, "roll": roll})
}
