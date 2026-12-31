package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/dmikalova/keyforge-data/deckdb"
	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/mklv-ui/layout"
	"github.com/starfederation/datastar-go/datastar"

	"github.com/dmikalova/keyforge-decks/internal/cards"
	"github.com/dmikalova/keyforge-decks/internal/web"
)

const (
	// queueTimeout bounds one call to the refresh queue.
	queueTimeout = 3 * time.Second
	// pollApplyAge is the delta age that a status poll accepts. A poll
	// waits for one deck, so it applies the delta more often than a page.
	pollApplyAge = 5 * time.Second
	// maxWait is how long the hourglass polls before it gives up.
	maxWait = 15 * time.Minute
	// maxRetries is the most tries of a request that the database did not
	// take. The waits between them add up to about 15 minutes.
	maxRetries = 20
	// firstRetry and lastRetry bound the wait between two tries, in seconds.
	firstRetry = 3
	lastRetry  = 60
)

// deckTwins returns the other decks of the twin pair of a deck.
func deckTwins(x *deckindex.Index, id string) []web.TwinDeck {
	var out []web.TwinDeck
	for _, t := range x.Twins(id) {
		out = append(out, web.TwinDeck{ID: t.ID, Name: t.Name})
	}

	return out
}

// deckPackets returns the Menagerie packets of a deck from the index
// (deckindex.Index.SetPackets), so the pages show what packet: finds.
func deckPackets(x *deckindex.Index, id string) []cards.Packet {
	var out []cards.Packet

	for _, p := range x.DeckPackets(id) {
		out = append(out, cards.Packet{Name: p.Name, Description: p.Description})
	}

	return out
}

// deckID returns the canonical deck ID of the path, and false for a path
// that is not a deck ID.
func deckID(r *http.Request) (string, bool) {
	id, ok := deckindex.ParseID(r.PathValue("id"))
	if !ok {
		return "", false
	}

	return deckindex.FormatID(id), true
}

// deckURL returns the path of a deck page, with the slug of the deck name
// if the index has the deck.
func (s *Server) deckURL(id string) string {
	if d, ok := s.index().Deck(id); ok {
		return web.DeckURL(id, d.Name)
	}

	return web.DeckURL(id, "")
}

// deckPage renders a deck, or the page of a deck that the index does not
// have. The path is the deck ID and the slug of the deck name. A path in
// another form (an ID in another form, no slug, a wrong slug) moves to the
// canonical path with a 301. The page has no cache headers, so a 301 does
// not keep an old page.
func (s *Server) deckPage(w http.ResponseWriter, r *http.Request) {
	s.deckPageOf(w, r, r.PathValue("slug"))
}

// deckPageOf renders the deck page of the path ID with the slug of the
// path.
func (s *Server) deckPageOf(w http.ResponseWriter, r *http.Request, slug string) {
	id, ok := deckID(r)
	if !ok {
		// A path that is not a deck ID is likely a deck name.
		s.notFoundWith(w, r, layout.PathWords(r.PathValue("id")+" "+slug))

		return
	}

	d, ok := s.index().Deck(id)
	if !ok {
		if id != r.PathValue("id") || slug != "" {
			http.Redirect(w, r, web.DeckURL(id, ""), http.StatusMovedPermanently)

			return
		}

		s.missingPage(w, r, id)

		return
	}

	if want := web.DeckURL(id, d.Name); r.URL.Path != want {
		http.Redirect(w, r, want, http.StatusMovedPermanently)

		return
	}

	x := s.index()
	ds := s.cards.Data()

	r = r.WithContext(s.withPage(r.Context(), pageTrackWait, id))

	v := web.NewDeckView(s.chrome(w, r), d, x.HouseName)
	v.Packets = deckPackets(x, d.ID)
	v.Twins = deckTwins(x, d.ID)
	v.Linked = r.URL.Query().Get("card")

	if q := r.URL.Query().Get("q"); q != "" {
		m, err := x.CardMatches(r.Context(), q, []string{id})
		if err == nil {
			v.MarkMatches(q, m[id])
		}
	}

	v.DecklistVersion = s.images.version(v.Decklist())
	v.SetShares(func(field string, n int) (int, bool) { return s.share(r.Context(), field, n) })
	v.AddCardViews(web.CardData{
		HouseName: x.HouseName, Sets: x.Sets(), Dataset: ds, Cards: v.Lang.Cards,
		Rulings: s.rulingsIndex(),
	})

	if s.trackOn() {
		own := s.ownView(r.Context(), id, pageTrackWait)
		v.Own = &own
	}
	v.Refresh = web.RefreshView{ID: id, State: web.RefreshIdle}
	if s.queue == nil {
		v.Refresh.State = web.RefreshOff
	}

	s.render(w, r, http.StatusOK, web.DeckPage(v))
}

