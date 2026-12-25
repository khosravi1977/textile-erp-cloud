package main

import (
	"context"
	"encoding/json"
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

func TestSupervisorOutInvoiceTreatsEditingAsUnknown(t *testing.T) {
	application, draft := newCoachOutInvoiceFixture(t)
	before := outInvoiceCoachRowCounts(t, application)

	for name, mutate := range map[string]func(*supervisorOutInvoiceDraft){
		"editing_id":   func(d *supervisorOutInvoiceDraft) { d.EditingID = 8 },
		"old invoice":  func(d *supervisorOutInvoiceDraft) { d.OldInvoiceNo = d.InvoiceNo },
		"other old no": func(d *supervisorOutInvoiceDraft) { d.OldInvoiceNo = "OUT-OLDER" },
	} {
		editing := draft
		mutate(&editing)
		evaluation := evaluateCoachOutInvoice(t, application, editing)
		if evaluation.GlobalStatus != "UNKNOWN" || !evaluation.Success {
			t.Fatalf("%s: status=%s findings=%+v", name, evaluation.GlobalStatus, evaluation.Findings)
		}
		finding := requireOutInvoiceFinding(t, evaluation, "PILOT-EDIT-001")
		if finding.Decision != "UNKNOWN" || finding.ReasonCode != "EDIT_NOT_SUPPORTED" {
			t.Fatalf("%s: edit guidance=%+v", name, finding)
		}
		if states := outInvoiceStepStates(evaluation); states != "current,remaining,remaining,remaining,remaining" {
			t.Fatalf("%s: edit steps=%s", name, states)
		}
	}
	requireOutInvoiceRowsUnchanged(t, application, before)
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
