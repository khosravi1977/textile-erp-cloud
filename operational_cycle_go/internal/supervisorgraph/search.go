package supervisorgraph

import (
	"sort"
	"strings"
	"unicode"
)

// MaxSearchMatches is the public cap on knowledge-search results. The HTTP
// contract promises at most this many matches for one question.
const MaxSearchMatches = 8

// Match is one structural knowledge-graph hit returned by knowledge search.
// SummaryFA is read from the node's reviewed Persian attrs; it is never
// tenant/business data.
type Match struct {
	ID        string `json:"id"`
	Type      string `json:"type"`
	LabelFA   string `json:"label_fa"`
	SummaryFA string `json:"summary_fa"`
}

// searchTypeRank is also the allow-list of searchable node types, ordered so
// user-recognizable titles (page/workflow labels) win ties over step text and
// internal rule codes. Every other graph node type (tables, routes, functions,
// roles, risks, ...) is deliberately excluded from knowledge search.
var searchTypeRank = map[string]int{
	"Page":      0,
	"Workflow":  1,
	"Evaluator": 2,
	"Step":      3,
	"Rule":      4,
}

const (
	searchTierExactLabel = iota
	searchTierLabel
	searchTierSummary
	searchTierTokens
)

// persianSearchStopwords are folded, single normalized tokens that carry no
// useful search signal in a natural-language Persian question.
var persianSearchStopwords = map[string]bool{
	"و": true, "در": true, "به": true, "از": true, "که": true, "با": true, "برای": true,
	"این": true, "آن": true, "را": true, "تا": true, "بر": true, "یا": true, "اما": true,
	"ولی": true, "پس": true, "اگر": true, "هر": true, "هم": true, "یک": true, "نه": true,
	"چه": true, "چی": true, "چرا": true, "چطور": true, "چگونه": true, "کجا": true,
	"کدام": true, "چند": true, "آیا": true, "است": true, "هست": true, "نیست": true,
	"شد": true, "شود": true, "شده": true, "کند": true, "کنم": true, "کنی": true,
	"کنید": true, "کرد": true, "دارد": true, "دارند": true, "داشته": true,
	"باید": true, "نباید": true, "من": true, "تو": true, "او": true, "ما": true,
	"شما": true, "آنها": true, "های": true, "ها": true, "همه": true, "دیگر": true,
	"مورد": true, "باره": true, "درباره": true, "می": true, "تواند": true,
	"توانم": true, "توان": true, "پیش": true,
}

// Search looks up the reviewed structural graph for query and returns at most
// limit matches (limit is clamped to MaxSearchMatches; a non-positive limit
// means the maximum). Only Page/Workflow/Rule/Evaluator/Step nodes are
// candidates; the graph contains no tenant records, inventory, invoices, user
// data or secrets.
//
// Ranking is deterministic: exact label, label substring, summary substring,
// and finally a conservative token-coverage fallback for full Persian
// questions that do not occur verbatim in one field. Ties prefer the types
// whose Persian labels users recognize (Page, Workflow, Evaluator, Step, Rule),
// then shorter labels, then label and id.
//
// allow is optional. When non-nil it is consulted, before the result limit is
// applied, only for candidates that already matched; returning false removes
// that node. The HTTP layer uses it to hide Page titles a session cannot open.
func (g *Graph) Search(query string, limit int, allow func(Node) bool) []Match {
	if limit <= 0 || limit > MaxSearchMatches {
		limit = MaxSearchMatches
	}
	matches := make([]Match, 0, limit)
	if g == nil {
		return matches
	}
	needle := normalizeSearchText(query)
	if needle == "" {
		return matches
	}
	needleTokens := searchContentTokens(needle)

	type candidate struct {
		match         Match
		node          Node
		tier          int
		typeRank      int
		label         string
		matchedTokens int
		labelLen      int
	}
	candidates := make([]candidate, 0, limit*2)
	for _, node := range g.Nodes {
		typeRank, searchable := searchTypeRank[node.Type]
		if !searchable {
			continue
		}
		label := normalizeSearchText(node.LabelFA)
		summary := nodeSummaryFA(node)
		summaryNorm := normalizeSearchText(summary)
		tier := -1
		matchedTokens := 0
		switch {
		case label == needle:
			tier = searchTierExactLabel
		case strings.Contains(label, needle):
			tier = searchTierLabel
		case strings.Contains(summaryNorm, needle):
			tier = searchTierSummary
		case len(needleTokens) >= 2:
			for _, token := range needleTokens {
				if normalizedTextHasToken(label, token) || normalizedTextHasToken(summaryNorm, token) {
					matchedTokens++
				}
			}
			// Require at least two content tokens and allow at most one
			// unmatched token, so a multi-word question can still find a
			// relevant workflow without unrelated single-word hits flooding in.
			if matchedTokens >= 2 && matchedTokens+1 >= len(needleTokens) {
				tier = searchTierTokens
			}
		}
		if tier < 0 {
			continue
		}
		candidates = append(candidates, candidate{
			match: Match{ID: node.ID, Type: node.Type, LabelFA: node.LabelFA, SummaryFA: summary},
			node:  node, tier: tier, typeRank: typeRank, label: label,
			matchedTokens: matchedTokens, labelLen: len([]rune(node.LabelFA)),
		})
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if a.tier != b.tier {
			return a.tier < b.tier
		}
		if a.tier == searchTierTokens && a.matchedTokens != b.matchedTokens {
			return a.matchedTokens > b.matchedTokens
		}
		if a.typeRank != b.typeRank {
			return a.typeRank < b.typeRank
		}
		if a.labelLen != b.labelLen {
			return a.labelLen < b.labelLen
		}
		if a.label != b.label {
			return a.label < b.label
		}
		return a.match.ID < b.match.ID
	})
	for _, item := range candidates {
		if len(matches) == limit {
			break
		}
		if allow != nil && !allow(item.node) {
			continue
		}
		matches = append(matches, item.match)
	}
	return matches
}

