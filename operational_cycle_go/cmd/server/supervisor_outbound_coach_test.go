package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"textile-operational-cycle/internal/supervisorgraph"
)

func newCoachOutInvoiceFixture(t *testing.T) (*app, supervisorOutInvoiceDraft) {
	t.Helper()
	application, _, _ := newSupervisorSalonTestApp(t)
	kala := "پارچهٔ خروج جوجو"
	for _, code := range []string{"7101", "7102"} {
		id, err := strconv.ParseInt(code, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := application.exec(`INSERT INTO salon
			(id_salon,metr_salon,w_salon,machin_salon,user_salon,tarikh_salon,kala_salon,ham_pod_salon,ham_chelle_salon,shom_chelle_salon)
			VALUES (?,?,?,?,?,?,?,?,?,?)`,
			id, 25.5, 7.5, "M-1", "operator", "1405/10/01", kala, "هم‌بافت پود خروج", "هم‌بافت تار خروج", "CH-JOJO-OUT"); err != nil {
			t.Fatal(err)
		}
	}
	draft := supervisorOutInvoiceDraft{
		InvoiceNo: "OUT-JOJO-1", SanadNo: "000101", Customer: "مشتری خروج جوجو", Kala: kala,
		Items: []supervisorOutInvoiceItem{{ID: "7101"}, {ID: "7102"}},
	}
	return application, draft
}

func coachOutInvoiceGraph(t *testing.T) *supervisorgraph.Graph {
	t.Helper()
	graph, err := supervisorgraph.Load()
	if err != nil {
		t.Fatal(err)
	}
	return graph
}

func evaluateCoachOutInvoice(t *testing.T, application *app, draft supervisorOutInvoiceDraft) supervisorEvaluation {
	t.Helper()
	return application.evaluateSupervisorOutInvoice(context.Background(), coachOutInvoiceGraph(t), draft)
}

func outInvoiceCoachRowCounts(t *testing.T, application *app) []int {
	t.Helper()
	tables := []string{"salon", "f_khor", "loading_sessions", "loading_session_items", "loading_reservations"}
	counts := make([]int, len(tables))
	for i, table := range tables {
		counts[i] = rowCount(t, application, table)
	}
	return counts
}

func requireOutInvoiceRowsUnchanged(t *testing.T, application *app, before []int) {
	t.Helper()
	after := outInvoiceCoachRowCounts(t, application)
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("out-invoice evaluator wrote rows: before=%v after=%v", before, after)
		}
	}
}

func requireOutInvoiceFinding(t *testing.T, evaluation supervisorEvaluation, ruleID string) supervisorSalonNumber {
	t.Helper()
	finding, ok := coachFindingByRule(evaluation, ruleID)
	if !ok {
		t.Fatalf("missing finding %s: %+v", ruleID, evaluation.Findings)
	}
	if !coachOutInvoiceGraph(t).HasActiveRule(evaluation.EvaluatorID, finding.RuleID) {
		t.Fatalf("finding uses a rule that is not active for %s: %+v", evaluation.EvaluatorID, finding)
	}
	return finding
}

func outInvoiceStepStates(evaluation supervisorEvaluation) string {
	states := make([]string, 0, len(evaluation.Steps))
	for _, step := range evaluation.Steps {
		states = append(states, step.State)
	}
	return strings.Join(states, ",")
}

