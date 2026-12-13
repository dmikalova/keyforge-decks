package server

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/query"

	"github.com/dmikalova/keyforge-decks/internal/web"
)

// The sidebar writes the query and reads it back (gallery ADR 0001): each
// control edits the top-level terms of its field, and the server renders
// the controls from the parsed query. A term that no control shows stays in
// the text.

// The states of a facet value in a query.
const (
	stateNone = iota
	stateActive
	stateExcluded
)

// topNodes returns the nodes at the top level of a query: the children of
// the root AND, or the root.
func topNodes(q *query.Query) []query.Node {
	switch n := q.Root.(type) {
	case nil:
		return nil
	case *query.And:
		return n.Children
	default:
		return []query.Node{n}
	}
}

// facetState returns how a query uses a facet value at its top level, the
// span of the term that uses it, and for a value in a group the query text
// without the value. A value in a comma list or in an OR group of one field
// ("house:mars or house:dis") is in use too: its node goes, and the rest of
// the group stays.
func facetState(x *deckindex.Index, q *query.Query, field, value string) (int, query.Span, string) {
	match := matcher(x, field, value)

	for i, n := range topNodes(q) {
		state, node := stateActive, n
		if not, ok := n.(*query.Not); ok {
			state, node = stateExcluded, not.Child
		}

		switch t := node.(type) {
		case *query.Term:
			if match(t) {
				return state, n.Span(), ""
			}
		case *query.Or:
			if !t.List && !oneField(t) {
				continue
			}

			for j, c := range t.Children {
				if ct, ok := c.(*query.Term); ok && match(ct) {
					return state, n.Span(), withoutChild(q, i, t, j, state == stateExcluded)
				}
			}
		}
	}

	return stateNone, query.Span{}, ""
}

// oneField reports whether each child of an OR group is a term of one field.
// Such a group is a list of values, as a comma list is.
func oneField(or *query.Or) bool {
	field := ""

	for _, c := range or.Children {
		t, ok := c.(*query.Term)
		if !ok || field != "" && t.Field != field {
			return false
		}

		field = t.Field
	}

	return field != ""
}

// withoutChild returns the text of the query with the OR group at top node
// i without its child j: the group of the other children, or the one child
// left. neg keeps the negation of the group. It does not change q.
func withoutChild(q *query.Query, i int, or *query.Or, j int, neg bool) string {
	kids := slices.Delete(slices.Clone(or.Children), j, j+1)

	var rest query.Node = &query.Or{Children: kids, List: or.List}
	if len(kids) == 1 {
		rest = kids[0]
	}

	if neg {
		rest = &query.Not{Child: rest}
	}

	out := *q

	if and, ok := q.Root.(*query.And); ok {
		nodes := slices.Clone(and.Children)
		nodes[i] = rest
		out.Root = &query.And{Children: nodes}
	} else {
		out.Root = rest
	}

	return out.String()
}

// matcher returns a test of a term against a facet value. The set field
// accepts the code, the slug, and the name of a set; the house field the
// slug and the name of a house.
func matcher(x *deckindex.Index, field, value string) func(*query.Term) bool {
	names := []string{value}

	switch field {
	case deckindex.FieldSet:
		for _, s := range x.Sets() {
			if strings.EqualFold(s.Code, value) || strings.EqualFold(s.Slug, value) {
				names = []string{s.Code, s.Slug, s.Name}
			}
		}
	case deckindex.FieldHouse:
		names = append(names, x.HouseName(value))
	}

	return func(t *query.Term) bool {
		if t.Field != field || t.Op != query.OpHas {
			return false
		}

		return slices.ContainsFunc(names, func(n string) bool {
			return query.Normalize(n) == query.Normalize(t.Value.Text)
		})
	}
}

