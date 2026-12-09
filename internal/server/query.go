package server

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/query"

	"github.com/dmikalova/keyforge-decks/internal/web"
)

// maxQuery is the longest query that the server reads.
const maxQuery = 2000

// uuidRe finds a Master Vault deck ID, with or without hyphens.
var uuidRe = regexp.MustCompile(
	`(?i)[0-9a-f]{8}-?[0-9a-f]{4}-?[0-9a-f]{4}-?[0-9a-f]{4}-?[0-9a-f]{12}`,
)

// deckIDOf returns the deck ID of a query that is a bare deck ID or a link
// to a deck (Master Vault, Decks of KeyForge, or this site).
func deckIDOf(q string) (string, bool) {
	q = strings.TrimSpace(q)

	m := uuidRe.FindString(q)
	if m == "" {
		return "", false
	}

	if m != q && !strings.Contains(q, "/") {
		return "", false
	}

	id, ok := deckindex.ParseID(m)
	if !ok {
		return "", false
	}

	return deckindex.FormatID(id), true
}

// canonical returns the canonical form of a query, or the trimmed query if
// it does not parse.
func canonical(x *deckindex.Index, src string) string {
	q, err := x.Parse(src)
	if err != nil {
		return strings.TrimSpace(src)
	}

	return q.String()
}

// facetTerm returns the term of a facet value: "set:WoE", "house:brobnar".
func facetTerm(field, value string) string {
	if strings.ContainsAny(value, " \"") {
		value = strconv.Quote(value)
	}

	return field + ":" + value
}

// withSort sets the sort of a query: it removes the sort, order, and seed
// directives and adds the new sort. The default sort (seen) adds nothing.
// sort:random gets a seed, so a reload keeps the order.
func withSort(x *deckindex.Index, src, key string, seed uint64) string {
	if !slices.Contains(x.SortKeys(), key) {
		return src
	}

	q, err := x.Parse(src)
	if err != nil {
		return src
	}

	var spans []query.Span

	for _, d := range q.Directives {
		switch d.Name {
		case deckindex.DirSort, deckindex.DirOrder, deckindex.DirSeed:
			spans = append(spans, d.Pos)
		}
	}

	out := cut(src, spans)

	switch key {
	case "seen":
	case "random":
		out += " sort:random seed:" + strconv.FormatUint(seed%1_000_000, 10)
	default:
		out += " sort:" + key
	}

	return canonical(x, out)
}

// sortKey returns the sort key of a query, or "".
func sortKey(x *deckindex.Index, src string) string {
	q, err := x.Parse(src)
	if err != nil {
		return ""
	}

	k, _ := q.Directive(deckindex.DirSort)

	return k
}

// cut removes the spans from a string.
func cut(src string, spans []query.Span) string {
	spans = slices.Clone(spans)
	slices.SortFunc(spans, func(a, b query.Span) int { return cmp.Compare(b.Start, a.Start) })

	for _, sp := range spans {
		start := min(max(sp.Start, 0), len(src))
		end := min(max(sp.End, start), len(src))
		// An "and" keeps the terms on both sides apart: a bare word after
		// a name term joins the name (query.Parse).
		sep := " "
		if strings.TrimSpace(src[:start]) != "" && strings.TrimSpace(src[end:]) != "" {
			sep = " and "
		}

		src = src[:start] + sep + src[end:]
	}

	return strings.TrimSpace(src)
}

// cycleSort is a click on a sort chip. A key that is not the sort of the
// query becomes the sort, in its default order. A click on the sort turns
// the order. A click on the turned sort goes back to the newest decks.
// Random has no order: a click on it shuffles again.
func cycleSort(x *deckindex.Index, src, key string, seed uint64) string {
	q, err := x.Parse(src)
	if err != nil {
		return src
	}

	cur, _ := q.Directive(deckindex.DirSort)
	cur = cmp.Or(cur, "seen")
	order, _ := q.Directive(deckindex.DirOrder)

	switch {
	case key != cur || key == "random":
		return withSort(x, src, key, seed)
	case order == "":
		return withOrder(x, src, web.TurnedOrder(key))
	}

	return withSort(x, src, "seen", seed)
}
