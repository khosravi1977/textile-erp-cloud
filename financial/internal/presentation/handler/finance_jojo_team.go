package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/erpsystem/textile-erp/internal/application/intelligence"
	"github.com/erpsystem/textile-erp/internal/infrastructure/persistence/postgres"
	"github.com/erpsystem/textile-erp/internal/platform/requestctx"
)

const financeJojoTeamVersion = "finance-team-guide-0.1.2"

type financeJojoAskRequest struct {
	Question string `json:"question"`
	Page     string `json:"page,omitempty"`
}

type financeTeamMember struct {
	ID      string `json:"id"`
	RoleFA  string `json:"role_fa"`
	ScopeFA string `json:"scope_fa"`
}

type financeTeamAlertCounts struct {
	Critical int `json:"critical"`
	Warning  int `json:"warning"`
	Total    int `json:"total"`
}

type financeTeamSupervisorFacts struct {
	Available     bool           `json:"available"`
	Complete      bool           `json:"complete"`
	Revision      int64          `json:"revision"`
	CheckedAt     string         `json:"checked_at,omitempty"`
	FindingsTotal int            `json:"findings_total"`
	FindingCounts map[string]int `json:"finding_counts"`
	CoverageCount int            `json:"coverage_count"`
}

type financeTeamFacts struct {
	Revision           int64                      `json:"revision"`
	WorkspaceUpdatedAt string                     `json:"workspace_updated_at,omitempty"`
	AsOf               string                     `json:"as_of"`
	Summary            map[string]any             `json:"summary"`
	AlertCounts        financeTeamAlertCounts     `json:"alert_counts"`
	Supervisor         financeTeamSupervisorFacts `json:"supervisor"`
}

type financeJojoAskResponse struct {
	Success              bool                `json:"success"`
	Mode                 string              `json:"mode"`
	Model                string              `json:"model"`
	AnswerFA             string              `json:"answer_fa"`
	ExplanationFA        string              `json:"explanation_fa,omitempty"`
	KeyFindingsFA        []string            `json:"key_findings_fa"`
	WarningsFA           []string            `json:"warnings_fa"`
	SuggestedQuestionsFA []string            `json:"suggested_questions_fa"`
	Confidence           string              `json:"confidence"`
	NeedsMoreDataFA      []string            `json:"needs_more_data_fa"`
	AsOf                 string              `json:"as_of"`
	Revision             int64               `json:"revision"`
	GraphVersion         string              `json:"graph_version"`
	TeamVersion          string              `json:"team_version"`
	Team                 []financeTeamMember `json:"team"`
	Findings             []supervisorFinding `json:"findings"`
	Evidence             financeTeamFacts    `json:"evidence"`
	TrustedFactsFA       []string            `json:"trusted_facts_fa"`
	Lookup               *financeJojoLookup  `json:"lookup,omitempty"`
	RunID                string              `json:"run_id,omitempty"`
	InputTokens          int64               `json:"input_tokens,omitempty"`
	OutputTokens         int64               `json:"output_tokens,omitempty"`
	TotalTokens          int64               `json:"total_tokens,omitempty"`
}

var financeTeamRoles = []financeTeamMember{
	{ID: "chief_accountant", RoleFA: "مدیر حسابداری", ScopeFA: "سخنگو و هماهنگ‌کننده پاسخ؛ دفتر و پایان دوره"},
	{ID: "cfo", RoleFA: "مدیر مالی", ScopeFA: "سود، نقدینگی، ریسک و اولویت مدیریتی"},
	{ID: "controller", RoleFA: "کنترلر مالی", ScopeFA: "تراز، تطبیق و سلامت کنترل‌های داخلی"},
	{ID: "auditor", RoleFA: "حسابرس داخلی", ScopeFA: "یافته‌ها، شواهد و موارد نیازمند بررسی"},
	{ID: "treasurer", RoleFA: "خزانه‌دار", ScopeFA: "نقد، بانک، چک و جریان‌های ورودی/خروجی"},
	{ID: "tax_specialist", RoleFA: "کارشناس مالیات", ScopeFA: "یادآوری مرز گزارش کنترلی و ارسال رسمی"},
}

