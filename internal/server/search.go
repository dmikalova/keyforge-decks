package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"runtime/metrics"
	"strconv"
	"strings"
	"time"

	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/query"
	"github.com/dmikalova/mklv-ui/layout"
	"github.com/starfederation/datastar-go/datastar"

	"github.com/dmikalova/keyforge-decks/internal/web"
)

// The errors of a search that did not run to the end.
var (
	errBusy    = errors.New("the server is busy: try again in a moment")
	errTimeout = errors.New("the query took too long: make it narrower")
	// errReplaced is the error of a search bar search that a newer search
	// of the same page replaced (replace.go).
	errReplaced = errors.New("a newer search replaced this one")
)

// search runs a deck query in one of the search slots, within the search
// timeout. The index stops a query when its context ends, so a search
// gives its slot back soon after the timeout, a newer search of the same
// page, or the end of the request. Each search writes one log line, with
// the wait for the slot and the time of the query.
func (s *Server) search(
	ctx context.Context,
	src string,
	offset, limit int,
) (*deckindex.Result, error) {
	return s.searchWith(ctx, src, offset, limit, s.userDecks(ctx))
}

// searchWith is search with the lookup of the user terms (user:me, my.tag:,
// my.note:).
func (s *Server) searchWith(
	ctx context.Context,
	src string,
	offset, limit int,
	user deckindex.UserDecks,
) (*deckindex.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	start := s.now()

	select {
	case s.slots <- struct{}{}:
	case <-ctx.Done():
		err := stopErr(ctx, errBusy)
		s.logSearch(src, offset, nil, err, start, start, 0)

		return nil, err
	}

	ran, gc := s.now(), gcCycles()

	res, err := s.inSlot(ctx, src, offset, limit, user)
	if err != nil && ctx.Err() != nil {
		res, err = nil, stopErr(ctx, errTimeout)
	}

	s.logSearch(src, offset, res, err, start, ran, gcCycles()-gc)

	return res, err
}

// inSlot runs the query and gives the slot back.
func (s *Server) inSlot(
	ctx context.Context,
	src string,
	offset, limit int,
	user deckindex.UserDecks,
) (*deckindex.Result, error) {
	defer func() { <-s.slots }()

	return s.index().SearchFor(ctx, src, offset, limit, user)
}

// stopErr returns the error of a search whose context ended: errReplaced
// for a newer search of the page, the deadline error for the timeout, and
// the context error for a request that ended.
func stopErr(ctx context.Context, deadline error) error {
	switch {
	case errors.Is(context.Cause(ctx), errReplaced):
		return errReplaced
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return deadline
	}

	return ctx.Err()
}

