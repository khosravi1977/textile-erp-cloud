package handler

import (
	"strings"
	"testing"
)

func lookupTestBrief() financeTeamFacts {
	return financeTeamFacts{
		Supervisor: financeTeamSupervisorFacts{
			Available: true, Complete: true, FindingCounts: map[string]int{},
		},
	}
}

func TestFinanceJojoPartyStatementMatchesReviewedCustomerStatementRules(t *testing.T) {
	state := map[string]any{
		"invoices": []any{map[string]any{
			"customer": "A", "number": "1", "date": "2026-01-01", "total": 20177064900.0,
			"payments": []any{map[string]any{"type": "credit", "amount": 20177064900.0}},
		}},
		"receivableDocs": []any{map[string]any{
			"customer": "A", "checkNo": "1", "amount": 30620000000.0, "status": "open", "receivedAt": "2026-02-01",
		}},
	}
	statement := financeJojoCustomerStatement(state, "A")
	if statement.Debit != 20177064900 || statement.Credit != 30620000000 || statement.Balance != -10442935100 {
		t.Fatalf("unexpected statement totals: %+v", statement)
	}
}

func TestFinanceJojoPartyStatementHandlesBouncedAndAssignedCheques(t *testing.T) {
	state := map[string]any{
		"receivableDocs": []any{
			map[string]any{"customer": "A", "checkNo": "1", "amount": 200.0, "status": "bounced", "receivedAt": "2026-01-01", "bouncedAt": "2026-01-03"},
			map[string]any{"customer": "A", "checkNo": "2", "amount": 120.0, "status": "assigned", "assignedTo": "B", "receivedAt": "2026-01-02"},
		},
	}
	if got := financeJojoCustomerStatement(state, "A").Balance; got != -120 {
		t.Fatalf("A balance=%v, want -120", got)
	}
	if got := financeJojoCustomerStatement(state, "B").Balance; got != 120 {
		t.Fatalf("B balance=%v, want 120", got)
	}
}

func TestFinanceJojoPartyStatementCountsOnlyConfirmedManualMovements(t *testing.T) {
	state := map[string]any{
		"openingBalances": []any{map[string]any{"customer": "A", "type": "receivable", "amount": 1000.0}},
		"incomingInvoices": []any{map[string]any{"customer": "A", "id": "i", "amount": 400.0,
			"payments": []any{map[string]any{"type": "cash", "amount": 150.0}}}},
		"movements": []any{
			map[string]any{"payer": "A", "direction": "in", "transactionType": "customer_receipt", "amount": 100.0, "counterpartyConfirmed": false},
			map[string]any{"payer": "A", "direction": "in", "transactionType": "customer_receipt", "amount": 50.0, "counterpartyConfirmed": true},
			map[string]any{"payer": "A", "direction": "out", "transactionType": "supplier_payment", "amount": 30.0, "counterpartyConfirmed": true},
		},
	}
	statement := financeJojoCustomerStatement(state, "A")
	// 1000 opening + 400 purchase - 150 payment - 50 confirmed receipt + 30 confirmed payment = 730
	if statement.Balance != 730 {
		t.Fatalf("balance=%v, want 730", statement.Balance)
	}
}

func TestFinanceJojoNamedBalanceQuestionAnswersSpecificParty(t *testing.T) {
	state := map[string]any{
		"invoices": []any{map[string]any{
			"customer": "مهرداد قربانیان", "number": "1", "date": "2026-01-01", "total": 1000.0,
			"payments": []any{
				map[string]any{"type": "check", "checkNo": "42", "amount": 300.0},
				map[string]any{"type": "cash", "amount": 100.0},
			},
		}},
		"receivableDocs": []any{
			map[string]any{"customer": "مهرداد قربانیان", "sourceInvoice": "1", "checkNo": "42", "amount": 300.0, "status": "open"},
			map[string]any{"customer": "مهرداد قربانیان", "checkNo": "99", "amount": 250.0, "status": "open"},
		},
		"movements": []any{
			map[string]any{"payer": "مهرداد قربانیان", "direction": "in", "transactionType": "customer_receipt", "amount": 50.0},
		},
	}
	answer, lookup, matched := localFinanceTeamNamedAnswer("مانده ریالی مهرداد قربانیان را بده", state, lookupTestBrief())
	if !matched || lookup != nil {
		t.Fatalf("expected a balance answer without lookup, matched=%v lookup=%+v", matched, lookup)
	}
	for _, want := range []string{"مهرداد قربانیان", "350", "بدهکار"} {
		if !strings.Contains(answer.AnswerFA, want) {
			t.Fatalf("answer missing %q: %s", want, answer.AnswerFA)
		}
	}
}

