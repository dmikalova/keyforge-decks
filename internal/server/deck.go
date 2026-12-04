package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/dmikalova/keyforge-data/deckdb"
	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/starfederation/datastar-go/datastar"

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

// deckID returns the canonical deck ID of the path, and false for a path
// that is not a deck ID.
func deckID(r *http.Request) (string, bool) {
	id, ok := deckindex.ParseID(r.PathValue("id"))
	if !ok {
		return "", false
	}

	return deckindex.FormatID(id), true
}

// deckPage renders a deck, or the page of a deck that the index does not
// have. A deck ID in another form redirects to the canonical one.
func (s *Server) deckPage(w http.ResponseWriter, r *http.Request) {
	id, ok := deckID(r)
	if !ok {
		http.NotFound(w, r)

		return
	}

	if id != r.PathValue("id") {
		http.Redirect(w, r, web.DeckURL(id), http.StatusMovedPermanently)

		return
	}

	d, ok := s.index().Deck(id)
	if !ok {
		s.missingPage(w, r, id)

		return
	}

	v := web.NewDeckView(s.chrome(), d, s.index().HouseName)
	v.DecklistVersion = s.images.version(v.Decklist())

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
		Chrome:  s.chrome(),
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
func (s *Server) status(w http.ResponseWriter, r *http.Request) {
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