// toggleFacet edits a facet value in a query, as the gallery facets do. A
// term ("set:WoE") removes the value when the query has it or excludes it,
// and adds it otherwise. A negated term ("-set:WoE") removes an exclusion,
// and turns a filter or nothing into an exclusion. The result is canonical.
// A query that does not parse gets the term at its end.
func toggleFacet(x *deckindex.Index, src, term string) string {
	neg := strings.HasPrefix(term, "-")
	field, value, ok := strings.Cut(strings.TrimPrefix(term, "-"), ":")

	if !ok {
		return src
	}

	value = strings.Trim(value, `"`)

	q, err := x.Parse(src)
	if err != nil {
		return strings.TrimSpace(src + " " + term)
	}

	state, span, rest := facetState(x, q, field, value)

	switch {
	case rest != "":
		src = rest
	case state != stateNone:
		src = cut(src, []query.Span{span})
	}

	// A click on a used value removes it. Only a negated click on a filter
	// turns it into an exclusion.
	if state == stateExcluded || state == stateActive && !neg {
		return canonical(x, src)
	}

	prefix := ""
	if neg {
		prefix = "-"
	}

	return canonical(x, src+" "+prefix+facetTerm(field, value))
}

// toggleTerm is toggleFacet for a term without a negation.
func toggleTerm(x *deckindex.Index, src, term string) string {
	return toggleFacet(x, src, strings.TrimPrefix(term, "-"))
}

// hasTerm reports whether a query filters on a facet value at its top level.
func hasTerm(x *deckindex.Index, src, field, value string) bool {
	q, err := x.Parse(src)
	if err != nil {
		return false
	}

	state, _, _ := facetState(x, q, field, value)

	return state == stateActive
}

// spansOf returns the spans of the top-level terms of a field (and key),
// with their negations.
func spansOf(q *query.Query, field, key string) []query.Span {
	var out []query.Span

	for _, n := range topNodes(q) {
		t := n
		if not, ok := n.(*query.Not); ok {
			t = not.Child
		}

		if term, ok := t.(*query.Term); ok && rangeTerm(term, field, key) {
			out = append(out, n.Span())
		}

		if _, ok := flagSub(t, field, key); ok {
			out = append(out, n.Span())
		}
	}

	return out
}

// setName replaces the name terms of a query with one term for the text.
func setName(x *deckindex.Index, src, name string) string {
	q, err := x.Parse(src)
	if err != nil {
		return src
	}

	out := cut(src, spansOf(q, deckindex.FieldName, ""))
	if name = strings.TrimSpace(name); name != "" {
		out += " " + facetTerm(deckindex.FieldName, strings.ReplaceAll(name, `"`, ""))
	}

	return canonical(x, out)
}

// setRange replaces the terms of a number field (or a keyed field and key,
// as type:creature) with the bounds lo and hi. An empty bound is open.
func setRange(x *deckindex.Index, src, field, key, lo, hi string) string {
	if !slices.ContainsFunc(web.RangeFields, func(f web.RangeField) bool {
		return f.Field == field && f.Key == key
	}) {
		return src
	}

	q, err := x.Parse(src)
	if err != nil {
		return src
	}

	name := field
	if key != "" {
		name += ":" + key
	}

	out := cut(src, spansOf(q, field, key))
	lo, hi = bound(lo), bound(hi)

	switch {
	case lo != "" && hi != "":
		out += " " + name + ":" + lo + ".." + hi
	case lo != "":
		out += " " + name + ">=" + lo
	case hi != "":
		out += " " + name + "<=" + hi
	}

	return canonical(x, out)
}

// rangeTerm reports whether a term bounds the number field (and key) of a
// range. A plain counted flag, is:maverick, is the bound "1 or more".
func rangeTerm(t *query.Term, field, key string) bool {
	return t.Field == field && t.Key == key || plainFlag(t, field, key)
}

