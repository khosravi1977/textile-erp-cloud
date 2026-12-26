package supervisorgraph

import (
	"reflect"
	"strings"
	"testing"
)

func searchIDs(matches []Match) []string {
	ids := make([]string, 0, len(matches))
	for _, match := range matches {
		ids = append(ids, match.ID)
	}
	return ids
}

func searchContains(matches []Match, id string) bool {
	for _, match := range matches {
		if match.ID == id {
			return true
		}
	}
	return false
}

func searchIndex(matches []Match, id string) int {
	for index, match := range matches {
		if match.ID == id {
			return index
		}
	}
	return -1
}

func TestSearchNormalizesPersianQueries(t *testing.T) {
	graph, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	// Arabic yeh/kaf must match the Persian spelling used by the graph.
	arabic := graph.Search("مديريت كاربران", 8, nil)
	if len(arabic) == 0 || arabic[0].ID != "page:users" || arabic[0].LabelFA != "مدیریت کاربران" {
		t.Fatalf("Arabic yeh/kaf did not reach page:users: %+v", arabic)
	}
	if !reflect.DeepEqual(searchIDs(arabic), searchIDs(graph.Search("مدیریت کاربران", 8, nil))) {
		t.Fatal("Arabic and Persian spellings returned different results")
	}
	// Persian digits in a rule id must behave like ASCII digits.
	persianDigits := graph.Search("G-۰۰۱", 8, nil)
	if len(persianDigits) != 1 || persianDigits[0].ID != "rule:G-001" ||
		!reflect.DeepEqual(searchIDs(persianDigits), searchIDs(graph.Search("g-001", 8, nil))) {
		t.Fatalf("Persian digits did not match rule:G-001: %+v", persianDigits)
	}
	// ZWNJ and a plain space are equivalent after normalization.
	zwnj := graph.Search("گره‌زن", 8, nil)
	space := graph.Search("گره زن", 8, nil)
	if len(zwnj) == 0 || zwnj[0].ID != "step:gere:draft_fields" || !reflect.DeepEqual(searchIDs(zwnj), searchIDs(space)) {
		t.Fatalf("ZWNJ and space search differ: zwnj=%v space=%v", searchIDs(zwnj), searchIDs(space))
	}
	// Extra/irregular whitespace collapses to the same query.
	if got, want := searchIDs(graph.Search("  ورود    نخ  ", 8, nil)), searchIDs(graph.Search("ورود نخ", 8, nil)); !reflect.DeepEqual(got, want) || len(got) == 0 || got[0] != "page:nakh-vor" {
		t.Fatalf("collapsed whitespace search = %v, want %v", got, want)
	}
	// Combining marks (e.g. the hamza in «چلهٔ») are ignored rather than
	// splitting the word.
	if got, want := searchIDs(graph.Search("چلهٔ", 8, nil)), searchIDs(graph.Search("چله", 8, nil)); !reflect.DeepEqual(got, want) || len(got) == 0 || got[0] != "page:chelle" {
		t.Fatalf("diacritic search = %v, want %v", got, want)
	}
	if got := normalizeSearchText("  چله‌ی   آمادهٔ  "); got != "چله ی آماده" {
		t.Fatalf("normalizeSearchText = %q", got)
	}
}

func TestSearchRanksLabelsBeforeSummaries(t *testing.T) {
	graph, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	matches := graph.Search("گره", 8, nil)
	if len(matches) != 8 {
		t.Fatalf("گره returned %d matches, want the 8-match cap: %v", len(matches), searchIDs(matches))
	}
	if matches[0].ID != "page:gere" || matches[0].Type != "Page" || matches[0].LabelFA != "گره" || matches[0].SummaryFA == "" {
		t.Fatalf("exact label «گره» is not first: %+v", matches[0])
	}
	// User-recognizable Page/Workflow/Evaluator labels come before Step text
	// and before any summary-only hit.
	workflow := searchIndex(matches, "workflow:W-C01")
	evaluator := searchIndex(matches, "evaluator:coach-gere")
	step := searchIndex(matches, "step:gere:draft_fields")
	summaryOnlyPage := searchIndex(matches, "page:initial")
	if workflow < 1 || evaluator < 0 || step < 0 || summaryOnlyPage < 0 ||
		!(workflow < evaluator && evaluator < step && step < summaryOnlyPage) {
		t.Fatalf("unexpected ranking: %v", searchIDs(matches))
	}
	// Every label-substring hit precedes every summary-only hit.
	seenSummaryOnly := false
	for _, match := range matches {
		labelHit := strings.Contains(normalizeSearchText(match.LabelFA), "گره")
		if !labelHit {
			seenSummaryOnly = true
		}
		if seenSummaryOnly && labelHit {
			t.Fatalf("label hit %q ranked after a summary-only hit: %v", match.ID, searchIDs(matches))
		}
	}
	if got := graph.Search("چله", 8, nil); len(got) == 0 || got[0].ID != "page:chelle" || got[0].LabelFA != "ورود چله" {
		t.Fatalf("چله should lead with the recognizable page title: %v", searchIDs(got))
	}
	// An exact label beats a longer label that also contains the query.
	if got := graph.Search("ورود نخ", 8, nil); len(got) < 2 || got[0].ID != "page:nakh-vor" || got[1].ID != "page:nakh-salon" {
		t.Fatalf("exact «ورود نخ» should precede «ورود نخ سالن»: %v", searchIDs(got))
	}
}

