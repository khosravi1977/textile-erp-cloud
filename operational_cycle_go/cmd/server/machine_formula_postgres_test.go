package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

// The production database is PostgreSQL, where casting a free-text machine
// identifier such as M-001 to a number aborts the whole statement. This test
// pins that behaviour down against a real PostgreSQL instance when one is
// available (CI provides TEST_POSTGRES_DSN).
func TestPostgresFormulaListSupportsNamedMachines(t *testing.T) {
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
	schema := fmt.Sprintf("formula_test_%d", time.Now().UnixNano())
	if _, err := db.Exec(`CREATE SCHEMA ` + quoteIdent(schema)); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = application.setSearchPath("public")
		_, _ = db.Exec(`DROP SCHEMA IF EXISTS ` + quoteIdent(schema) + ` CASCADE`)
	}()
	if err := application.setSearchPath(schema); err != nil {
		t.Fatal(err)
	}
	if err := application.migrate(); err != nil {
		t.Fatalf("migrate %s: %v", schema, err)
	}

	for _, statement := range []string{
		`INSERT INTO machine_formul (machine,tar_percent,pod_percent) VALUES ('5',50,50)`,
		`INSERT INTO machine_formul (machine,tar_percent,pod_percent) VALUES ('M-001',60,40)`,
		`INSERT INTO chelle (id_chelle,tarikh_chelle,shom_chelle,w_chelle,hambaft_chelle,machin_chelle)
			VALUES (1,'1405/05/01','100',200,'همبافت الف','M-001')`,
		`INSERT INTO chelle_formul (chelle_id,machine,shom_chelle,kala_name,ham_chelle,ham_pod,tar_percent,pod_percent)
			VALUES (1,'M-001','100','مازراتی','همبافت الف','پود الف',50,50)`,
		`INSERT INTO salon (id_salon,metr_salon,w_salon,machin_salon,tarikh_salon,shom_chelle_salon,chelle_id_salon,tar_percent_salon,pod_percent_salon)
			VALUES (1,300,100,'M-001','1405/05/03','100',1,50,50)`,
	} {
		if _, err := application.exec(statement); err != nil {
			t.Fatal(err)
		}
	}

	listRequest := httptest.NewRequest(http.MethodGet, "/api/formulas", nil)
	listResponse := httptest.NewRecorder()
	application.formulas(listResponse, listRequest)
	if listResponse.Code != http.StatusOK {
		t.Fatalf("formula list failed on postgres: %d %s", listResponse.Code, listResponse.Body.String())
	}
	var rows []map[string]any
	if err := json.Unmarshal(listResponse.Body.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected numbered and named machines in the list, got %d: %s", len(rows), listResponse.Body.String())
	}
	if beats, _ := rows[1]["beams"].(float64); beats != 1 {
		t.Fatalf("named machine beam count missing: %v", rows[1])
	}

	saveRequest := httptest.NewRequest(http.MethodPost, "/api/formulas", bytes.NewBufferString(
		`{"machine":"M-001","tar_percent":65,"pod_percent":35,"apply_existing":"all"}`))
	saveResponse := httptest.NewRecorder()
	application.formulas(saveResponse, saveRequest)
	if saveResponse.Code != http.StatusOK {
		t.Fatalf("confirmed formula save failed on postgres: %d %s", saveResponse.Code, saveResponse.Body.String())
	}
	var tar, pod float64
	if err := application.queryRow(`SELECT tar_percent,pod_percent FROM chelle_formul WHERE chelle_id=1`).Scan(&tar, &pod); err != nil {
		t.Fatal(err)
	}
	requirePercent(t, tar, 65, "postgres beam formula after confirmed apply")
	requirePercent(t, pod, 35, "postgres beam formula after confirmed apply")
}