// plainFlag reports whether t is the flag key of the flag field without a
// count: is:maverick.
func plainFlag(t *query.Term, field, key string) bool {
	return field == query.FlagField && key != "" && t.Field == field && t.Key == "" &&
		t.Op == query.OpHas && query.Normalize(t.Value.Text) == key
}

// flagSub returns n as the count of a counted flag: card(is:maverick)>=2.
func flagSub(n query.Node, field, key string) (*query.Sub, bool) {
	sub, ok := n.(*query.Sub)
	if !ok || sub.Op == "" || sub.Field != deckindex.FieldCard {
		return nil, false
	}

	t, ok := sub.Child.(*query.Term)
	if !ok || !plainFlag(t, field, key) {
		return nil, false
	}

	return sub, true
}

// bound returns a number bound, or "" for an empty or bad one.
func bound(s string) string {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 0 {
		return ""
	}

	return strconv.Itoa(n)
}

// rangeOf reads the bounds of a range field from a query.
func rangeOf(q *query.Query, field, key string) (string, string) {
	lo, hi := "", ""

	for _, n := range topNodes(q) {
		if sub, ok := flagSub(n, field, key); ok {
			lo, hi = bounds(sub.Op, sub.Count, lo, hi)

			continue
		}

		if not, ok := n.(*query.Not); ok {
			if t, ok := not.Child.(*query.Term); ok && plainFlag(t, field, key) {
				hi = "0"
			}

			continue
		}

		t, ok := n.(*query.Term)
		if !ok || !rangeTerm(t, field, key) || t.Value.X {
			continue
		}

		if plainFlag(t, field, key) {
			lo = "1"

			continue
		}

		if t.Value.Range {
			lo, hi = strconv.Itoa(t.Value.Num), strconv.Itoa(t.Value.Hi)

			continue
		}

		lo, hi = bounds(t.Op, t.Value.Num, lo, hi)
	}

	return lo, hi
}

// bounds applies one comparison to the bounds of a range.
func bounds(op query.Op, v int, lo, hi string) (string, string) {
	switch op {
	case query.OpGe:
		lo = strconv.Itoa(v)
	case query.OpGt:
		lo = strconv.Itoa(v + 1)
	case query.OpLe:
		hi = strconv.Itoa(v)
	case query.OpLt:
		hi = strconv.Itoa(max(v-1, 0))
	case query.OpHas, query.OpEq:
		lo, hi = strconv.Itoa(v), strconv.Itoa(v)
	}

	return lo, hi
}

// addCard adds a card subquery for a card name: card("name"), or
// card("name")>=n for more copies.
func addCard(x *deckindex.Index, src, name string, copies int) string {
	name = strings.TrimSpace(strings.ReplaceAll(name, `"`, ""))
	if name == "" {
		return src
	}

	term := deckindex.FieldCard + "(" + strconv.Quote(name) + ")"
	if copies > 1 {
		term += ">=" + strconv.Itoa(copies)
	}

	return canonical(x, src+" "+term)
}

// dropTerm removes the top-level nodes whose canonical form is the
// canonical form of term.
func dropTerm(x *deckindex.Index, src, term string) string {
	want := canonical(x, term)

	q, err := x.Parse(src)
	if err != nil {
		return src
	}

	var spans []query.Span

	for _, n := range topNodes(q) {
		sp := n.Span()
		if canonical(x, src[sp.Start:sp.End]) == want {
			spans = append(spans, sp)
		}
	}

	return canonical(x, cut(src, spans))
}

// withOrder sets the order directive of a query: asc, desc, or "" for the
// default of the sort.
func withOrder(x *deckindex.Index, src, order string) string {
	q, err := x.Parse(src)
	if err != nil {
		return src
	}

	var spans []query.Span

	for _, d := range q.Directives {
		if d.Name == deckindex.DirOrder {
			spans = append(spans, d.Pos)
		}
	}

	out := cut(src, spans)
	if order == "asc" || order == "desc" {
		out += " " + deckindex.DirOrder + ":" + order
	}

	return canonical(x, out)
}

