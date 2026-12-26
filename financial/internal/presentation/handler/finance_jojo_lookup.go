package handler

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode"

	"github.com/erpsystem/textile-erp/internal/application/intelligence"
)

const financeJojoLookupItemLimit = 50

type financeJojoLookupItem struct {
	Reference    string  `json:"reference,omitempty"`
	Party        string  `json:"party,omitempty"`
	Amount       float64 `json:"amount"`
	DueDate      string  `json:"due_date,omitempty"`
	DueDateLabel string  `json:"due_date_label,omitempty"`
	Status       string  `json:"status,omitempty"`
	Detail       string  `json:"detail,omitempty"`
}

type financeJojoLookup struct {
	Kind        string                  `json:"kind"`
	TitleFA     string                  `json:"title_fa"`
	TotalCount  int                     `json:"total_count"`
	TotalAmount float64                 `json:"total_amount"`
	Items       []financeJojoLookupItem `json:"items,omitempty"`
	Truncated   bool                    `json:"truncated,omitempty"`
	NoteFA      string                  `json:"note_fa,omitempty"`
}

// normalizeFinanceJojoSearch makes Persian/Arabic spelling and digit variants
// comparable for name matching. It never changes stored names or amounts.
func normalizeFinanceJojoSearch(value string) string {
	replacer := strings.NewReplacer(
		"ي", "ی", "ك", "ک", "ة", "ه", "ۀ", "ه", "ؤ", "و", "ئ", "ی", "أ", "ا", "إ", "ا", "آ", "ا", "ٱ", "ا",
		"ـ", "",
		"۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4", "۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9",
		"٠", "0", "١", "1", "٢", "2", "٣", "3", "٤", "4", "٥", "5", "٦", "6", "٧", "7", "٨", "8", "٩", "9",
		"\u200c", "", "\u200d", "", "\u200e", "", "\u200f", "", "\u00a0", " ",
	)
	normalized := replacer.Replace(strings.ToLower(value))
	normalized = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		if unicode.IsSpace(r) || unicode.IsPunct(r) {
			return ' '
		}
		return r
	}, normalized)
	return strings.Join(strings.Fields(normalized), " ")
}

func financeJojoMovementParty(row map[string]any) string {
	if confirmed, _ := row["counterpartyConfirmed"].(bool); !confirmed {
		return ""
	}
	if payer := strings.TrimSpace(stringValue(row["payer"])); payer != "" {
		return payer
	}
	return strings.TrimSpace(stringValue(row["customer"]))
}

func financeJojoPartyNames(state map[string]any) []string {
	seen := map[string]bool{}
	names := []string{}
	add := func(value any) {
		raw := strings.TrimSpace(stringValue(value))
		normalized := normalizeFinanceJojoSearch(raw)
		if normalized == "" || len([]rune(normalized)) < 2 || seen[normalized] {
			return
		}
		seen[normalized] = true
		names = append(names, raw)
	}
	for _, key := range []string{"invoices", "incomingInvoices", "yarnOutInvoices", "openingBalances", "receivableDocs", "payableDocs"} {
		for _, row := range rowsFrom(state, key) {
			add(row["customer"])
			if key == "receivableDocs" {
				add(row["assignedTo"])
			}
		}
	}
	for _, row := range rowsFrom(state, "movements") {
		add(financeJojoMovementParty(row))
	}
	for _, journal := range rowsFrom(state, "journalEntries") {
		for _, line := range rowsFrom(journal, "lines") {
			add(line["party"])
		}
	}
	return names
}

// findFinanceJojoPartyMatches returns the longest party name present in the
// question. More than one equal-length match is treated as ambiguous; it never
// guesses which customer the manager meant.
func findFinanceJojoPartyMatches(question string, names []string) []string {
	normalizedQuestion := normalizeFinanceJojoSearch(question)
	paddedQuestion := " " + normalizedQuestion + " "
	bestLength := 0
	best := []string{}
	seen := map[string]bool{}
	for _, raw := range names {
		normalized := normalizeFinanceJojoSearch(raw)
		if normalized == "" || !strings.Contains(paddedQuestion, " "+normalized+" ") {
			continue
		}
		length := len([]rune(normalized))
		if length > bestLength {
			bestLength = length
			best = nil
			seen = map[string]bool{}
		}
		if length == bestLength && !seen[normalized] {
			seen[normalized] = true
			best = append(best, raw)
		}
	}
	sort.Strings(best)
	return best
}