func insertCoachOutInvoiceLoadingSession(t *testing.T, application *app, id, token, invoiceNo, customer, kala, status string, expiresAt time.Time) {
	t.Helper()
	now := time.Now().UTC()
	if _, err := application.exec(`INSERT INTO loading_sessions
		(id,token_hash,invoice_no,sanad_no,customer,kala,status,created_by,created_by_username,created_at,expires_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		id, loadingTokenHash(token), invoiceNo, "000101", customer, kala, status, 1, "admin",
		now.Format(time.RFC3339Nano), expiresAt.Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
}

func reserveCoachOutInvoiceTaghe(t *testing.T, application *app, code, sessionID string) {
	t.Helper()
	if _, err := application.exec(`INSERT INTO loading_reservations (taghe_code,session_id,reserved_at) VALUES (?,?,?)`,
		code, sessionID, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
}

func insertCoachOutInvoiceTaghe(t *testing.T, application *app, id int64, kala string) {
	t.Helper()
	if _, err := application.exec(`INSERT INTO salon
		(id_salon,metr_salon,w_salon,machin_salon,user_salon,tarikh_salon,kala_salon,ham_pod_salon,ham_chelle_salon,shom_chelle_salon)
		VALUES (?,?,?,?,?,?,?,?,?,?)`,
		id, 20.0, 6.0, "M-1", "operator", "1405/10/01", kala, "هم‌بافت پود خروج", "هم‌بافت تار خروج", "CH-JOJO-OUT"); err != nil {
		t.Fatal(err)
	}
}

func insertCoachOutInvoiceRow(t *testing.T, application *app, invoiceNo, code, customer, sanad, kala string) {
	t.Helper()
	if _, err := application.exec(`INSERT INTO f_khor
		(tarikh_f_khor,shom_f_khor,taghe_cod_f_khor,mosh_f_khor,shomare_sanad,kala_name_f_khor)
		VALUES ('1405/10/01',?,?,?,?,?)`, invoiceNo, code, customer, sanad, kala); err != nil {
		t.Fatal(err)
	}
}

// newCoachOutInvoiceEditFixture is the create fixture plus the two f_khor
// line rows that the edit draft is replacing. The edit target is the old
// invoice number, exactly as the form's old_invoice_no field carries it.
func newCoachOutInvoiceEditFixture(t *testing.T) (*app, supervisorOutInvoiceDraft) {
	t.Helper()
	application, draft := newCoachOutInvoiceFixture(t)
	for _, item := range draft.Items {
		insertCoachOutInvoiceRow(t, application, draft.InvoiceNo, item.supervisorTagheCode(), draft.Customer, draft.SanadNo, draft.Kala)
	}
	draft.EditingID = 1
	draft.OldInvoiceNo = draft.InvoiceNo
	return application, draft
}

// outInvoiceCoachStateSnapshot captures the stored rows the evaluator could
// disturb, not only their counts: the full f_khor lines (including ids) and the
// loading-session, item and reservation state. An ALLOW edit must leave it
// byte-for-byte unchanged because the writable handler is the only writer.
func outInvoiceCoachStateSnapshot(t *testing.T, application *app) string {
	t.Helper()
	tables := []struct {
		name  string
		query string
	}{
		{"f_khor", `SELECT id_f_khor, COALESCE(tarikh_f_khor,''), COALESCE(shom_f_khor,''), COALESCE(taghe_cod_f_khor,''), COALESCE(mosh_f_khor,''), COALESCE(shomare_sanad,''), COALESCE(kala_name_f_khor,'') FROM f_khor ORDER BY id_f_khor`},
		{"salon", `SELECT id_salon, COALESCE(metr_salon,0), COALESCE(w_salon,0), COALESCE(kala_salon,'') FROM salon ORDER BY id_salon`},
		{"loading_sessions", `SELECT id, invoice_no, COALESCE(sanad_no,''), customer, kala, status, COALESCE(completed_at,'') FROM loading_sessions ORDER BY id`},
		{"loading_session_items", `SELECT session_id, taghe_code, confirmed_by, confirmed_at FROM loading_session_items ORDER BY session_id, taghe_code`},
		{"loading_reservations", `SELECT taghe_code, session_id, reserved_at FROM loading_reservations ORDER BY taghe_code`},
	}
	var snapshot strings.Builder
	for _, table := range tables {
		rows, err := application.query(table.query)
		if err != nil {
			t.Fatalf("%s snapshot: %v", table.name, err)
		}
		columns, err := rows.Columns()
		if err != nil {
			rows.Close()
			t.Fatalf("%s snapshot columns: %v", table.name, err)
		}
		snapshot.WriteString("[" + table.name + "]\n")
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		for rows.Next() {
			if err := rows.Scan(pointers...); err != nil {
				rows.Close()
				t.Fatalf("%s snapshot scan: %v", table.name, err)
			}
			for i, value := range values {
				if i > 0 {
					snapshot.WriteString("|")
				}
				fmt.Fprintf(&snapshot, "%v", value)
			}
			snapshot.WriteString("\n")
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			t.Fatalf("%s snapshot rows: %v", table.name, err)
		}
		rows.Close()
	}
	return snapshot.String()
}

func requireOutInvoiceStateUnchanged(t *testing.T, application *app, before string) {
	t.Helper()
	if after := outInvoiceCoachStateSnapshot(t, application); after != before {
		t.Fatalf("out-invoice evaluator changed stored state:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func TestSupervisorOutInvoiceReadyIsReadOnlyAndGraphGrounded(t *testing.T) {
	application, draft := newCoachOutInvoiceFixture(t)
	graph := coachOutInvoiceGraph(t)
	before := outInvoiceCoachRowCounts(t, application)

	evaluation := evaluateCoachOutInvoice(t, application, draft)
	if evaluation.GlobalStatus != "ALLOW" || !evaluation.Success {
		t.Fatalf("ready draft status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if len(evaluation.Findings) != 0 {
		t.Fatalf("ready draft findings=%+v", evaluation.Findings)
	}
	if evaluation.Operation != "out_invoice.create" || evaluation.Surface != "out-invoice" ||
		evaluation.EvaluatorID != "evaluator:coach-outbound" || evaluation.WorkflowID != "W-I01" ||
		evaluation.GraphVersion != graph.GraphVersion || evaluation.RuleSetVersion != "jojo-coach-0.1.0" ||
		evaluation.Mode != "coach-readonly" {
		t.Fatalf("out-invoice graph metadata missing: %+v", evaluation)
	}
	if len(evaluation.Steps) != 5 {
		t.Fatalf("out-invoice steps=%+v", evaluation.Steps)
	}
	for i, key := range []string{"draft_fields", "taghe_available", "taghe_free", "loading_session"} {
		step := evaluation.Steps[i]
		if step.Key != key || step.State != "done" || step.Evidence == "" {
			t.Fatalf("out-invoice step %d=%+v, want done %s with evidence", i, step, key)
		}
	}
	if evaluation.Steps[4].Key != "ready" || evaluation.Steps[4].State != "current" {
		t.Fatalf("out-invoice ready step=%+v", evaluation.Steps[4])
	}

	// The items the UI stores are the /out-invoice/taghe/{code} response
	// objects (numeric id, kala, ...). Draft JSON must accept those objects,
	// the plain code strings of the REST payload, and the taghe_code/code
	// aliases.
	variants := []struct {
		name  string
		items any
	}{
		{"taghe info objects", []any{
			map[string]any{"success": true, "id": 7101, "metr": 25.5, "weight": 7.5, "machine": "M-1", "kala": draft.Kala,
				"ham_pod": "هم‌بافت پود خروج", "ham_chelle": "هم‌بافت تار خروج", "shom_chelle": "CH-JOJO-OUT"},
			map[string]any{"success": true, "id": "7102", "kala": draft.Kala},
		}},
		{"rest code strings", []string{"7101", "7102"}},
		{"json number ids", []int{7101, 7102}},
		{"taghe_code and code aliases", []map[string]any{{"taghe_code": "7101"}, {"code": "7102"}}},
		{"duplicate items are de-duplicated", []string{"7101", "7101", "7102"}},
	}
	for _, variant := range variants {
		payload := map[string]any{
			"invoice_no": draft.InvoiceNo, "sanad_no": draft.SanadNo, "customer": draft.Customer,
			"kala": draft.Kala, "items": variant.items, "old_invoice_no": "", "editing_id": 0,
			"loading_session_token": "",
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		var parsed supervisorOutInvoiceDraft
		if err := json.Unmarshal(raw, &parsed); err != nil {
			t.Fatalf("%s: draft unmarshal: %v", variant.name, err)
		}
		got := evaluateCoachOutInvoice(t, application, parsed)
		if got.GlobalStatus != "ALLOW" {
			t.Fatalf("%s: status=%s findings=%+v", variant.name, got.GlobalStatus, got.Findings)
		}
	}
	requireOutInvoiceRowsUnchanged(t, application, before)
}

func TestSupervisorOutInvoiceGuidesMissingFields(t *testing.T) {
	application, draft := newCoachOutInvoiceFixture(t)
	before := outInvoiceCoachRowCounts(t, application)

	evaluation := evaluateCoachOutInvoice(t, application, supervisorOutInvoiceDraft{})
	if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
		t.Fatalf("empty draft status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding := requireOutInvoiceFinding(t, evaluation, "E-002")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "DRAFT_INCOMPLETE" || finding.NextAction == nil ||
		finding.NextAction.Tab != "out-invoice" || finding.NextAction.Field != "form" {
		t.Fatalf("missing fields guidance=%+v", finding)
	}
	for _, want := range []string{"شماره فاکتور", "مشتری", "نام کالا", "طاقه"} {
		if !strings.Contains(finding.Message, want) {
			t.Fatalf("missing fields message=%q does not mention %q", finding.Message, want)
		}
	}
	if states := outInvoiceStepStates(evaluation); states != "current,remaining,remaining,remaining,remaining" {
		t.Fatalf("missing fields steps=%s", states)
	}

	noItems := draft
	noItems.Items = nil
	evaluation = evaluateCoachOutInvoice(t, application, noItems)
	if f := requireOutInvoiceFinding(t, evaluation, "E-002"); f.ReasonCode != "DRAFT_INCOMPLETE" || !strings.Contains(f.Message, "طاقه") {
		t.Fatalf("missing items guidance=%+v", f)
	}
	noKala := draft
	noKala.Kala = "   "
	evaluation = evaluateCoachOutInvoice(t, application, noKala)
	if f := requireOutInvoiceFinding(t, evaluation, "E-002"); f.ReasonCode != "DRAFT_INCOMPLETE" || !strings.Contains(f.Message, "نام کالا") {
		t.Fatalf("missing kala guidance=%+v", f)
	}
	noCode := draft
	noCode.Items = []supervisorOutInvoiceItem{{Kala: draft.Kala}}
	evaluation = evaluateCoachOutInvoice(t, application, noCode)
	if _, ok := coachFindingByRule(evaluation, "I-001"); ok {
		t.Fatalf("item without a code must be reported as an incomplete draft, not a missing taghe: %+v", evaluation.Findings)
	}
	if f := requireOutInvoiceFinding(t, evaluation, "E-002"); !strings.Contains(f.Message, "طاقه") {
		t.Fatalf("item without a code guidance=%+v", f)
	}
	requireOutInvoiceRowsUnchanged(t, application, before)
}

func TestSupervisorOutInvoiceEditAllowsValidUpdateAndStaysReadOnly(t *testing.T) {
	t.Run("same invoice number replaces the line rows", func(t *testing.T) {
		application, draft := newCoachOutInvoiceEditFixture(t)
		beforeCounts := outInvoiceCoachRowCounts(t, application)
		beforeState := outInvoiceCoachStateSnapshot(t, application)
		graph := coachOutInvoiceGraph(t)

		editing := draft
		editing.Customer = "مشتری ویرایش‌شده"
		editing.SanadNo = "000202"
		// 7102 is currently in the edited invoice and is removed by the
		// replace; 7101 stays in the same invoice and must not be reported
		// as already invoiced.
		editing.Items = []supervisorOutInvoiceItem{{ID: "7101"}}
		evaluation := evaluateCoachOutInvoice(t, application, editing)
		if evaluation.GlobalStatus != "ALLOW" || !evaluation.Success {
			t.Fatalf("valid edit status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		if len(evaluation.Findings) != 0 {
			t.Fatalf("valid edit findings=%+v", evaluation.Findings)
		}
		if evaluation.Operation != "out_invoice.update" || evaluation.Surface != "out-invoice" ||
			evaluation.EvaluatorID != "evaluator:coach-outbound" || evaluation.WorkflowID != "W-I01" ||
			evaluation.GraphVersion != graph.GraphVersion || evaluation.RuleSetVersion != "jojo-coach-0.1.0" ||
			evaluation.Mode != "coach-readonly" {
			t.Fatalf("edit graph metadata missing: %+v", evaluation)
		}
		if states := outInvoiceStepStates(evaluation); states != "done,done,done,done,current" {
			t.Fatalf("valid edit steps=%s", states)
		}
		if !strings.Contains(evaluation.Steps[0].Evidence, "edit=true") ||
			!strings.Contains(evaluation.Steps[0].Evidence, "old_invoice_no=OUT-JOJO-1") ||
			!strings.Contains(evaluation.Steps[0].Evidence, "exists=true") ||
			!strings.Contains(evaluation.Steps[0].Evidence, "old_rows=2") ||
			!strings.Contains(evaluation.Steps[0].Evidence, "old_taghes=2") {
			t.Fatalf("edit field evidence=%q", evaluation.Steps[0].Evidence)
		}
		if !strings.Contains(evaluation.Steps[2].Evidence, "edit=true") ||
			!strings.Contains(evaluation.Steps[2].Evidence, "old_rows_excluded=2") {
			t.Fatalf("edit free evidence=%q", evaluation.Steps[2].Evidence)
		}
		requireOutInvoiceRowsUnchanged(t, application, beforeCounts)
		requireOutInvoiceStateUnchanged(t, application, beforeState)
	})

	t.Run("old invoice number alone selects update", func(t *testing.T) {
		application, draft := newCoachOutInvoiceEditFixture(t)
		draft.EditingID = 0
		beforeState := outInvoiceCoachStateSnapshot(t, application)
		evaluation := evaluateCoachOutInvoice(t, application, draft)
		if evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "out_invoice.update" {
			t.Fatalf("old_invoice_no edit status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		requireOutInvoiceStateUnchanged(t, application, beforeState)
	})

	t.Run("rename to a free invoice number keeps own taghes", func(t *testing.T) {
		application, draft := newCoachOutInvoiceEditFixture(t)
		draft.InvoiceNo = "OUT-JOJO-RENAMED"
		beforeCounts := outInvoiceCoachRowCounts(t, application)
		beforeState := outInvoiceCoachStateSnapshot(t, application)
		evaluation := evaluateCoachOutInvoice(t, application, draft)
		if evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "out_invoice.update" {
			t.Fatalf("rename edit status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if states := outInvoiceStepStates(evaluation); states != "done,done,done,done,current" {
			t.Fatalf("rename edit steps=%s", states)
		}
		requireOutInvoiceRowsUnchanged(t, application, beforeCounts)
		requireOutInvoiceStateUnchanged(t, application, beforeState)
	})

	t.Run("case-only number change is not a duplicate", func(t *testing.T) {
		application, draft := newCoachOutInvoiceEditFixture(t)
		draft.InvoiceNo = strings.ToLower(draft.InvoiceNo)
		beforeState := outInvoiceCoachStateSnapshot(t, application)
		evaluation := evaluateCoachOutInvoice(t, application, draft)
		if evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "out_invoice.update" {
			t.Fatalf("case-only rename status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		requireOutInvoiceStateUnchanged(t, application, beforeState)
	})
}

func TestSupervisorOutInvoiceEditGuidesMissingInvoiceTarget(t *testing.T) {
	t.Run("missing old invoice", func(t *testing.T) {
		application, draft := newCoachOutInvoiceFixture(t)
		draft.EditingID = 1
		draft.OldInvoiceNo = "OUT-GHOST"
		draft.InvoiceNo = "OUT-GHOST"
		beforeCounts := outInvoiceCoachRowCounts(t, application)
		beforeState := outInvoiceCoachStateSnapshot(t, application)
		evaluation := evaluateCoachOutInvoice(t, application, draft)
		if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success || evaluation.Operation != "out_invoice.update" {
			t.Fatalf("missing old invoice status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding := requireOutInvoiceFinding(t, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "NOT_FOUND" ||
			!strings.Contains(finding.Message, "OUT-GHOST") || finding.NextAction == nil ||
			finding.NextAction.Tab != "out-invoice" || finding.NextAction.Field != "old_invoice_no" {
			t.Fatalf("missing old invoice guidance=%+v", finding)
		}
		if hasCoachRule(evaluation, "PILOT-EDIT-001") || len(evaluation.Findings) != 1 {
			t.Fatalf("missing old invoice findings=%+v", evaluation.Findings)
		}
		if states := outInvoiceStepStates(evaluation); states != "done,current,remaining,remaining,remaining" {
			t.Fatalf("missing old invoice steps=%s", states)
		}
		requireOutInvoiceRowsUnchanged(t, application, beforeCounts)
		requireOutInvoiceStateUnchanged(t, application, beforeState)
	})

	t.Run("missing old invoice identified by old number only", func(t *testing.T) {
		application, draft := newCoachOutInvoiceFixture(t)
		draft.EditingID = 0
		draft.OldInvoiceNo = "OUT-GHOST"
		evaluation := evaluateCoachOutInvoice(t, application, draft)
		if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "out_invoice.update" {
			t.Fatalf("old-number-only missing invoice status=%s operation=%s", evaluation.GlobalStatus, evaluation.Operation)
		}
		if f := requireOutInvoiceFinding(t, evaluation, "E-002"); f.ReasonCode != "NOT_FOUND" {
			t.Fatalf("old-number-only missing invoice guidance=%+v", f)
		}
	})

	t.Run("old invoice identity is exact", func(t *testing.T) {
		application, draft := newCoachOutInvoiceEditFixture(t)
		draft.OldInvoiceNo = strings.ToLower(draft.OldInvoiceNo)
		evaluation := evaluateCoachOutInvoice(t, application, draft)
		if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "out_invoice.update" {
			t.Fatalf("case-different old invoice status=%s operation=%s", evaluation.GlobalStatus, evaluation.Operation)
		}
		if f := requireOutInvoiceFinding(t, evaluation, "E-002"); f.ReasonCode != "NOT_FOUND" {
			t.Fatalf("case-different old invoice must not resolve: %+v", f)
		}
	})

	t.Run("editing marker without old invoice number", func(t *testing.T) {
		application, draft := newCoachOutInvoiceFixture(t)
		draft.EditingID = 1
		draft.OldInvoiceNo = ""
		beforeCounts := outInvoiceCoachRowCounts(t, application)
		beforeState := outInvoiceCoachStateSnapshot(t, application)
		evaluation := evaluateCoachOutInvoice(t, application, draft)
		if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "out_invoice.update" {
			t.Fatalf("editing marker only status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding := requireOutInvoiceFinding(t, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "DRAFT_INCOMPLETE" ||
			!strings.Contains(finding.Message, "شماره فاکتور قبلی") {
			t.Fatalf("editing marker only guidance=%+v", finding)
		}
		if hasCoachRule(evaluation, "PILOT-EDIT-001") {
			t.Fatalf("editing marker only must not fall back to PILOT-EDIT-001: %+v", evaluation.Findings)
		}
		if states := outInvoiceStepStates(evaluation); states != "current,remaining,remaining,remaining,remaining" {
			t.Fatalf("editing marker only steps=%s", states)
		}
		requireOutInvoiceRowsUnchanged(t, application, beforeCounts)
		requireOutInvoiceStateUnchanged(t, application, beforeState)
	})
}

func TestSupervisorOutInvoiceGuidesMissingTagheAndKalaMismatch(t *testing.T) {
	application, draft := newCoachOutInvoiceFixture(t)
	before := outInvoiceCoachRowCounts(t, application)

	missing := draft
	missing.Items = []supervisorOutInvoiceItem{{ID: "7101"}, {ID: "999999"}}
	evaluation := evaluateCoachOutInvoice(t, application, missing)
	if evaluation.GlobalStatus != "GUIDE" {
		t.Fatalf("missing taghe status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding := requireOutInvoiceFinding(t, evaluation, "I-001")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "TAGHE_NOT_FOUND" || !strings.Contains(finding.Message, "999999") {
		t.Fatalf("missing taghe guidance=%+v", finding)
	}
	if _, ok := coachFindingByRule(evaluation, "I-002"); ok {
		t.Fatalf("matching taghe must not produce a kala mismatch: %+v", evaluation.Findings)
	}
	if states := outInvoiceStepStates(evaluation); states != "done,current,remaining,remaining,remaining" {
		t.Fatalf("missing taghe steps=%s", states)
	}

	mismatch := draft
	mismatch.Kala = "پارچهٔ دیگر"
	evaluation = evaluateCoachOutInvoice(t, application, mismatch)
	if evaluation.GlobalStatus != "GUIDE" {
		t.Fatalf("kala mismatch status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding = requireOutInvoiceFinding(t, evaluation, "I-002")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "KALA_MISMATCH" ||
		!strings.Contains(finding.Message, "7101") || !strings.Contains(finding.Message, "7102") {
		t.Fatalf("kala mismatch guidance=%+v", finding)
	}
	if states := outInvoiceStepStates(evaluation); states != "done,current,remaining,remaining,remaining" {
		t.Fatalf("kala mismatch steps=%s", states)
	}

	both := mismatch
	both.Items = []supervisorOutInvoiceItem{{ID: "7101"}, {ID: "999999"}}
	evaluation = evaluateCoachOutInvoice(t, application, both)
	if _, ok := coachFindingByRule(evaluation, "I-001"); !ok {
		t.Fatalf("combined draft must report the missing taghe: %+v", evaluation.Findings)
	}
	if _, ok := coachFindingByRule(evaluation, "I-002"); !ok {
		t.Fatalf("combined draft must report the kala mismatch: %+v", evaluation.Findings)
	}
	for _, step := range evaluation.Steps {
		if step.State == "done" && step.Key != "draft_fields" {
			t.Fatalf("unavailable taghes marked a later step done: %+v", evaluation.Steps)
		}
	}
	requireOutInvoiceRowsUnchanged(t, application, before)
}

func TestSupervisorOutInvoiceGuidesTagheAlreadyInInvoice(t *testing.T) {
	application, draft := newCoachOutInvoiceFixture(t)
	if _, err := application.exec(`INSERT INTO f_khor
		(tarikh_f_khor,shom_f_khor,taghe_cod_f_khor,mosh_f_khor,shomare_sanad,kala_name_f_khor)
		VALUES ('1405/10/01','OUT-OTHER','7102',?,?,?)`, draft.Customer, "000777", draft.Kala); err != nil {
		t.Fatal(err)
	}
	before := outInvoiceCoachRowCounts(t, application)

	evaluation := evaluateCoachOutInvoice(t, application, draft)
	if evaluation.GlobalStatus != "GUIDE" {
		t.Fatalf("already invoiced status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	finding := requireOutInvoiceFinding(t, evaluation, "I-003")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "TAGHE_ALREADY_INVOICED" ||
		!strings.Contains(finding.Message, "7102") || !strings.Contains(finding.Message, "OUT-OTHER") {
		t.Fatalf("already invoiced guidance=%+v", finding)
	}
	if states := outInvoiceStepStates(evaluation); states != "done,done,current,remaining,remaining" {
		t.Fatalf("already invoiced steps=%s", states)
	}
	requireOutInvoiceRowsUnchanged(t, application, before)
}

func TestSupervisorOutInvoiceGuidesLoadingReservationAndAcceptsOwnSession(t *testing.T) {
	application, draft := newCoachOutInvoiceFixture(t)
	future := time.Now().UTC().Add(time.Hour)
	insertCoachOutInvoiceLoadingSession(t, application, "session-other", "token-other", "OUT-B", "مشتری ب", draft.Kala, "active", future)
	insertCoachOutInvoiceLoadingSession(t, application, "session-own", "token-own", draft.InvoiceNo, draft.Customer, draft.Kala, "active", future)
	reserveCoachOutInvoiceTaghe(t, application, "7101", "session-other")
	before := outInvoiceCoachRowCounts(t, application)

	// No token: the reservation is a conflict and a loading token is required.
	evaluation := evaluateCoachOutInvoice(t, application, draft)
	if evaluation.GlobalStatus != "GUIDE" {
		t.Fatalf("reserved without token status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	reserved := requireOutInvoiceFinding(t, evaluation, "I-003")
	if reserved.Decision != "GUIDE" || reserved.ReasonCode != "TAGHE_RESERVED_IN_LOADING" ||
		!strings.Contains(reserved.Message, "7101") {
		t.Fatalf("reserved guidance=%+v", reserved)
	}
	required := requireOutInvoiceFinding(t, evaluation, "I-004")
	if required.Decision != "GUIDE" || required.ReasonCode != "LOADING_SESSION_REQUIRED" {
		t.Fatalf("required loading token guidance=%+v", required)
	}
	if states := outInvoiceStepStates(evaluation); states != "done,done,current,remaining,remaining" {
		t.Fatalf("reserved without token steps=%s", states)
	}

	// A valid token for a different matching session still conflicts with
	// the other session's reservation; no "required token" finding is added.
	otherToken := draft
	otherToken.LoadingSessionToken = "token-own"
	evaluation = evaluateCoachOutInvoice(t, application, otherToken)
	if evaluation.GlobalStatus != "GUIDE" {
		t.Fatalf("other session reservation status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if f := requireOutInvoiceFinding(t, evaluation, "I-003"); f.ReasonCode != "TAGHE_RESERVED_IN_LOADING" {
		t.Fatalf("other session reservation guidance=%+v", f)
	}
	if _, ok := coachFindingByRule(evaluation, "I-004"); ok {
		t.Fatalf("a supplied valid token must not add LOADING_SESSION_REQUIRED: %+v", evaluation.Findings)
	}
	requireOutInvoiceRowsUnchanged(t, application, before)

	// A reservation owned by the validated session is the normal loading
	// flow outInvoice itself finalises; the coach must not call it a conflict.
	t.Run("own session reservation", func(t *testing.T) {
		ownApplication, ownDraft := newCoachOutInvoiceFixture(t)
		insertCoachOutInvoiceLoadingSession(t, ownApplication, "session-own", "token-own", ownDraft.InvoiceNo, ownDraft.Customer, ownDraft.Kala, "active", future)
		reserveCoachOutInvoiceTaghe(t, ownApplication, "7101", "session-own")
		ownBefore := outInvoiceCoachRowCounts(t, ownApplication)
		ownDraft.LoadingSessionToken = "token-own"
		evaluation := evaluateCoachOutInvoice(t, ownApplication, ownDraft)
		if evaluation.GlobalStatus != "ALLOW" {
			t.Fatalf("own session reservation status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		if states := outInvoiceStepStates(evaluation); states != "done,done,done,done,current" {
			t.Fatalf("own session reservation steps=%s", states)
		}
		if !strings.Contains(evaluation.Steps[3].Evidence, "session-own") {
			t.Fatalf("loading session evidence=%q", evaluation.Steps[3].Evidence)
		}
		requireOutInvoiceRowsUnchanged(t, ownApplication, ownBefore)
		var status string
		if err := ownApplication.queryRow(`SELECT status FROM loading_sessions WHERE id='session-own'`).Scan(&status); err != nil || status != "active" {
			t.Fatalf("coach changed loading session status: %q %v", status, err)
		}
	})
}

func TestSupervisorOutInvoiceGuidesInvalidInactiveAndMismatchedLoadingToken(t *testing.T) {
	application, draft := newCoachOutInvoiceFixture(t)
	now := time.Now().UTC()
	insertCoachOutInvoiceLoadingSession(t, application, "session-expired", "token-expired", draft.InvoiceNo, draft.Customer, draft.Kala, "active", now.Add(-time.Hour))
	insertCoachOutInvoiceLoadingSession(t, application, "session-cancelled", "token-cancelled", draft.InvoiceNo, draft.Customer, draft.Kala, "cancelled", now.Add(time.Hour))
	insertCoachOutInvoiceLoadingSession(t, application, "session-completed", "token-completed", draft.InvoiceNo, draft.Customer, draft.Kala, "completed", now.Add(time.Hour))
	insertCoachOutInvoiceLoadingSession(t, application, "session-mismatch", "token-mismatch", draft.InvoiceNo, "مشتری دیگر", draft.Kala, "active", now.Add(time.Hour))
	insertCoachOutInvoiceLoadingSession(t, application, "session-kala", "token-kala", draft.InvoiceNo, draft.Customer, "پارچهٔ دیگر", "active", now.Add(time.Hour))
	insertCoachOutInvoiceLoadingSession(t, application, "session-ok", "token-ok", draft.InvoiceNo, draft.Customer, draft.Kala, "active", now.Add(time.Hour))
	before := outInvoiceCoachRowCounts(t, application)

	cases := []struct {
		name       string
		token      string
		reasonCode string
	}{
		{"unknown token", "no-such-token", "INVALID_LOADING_TOKEN"},
		{"expired session", "token-expired", "LOADING_SESSION_INACTIVE"},
		{"cancelled session", "token-cancelled", "LOADING_SESSION_INACTIVE"},
		{"completed session", "token-completed", "LOADING_SESSION_INACTIVE"},
		{"customer mismatch", "token-mismatch", "LOADING_SESSION_MISMATCH"},
		{"kala mismatch", "token-kala", "LOADING_SESSION_MISMATCH"},
	}
	for _, tc := range cases {
		bad := draft
		bad.LoadingSessionToken = tc.token
		evaluation := evaluateCoachOutInvoice(t, application, bad)
		if evaluation.GlobalStatus != "GUIDE" || !evaluation.Success {
			t.Fatalf("%s: status=%s findings=%+v", tc.name, evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireOutInvoiceFinding(t, evaluation, "I-004")
		if finding.Decision != "GUIDE" || finding.ReasonCode != tc.reasonCode {
			t.Fatalf("%s: guidance=%+v", tc.name, finding)
		}
		if states := outInvoiceStepStates(evaluation); states != "done,done,current,remaining,remaining" {
			t.Fatalf("%s: steps=%s", tc.name, states)
		}
	}

	good := draft
	good.LoadingSessionToken = "token-ok"
	evaluation := evaluateCoachOutInvoice(t, application, good)
	if evaluation.GlobalStatus != "ALLOW" {
		t.Fatalf("valid loading token status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
	}
	if states := outInvoiceStepStates(evaluation); states != "done,done,done,done,current" {
		t.Fatalf("valid loading token steps=%s", states)
	}
	if !strings.Contains(evaluation.Steps[3].Evidence, "active") {
		t.Fatalf("valid loading token evidence=%q", evaluation.Steps[3].Evidence)
	}
	requireOutInvoiceRowsUnchanged(t, application, before)
}

func TestSupervisorOutInvoiceReportsUnknownWhenFactsUnavailable(t *testing.T) {
	t.Run("transaction", func(t *testing.T) {
		application, draft := newCoachOutInvoiceFixture(t)
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachOutInvoice(t, application, draft)
		if evaluation.GlobalStatus != "UNKNOWN" {
			t.Fatalf("closed database status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireOutInvoiceFinding(t, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("closed database guidance=%+v", finding)
		}
		if states := outInvoiceStepStates(evaluation); states != "done,current,remaining,remaining,remaining" {
			t.Fatalf("closed database steps=%s", states)
		}
	})
	t.Run("salon", func(t *testing.T) {
		application, draft := newCoachOutInvoiceFixture(t)
		if _, err := application.exec(`DROP TABLE salon`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachOutInvoice(t, application, draft)
		if evaluation.GlobalStatus != "UNKNOWN" {
			t.Fatalf("missing salon table status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		if f := requireOutInvoiceFinding(t, evaluation, "G-002"); f.Decision != "UNKNOWN" {
			t.Fatalf("missing salon table guidance=%+v", f)
		}
		if states := outInvoiceStepStates(evaluation); states != "done,current,remaining,remaining,remaining" {
			t.Fatalf("missing salon table steps=%s", states)
		}
	})
	t.Run("f_khor", func(t *testing.T) {
		application, draft := newCoachOutInvoiceFixture(t)
		if _, err := application.exec(`DROP TABLE f_khor`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachOutInvoice(t, application, draft)
		if evaluation.GlobalStatus != "UNKNOWN" {
			t.Fatalf("missing f_khor table status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		if f := requireOutInvoiceFinding(t, evaluation, "G-002"); f.Decision != "UNKNOWN" {
			t.Fatalf("missing f_khor table guidance=%+v", f)
		}
		if states := outInvoiceStepStates(evaluation); states != "done,done,current,remaining,remaining" {
			t.Fatalf("missing f_khor table steps=%s", states)
		}
	})
	t.Run("loading_reservations", func(t *testing.T) {
		application, draft := newCoachOutInvoiceFixture(t)
		if _, err := application.exec(`DROP TABLE loading_reservations`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachOutInvoice(t, application, draft)
		if evaluation.GlobalStatus != "UNKNOWN" {
			t.Fatalf("missing reservations table status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		if f := requireOutInvoiceFinding(t, evaluation, "G-002"); f.Decision != "UNKNOWN" {
			t.Fatalf("missing reservations table guidance=%+v", f)
		}
		if states := outInvoiceStepStates(evaluation); states != "done,done,current,remaining,remaining" {
			t.Fatalf("missing reservations table steps=%s", states)
		}
	})
	t.Run("loading_sessions", func(t *testing.T) {
		application, draft := newCoachOutInvoiceFixture(t)
		if _, err := application.exec(`DROP TABLE loading_sessions`); err != nil {
			t.Fatal(err)
		}
		withToken := draft
		withToken.LoadingSessionToken = "some-token"
		evaluation := evaluateCoachOutInvoice(t, application, withToken)
		if evaluation.GlobalStatus != "UNKNOWN" {
			t.Fatalf("missing loading sessions table status=%s findings=%+v", evaluation.GlobalStatus, evaluation.Findings)
		}
		if f := requireOutInvoiceFinding(t, evaluation, "G-002"); f.Decision != "UNKNOWN" {
			t.Fatalf("missing loading sessions table guidance=%+v", f)
		}
		if states := outInvoiceStepStates(evaluation); states != "done,done,current,remaining,remaining" {
			t.Fatalf("missing loading sessions table steps=%s", states)
		}
	})
}

func TestSupervisorOutInvoiceEditKeepsFieldAndTagheValidation(t *testing.T) {
	fieldCases := []struct {
		name   string
		mutate func(*supervisorOutInvoiceDraft)
		want   string
	}{
		{"missing invoice number", func(d *supervisorOutInvoiceDraft) { d.InvoiceNo = " " }, "شماره فاکتور"},
		{"missing customer", func(d *supervisorOutInvoiceDraft) { d.Customer = "" }, "مشتری"},
		{"missing kala", func(d *supervisorOutInvoiceDraft) { d.Kala = "" }, "نام کالا"},
		{"missing items", func(d *supervisorOutInvoiceDraft) { d.Items = nil }, "طاقه"},
		{"item without code", func(d *supervisorOutInvoiceDraft) {
			d.Items = []supervisorOutInvoiceItem{{Kala: d.Kala}}
		}, "طاقه"},
	}
	for _, tc := range fieldCases {
		t.Run(tc.name, func(t *testing.T) {
			application, draft := newCoachOutInvoiceEditFixture(t)
			beforeCounts := outInvoiceCoachRowCounts(t, application)
			beforeState := outInvoiceCoachStateSnapshot(t, application)
			editing := draft
			tc.mutate(&editing)
			evaluation := evaluateCoachOutInvoice(t, application, editing)
			if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "out_invoice.update" {
				t.Fatalf("invalid edit status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
			}
			finding := requireOutInvoiceFinding(t, evaluation, "E-002")
			if finding.Decision != "GUIDE" || finding.ReasonCode != "DRAFT_INCOMPLETE" || !strings.Contains(finding.Message, tc.want) {
				t.Fatalf("invalid edit guidance=%+v want=%q", finding, tc.want)
			}
			if hasCoachRule(evaluation, "PILOT-EDIT-001") || hasCoachRule(evaluation, "G-002") {
				t.Fatalf("invalid edit must not fall back to UNKNOWN: %+v", evaluation.Findings)
			}
			requireOutInvoiceRowsUnchanged(t, application, beforeCounts)
			requireOutInvoiceStateUnchanged(t, application, beforeState)
		})
	}

	t.Run("kala mismatch", func(t *testing.T) {
		application, draft := newCoachOutInvoiceEditFixture(t)
		beforeState := outInvoiceCoachStateSnapshot(t, application)
		draft.Kala = "پارچهٔ دیگر"
		evaluation := evaluateCoachOutInvoice(t, application, draft)
		if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "out_invoice.update" {
			t.Fatalf("edit kala mismatch status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding := requireOutInvoiceFinding(t, evaluation, "I-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "KALA_MISMATCH" {
			t.Fatalf("edit kala mismatch guidance=%+v", finding)
		}
		if states := outInvoiceStepStates(evaluation); states != "done,current,remaining,remaining,remaining" {
			t.Fatalf("edit kala mismatch steps=%s", states)
		}
		if _, ok := coachFindingByRule(evaluation, "I-003"); ok {
			t.Fatalf("kala mismatch must not be reported as an invoice conflict: %+v", evaluation.Findings)
		}
		requireOutInvoiceStateUnchanged(t, application, beforeState)
	})

	t.Run("missing taghe", func(t *testing.T) {
		application, draft := newCoachOutInvoiceEditFixture(t)
		beforeState := outInvoiceCoachStateSnapshot(t, application)
		draft.Items = append(draft.Items, supervisorOutInvoiceItem{ID: "999999"})
		evaluation := evaluateCoachOutInvoice(t, application, draft)
		if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "out_invoice.update" {
			t.Fatalf("edit missing taghe status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding := requireOutInvoiceFinding(t, evaluation, "I-001")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "TAGHE_NOT_FOUND" || !strings.Contains(finding.Message, "999999") {
			t.Fatalf("edit missing taghe guidance=%+v", finding)
		}
		if states := outInvoiceStepStates(evaluation); states != "done,current,remaining,remaining,remaining" {
			t.Fatalf("edit missing taghe steps=%s", states)
		}
		requireOutInvoiceStateUnchanged(t, application, beforeState)
	})
}

func TestSupervisorOutInvoiceGuidesDuplicateInvoiceNumber(t *testing.T) {
	t.Run("edit rename onto another invoice", func(t *testing.T) {
		application, draft := newCoachOutInvoiceEditFixture(t)
		insertCoachOutInvoiceTaghe(t, application, 7103, draft.Kala)
		insertCoachOutInvoiceRow(t, application, "OUT-OTHER", "7103", "مشتری دیگر", "000333", draft.Kala)
		beforeCounts := outInvoiceCoachRowCounts(t, application)
		beforeState := outInvoiceCoachStateSnapshot(t, application)
		editing := draft
		editing.InvoiceNo = "OUT-OTHER"
		evaluation := evaluateCoachOutInvoice(t, application, editing)
		if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "out_invoice.update" {
			t.Fatalf("duplicate invoice number status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding := requireOutInvoiceFinding(t, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "DUPLICATE_INVOICE_NO" || !strings.Contains(finding.Message, "OUT-OTHER") ||
			finding.NextAction == nil || finding.NextAction.Field != "invoice_no" {
			t.Fatalf("duplicate invoice number guidance=%+v", finding)
		}
		if hasCoachRule(evaluation, "I-003") {
			t.Fatalf("duplicate number must be reported before taghe availability: %+v", evaluation.Findings)
		}
		if states := outInvoiceStepStates(evaluation); states != "done,done,current,remaining,remaining" {
			t.Fatalf("duplicate invoice number steps=%s", states)
		}
		requireOutInvoiceRowsUnchanged(t, application, beforeCounts)
		requireOutInvoiceStateUnchanged(t, application, beforeState)
	})

	t.Run("create with an existing invoice number", func(t *testing.T) {
		application, draft := newCoachOutInvoiceFixture(t)
		insertCoachOutInvoiceTaghe(t, application, 7103, draft.Kala)
		insertCoachOutInvoiceRow(t, application, "OUT-OTHER", "7103", "مشتری دیگر", "000333", draft.Kala)
		beforeCounts := outInvoiceCoachRowCounts(t, application)
		beforeState := outInvoiceCoachStateSnapshot(t, application)
		creating := draft
		creating.InvoiceNo = "OUT-OTHER"
		evaluation := evaluateCoachOutInvoice(t, application, creating)
		if evaluation.Operation != "out_invoice.create" || evaluation.GlobalStatus != "GUIDE" {
			t.Fatalf("create duplicate invoice number status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding := requireOutInvoiceFinding(t, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "DUPLICATE_INVOICE_NO" || !strings.Contains(finding.Message, "OUT-OTHER") {
			t.Fatalf("create duplicate invoice number guidance=%+v", finding)
		}
		requireOutInvoiceRowsUnchanged(t, application, beforeCounts)
		requireOutInvoiceStateUnchanged(t, application, beforeState)
	})
}

func TestSupervisorOutInvoiceEditExcludesOnlyItsOwnInvoiceRows(t *testing.T) {
	t.Run("items still in the edited invoice are allowed", func(t *testing.T) {
		application, draft := newCoachOutInvoiceEditFixture(t)
		beforeCounts := outInvoiceCoachRowCounts(t, application)
		beforeState := outInvoiceCoachStateSnapshot(t, application)
		evaluation := evaluateCoachOutInvoice(t, application, draft)
		if evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "out_invoice.update" {
			t.Fatalf("own invoice rows status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		requireOutInvoiceRowsUnchanged(t, application, beforeCounts)
		requireOutInvoiceStateUnchanged(t, application, beforeState)
	})

	t.Run("taghe in another invoice blocks an added item", func(t *testing.T) {
		application, draft := newCoachOutInvoiceEditFixture(t)
		insertCoachOutInvoiceTaghe(t, application, 7103, draft.Kala)
		insertCoachOutInvoiceRow(t, application, "OUT-OTHER", "7103", "مشتری دیگر", "000333", draft.Kala)
		beforeCounts := outInvoiceCoachRowCounts(t, application)
		beforeState := outInvoiceCoachStateSnapshot(t, application)
		draft.Items = append(draft.Items, supervisorOutInvoiceItem{ID: "7103"})
		evaluation := evaluateCoachOutInvoice(t, application, draft)
		if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "out_invoice.update" {
			t.Fatalf("other invoice taghe status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding := requireOutInvoiceFinding(t, evaluation, "I-003")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "TAGHE_ALREADY_INVOICED" ||
			!strings.Contains(finding.Message, "7103") || !strings.Contains(finding.Message, "OUT-OTHER") {
			t.Fatalf("other invoice taghe guidance=%+v", finding)
		}
		if strings.Contains(finding.Message, "7101") || strings.Contains(finding.Message, "7102") {
			t.Fatalf("own invoice taghes must be excluded from the conflict: %q", finding.Message)
		}
		if states := outInvoiceStepStates(evaluation); states != "done,done,current,remaining,remaining" {
			t.Fatalf("other invoice taghe steps=%s", states)
		}
		requireOutInvoiceRowsUnchanged(t, application, beforeCounts)
		requireOutInvoiceStateUnchanged(t, application, beforeState)
	})

	t.Run("a second invoice row for a kept taghe still blocks", func(t *testing.T) {
		application, draft := newCoachOutInvoiceEditFixture(t)
		insertCoachOutInvoiceRow(t, application, "OUT-OTHER", "7102", "مشتری دیگر", "000333", draft.Kala)
		beforeState := outInvoiceCoachStateSnapshot(t, application)
		evaluation := evaluateCoachOutInvoice(t, application, draft)
		if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "out_invoice.update" {
			t.Fatalf("duplicate row in another invoice status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding := requireOutInvoiceFinding(t, evaluation, "I-003")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "TAGHE_ALREADY_INVOICED" ||
			!strings.Contains(finding.Message, "7102") || !strings.Contains(finding.Message, "OUT-OTHER") {
			t.Fatalf("duplicate row in another invoice guidance=%+v", finding)
		}
		if strings.Contains(finding.Message, "7101") {
			t.Fatalf("own invoice taghe 7101 must be excluded: %q", finding.Message)
		}
		requireOutInvoiceStateUnchanged(t, application, beforeState)
	})
}

func TestSupervisorOutInvoiceEditRespectsOtherLoadingReservations(t *testing.T) {
	application, draft := newCoachOutInvoiceEditFixture(t)
	future := time.Now().UTC().Add(time.Hour)
	insertCoachOutInvoiceLoadingSession(t, application, "session-other", "token-other", "OUT-B", "مشتری ب", draft.Kala, "active", future)
	insertCoachOutInvoiceLoadingSession(t, application, "session-own", "token-own", draft.InvoiceNo, draft.Customer, draft.Kala, "active", future)
	reserveCoachOutInvoiceTaghe(t, application, "7101", "session-other")
	beforeCounts := outInvoiceCoachRowCounts(t, application)
	beforeState := outInvoiceCoachStateSnapshot(t, application)

	// No token: another session's reservation blocks the edit and requires a token.
	evaluation := evaluateCoachOutInvoice(t, application, draft)
	if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "out_invoice.update" {
		t.Fatalf("edit reserved without token status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
	}
	reserved := requireOutInvoiceFinding(t, evaluation, "I-003")
	if reserved.Decision != "GUIDE" || reserved.ReasonCode != "TAGHE_RESERVED_IN_LOADING" || !strings.Contains(reserved.Message, "7101") {
		t.Fatalf("edit reserved guidance=%+v", reserved)
	}
	required := requireOutInvoiceFinding(t, evaluation, "I-004")
	if required.Decision != "GUIDE" || required.ReasonCode != "LOADING_SESSION_REQUIRED" {
		t.Fatalf("edit loading token required guidance=%+v", required)
	}
	if states := outInvoiceStepStates(evaluation); states != "done,done,current,remaining,remaining" {
		t.Fatalf("edit reserved without token steps=%s", states)
	}
	requireOutInvoiceRowsUnchanged(t, application, beforeCounts)
	requireOutInvoiceStateUnchanged(t, application, beforeState)

	// A valid token for this invoice does not let the edit take another
	// session's reservation, and no "required token" finding is added.
	otherToken := draft
	otherToken.LoadingSessionToken = "token-own"
	evaluation = evaluateCoachOutInvoice(t, application, otherToken)
	if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "out_invoice.update" {
		t.Fatalf("edit other reservation status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
	}
	if f := requireOutInvoiceFinding(t, evaluation, "I-003"); f.ReasonCode != "TAGHE_RESERVED_IN_LOADING" {
		t.Fatalf("edit other reservation guidance=%+v", f)
	}
	if hasCoachRule(evaluation, "I-004") {
		t.Fatalf("valid edit token must not add LOADING_SESSION_REQUIRED: %+v", evaluation.Findings)
	}
	requireOutInvoiceRowsUnchanged(t, application, beforeCounts)
	requireOutInvoiceStateUnchanged(t, application, beforeState)
}

func TestSupervisorOutInvoiceEditAcceptsOwnLoadingSessionAndStaysReadOnly(t *testing.T) {
	application, draft := newCoachOutInvoiceEditFixture(t)
	future := time.Now().UTC().Add(time.Hour)
	insertCoachOutInvoiceLoadingSession(t, application, "session-own", "token-own", draft.InvoiceNo, draft.Customer, draft.Kala, "active", future)
	reserveCoachOutInvoiceTaghe(t, application, "7101", "session-own")
	beforeCounts := outInvoiceCoachRowCounts(t, application)
	beforeState := outInvoiceCoachStateSnapshot(t, application)
	draft.LoadingSessionToken = "token-own"

	evaluation := evaluateCoachOutInvoice(t, application, draft)
	if evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "out_invoice.update" {
		t.Fatalf("edit own session status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
	}
	if len(evaluation.Findings) != 0 {
		t.Fatalf("edit own session findings=%+v", evaluation.Findings)
	}
	if states := outInvoiceStepStates(evaluation); states != "done,done,done,done,current" {
		t.Fatalf("edit own session steps=%s", states)
	}
	if !strings.Contains(evaluation.Steps[3].Evidence, "session-own") {
		t.Fatalf("edit own session evidence=%q", evaluation.Steps[3].Evidence)
	}
	requireOutInvoiceRowsUnchanged(t, application, beforeCounts)
	requireOutInvoiceStateUnchanged(t, application, beforeState)

	var status, completedAt string
	if err := application.queryRow(`SELECT status, COALESCE(completed_at,'') FROM loading_sessions WHERE id='session-own'`).Scan(&status, &completedAt); err != nil || status != "active" || completedAt != "" {
		t.Fatalf("coach changed loading session status: %q completed_at=%q err=%v", status, completedAt, err)
	}
	var reservationSession string
	if err := application.queryRow(`SELECT session_id FROM loading_reservations WHERE taghe_code='7101'`).Scan(&reservationSession); err != nil || reservationSession != "session-own" {
		t.Fatalf("coach changed loading reservation: %q err=%v", reservationSession, err)
	}
}

func TestSupervisorOutInvoiceEditValidatesLoadingTokenAgainstEditedForm(t *testing.T) {
	application, draft := newCoachOutInvoiceEditFixture(t)
	future := time.Now().UTC().Add(time.Hour)
	insertCoachOutInvoiceLoadingSession(t, application, "session-old", "token-old", draft.InvoiceNo, draft.Customer, draft.Kala, "active", future)
	beforeState := outInvoiceCoachStateSnapshot(t, application)

	// The token belongs to the old invoice number, so a rename of the edited
	// invoice no longer matches (outInvoice compares invoice_no exactly).
	renamed := draft
	renamed.InvoiceNo = "OUT-JOJO-RENAMED"
	renamed.LoadingSessionToken = "token-old"
	evaluation := evaluateCoachOutInvoice(t, application, renamed)
	if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "out_invoice.update" {
		t.Fatalf("renamed edit with old token status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
	}
	finding := requireOutInvoiceFinding(t, evaluation, "I-004")
	if finding.Decision != "GUIDE" || finding.ReasonCode != "LOADING_SESSION_MISMATCH" {
		t.Fatalf("renamed edit loading mismatch guidance=%+v", finding)
	}
	if states := outInvoiceStepStates(evaluation); states != "done,done,current,remaining,remaining" {
		t.Fatalf("renamed edit loading mismatch steps=%s", states)
	}
	requireOutInvoiceStateUnchanged(t, application, beforeState)

	// The same token is valid for an edit that keeps the invoice number.
	unchanged := draft
	unchanged.LoadingSessionToken = "token-old"
	evaluation = evaluateCoachOutInvoice(t, application, unchanged)
	if evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "out_invoice.update" {
		t.Fatalf("edit with matching token status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
	}
	requireOutInvoiceStateUnchanged(t, application, beforeState)
}

func TestSupervisorOutInvoiceEditReportsUnknownWhenFactsUnavailable(t *testing.T) {
	t.Run("transaction", func(t *testing.T) {
		application, draft := newCoachOutInvoiceEditFixture(t)
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachOutInvoice(t, application, draft)
		if evaluation.GlobalStatus != "UNKNOWN" || evaluation.Operation != "out_invoice.update" {
			t.Fatalf("edit closed database status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding := requireOutInvoiceFinding(t, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("edit closed database guidance=%+v", finding)
		}
		if states := outInvoiceStepStates(evaluation); states != "done,current,remaining,remaining,remaining" {
			t.Fatalf("edit closed database steps=%s", states)
		}
	})
	t.Run("f_khor", func(t *testing.T) {
		application, draft := newCoachOutInvoiceEditFixture(t)
		if _, err := application.exec(`DROP TABLE f_khor`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachOutInvoice(t, application, draft)
		if evaluation.GlobalStatus != "UNKNOWN" || evaluation.Operation != "out_invoice.update" {
			t.Fatalf("edit missing f_khor table status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if f := requireOutInvoiceFinding(t, evaluation, "G-002"); f.Decision != "UNKNOWN" || f.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("edit missing f_khor table guidance=%+v", f)
		}
		if states := outInvoiceStepStates(evaluation); states != "done,current,remaining,remaining,remaining" {
			t.Fatalf("edit missing f_khor table steps=%s", states)
		}
	})
	t.Run("salon", func(t *testing.T) {
		application, draft := newCoachOutInvoiceEditFixture(t)
		if _, err := application.exec(`DROP TABLE salon`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachOutInvoice(t, application, draft)
		if evaluation.GlobalStatus != "UNKNOWN" || evaluation.Operation != "out_invoice.update" {
			t.Fatalf("edit missing salon table status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if f := requireOutInvoiceFinding(t, evaluation, "G-002"); f.Decision != "UNKNOWN" {
			t.Fatalf("edit missing salon table guidance=%+v", f)
		}
		if states := outInvoiceStepStates(evaluation); states != "done,current,remaining,remaining,remaining" {
			t.Fatalf("edit missing salon table steps=%s", states)
		}
	})
	t.Run("loading_reservations", func(t *testing.T) {
		application, draft := newCoachOutInvoiceEditFixture(t)
		if _, err := application.exec(`DROP TABLE loading_reservations`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachOutInvoice(t, application, draft)
		if evaluation.GlobalStatus != "UNKNOWN" || evaluation.Operation != "out_invoice.update" {
			t.Fatalf("edit missing reservations table status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if f := requireOutInvoiceFinding(t, evaluation, "G-002"); f.Decision != "UNKNOWN" {
			t.Fatalf("edit missing reservations table guidance=%+v", f)
		}
		if states := outInvoiceStepStates(evaluation); states != "done,done,current,remaining,remaining" {
			t.Fatalf("edit missing reservations table steps=%s", states)
		}
	})
	t.Run("loading_sessions", func(t *testing.T) {
		application, draft := newCoachOutInvoiceEditFixture(t)
		if _, err := application.exec(`DROP TABLE loading_sessions`); err != nil {
			t.Fatal(err)
		}
		withToken := draft
		withToken.LoadingSessionToken = "some-token"
		evaluation := evaluateCoachOutInvoice(t, application, withToken)
		if evaluation.GlobalStatus != "UNKNOWN" || evaluation.Operation != "out_invoice.update" {
			t.Fatalf("edit missing loading sessions table status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if f := requireOutInvoiceFinding(t, evaluation, "G-002"); f.Decision != "UNKNOWN" {
			t.Fatalf("edit missing loading sessions table guidance=%+v", f)
		}
		if states := outInvoiceStepStates(evaluation); states != "done,done,current,remaining,remaining" {
			t.Fatalf("edit missing loading sessions table steps=%s", states)
		}
	})
}

// The evaluator is only a guide; this confirms that the edit it allows is
// also accepted and applied by the writable outInvoice handler. The handler
// runs after the read-only checks above, and it is the sole writer.
func TestSupervisorOutInvoiceEditAllowMatchesOutInvoiceHandler(t *testing.T) {
	application, draft := newCoachOutInvoiceEditFixture(t)
	editing := draft
	editing.Customer = "مشتری ویرایش‌شده"
	editing.SanadNo = "000202"
	editing.Items = []supervisorOutInvoiceItem{{ID: "7101"}}
	evaluation := evaluateCoachOutInvoice(t, application, editing)
	if evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "out_invoice.update" {
		t.Fatalf("coach did not allow the edit: status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
	}
	body, err := json.Marshal(map[string]any{
		"invoice_no": editing.InvoiceNo, "sanad_no": editing.SanadNo, "customer": editing.Customer,
		"kala": editing.Kala, "items": []string{"7101"}, "old_invoice_no": editing.OldInvoiceNo,
		"loading_session_token": editing.LoadingSessionToken,
	})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/out-invoice", bytes.NewReader(body))
	response := httptest.NewRecorder()
	application.outInvoice(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("outInvoice rejected the coach-allowed edit: %d %s", response.Code, response.Body.String())
	}
	var count int
	var customer, sanad string
	if err := application.queryRow(`SELECT COUNT(*), COALESCE(MIN(mosh_f_khor),''), COALESCE(MIN(shomare_sanad),'') FROM f_khor WHERE shom_f_khor=?`, editing.InvoiceNo).
		Scan(&count, &customer, &sanad); err != nil {
		t.Fatal(err)
	}
	if count != 1 || customer != editing.Customer || sanad != editing.SanadNo {
		t.Fatalf("handler edit rows=%d customer=%q sanad=%q", count, customer, sanad)
	}
	if err := application.queryRow(`SELECT COUNT(*) FROM f_khor WHERE taghe_cod_f_khor='7102'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("handler did not replace the removed line 7102: count=%d err=%v", count, err)
	}
}