// FinanceJojoAsk is a read-only computation. The POST carries a question to
// avoid putting financial questions in URLs; it never saves a finance document
// and the handler below only calls read helpers. The optional provider call
// records AI usage metadata in ai_analysis_usage, like the existing advisor.
func (h *APIHandler) FinanceJojoAsk(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var request financeJojoAskRequest
	if err := decodeJSONBody(r, &request); err != nil {
		RespondError(w, http.StatusBadRequest, "درخواست پرسش معتبر نیست.")
		return
	}
	question := strings.TrimSpace(request.Question)
	if question == "" {
		RespondError(w, http.StatusBadRequest, "سؤال را وارد کنید.")
		return
	}
	if len([]rune(question)) > 800 {
		RespondError(w, http.StatusBadRequest, "سؤال بیش از ۸۰۰ نویسه است.")
		return
	}

	doc, err := loadWorkspace(r, requestctx.CompanyID(r.Context()))
	if err != nil {
		RespondError(w, http.StatusServiceUnavailable, "دفتر مالی قابل خواندن نیست؛ اکنون پاسخ قطعی نمی‌دهم.")
		return
	}
	state := decodeWorkspaceMap(doc.State)
	now := time.Now().UTC()
	summary := buildWorkspaceSummaryAccurate(state, doc.Revision, doc.UpdatedAt)
	alerts := buildWorkspaceAlerts(state)
	alertCounts := financeTeamAlertCounts{Total: len(alerts)}
	for _, item := range alerts {
		switch strings.ToLower(strings.TrimSpace(stringValue(item["severity"]))) {
		case "critical":
			alertCounts.Critical++
		case "warning":
			alertCounts.Warning++
		}
	}

	report, reportErr := h.buildSupervisorReport(r)
	supervisor := financeTeamSupervisorFacts{Available: reportErr == nil}
	findings := []supervisorFinding{}
	warnings := []string{}
	needs := []string{}
	if reportErr == nil {
		supervisor.Complete = report.Complete
		supervisor.Revision = report.Revision
		supervisor.CheckedAt = report.CheckedAt.UTC().Format(time.RFC3339)
		supervisor.FindingsTotal = len(report.Findings)
		supervisor.CoverageCount = len(report.Coverage)
		supervisor.FindingCounts = map[string]int{}
		for _, finding := range report.Findings {
			severity := strings.ToLower(strings.TrimSpace(finding.Severity))
			supervisor.FindingCounts[severity]++
		}
		findings = report.Findings
	} else {
		warnings = append(warnings, "گزارش ناظر مالی در دسترس نیست؛ وضعیت قابل تأیید نیست.")
		needs = append(needs, "گزارش تازه و کامل ناظر مالی")
	}
	if reportErr == nil && !report.Complete {
		warnings = append(warnings, "گزارش ناظر مالی کامل نیست؛ نتیجه را «سلامت تأییدشده» تفسیر نکن.")
		needs = append(needs, "پوشش کامل گزارش ناظر مالی")
	}

	brief := financeTeamFacts{
		Revision: doc.Revision, WorkspaceUpdatedAt: doc.UpdatedAt.UTC().Format(time.RFC3339),
		AsOf: now.Format(time.RFC3339), Summary: summary, AlertCounts: alertCounts,
		Supervisor: supervisor,
	}
	localAnswer := localFinanceTeamAnswer(question, brief)
	var lookup *financeJojoLookup
	if namedAnswer, namedLookup, matched := localFinanceTeamNamedAnswer(question, state, brief); matched {
		localAnswer = namedAnswer
		lookup = namedLookup
	}
	trustedFindings := append([]string{}, localAnswer.KeyFindingsFA...)
	answer := localAnswer
	explanation := ""
	mode, model := "local", "viora-local-finance-team-v1"
	runID := ""
	var inputTokens, outputTokens, totalTokens int64

	if lookup == nil {
		facts, err := json.Marshal(brief)
		if err == nil {
			service := intelligence.NewFromEnv(postgres.DB)
			provider, providerErr := service.AnswerFinanceQuestion(
				r.Context(), requestctx.CompanyID(r.Context()), requestctx.UserID(r.Context()),
				financeTeamExplanationSeed(localAnswer), facts,
			)
			if providerErr == nil {
				mode, model = provider.Mode, provider.Model
				// Viora may rephrase only. Server-authored numbers, confidence,
				// warnings, suggestions and findings remain authoritative. Named
				// party/document lookups never reach the provider at all.
				answer, explanation = trustedFinanceTeamAnswer(localAnswer, &provider.Answer)
				runID = provider.RunID
				inputTokens, outputTokens, totalTokens = provider.InputTokens, provider.OutputTokens, provider.TotalTokens
			} else {
				switch {
				case errors.Is(providerErr, intelligence.ErrDisabled), errors.Is(providerErr, intelligence.ErrNotConfigured):
					// Viora is optional in this environment; the deterministic answer is the normal fallback.
				case errors.Is(providerErr, intelligence.ErrLimitReached):
					mode = "local-fallback"
					warnings = append(warnings, "سقف مصرف ماهانهٔ Viora AI پر شده است؛ پاسخ از موتور قطعی داخلی است.")
				default:
					mode = "local-fallback"
					warnings = append(warnings, "ارتباط با Viora AI برقرار نشد؛ پاسخ از موتور قطعی داخلی است.")
				}
			}
		}
	}
	// Always preserve server-authored uncertainty and data-quality warnings,
	// whether the text came from the deterministic fallback or the optional provider.
	answer.WarningsFA = append(uniqueStrings(answer.WarningsFA), warnings...)
	answer.NeedsMoreDataFA = append(uniqueStrings(answer.NeedsMoreDataFA), needs...)
	answer.WarningsFA = limitJojoStrings(answer.WarningsFA, 8, 300)
	answer.NeedsMoreDataFA = limitJojoStrings(answer.NeedsMoreDataFA, 6, 300)

	response := financeJojoAskResponse{
		Success: true, Mode: mode, Model: model,
		AnswerFA: answer.AnswerFA, ExplanationFA: explanation, KeyFindingsFA: answer.KeyFindingsFA,
		WarningsFA: answer.WarningsFA, SuggestedQuestionsFA: answer.SuggestedQuestionsFA,
		Confidence: answer.Confidence, NeedsMoreDataFA: answer.NeedsMoreDataFA,
		AsOf: brief.AsOf, Revision: doc.Revision, GraphVersion: "0.1.0",
		TeamVersion: financeJojoTeamVersion, Team: financeTeamRoles,
		Findings: findings, Evidence: brief, TrustedFactsFA: trustedFindings,
		Lookup: lookup,
		RunID:  runID, InputTokens: inputTokens, OutputTokens: outputTokens, TotalTokens: totalTokens,
	}
	w.Header().Set("Cache-Control", "no-store")
	RespondJSON(w, http.StatusOK, response)
}