func TestFinanceJojoNamedBalanceRefusesUnknownOrAmbiguousParty(t *testing.T) {
	state := map[string]any{"invoices": []any{
		map[string]any{"customer": "شرکت الف", "number": "1", "total": 100.0},
		map[string]any{"customer": "شرکت الف و شرکا", "number": "2", "total": 200.0},
	}}
	answer, lookup, matched := localFinanceTeamNamedAnswer("مانده ریالی مشتری ناشناس را بده", state, lookupTestBrief())
	if !matched || lookup != nil || !strings.Contains(answer.AnswerFA, "پیدا نکردم") {
		t.Fatalf("unknown party must not be guessed: matched=%v answer=%s", matched, answer.AnswerFA)
	}
	answer, lookup, matched = localFinanceTeamNamedAnswer("مانده شرکت الف را بده", state, lookupTestBrief())
	if !matched || lookup != nil || !strings.Contains(answer.AnswerFA, "شرکت الف") || strings.Contains(answer.AnswerFA, "شرکت الف و شرکا") {
		t.Fatalf("longest party name should win: matched=%v answer=%s", matched, answer.AnswerFA)
	}
}

func TestFinanceJojoOpenReceivableChequeListUsesOnlyOpenCheques(t *testing.T) {
	state := map[string]any{"receivableDocs": []any{
		map[string]any{"id": "r1", "checkNo": "100", "customer": "الف", "amount": 1200.0, "status": "open", "dueDate": "2026-03-05", "dueJalali": "1404/12/14", "bank": "ملت", "sourceInvoice": "S1"},
		map[string]any{"id": "r2", "checkNo": "101", "customer": "ب", "amount": 500.0, "status": "open", "dueDate": "2026-03-01"},
		map[string]any{"id": "r3", "checkNo": "102", "customer": "ج", "amount": 700.0, "status": "cleared"},
		map[string]any{"id": "r4", "checkNo": "103", "customer": "د", "amount": 800.0, "status": "assigned"},
		map[string]any{"id": "r5", "checkNo": "104", "customer": "ه", "amount": 900.0, "status": "bounced"},
	}}
	answer, lookup, matched := localFinanceTeamNamedAnswer("چک‌های وصول‌نشده را لیست کن", state, lookupTestBrief())
	if !matched || lookup == nil || lookup.Kind != "open_receivable_cheques" {
		t.Fatalf("expected open cheque lookup: %+v", lookup)
	}
	if lookup.TotalCount != 2 || lookup.TotalAmount != 1700 || len(lookup.Items) != 2 {
		t.Fatalf("open cheque totals/counts wrong: %+v", lookup)
	}
	if lookup.Items[0].Reference != "101" || lookup.Items[1].Reference != "100" {
		t.Fatalf("cheques must be sorted by due date: %+v", lookup.Items)
	}
	if !strings.Contains(answer.AnswerFA, "2 چک") || !strings.Contains(answer.AnswerFA, "1700") {
		t.Fatalf("answer summary missing: %s", answer.AnswerFA)
	}
}

func TestFinanceJojoOpenReceivableChequesTruncateAtSafetyLimit(t *testing.T) {
	rows := make([]any, 0, financeJojoLookupItemLimit+1)
	for i := 0; i < financeJojoLookupItemLimit+1; i++ {
		rows = append(rows, map[string]any{"id": "r", "checkNo": "x", "customer": "A", "amount": 1.0, "status": "open", "dueDate": "2026-03-01"})
	}
	state := map[string]any{"receivableDocs": rows}
	_, lookup := financeJojoOpenReceivableChequeAnswer(state, lookupTestBrief())
	if lookup.TotalCount != financeJojoLookupItemLimit+1 || len(lookup.Items) != financeJojoLookupItemLimit || !lookup.Truncated {
		t.Fatalf("limit handling wrong: count=%d items=%d truncated=%v", lookup.TotalCount, len(lookup.Items), lookup.Truncated)
	}
}
