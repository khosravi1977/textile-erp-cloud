package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strings"
	"time"
)

type offlineUserView struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

type offlineLabelView struct {
	Header        string `json:"header"`
	DefaultHeader string `json:"default_header"`
}

type offlineMachineFormulaView struct {
	Machine    string  `json:"machine,omitempty"`
	TarPercent float64 `json:"tar_percent"`
	PodPercent float64 `json:"pod_percent"`
}

type offlineActiveChelleView struct {
	ChelleID   int64   `json:"chelle_id"`
	ShomChelle string  `json:"shom_chelle"`
	Hambaft    string  `json:"hambaft"`
	Machine    string  `json:"machine"`
	Weight     float64 `json:"weight"`
}

type offlineRecentChelleView struct {
	ChelleID   int64   `json:"chelle_id"`
	ShomChelle string  `json:"shom_chelle"`
	Hambaft    string  `json:"hambaft"`
	Weight     float64 `json:"weight"`
}

type offlineMachineLastRollView struct {
	RollCode   int64   `json:"roll_code"`
	Tarikh     string  `json:"tarikh"`
	KalaID     int64   `json:"kala_id"`
	Kala       string  `json:"kala"`
	ChelleID   int64   `json:"chelle_id"`
	ShomChelle string  `json:"shom_chelle"`
	HamChelle  string  `json:"ham_chelle"`
	HamPod     string  `json:"ham_pod"`
	TarPercent float64 `json:"tar_percent"`
	PodPercent float64 `json:"pod_percent"`
}

type offlineMachineView struct {
	Machine       string                      `json:"machine"`
	Formula       offlineMachineFormulaView   `json:"formula"`
	ActiveChelle  *offlineActiveChelleView    `json:"active_chelle"`
	RecentChelles []offlineRecentChelleView   `json:"recent_chelles"`
	LastRoll      *offlineMachineLastRollView `json:"last_roll"`
}

type offlinePodOption struct {
	Hambaft    string  `json:"hambaft"`
	Yarn       string  `json:"yarn"`
	Owner      string  `json:"owner"`
	Balance    float64 `json:"balance"`
	Available  float64 `json:"available"`
	Selectable bool    `json:"selectable"`
}

type offlineChelleView struct {
	ChelleID     int64              `json:"chelle_id"`
	ShomChelle   string             `json:"shom_chelle"`
	Hambaft      string             `json:"hambaft"`
	Machine      string             `json:"machine"`
	Weight       float64            `json:"weight"`
	WarpBalance  float64            `json:"warp_balance"`
	WeftBalance  float64            `json:"weft_balance"`
	WeftShortage float64            `json:"weft_shortage"`
	PodOptions   []offlinePodOption `json:"pod_options"`
}

type offlineChelleFormulaView struct {
	ID         int64   `json:"id"`
	ChelleID   int64   `json:"chelle_id"`
	Machine    string  `json:"machine"`
	ShomChelle string  `json:"shom_chelle"`
	KalaName   string  `json:"kala_name"`
	HamChelle  string  `json:"ham_chelle"`
	HamPod     string  `json:"ham_pod"`
	TarPercent float64 `json:"tar_percent"`
	PodPercent float64 `json:"pod_percent"`
	UpdatedAt  string  `json:"updated_at"`
}

type offlineFormulasView struct {
	ChelleFormulas  []offlineChelleFormulaView  `json:"chelle_formulas"`
	MachineFormulas []offlineMachineFormulaView `json:"machine_formulas"`
}

type offlineLeaseBrief struct {
	LeaseID    string `json:"lease_id"`
	Username   string `json:"username"`
	Status     string `json:"status"`
	EntityType string `json:"entity_type"`
	StartCode  int64  `json:"start_code"`
	EndCode    int64  `json:"end_code"`
	NextCode   int64  `json:"next_code"`
}