func financeTeamExplanationSeed(local intelligence.FinanceTeamAnswer) string {
	return "پیش‌نویس پاسخ قطعی مدیر حسابداری را به فارسی روان بازنویسی کن؛ عدد، منبع، علت یا نتیجهٔ تازه نساز و متن را کوتاه‌تر و قابل‌خواندن کن:\n" + local.AnswerFA
}

// trustedFinanceTeamAnswer enforces separation between server truth and model
// prose. A provider may only supply explanation text; its confidence and
// structured claims must never replace the deterministic answer.
func trustedFinanceTeamAnswer(local intelligence.FinanceTeamAnswer, provider *intelligence.FinanceTeamAnswer) (intelligence.FinanceTeamAnswer, string) {
	if provider == nil {
		return local, ""
	}
	return local, strings.TrimSpace(provider.AnswerFA)
}

func localFinanceTeamAnswer(question string, brief financeTeamFacts) intelligence.FinanceTeamAnswer {
	q := strings.ToLower(strings.TrimSpace(question))
	summary := brief.Summary
	numberValue := func(key string) float64 { return number(summary[key]) }
	totalRevenue := numberValue("total_revenue")
	revenue := numberValue("sales_revenue")
	yarnSales := numberValue("yarn_sales")
	grossMargin := numberValue("gross_margin")
	operatingProfit := numberValue("operating_profit")
	expenses := numberValue("total_expenses")
	purchases := numberValue("total_purchases")
	cash := numberValue("cash_balance")
	receivables := numberValue("open_receivables")
	payables := numberValue("open_payables")
	totalSales := numberValue("total_sales")
	contains := func(words ...string) bool {
		for _, word := range words {
			if strings.Contains(q, word) {
				return true
			}
		}
		return false
	}
	parts := []string{}
	switch {
	case contains("سلامت", "وضعیت کلی", "اوضاع"):
		parts = append(parts, fmt.Sprintf("شاخص‌های محاسباتی داخلی: درآمد کل %s، سود عملیاتی ثبت‌شده %s، نقد و بانک %s، مطالبات باز %s و پرداختنی‌های باز %s.", formatAmount(totalRevenue), formatAmount(operatingProfit), formatAmount(cash), formatAmount(receivables), formatAmount(payables)))
		if brief.Supervisor.Available && brief.Supervisor.Complete {
			parts = append(parts, fmt.Sprintf("گزارش ناظر مالی هم‌نسخه و کامل است؛ %d یافته (از جمله %d مورد critical) برای بررسی انسانی ثبت شده است.", brief.Supervisor.FindingsTotal, brief.Supervisor.FindingCounts["critical"]))
		} else {
			parts = append(parts, "گزارش ناظر مالی کامل/در دسترس نیست؛ این شاخص‌ها به‌تنهایی تأیید سلامت نیستند.")
		}
	case contains("ایراد", "هشدار", "مغایرت", "مشکل", "تذکر", "ریسک"):
		if !brief.Supervisor.Available {
			parts = append(parts, "گزارش ناظر مالی در دسترس نیست؛ نمی‌توانم بگویم ایرادی هست یا نه. این «نامعلوم» است، نه «سالم».")
		} else {
			parts = append(parts, fmt.Sprintf("گزارش ناظر مالی %d یافته دارد: %d بحرانی و %d هشدار. جزئیات هر یافته با شناسه و صفحهٔ مرتبط در فهرست تذکرهای همین پاسخ آمده است.", brief.Supervisor.FindingsTotal, brief.Supervisor.FindingCounts["critical"], brief.Supervisor.FindingCounts["warning"]))
			if !brief.Supervisor.Complete {
				parts = append(parts, "پوشش گزارش کامل نیست؛ بنابراین این فهرست را همهٔ ایرادهای ممکن ندان.")
			}
		}
		if brief.AlertCounts.Total > 0 {
			parts = append(parts, fmt.Sprintf("هشدارهای محاسباتی فضای مالی نیز %d موردند (%d بحرانی، %d هشدار).", brief.AlertCounts.Total, brief.AlertCounts.Critical, brief.AlertCounts.Warning))
		}
	case contains("نقد", "بانک", "صندوق", "نقدینگی"):
		parts = append(parts, fmt.Sprintf("ماندهٔ محاسباتی نقد، بانک و صندوق %s است. این عدد جمع ماندهٔ حساب‌ها از اسناد مالی است و جایگزین صورت‌حساب بانک یا تأیید وصول نیست.", formatAmount(cash)))
	case contains("طلب", "مطالبات", "بدهکار", "دریافتنی"):
		parts = append(parts, fmt.Sprintf("مطالبات باز ثبت‌شده %s است. این مبلغ از اسناد دریافتی/چک‌های غیر closed و assigned محاسبه می‌شود و تأیید بانک یا تضمین وصول نیست.", formatAmount(receivables)))
	case contains("بدهی", "پرداختنی", "بستانکار"):
		parts = append(parts, fmt.Sprintf("پرداختنی‌های باز ثبت‌شده %s است. این عدد بر مبنای اسناد پرداختی غیر paid در فضای مالی است.", formatAmount(payables)))
	case contains("هزینه"):
		parts = append(parts, fmt.Sprintf("هزینهٔ ثبت‌شده %s است. برای جزئیات، هزینه‌ها را در صفحهٔ هزینه‌ها با منبع و حساب پرداخت‌کننده بررسی کن.", formatAmount(expenses)))
	case contains("فروش", "درآمد"):
		parts = append(parts, fmt.Sprintf("فروش ناخالص ثبت‌شده %s، درآمد خالص فروش %s و فروش نخ %s است؛ جمع درآمد کل %s می‌شود.", formatAmount(totalSales), formatAmount(revenue), formatAmount(yarnSales), formatAmount(totalRevenue)))
	case contains("سود", "زیان", "حاشیه"):
		parts = append(parts, fmt.Sprintf("درآمد کل ثبت‌شده %s، بهای تمام‌شده %s، سود ناخالص %s و پس از هزینه‌های %s، سود عملیاتی ثبت‌شده %s است.", formatAmount(totalRevenue), formatAmount(numberValue("total_cogs")), formatAmount(grossMargin), formatAmount(expenses), formatAmount(operatingProfit)))
	case contains("خرید", "ورودی"):
		parts = append(parts, fmt.Sprintf("جمع خریدهای مالی ثبت‌شده %s است (شامل فاکتورهای غیر مالی نمی‌شود).", formatAmount(purchases)))
	default:
		parts = append(parts, fmt.Sprintf("خلاصهٔ محاسباتی فعلی: درآمد کل %s، سود عملیاتی ثبت‌شده %s، نقد و بانک %s، مطالبات باز %s و پرداختنی‌های باز %s.", formatAmount(totalRevenue), formatAmount(operatingProfit), formatAmount(cash), formatAmount(receivables), formatAmount(payables)))
	}
	parts = append(parts, "این پاسخ مشاورهٔ داخلی بر پایهٔ شاخص‌های محاسباتی و گزارش ناظر مالی است؛ جای حسابرسی رسمی را نمی‌گیرد و هیچ سندی را تغییر نداده است.")

	findings := []string{
		fmt.Sprintf("درآمد کل: %s", formatAmount(totalRevenue)),
		fmt.Sprintf("سود عملیاتی ثبت‌شده: %s", formatAmount(operatingProfit)),
		fmt.Sprintf("نقد و بانک: %s", formatAmount(cash)),
		fmt.Sprintf("مطالبات باز: %s؛ پرداختنی‌های باز: %s", formatAmount(receivables), formatAmount(payables)),
	}
	warnings := []string{
		"این اعداد از دفاتر مالی همین شرکت محاسبه شده‌اند؛ درگاه بانک، تأیید رسمی چک یا حسابرسی بیرونی نیستند.",
	}
	if brief.Supervisor.FindingCounts["critical"] > 0 {
		warnings = append(warnings, fmt.Sprintf("%d یافتهٔ بحرانی در گزارش ناظر مالی وجود دارد؛ فهرست تذکرها را بررسی کن.", brief.Supervisor.FindingCounts["critical"]))
	}
	confidence := "medium"
	if !brief.Supervisor.Available || !brief.Supervisor.Complete || brief.Supervisor.FindingCounts["critical"] > 0 {
		confidence = "low"
	}
	return intelligence.FinanceTeamAnswer{
		AnswerFA: strings.Join(parts, " "), KeyFindingsFA: findings, WarningsFA: warnings,
		SuggestedQuestionsFA: []string{
			"چک‌های وصول‌نشده را لیست کن",
			"وضعیت نقدینگی و مطالبات چطور است؟",
			"مهم‌ترین ریسک‌ها یا ایرادهای گزارش ناظر مالی چیست؟",
			"سود عملیاتی ثبت‌شده و اجزای آن چقدر است؟",
			"کدام اقلام نیاز به بررسی حسابرس داخلی دارند؟",
		},
		Confidence: confidence,
		NeedsMoreDataFA: []string{
			"تأیید بانکی/صورت‌حساب برای نقد و چک‌ها",
			"حسابرسی رسمی برای تأیید سلامت مالی",
		},
	}
}

func uniqueStrings(items []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(items))
	for _, item := range items {
		key := strings.TrimSpace(item)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, key)
	}
	return out
}

func limitJojoStrings(items []string, maxItems, maxRunes int) []string {
	items = uniqueStrings(items)
	if len(items) > maxItems {
		items = items[:maxItems]
	}
	for index, item := range items {
		runes := []rune(strings.TrimSpace(item))
		if len(runes) > maxRunes {
			items[index] = string(runes[:maxRunes])
		} else {
			items[index] = string(runes)
		}
	}
	return items
}
