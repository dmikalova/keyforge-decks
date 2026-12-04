// Package refresh is the deck refresh queue as the site sees it: a person
// asks for a deck that the index does not have, or for new accolades of a
// deck, and data.keyforge.cards fetches it (keyforge-data ADR 0009). The site
// never calls Master Vault: it only wakes the service (Waking).
package refresh

import (
	"context"
	"sync"
	"time"

	"github.com/dmikalova/keyforge-data/deckdb"
	"github.com/jackc/pgx/v5"
)

// Queue is the refresh queue. deckdb.DB is the real one, and Memory is one
// for tests and local work.
type Queue interface {
	// Enqueue asks for a deck. It returns deckdb.ErrTooSoon or
	// deckdb.ErrQueueFull with the reasons of deckdb.DB.Enqueue.
	Enqueue(ctx context.Context, deckID string, priority int) (deckdb.Request, error)
	// Request returns the request of a deck. An error that deckdb.IsNoRequest
	// accepts means that the deck has no request.
	Request(ctx context.Context, deckID string) (deckdb.Request, error)
}

// Memory is a queue in memory with the rules of deckdb.DB, with the backoff
// of a missing deck (deckdb.Request.Wait). Nothing works
// on it, so a request stays queued until Finish.
type Memory struct {
	// Max is the most open requests. Zero means deckdb.MaxQueued.
	Max int
	now func() time.Time

	mu   sync.Mutex
	reqs map[string]deckdb.Request
}

// NewMemory returns an empty queue.
func NewMemory() *Memory {
	return &Memory{now: time.Now, reqs: map[string]deckdb.Request{}}
}

// Enqueue asks for a deck.
func (m *Memory) Enqueue(_ context.Context, deckID string, priority int) (deckdb.Request, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	cur, ok := m.reqs[deckID]

	switch {
	case ok && cur.Status == deckdb.StatusQueued:
		cur.Priority = min(cur.Priority, priority)
		m.reqs[deckID] = cur

		return cur, nil
	case ok && cur.TooSoon(m.now()):
		return cur, deckdb.ErrTooSoon
	}

	limit := m.Max
	if limit == 0 {
		limit = deckdb.MaxQueued
	}

	open := 0

	for _, r := range m.reqs {
		if r.Status == deckdb.StatusQueued {
			open++
		}
	}

	if open >= limit {
		return deckdb.Request{}, deckdb.ErrQueueFull
	}

	r := deckdb.Request{
		DeckID: deckID, Priority: priority, Status: deckdb.StatusQueued, Requested: m.now(),
		Misses: cur.Misses,
	}
	m.reqs[deckID] = r

	return r, nil
}

// Request returns the request of a deck, or pgx.ErrNoRows, as deckdb.DB.
func (m *Memory) Request(_ context.Context, deckID string) (deckdb.Request, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	r, ok := m.reqs[deckID]
	if !ok {
		return deckdb.Request{}, pgx.ErrNoRows
	}

	return r, nil
}

// Finish sets the state of a request, as the crawler does: a missing deck
// counts one more miss, so it waits longer before the next request.
func (m *Memory) Finish(deckID, status string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	r := m.reqs[deckID]
	r.DeckID = deckID
	r.Misses = deckdb.MissesAfter(r.Misses, status)
	r.Status = status
	r.Done = m.now()
	m.reqs[deckID] = r
}
