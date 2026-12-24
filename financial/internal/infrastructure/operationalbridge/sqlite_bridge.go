package operationalbridge

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	_ "github.com/lib/pq"
	_ "modernc.org/sqlite"
)

type Bridge struct {
	db      *sql.DB
	conn    *sql.Conn
	dialect string
}

var safeSchemaName = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

type LookupRow struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type OperationalOutInvoice struct {
	ID           int64   `json:"id_f_khor"`
	Date         string  `json:"tarikh_f_khor"`
	Number       string  `json:"shom_f_khor"`
	CustomerName string  `json:"mosh_f_khor"`
	KalaName     string  `json:"kala_name"`
	PieceCount   int64   `json:"piece_count"`
	Meter        float64 `json:"metr_salon"`
	Weight       float64 `json:"w_salon"`
}

type YarnTxn struct {
	ID           int64   `json:"id"`
	Date         string  `json:"date"`
	DocNo        string  `json:"doc_no"`
	CustomerName string  `json:"customer_name"`
	YarnName     string  `json:"yarn_name"`
	Weight       float64 `json:"weight"`
	Type         string  `json:"type"`
}

type ExpenseRow struct {
	ID          int64   `json:"id"`
	Date        string  `json:"date"`
	Title       string  `json:"title"`
	Operator    string  `json:"operator_name"`
	Weaver      string  `json:"weaver_name"`
	Amount      float64 `json:"amount"`
	Description string  `json:"description"`
	DocNo       string  `json:"doc_no"`
	// Paying account chosen in the operational expense form; the financial
	// sync stamps verifiedPayment from it so the supervisor payment check
	// clears without a second financial-side save.
	PayAccountID   string `json:"pay_account"`
	PayAccountName string `json:"pay_account_name"`
}

type MiscIncomingRow struct {
	ID           int64  `json:"id"`
	Date         string `json:"date"`
	Operation    string `json:"operation_type"`
	ItemName     string `json:"item_name"`
	ItemNo       string `json:"item_no"`
	FromLocation string `json:"from_location"`
	ToLocation   string `json:"to_location"`
	Person       string `json:"person"`
	Status       string `json:"status"`
	Description  string `json:"description"`
	ReturnDate   string `json:"return_date"`
}

type SparePartStockRow struct {
	ID          int64   `json:"id"`
	Date        string  `json:"date"`
	PartName    string  `json:"part_name"`
	PartNumber  string  `json:"part_number"`
	Quantity    float64 `json:"quantity"`
	Condition   string  `json:"condition_status"`
	VendorName  string  `json:"vendor_name"`
	Description string  `json:"description"`
}

type ChelleIncomingRow struct {
	ID           int64   `json:"id"`
	Date         string  `json:"date"`
	DocNo        string  `json:"doc_no"`
	YarnName     string  `json:"yarn_name"`
	Weight       float64 `json:"weight"`
	Warper       string  `json:"warper"`
	CustomerName string  `json:"customer_name"`
	Hambaft      string  `json:"hambaft"`
	Navard       string  `json:"navard"`
	Machine      string  `json:"machine"`
}

type FinancialMismatchReport struct {
	SourceType  string
	SourceID    string
	InvoiceNo   string
	InvoiceKind string
	Title       string
	Message     string
	ReportedBy  string
}

