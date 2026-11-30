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
