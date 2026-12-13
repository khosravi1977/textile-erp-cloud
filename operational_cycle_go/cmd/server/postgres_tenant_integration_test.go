package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func TestPostgresOperationalTenantIsolation(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN is not configured")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	application := &app{db: db, dialect: "postgres", dbLabel: "integration", defaultSchema: "public", sessions: map[string]sessionInfo{}}
	if err := application.initializeTenancy(); err != nil {
		t.Fatalf("initialize operational tenancy: %v", err)
	}

	companyOne := int64(71001)
	companyTwo := int64(71002)
	nameOne := fmt.Sprintf("tenant-one-%d", time.Now().UnixNano())
	nameTwo := fmt.Sprintf("tenant-two-%d", time.Now().UnixNano())
	schemaOne := fmt.Sprintf("tenant_test_%d", companyOne)
	schemaTwo := fmt.Sprintf("tenant_test_%d", companyTwo)
	for _, tenant := range []struct {
		company int64
		name    string
		schema  string
	}{{companyOne, nameOne, schemaOne}, {companyTwo, nameTwo, schemaTwo}} {
		if _, err := db.Exec(`CREATE SCHEMA IF NOT EXISTS ` + quoteIdent(tenant.schema)); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO public.operational_tenants(external_company_id,company_name,schema_name,active) VALUES($1,$2,$3,1) ON CONFLICT(external_company_id) DO UPDATE SET company_name=EXCLUDED.company_name,schema_name=EXCLUDED.schema_name,active=1`, tenant.company, tenant.name, tenant.schema); err != nil {
			t.Fatal(err)
		}
		if err := application.setSearchPath(tenant.schema); err != nil {
			t.Fatal(err)
		}
		if err := application.migrate(); err != nil {
			t.Fatalf("migrate %s: %v", tenant.schema, err)
		}
	}
	defer func() {
		_ = application.setSearchPath("public")
		_, _ = db.Exec(`DELETE FROM public.operational_tenants WHERE external_company_id IN ($1,$2)`, companyOne, companyTwo)
		_, _ = db.Exec(`DROP SCHEMA IF EXISTS ` + quoteIdent(schemaOne) + ` CASCADE`)
		_, _ = db.Exec(`DROP SCHEMA IF EXISTS ` + quoteIdent(schemaTwo) + ` CASCADE`)
	}()

	if err := application.setSearchPath(schemaOne); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO mosh_name (name_mosh) VALUES (?)`, nameOne); err != nil {
		t.Fatal(err)
	}
	if err := application.setSearchPath(schemaTwo); err != nil {
		t.Fatal(err)
	}
	if _, err := application.exec(`INSERT INTO mosh_name (name_mosh) VALUES (?)`, nameTwo); err != nil {
		t.Fatal(err)
	}
	var visibleOne, visibleTwo int
	if err := application.setSearchPath(schemaOne); err != nil {
		t.Fatal(err)
	}
	if err := application.queryRow(`SELECT COUNT(*) FROM mosh_name WHERE name_mosh IN (?,?)`, nameOne, nameTwo).Scan(&visibleOne); err != nil {
		t.Fatal(err)
	}
	if err := application.setSearchPath(schemaTwo); err != nil {
		t.Fatal(err)
	}
	if err := application.queryRow(`SELECT COUNT(*) FROM mosh_name WHERE name_mosh IN (?,?)`, nameOne, nameTwo).Scan(&visibleTwo); err != nil {
		t.Fatal(err)
	}
	if visibleOne != 1 || visibleTwo != 1 {
		t.Fatalf("tenant rows leaked: company1=%d company2=%d", visibleOne, visibleTwo)
	}
	if err := application.setSearchPath(schemaOne); err != nil {
		t.Fatal(err)
	}

	warper := fmt.Sprintf("warper-%d", time.Now().UnixNano())
	beam := fmt.Sprintf("beam-%d", time.Now().UnixNano())
	yarn := fmt.Sprintf("yarn-%d", time.Now().UnixNano())
	customer := fmt.Sprintf("customer-%d", time.Now().UnixNano())
	for _, statement := range []struct {
		query string
		value string
	}{
		{`INSERT INTO chellepich (name_chellepich) VALUES (?)`, warper},
		{`INSERT INTO kod_navard (kod_kod_navard) VALUES (?)`, beam},
		{`INSERT INTO nakh_name (name_nakh_name) VALUES (?)`, yarn},
		{`INSERT INTO mosh_name (name_mosh) VALUES (?)`, customer},
	} {
		if _, err := application.exec(statement.query, statement.value); err != nil {
			t.Fatal(err)
		}
	}
	postJSON := func(handler func(http.ResponseWriter, *http.Request), payload any) *httptest.ResponseRecorder {
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		handler(recorder, req)
		return recorder
	}
	firstExit := postJSON(application.emptyBeamOut, map[string]any{"beam": beam, "warper": warper})
	if firstExit.Code != http.StatusOK {
		t.Fatalf("create empty beam exit: %d %s", firstExit.Code, firstExit.Body.String())
	}
	duplicateExit := postJSON(application.emptyBeamOut, map[string]any{"beam": beam, "warper": warper})
	if duplicateExit.Code != http.StatusConflict {
		t.Fatalf("expected duplicate unresolved beam conflict, got %d: %s", duplicateExit.Code, duplicateExit.Body.String())
	}
	if _, err := application.exec(`INSERT INTO nakh_khor (
		tarikh_nakh_khor, hambaft_nakh_khor, w_vor_nakh_khor,
		moshname_nakh_khor, nakh_name_nakh_khor, owner_mosh_nakh_khor,
		destination_type_nakh_khor
	) VALUES (?,?,?,?,?,?,?)`, jalaliToday(), "HB-TEST", -100, warper, yarn, customer, "warper"); err != nil {
		t.Fatal(err)
	}
	var yarnID, warperID, customerID, beamID int64
	if err := application.queryRow(`SELECT id_nakh_name FROM nakh_name WHERE name_nakh_name=?`, yarn).Scan(&yarnID); err != nil {
		t.Fatal(err)
	}
	if err := application.queryRow(`SELECT id_chellepich FROM chellepich WHERE name_chellepich=?`, warper).Scan(&warperID); err != nil {
		t.Fatal(err)
	}
	if err := application.queryRow(`SELECT id_mosh_name FROM mosh_name WHERE name_mosh=?`, customer).Scan(&customerID); err != nil {
		t.Fatal(err)
	}
	if err := application.queryRow(`SELECT id_kod_navard FROM kod_navard WHERE kod_kod_navard=?`, beam).Scan(&beamID); err != nil {
		t.Fatal(err)
	}
	chelleResponse := postJSON(application.chelle, map[string]any{
		"shom_chelle": "CH-TEST", "nakh_id": yarnID, "weight": 100, "pich_id": warperID,
		"mosh_id": customerID, "hambaft": "HB-TEST", "kod_navard_id": beamID,
	})
	if chelleResponse.Code != http.StatusOK {
		t.Fatalf("create chelle: %d %s", chelleResponse.Code, chelleResponse.Body.String())
	}
	var returnedAt, returnedChelle string
	if err := application.queryRow(`
		SELECT COALESCE((SELECT c.tarikh_chelle FROM chelle c
			WHERE c.codnavard_chelle=e.kod_navard AND c.pich_chelle=e.chellepich_name
			  AND COALESCE(c.tarikh_chelle,'')>=COALESCE(e.tarikh_empty_beam_out,'')
			ORDER BY c.tarikh_chelle DESC, c.id_chelle DESC LIMIT 1),''),
		       COALESCE((SELECT c.shom_chelle FROM chelle c
			WHERE c.codnavard_chelle=e.kod_navard AND c.pich_chelle=e.chellepich_name
			  AND COALESCE(c.tarikh_chelle,'')>=COALESCE(e.tarikh_empty_beam_out,'')
			ORDER BY c.tarikh_chelle DESC, c.id_chelle DESC LIMIT 1),'')
		FROM empty_beam_out e WHERE e.kod_navard=? ORDER BY e.id_empty_beam_out DESC LIMIT 1
	`, beam).Scan(&returnedAt, &returnedChelle); err != nil {
		t.Fatal(err)
	}
	if returnedAt == "" || returnedChelle != "CH-TEST" {
		t.Fatalf("empty beam return was not linked: returned_at=%q chelle=%q", returnedAt, returnedChelle)
	}
}


