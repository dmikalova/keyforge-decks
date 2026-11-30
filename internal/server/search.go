package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/query"
	"github.com/starfederation/datastar-go/datastar"

	"github.com/dmikalova/keyforge-decks/internal/web"
)

// The errors of a search that did not run to the end.
var (
	errBusy    = errors.New("the server is busy: try again in a moment")
	errTimeout = errors.New("the query took too long: make it narrower")
)

// search runs a deck query in one of the search slots, within the search
// timeout. The index does not stop a query that runs, so a slow query keeps
// its slot until it ends, and the semaphore still bounds the CPU. Each
// search writes one log line.
func (s *Server) search(
	ctx context.Context,
	src string,
	offset, limit int,
) (*deckindex.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	start := s.now()

	select {
	case s.slots <- struct{}{}:
	case <-ctx.Done():
		s.logSearch(src, offset, nil, errBusy, start)

		return nil, errBusy
	}

	type out struct {
		res *deckindex.Result
		err error
	}

	done := make(chan out, 1)

	go func() {
		defer func() { <-s.slots }()

		res, err := s.index().Search(ctx, src, offset, limit)
		done <- out{res, err}
	}()

	select {
	case o := <-done:
		s.logSearch(src, offset, o.res, o.err, start)

		return o.res, o.err
	case <-ctx.Done():
		s.logSearch(src, offset, nil, errTimeout, start)

		return nil, errTimeout
	}
}

// logSearch writes the log line of one search: the normalized query, the
// result count, and the time.
func (s *Server) logSearch(
	src string,
	offset int,
	res *deckindex.Result,
	err error,
	start time.Time,
) {
	q, total := src, -1
	if res != nil {
		q, total = res.Query.String(), res.Total
	}

	attrs := []any{
		"query", q, "offset", offset, "total", total, "ms", s.now().Sub(start).Milliseconds(),
	}

	if err != nil {
		attrs = append(attrs, "error", err.Error())
	}

	s.log.Info("search", attrs...)
}

func queryOf(r *http.Request) string {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(q) > maxQuery {
		q = q[:maxQuery]
	}

	return q
}

// searchPage renders the search page with the first batch. A deck ID or a
// deck link opens the deck, and ?sort= (the sort select without
// JavaScript) moves into the query.
func (s *Server) searchPage(w http.ResponseWriter, r *http.Request) {
	q := queryOf(r)
	x := s.index()

	if id, ok := deckIDOf(q); ok {
		http.Redirect(w, r, web.DeckURL(id), http.StatusSeeOther)

		return
	}

	if key := r.URL.Query().Get("sort"); key != "" {
		http.Redirect(w, r, web.SearchURL(withSort(x, q, key, s.seed())), http.StatusSeeOther)

		return
	}

	res, err := s.search(r.Context(), q, 0, web.BatchSize)

	s.render(w, r, http.StatusOK, web.SearchPage(web.SearchView{
		Chrome:  s.chrome(),
		Query:   canonical(x, q),
		Results: s.results(q, res, err),
		Syntax:  web.NewSyntax(x.Schema()),
	}))
}

// results makes the results part of the page: the error, or the count, the
// facets, the sort, and the first rows.
func (s *Server) results(src string, res *deckindex.Result, err error) web.Results {
	if err != nil {
		return web.Results{Err: errorView(src, err)}
	}

	x := s.index()
	q := res.Query.String()

	out := web.Results{
		Total: res.Total,
		Rows:  web.NewRows(res.Decks, x.HouseName),
		Next:  web.BatchURL(q, len(res.Decks), res.Total),
		Sorts: web.NewSorts(x.SortKeys(), sortKey(x, q)),
	}

	for _, c := range res.Sets {
		out.Sets = append(
			out.Sets,
			s.chip(q, deckindex.FieldSet, c, web.SetIcon(setSlug(x, c.Value), c.Label)),
		)
	}

	for _, c := range res.Houses {
		out.Houses = append(
			out.Houses,
			s.chip(q, deckindex.FieldHouse, c, web.HouseIcon(c.Value, c.Label)),
		)
	}

	return out
}

// chip makes the chip of a facet value.
func (s *Server) chip(q, field string, c deckindex.Count, icon web.Icon) web.Chip {
	x := s.index()
	term := facetTerm(field, c.Value)

	return web.Chip{
		Term:   term,
		URL:    web.SearchURL(toggleTerm(x, q, term)),
		Label:  c.Label,
		N:      c.N,
		Active: hasTerm(x, q, field, c.Value),
		Icon:   icon,
	}
}