type financeJojoStatementTotals struct {
	Debit      float64
	Credit     float64
	Balance    float64
	HasUndated bool
	EntryCount int
}

func financeJojoSameParty(value any, party string) bool {
	return strings.TrimSpace(stringValue(value)) == party
}

func financeJojoStatus(row map[string]any) string {
	return strings.ToLower(strings.TrimSpace(stringValue(row["status"])))
}

// financeJojoCustomerStatement is the Go counterpart of the reviewed
// web buildCustomerStatement rules: the same invoice, cheque, confirmed
// movement and manual-journal rows contribute on the same sides.
func financeJojoCustomerStatement(state map[string]any, party string) financeJojoStatementTotals {
	totals := financeJojoStatementTotals{}
	add := func(date string, debit, credit float64) {
		if debit == 0 && credit == 0 {
			return
		}
		totals.EntryCount++
		totals.Debit += debit
		totals.Credit += credit
		if strings.TrimSpace(date) == "" {
			totals.HasUndated = true
		}
	}
	dateLet := func(a, b any) string {
		if date := strings.TrimSpace(stringValue(a)); date != "" {
			return date
		}
		return strings.TrimSpace(stringValue(b))
	}

	invoices := rowsFrom(state, "invoices")
	received := rowsFrom(state, "receivableDocs")
	sales := []map[string]any{}
	invoiceByNumber := map[string]map[string]any{}
	for _, invoice := range invoices {
		if !financeJojoSameParty(invoice["customer"], party) {
			continue
		}
		sales = append(sales, invoice)
		invoiceByNumber[strings.TrimSpace(stringValue(invoice["number"]))] = invoice
	}
	for _, row := range rowsFrom(state, "openingBalances") {
		if !financeJojoSameParty(row["customer"], party) {
			continue
		}
		switch strings.TrimSpace(stringValue(row["type"])) {
		case "receivable":
			add(stringValue(row["date"]), number(row["amount"]), 0)
		case "payable":
			add(stringValue(row["date"]), 0, number(row["amount"]))
		}
	}
	for _, invoice := range sales {
		add(stringValue(invoice["date"]), number(invoice["total"]), 0)
		for _, payment := range rowsFrom(invoice, "payments") {
			if strings.TrimSpace(stringValue(payment["type"])) == "credit" {
				continue
			}
			hasCheck := false
			if strings.TrimSpace(stringValue(payment["type"])) == "check" && strings.TrimSpace(stringValue(payment["checkNo"])) != "" {
				for _, doc := range received {
					if strings.TrimSpace(stringValue(doc["sourceInvoice"])) == strings.TrimSpace(stringValue(invoice["number"])) &&
						strings.TrimSpace(stringValue(doc["checkNo"])) == strings.TrimSpace(stringValue(payment["checkNo"])) {
						hasCheck = true
						break
					}
				}
			}
			if !hasCheck {
				add(dateLet(payment["date"], invoice["date"]), 0, number(payment["amount"]))
			}
		}
	}
	for _, doc := range received {
		if !financeJojoSameParty(doc["customer"], party) {
			continue
		}
		invoice := invoiceByNumber[strings.TrimSpace(stringValue(doc["sourceInvoice"]))]
		invoiceDate := any("")
		if invoice != nil {
			invoiceDate = invoice["date"]
		}
		add(dateLet(doc["receivedAt"], invoiceDate), 0, number(doc["amount"]))
		if status := financeJojoStatus(doc); status == "bounced" || status == "returned" {
			add(dateLet(doc["bouncedAt"], doc["returnedAt"]), number(doc["amount"]), 0)
		}
	}
	payableDocs := rowsFrom(state, "payableDocs")
	for _, invoice := range rowsFrom(state, "incomingInvoices") {
		if !financeJojoSameParty(invoice["customer"], party) || boolValue(invoice["nonFinancial"]) {
			continue
		}
		add(stringValue(invoice["date"]), 0, number(invoice["amount"]))
		for _, payment := range rowsFrom(invoice, "payments") {
			if strings.TrimSpace(stringValue(payment["type"])) == "credit" {
				continue
			}
			add(dateLet(payment["date"], invoice["date"]), number(payment["amount"]), 0)
			var matched map[string]any
			if checkNo := strings.TrimSpace(stringValue(payment["checkNo"])); checkNo != "" {
				for _, doc := range payableDocs {
					if strings.TrimSpace(stringValue(doc["sourceIncomingInvoice"])) == strings.TrimSpace(stringValue(invoice["id"])) &&
						strings.TrimSpace(stringValue(doc["checkNo"])) == checkNo {
						matched = doc
						break
					}
				}
			}
			if matched != nil {
				if status := financeJojoStatus(matched); status == "bounced" || status == "returned" {
					add(dateLet(matched["bouncedAt"], matched["returnedAt"]), 0, number(matched["amount"]))
				}
			}
		}
	}
	for _, invoice := range rowsFrom(state, "yarnOutInvoices") {
		if !financeJojoSameParty(invoice["customer"], party) {
			continue
		}
		mode := strings.ToLower(strings.TrimSpace(stringValue(invoice["outMode"])))
		if mode == "sale" || mode == "barter" {
			add(stringValue(invoice["date"]), number(invoice["amount"]), 0)
		}
	}
	for _, movement := range rowsFrom(state, "movements") {
		if hasText(movement["sourceInvoice"]) || hasText(movement["sourceIncomingInvoice"]) || financeJojoMovementParty(movement) != party {
			continue
		}
		movementType := strings.TrimSpace(stringValue(movement["transactionType"]))
		direction := strings.ToLower(strings.TrimSpace(stringValue(movement["direction"])))
		if movementType == "customer_receipt" && direction == "in" {
			add(stringValue(movement["date"]), 0, number(movement["amount"]))
		}
		if movementType == "supplier_payment" && direction == "out" {
			add(stringValue(movement["date"]), number(movement["amount"]), 0)
		}
	}
	for _, doc := range payableDocs {
		if !financeJojoSameParty(doc["customer"], party) || hasText(doc["sourceIncomingInvoice"]) {
			continue
		}
		add(stringValue(doc["issuedAt"]), number(doc["amount"]), 0)
		if status := financeJojoStatus(doc); status == "bounced" || status == "returned" {
			add(dateLet(doc["bouncedAt"], doc["returnedAt"]), 0, number(doc["amount"]))
		}
	}
	for _, doc := range received {
		if !financeJojoSameParty(doc["assignedTo"], party) || financeJojoStatus(doc) != "assigned" || hasText(doc["assignedIncomingInvoice"]) {
			continue
		}
		add(stringValue(doc["assignedAt"]), number(doc["amount"]), 0)
	}
	for _, journal := range rowsFrom(state, "journalEntries") {
		for _, line := range rowsFrom(journal, "lines") {
			if !financeJojoSameParty(line["party"], party) {
				continue
			}
			accountCode := strings.TrimSpace(stringValue(line["accountCode"]))
			if accountCode == "1200" || accountCode == "2100" {
				add(stringValue(journal["date"]), number(line["debit"]), number(line["credit"]))
			}
		}
	}
	totals.Balance = totals.Debit - totals.Credit
	return totals
}