// TestPostgresOperationalConcurrentYarnAllocationUsesSharedLock verifies the
// stock advisory transaction lock across two independent API instances and
// separate PostgreSQL connection pools. SQLite tests cannot prove this because
// lockSalonMaterials intentionally becomes a no-op for SQLite.
func TestPostgresOperationalConcurrentYarnAllocationUsesSharedLock(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN is not configured")
	}

	schema := fmt.Sprintf("tenant_stock_lock_%d", time.Now().UnixNano())
	openApp := func() *app {
		db, err := sql.Open("postgres", dsn)
		if err != nil {
			t.Fatalf("open PostgreSQL pool: %v", err)
		}
		db.SetMaxOpenConns(1)
		t.Cleanup(func() { _ = db.Close() })
		application := &app{
			db: db, dialect: "postgres", dbLabel: "stock-lock-integration",
			defaultSchema: schema, sessions: map[string]sessionInfo{},
		}
		if _, err := db.Exec(`CREATE SCHEMA ` + quoteIdent(schema)); err != nil {
			t.Fatalf("create isolated schema: %v", err)
		}
		if err := application.setSearchPath(schema); err != nil {
			t.Fatalf("set isolated schema: %v", err)
		}
		if err := application.migrate(); err != nil {
			t.Fatalf("migrate isolated schema: %v", err)
		}
		return application
	}

	first := openApp()
	// The second instance uses its own sql.DB pool/connection but the same
	// tenant schema, simulating two replicas handling the same tenant.
	secondDB, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	secondDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = secondDB.Close() })
	second := &app{
		db: secondDB, dialect: "postgres", dbLabel: "stock-lock-integration-second",
		defaultSchema: schema, sessions: map[string]sessionInfo{},
	}
	if err := second.setSearchPath(schema); err != nil {
		t.Fatalf("set second instance schema: %v", err)
	}
	if err := second.migrate(); err != nil {
		t.Fatalf("migrate second instance schema: %v", err)
	}
	defer func() {
		_, _ = first.db.Exec(`DROP SCHEMA IF EXISTS ` + quoteIdent(schema) + ` CASCADE`)
	}()

	owner := fmt.Sprintf("owner-lock-%d", time.Now().UnixNano())
	yarn := fmt.Sprintf("yarn-lock-%d", time.Now().UnixNano())
	warper := fmt.Sprintf("warper-lock-%d", time.Now().UnixNano())
	beam := fmt.Sprintf("beam-lock-%d", time.Now().UnixNano())
	if _, err := first.exec(`INSERT INTO mosh_name(name_mosh) VALUES(?)`, owner); err != nil {
		t.Fatal(err)
	}
	if _, err := first.exec(`INSERT INTO nakh_name(name_nakh_name) VALUES(?)`, yarn); err != nil {
		t.Fatal(err)
	}
	if _, err := first.exec(`INSERT INTO chellepich(name_chellepich) VALUES(?)`, warper); err != nil {
		t.Fatal(err)
	}
	if _, err := first.exec(`INSERT INTO kod_navard(kod_kod_navard) VALUES(?)`, beam); err != nil {
		t.Fatal(err)
	}
	if _, err := first.exec(`INSERT INTO nakh_vor
		(tarikh_nakh_vor,hambaft_nakh_vor,w_vor_nakh_vor,moshname_nakh_vor,nakh_name_nakh_vor)
		VALUES(?,?,?,?,?)`, jalaliToday(), "HB-WEFT-LOCK", 100, owner, yarn); err != nil {
		t.Fatal(err)
	}
	if _, err := first.exec(`INSERT INTO chelle
		(tarikh_chelle,shom_chelle,nakh_chelle,w_chelle,pich_chelle,mosh_chelle,hambaft_chelle,codnavard_chelle,machin_chelle)
		VALUES(?,?,?,?,?,?,?,?,?)`, jalaliToday(), "CH-STOCK-LOCK", yarn, 100, warper, owner, "HB-WARP", beam, "M-LOCK"); err != nil {
		t.Fatal(err)
	}
	var chelleID int64
	if err := first.queryRow(`SELECT id_chelle FROM chelle WHERE shom_chelle=?`, "CH-STOCK-LOCK").Scan(&chelleID); err != nil {
		t.Fatal(err)
	}

	type outcome struct {
		status int
		body   string
	}
	start := make(chan struct{})
	outcomes := make(chan outcome, 2)
	var wg sync.WaitGroup
	attempt := func(application *app) {
		defer wg.Done()
		<-start
		payload := map[string]any{
			"machine": "M-LOCK", "ham_nakh": "HB-WEFT-LOCK", "weight": 60,
			"chelle_id": chelleID, "mosh_name": owner, "nakh_name": yarn,
			"vor_khor": "vorud",
		}
		body, err := json.Marshal(payload)
		if err != nil {
			outcomes <- outcome{status: http.StatusInternalServerError, body: err.Error()}
			return
		}
		request := httptest.NewRequest(http.MethodPost, "/api/nakh-salon", bytes.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		application.nakhSalon(response, request)
		outcomes <- outcome{status: response.Code, body: response.Body.String()}
	}

	wg.Add(2)
	go attempt(first)
	go attempt(second)
	close(start)
	wg.Wait()
	close(outcomes)

	successes, rejected := 0, 0
	for result := range outcomes {
		switch result.status {
		case http.StatusOK:
			successes++
		case http.StatusBadRequest, http.StatusConflict:
			rejected++
		default:
			t.Fatalf("unexpected allocation response: status=%d body=%s", result.status, result.body)
		}
	}
	if successes != 1 || rejected != 1 {
		t.Fatalf("expected exactly one 60kg allocation to succeed against 100kg stock; success=%d rejected=%d", successes, rejected)
	}
	balance := first.warehouseYarnBalance(owner, "HB-WEFT-LOCK", yarn, 0, 0)
	if math.Abs(balance-40) > 0.001 {
		t.Fatalf("warehouse balance after competing allocations is %.3fkg; want 40kg", balance)
	}
	var allocated float64
	if err := first.queryRow(`SELECT COALESCE(SUM(w_nakh_salon),0) FROM nakh_salon
		WHERE mosh_name_nakh_salon=? AND ham_nakh_salon=? AND nakh_name_nakh_salon=?`,
		owner, "HB-WEFT-LOCK", yarn).Scan(&allocated); err != nil {
		t.Fatal(err)
	}
	if math.Abs(allocated-60) > 0.001 {
		t.Fatalf("hall allocation total is %.3fkg; want 60kg", allocated)
	}
}


