package server

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/dmikalova/keyforge-data/deckdb"
)

// The limits of the accolade hints of the Amasser extension.
const (
	// maxHintDecks is the most decks of one hint request.
	maxHintDecks = 100
	// maxHintBody is the largest body of a hint request.
	maxHintBody = maxHintDecks*80 + 1<<10
	// hintsPerDay is the most refreshes that the hints of one person queue
	// in a day.
	hintsPerDay = 100
	// maxAccolades is the most accolades that a hint can claim. Master Vault
	// gives a deck a few accolades at most.
	maxAccolades = 1000
)

type accoladeHint struct {
	ID        string `json:"id"`
	Accolades int    `json:"accolades"`
}

type accoladeHints struct {
	Decks []accoladeHint `json:"decks"`
}

type accoladeAnswer struct {
	Queued int `json:"queued"`
}

// hintBudget counts the refreshes that the hints of each person queued on
// one UTC day.
type hintBudget struct {
	mu   sync.Mutex
	day  string
	used map[string]int
}

// take reserves up to n refreshes of a person and returns how many it got.
func (b *hintBudget) take(userID string, n int, now time.Time) int {
	b.mu.Lock()
	defer b.mu.Unlock()

	if day := now.UTC().Format(time.DateOnly); day != b.day || b.used == nil {
		b.day, b.used = day, map[string]int{}
	}

	got := min(n, hintsPerDay-b.used[userID])
	if got <= 0 {
		return 0
	}

	b.used[userID] += got

	return got
}

// give returns refreshes that take reserved but the queue did not use.
func (b *hintBudget) give(userID string, n int) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.used != nil {
		b.used[userID] = max(0, b.used[userID]-n)
	}
}

// amasserAccolades takes {"decks": [{"id", "accolades"}]}: the accolade
// counts that Master Vault showed the extension. The site does not trust
// them. A count above the count of the index only queues a refresh of a deck
// that the person marked as theirs, and data.keyforge.cards then fetches the
// deck from Master Vault. It answers {"queued": n}.
func (s *Server) amasserAccolades(w http.ResponseWriter, r *http.Request) {
	u, ok := s.apiPerson(w, r)
	if !ok {
		return
	}

	var body accoladeHints
	if !s.amasserBody(w, r, maxHintBody, &body) {
		return
	}

	if len(body.Decks) > maxHintDecks {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "too_many_decks"})

		return
	}

	if !s.amasserAllow(w, u.ID) {
		return
	}

	if s.queue == nil {
		writeJSON(w, http.StatusOK, accoladeAnswer{})

		return
	}

	ids := s.newAccolades(body.Decks)

	ctx, cancel := context.WithTimeout(r.Context(), trackTimeout)
	defer cancel()

	if len(ids) > 0 {
		marked, err := s.track.store.Decks(ctx, u.ID, ids)
		if err != nil {
			s.amasserFail(w, "read the marks", err)

			return
		}

		ids = filterMine(ids, func(id string) bool { return marked[id].Mine })
	}

	writeJSON(w, http.StatusOK, accoladeAnswer{Queued: s.queueHints(ctx, u.ID, ids)})
}

// newAccolades returns the IDs of the decks of the index with fewer
// accolades than the hint, each once.
func (s *Server) newAccolades(hints []accoladeHint) []string {
	x := s.index()
	seen := map[string]bool{}

	var ids []string

	for _, h := range hints {
		if seen[h.ID] || h.Accolades <= 0 || h.Accolades > maxAccolades {
			continue
		}

		seen[h.ID] = true

		if d, ok := x.Deck(h.ID); ok && d.Summary.Accolades < h.Accolades {
			ids = append(ids, d.ID)
		}
	}

	return ids
}

func filterMine(ids []string, mine func(string) bool) []string {
	out := ids[:0]

	for _, id := range ids {
		if mine(id) {
			out = append(out, id)
		}
	}

	return out
}

// queueHints queues a refresh of each deck within the daily budget of the
// person, and returns the number it queued. A deck fetched in the last day
// (deckdb.ErrTooSoon) does not count against the budget.
func (s *Server) queueHints(ctx context.Context, userID string, ids []string) int {
	got := s.hints.take(userID, len(ids), s.now())
	queued := 0

	for _, id := range ids[:got] {
		_, err := s.queue.Enqueue(ctx, id, deckdb.PriorityRefresh)

		switch {
		case err == nil:
			queued++
		case errors.Is(err, deckdb.ErrTooSoon):
		case errors.Is(err, deckdb.ErrQueueFull):
			s.hints.give(userID, got-queued)

			return queued
		default:
			s.log.Warn("queue an accolade refresh", "error", err, "deck", id)
		}
	}

	s.hints.give(userID, got-queued)

	return queued
}