func hasText(value any) bool { return strings.TrimSpace(stringValue(value)) != "" }

func financeJojoConfidence(brief financeTeamFacts) string {
	if !brief.Supervisor.Available || !brief.Supervisor.Complete || brief.Supervisor.FindingCounts["critical"] > 0 {
		return "low"
	}
	return "medium"
}

func financeJojoLookupWarnings(brief financeTeamFacts, base string) []string {
	warnings := []string{base}
	if brief.Supervisor.FindingCounts["critical"] > 0 {
		warnings = append(warnings, fmt.Sprintf("%d یافتهٔ بحرانی در گزارش ناظر مالی وجود دارد؛ فهرست تذکرها را بررسی کن.", brief.Supervisor.FindingCounts["critical"]))
	}
	return warnings
}

func localFinanceTeamNamedAnswer(question string, state map[string]any, brief financeTeamFacts) (intelligence.FinanceTeamAnswer, *financeJojoLookup, bool) {
	normalized := normalizeFinanceJojoSearch(question)
	compact := strings.ReplaceAll(normalized, " ", "")

	if strings.Contains(compact, "چک") &&
		(strings.Contains(compact, "وصولنشده") || strings.Contains(compact, "تسویهنشده") || strings.Contains(compact, "چکهایباز") || strings.Contains(compact, "چکباز")) {
		answer, lookup := financeJojoOpenReceivableChequeAnswer(state, brief)
		return answer, lookup, true
	}

	matches := findFinanceJojoPartyMatches(question, financeJojoPartyNames(state))
	asksBalance := strings.Contains(compact, "مانده") &&
		(len(matches) > 0 || strings.Contains(compact, "مشتری") || strings.Contains(compact, "طرفحساب") || strings.Contains(compact, "صورتحساب") || strings.Contains(compact, "حساب"))
	if !asksBalance {
		return intelligence.FinanceTeamAnswer{}, nil, false
	}
	if len(matches) == 0 {
		return intelligence.FinanceTeamAnswer{
			AnswerFA:             "طرف‌حسابی با این نام در فاکتورها، اسناد چک، دریافت‌ها یا اسناد دستی ثبت‌شده پیدا نکردم. نام را دقیقاً همان‌طور که در فاکتور یا صورت‌حساب آمده بنویس؛ مثلاً «مانده خالص مهرداد قربانیان چقدر است؟» هیچ عددی حدس نمی‌زنم.",
			Confidence:           "low",
			WarningsFA:           []string{"نام طرف‌حساب در داده‌های فضای مالی این شرکت تطبیق داده نشد."},
			NeedsMoreDataFA:      []string{"نام دقیق طرف‌حساب همان‌گونه که در فاکتور یا دفتر ثبت شده است"},
			SuggestedQuestionsFA: []string{"چک‌های وصول‌نشده را لیست کن", "وضعیت نقدینگی چطور است؟"},
		}, nil, true
	}
	if len(matches) > 1 {
		return intelligence.FinanceTeamAnswer{
			AnswerFA:             "چند طرف‌حساب با نام‌های مشابه پیدا شد: «" + strings.Join(matches, "»، «") + "». نام کامل‌تر یا قسمتی که آن‌ها را از هم جدا می‌کند بنویس تا اشتباه یکی را انتخاب نکنم.",
			Confidence:           "low",
			WarningsFA:           []string{"تطبیق نام مبهم است؛ هیچ طرف‌حسابی به‌طور خودکار انتخاب نشد."},
			NeedsMoreDataFA:      []string{"نام کامل و یکتای طرف‌حساب"},
			SuggestedQuestionsFA: []string{"وضعیت نقدینگی چطور است؟"},
		}, nil, true
	}

	party := matches[0]
	statement := financeJojoCustomerStatement(state, party)
	absoluteBalance := math.Abs(statement.Balance)
	direction := "تسویه"
	directionDetail := "ماندهٔ خالص صفر است."
	if statement.Balance > 0 {
		direction = "بدهکار"
		directionDetail = "مشتری به شرکت بدهکار است."
	} else if statement.Balance < 0 {
		direction = "بستانکار"
		directionDetail = "شرکت به این طرف حساب بدهکار است."
	}
	answer := fmt.Sprintf(
		"ماندهٔ خالص ثبت‌شدهٔ «%s» در صورت‌حساب مالی شرکت: %s %s. %s این مانده از فاکتورهای فروش و خرید، اسناد چک، دریافت/پرداخت‌های تأییدشده و اسناد دستی محاسبه شده و تأییدیهٔ طرف حساب یا حسابرسی رسمی نیست.",
		party, formatAmount(absoluteBalance), direction, directionDetail,
	)
	warnings := financeJojoLookupWarnings(brief, "این مانده، جمع صورت‌حساب داخلی فضای مالی است؛ تأییدیهٔ طرف حساب یا صورت‌حساب بانکی نیست.")
	needs := []string{"تأییدیهٔ مانده از طرف حساب", "تطبیق با دفتر حسابداری/اسناد دستی برای اطمینان بیشتر"}
	if statement.HasUndated {
		warnings = append(warnings, "برخی اقلام صورت‌حساب تاریخ ثبت ندارند؛ جمع بالا شامل آن‌هاست.")
		needs = append(needs, "تاریخ دقیق ردیف‌های بدون تاریخ")
	}
	return intelligence.FinanceTeamAnswer{
		AnswerFA: answer,
		KeyFindingsFA: []string{
			fmt.Sprintf("طرف حساب: %s", party),
			fmt.Sprintf("ماندهٔ خالص: %s %s", formatAmount(absoluteBalance), direction),
			fmt.Sprintf("جمع بدهکار: %s؛ جمع بستانکار: %s", formatAmount(statement.Debit), formatAmount(statement.Credit)),
		},
		Confidence:           financeJojoConfidence(brief),
		WarningsFA:           warnings,
		NeedsMoreDataFA:      needs,
		SuggestedQuestionsFA: []string{"چک‌های وصول‌نشده را لیست کن", "وضعیت نقدینگی چطور است؟", "مهم‌ترین ایرادها و هشدارهای ناظر مالی چیست؟"},
	}, nil, true
}