func TestOperationalSearchPathDefaultResetFailureRejectsRequest(t *testing.T) {
	application := &app{
		dialect: "postgres",
		defaultSchema: "tenant_default",
		searchPathSetter: func(schema string) error {
			return errors.New("injected search_path reset failure")
		},
		sessions: map[string]sessionInfo{},
	}
	handlerCalled := false
	handler := application.serializeDatabaseAccess(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlerCalled = true
		w.WriteHeader(http.StatusOK)
	}))

	request := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 when default schema reset fails, got %d: %s", response.Code, response.Body.String())
	}
	if handlerCalled {
		t.Fatal("request handler ran after default schema reset failed")
	}
}

func TestOperationalSearchPathTenantSelectionFailureRejectsRequest(t *testing.T) {
	var calls []string
	application := &app{
		dialect: "postgres",
		defaultSchema: "tenant_default",
		sessions: map[string]sessionInfo{"session-token": {Schema: "tenant_requested"}},
		searchPathSetter: func(schema string) error {
			calls = append(calls, schema)
			if schema == "tenant_requested" {
				return errors.New("injected tenant selection failure")
			}
			return nil
		},
	}
	handlerCalled := false
	handler := application.serializeDatabaseAccess(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlerCalled = true
		w.WriteHeader(http.StatusOK)
	}))

	request := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	request.AddCookie(&http.Cookie{Name: "operational_session", Value: "session-token"})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 when tenant schema selection fails, got %d: %s", response.Code, response.Body.String())
	}
	if handlerCalled {
		t.Fatal("request handler ran after tenant schema selection failed")
	}
	want := []string{"tenant_default", "tenant_requested", "tenant_default"}
	if len(calls) != len(want) {
		t.Fatalf("unexpected search_path calls: got %#v want %#v", calls, want)
	}
	for i := range want {
		if calls[i] != want[i] {
			t.Fatalf("unexpected search_path call order: got %#v want %#v", calls, want)
		}
	}
}


func TestOperationalSearchPathCleanupFailureBlocksNextRequest(t *testing.T) {
	calls := 0
	application := &app{
		dialect: "postgres",
		defaultSchema: "tenant_default",
		sessions: map[string]sessionInfo{"session-token": {Schema: "tenant_requested"}},
		searchPathSetter: func(schema string) error {
			calls++
			if calls == 3 || calls == 4 {
				return errors.New("injected cleanup/default reset failure")
			}
			return nil
		},
	}
	handlerCalls := 0
	handler := application.serializeDatabaseAccess(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlerCalls++
		w.WriteHeader(http.StatusOK)
	}))

	firstRequest := httptest.NewRequest(http.MethodGet, "/api/tenant-data", nil)
	firstRequest.AddCookie(&http.Cookie{Name: "operational_session", Value: "session-token"})
	firstResponse := httptest.NewRecorder()
	handler.ServeHTTP(firstResponse, firstRequest)
	if firstResponse.Code != http.StatusOK {
		t.Fatalf("first tenant request should reach handler, got %d: %s", firstResponse.Code, firstResponse.Body.String())
	}

	// The post-handler reset was injected to fail. The next sessionless request
	// must not run against the tenant schema left on the shared DB connection.
	secondRequest := httptest.NewRequest(http.MethodGet, "/api/login", nil)
	secondResponse := httptest.NewRecorder()
	handler.ServeHTTP(secondResponse, secondRequest)
	if secondResponse.Code != http.StatusInternalServerError {
		t.Fatalf("expected next request to fail closed after cleanup failure, got %d: %s", secondResponse.Code, secondResponse.Body.String())
	}
	if handlerCalls != 1 {
		t.Fatalf("handler ran %d times; want only the first tenant request", handlerCalls)
	}
}


