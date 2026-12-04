package refresh

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/deckdb"
)

const (
	deckA = "00000000-0000-4000-8000-000000000001"
	deckB = "00000000-0000-4000-8000-000000000002"
)

// testWaking returns a Waking for a test server. Its sleeps do not wait:
// they record the waits.
func testWaking(t *testing.T, h http.HandlerFunc) (*Waking, *[]time.Duration) {
	t.Helper()

	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	w := newWaking(NewMemory(), srv.URL+"/run", srv.Client(),
		slog.New(slog.NewTextHandler(io.Discard, nil)))

	var (
		mu    sync.Mutex
		waits []time.Duration
	)

	w.sleep = func(ctx context.Context, d time.Duration) error {
		mu.Lock()
		defer mu.Unlock()

		waits = append(waits, d)

		return ctx.Err()
	}

	return w, &waits
}

// TestWakingCallsAfterEnqueue checks that the site wakes the service after
// a request that it adds, and not after a request that the queue refuses.
func TestWakingCallsAfterEnqueue(t *testing.T) {
	var calls atomic.Int32

	w, _ := testWaking(t, func(_ http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			calls.Add(1)
		}
	})
	w.Queue.(*Memory).Max = 1
	ctx := context.Background()

	if _, err := w.Enqueue(ctx, deckA, deckdb.PriorityRefresh); err != nil {
		t.Fatal(err)
	}

	if _, err := w.Enqueue(ctx, deckB, deckdb.PriorityRefresh); err == nil {
		t.Fatal("the full queue took a second request")
	}

	w.Wait()

	if n := calls.Load(); n != 1 {
		t.Errorf("%d calls, want 1", n)
	}
}

// TestWakingRetriesDuringLoad checks that a 503 of the loading service is
// tried again after its Retry-After, until the service takes the call.
func TestWakingRetriesDuringLoad(t *testing.T) {
	var calls atomic.Int32

	w, waits := testWaking(t, func(rw http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) <= 2 {
			rw.Header().Set("Retry-After", "5")
			http.Error(rw, `{"error":"loading","retryAfter":5}`, http.StatusServiceUnavailable)

			return
		}

		_, _ = io.WriteString(rw, "served 1, new 0\n")
	})

	if _, err := w.Enqueue(context.Background(), deckA, deckdb.PriorityMissing); err != nil {
		t.Fatal(err)
	}

	w.Wait()

	if n := calls.Load(); n != 3 {
		t.Errorf("%d calls, want 3", n)
	}

	if want := []time.Duration{5 * time.Second, 5 * time.Second}; !slices.Equal(*waits, want) {
		t.Errorf("waits %v, want %v", *waits, want)
	}
}

// TestWakingBacksOff checks the backoff without a Retry-After, and that
// a refused call (403) is not tried again.
func TestWakingBacksOff(t *testing.T) {
	var calls atomic.Int32

	w, waits := testWaking(t, func(rw http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) <= 3 {
			rw.WriteHeader(http.StatusBadGateway)

			return
		}

		rw.WriteHeader(http.StatusForbidden)
	})

	if _, err := w.Enqueue(context.Background(), deckA, deckdb.PriorityRefresh); err != nil {
		t.Fatal(err)
	}

	w.Wait()

	if n := calls.Load(); n != 4 {
		t.Errorf("%d calls, want 4", n)
	}

	if want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}; !slices.Equal(
		*waits,
		want,
	) {
		t.Errorf("waits %v, want %v", *waits, want)
	}
}

// TestWakingRetriesConnectionErrors checks that a service that does not
// answer is tried until wakeFor ends.
func TestWakingRetriesConnectionErrors(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL + "/run"
	srv.Close()

	w := newWaking(NewMemory(), url, &http.Client{},
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	w.wakeFor = 50 * time.Millisecond
	w.sleep = func(ctx context.Context, _ time.Duration) error { return sleep(ctx, time.Millisecond) }

	var calls atomic.Int32

	w.client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)

		return http.DefaultTransport.RoundTrip(r)
	})

	if _, err := w.Enqueue(context.Background(), deckA, deckdb.PriorityRefresh); err != nil {
		t.Fatal(err)
	}

	w.Wait()

	if n := calls.Load(); n < 2 {
		t.Errorf("%d calls, want 2 or more", n)
	}
}

// TestWakingDoesNotBlock checks that Enqueue returns while the service
// holds the call, and that a timeout ends the wake: the service runs.
func TestWakingDoesNotBlock(t *testing.T) {
	release := make(chan struct{})

	var calls atomic.Int32

	w, waits := testWaking(t, func(_ http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	w.client.Timeout = 100 * time.Millisecond

	start := time.Now()

	if _, err := w.Enqueue(context.Background(), deckA, deckdb.PriorityRefresh); err != nil {
		t.Fatal(err)
	}

	if d := time.Since(start); d > 50*time.Millisecond {
		t.Errorf("Enqueue took %v", d)
	}

	w.Wait()
	close(release)

	if n := calls.Load(); n != 1 || len(*waits) != 0 {
		t.Errorf("%d calls and waits %v, want 1 call and no waits", n, *waits)
	}
}

// TestWakingCoalesces checks that requests during a wake make one more
// call, not one call each.
func TestWakingCoalesces(t *testing.T) {
	release := make(chan struct{})

	var calls atomic.Int32

	w, _ := testWaking(t, func(_ http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			<-release
		}
	})

	ctx := context.Background()
	for i := range 5 {
		id := "00000000-0000-4000-8000-00000000001" + string(rune('0'+i))
		if _, err := w.Enqueue(ctx, id, deckdb.PriorityRefresh); err != nil {
			t.Fatal(err)
		}
	}

	close(release)
	w.Wait()

	if n := calls.Load(); n != 2 {
		t.Errorf("%d calls, want 2", n)
	}
}

// TestRetryAfter checks the two forms of the header, and the bounds.
func TestRetryAfter(t *testing.T) {
	now := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	for v, want := range map[string]time.Duration{
		"":                              0,
		"5":                             5 * time.Second,
		"-3":                            0,
		"3600":                          maxBackoff,
		"soon":                          0,
		"Fri, 04 Dec 2026 08:00:07 GMT": 7 * time.Second,
	} {
		if got := retryAfter(v, now); got != want {
			t.Errorf("retryAfter(%q) = %v, want %v", v, got, want)
		}
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