func financeJojoOpenReceivableChequeAnswer(state map[string]any, brief financeTeamFacts) (intelligence.FinanceTeamAnswer, *financeJojoLookup) {
	items := []financeJojoLookupItem{}
	totalAmount := 0.0
	for _, row := range rowsFrom(state, "receivableDocs") {
		if financeJojoStatus(row) != "open" {
			continue
		}
		amount := number(row["amount"])
		totalAmount += amount
		dueDate := strings.TrimSpace(stringValue(row["dueDate"]))
		dueLabel := strings.TrimSpace(stringValue(row["dueJalali"]))
		if dueLabel == "" {
			dueLabel = dueDate
		}
		reference := strings.TrimSpace(stringValue(row["checkNo"]))
		if reference == "" {
			reference = strings.TrimSpace(stringValue(row["id"]))
		}
		detailParts := []string{}
		if bank := strings.TrimSpace(stringValue(row["bank"])); bank != "" {
			detailParts = append(detailParts, "بانک: "+bank)
		}
		if source := strings.TrimSpace(stringValue(row["sourceInvoice"])); source != "" {
			detailParts = append(detailParts, "فاکتور: "+source)
		}
		items = append(items, financeJojoLookupItem{
			Reference: reference, Party: strings.TrimSpace(stringValue(row["customer"])), Amount: amount,
			DueDate: dueDate, DueDateLabel: dueLabel, Status: "باز (وصول‌نشده)", Detail: strings.Join(detailParts, " · "),
		})
	}
	sort.SliceStable(items, func(i, j int) bool {
		left, right := items[i].DueDate, items[j].DueDate
		if left == "" {
			return false
		}
		if right == "" {
			return true
		}
		return left < right
	})
	totalCount := len(items)
	truncated := false
	if len(items) > financeJojoLookupItemLimit {
		items = items[:financeJojoLookupItemLimit]
		truncated = true
	}
	lookup := &financeJojoLookup{
		Kind: "open_receivable_cheques", TitleFA: "چک‌های دریافتنی باز (وصول‌نشده)",
		TotalCount: totalCount, TotalAmount: totalAmount, Items: items, Truncated: truncated,
		NoteFA: "فقط اسناد دریافتنی با وضعیت ثبت‌شدهٔ «open» (باز) در این فهرست هستند؛ چک‌های وصول‌شده، واگذارشده و برگشتی لحاظ نشده‌اند. این فهرست استعلام بانکی نیست.",
	}
	var answerText string
	switch {
	case totalCount == 0:
		answerText = "در اسناد دریافتنی ثبت‌شده، چک دریافتنی با وضعیت «باز» (وصول‌نشده) پیدا نشد. این نتیجه فقط بر اساس وضعیت ثبت‌شدهٔ همین دفتر است و به معنی نبود چک در دنیای واقعی یا تأیید بانکی نیست."
	case truncated:
		answerText = fmt.Sprintf("%d چک دریافتنی با وضعیت باز (وصول‌نشده) ثبت شده و جمع مبلغ آن‌ها %s است. در کارت شاهد فقط %d مورد اول به ترتیب سررسید نمایش داده شده است.", totalCount, formatAmount(totalAmount), financeJojoLookupItemLimit)
	default:
		answerText = fmt.Sprintf("%d چک دریافتنی با وضعیت باز (وصول‌نشده) ثبت شده و جمع مبلغ آن‌ها %s است. فهرست به ترتیب سررسید در کارت شاهد آمده است.", totalCount, formatAmount(totalAmount))
	}
	return intelligence.FinanceTeamAnswer{
		AnswerFA: answerText,
		KeyFindingsFA: []string{
			fmt.Sprintf("تعداد چک‌های دریافتنی باز: %d", totalCount),
			fmt.Sprintf("جمع مبلغ چک‌های دریافتنی باز: %s", formatAmount(totalAmount)),
		},
		Confidence:           financeJojoConfidence(brief),
		WarningsFA:           financeJojoLookupWarnings(brief, "این فهرست بر پایهٔ وضعیت ثبت‌شدهٔ اسناد مالی است؛ استعلام بانک یا تضمین وصول نیست."),
		NeedsMoreDataFA:      []string{"وضعیت روز چک‌ها از درگاه بانک یا تأیید وصول", "جست‌وجوی سندبه‌سند با شمارهٔ چک هنوز پیاده نشده است"},
		SuggestedQuestionsFA: []string{"چک‌های وصول‌شده کدام‌اند؟", "مانده نقد و بانک چقدر است؟", "ایرادهای ناظر مالی چیست؟"},
	}, lookup
}