// TestPostgresWasteRevalidatesBeamAfterWaitingForStockLock prevents a stale
// production-waste snapshot from being committed after a concurrent gere move.
func TestPostgresWasteRevalidatesBeamAfterWaitingForStockLock(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN is not configured")
	}

	schema := fmt.Sprintf("tenant_waste_beam_lock_%d", time.Now().UnixNano())
	openDB := func(label string) *sql.DB {
		t.Helper()
		db, err := sql.Open("postgres", dsn)
		if err != nil {
			t.Fatalf("open %s PostgreSQL pool: %v", label, err)
		}
		db.SetMaxOpenConns(1)
		t.Cleanup(func() { _ = db.Close() })
		return db
	}

	firstDB := openDB("waste-handler")
	first := &app{db: firstDB, dialect: "postgres", dbLabel: "waste-handler", defaultSchema: schema, sessions: map[string]sessionInfo{}}
	if _, err := firstDB.Exec(`CREATE SCHEMA ` + quoteIdent(schema)); err != nil {
		t.Fatalf("create isolated schema: %v", err)
	}
	if err := first.setSearchPath(schema); err != nil {
		t.Fatal(err)
	}
	if err := first.migrate(); err != nil {
		t.Fatalf("migrate isolated schema: %v", err)
	}

	holderDB := openDB("gere-holder")
	holder := &app{db: holderDB, dialect: "postgres", dbLabel: "gere-holder", defaultSchema: schema, sessions: map[string]sessionInfo{}}
	if err := holder.setSearchPath(schema); err != nil {
		t.Fatal(err)
	}
	monitorDB := openDB("lock-monitor")
	monitor := &app{db: monitorDB, dialect: "postgres", dbLabel: "lock-monitor", defaultSchema: schema, sessions: map[string]sessionInfo{}}
	if err := monitor.setSearchPath(schema); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = first.db.Exec(`DROP SCHEMA IF EXISTS ` + quoteIdent(schema) + ` CASCADE`)
	}()

	owner := fmt.Sprintf("owner-waste-lock-%d", time.Now().UnixNano())
	yarn := fmt.Sprintf("yarn-waste-lock-%d", time.Now().UnixNano())
	warper := fmt.Sprintf("warper-waste-lock-%d", time.Now().UnixNano())
	beam := fmt.Sprintf("beam-waste-lock-%d", time.Now().UnixNano())
	gerezan := fmt.Sprintf("tier-waste-lock-%d", time.Now().UnixNano())
	for _, item := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO mosh_name(name_mosh) VALUES(?)`, []any{owner}},
		{`INSERT INTO nakh_name(name_nakh_name) VALUES(?)`, []any{yarn}},
		{`INSERT INTO chellepich(name_chellepich) VALUES(?)`, []any{warper}},
		{`INSERT INTO kod_navard(kod_kod_navard) VALUES(?)`, []any{beam}},
		{`INSERT INTO gerezan(name_gerezan) VALUES(?)`, []any{gerezan}},
		{`INSERT INTO chelle(tarikh_chelle,shom_chelle,nakh_chelle,w_chelle,pich_chelle,mosh_chelle,hambaft_chelle,codnavard_chelle,machin_chelle)
			VALUES(?,?,?,?,?,?,?,?,?)`, []any{jalaliToday(), "CH-WASTE-LOCK", yarn, 100, warper, owner, "HB-WARP-WASTE", beam, "M-1"}},
		{`INSERT INTO gere(name_gere,shom_chelle_gere,machin_gere,tarikh_gere,chelle_id_gere)
			VALUES(?,?,?,?,(SELECT id_chelle FROM chelle WHERE shom_chelle=?))`, []any{gerezan, "CH-WASTE-LOCK", "M-1", jalaliToday(), "CH-WASTE-LOCK"}},
	} {
		if _, err := first.exec(item.query, item.args...); err != nil {
			t.Fatalf("seed PostgreSQL fixture: %v", err)
		}
	}

	var chelleID int64
	if err := first.queryRow(`SELECT id_chelle FROM chelle WHERE shom_chelle=?`, "CH-WASTE-LOCK").Scan(&chelleID); err != nil {
		t.Fatal(err)
	}
	var gereID int64
	if err := first.queryRow(`SELECT id_gere FROM gere WHERE chelle_id_gere=?`, chelleID).Scan(&gereID); err != nil {
		t.Fatal(err)
	}

	// Hold the same transaction-scoped lock used by stock/beam writers. The
	// waste handler performs its pre-lock chelle lookup, then must wait here.
	lockTx, err := holderDB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lockTx.Exec(`SELECT pg_advisory_xact_lock(hashtext(current_schema()),18370)`); err != nil {
		_ = lockTx.Rollback()
		t.Fatalf("hold stock lock: %v", err)
	}

	type outcome struct {
		status int
		body   string
	}
	result := make(chan outcome, 1)
	go func() {
		request := httptest.NewRequest(http.MethodPost, "/api/production-waste", bytes.NewBufferString(fmt.Sprintf(
			`{"machine":"M-1","chelle_id":%d,"shom_chelle":"CH-WASTE-LOCK","waste_type":"tar","weight":2,"reason":"concurrent beam move"}`, chelleID)))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		first.productionWaste(response, request)
		result <- outcome{status: response.Code, body: response.Body.String()}
	}()

	// Do not release the stock lock until PostgreSQL confirms the request is
	// actually waiting for this tenant-scoped advisory lock.
	deadline := time.Now().Add(8 * time.Second)
	waiting := false
	for time.Now().Before(deadline) {
		var count int
		if err := monitor.queryRow(`SELECT COUNT(*) FROM pg_locks
			WHERE locktype='advisory' AND NOT granted
			  AND objid=18370::oid AND objsubid=2`).Scan(&count); err != nil {
			_ = lockTx.Rollback()
			t.Fatalf("inspect advisory lock wait: %v", err)
		}
		if count > 0 {
			waiting = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !waiting {
		_ = lockTx.Rollback()
		t.Fatal("waste request never waited for the expected stock advisory lock")
	}

	// Simulate the competing gere transaction while it owns the same lock:
	// the assignment row and chelle's active machine both move M-1 -> M-2.
	if _, err := lockTx.Exec(`UPDATE gere SET machin_gere='M-2' WHERE id_gere=$1`, gereID); err != nil {
		_ = lockTx.Rollback()
		t.Fatalf("move gere assignment: %v", err)
	}
	if _, err := lockTx.Exec(`UPDATE chelle SET machin_chelle='' WHERE id_chelle=$1 AND machin_chelle='M-1'`, chelleID); err != nil {
		_ = lockTx.Rollback()
		t.Fatalf("release previous machine assignment: %v", err)
	}
	if _, err := lockTx.Exec(`UPDATE chelle SET machin_chelle='' WHERE machin_chelle='M-2'`); err != nil {
		_ = lockTx.Rollback()
		t.Fatalf("clear target machine beam: %v", err)
	}
	if _, err := lockTx.Exec(`UPDATE chelle SET machin_chelle='M-2' WHERE id_chelle=$1 AND COALESCE(machin_chelle,'') IN ('','M-2')`, chelleID); err != nil {
		_ = lockTx.Rollback()
		t.Fatalf("activate moved beam: %v", err)
	}
	if err := lockTx.Commit(); err != nil {
		t.Fatalf("commit gere reassignment: %v", err)
	}

	var response outcome
	select {
	case response = <-result:
	case <-time.After(8 * time.Second):
		t.Fatal("waste request did not finish after stock lock was released")
	}
	if response.status != http.StatusConflict {
		t.Fatalf("stale waste request must be rejected after beam reassignment; got %d: %s", response.status, response.body)
	}

	var wasteCount int
	if err := first.queryRow(`SELECT COUNT(*) FROM production_waste WHERE chelle_id_waste=?`, chelleID).Scan(&wasteCount); err != nil {
		t.Fatal(err)
	}
	if wasteCount != 0 {
		t.Fatalf("stale waste record was committed for the old machine: count=%d", wasteCount)
	}
	var finalMachine string
	if err := first.queryRow(`SELECT COALESCE(machin_chelle,'') FROM chelle WHERE id_chelle=?`, chelleID).Scan(&finalMachine); err != nil {
		t.Fatal(err)
	}
	if normalizeStoredMachine(finalMachine) != "M-2" {
		t.Fatalf("beam reassignment did not persist: machine=%q", finalMachine)
	}
}

// TestPostgresGereAndHallYarnAllocationSerializeOnSharedLock proves that
// changing the active machine for a beam and allocating yarn to that beam
// cannot both commit from stale pre-lock state across two API instances.
func TestPostgresGereAndHallYarnAllocationSerializeOnSharedLock(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN is not configured")
	}

	schema := fmt.Sprintf("tenant_gere_lock_%d", time.Now().UnixNano())
	openPool := func() *sql.DB {
		db, err := sql.Open("postgres", dsn)
		if err != nil {
			t.Fatalf("open PostgreSQL pool: %v", err)
		}
		db.SetMaxOpenConns(1)
		t.Cleanup(func() { _ = db.Close() })
		return db
	}
	firstDB := openPool()
	if _, err := firstDB.Exec(`CREATE SCHEMA ` + quoteIdent(schema)); err != nil {
		t.Fatalf("create isolated schema: %v", err)
	}
	first := &app{db: firstDB, dialect: "postgres", dbLabel: "gere-lock-first", defaultSchema: schema, sessions: map[string]sessionInfo{}}
	if err := first.setSearchPath(schema); err != nil {
		t.Fatal(err)
	}
	if err := first.migrate(); err != nil {
		t.Fatalf("migrate isolated schema: %v", err)
	}

	secondDB := openPool()
	second := &app{db: secondDB, dialect: "postgres", dbLabel: "gere-lock-second", defaultSchema: schema, sessions: map[string]sessionInfo{}}
	if err := second.setSearchPath(schema); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = first.db.Exec(`DROP SCHEMA IF EXISTS ` + quoteIdent(schema) + ` CASCADE`)
	}()

	owner := fmt.Sprintf("owner-gere-lock-%d", time.Now().UnixNano())
	yarn := fmt.Sprintf("yarn-gere-lock-%d", time.Now().UnixNano())
	warper := fmt.Sprintf("warper-gere-lock-%d", time.Now().UnixNano())
	beam := fmt.Sprintf("beam-gere-lock-%d", time.Now().UnixNano())
	gerezan := fmt.Sprintf("tier-gere-lock-%d", time.Now().UnixNano())
	for _, stmt := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO mosh_name(name_mosh) VALUES(?)`, []any{owner}},
		{`INSERT INTO nakh_name(name_nakh_name) VALUES(?)`, []any{yarn}},
		{`INSERT INTO chellepich(name_chellepich) VALUES(?)`, []any{warper}},
		{`INSERT INTO kod_navard(kod_kod_navard) VALUES(?)`, []any{beam}},
		{`INSERT INTO gerezan(name_gerezan) VALUES(?)`, []any{gerezan}},
		{`INSERT INTO nakh_vor(tarikh_nakh_vor,hambaft_nakh_vor,w_vor_nakh_vor,moshname_nakh_vor,nakh_name_nakh_vor) VALUES(?,?,?,?,?)`, []any{jalaliToday(), "HB-WEFT-GERE", 100, owner, yarn}},
		{`INSERT INTO chelle(tarikh_chelle,shom_chelle,nakh_chelle,w_chelle,pich_chelle,mosh_chelle,hambaft_chelle,codnavard_chelle,machin_chelle) VALUES(?,?,?,?,?,?,?,?,?)`, []any{jalaliToday(), "CH-GERE-LOCK", yarn, 30, warper, owner, "HB-WARP-GERE", beam, "M-1"}},
		{`INSERT INTO gere(name_gere,shom_chelle_gere,machin_gere,tarikh_gere,chelle_id_gere) VALUES(?,?,?,?,(SELECT id_chelle FROM chelle WHERE shom_chelle=?))`, []any{gerezan, "CH-GERE-LOCK", "M-1", jalaliToday(), "CH-GERE-LOCK"}},
	} {
		if _, err := first.exec(stmt.query, stmt.args...); err != nil {
			t.Fatalf("seed PostgreSQL fixture: %v", err)
		}
	}

	var ownerID, yarnID, chelleID, gerezanID, gereID int64
	if err := first.queryRow(`SELECT id_mosh_name FROM mosh_name WHERE name_mosh=?`, owner).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	if err := first.queryRow(`SELECT id_nakh_name FROM nakh_name WHERE name_nakh_name=?`, yarn).Scan(&yarnID); err != nil {
		t.Fatal(err)
	}
	if err := first.queryRow(`SELECT id_chelle FROM chelle WHERE shom_chelle=?`, "CH-GERE-LOCK").Scan(&chelleID); err != nil {
		t.Fatal(err)
	}
	if err := first.queryRow(`SELECT id_gerezan FROM gerezan WHERE name_gerezan=?`, gerezan).Scan(&gerezanID); err != nil {
		t.Fatal(err)
	}
	if err := first.queryRow(`SELECT id_gere FROM gere WHERE chelle_id_gere=? ORDER BY id_gere DESC LIMIT 1`, chelleID).Scan(&gereID); err != nil {
		t.Fatal(err)
	}

	type outcome struct {
		operation string
		status    int
		body      string
	}
	start := make(chan struct{})
	outcomes := make(chan outcome, 2)
	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		payload := map[string]any{
			"machine": "M-1", "ham_nakh": "HB-WEFT-GERE", "weight": 10,
			"chelle_id": chelleID, "mosh_name": owner, "nakh_name": yarn,
			"vor_khor": "vorud",
		}
		body, err := json.Marshal(payload)
		if err != nil {
			outcomes <- outcome{operation: "nakh-salon", status: http.StatusInternalServerError, body: err.Error()}
			return
		}
		request := httptest.NewRequest(http.MethodPost, "/api/nakh-salon", bytes.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		first.nakhSalon(response, request)
		outcomes <- outcome{operation: "nakh-salon", status: response.Code, body: response.Body.String()}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		payload := map[string]any{
			"id": gereID, "gerezan_id": gerezanID, "chelle_id": chelleID, "machine": "M-2",
		}
		body, err := json.Marshal(payload)
		if err != nil {
			outcomes <- outcome{operation: "gere", status: http.StatusInternalServerError, body: err.Error()}
			return
		}
		request := httptest.NewRequest(http.MethodPost, "/api/gere", bytes.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		second.gere(response, request)
		outcomes <- outcome{operation: "gere", status: response.Code, body: response.Body.String()}
	}()

	close(start)
	wg.Wait()
	close(outcomes)

	results := map[string]outcome{}
	for result := range outcomes {
		results[result.operation] = result
	}
	if len(results) != 2 {
		t.Fatalf("missing concurrent operation result: %#v", results)
	}
	if results["nakh-salon"].status != http.StatusOK && results["nakh-salon"].status != http.StatusConflict {
		t.Fatalf("unexpected hall-yarn result: %d %s", results["nakh-salon"].status, results["nakh-salon"].body)
	}
	if results["gere"].status != http.StatusOK && results["gere"].status != http.StatusConflict {
		t.Fatalf("unexpected gere result: %d %s", results["gere"].status, results["gere"].body)
	}
	if (results["nakh-salon"].status == http.StatusOK) == (results["gere"].status == http.StatusOK) {
		t.Fatalf("expected exactly one operation to commit; nakh-salon=%#v gere=%#v", results["nakh-salon"], results["gere"])
	}

	var finalMachine string
	if err := first.queryRow(`SELECT COALESCE(machin_chelle,'') FROM chelle WHERE id_chelle=?`, chelleID).Scan(&finalMachine); err != nil {
		t.Fatal(err)
	}
	var movementCount int
	if err := first.queryRow(`SELECT COUNT(*) FROM nakh_salon WHERE chelle_id_nakh_salon=?`, chelleID).Scan(&movementCount); err != nil {
		t.Fatal(err)
	}
	if results["nakh-salon"].status == http.StatusOK {
		if normalizeStoredMachine(finalMachine) != "M-1" || movementCount != 1 {
			t.Fatalf("stale beam allocation was committed with wrong identity: machine=%q movements=%d", finalMachine, movementCount)
		}
	} else if normalizeStoredMachine(finalMachine) != "M-2" || movementCount != 0 {
		t.Fatalf("beam reassignment should win without a stale hall movement: machine=%q movements=%d", finalMachine, movementCount)
	}

	if balance := first.warehouseYarnBalance(owner, "HB-WEFT-GERE", yarn, 0, 0); results["nakh-salon"].status == http.StatusOK && math.Abs(balance-90) > 0.001 {
		t.Fatalf("warehouse balance after hall allocation is %.3fkg; want 90kg", balance)
	}
}