func NewFromEnv() (*Bridge, error) {
	if dsn := strings.TrimSpace(os.Getenv("OPERATIONAL_DATABASE_URL")); dsn != "" {
		if err := validateOperationalDatabaseDSN(os.Getenv("APP_ENV"), dsn); err != nil {
			return nil, err
		}
		return openPostgresBridge(dsn)
	}
	driver := strings.ToLower(strings.TrimSpace(getEnv("OPERATIONAL_DB_DRIVER", "postgres")))
	if driver == "postgres" || driver == "pg" || driver == "postgresql" {
		host := getEnv("DB_HOST", "localhost")
		port := getEnv("DB_PORT", "5432")
		user := getEnv("DB_USER", "erp_user")
		password, err := operationalBridgeDBPassword()
		if err != nil {
			return nil, err
		}
		dbName := getEnv("DB_NAME", "textile_erp")
		sslMode := getEnv("DB_SSLMODE", "disable")
		dsn := "host=" + host + " port=" + port + " user=" + user + " password=" + password + " dbname=" + dbName + " sslmode=" + sslMode
		return openPostgresBridge(dsn)
	}
	path := strings.TrimSpace(os.Getenv("OPERATIONAL_SQLITE_PATH"))
	if path == "" {
		path = strings.TrimSpace(os.Getenv("OPERATIONAL_DB_PATH"))
	}
	if path == "" {
		path = "F:/project/12/deploy_clean/database.db"
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	if err = db.Ping(); err != nil {
		_ = db.Close()
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	return &Bridge{db: db, dialect: "sqlite"}, nil
}

func openPostgresBridge(dsn string) (*Bridge, error) {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, err
	}
	maxOpen := 5
	maxIdle := 1
	if value, err := strconv.Atoi(getEnv("OPERATIONAL_DB_MAX_OPEN_CONNS", "5")); err == nil && value > 0 {
		maxOpen = value
	}
	if value, err := strconv.Atoi(getEnv("OPERATIONAL_DB_MAX_IDLE_CONNS", "1")); err == nil && value >= 0 {
		maxIdle = value
	}
	db.SetMaxOpenConns(maxOpen)
	db.SetMaxIdleConns(maxIdle)
	db.SetConnMaxLifetime(5 * time.Minute)
	db.SetConnMaxIdleTime(time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Bridge{db: db, dialect: "postgres"}, nil
}

func operationalBridgeDBPassword() (string, error) {
	appEnv := strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV")))
	if appEnv == "development" || appEnv == "test" {
		return getEnv("DB_PASSWORD", "change_me"), nil
	}
	password := strings.TrimSpace(os.Getenv("DB_PASSWORD"))
	if isInsecureProductionCredential(password, 16) {
		return "", errors.New("DB_PASSWORD must contain at least 16 secure characters in production")
	}
	return password, nil
}

var operationalDSNPasswordPattern = regexp.MustCompile(`(?i)(?:^|\s)password\s*=\s*(?:'((?:[^'\\]|\\.)*)'|([^\s]+))`)

func postgresDSNPassword(dsn string) (string, bool) {
	dsn = strings.TrimSpace(dsn)
	lower := strings.ToLower(dsn)
	if strings.HasPrefix(lower, "postgres://") || strings.HasPrefix(lower, "postgresql://") {
		parsed, err := url.Parse(dsn)
		if err != nil || parsed.User == nil {
			return "", false
		}
		password, ok := parsed.User.Password()
		return password, ok && password != ""
	}
	match := operationalDSNPasswordPattern.FindStringSubmatch(dsn)
	if len(match) == 0 {
		return "", false
	}
	if match[1] != "" {
		password := strings.ReplaceAll(match[1], `\'`, `'`)
		password = strings.ReplaceAll(password, `\\`, `\`)
		return password, password != ""
	}
	return match[2], match[2] != ""
}

func validateOperationalDatabaseDSN(appEnv, dsn string) error {
	if strings.ToLower(strings.TrimSpace(appEnv)) == "development" || strings.ToLower(strings.TrimSpace(appEnv)) == "test" {
		return nil
	}
	password, ok := postgresDSNPassword(dsn)
	if !ok || isInsecureProductionCredential(password, 16) {
		return errors.New("OPERATIONAL_DATABASE_URL must contain a secure database password in production")
	}
	return nil
}

func isInsecureProductionCredential(value string, minLen int) bool {
	value = strings.TrimSpace(value)
	if len(value) < minLen {
		return true
	}
	lower := strings.ToLower(value)
	for _, marker := range []string{"change_this", "change_me", "admin123", "local-secret", "secret-change", "password123"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func (b *Bridge) query(q string, args ...any) (*sql.Rows, error) {
	if len(args) > 0 && args[len(args)-1] == -1 && strings.HasSuffix(strings.TrimSpace(q), "LIMIT ?") {
		q = strings.TrimSuffix(strings.TrimSpace(q), "LIMIT ?")
		args = args[:len(args)-1]
	}
	if b.conn != nil {
		return b.conn.QueryContext(context.Background(), rebind(b.dialect, q), args...)
	}
	return b.db.Query(rebind(b.dialect, q), args...)
}

func (b *Bridge) exec(q string, args ...any) (sql.Result, error) {
	if b.conn != nil {
		return b.conn.ExecContext(context.Background(), rebind(b.dialect, q), args...)
	}
	return b.db.Exec(rebind(b.dialect, q), args...)
}

func (b *Bridge) ForCompany(ctx context.Context, companyID int64) (*Bridge, func(), error) {
	if b == nil || b.db == nil || companyID <= 0 {
		return nil, func() {}, sql.ErrConnDone
	}
	clone := *b
	if b.dialect != "postgres" {
		return &clone, func() {}, nil
	}
	conn, err := b.db.Conn(ctx)
	if err != nil {
		return nil, func() {}, err
	}
	var schemaName string
	if err := conn.QueryRowContext(ctx, `
		SELECT schema_name
		FROM public.operational_tenants
		WHERE external_company_id=$1 AND active=1
		ORDER BY id DESC
		LIMIT 1
	`, companyID).Scan(&schemaName); err != nil {
		_ = conn.Close()
		return nil, func() {}, err
	}
	schemaName = strings.TrimSpace(schemaName)
	if !safeSchemaName.MatchString(schemaName) {
		_ = conn.Close()
		return nil, func() {}, errors.New("invalid operational tenant schema")
	}
	if _, err := conn.ExecContext(ctx, `SELECT set_config('app.company_id', $1, false), set_config('search_path', $2 || ', public', false)`, strconv.FormatInt(companyID, 10), schemaName); err != nil {
		_ = conn.Close()
		return nil, func() {}, err
	}
	clone.conn = conn
	return &clone, func() {
		_, _ = conn.ExecContext(context.Background(), `RESET app.company_id`)
		_, _ = conn.ExecContext(context.Background(), `RESET search_path`)
		_ = conn.Close()
	}, nil
}

func rebind(dialect, q string) string {
	if dialect != "postgres" {
		return q
	}
	var out strings.Builder
	out.Grow(len(q) + 8)
	inSingle := false
	idx := 1
	for i := 0; i < len(q); i++ {
		ch := q[i]
		if ch == '\'' {
			inSingle = !inSingle
			out.WriteByte(ch)
			continue
		}
		if ch == '?' && !inSingle {
			out.WriteByte('$')
			out.WriteString(strconv.Itoa(idx))
			idx++
			continue
		}
		out.WriteByte(ch)
	}
	return out.String()
}

func (b *Bridge) Close() error {
	if b == nil || b.db == nil {
		return nil
	}
	return b.db.Close()
}

func (b *Bridge) Customers() ([]LookupRow, error) {
	return b.lookup(`SELECT id_mosh_name, COALESCE(name_mosh,'') FROM mosh_name ORDER BY name_mosh`)
}

func (b *Bridge) CreateCustomer(name string) (LookupRow, error) {
	return b.createLookup("mosh_name", "id_mosh_name", "name_mosh", name)
}

func (b *Bridge) KalaItems() ([]LookupRow, error) {
	return b.lookup(`SELECT id_kala_name, COALESCE(name_kala_name,'') FROM kala_name ORDER BY name_kala_name`)
}

func (b *Bridge) CreateKalaItem(name string) (LookupRow, error) {
	return b.createLookup("kala_name", "id_kala_name", "name_kala_name", name)
}

func (b *Bridge) YarnItems() ([]LookupRow, error) {
	return b.lookup(`SELECT id_nakh_name, COALESCE(name_nakh_name,'') FROM nakh_name ORDER BY name_nakh_name`)
}

func (b *Bridge) CreateYarnItem(name string) (LookupRow, error) {
	return b.createLookup("nakh_name", "id_nakh_name", "name_nakh_name", name)
}

func (b *Bridge) createLookup(table, idCol, nameCol, name string) (LookupRow, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return LookupRow{}, errors.New("name is required")
	}
	if b.dialect == "postgres" {
		if _, err := b.exec("INSERT INTO "+table+" ("+nameCol+") VALUES (?) ON CONFLICT ("+nameCol+") DO NOTHING", name); err != nil {
			return LookupRow{}, err
		}
	} else {
		if _, err := b.exec("INSERT OR IGNORE INTO "+table+" ("+nameCol+") VALUES (?)", name); err != nil {
			return LookupRow{}, err
		}
	}
	rows, err := b.query("SELECT "+idCol+", COALESCE("+nameCol+",'') FROM "+table+" WHERE "+nameCol+" = ? LIMIT 1", name)
	if err != nil {
		return LookupRow{}, err
	}
	defer rows.Close()
	if !rows.Next() {
		return LookupRow{}, errors.New("created lookup item could not be reloaded")
	}
	var row LookupRow
	if err := rows.Scan(&row.ID, &row.Name); err != nil {
		return LookupRow{}, err
	}
	return row, rows.Err()
}

func (b *Bridge) lookup(q string) ([]LookupRow, error) {
	rows, err := b.query(q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]LookupRow, 0, 200)
	for rows.Next() {
		var r LookupRow
		if err := rows.Scan(&r.ID, &r.Name); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (b *Bridge) OutInvoices(limit int) ([]OperationalOutInvoice, error) {
	if limit == 0 {
		limit = 300
	}
	rows, err := b.query(`
		SELECT
			MIN(f.id_f_khor) AS id_f_khor,
			MIN(COALESCE(f.tarikh_f_khor,'')) AS tarikh_f_khor,
			TRIM(COALESCE(f.shom_f_khor,'')) AS shom_f_khor,
			MIN(COALESCE(f.mosh_f_khor,'')) AS mosh_f_khor,
			MIN(COALESCE(NULLIF(f.kala_name_f_khor,''), s.kala_salon, '')) AS kala_name,
			COUNT(*) AS piece_count,
			COALESCE(SUM(s.metr_salon),0) AS metr_salon,
			COALESCE(SUM(s.w_salon),0) AS w_salon
		FROM f_khor f
		LEFT JOIN salon s ON CAST(s.id_salon AS TEXT)=CAST(f.taghe_cod_f_khor AS TEXT)
		WHERE TRIM(COALESCE(f.shom_f_khor,'')) <> ''
		GROUP BY TRIM(COALESCE(f.shom_f_khor,''))
		ORDER BY MIN(f.id_f_khor) DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]OperationalOutInvoice, 0)
	for rows.Next() {
		var r OperationalOutInvoice
		if err := rows.Scan(&r.ID, &r.Date, &r.Number, &r.CustomerName, &r.KalaName, &r.PieceCount, &r.Meter, &r.Weight); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (b *Bridge) YarnIncoming(limit int) ([]YarnTxn, error) {
	return b.yarnTxns("nakh_vor", "id_nakh_vor", "tarikh_nakh_vor", "hambaft_nakh_vor", "moshname_nakh_vor", "nakh_name_nakh_vor", "w_vor_nakh_vor", "incoming", limit)
}

func (b *Bridge) YarnOutgoing(limit int) ([]YarnTxn, error) {
	return b.yarnTxns("nakh_khor", "id_nakh_khor", "tarikh_nakh_khor", "hambaft_nakh_khor", "moshname_nakh_khor", "nakh_name_nakh_khor", "w_vor_nakh_khor", "outgoing", limit)
}

func (b *Bridge) yarnTxns(table, idCol, dateCol, docCol, customerCol, yarnCol, weightCol, typ string, limit int) ([]YarnTxn, error) {
	if limit == 0 {
		limit = 300
	}
	q := "SELECT " + idCol + ", COALESCE(" + dateCol + ",''), COALESCE(" + docCol + ",''), COALESCE(" + customerCol + ",''), COALESCE(" + yarnCol + ",''), COALESCE(" + weightCol + ",0) FROM " + table + " ORDER BY " + idCol + " DESC LIMIT ?"
	rows, err := b.query(q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]YarnTxn, 0)
	for rows.Next() {
		var r YarnTxn
		if err := rows.Scan(&r.ID, &r.Date, &r.DocNo, &r.CustomerName, &r.YarnName, &r.Weight); err != nil {
			return nil, err
		}
		r.Type = typ
		out = append(out, r)
	}
	return out, rows.Err()
}

func (b *Bridge) Expenses(limit int) ([]ExpenseRow, error) {
	if limit == 0 {
		limit = 300
	}
	rows, err := b.query(`
		SELECT id_h_rozmare, COALESCE(tarikh_h_rozmare,''), COALESCE(onvan_hazine,''), COALESCE(operator_name,''),
		       COALESCE(weaver_name,''), COALESCE(mablagh_h_rozmare,0), COALESCE(tozih_h_rozmare,''), COALESCE(shomare_sanad,''),
		       COALESCE(pay_account,''), COALESCE(pay_account_name,'')
		FROM h_rozmare
		ORDER BY id_h_rozmare DESC
		LIMIT ?
	`, limit)
	if err != nil {
		// Older operational schemas predate the paying-account columns; degrade
		// to the legacy shape instead of blocking the whole expense sync until
		// the operational app has migrated.
		rows, err = b.query(`
			SELECT id_h_rozmare, COALESCE(tarikh_h_rozmare,''), COALESCE(onvan_hazine,''), COALESCE(operator_name,''),
			       COALESCE(weaver_name,''), COALESCE(mablagh_h_rozmare,0), COALESCE(tozih_h_rozmare,''), COALESCE(shomare_sanad,''),
			       '', ''
			FROM h_rozmare
			ORDER BY id_h_rozmare DESC
			LIMIT ?
		`, limit)
		if err != nil {
			return nil, err
		}
	}
	defer rows.Close()
	out := make([]ExpenseRow, 0)
	for rows.Next() {
		var r ExpenseRow
		if err := rows.Scan(&r.ID, &r.Date, &r.Title, &r.Operator, &r.Weaver, &r.Amount, &r.Description, &r.DocNo, &r.PayAccountID, &r.PayAccountName); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (b *Bridge) MiscIncoming(limit int) ([]MiscIncomingRow, error) {
	if limit == 0 {
		limit = 300
	}
	if !b.tableExists("v_kh_moto") {
		return []MiscIncomingRow{}, nil
	}
	rows, err := b.query(`
		SELECT id, COALESCE(tarikh_v_kh_moto,''), COALESCE(operation_type,''), COALESCE(name_kala,''),
		       COALESCE(shomare_kala,''), COALESCE(from_location,''), COALESCE(to_location,''),
		       COALESCE(person,''), COALESCE(status,''), COALESCE(tozih_v_kh_moto,''), COALESCE(tarikh_bazgasht,'')
		FROM v_kh_moto
		ORDER BY id DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]MiscIncomingRow, 0)
	for rows.Next() {
		var r MiscIncomingRow
		if err := rows.Scan(&r.ID, &r.Date, &r.Operation, &r.ItemName, &r.ItemNo, &r.FromLocation, &r.ToLocation, &r.Person, &r.Status, &r.Description, &r.ReturnDate); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (b *Bridge) tableExists(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	var n int
	var err error
	if b.dialect == "postgres" {
		rows, queryErr := b.query(`SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=current_schema() AND table_name=?`, name)
		if queryErr != nil {
			return false
		}
		defer rows.Close()
		if rows.Next() {
			err = rows.Scan(&n)
		} else {
			err = rows.Err()
		}
	} else {
		err = b.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, name).Scan(&n)
	}
	return err == nil && n > 0
}

func (b *Bridge) SparePartsInventory(limit int) ([]SparePartStockRow, error) {
	if limit == 0 {
		limit = 300
	}
	rows, err := b.query(`
		SELECT spi.id_spare_inventory,
		       COALESCE(spi.updated_at, spi.created_at, '') AS date,
		       COALESCE(sp.name_spare_part, spi.part_name, '') AS part_name,
		       COALESCE(spi.part_number, sp.part_number_spare_part, '') AS part_number,
		       COALESCE(spi.quantity, 0) AS quantity,
		       COALESCE(spi.condition_status, '') AS condition_status,
		       COALESCE(spi.vendor_name, '') AS vendor_name,
		       COALESCE(spi.description, '') AS description
		FROM spare_parts_inventory spi
		LEFT JOIN spare_part sp ON sp.id_spare_part = spi.spare_part_id
		ORDER BY spi.id_spare_inventory DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SparePartStockRow, 0)
	for rows.Next() {
		var r SparePartStockRow
		if err := rows.Scan(&r.ID, &r.Date, &r.PartName, &r.PartNumber, &r.Quantity, &r.Condition, &r.VendorName, &r.Description); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (b *Bridge) ChelleIncoming(limit int) ([]ChelleIncomingRow, error) {
	if limit == 0 {
		limit = 300
	}
	rows, err := b.query(`
		SELECT id_chelle,
		       COALESCE(tarikh_chelle, '') AS date,
		       COALESCE(shom_chelle, '') AS doc_no,
		       COALESCE(nakh_chelle, '') AS yarn_name,
		       COALESCE(w_chelle, 0) AS weight,
		       COALESCE(pich_chelle, '') AS warper,
		       COALESCE(mosh_chelle, '') AS customer_name,
		       COALESCE(hambaft_chelle, '') AS hambaft,
		       COALESCE(codnavard_chelle, '') AS navard,
		       COALESCE(machin_chelle, '') AS machine
		FROM chelle
		ORDER BY id_chelle DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ChelleIncomingRow, 0)
	for rows.Next() {
		var r ChelleIncomingRow
		if err := rows.Scan(&r.ID, &r.Date, &r.DocNo, &r.YarnName, &r.Weight, &r.Warper, &r.CustomerName, &r.Hambaft, &r.Navard, &r.Machine); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (b *Bridge) ReportFinancialMismatch(report FinancialMismatchReport) error {
	if b == nil {
		return sql.ErrConnDone
	}
	if b.dialect == "postgres" {
		if _, err := b.exec(`CREATE TABLE IF NOT EXISTS financial_mismatch_reports (id BIGSERIAL PRIMARY KEY, source_type TEXT NOT NULL, source_id TEXT NOT NULL, invoice_no TEXT, invoice_kind TEXT, title TEXT NOT NULL, message TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'open', reported_by TEXT, reported_at TEXT)`); err != nil {
			return err
		}
	} else {
		if _, err := b.exec(`CREATE TABLE IF NOT EXISTS financial_mismatch_reports (id INTEGER PRIMARY KEY AUTOINCREMENT, source_type TEXT NOT NULL, source_id TEXT NOT NULL, invoice_no TEXT, invoice_kind TEXT, title TEXT NOT NULL, message TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'open', reported_by TEXT, reported_at TEXT)`); err != nil {
			return err
		}
	}
	sourceType := strings.TrimSpace(report.SourceType)
	sourceID := strings.TrimSpace(report.SourceID)
	reportedAt := time.Now().UTC().Format(time.RFC3339)
	if result, err := b.exec(`UPDATE financial_mismatch_reports SET invoice_no=?, invoice_kind=?, title=?, message=?, reported_by=?, reported_at=? WHERE source_type=? AND source_id=? AND COALESCE(status,'open')='open'`,
		strings.TrimSpace(report.InvoiceNo),
		strings.TrimSpace(report.InvoiceKind),
		strings.TrimSpace(report.Title),
		strings.TrimSpace(report.Message),
		strings.TrimSpace(report.ReportedBy),
		reportedAt,
		sourceType,
		sourceID,
	); err == nil {
		if affected, err := result.RowsAffected(); err == nil && affected > 0 {
			return nil
		}
	}
	_, err := b.exec(`INSERT INTO financial_mismatch_reports (source_type, source_id, invoice_no, invoice_kind, title, message, status, reported_by, reported_at) VALUES (?,?,?,?,?,?,'open',?,?)`,
		sourceType,
		sourceID,
		strings.TrimSpace(report.InvoiceNo),
		strings.TrimSpace(report.InvoiceKind),
		strings.TrimSpace(report.Title),
		strings.TrimSpace(report.Message),
		strings.TrimSpace(report.ReportedBy),
		reportedAt,
	)
	return err
}

type MismatchReportRow struct {
	ID          int64  `json:"id"`
	SourceType  string `json:"source_type"`
	SourceID    string `json:"source_id"`
	InvoiceNo   string `json:"invoice_no"`
	InvoiceKind string `json:"invoice_kind"`
	Title       string `json:"title"`
	Message     string `json:"message"`
	Status      string `json:"status"`
	ReportedBy  string `json:"reported_by"`
	ReportedAt  string `json:"reported_at"`
}

func (b *Bridge) MismatchReports(limit int) ([]MismatchReportRow, error) {
	if b == nil {
		return nil, sql.ErrConnDone
	}
	if limit <= 0 {
		limit = 200
	}
	if err := b.ensureMismatchTable(); err != nil {
		return nil, err
	}
	rows, err := b.query(`SELECT id, source_type, source_id, COALESCE(invoice_no,''), COALESCE(invoice_kind,''), title, message, status, COALESCE(reported_by,''), COALESCE(reported_at,'') FROM financial_mismatch_reports WHERE status IN ('open','resolved') ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]MismatchReportRow, 0, 32)
	for rows.Next() {
		var r MismatchReportRow
		if err := rows.Scan(&r.ID, &r.SourceType, &r.SourceID, &r.InvoiceNo, &r.InvoiceKind, &r.Title, &r.Message, &r.Status, &r.ReportedBy, &r.ReportedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (b *Bridge) SetMismatchReportStatus(id int64, status string) error {
	if b == nil {
		return sql.ErrConnDone
	}
	status = strings.TrimSpace(status)
	if status != "open" && status != "resolved" && status != "closed" {
		return errors.New("invalid mismatch status")
	}
	if err := b.ensureMismatchTable(); err != nil {
		return err
	}
	_, err := b.exec(`UPDATE financial_mismatch_reports SET status=? WHERE id=?`, status, id)
	return err
}

func (b *Bridge) ensureMismatchTable() error {
	if b.dialect == "postgres" {
		_, err := b.exec(`CREATE TABLE IF NOT EXISTS financial_mismatch_reports (id BIGSERIAL PRIMARY KEY, source_type TEXT NOT NULL, source_id TEXT NOT NULL, invoice_no TEXT, invoice_kind TEXT, title TEXT NOT NULL, message TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'open', reported_by TEXT, reported_at TEXT)`)
		return err
	}
	_, err := b.exec(`CREATE TABLE IF NOT EXISTS financial_mismatch_reports (id INTEGER PRIMARY KEY AUTOINCREMENT, source_type TEXT NOT NULL, source_id TEXT NOT NULL, invoice_no TEXT, invoice_kind TEXT, title TEXT NOT NULL, message TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'open', reported_by TEXT, reported_at TEXT)`)
	return err
}

func (b *Bridge) ResolveFinancialMismatch(sourceType, sourceID string) error {
	if b == nil {
		return sql.ErrConnDone
	}
	sourceType = strings.TrimSpace(sourceType)
	sourceID = strings.TrimSpace(sourceID)
	if sourceType == "" || sourceID == "" {
		return nil
	}
	_, err := b.exec(`UPDATE financial_mismatch_reports SET status='resolved' WHERE source_type=? AND source_id=? AND COALESCE(status,'open')='open'`, sourceType, sourceID)
	if err != nil && (strings.Contains(strings.ToLower(err.Error()), "no such table") || strings.Contains(strings.ToLower(err.Error()), "does not exist")) {
		return nil
	}
	return err
}
