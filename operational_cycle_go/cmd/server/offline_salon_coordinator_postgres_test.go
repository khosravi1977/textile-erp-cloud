package main

import (
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestPostgresOfflineCoordinator(test *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		test.Skip("TEST_POSTGRES_DSN is not configured")
	}
	database, err := sql.Open("postgres", dsn)
	if err != nil {
		test.Fatal(err)
	}
	defer database.Close()
	database.SetMaxOpenConns(1)
	application := &app{db: database, dialect: "postgres", defaultSchema: "public", sessions: map[string]sessionInfo{}}
	schema := fmt.Sprintf("offline_coordinator_test_%d", time.Now().UnixNano())
	if _, err := database.Exec(`CREATE SCHEMA ` + quoteIdent(schema)); err != nil {
		test.Fatal(err)
	}
	defer func() {
		_ = application.setSearchPath("public")
		_, _ = database.Exec(`DROP SCHEMA IF EXISTS ` + quoteIdent(schema) + ` CASCADE`)
	}()
	if err := application.setSearchPath(schema); err != nil {
		test.Fatal(err)
	}
	if err := application.migrate(); err != nil {
		test.Fatal(err)
	}
	seedCoordinatorCodes(test, application, 100, 105)
	for _, statement := range []string{
		`INSERT INTO f_khor(taghe_cod_f_khor) VALUES ('۱۰۱')`,
		`INSERT INTO salon_code_gap_approvals(start_code,end_code,approved_by,approved_at) VALUES (102,104,'manager','2026-12-20')`,
		`INSERT INTO chelle(id_chelle,shom_chelle,machin_chelle,w_chelle) VALUES (21,'201','5',100)`,
	} {
		if _, err := application.exec(statement); err != nil {
			test.Fatal(err)
		}
	}
	if err := application.seedSalonCodeHistory(); err != nil {
		test.Fatal(err)
	}
	transaction, err := database.Begin()
	if err != nil {
		test.Fatal(err)
	}
	defer transaction.Rollback()
	if err := application.lockOfflineCodesTx(transaction); err != nil {
		test.Fatal(err)
	}
	start, end, err := application.offlineFreeCodeRange(transaction, 25)
	if err != nil || start != 102 || end != 104 {
		test.Fatalf("approved gap: %d..%d %v", start, end, err)
	}
	if _, err := txExec(application.dialect, transaction, `INSERT INTO offline_code_leases(lease_id,device_id,username,start_code,end_code,next_code,created_at,updated_at)
		VALUES ('pg-lease','pg-device','manager',102,104,102,?,?)`, offlineNow(), offlineNow()); err != nil {
		test.Fatal(err)
	}
	remaining, found, err := application.offlineRemainingLeaseTx(transaction, "pg-device", "manager", offlineEntityProductionRoll, "pg-lease", 103)
	if err != nil || !found || remaining.NextCode != 103 {
		test.Fatalf("remaining lease: %#v %v %v", remaining, found, err)
	}
	leases, err := application.offlineCoordinationLeases(transaction)
	if err != nil || len(leases) != 1 {
		test.Fatalf("lease report: %#v %v", leases, err)
	}
	stock, err := application.offlineCoordinationStock(transaction)
	if err != nil || len(stock) != 1 {
		test.Fatalf("stock report: %#v %v", stock, err)
	}
	if err := application.deleteSalonRollTx(transaction, 105); err != nil {
		test.Fatal(err)
	}
	if _, err := txExec(application.dialect, transaction, `INSERT INTO offline_salon_sessions(session_id,device_id,username,last_seen_at,state)
		VALUES ('pg-session','pg-device','manager',?,'open')`, offlineNow()); err != nil {
		test.Fatal(err)
	}
	allocated, err := nextSalonCodeTx(application, transaction)
	if err != nil || allocated != 106 {
		test.Fatalf("protected watermark: %d %v", allocated, err)
	}
	if _, err := txExec(application.dialect, transaction, `UPDATE offline_salon_sessions SET last_seen_at='2000-01-01T00:00:00Z' WHERE session_id='pg-session'`); err != nil {
		test.Fatal(err)
	}
	allocated, err = nextSalonCodeTx(application, transaction)
	if err != nil || allocated != 101 {
		test.Fatalf("stale session first empty code: %d %v", allocated, err)
	}
	if err := transaction.Commit(); err != nil {
		test.Fatal(err)
	}
}