// TestPostgresInvoiceAndRollDeleteSerializeOnSameRowLock verifies that invoice
// creation and roll deletion share the same FOR UPDATE lock. Exactly one
// operation may commit: either the invoice keeps its roll, or deletion wins
// and invoice creation observes that the roll no longer exists.
func TestPostgresInvoiceAndRollDeleteSerializeOnSameRowLock(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN is not configured")
	}

	schema := fmt.Sprintf("tenant_invoice_delete_%d", time.Now().UnixNano())
	openApp := func(label string) *app {
		db, err := sql.Open("postgres", dsn)
		if err != nil {
			t.Fatalf("open PostgreSQL pool: %v", err)
		}
		db.SetMaxOpenConns(1)
		t.Cleanup(func() { _ = db.Close() })
		application := &app{
			db: db, dialect: "postgres", dbLabel: label,
			defaultSchema: schema, sessions: map[string]sessionInfo{},
		}
		return application
	}

	first := openApp("invoice-delete-first")
	if _, err := first.db.Exec(`CREATE SCHEMA ` + quoteIdent(schema)); err != nil {
		t.Fatalf("create isolated schema: %v", err)
	}
	if err := first.setSearchPath(schema); err != nil {
		t.Fatal(err)
	}
	if err := first.migrate(); err != nil {
		t.Fatalf("migrate isolated schema: %v", err)
	}
	second := openApp("invoice-delete-second")
	if err := second.setSearchPath(schema); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = first.db.Exec(`DROP SCHEMA IF EXISTS ` + quoteIdent(schema) + ` CASCADE`)
	}()

	const rollID = int64(901)
	if _, err := first.exec(`INSERT INTO salon
		(id_salon,metr_salon,w_salon,machin_salon,user_salon,tarikh_salon,kala_salon,ham_pod_salon,ham_chelle_salon,shom_chelle_salon)
		VALUES (?,?,?,?,?,?,?,?,?,?)`,
		rollID, 10, 5, "M-1", "admin", jalaliToday(), "Fabric A", "HB-POD", "HB-WARP", "CH-INVOICE-DELETE"); err != nil {
		t.Fatalf("seed production roll: %v", err)
	}

	type outcome struct {
		operation string
		status    int
		body      string
	}
	start := make(chan struct{})
	outcomes := make(chan outcome, 2)
	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		body, err := json.Marshal(map[string]any{
			"invoice_no": "INV-CONCURRENT-DELETE",
			"customer": "Customer A",
			"kala": "Fabric A",
			"items": []string{fmt.Sprint(rollID)},
		})
		if err != nil {
			outcomes <- outcome{operation: "invoice", status: http.StatusInternalServerError, body: err.Error()}
			return
		}
		request := httptest.NewRequest(http.MethodPost, "/api/out-invoice", bytes.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		first.outInvoice(response, request)
		outcomes <- outcome{operation: "invoice", status: response.Code, body: response.Body.String()}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		request := httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/salon/%d", rollID), nil)
		response := httptest.NewRecorder()
		second.salonByPath(response, request)
		outcomes <- outcome{operation: "delete", status: response.Code, body: response.Body.String()}
	}()

	close(start)
	wg.Wait()
	close(outcomes)

	results := map[string]outcome{}
	for result := range outcomes {
		results[result.operation] = result
	}
	if len(results) != 2 {
		t.Fatalf("missing concurrent operation result: %#v", results)
	}
	if results["invoice"].status != http.StatusOK && results["invoice"].status != http.StatusBadRequest {
		t.Fatalf("unexpected invoice result: %d %s", results["invoice"].status, results["invoice"].body)
	}
	if results["delete"].status != http.StatusOK && results["delete"].status != http.StatusConflict {
		t.Fatalf("unexpected roll delete result: %d %s", results["delete"].status, results["delete"].body)
	}
	if (results["invoice"].status == http.StatusOK) == (results["delete"].status == http.StatusOK) {
		t.Fatalf("expected exactly one operation to commit; invoice=%#v delete=%#v", results["invoice"], results["delete"])
	}

	var rollCount, invoiceCount int
	if err := first.queryRow(`SELECT COUNT(*) FROM salon WHERE id_salon=?`, rollID).Scan(&rollCount); err != nil {
		t.Fatal(err)
	}
	if err := first.queryRow(`SELECT COUNT(*) FROM f_khor WHERE taghe_cod_f_khor=?`, fmt.Sprint(rollID)).Scan(&invoiceCount); err != nil {
		t.Fatal(err)
	}
	if results["invoice"].status == http.StatusOK {
		if rollCount != 1 || invoiceCount != 1 {
			t.Fatalf("invoice won but roll/invoice lineage is inconsistent: rolls=%d invoice_rows=%d", rollCount, invoiceCount)
		}
	} else if rollCount != 0 || invoiceCount != 0 {
		t.Fatalf("delete won but invoice/roll lineage is inconsistent: rolls=%d invoice_rows=%d", rollCount, invoiceCount)
	}
}


