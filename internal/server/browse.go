package server

import (
	"context"
	"net/http"
	"regexp"
	"strings"

	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/query"
	"github.com/dmikalova/keyforge-data/sets"
	"github.com/dmikalova/mklv-ui/layout"
	"github.com/dmikalova/mklv-ui/robots"

	"github.com/dmikalova/keyforge-decks/internal/web"
)

// The browse pages are fixed pages for search engines: /house/{house},
// /set/{set}, and /set/{set}/house/{house}. Each one shows the results of
// its query ("house:brobnar") and has its own title, h1 and canonical
// link. The sitemap lists them.

// browseList is the houses and the sets that have decks, and the houses of
// each set.
type browseList struct {
	houses []browseHouse
	sets   []browseSet
}

// browseHouse is a house with its deck count.
type browseHouse struct {
	slug, name string
	n          int
}

// browseSet is a set with its deck count and its houses.
type browseSet struct {
	set    sets.Set
	n      int
	houses []browseHouse
}

// browse returns the browse list. It caches the list by the deck count, as
// allFacets does: a delta that adds decks counts again. The counts come
// from the set and house bitmaps of the index, one facet count for each
// set.
func (s *Server) browse() *browseList {
	x := s.index()
	n := x.Header().Decks

	s.bmu.Lock()
	defer s.bmu.Unlock()

	if s.browsed != nil && s.browsedDecks == n {
		return s.browsed
	}

	all := s.allFacets()
	b := &browseList{houses: housesOf(all.Houses)}

	for _, c := range all.Sets {
		st, ok := setOfCode(x, c.Value)
		if !ok {
			continue
		}

		res, err := x.Search(context.Background(), facetTerm(deckindex.FieldSet, st.Code), 0, 0)
		if err != nil {
			continue
		}

		b.sets = append(b.sets, browseSet{set: st, n: c.N, houses: housesOf(res.Houses)})
	}

	s.browsed, s.browsedDecks = b, n

	return b
}

func housesOf(counts []deckindex.Count) []browseHouse {
	out := make([]browseHouse, 0, len(counts))

	for _, c := range counts {
		if c.Value != "" && c.N > 0 {
			out = append(out, browseHouse{slug: c.Value, name: c.Label, n: c.N})
		}
	}

	return out
}

func setOfCode(x *deckindex.Index, code string) (sets.Set, bool) {
	for _, st := range x.Sets() {
		if st.Code == code {
			return st, true
		}
	}

	return sets.Set{}, false
}

// findHouse returns the house of a path value: the slug, the name, or any
// case or punctuation of them ("Star-Alliance").
func findHouse(hs []browseHouse, v string) (browseHouse, bool) {
	want := query.Normalize(v)

	for _, h := range hs {
		if query.Normalize(h.slug) == want || query.Normalize(h.name) == want {
			return h, true
		}
	}

	return browseHouse{}, false
}

// findSet returns the set of a path value: the slug, the code, the name, or
// any case or punctuation of them ("WoE", "winds-of-exchange").
func (b *browseList) findSet(v string) (browseSet, bool) {
	want := query.Normalize(v)

	for _, st := range b.sets {
		if query.Normalize(st.set.Slug) == want || query.Normalize(st.set.Code) == want ||
			query.Normalize(st.set.Name) == want {
			return st, true
		}
	}

	return browseSet{}, false
}

// browseQuery returns the query of a browse page. A nil set or house
// leaves that term out.
func browseQuery(x *deckindex.Index, st *browseSet, h *browseHouse) string {
	var terms []string

	if st != nil {
		terms = append(terms, facetTerm(deckindex.FieldSet, st.set.Code))
	}

	if h != nil {
		terms = append(terms, facetTerm(deckindex.FieldHouse, h.slug))
	}

	return canonical(x, strings.Join(terms, " "))
}

// browsePath returns the browse page of a query that is only one set term,
// one house term, or both: "set:woe house:brobnar" gives
// /set/windsofexchange/house/brobnar. The empty query gives the home page.
// The search page of such a query moves to the page.
func (s *Server) browsePath(src string) (string, bool) {
	b, ok := s.browseOf(src)

	return b.path, ok
}