// The out-invoice list page deletes an invoice with
// DELETE /api/out-invoice/<invoice_no>. outInvoiceByPath() then runs
// DELETE FROM f_khor WHERE shom_f_khor=? and has no field, taghe,
// loading-session, reservation or stock guard. These tests pin the read-only
// pre-delete preflight: only invoice_no is a target, its f_khor rows must
// exist, and the evaluator never writes.
func TestSupervisorOutInvoiceDeleteAllowsValidInvoiceAndStaysReadOnly(t *testing.T) {
	t.Run("valid invoice", func(t *testing.T) {
		application, draft := newCoachOutInvoiceEditFixture(t)
		beforeCounts := outInvoiceCoachRowCounts(t, application)
		beforeState := outInvoiceCoachStateSnapshot(t, application)
		graph := coachOutInvoiceGraph(t)

		deleting := supervisorOutInvoiceDraft{Delete: true, InvoiceNo: draft.InvoiceNo}
		evaluation := evaluateCoachOutInvoice(t, application, deleting)
		if !evaluation.Success || evaluation.GlobalStatus != "ALLOW" || len(evaluation.Findings) != 0 {
			t.Fatalf("valid delete should be ALLOW without findings: %+v", evaluation)
		}
		if evaluation.Operation != "out_invoice.delete" || evaluation.Surface != "out-invoice" ||
			evaluation.EvaluatorID != "evaluator:coach-outbound" || evaluation.WorkflowID != "W-I01" ||
			evaluation.GraphVersion != graph.GraphVersion || evaluation.RuleSetVersion != "jojo-coach-0.1.0" ||
			evaluation.Mode != "coach-readonly" {
			t.Fatalf("delete metadata is not graph-grounded: %+v", evaluation)
		}
		if states := outInvoiceStepStates(evaluation); states != "done,done,done,done,current" {
			t.Fatalf("delete step states=%s: %+v", states, evaluation.Steps)
		}
		for _, want := range []string{
			"delete=true", "exists=true", "handler=outInvoiceByPath", "invoice_no=" + draft.InvoiceNo,
			"rows=2", "taghes=2",
		} {
			if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, want) {
				t.Fatalf("delete target evidence=%q does not contain %q", evidence, want)
			}
		}
		for _, want := range []string{"delete=true", "field_guard=not_applicable_for_delete"} {
			if evidence := evaluation.Steps[1].Evidence; !strings.Contains(evidence, want) {
				t.Fatalf("delete taghe evidence=%q does not contain %q", evidence, want)
			}
		}
		for _, want := range []string{"delete=true", "handler_dependency_guard=none"} {
			if evidence := evaluation.Steps[2].Evidence; !strings.Contains(evidence, want) {
				t.Fatalf("delete dependency evidence=%q does not contain %q", evidence, want)
			}
		}
		for _, want := range []string{
			"delete=true", "loading_session_guard=none", "loading_reservation_cleanup=none", "stock_guard=none",
		} {
			if evidence := evaluation.Steps[3].Evidence; !strings.Contains(evidence, want) {
				t.Fatalf("delete loading evidence=%q does not contain %q", evidence, want)
			}
		}
		for _, want := range []string{
			"delete=true", "final_delete=user_confirmed", "handler_final_check=outInvoiceByPath",
			"awaits_handler=true", "coach_deleted=false",
		} {
			if evidence := evaluation.Steps[4].Evidence; !strings.Contains(evidence, want) {
				t.Fatalf("delete ready evidence=%q does not contain %q", evidence, want)
			}
		}
		for _, want := range []string{"حذف", draft.InvoiceNo, "outInvoiceByPath", "f_khor", "تأیید", "جوجو فقط می‌خواند"} {
			if !strings.Contains(evaluation.Summary, want) {
				t.Fatalf("delete summary=%q is missing %q", evaluation.Summary, want)
			}
		}
		if strings.Contains(evaluation.Summary, "WARN") || strings.Contains(evaluation.Summary, "هشدار") {
			t.Fatalf("allowed delete summary must not read like a warning: %q", evaluation.Summary)
		}
		if _, err := json.Marshal(evaluation); err != nil {
			t.Fatalf("delete evaluation is not JSON-safe: %v", err)
		}
		requireOutInvoiceRowsUnchanged(t, application, beforeCounts)
		requireOutInvoiceStateUnchanged(t, application, beforeState)
	})

	t.Run("delete ignores create and update field requirements", func(t *testing.T) {
		application, draft := newCoachOutInvoiceEditFixture(t)
		beforeState := outInvoiceCoachStateSnapshot(t, application)
		editing := supervisorOutInvoiceDraft{
			Delete: true, InvoiceNo: draft.InvoiceNo, EditingID: 1, OldInvoiceNo: draft.InvoiceNo,
		}
		evaluation := evaluateCoachOutInvoice(t, application, editing)
		if evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "out_invoice.delete" || len(evaluation.Findings) != 0 {
			t.Fatalf("delete draft with an edit marker status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		requireOutInvoiceStateUnchanged(t, application, beforeState)
	})

	t.Run("delete flag unmarshals from draft JSON", func(t *testing.T) {
		application, draft := newCoachOutInvoiceEditFixture(t)
		raw, err := json.Marshal(map[string]any{"delete": true, "invoice_no": draft.InvoiceNo})
		if err != nil {
			t.Fatal(err)
		}
		var parsed supervisorOutInvoiceDraft
		if err := json.Unmarshal(raw, &parsed); err != nil {
			t.Fatalf("delete draft unmarshal: %v", err)
		}
		if !parsed.Delete {
			t.Fatal("delete flag was not parsed")
		}
		evaluation := evaluateCoachOutInvoice(t, application, parsed)
		if evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "out_invoice.delete" {
			t.Fatalf("parsed delete draft status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
	})

	t.Run("loading session and reservation are not delete guards", func(t *testing.T) {
		application, draft := newCoachOutInvoiceEditFixture(t)
		future := time.Now().UTC().Add(time.Hour)
		insertCoachOutInvoiceLoadingSession(t, application, "session-open", "token-open", draft.InvoiceNo, draft.Customer, draft.Kala, "active", future)
		reserveCoachOutInvoiceTaghe(t, application, "7101", "session-open")
		beforeCounts := outInvoiceCoachRowCounts(t, application)
		beforeState := outInvoiceCoachStateSnapshot(t, application)

		evaluation := evaluateCoachOutInvoice(t, application, supervisorOutInvoiceDraft{Delete: true, InvoiceNo: draft.InvoiceNo})
		if evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "out_invoice.delete" || len(evaluation.Findings) != 0 {
			t.Fatalf("delete with an open loading session status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if hasCoachRule(evaluation, "I-003") || hasCoachRule(evaluation, "I-004") {
			t.Fatalf("loading guards must not apply to the handler's delete branch: %+v", evaluation.Findings)
		}
		requireOutInvoiceRowsUnchanged(t, application, beforeCounts)
		requireOutInvoiceStateUnchanged(t, application, beforeState)
	})

	t.Run("counts only the target invoice rows", func(t *testing.T) {
		application, draft := newCoachOutInvoiceEditFixture(t)
		insertCoachOutInvoiceTaghe(t, application, 7103, draft.Kala)
		insertCoachOutInvoiceRow(t, application, "OUT-OTHER", "7103", "مشتری دیگر", "000333", draft.Kala)
		beforeState := outInvoiceCoachStateSnapshot(t, application)
		evaluation := evaluateCoachOutInvoice(t, application, supervisorOutInvoiceDraft{Delete: true, InvoiceNo: draft.InvoiceNo})
		if evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "out_invoice.delete" {
			t.Fatalf("delete beside another invoice status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if evidence := evaluation.Steps[0].Evidence; !strings.Contains(evidence, "rows=2") || !strings.Contains(evidence, "taghes=2") {
			t.Fatalf("delete evidence must count only the target invoice: %q", evidence)
		}
		requireOutInvoiceStateUnchanged(t, application, beforeState)
	})
}

func TestSupervisorOutInvoiceDeleteGuidesMissingInvoice(t *testing.T) {
	t.Run("invoice rows missing", func(t *testing.T) {
		application, _ := newCoachOutInvoiceFixture(t)
		beforeCounts := outInvoiceCoachRowCounts(t, application)
		beforeState := outInvoiceCoachStateSnapshot(t, application)

		evaluation := evaluateCoachOutInvoice(t, application, supervisorOutInvoiceDraft{Delete: true, InvoiceNo: "OUT-GHOST"})
		if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "out_invoice.delete" {
			t.Fatalf("missing invoice rows status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if len(evaluation.Findings) != 1 || hasCoachRule(evaluation, "G-002") {
			t.Fatalf("missing invoice rows should be one E-002 GUIDE: %+v", evaluation.Findings)
		}
		finding := requireOutInvoiceFinding(t, evaluation, "E-002")
		if finding.Decision != "GUIDE" || finding.ReasonCode != "NOT_FOUND" ||
			!strings.Contains(finding.Message, "OUT-GHOST") || finding.NextAction == nil ||
			finding.NextAction.Tab != "out-invoice" || finding.NextAction.Field != "invoice_no" {
			t.Fatalf("missing invoice rows guidance=%+v", finding)
		}
		if states := outInvoiceStepStates(evaluation); states != "current,remaining,remaining,remaining,remaining" {
			t.Fatalf("missing invoice rows steps=%s", states)
		}
		requireOutInvoiceRowsUnchanged(t, application, beforeCounts)
		requireOutInvoiceStateUnchanged(t, application, beforeState)
	})

	t.Run("missing invoice number", func(t *testing.T) {
		application, _ := newCoachOutInvoiceFixture(t)
		beforeState := outInvoiceCoachStateSnapshot(t, application)

		for _, deleting := range []supervisorOutInvoiceDraft{
			{Delete: true},
			{Delete: true, InvoiceNo: "   "},
		} {
			evaluation := evaluateCoachOutInvoice(t, application, deleting)
			if !evaluation.Success || evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "out_invoice.delete" {
				t.Fatalf("missing invoice number status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
			}
			finding := requireOutInvoiceFinding(t, evaluation, "E-002")
			if finding.Decision != "GUIDE" || finding.ReasonCode != "NOT_FOUND" || finding.NextAction == nil ||
				finding.NextAction.Tab != "out-invoice" || finding.NextAction.Field != "invoice_no" {
				t.Fatalf("missing invoice number guidance=%+v", finding)
			}
			if states := outInvoiceStepStates(evaluation); states != "current,remaining,remaining,remaining,remaining" {
				t.Fatalf("missing invoice number steps=%s", states)
			}
		}
		requireOutInvoiceStateUnchanged(t, application, beforeState)
	})

	t.Run("editing marker and old invoice number are not delete targets", func(t *testing.T) {
		application, draft := newCoachOutInvoiceEditFixture(t)
		beforeState := outInvoiceCoachStateSnapshot(t, application)

		// The handler deletes by the invoice number in the URL, never by the
		// form's edit marker or old_invoice_no.
		evaluation := evaluateCoachOutInvoice(t, application, supervisorOutInvoiceDraft{
			Delete: true, EditingID: 1, OldInvoiceNo: draft.InvoiceNo,
		})
		if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "out_invoice.delete" {
			t.Fatalf("edit markers as delete target status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if finding := requireOutInvoiceFinding(t, evaluation, "E-002"); finding.ReasonCode != "NOT_FOUND" {
			t.Fatalf("edit markers as delete target guidance=%+v", finding)
		}
		requireOutInvoiceStateUnchanged(t, application, beforeState)
	})

	t.Run("invoice number must match exactly", func(t *testing.T) {
		application, draft := newCoachOutInvoiceEditFixture(t)
		beforeState := outInvoiceCoachStateSnapshot(t, application)
		evaluation := evaluateCoachOutInvoice(t, application, supervisorOutInvoiceDraft{
			Delete: true, InvoiceNo: strings.ToLower(draft.InvoiceNo),
		})
		if evaluation.GlobalStatus != "GUIDE" || evaluation.Operation != "out_invoice.delete" {
			t.Fatalf("case-different delete invoice status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if finding := requireOutInvoiceFinding(t, evaluation, "E-002"); finding.ReasonCode != "NOT_FOUND" {
			t.Fatalf("case-different delete invoice must not resolve: %+v", finding)
		}
		requireOutInvoiceStateUnchanged(t, application, beforeState)
	})
}

func TestSupervisorOutInvoiceDeleteReportsUnknownWhenFactsUnavailable(t *testing.T) {
	t.Run("transaction", func(t *testing.T) {
		application, draft := newCoachOutInvoiceEditFixture(t)
		if err := application.db.Close(); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachOutInvoice(t, application, supervisorOutInvoiceDraft{Delete: true, InvoiceNo: draft.InvoiceNo})
		if !evaluation.Success || evaluation.GlobalStatus != "UNKNOWN" || evaluation.Operation != "out_invoice.delete" {
			t.Fatalf("closed database status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		finding := requireOutInvoiceFinding(t, evaluation, "G-002")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("closed database guidance=%+v", finding)
		}
		if hasCoachRule(evaluation, "E-002") {
			t.Fatalf("closed database must not also claim the invoice is missing: %+v", evaluation.Findings)
		}
		if states := outInvoiceStepStates(evaluation); states != "current,remaining,remaining,remaining,remaining" {
			t.Fatalf("closed database steps=%s", states)
		}
	})
	t.Run("f_khor", func(t *testing.T) {
		application, draft := newCoachOutInvoiceEditFixture(t)
		if _, err := application.exec(`DROP TABLE f_khor`); err != nil {
			t.Fatal(err)
		}
		evaluation := evaluateCoachOutInvoice(t, application, supervisorOutInvoiceDraft{Delete: true, InvoiceNo: draft.InvoiceNo})
		if evaluation.GlobalStatus != "UNKNOWN" || evaluation.Operation != "out_invoice.delete" {
			t.Fatalf("missing f_khor table status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if finding := requireOutInvoiceFinding(t, evaluation, "G-002"); finding.Decision != "UNKNOWN" || finding.ReasonCode != "FACTS_UNAVAILABLE" {
			t.Fatalf("missing f_khor table guidance=%+v", finding)
		}
		if states := outInvoiceStepStates(evaluation); states != "current,remaining,remaining,remaining,remaining" {
			t.Fatalf("missing f_khor table steps=%s", states)
		}
	})
	t.Run("tables the delete handler does not read are not required", func(t *testing.T) {
		application, draft := newCoachOutInvoiceEditFixture(t)
		for _, table := range []string{"salon", "loading_sessions", "loading_reservations"} {
			if _, err := application.exec(`DROP TABLE ` + table); err != nil {
				t.Fatal(err)
			}
		}
		evaluation := evaluateCoachOutInvoice(t, application, supervisorOutInvoiceDraft{Delete: true, InvoiceNo: draft.InvoiceNo})
		if evaluation.GlobalStatus != "ALLOW" || evaluation.Operation != "out_invoice.delete" || len(evaluation.Findings) != 0 {
			t.Fatalf("delete must only depend on f_khor rows: status=%s operation=%s findings=%+v", evaluation.GlobalStatus, evaluation.Operation, evaluation.Findings)
		}
		if states := outInvoiceStepStates(evaluation); states != "done,done,done,done,current" {
			t.Fatalf("delete without unrelated tables steps=%s", states)
		}
	})
}
