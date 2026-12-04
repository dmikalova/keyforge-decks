package refresh

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/deckdb"
)

func TestMemory(t *testing.T) {
	ctx := context.Background()
	m := NewMemory()
	now := time.Unix(1000, 0)
	m.now = func() time.Time { return now }

	var _ Queue = m

	if _, err := m.Request(ctx, "a"); !deckdb.IsNoRequest(err) {
		t.Errorf("no request: %v", err)
	}

	r, err := m.Enqueue(ctx, "a", deckdb.PriorityRefresh)
	if err != nil || r.Status != deckdb.StatusQueued || !r.Requested.Equal(now) {
		t.Fatalf("enqueue: %+v %v", r, err)
	}

	r, err = m.Enqueue(ctx, "a", deckdb.PriorityMissing)
	if err != nil || r.Priority != deckdb.PriorityMissing {
		t.Errorf("a queued deck takes the higher priority: %+v %v", r, err)
	}

	m.Finish("a", deckdb.StatusDone)

	if _, err := m.Enqueue(ctx, "a", deckdb.PriorityRefresh); !errors.Is(err, deckdb.ErrTooSoon) {
		t.Errorf("refresh within 24 h: %v", err)
	}

	now = now.Add(deckdb.RefreshEvery)
	if _, err := m.Enqueue(ctx, "a", deckdb.PriorityRefresh); err != nil {
		t.Errorf("refresh after 24 h: %v", err)
	}

	m.Max = 1
	if _, err := m.Enqueue(ctx, "b", deckdb.PriorityRefresh); !errors.Is(err, deckdb.ErrQueueFull) {
		t.Errorf("full queue: %v", err)
	}

	r, err = m.Request(ctx, "a")
	if err != nil || r.Status != deckdb.StatusQueued {
		t.Errorf("request: %+v %v", r, err)
	}
}

// TestMemoryMissingBackoff checks that a deck ID that Master Vault does not
// have leaves the queue: a new request waits 7 days after the first miss,
// twice as long after the next, and a fetch ends the backoff.
func TestMemoryMissingBackoff(t *testing.T) {
	ctx := context.Background()
	m := NewMemory()
	now := time.Unix(1000, 0)
	m.now = func() time.Time { return now }

	const bad = "00000000-0000-4000-8000-000000000001"

	if _, err := m.Enqueue(ctx, bad, deckdb.PriorityMissing); err != nil {
		t.Fatal(err)
	}

	m.Finish(bad, deckdb.StatusMissing)

	// Visits in the next 7 days do not queue it again.
	for _, after := range []time.Duration{time.Minute, deckdb.RefreshEvery, deckdb.MissingEvery - time.Second} {
		r, err := m.Enqueue(ctx, bad, deckdb.PriorityMissing)
		if !errors.Is(err, deckdb.ErrTooSoon) || r.Status != deckdb.StatusMissing {
			t.Errorf("visit %s after the miss: %+v %v", after, r, err)
		}

		now = time.Unix(1000, 0).Add(after)
	}

	now = time.Unix(1000, 0).Add(deckdb.MissingEvery)

	r, err := m.Enqueue(ctx, bad, deckdb.PriorityMissing)
	if err != nil || r.Status != deckdb.StatusQueued || r.Misses != 1 {
		t.Fatalf("visit after the wait: %+v %v", r, err)
	}

	// The second miss doubles the wait.
	m.Finish(bad, deckdb.StatusMissing)

	start := now

	now = start.Add(2*deckdb.MissingEvery - time.Second)
	if _, err := m.Enqueue(ctx, bad, deckdb.PriorityMissing); !errors.Is(err, deckdb.ErrTooSoon) {
		t.Errorf("second wait: %v", err)
	}

	now = start.Add(2 * deckdb.MissingEvery)
	if _, err := m.Enqueue(ctx, bad, deckdb.PriorityMissing); err != nil {
		t.Errorf("after the second wait: %v", err)
	}

	// A fetch ends the backoff: the next refresh waits one day.
	m.Finish(bad, deckdb.StatusDone)

	if r, _ := m.Request(ctx, bad); r.Misses != 0 || r.Wait() != deckdb.RefreshEvery {
		t.Errorf("after a fetch: %+v", r)
	}
}