// TestPostgresLoadingSessionRowLockSerializesConfirmCancelAndInvoice verifies
// that stale mobile-session snapshots cannot create reservations or invoices
// after another API instance has cancelled/completed the loading session.
func TestPostgresLoadingSessionRowLockSerializesConfirmCancelAndInvoice(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN is not configured")
	}

	schema := fmt.Sprintf("tenant_loading_lock_%d", time.Now().UnixNano())
	openApp := func(label string) *app {
		db, err := sql.Open("postgres", dsn)
		if err != nil {
			t.Fatalf("open PostgreSQL pool: %v", err)
		}
		db.SetMaxOpenConns(1)
		t.Cleanup(func() { _ = db.Close() })
		return &app{
			db: db, dialect: "postgres", dbLabel: label,
			defaultSchema: schema, sessions: map[string]sessionInfo{},
		}
	}
	first := openApp("loading-lock-first")
	if _, err := first.db.Exec(`CREATE SCHEMA ` + quoteIdent(schema)); err != nil {
		t.Fatalf("create isolated schema: %v", err)
	}
	if err := first.setSearchPath(schema); err != nil {
		t.Fatal(err)
	}
	if err := first.migrate(); err != nil {
		t.Fatalf("migrate isolated schema: %v", err)
	}
	second := openApp("loading-lock-second")
	if err := second.setSearchPath(schema); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = first.db.Exec(`DROP SCHEMA IF EXISTS ` + quoteIdent(schema) + ` CASCADE`)
	}()

	now := time.Now().UTC()
	createdAt := now.Format(time.RFC3339Nano)
	expiresAt := now.Add(time.Hour).Format(time.RFC3339Nano)
	seedSession := func(id, token, invoice string, createdBy int64) loadingSession {
		t.Helper()
		if _, err := first.exec(`INSERT INTO loading_sessions
			(id,token_hash,invoice_no,sanad_no,customer,kala,status,created_by,created_by_username,created_at,expires_at)
			VALUES(?,?,?,?,?,?,'active',?,?,?,?)`,
			id, loadingTokenHash(token), invoice, "000001", "Customer A", "Fabric A",
			createdBy, "loader", createdAt, expiresAt); err != nil {
			t.Fatalf("seed loading session %s: %v", id, err)
		}
		return loadingSession{
			ID: id, TokenHash: loadingTokenHash(token), InvoiceNo: invoice,
			SanadNo: "000001", Customer: "Customer A", Kala: "Fabric A",
			Status: "active", CreatedBy: createdBy, CreatedByUsername: "loader",
			CreatedAt: createdAt, ExpiresAt: expiresAt,
		}
	}
	seedRoll := func(id int64) {
		t.Helper()
		if _, err := first.exec(`INSERT INTO salon
			(id_salon,metr_salon,w_salon,machin_salon,user_salon,tarikh_salon,kala_salon,ham_pod_salon,ham_chelle_salon,shom_chelle_salon)
			VALUES(?,?,?,?,?,?,?,?,?,?)`,
			id, 10, 5, "M-1", "admin", jalaliToday(), "Fabric A", "HB-POD", "HB-WARP", "CH-LOAD-LOCK"); err != nil {
			t.Fatalf("seed roll %d: %v", id, err)
		}
	}

	// Case 1: cancellation wins the session-row lock before a stale mobile
	// confirmation reaches its transaction. Confirmation must wait, observe
	// the cancelled status, and never insert a reservation/item.
	sessionConfirm := seedSession("load-confirm-lock", "token-confirm-lock", "INV-CONFIRM-LOCK", 7)
	seedRoll(901)
	blockConfirm, err := first.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	var lockedID string
	if err := blockConfirm.QueryRow(`SELECT id FROM loading_sessions WHERE id=$1 FOR UPDATE`, sessionConfirm.ID).Scan(&lockedID); err != nil {
		t.Fatal(err)
	}
	confirmStarted := make(chan struct{})
	confirmDone := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		body, _ := json.Marshal(map[string]string{"code": "901"})
		request := httptest.NewRequest(http.MethodPost, "/api/loading/token-confirm-lock/confirm", bytes.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		close(confirmStarted)
		second.confirmLoadingTaghe(response, request, sessionConfirm, sessionInfo{UserID: 7, Username: "loader"})
		confirmDone <- response
	}()
	<-confirmStarted
	select {
	case response := <-confirmDone:
		t.Fatalf("confirmation did not wait for the locked loading session: %d %s", response.Code, response.Body.String())
	case <-time.After(150 * time.Millisecond):
	}
	if _, err := blockConfirm.Exec(`UPDATE loading_sessions SET status='cancelled',completed_at=$1 WHERE id=$2`, time.Now().UTC().Format(time.RFC3339Nano), sessionConfirm.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := blockConfirm.Exec(`DELETE FROM loading_reservations WHERE session_id=$1`, sessionConfirm.ID); err != nil {
		t.Fatal(err)
	}
	if err := blockConfirm.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case response := <-confirmDone:
		if response.Code != http.StatusGone {
			t.Fatalf("confirmation after cancellation must return 410, got %d %s", response.Code, response.Body.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("confirmation stayed blocked after the cancellation transaction committed")
	}
	var reservationCount, itemCount int
	if err := first.queryRow(`SELECT COUNT(*) FROM loading_reservations WHERE session_id=?`, sessionConfirm.ID).Scan(&reservationCount); err != nil {
		t.Fatal(err)
	}
	if err := first.queryRow(`SELECT COUNT(*) FROM loading_session_items WHERE session_id=?`, sessionConfirm.ID).Scan(&itemCount); err != nil {
		t.Fatal(err)
	}
	if reservationCount != 0 || itemCount != 0 {
		t.Fatalf("cancelled session received a late confirmation: reservations=%d items=%d", reservationCount, itemCount)
	}

	// Case 2: cancellation wins before invoice finalization. The invoice path
	// may read an active snapshot before its transaction, but must wait for the
	// session lock and reject the stale snapshot after cancellation commits.
	sessionInvoice := seedSession("load-invoice-lock", "token-invoice-lock", "INV-INVOICE-LOCK", 7)
	seedRoll(902)
	if _, err := first.exec(`INSERT INTO loading_reservations(taghe_code,session_id,reserved_at) VALUES(?,?,?)`,
		"902", sessionInvoice.ID, createdAt); err != nil {
		t.Fatal(err)
	}
	blockInvoice, err := first.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := blockInvoice.QueryRow(`SELECT id FROM loading_sessions WHERE id=$1 FOR UPDATE`, sessionInvoice.ID).Scan(&lockedID); err != nil {
		t.Fatal(err)
	}
	invoiceStarted := make(chan struct{})
	invoiceDone := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		body, _ := json.Marshal(map[string]any{
			"invoice_no": sessionInvoice.InvoiceNo, "sanad_no": sessionInvoice.SanadNo,
			"customer": sessionInvoice.Customer, "kala": sessionInvoice.Kala,
			"items": []string{"902"}, "loading_session_token": "token-invoice-lock",
		})
		request := httptest.NewRequest(http.MethodPost, "/api/out-invoice", bytes.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		close(invoiceStarted)
		second.outInvoice(response, request)
		invoiceDone <- response
	}()
	<-invoiceStarted
	select {
	case response := <-invoiceDone:
		t.Fatalf("invoice finalization did not wait for the locked loading session: %d %s", response.Code, response.Body.String())
	case <-time.After(150 * time.Millisecond):
	}
	if _, err := blockInvoice.Exec(`UPDATE loading_sessions SET status='cancelled',completed_at=$1 WHERE id=$2`, time.Now().UTC().Format(time.RFC3339Nano), sessionInvoice.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := blockInvoice.Exec(`DELETE FROM loading_reservations WHERE session_id=$1`, sessionInvoice.ID); err != nil {
		t.Fatal(err)
	}
	if err := blockInvoice.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case response := <-invoiceDone:
		if response.Code != http.StatusGone {
			t.Fatalf("invoice using a cancelled loading session must return 410, got %d %s", response.Code, response.Body.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("invoice stayed blocked after the cancellation transaction committed")
	}
	var invoiceRows int
	if err := first.queryRow(`SELECT COUNT(*) FROM f_khor WHERE taghe_cod_f_khor=?`, "902").Scan(&invoiceRows); err != nil {
		t.Fatal(err)
	}
	if invoiceRows != 0 {
		t.Fatalf("cancelled loading session created %d outgoing invoice rows", invoiceRows)
	}

	// Case 3: a completed session cannot be overwritten by a stale cancel
	// request. The cancellation handler must lock/re-read status and reject it.
	sessionCancel := seedSession("load-cancel-lock", "token-cancel-lock", "INV-CANCEL-LOCK", 7)
	second.sessions["employee-session"] = sessionInfo{UserID: 7, Username: "loader", Role: "admin"}
	blockCancel, err := first.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := blockCancel.QueryRow(`SELECT id FROM loading_sessions WHERE id=$1 FOR UPDATE`, sessionCancel.ID).Scan(&lockedID); err != nil {
		t.Fatal(err)
	}
	cancelStarted := make(chan struct{})
	cancelDone := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		request := httptest.NewRequest(http.MethodDelete, "/api/out-invoice/loading/token-cancel-lock", nil)
		request.AddCookie(&http.Cookie{Name: "operational_session", Value: "employee-session"})
		response := httptest.NewRecorder()
		close(cancelStarted)
		second.cancelLoadingSession(response, request, "token-cancel-lock")
		cancelDone <- response
	}()
	<-cancelStarted
	select {
	case response := <-cancelDone:
		t.Fatalf("cancellation did not wait for the locked loading session: %d %s", response.Code, response.Body.String())
	case <-time.After(150 * time.Millisecond):
	}
	if _, err := blockCancel.Exec(`UPDATE loading_sessions SET status='completed',completed_at=$1 WHERE id=$2`, time.Now().UTC().Format(time.RFC3339Nano), sessionCancel.ID); err != nil {
		t.Fatal(err)
	}
	if err := blockCancel.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case response := <-cancelDone:
		if response.Code != http.StatusGone {
			t.Fatalf("cancel request for completed session must return 410, got %d %s", response.Code, response.Body.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancellation stayed blocked after completion transaction committed")
	}
	var finalStatus string
	if err := first.queryRow(`SELECT status FROM loading_sessions WHERE id=?`, sessionCancel.ID).Scan(&finalStatus); err != nil {
		t.Fatal(err)
	}
	if finalStatus != "completed" {
		t.Fatalf("completed session status was overwritten by stale cancellation: %q", finalStatus)
	}
}