type offlineSnapshotDigest struct {
	Machines     []offlineMachineView `json:"machines"`
	Products     []lookupItem         `json:"products"`
	LabelHeaders []lookupItem         `json:"label_headers"`
	Chelles      []offlineChelleView  `json:"chelles"`
	Formulas     offlineFormulasView  `json:"formulas"`
	Label        offlineLabelView     `json:"label"`
}

type offlineSnapshot struct {
	Success         bool                 `json:"success"`
	ContractVersion int                  `json:"contract_version"`
	SnapshotVersion string               `json:"snapshot_version"`
	GeneratedAt     string               `json:"generated_at"`
	User            offlineUserView      `json:"user"`
	Label           offlineLabelView     `json:"label"`
	Machines        []offlineMachineView `json:"machines"`
	Products        []lookupItem         `json:"products"`
	LabelHeaders    []lookupItem         `json:"label_headers"`
	Chelles         []offlineChelleView  `json:"chelles"`
	Formulas        offlineFormulasView  `json:"formulas"`
	Leases          []offlineLeaseBrief  `json:"leases"`
}

type offlineChelleRow struct {
	ID      int64
	Shom    string
	Hambaft string
	Weight  float64
}

func (a *app) offlineSalonBootstrap(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		fail(w, http.StatusMethodNotAllowed, "این روش درخواست پشتیبانی نمی‌شود")
		return
	}
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	session, ok := a.currentSession(r)
	if !ok || strings.TrimSpace(session.Username) == "" {
		fail(w, http.StatusUnauthorized, "نشست شما معتبر نیست. دوباره وارد شوید.")
		return
	}
	deviceID := strings.TrimSpace(r.URL.Query().Get("device_id"))
	if deviceID != "" && offlineValidDeviceID(deviceID) {
		if err := a.offlineSalonDeviceTouch(deviceID, session.Username, "", strings.TrimSpace(r.URL.Query().Get("app_version"))); err != nil {
			fail(w, http.StatusInternalServerError, "ثبت وضعیت دستگاه انجام نشد")
			return
		}
	} else {
		deviceID = ""
	}
	snapshot, err := a.buildOfflineSalonSnapshot(deviceID)
	if err != nil {
		fail(w, http.StatusInternalServerError, "آماده‌سازی اطلاعات آفلاین انجام نشد")
		return
	}
	if err := a.offlineReserveWeftSnapshot(&snapshot, deviceID); err != nil {
		fail(w, http.StatusInternalServerError, "قفل موجودی پود برای اپ آفلاین انجام نشد")
		return
	}
	snapshot.Success = true
	snapshot.ContractVersion = offlineContractVersion
	snapshot.User = offlineUserView{ID: session.UserID, Username: session.Username, Role: session.Role}
	ownedLeases := []offlineLeaseBrief{}
	for _, lease := range snapshot.Leases {
		if lease.Username == session.Username {
			ownedLeases = append(ownedLeases, lease)
		}
	}
	snapshot.Leases = ownedLeases
	digest := offlineSnapshotDigest{
		Machines: snapshot.Machines, Products: snapshot.Products, LabelHeaders: snapshot.LabelHeaders,
		Chelles: snapshot.Chelles, Formulas: snapshot.Formulas, Label: snapshot.Label,
	}
	raw, err := json.Marshal(digest)
	if err != nil {
		fail(w, http.StatusInternalServerError, "آماده‌سازی اطلاعات آفلاین انجام نشد")
		return
	}
	sum := sha256.Sum256(raw)
	snapshot.GeneratedAt = time.Now().UTC().Format(time.RFC3339)
	snapshot.SnapshotVersion = snapshot.GeneratedAt + "-" + hex.EncodeToString(sum[:])[:16]
	writeJSON(w, snapshot)
}