// missingPage asks the crawler for a deck that the index does not have,
// and shows the hourglass until the deck arrives.
func (s *Server) missingPage(w http.ResponseWriter, r *http.Request, id string) {
	v := web.MissingView{
		Chrome:  s.chrome(w, r),
		ID:      id,
		Refresh: s.enqueue(r.Context(), id, deckdb.PriorityMissing, time.Time{}, 1),
	}

	status := http.StatusOK
	if v.Refresh.State == web.RefreshMissing {
		status = http.StatusNotFound
	}

	s.render(w, r, status, web.MissingPage(v))
}

// refreshDeck asks the crawler to fetch a deck again, for its new
// accolades, and sends the hourglass.
func (s *Server) refreshDeck(w http.ResponseWriter, r *http.Request) {
	id, ok := deckID(r)
	if !ok {
		http.NotFound(w, r)

		return
	}

	fetched, ok := s.index().Fetched(id)
	if !ok {
		http.NotFound(w, r)

		return
	}

	v := s.enqueue(r.Context(), id, deckdb.PriorityRefresh, fetched, 1)

	sse := datastar.NewSSE(w, r)
	s.send(sse.PatchElementTempl(web.Refresh(v)), "the refresh state")
}

// enqueue adds a request to the queue and returns the state to show. since
// is the fetch time that the page shows, or zero for a missing deck. attempt
// is the number of the try: when the database fails, the page tries again
// after a wait, up to maxRetries times.
func (s *Server) enqueue(
	ctx context.Context,
	id string,
	priority int,
	since time.Time,
	attempt int,
) web.RefreshView {
	v := web.RefreshView{ID: id, Missing: priority == deckdb.PriorityMissing}

	if s.queue == nil {
		v.State = web.RefreshOff

		return v
	}

	ctx, cancel := context.WithTimeout(ctx, queueTimeout)
	defer cancel()

	req, err := s.queue.Enqueue(ctx, id, priority)

	switch {
	case err == nil:
		v.State = web.RefreshQueued
	case errors.Is(err, deckdb.ErrQueueFull):
		v.State = web.RefreshFull
	case errors.Is(err, deckdb.ErrTooSoon):
		v.State = tooSoonState(req, v.Missing)
	default:
		s.log.Error("enqueue a deck", "error", err, "deck", id, "priority", priority,
			"attempt", attempt)

		v.State = web.RefreshError
		if attempt < maxRetries {
			v.State = web.RefreshRetry
			v.Retry = web.RetryURL(id, since, attempt+1)
			v.RetryIn = retryWait(attempt)
		}
	}

	if v.State == web.RefreshQueued {
		v.Poll = web.StatusURL(id, since, s.now())
	}

	return v
}

// tooSoonState is the state of a request that the queue refused because the
// crawler fetched the deck in the last 24 hours. A missing deck that the
// crawler fetched is on its way through the delta, so the page waits.
func tooSoonState(req deckdb.Request, missing bool) string {
	switch {
	case req.Status == deckdb.StatusMissing:
		return web.RefreshMissing
	case req.Status == deckdb.StatusFailed:
		return web.RefreshFailed
	case missing:
		return web.RefreshQueued
	default:
		return web.RefreshTooSoon
	}
}

