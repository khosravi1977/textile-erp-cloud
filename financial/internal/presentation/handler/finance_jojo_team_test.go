package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFinanceJojoLocalAnswerUsesDeterministicFacts(t *testing.T) {
	brief := financeTeamFacts{
		Revision: 7,
		Summary: map[string]any{
			"total_revenue": 1250000.0, "sales_revenue": 1000000.0, "yarn_sales": 250000.0,
			"total_cogs": 700000.0, "gross_margin": 550000.0, "total_expenses": 150000.0,
			"operating_profit": 400000.0, "cash_balance": 325000.0,
			"open_receivables": 175000.0, "open_payables": 90000.0, "total_sales": 1100000.0,
			"total_purchases": 420000.0,
		},
		Supervisor: financeTeamSupervisorFacts{
			Available: true, Complete: true, Revision: 7, FindingsTotal: 2,
			FindingCounts: map[string]int{"critical": 1, "warning": 1},
		},
	}
	answer := localFinanceTeamAnswer("سود عملیاتی ثبت‌شده چقدر است؟", brief)
	for _, expected := range []string{"400000", "1250000", "حسابرسی رسمی", "400000"} {
		if !strings.Contains(answer.AnswerFA, expected) {
			t.Fatalf("answer is missing %q: %s", expected, answer.AnswerFA)
		}
	}
	if answer.Confidence != "low" {
		t.Fatalf("critical finding must lower confidence: %q", answer.Confidence)
	}
	if len(answer.KeyFindingsFA) != 4 || len(answer.WarningsFA) == 0 || len(answer.SuggestedQuestionsFA) == 0 {
		t.Fatalf("incomplete local answer: %+v", answer)
	}
}

func TestFinanceJojoLocalAnswerIsExplicitAboutUnavailableSupervisor(t *testing.T) {
	brief := financeTeamFacts{Summary: map[string]any{"cash_balance": 1234.0}}
	answer := localFinanceTeamAnswer("ایرادها و هشدارها چیست؟", brief)
	if !strings.Contains(answer.AnswerFA, "گزارش ناظر مالی در دسترس نیست") {
		t.Fatalf("unavailable supervisor was not disclosed: %s", answer.AnswerFA)
	}
	if !strings.Contains(answer.AnswerFA, "نامعلوم") {
		t.Fatalf("unknown status is missing: %s", answer.AnswerFA)
	}
	if answer.Confidence != "low" {
		t.Fatalf("unavailable supervisor must lower confidence: %q", answer.Confidence)
	}
}

func TestFinanceJojoLocalAnswerReportsCashAsLedgerEstimate(t *testing.T) {
	brief := financeTeamFacts{Summary: map[string]any{"cash_balance": 9876.0}, Supervisor: financeTeamSupervisorFacts{Available: true, Complete: true, FindingCounts: map[string]int{}}}
	answer := localFinanceTeamAnswer("موجودی نقد و بانک چقدر است؟", brief)
	if !strings.Contains(answer.AnswerFA, "9876") || !strings.Contains(answer.AnswerFA, "صورت‌حساب بانک") {
		t.Fatalf("cash must be a ledger estimate, not bank confirmation: %s", answer.AnswerFA)
	}
}

func TestFinanceJojoAskRejectsNonPostAndInvalidBodyBeforeReadingLedger(t *testing.T) {
	h := &APIHandler{}
	get := httptest.NewRequest(http.MethodGet, "/api/jojo-finance/ask", nil)
	recorder := httptest.NewRecorder()
	h.FinanceJojoAsk(recorder, get)
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET status=%d", recorder.Code)
	}
	bad := httptest.NewRequest(http.MethodPost, "/api/jojo-finance/ask", strings.NewReader(`{"question":""}`))
	recorder = httptest.NewRecorder()
	h.FinanceJojoAsk(recorder, bad)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("empty question status=%d", recorder.Code)
	}
}