func (a *app) buildOfflineSalonSnapshot(deviceID string) (offlineSnapshot, error) {
	snapshot := offlineSnapshot{
		Machines: []offlineMachineView{}, Products: []lookupItem{}, LabelHeaders: []lookupItem{},
		Chelles: []offlineChelleView{}, Leases: []offlineLeaseBrief{},
		Formulas: offlineFormulasView{ChelleFormulas: []offlineChelleFormulaView{}, MachineFormulas: []offlineMachineFormulaView{}},
	}
	header := defaultLabelHeader
	var stored string
	if err := a.queryRow(`SELECT COALESCE(setting_value,'') FROM app_settings WHERE setting_key=?`, labelHeaderSettingKey).Scan(&stored); err == nil {
		header = stored
	} else if !errors.Is(err, sql.ErrNoRows) {
		return snapshot, err
	}
	snapshot.Label = offlineLabelView{Header: header, DefaultHeader: defaultLabelHeader}
	snapshot.Products = a.lookup("kala_name", "id_kala_name", "name_kala_name")
	snapshot.LabelHeaders = a.lookup("label_header_name", "id_label_header", "name_label_header")
	machines, err := a.offlineSnapshotMachines()
	if err != nil {
		return snapshot, err
	}
	type chelleKey struct {
		id            int64
		machine, shom string
	}
	seenChelle := map[chelleKey]bool{}
	chelleIDs := []int64{}
	addChelle := func(row offlineChelleRow, machine string) error {
		key := chelleKey{id: row.ID, machine: machine, shom: strings.ToLower(strings.TrimSpace(row.Shom))}
		if seenChelle[key] {
			return nil
		}
		seenChelle[key] = true
		stock, err := a.readSalonMaterialStock(nil, machine, row.ID, row.Shom)
		if err != nil {
			return err
		}
		pods, err := a.offlineSnapshotPodOptions(machine, row.ID, row.Shom, stock)
		if err != nil {
			return err
		}
		if row.ID > 0 {
			chelleIDs = append(chelleIDs, row.ID)
		}
		snapshot.Chelles = append(snapshot.Chelles, offlineChelleView{
			ChelleID: row.ID, ShomChelle: row.Shom, Hambaft: row.Hambaft, Machine: machine,
			Weight: row.Weight, WarpBalance: roundKilogram(stock.warpBalance),
			WeftBalance: roundKilogram(stock.weftBalance()), WeftShortage: roundKilogram(stock.weftShortage),
			PodOptions: pods,
		})
		return nil
	}
	for _, machine := range machines {
		formula, err := a.offlineSnapshotMachineFormula(machine)
		if err != nil {
			return snapshot, err
		}
		var active *offlineActiveChelleView
		activeRow, hasActive, err := a.offlineSnapshotActiveChelle(machine)
		if err != nil {
			return snapshot, err
		}
		if hasActive {
			active = &offlineActiveChelleView{
				ChelleID: activeRow.ID, ShomChelle: activeRow.Shom, Hambaft: activeRow.Hambaft,
				Machine: machine, Weight: activeRow.Weight,
			}
			if err := addChelle(activeRow, machine); err != nil {
				return snapshot, err
			}
		}
		recent := []offlineRecentChelleView{}
		for _, item := range a.recentMachineChelles(machine, 2) {
			row, found, err := a.offlineSnapshotFindChelle(item.ID, item.Shom)
			if err != nil {
				return snapshot, err
			}
			if !found {
				row = offlineChelleRow{ID: item.ID, Shom: item.Shom}
			}
			if row.ID <= 0 {
				row.ID = item.ID
			}
			if row.Shom == "" {
				row.Shom = item.Shom
			}
			recent = append(recent, offlineRecentChelleView{
				ChelleID: row.ID, ShomChelle: row.Shom, Hambaft: row.Hambaft, Weight: row.Weight,
			})
			if err := addChelle(row, machine); err != nil {
				return snapshot, err
			}
		}
		lastRoll, lastRollChelle, chelleFound, hasLastRoll, err := a.offlineSnapshotLastRoll(machine)
		if err != nil {
			return snapshot, err
		}
		if hasLastRoll && chelleFound {
			if err := addChelle(lastRollChelle, machine); err != nil {
				return snapshot, err
			}
		}
		snapshot.Machines = append(snapshot.Machines, offlineMachineView{
			Machine: machine, Formula: formula, ActiveChelle: active, RecentChelles: recent,
			LastRoll: lastRoll,
		})
	}
	formulas, err := a.offlineSnapshotFormulas(chelleIDs)
	if err != nil {
		return snapshot, err
	}
	snapshot.Formulas = formulas
	if deviceID != "" {
		rows, err := a.query(`SELECT lease_id, username, status, entity_type, start_code, end_code, next_code
			FROM offline_code_leases WHERE device_id=? AND entity_type=?
			ORDER BY id DESC`, deviceID, offlineEntityProductionRoll)
		if err != nil {
			return snapshot, err
		}
		defer rows.Close()
		for rows.Next() {
			var item offlineLeaseBrief
			if err := rows.Scan(&item.LeaseID, &item.Username, &item.Status, &item.EntityType, &item.StartCode, &item.EndCode, &item.NextCode); err != nil {
				return snapshot, err
			}
			snapshot.Leases = append(snapshot.Leases, item)
		}
		if err := rows.Err(); err != nil {
			return snapshot, err
		}
	}
	return snapshot, nil
}