// status is the poll of the hourglass. It reloads the page when the index
// has a fetch of the deck newer than since, shows the end of a request that
// the crawler could not serve, and stops after maxWait.
//
// A poll URL always has since (web.StatusURL). A path without it is the
// deck page of a deck whose slug is "status", such as a deck named "Status".
func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	if !r.URL.Query().Has("since") {
		s.deckPageOf(w, r, "status")

		return
	}

	id, ok := deckID(r)
	if !ok {
		http.NotFound(w, r)

		return
	}

	since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
	start, _ := strconv.ParseInt(r.URL.Query().Get("start"), 10, 64)

	s.cat.Kick(pollApplyAge)

	sse := datastar.NewSSE(w, r)

	if fetched, ok := s.index().Fetched(id); ok && (since == 0 || fetched.Unix() > since) {
		s.send(sse.ExecuteScript("location.reload()"), "the reload")

		return
	}

	v := web.RefreshView{ID: id, Missing: since == 0}

	if s.queue != nil {
		ctx, cancel := context.WithTimeout(r.Context(), queueTimeout)
		defer cancel()

		req, err := s.queue.Request(ctx, id)

		switch {
		case err == nil && req.Status == deckdb.StatusMissing:
			v.State = web.RefreshMissing
		case err == nil && req.Status == deckdb.StatusFailed:
			v.State = web.RefreshFailed
		case err != nil && !deckdb.IsNoRequest(err):
			s.log.Warn("read a refresh request", "error", err, "deck", id)
		}
	}

	if v.State == "" && s.now().Sub(time.Unix(start, 0)) > maxWait {
		v.State = web.RefreshSlow
	}

	if v.State != "" {
		s.send(sse.PatchElementTempl(web.Refresh(v)), "the refresh state")
	}
}

// retryWait is the wait in seconds after a try that the database did not
// take: it doubles from firstRetry up to lastRetry.
func retryWait(attempt int) int {
	w := firstRetry
	for range min(attempt-1, 8) {
		w *= 2
	}

	return min(w, lastRetry)
}

// retryDeck tries a request again that the database did not take. A missing
// deck that the index has now reloads the page.
func (s *Server) retryDeck(w http.ResponseWriter, r *http.Request) {
	id, ok := deckID(r)
	if !ok {
		http.NotFound(w, r)

		return
	}

	sinceUnix, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
	attempt, _ := strconv.Atoi(r.URL.Query().Get("attempt"))
	attempt = max(attempt, 1)

	sse := datastar.NewSSE(w, r)

	priority, since := deckdb.PriorityMissing, time.Time{}
	if sinceUnix > 0 {
		priority, since = deckdb.PriorityRefresh, time.Unix(sinceUnix, 0)
	}

	if fetched, ok := s.index().Fetched(id); ok && fetched.Unix() > sinceUnix {
		s.send(sse.ExecuteScript("location.reload()"), "the reload")

		return
	}

	v := s.enqueue(r.Context(), id, priority, since, attempt)
	s.send(sse.PatchElementTempl(web.Refresh(v)), "the refresh state")
}

// cardViewAge is how long a browser and a cache keep the card view of a
// deck. A deck does not change its cards.
const cardViewAge = "public, max-age=86400"

// cardView serves the card view of one card of a deck, as on the deck page:
// the HTML fragment of the peek of a deck preview. The language comes from
// the lang parameter only, so the URL names the response and a cache can
// keep it: the peek sends no cookies.
func (s *Server) cardView(w http.ResponseWriter, r *http.Request) {
	id, ok := deckID(r)
	if !ok {
		http.NotFound(w, r)

		return
	}

	x := s.index()

	d, ok := x.Deck(id)
	if !ok {
		http.NotFound(w, r)

		return
	}

	lg := s.queryLang(r)
	ds := s.cards.Data()
	v := web.NewDeckView(web.Chrome{Lang: lg}, d, x.HouseName)
	v.AddCardViews(web.CardData{
		HouseName: x.HouseName, Sets: x.Sets(), Dataset: ds, Cards: lg.Cards,
		Rulings: s.rulingsIndex(),
	})

	c, ok := v.CardView(r.PathValue("view"))
	if !ok {
		http.NotFound(w, r)

		return
	}

	w.Header().Set("Cache-Control", cardViewAge)
	s.render(w, r, http.StatusOK, c)
}