// browseLink returns the browse page of a query for a link, as browsePath
// does, but only a page for an index: a thin page of a house in a set gets
// the lazy search link.
func (s *Server) browseLink(src string) (string, bool) {
	b, ok := s.browseOf(src)

	return b.path, ok && !b.thin
}

// browseTarget is the browse page of a query: its path, its heading, and
// whether it is thin (see thinDecks). The home page has no heading.
type browseTarget struct {
	path, heading string
	thin          bool
}

// browseOf returns the browse page of a query, and false if the query has
// none.
func (s *Server) browseOf(src string) (browseTarget, bool) {
	x := s.index()

	q, err := x.Parse(src)
	if err != nil || len(q.Directives) > 0 {
		return browseTarget{}, false
	}

	var setV, houseV string

	for _, n := range topNodes(q) {
		t, ok := n.(*query.Term)
		if !ok || t.Op != query.OpHas || t.Key != "" {
			return browseTarget{}, false
		}

		switch {
		case t.Field == deckindex.FieldSet && setV == "":
			setV = t.Value.Text
		case t.Field == deckindex.FieldHouse && houseV == "":
			houseV = t.Value.Text
		default:
			return browseTarget{}, false
		}
	}

	if setV == "" && houseV == "" {
		return browseTarget{path: "/"}, true
	}

	b := s.browse()
	hs := b.houses

	var st browseSet

	if setV != "" {
		var ok bool
		if st, ok = b.findSet(setV); !ok {
			return browseTarget{}, false
		}

		hs = st.houses
	}

	if houseV == "" {
		v := web.BrowseView{Set: st.set.Name}

		return browseTarget{path: web.SetURL(st.set.Slug), heading: v.Heading()}, true
	}

	h, ok := findHouse(hs, houseV)
	if !ok {
		return browseTarget{}, false
	}

	if setV == "" {
		v := web.BrowseView{House: h.name}

		return browseTarget{path: web.HouseURL(h.slug), heading: v.Heading()}, true
	}

	v := web.BrowseView{Set: st.set.Name, House: h.name}

	return browseTarget{
		path:    web.SetHouseURL(st.set.Slug, h.slug),
		heading: v.Heading(),
		thin:    h.thin(),
	}, true
}

// thinDecks is the limit of a thin page of a house in a set. A page with
// thinDecks decks or fewer is thin: it serves with a noindex, the sitemap
// leaves it out, and the sidebar links to the search page instead. The
// house pages and the set pages are never thin.
const thinDecks = 100

// thin reports whether the page of a house in a set, with h the house of
// the set, is thin.
func (h browseHouse) thin() bool { return h.n <= thinDecks }

func (s *Server) housePage(w http.ResponseWriter, r *http.Request) {
	h, ok := findHouse(s.browse().houses, r.PathValue("house"))
	if !ok {
		s.notFoundWith(w, r, layout.PathWords(r.PathValue("house")))

		return
	}

	s.browsePage(w, r, nil, &h)
}

func (s *Server) setPage(w http.ResponseWriter, r *http.Request) {
	st, ok := s.browse().findSet(r.PathValue("set"))
	if !ok {
		s.notFoundWith(w, r, layout.PathWords(r.PathValue("set")))

		return
	}

	s.browsePage(w, r, &st, nil)
}

func (s *Server) setHousePage(w http.ResponseWriter, r *http.Request) {
	st, ok := s.browse().findSet(r.PathValue("set"))
	if !ok {
		s.notFoundWith(w, r, layout.PathWords(r.PathValue("set")+" "+r.PathValue("house")))

		return
	}

	h, ok := findHouse(st.houses, r.PathValue("house"))
	if !ok {
		s.notFoundWith(w, r, layout.PathWords(r.PathValue("set")+" "+r.PathValue("house")))

		return
	}

	s.browsePage(w, r, &st, &h)
}