// nodeSummaryFA derives the display/search summary of a structural node from
// its reviewed Persian attrs. The artifact stores narrative text in attrs
// rather than at the top level: Page.purpose_fa, Workflow.summary_fa, and
// Rule.condition_fa/guidance_fa. Evaluator and Step nodes have no separate
// narrative field, so their summary stays empty and their label is indexed.
func nodeSummaryFA(node Node) string {
	switch node.Type {
	case "Page":
		return stringAttr(node.Attrs, "purpose_fa")
	case "Workflow":
		return stringAttr(node.Attrs, "summary_fa")
	case "Rule":
		condition := strings.TrimSpace(stringAttr(node.Attrs, "condition_fa"))
		guidance := strings.TrimSpace(stringAttr(node.Attrs, "guidance_fa"))
		switch {
		case condition != "" && guidance != "":
			return condition + " — " + guidance
		case condition != "":
			return condition
		default:
			return guidance
		}
	default:
		return ""
	}
}

// normalizeSearchText folds Persian/Arabic orthographic variants, converts
// Persian and Arabic-Indic digits to ASCII, lowercases Latin letters, drops
// combining marks, and turns punctuation/zero-width joiners into single
// spaces. This makes «مديريت كاربران» equal «مدیریت کاربران», «گره‌زن» equal
// «گره زن», and «G-۰۰۱» equal «g 001».
func normalizeSearchText(value string) string {
	var b strings.Builder
	b.Grow(len(value))
	pendingSpace := false
	for _, r := range value {
		switch {
		case r >= '۰' && r <= '۹': // Persian digits
			r = '0' + (r - '۰')
		case r >= '٠' && r <= '٩': // Arabic-Indic digits
			r = '0' + (r - '٠')
		case r == 'ي' || r == 'ى': // Arabic yeh / alef maksura
			r = 'ی'
		case r == 'ك': // Arabic kaf
			r = 'ک'
		case r == 'ة' || r == 'ۀ': // teh marbuta / heh with yeh above
			r = 'ه'
		}
		if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) {
			// Harakat and other combining marks are not part of the matched
			// text. Skip them without splitting the word.
			continue
		}
		r = unicode.ToLower(r)
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			if b.Len() > 0 {
				pendingSpace = true
			}
			continue
		}
		if pendingSpace {
			b.WriteByte(' ')
			pendingSpace = false
		}
		b.WriteRune(r)
	}
	return b.String()
}

// normalizedTextHasToken reports whether a word of an already-normalized text
// starts with token. Persian is suffix-heavy (چله/چله‌ها, ثبت/ثبت‌شده), so a
// word-prefix check is better than a plain substring while still avoiding
// false positives such as «زن» inside «وزن».
func normalizedTextHasToken(normalizedText, token string) bool {
	for _, word := range strings.Fields(normalizedText) {
		if strings.HasPrefix(word, token) {
			return true
		}
	}
	return false
}

func searchContentTokens(normalized string) []string {
	fields := strings.Fields(normalized)
	tokens := make([]string, 0, len(fields))
	seen := make(map[string]bool, len(fields))
	for _, field := range fields {
		if len([]rune(field)) < 2 || persianSearchStopwords[field] || seen[field] {
			continue
		}
		seen[field] = true
		tokens = append(tokens, field)
	}
	return tokens
}