func TestSearchAnswersNaturalPersianQuestionWithTokenFallback(t *testing.T) {
	graph, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	matches := graph.Search("ثبت طاقه چه پیش‌نیازهایی دارد؟", 8, nil)
	if len(matches) == 0 || len(matches) > MaxSearchMatches {
		t.Fatalf("natural question returned %d matches", len(matches))
	}
	if matches[0].ID != "page:salon" || !searchContains(matches, "workflow:W-E01") {
		t.Fatalf("natural question did not reach the salon page and W-E01: %v", searchIDs(matches))
	}
	if got := graph.Search("qqqqzzzz", 8, nil); len(got) != 0 {
		t.Fatalf("unrelated query matched: %v", searchIDs(got))
	}
	if got := graph.Search("چله ناموجودxyz", 8, nil); len(got) != 0 {
		t.Fatalf("query with one unmatched content token leaked matches: %v", searchIDs(got))
	}
}

func TestSearchCapsLimitAndIsDeterministic(t *testing.T) {
	graph, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	full := graph.Search("چله", MaxSearchMatches, nil)
	if len(full) != MaxSearchMatches {
		t.Fatalf("چله full result count = %d, want %d", len(full), MaxSearchMatches)
	}
	again := graph.Search("چله", MaxSearchMatches, nil)
	if !reflect.DeepEqual(full, again) {
		t.Fatal("the same query returned different ordering")
	}
	short := graph.Search("چله", 3, nil)
	if len(short) != 3 || !reflect.DeepEqual(short, full[:3]) {
		t.Fatalf("limit 3 is not the prefix of the full result: %v vs %v", searchIDs(short), searchIDs(full[:3]))
	}
	if clamped := graph.Search("چله", 100, nil); len(clamped) != MaxSearchMatches || !reflect.DeepEqual(clamped, full) {
		t.Fatalf("limit above %d was not clamped: %d", MaxSearchMatches, len(clamped))
	}
	if defaults := graph.Search("چله", 0, nil); len(defaults) != MaxSearchMatches {
		t.Fatalf("zero limit = %d matches", len(defaults))
	}
	for _, match := range full {
		if _, ok := searchTypeRank[match.Type]; !ok {
			t.Fatalf("non-structural type %q in results", match.Type)
		}
	}
	for _, query := range []string{"", "   ", "\u200c\t"} {
		empty := graph.Search(query, 8, nil)
		if empty == nil || len(empty) != 0 {
			t.Fatalf("empty query %q returned %#v", query, empty)
		}
	}
	var nilGraph *Graph
	if got := nilGraph.Search("گره", 8, nil); got == nil || len(got) != 0 {
		t.Fatalf("nil graph search = %#v", got)
	}
}

func TestSearchOnlyMatchesStructuralNodeTypes(t *testing.T) {
	graph, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(searchTypeRank) != 5 {
		t.Fatalf("structural search allow-list has %d types", len(searchTypeRank))
	}
	for _, nodeType := range []string{"Page", "Workflow", "Rule", "Evaluator", "Step"} {
		if _, ok := searchTypeRank[nodeType]; !ok {
			t.Fatalf("structural type %q is not searchable", nodeType)
		}
	}
	for _, node := range graph.Nodes {
		if _, structural := searchTypeRank[node.Type]; structural || strings.TrimSpace(node.LabelFA) == "" {
			continue
		}
		for _, match := range graph.Search(node.LabelFA, MaxSearchMatches, nil) {
			if match.ID == node.ID {
				t.Fatalf("non-structural %s node %q was searchable", node.Type, node.ID)
			}
			if _, structural := searchTypeRank[match.Type]; !structural {
				t.Fatalf("search returned non-structural node %s (%s) for %q", match.ID, match.Type, node.LabelFA)
			}
		}
	}
	// Rule codes are labels, not narrative; their condition/guidance is the
	// derived summary. Page purpose and Workflow summary are Persian too.
	for _, query := range []string{"دسترسی", "موازنه"} {
		for _, match := range graph.Search(query, MaxSearchMatches, nil) {
			if match.Type == "Page" || match.Type == "Workflow" || match.Type == "Rule" {
				if match.SummaryFA == "" {
					t.Fatalf("summary_fa is empty for %s match %s", match.Type, match.ID)
				}
			}
		}
	}
}

func TestSearchAllowFilterAppliesBeforeLimit(t *testing.T) {
	graph, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	unfiltered := graph.Search("گره", MaxSearchMatches, nil)
	if len(unfiltered) != MaxSearchMatches || unfiltered[0].ID != "page:gere" {
		t.Fatalf("unfiltered setup failed: %v", searchIDs(unfiltered))
	}
	calls := 0
	filtered := graph.Search("گره", MaxSearchMatches, func(node Node) bool {
		calls++
		return node.ID != "page:gere"
	})
	if len(filtered) != MaxSearchMatches {
		t.Fatalf("filtered search returned %d matches, want a full %d", len(filtered), MaxSearchMatches)
	}
	if searchContains(filtered, "page:gere") {
		t.Fatal("filtered page was returned")
	}
	if filtered[0].ID != "workflow:W-C01" {
		t.Fatalf("filter should promote the next ranked match, got %v", searchIDs(filtered))
	}
	if calls != MaxSearchMatches+1 {
		t.Fatalf("filter called %d times, want one rejection plus %d accepted candidates", calls, MaxSearchMatches)
	}
	if none := graph.Search("گره", MaxSearchMatches, func(Node) bool { return false }); none == nil || len(none) != 0 {
		t.Fatalf("reject-all search = %#v", none)
	}
}
