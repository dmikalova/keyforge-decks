package server

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/query"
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

// topTerms returns the terms at the top level of a query: the children of
// the root AND, or the root.
func topTerms(q *query.Query) []*query.Term {
	var nodes []query.Node

	switch n := q.Root.(type) {
	case nil:
	case *query.And:
		nodes = n.Children
	default:
		nodes = []query.Node{n}
	}

	var out []*query.Term

	for _, n := range nodes {
		if t, ok := n.(*query.Term); ok {
			out = append(out, t)
		}
	}

	return out
}

// facetTerm returns the term of a facet value: "set:WoE", "house:brobnar".
func facetTerm(field, value string) string {
	if strings.ContainsAny(value, " \"") {
		value = strconv.Quote(value)
	}

	return field + ":" + value
}

// findTerm returns the top-level term of a query that equals a facet term,
// or nil. The set field accepts the code, the slug, and the name of a set,
// so a set term matches any of them.
func findTerm(x *deckindex.Index, q *query.Query, field, value string) *query.Term {
	names := []string{value}

	if field == deckindex.FieldSet {
		for _, s := range x.Sets() {
			if strings.EqualFold(s.Code, value) {
				names = []string{s.Code, s.Slug, s.Name}
			}
		}
	}

	for _, t := range topTerms(q) {
		if t.Field != field || t.Op != query.OpHas {
			continue
		}

		if slices.ContainsFunc(names, func(n string) bool {
			return query.Normalize(n) == query.Normalize(t.Value.Text)
		}) {
			return t
		}
	}

	return nil
}

// hasTerm reports whether a query has a facet term at its top level.
func hasTerm(x *deckindex.Index, src, field, value string) bool {
	q, err := x.Parse(src)
	if err != nil {
		return false
	}

	return findTerm(x, q, field, value) != nil
}

// toggleTerm removes a facet term ("set:WoE") from the top level of a query,
// or adds it when the query does not have it. The result is canonical. A
// query that does not parse gets the term at its end.
func toggleTerm(x *deckindex.Index, src, term string) string {
	field, value, ok := strings.Cut(term, ":")
	if !ok {
		return src
	}

	value = strings.Trim(value, `"`)

	q, err := x.Parse(src)
	if err != nil {
		return strings.TrimSpace(src + " " + term)
	}

	if t := findTerm(x, q, field, value); t != nil {
		return canonical(x, cut(src, []query.Span{t.Pos}))
	}

	return canonical(x, src+" "+facetTerm(field, value))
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
		src = src[:start] + " " + src[end:]
	}

	return strings.TrimSpace(src)
}