// controls makes the sidebar of a query. sets and houses count the decks of
// the result; all lists every value of the index.
func (s *Server) controls(src string, res *deckindex.Result) web.Controls {
	x := s.index()
	q, err := x.Parse(src)

	c := web.Controls{
		Sorts:    web.NewSortChips(x.SortKeys(), "", "", nil),
		Complete: s.completions().Cards,
	}
	if err != nil {
		c.Disabled = true

		return c
	}

	sortKeyOf, _ := q.Directive(deckindex.DirSort)
	order, _ := q.Directive(deckindex.DirOrder)
	seed := s.seed()
	c.Sorts = web.NewSortChips(x.SortKeys(), sortKeyOf, order, func(k string) string {
		return web.SearchURL(cycleSort(x, src, k, seed))
	})

	for _, n := range topNodes(q) {
		switch t := n.(type) {
		case *query.Term:
			if t.Field == deckindex.FieldName {
				c.Name = strings.TrimSpace(c.Name + " " + t.Value.Text)
			}
		case *query.Sub:
			if t.Field == deckindex.FieldCard {
				sp := t.Span()
				c.Cards = append(c.Cards, canonical(x, src[sp.Start:sp.End]))
			}
		}
	}

	counts := map[string]int{}
	if res != nil {
		for _, v := range res.Sets {
			counts["set:"+v.Value] = v.N
		}

		for _, v := range res.Houses {
			counts["house:"+v.Value] = v.N
		}
	}

	all := s.allFacets()

	for _, v := range all.Sets {
		c.Sets = append(c.Sets, s.facet(q, deckindex.FieldSet, v, counts,
			web.SetIcon(setSlug(x, v.Value), v.Label)))
	}

	for _, v := range all.Houses {
		c.Houses = append(c.Houses, s.facet(q, deckindex.FieldHouse, v, counts,
			web.HouseIcon(v.Value, v.Label)))
	}

	for _, f := range web.FlagFields {
		state, _, _ := facetState(x, q, f.Field, f.Value)
		c.Flags = append(c.Flags, web.Facet{
			Term: f.Term(), Label: f.Label, N: -1,
			Active: state == stateActive, Excluded: state == stateExcluded,
			URL: web.SearchURL(toggleFacet(x, src, f.Term())),
		})
	}

	for _, f := range web.RangeFields {
		lo, hi := rangeOf(q, f.Field, f.Key)
		c.Ranges = append(c.Ranges, web.Range{RangeField: f, Min: lo, Max: hi})
	}

	return c
}

// facet makes the sidebar row of a set or a house.
func (s *Server) facet(
	q *query.Query,
	field string,
	v deckindex.Count,
	counts map[string]int,
	icon web.Icon,
) web.Facet {
	x := s.index()
	term := facetTerm(field, v.Value)
	state, _, _ := facetState(x, q, field, v.Value)
	next := toggleFacet(x, q.Source, term)

	// A value that leads to a browse page links to the page, so a crawler
	// finds the pages from the home page. A thin page gets the search link.
	link, browse := s.browseLink(next)
	if !browse {
		link = web.SearchURL(next)
	}

	return web.Facet{
		Term:     term,
		URL:      link,
		Browse:   browse,
		Label:    v.Label,
		N:        counts[field+":"+v.Value],
		Active:   state == stateActive,
		Excluded: state == stateExcluded,
		Icon:     icon,
	}
}

// allFacets returns the sets and the houses of every deck. It caches them
// by the deck count, so a delta that adds decks counts again.
func (s *Server) allFacets() *deckindex.Result {
	n := s.index().Header().Decks

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.all != nil && s.allDecks == n {
		return s.all
	}

	res, err := s.index().Search(context.Background(), "", 0, 0)
	if err != nil {
		return &deckindex.Result{}
	}

	s.all, s.allDecks = res, n

	return res
}