// browsePage serves a browse page. A path in another form (a set code, a
// capital letter) moves to the canonical path with a 301.
func (s *Server) browsePage(w http.ResponseWriter, r *http.Request, st *browseSet, h *browseHouse) {
	var v web.BrowseView

	switch {
	case st != nil && h != nil:
		v.Path = web.SetHouseURL(st.set.Slug, h.slug)
		v.Set, v.SetCode, v.House, v.Total = st.set.Name, st.set.Code, h.name, h.n
		v.NoIndex = h.thin()
	case st != nil:
		v.Path = web.SetURL(st.set.Slug)
		v.Set, v.SetCode, v.Total = st.set.Name, st.set.Code, st.n
	default:
		v.Path = web.HouseURL(h.slug)
		v.House, v.Total = h.name, h.n
	}

	if r.URL.Path != v.Path {
		target := v.Path
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}

		http.Redirect(w, r, target, http.StatusMovedPermanently)

		return
	}

	if st != nil {
		v.SetPath = web.SetURL(st.set.Slug)
	}

	q := browseQuery(s.index(), st, h)
	res, err := s.search(r.Context(), q, 0, web.FirstPageSize)

	r = r.WithContext(s.withPage(r.Context(), trackTimeout, resultIDs(res)...))
	v.Chrome = s.chrome(w, r)
	v.Query = q
	v.Results = s.results(r.Context(), q, res, err, v.Lang)

	if err == nil {
		v.OG = s.searchOG(q, res)
	}

	if err == nil {
		v.Total = res.Total
	}

	// A thin page keeps its canonical, as a search page does, and gets the
	// noindex of the robots tag too.
	if v.NoIndex {
		w.Header().Set("X-Robots-Tag", robots.TagNoIndex)
	}

	s.render(w, r, http.StatusOK, web.BrowsePage(v))
}

// userMe is a user:me term, with the text before it and after it. For a
// person who shares their decks, it finds the same decks as user:<name>. The
// term is:mine stays as it is.
var userMe = regexp.MustCompile(`(?i)(^|[\s(])(-?)user:me($|[\s)])`)

// meQuery returns a query with user:me as user:<name> of the signed-in
// person, so that its link shows the same decks to other people. Only a
// person who shares their decks gets it: for others, user:<name> is empty.
func (s *Server) meQuery(ctx context.Context, src string) (string, bool) {
	u := person(ctx)
	if !s.trackOn() || u == nil || u.Username == "" || !userMe.MatchString(src) {
		return "", false
	}

	ctx, cancel := context.WithTimeout(ctx, trackTimeout)
	defer cancel()

	id, _, ok, err := s.track.store.Shared(ctx, u.Username)
	if err != nil || !ok || id != u.ID {
		return "", false
	}

	// The match takes the space after a term, so a term right after it
	// needs a second pass.
	out := src
	for userMe.MatchString(out) {
		out = userMe.ReplaceAllString(out, "${1}${2}user:"+u.Username+"${3}")
	}

	return out, true
}

// userPath returns the profile page of a query that is only user:<name>,
// for a person who shares their decks. The page shows the same decks under
// the user name. Any other user: search stays, with its message.
func (s *Server) userPath(ctx context.Context, src string) (string, bool) {
	if !s.trackOn() {
		return "", false
	}

	q, err := s.index().Parse(src)
	if err != nil || len(q.Directives) > 0 {
		return "", false
	}

	nodes := topNodes(q)
	if len(nodes) != 1 {
		return "", false
	}

	t, ok := nodes[0].(*query.Term)
	if !ok || t.Field != deckindex.FieldUser || t.Op != query.OpHas || t.Key != "" ||
		strings.EqualFold(t.Value.Text, "me") {
		return "", false
	}

	ctx, cancel := context.WithTimeout(ctx, trackTimeout)
	defer cancel()

	_, p, ok, err := s.track.store.Shared(ctx, t.Value.Text)
	if err != nil || !ok {
		return "", false
	}

	return web.ProfileURL(p.Username), true
}
