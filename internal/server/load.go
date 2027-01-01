package server

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/dmikalova/keyforge-data/deckdb"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

const (
	// loadsPerHour is the most unknown decks that the claims of one person queue
	// in one UTC hour on one instance (the count is in memory, so with several
	// instances the most is this times their number). A claim past it still
	// counts as a claim, and the deck loads when someone opens it. 100 is above
	// a long scan session and far below a flood.
	loadsPerHour = 100
	// loadTimeout bounds all the queue calls of one claim. The queue has no call
	// for a batch, so they run one after the other, after the answer went out.
	loadTimeout = 30 * time.Second
)

// loadBudget counts the decks that the claims of each person queued in one
// UTC hour on this instance.
type loadBudget struct {
	mu   sync.Mutex
	hour string
	used map[string]int
}

// take reserves one queue call of a person, or reports false past the limit.
func (b *loadBudget) take(userID string, now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	if h := now.UTC().Format("2006-01-02T15"); h != b.hour || b.used == nil {
		b.hour, b.used = h, map[string]int{}
	}

	if b.used[userID] >= loadsPerHour {
		return false
	}

	b.used[userID]++

	return true
}

// give returns a reservation that the queue did not use.
func (b *loadBudget) give(userID string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.used != nil && b.used[userID] > 0 {
		b.used[userID]--
	}
}

// queueUnknown asks the queue to load each deck of a claim that the index does
// not have yet, at the priority of a missing deck (deckdb.PriorityMissing), so
// the crawler fetches it from Master Vault and the delta brings it in. An
// error of the queue is logged and changes nothing: the claim stands. A deck
// that the crawler fetched in the last day (deckdb.ErrTooSoon) does not count
// against the hourly budget.
func (s *Server) queueUnknown(ctx context.Context, userID string, ids []string) {
	if s.queue == nil {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, loadTimeout)
	defer cancel()

	seen := map[string]bool{}

	for _, raw := range ids {
		id := strings.ToLower(raw)
		if seen[id] || !tracking.ValidID(id) || s.index().Has(id) {
			continue
		}

		seen[id] = true

		if !s.loads.take(userID, s.now()) {
			s.log.Warn("the queue budget of a person is used", "limit", loadsPerHour)

			return
		}

		_, err := s.queue.Enqueue(ctx, id, deckdb.PriorityMissing)

		switch {
		case err == nil:
		case errors.Is(err, deckdb.ErrTooSoon):
			s.loads.give(userID)
		case errors.Is(err, deckdb.ErrQueueFull):
			s.loads.give(userID)
			s.log.Warn("queue an unknown deck: the queue is full")

			return
		default:
			s.loads.give(userID)
			s.log.Warn("queue an unknown deck", "error", err, "deck", id)
		}
	}
}