// offlineSnapshotLastRoll mirrors salon/defaults: the newest production roll
// for the machine, joined to its product and chelle record so the offline form
// can recall the last product, beam, warp, weft and percentages without network.
func (a *app) offlineSnapshotLastRoll(machine string) (*offlineMachineLastRollView, offlineChelleRow, bool, bool, error) {
	where, args := machineWhere("s.machin_salon", machine)
	roll := offlineMachineLastRollView{}
	err := a.queryRow(`SELECT s.id_salon, COALESCE(s.tarikh_salon,''), COALESCE(k.id_kala_name,0), COALESCE(s.kala_salon,''),
		COALESCE(s.chelle_id_salon,0), COALESCE(s.shom_chelle_salon,''), COALESCE(s.ham_chelle_salon,''), COALESCE(s.ham_pod_salon,''),
		COALESCE(s.tar_percent_salon,50), COALESCE(s.pod_percent_salon,50)
		FROM salon s LEFT JOIN kala_name k ON k.name_kala_name=s.kala_salon
		WHERE `+where+` ORDER BY s.id_salon DESC LIMIT 1`, args...).
		Scan(&roll.RollCode, &roll.Tarikh, &roll.KalaID, &roll.Kala, &roll.ChelleID, &roll.ShomChelle, &roll.HamChelle, &roll.HamPod, &roll.TarPercent, &roll.PodPercent)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, offlineChelleRow{}, false, false, nil
	}
	if err != nil {
		return nil, offlineChelleRow{}, false, false, err
	}
	roll.Tarikh = strings.TrimSpace(roll.Tarikh)
	roll.Kala = strings.TrimSpace(roll.Kala)
	roll.ShomChelle = strings.TrimSpace(roll.ShomChelle)
	roll.HamChelle = strings.TrimSpace(roll.HamChelle)
	roll.HamPod = strings.TrimSpace(roll.HamPod)
	roll.TarPercent, roll.PodPercent, _ = normalizedFormula(roll.TarPercent, roll.PodPercent)

	row, found, err := a.offlineSnapshotFindChelle(roll.ChelleID, roll.ShomChelle)
	if err != nil {
		return nil, offlineChelleRow{}, false, false, err
	}
	if found {
		roll.ChelleID = row.ID
		if roll.ShomChelle == "" {
			roll.ShomChelle = row.Shom
		}
		if roll.HamChelle == "" {
			roll.HamChelle = row.Hambaft
		}
		row.Shom = roll.ShomChelle
		row.Hambaft = roll.HamChelle
	} else {
		row = offlineChelleRow{ID: roll.ChelleID, Shom: roll.ShomChelle, Hambaft: roll.HamChelle}
	}
	return &roll, row, found, true, nil
}