// logSearch writes the log line of one search: the normalized query, the
// result count, the time from the start (ms), the time in the slot
// (run_ms), and the garbage collections in the slot (gc). Many collections
// show a heap near GOMEMLIMIT.
func (s *Server) logSearch(
	src string,
	offset int,
	res *deckindex.Result,
	err error,
	start, ran time.Time,
	gcs uint64,
) {
	q, total := src, -1
	if res != nil {
		q, total = res.Query.String(), res.Total
	}

	now := s.now()
	attrs := []any{
		"query", redact(q), "offset", offset, "total", total,
		"ms", now.Sub(start).Milliseconds(), "run_ms", now.Sub(ran).Milliseconds(), "gc", gcs,
	}

	if err != nil {
		attrs = append(attrs, "error", err.Error())
	}

	// The next pages of a search repeat its query, so only the first page
	// counts the aliases.
	if res != nil && offset == 0 && len(res.Query.Aliases) > 0 {
		attrs = append(attrs, "aliases", strings.Join(res.Query.Aliases, ","))
		s.noteAliases(res.Query.Aliases)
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
	// A 404 keeps its URL, and the words of its path are not a search of
	// the reader: no redirect and no search error count.
	notFound := layout.IsNotFound(r.Context())

	if id, ok := deckIDOf(q); ok && !notFound {
		http.Redirect(w, r, s.deckURL(id), http.StatusSeeOther)

		return
	}

	if key := r.URL.Query().Get("sort"); key != "" && !notFound {
		http.Redirect(w, r, web.SearchURL(withSort(x, q, key, s.seed())), http.StatusSeeOther)

		return
	}

	// A plain sort:random gets a new seed at each parse, so the URL takes
	// one seed and every page of the results keeps one order.
	if sortKey(x, q) == "random" && !strings.Contains(q, "random(") && !notFound {
		http.Redirect(w, r, web.SearchURL(canonical(x, q)), http.StatusSeeOther)

		return
	}

	// A query of a browse page moves to the page. ?sort= moved into the
	// query above, so only q picks what the page shows. The other params,
	// such as utm_source, go along.
	if path, ok := s.browsePath(q); ok && path != "/" && !notFound {
		rest := r.URL.Query()
		rest.Del("q")

		if len(rest) > 0 {
			path += "?" + rest.Encode()
		}

		http.Redirect(w, r, path, http.StatusMovedPermanently)

		return
	}

	if mq, ok := s.meQuery(r.Context(), q); ok && !notFound {
		http.Redirect(w, r, web.SearchURL(mq), http.StatusSeeOther)

		return
	}

	if path, ok := s.userPath(r.Context(), q); ok && !notFound {
		http.Redirect(w, r, path, http.StatusSeeOther)

		return
	}

	res, err := s.search(r.Context(), q, 0, web.FirstPageSize)
	r = r.WithContext(s.withPage(r.Context(), trackTimeout, resultIDs(res)...))
	c := s.chrome(w, r)
	shown := canonical(x, q)

	if notFound {
		// The bar shows the words of the path as they are, without "and".
		shown = q
	} else {
		s.countError(q, err)
	}

	s.render(w, r, http.StatusOK, web.SearchPage(web.SearchView{
		Chrome:  c,
		Query:   shown,
		Results: s.results(r.Context(), q, res, err, c.Lang),
		OG:      s.searchOG(q, res),
	}))
}

// results makes the results part of the page: the sidebar, and the error or
// the count and the first decks.
func (s *Server) results(
	ctx context.Context,
	src string,
	res *deckindex.Result,
	err error,
	lg web.Lang,
) web.Results {
	ctx = s.withPage(ctx, trackTimeout, resultIDs(res)...)

	if err != nil {
		c := s.controls(src, nil)
		c.Mine = s.mineFacets(ctx, src)

		return web.Results{Err: errorView(src, err), Controls: c}
	}

	q := res.Query.String()
	c := s.controls(q, res)
	c.Mine = s.mineFacets(ctx, q)

	r := web.Results{
		Total:    res.Total,
		Decks:    s.previews(ctx, q, res.Decks, lg),
		Next:     web.BatchURL(q, len(res.Decks), res.Total),
		Controls: c,
		SignIn:   s.signInHint(ctx, q),
	}
	if res.Total == 0 {
		r.FieldHint = s.index().FieldHint(res.Query)
	}

	return r
}

// previews makes the deck previews of a page of decks, with the Menagerie
// packets, the cards that the query q matches, and the tags and the note of
// the signed-in reader. A deck that a delta removed between the search and
// the read is left out.
func (s *Server) previews(
	ctx context.Context,
	q string,
	decks []deckindex.Summary,
	lg web.Lang,
) []web.DeckView {
	x := s.index()
	c := web.Chrome{Feedback: s.feedback.Enabled(), Complete: s.completions(), Lang: lg}
	out := make([]web.DeckView, 0, len(decks))
	matches := s.cardMatches(ctx, q, decks)

	for _, d := range decks {
		if v, ok := x.Deck(d.ID); ok {
			dv := web.NewDeckView(c, v, x.HouseName)
			dv.Packets = deckPackets(x, v.ID)
			dv.Twins = deckTwins(x, v.ID)
			dv.AddCardViewURLs()
			dv.MarkMatches(q, matches[d.ID])
			out = append(out, dv)
		}
	}

	s.addMarks(ctx, out)

	return out
}

// cardMatches gives the slots of the cards of each deck that the card
// conditions of q match. A failed match only leaves the cards unmarked.
func (s *Server) cardMatches(
	ctx context.Context,
	q string,
	decks []deckindex.Summary,
) map[string][]int {
	ids := make([]string, len(decks))
	for i, d := range decks {
		ids[i] = d.ID
	}

	m, err := s.index().CardMatches(ctx, q, ids)
	if err != nil {
		return nil
	}

	return m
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
	// A pasted link to a deck is not a query: Enter opens the deck.
	if _, ok := deckIDOf(q); ok {
		return &web.ErrorView{Msg: "Press Enter to go to this deck"}
	}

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

// barSignals are the Datastar signals of the search bar: the query text,
// and the page ID (web.PageSignal). A newer search with the same page ID
// stops the older one.
type barSignals struct {
	Q    string `json:"q"`
	Page string `json:"page"`
}

// The operations of the live search endpoint.
const (
	opType   = "type"
	opCommit = "commit"
	opToggle = "toggle"
	opSort   = "sort"
	opName   = "name"
	opRange  = "range"
	opCard   = "card"
	opDrop   = "drop"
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
	p := r.URL.Query()
	op := r.URL.Query().Get("op")
	q := strings.TrimSpace(sig.Q)
	keep := false

	if len(q) > maxQuery {
		q = q[:maxQuery]
	}

	ctx, done := s.replace.start(r.Context(), sig.Page)
	defer done()

	sse := datastar.NewSSE(w, r)

	switch op {
	case opCommit:
		if id, ok := deckIDOf(q); ok {
			s.send(sse.Redirect(s.deckURL(id)), "the deck redirect")

			return
		}

		q = canonical(x, q)
	case opToggle:
		q = toggleFacet(x, q, p.Get("term"))
	case opName:
		q = setName(x, q, p.Get("value"))
	case opRange:
		q = setRange(x, q, p.Get("field"), p.Get("key"), p.Get("min"), p.Get("max"))
	case opCard:
		copies, _ := strconv.Atoi(p.Get("copies"))
		q = addCard(x, q, p.Get("name"), copies)
	case opDrop:
		q = dropTerm(x, q, p.Get("term"))
	case opSort:
		q = cycleSort(x, q, p.Get("key"), s.seed())
	default: // opType
		keep = true

		// A newer keystroke replaces this request and ends ctx, so a short
		// name searches only after a longer pause. Enter runs it at once.
		if partialCard(x, q) && !pause(ctx, shortNameWait) {
			return
		}
	}

	// A committed query gets user:me as the user name, as a page load does,
	// so that its URL shows the same decks to other people. A query that
	// the person still types keeps its words.
	if !keep {
		if mq, ok := s.meQuery(ctx, q); ok {
			q = mq
		}
	}

	res, err := s.search(ctx, q, 0, web.FirstPageSize)

	// The browser stopped the request of the replaced search, so it gets
	// no events.
	if errors.Is(err, errReplaced) {
		return
	}

	if op == opCommit {
		s.countError(q, err)
	}

	if err != nil && keep {
		s.send(sse.PatchElementTempl(web.QueryError(errorLine(q, err))), "the error line")

		return
	}

	if !s.send(sse.PatchElementTempl(web.QueryError("")), "the error line") ||
		!s.send(
			sse.PatchElementTempl(web.ResultsView(s.results(ctx, q, res, err, s.lang(r)))),
			"the results",
		) {
		return
	}

	if !keep && !s.send(sse.PatchSignals([]byte(web.SignalsJSON(q))), "the signals") {
		return
	}

	// The URL gets user:me as the user name while the person types too. A
	// late type request must not put user:me back after Enter wrote the name.
	link := q
	if keep {
		if mq, ok := s.meQuery(ctx, q); ok {
			link = mq
		}
	}

	update, _ := json.Marshal(map[string]any{
		"url":   web.SearchURL(link),
		"title": web.PageTitle(link),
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
		web.Previews(s.previews(r.Context(), q, res.Decks, s.lang(r))),
		datastar.WithSelectorID("decks"),
		datastar.WithModeAppend(),
	), "a batch") {
		return
	}

	s.send(sse.PatchElementTempl(web.Sentinel(web.BatchURL(q, end, res.Total))), "the sentinel")
}

// gcCycles returns the number of garbage collections since the start.
func gcCycles() uint64 {
	s := []metrics.Sample{{Name: "/gc/cycles/total:gc-cycles"}}
	metrics.Read(s)

	if s[0].Value.Kind() != metrics.KindUint64 {
		return 0
	}

	return s[0].Value.Uint64()
}

// countError counts the parse error of a search that a person sent: a page
// load or a commit. A query half typed does not count.
func (s *Server) countError(q string, err error) {
	if qe, ok := errors.AsType[*query.Error](err); ok {
		s.qerrs.Add(redactMessage(qe.Msg, q, qe.Pos), redact(q))
	}
}