// setSlug returns the slug of a set code.
func setSlug(x *deckindex.Index, code string) string {
	for _, st := range x.Sets() {
		if st.Code == code {
			return st.Slug
		}
	}

	return ""
}

// errorView splits the query at a parse error.
func errorView(q string, err error) *web.ErrorView {
	var qe *query.Error
	if !errors.As(err, &qe) {
		return &web.ErrorView{Msg: capitalize(err.Error())}
	}

	start := min(max(qe.Pos.Start, 0), len(q))
	end := min(max(qe.Pos.End, start), len(q))

	return &web.ErrorView{
		Msg:     capitalize(qe.Msg),
		Suggest: qe.Suggest,
		Before:  q[:start],
		At:      q[start:end],
		After:   q[end:],
	}
}

// errorLine is the short error text under the search bar.
func errorLine(q string, err error) string {
	ev := errorView(q, err)
	msg := ev.Msg

	if ev.Suggest != "" {
		msg += ". Did you mean " + ev.Suggest + "?"
	}

	return msg
}

func capitalize(s string) string {
	if s == "" {
		return s
	}

	return strings.ToUpper(s[:1]) + s[1:]
}

// barSignals are the Datastar signals of the search bar: the query text.
type barSignals struct {
	Q string `json:"q"`
}

// The operations of the live search endpoint.
const (
	opType   = "type"
	opCommit = "commit"
	opToggle = "toggle"
	opSort   = "sort"
)

// live runs one search bar operation and sends the new results and URL.
// While the user types, the bar keeps its text, and a query with an error
// only shows the error line, so the results do not flash.
func (s *Server) live(w http.ResponseWriter, r *http.Request) {
	var sig barSignals
	if err := datastar.ReadSignals(r, &sig); err != nil {
		http.Error(w, "bad signals", http.StatusBadRequest)

		return
	}

	x := s.index()
	op := r.URL.Query().Get("op")
	q := strings.TrimSpace(sig.Q)
	keep := false

	if len(q) > maxQuery {
		q = q[:maxQuery]
	}

	sse := datastar.NewSSE(w, r)

	switch op {
	case opCommit:
		if id, ok := deckIDOf(q); ok {
			s.send(sse.Redirect(web.DeckURL(id)), "the deck redirect")

			return
		}

		q = canonical(x, q)
	case opToggle:
		q = toggleTerm(x, q, r.URL.Query().Get("term"))
	case opSort:
		q = withSort(x, q, r.URL.Query().Get("key"), s.seed())
	default: // opType
		keep = true
	}

	res, err := s.search(r.Context(), q, 0, web.BatchSize)

	if err != nil && keep {
		s.send(sse.PatchElementTempl(web.QueryError(errorLine(q, err))), "the error line")

		return
	}

	if !s.send(sse.PatchElementTempl(web.QueryError("")), "the error line") ||
		!s.send(sse.PatchElementTempl(web.ResultsView(s.results(q, res, err))), "the results") {
		return
	}

	if !keep && !s.send(sse.PatchSignals([]byte(web.SignalsJSON(q))), "the signals") {
		return
	}

	update, _ := json.Marshal(map[string]any{
		"url":   web.SearchURL(q),
		"title": web.PageTitle(q),
		"push":  !keep,
	})
	s.send(sse.ExecuteScript("window.kfdecks && kfdecks.update("+string(update)+")"), "the URL")
}

// send logs a failed event and reports whether it went out.
func (s *Server) send(err error, what string) bool {
	if err != nil {
		s.log.Warn("send "+what, "error", err)

		return false
	}

	return true
}

// batch sends the batch at the offset: it appends the rows to the list and
// replaces the sentinel.
func (s *Server) batch(w http.ResponseWriter, r *http.Request) {
	q := queryOf(r)

	offset, err := strconv.Atoi(r.URL.Query().Get("offset"))
	if err != nil || offset < 0 {
		http.Error(w, "bad offset", http.StatusBadRequest)

		return
	}

	res, err := s.search(r.Context(), q, offset, web.BatchSize)
	if err != nil {
		http.Error(w, "bad query", http.StatusBadRequest)

		return
	}

	end := offset + len(res.Decks)
	sse := datastar.NewSSE(w, r)

	if !s.send(sse.PatchElementTempl(
		web.Rows(web.NewRows(res.Decks, s.index().HouseName)),
		datastar.WithSelectorID("rows"),
		datastar.WithModeAppend(),
	), "a batch") {
		return
	}

	s.send(sse.PatchElementTempl(web.Sentinel(web.BatchURL(q, end, res.Total))), "the sentinel")
}