func (a *app) offlineSnapshotMachines() ([]string, error) {
	order := machineOrder(a.dialect, "machine")
	rows, err := a.query(`SELECT machine FROM (SELECT DISTINCT TRIM(machine) AS machine FROM (
		SELECT machin_gere AS machine FROM gere WHERE COALESCE(TRIM(machin_gere),'')<>''
		UNION ALL
		SELECT machine AS machine FROM machine_formul WHERE COALESCE(TRIM(machine),'')<>''
		UNION ALL
		SELECT machin_chelle AS machine FROM chelle WHERE COALESCE(TRIM(machin_chelle),'')<>''
	) offline_machines WHERE COALESCE(TRIM(machine),'')<>'') distinct_machines ORDER BY ` + order)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	machines := []string{}
	seen := map[string]bool{}
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		machine := strings.TrimSpace(normalizeStoredMachine(raw))
		if machine == "" || seen[machine] {
			continue
		}
		seen[machine] = true
		machines = append(machines, machine)
	}
	return machines, rows.Err()
}

func (a *app) offlineSnapshotMachineFormula(machine string) (offlineMachineFormulaView, error) {
	view := offlineMachineFormulaView{TarPercent: 50, PodPercent: 50}
	where, args := machineWhere("machine", machine)
	err := a.queryRow(`SELECT COALESCE(tar_percent,50), COALESCE(pod_percent,50)
		FROM machine_formul WHERE `+where+` ORDER BY id_formul DESC LIMIT 1`, args...).
		Scan(&view.TarPercent, &view.PodPercent)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return view, err
	}
	view.TarPercent, view.PodPercent, _ = normalizedFormula(view.TarPercent, view.PodPercent)
	return view, nil
}

const offlineSnapshotChelleCols = `SELECT id_chelle, COALESCE(shom_chelle,''), COALESCE(hambaft_chelle,''), COALESCE(w_chelle,0) FROM chelle`

func scanOfflineChelleRow(row *sql.Row) (offlineChelleRow, bool, error) {
	var out offlineChelleRow
	err := row.Scan(&out.ID, &out.Shom, &out.Hambaft, &out.Weight)
	if errors.Is(err, sql.ErrNoRows) {
		return out, false, nil
	}
	if err != nil {
		return out, false, err
	}
	out.Shom = strings.TrimSpace(out.Shom)
	out.Hambaft = strings.TrimSpace(out.Hambaft)
	return out, true, nil
}

func (a *app) offlineSnapshotFindChelle(chelleID int64, shom string) (offlineChelleRow, bool, error) {
	if chelleID > 0 {
		row, found, err := scanOfflineChelleRow(a.queryRow(offlineSnapshotChelleCols+` WHERE id_chelle=?`, chelleID))
		if err != nil || found {
			return row, found, err
		}
	}
	shom = strings.TrimSpace(shom)
	if shom == "" {
		return offlineChelleRow{}, false, nil
	}
	return scanOfflineChelleRow(a.queryRow(offlineSnapshotChelleCols+` WHERE TRIM(shom_chelle)=? ORDER BY id_chelle DESC LIMIT 1`, shom))
}

