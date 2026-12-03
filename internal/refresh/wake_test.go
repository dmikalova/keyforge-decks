package refresh

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/dmikalova/keyforge-data/deckdb"
)

// TestWakingCallsAfterEnqueue checks that the site wakes the service after
// a request that it adds, and not after a request that the queue refuses.
func TestWakingCallsAfterEnqueue(t *testing.T) {
	var calls atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			calls.Add(1)
		}
	}))
	defer srv.Close()

	mem := NewMemory()
	mem.Max = 1
	w := &Waking{
		Queue: mem, url: srv.URL + "/run", client: srv.Client(),
		log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	ctx := context.Background()

	if _, err := w.Enqueue(
		ctx,
		"00000000-0000-4000-8000-000000000001",
		deckdb.PriorityRefresh,
	); err != nil {
		t.Fatal(err)
	}

	if _, err := w.Enqueue(
		ctx,
		"00000000-0000-4000-8000-000000000002",
		deckdb.PriorityRefresh,
	); err == nil {
		t.Fatal("the full queue took a second request")
	}

	if n := calls.Load(); n != 1 {
		t.Errorf("%d calls, want 1", n)
	}
}