// offlineSnapshotActiveChelle mirrors the production-hall active beam view:
// the latest gere row for the machine joined to its chelle, falling back to
// the latest chelle directly assigned to that machine.
func (a *app) offlineSnapshotActiveChelle(machine string) (offlineChelleRow, bool, error) {
	where, args := machineWhere("g.machin_gere", machine)
	var chelleID int64
	var shom string
	err := a.queryRow(`SELECT COALESCE(g.chelle_id_gere,0), COALESCE(g.shom_chelle_gere,'')
		FROM gere g WHERE `+where+` AND (COALESCE(g.chelle_id_gere,0)>0 OR COALESCE(g.shom_chelle_gere,'')<>'')
		ORDER BY COALESCE(g.tarikh_gere,'') DESC, g.id_gere DESC LIMIT 1`, args...).Scan(&chelleID, &shom)
	if err == nil {
		row, found, findErr := a.offlineSnapshotFindChelle(chelleID, shom)
		if findErr != nil {
			return row, false, findErr
		}
		if found {
			return row, true, nil
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return offlineChelleRow{}, false, err
	}
	where, args = machineWhere("machin_chelle", machine)
	return scanOfflineChelleRow(a.queryRow(offlineSnapshotChelleCols+` WHERE `+where+` ORDER BY id_chelle DESC LIMIT 1`, args...))
}

func (a *app) offlineSnapshotPodOptions(machine string, chelleID int64, shom string, stock salonMaterialStock) ([]offlinePodOption, error) {
	query, args := salonWeftBalances(machine, chelleID, shom)
	rows, err := a.query(query+`SELECT hambaft,yarn,owner,balance FROM balances
		WHERE hambaft<>'' AND (balance>? OR balance<?)
		ORDER BY (balance>?) DESC, last_entry DESC`,
		append(args, salonWeftEpsilon, -salonWeftEpsilon, salonWeftEpsilon)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []offlinePodOption{}
	for rows.Next() {
		var hambaft, yarn, owner string
		var balance float64
		if err := rows.Scan(&hambaft, &yarn, &owner, &balance); err != nil {
			return nil, err
		}
		available := math.Max(0, math.Min(balance, stock.weftBalance()))
		items = append(items, offlinePodOption{
			Hambaft: hambaft, Yarn: yarn, Owner: owner,
			Balance: roundKilogram(balance), Available: roundKilogram(available),
			Selectable: available > salonWeftEpsilon,
		})
	}
	return items, rows.Err()
}

func (a *app) offlineSnapshotFormulas(chelleIDs []int64) (offlineFormulasView, error) {
	out := offlineFormulasView{ChelleFormulas: []offlineChelleFormulaView{}, MachineFormulas: []offlineMachineFormulaView{}}
	if len(chelleIDs) > 0 {
		holders := strings.TrimSuffix(strings.Repeat("?,", len(chelleIDs)), ",")
		args := make([]any, len(chelleIDs))
		for i, id := range chelleIDs {
			args[i] = id
		}
		rows, err := a.query(`SELECT id_formul, chelle_id, COALESCE(machine,''), COALESCE(shom_chelle,''),
			COALESCE(kala_name,''), COALESCE(ham_chelle,''), COALESCE(ham_pod,''),
			COALESCE(tar_percent,50), COALESCE(pod_percent,50), COALESCE(updated_at,'')
			FROM chelle_formul WHERE chelle_id IN (`+holders+`) ORDER BY id_formul`, args...)
		if err != nil {
			return out, err
		}
		for rows.Next() {
			var item offlineChelleFormulaView
			if err := rows.Scan(&item.ID, &item.ChelleID, &item.Machine, &item.ShomChelle, &item.KalaName,
				&item.HamChelle, &item.HamPod, &item.TarPercent, &item.PodPercent, &item.UpdatedAt); err != nil {
				_ = rows.Close()
				return out, err
			}
			out.ChelleFormulas = append(out.ChelleFormulas, item)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return out, err
		}
		if err := rows.Close(); err != nil {
			return out, err
		}
	}
	rows, err := a.query(`SELECT COALESCE(machine,''), COALESCE(tar_percent,50), COALESCE(pod_percent,50)
		FROM machine_formul ORDER BY ` + machineOrder(a.dialect, "machine"))
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var item offlineMachineFormulaView
		if err := rows.Scan(&item.Machine, &item.TarPercent, &item.PodPercent); err != nil {
			return out, err
		}
		out.MachineFormulas = append(out.MachineFormulas, item)
	}
	return out, rows.Err()
}
