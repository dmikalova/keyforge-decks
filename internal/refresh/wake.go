package refresh

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/dmikalova/keyforge-data/deckdb"
	"google.golang.org/api/idtoken"
)

// RunURLEnv is the /run URL of data.keyforge.cards. The site calls it after
// it adds a request, so the service fetches the deck at once.
const RunURLEnv = "DATA_RUN_URL"

const (
	// wakeTimeout is how long one call waits. The service holds a call
	// during its load for up to 5 seconds before its 503, and it holds a
	// call while it runs. So a timeout means that the service runs.
	wakeTimeout = 10 * time.Second
	// wakeFor is how long the site tries to wake the service. After it, the
	// scheduled run fetches the deck within 10 minutes.
	wakeFor = 2 * time.Minute
	// minBackoff and maxBackoff bound the wait between two calls when the
	// answer has no Retry-After.
	minBackoff = time.Second
	maxBackoff = 30 * time.Second
)

// Waking is a queue that wakes data.keyforge.cards after each request it
// adds. The call carries a Google ID token of the site's service account.
//
// The call runs in the background, so a page never waits for it. While the
// service starts, or when it is down, the call is tried again with a
// backoff, and a Retry-After of the service sets the wait.
type Waking struct {
	Queue
	url    string
	client *http.Client
	log    *slog.Logger
	// sleep waits between two calls. Tests replace it.
	sleep func(ctx context.Context, d time.Duration) error
	// wakeFor is the time limit of the calls of one wake.
	wakeFor time.Duration

	mu      sync.Mutex
	running bool
	again   bool
	done    sync.WaitGroup
}

// NewWaking returns a queue that calls url after each request. Without
// credentials for an ID token, as in local work, it returns the queue as it
// is.
func NewWaking(ctx context.Context, q Queue, url, audience string, log *slog.Logger) Queue {
	client, err := idtoken.NewClient(ctx, audience)
	if err != nil {
		log.Warn("no ID token: the site does not wake data.keyforge.cards", "error", err)

		return q
	}

	client.Timeout = wakeTimeout

	return newWaking(q, url, client, log)
}

func newWaking(q Queue, url string, client *http.Client, log *slog.Logger) *Waking {
	return &Waking{Queue: q, url: url, client: client, log: log, sleep: sleep, wakeFor: wakeFor}
}

// Enqueue adds the request, then wakes the service in the background.
func (w *Waking) Enqueue(ctx context.Context, deckID string, priority int) (deckdb.Request, error) {
	req, err := w.Queue.Enqueue(ctx, deckID, priority)
	if err == nil {
		w.kick()
	}

	return req, err
}

// Wait waits for the wakes that run.
func (w *Waking) Wait() { w.done.Wait() }

// kick starts a wake. If a wake runs, it runs one more time after it ends:
// a run of the service serves the whole queue, so one more call is enough.
func (w *Waking) kick() {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.running {
		w.again = true

		return
	}

	w.running = true

	w.done.Go(func() {
		for {
			w.wake(context.Background())

			w.mu.Lock()
			if !w.again {
				w.running = false
				w.mu.Unlock()

				return
			}

			w.again = false
			w.mu.Unlock()
		}
	})
}

// wake calls the service until it takes the call, or until wakeFor ends.
func (w *Waking) wake(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, w.wakeFor)
	defer cancel()

	backoff := minBackoff

	for attempt := 1; ; attempt++ {
		wait, retry := w.call(ctx)
		if !retry {
			return
		}

		if wait == 0 {
			wait = backoff
			backoff = min(backoff*2, maxBackoff)
		}

		w.log.Debug("wake data.keyforge.cards: try again", "attempt", attempt, "wait", wait)

		if err := w.sleep(ctx, wait); err != nil {
			w.log.Warn("wake data.keyforge.cards: gave up, the scheduled run fetches the deck",
				"attempts", attempt)

			return
		}
	}
}

// call makes one call. It reports whether to try again, and the wait that
// the service asked for (Retry-After), or zero.
func (w *Waking) call(ctx context.Context) (time.Duration, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.url, nil)
	if err != nil {
		w.log.Warn("wake data.keyforge.cards", "error", err)

		return 0, false
	}

	resp, err := w.client.Do(req)
	if err != nil {
		if isTimeout(err) && ctx.Err() == nil {
			// The service holds the call while it runs.
			return 0, false
		}

		w.log.Debug("wake data.keyforge.cards", "error", err)

		return 0, ctx.Err() == nil
	}

	_ = resp.Body.Close()

	switch {
	case resp.StatusCode < http.StatusBadRequest:
		return 0, false
	case retryable(resp.StatusCode):
		return retryAfter(resp.Header.Get("Retry-After"), time.Now()), true
	default:
		w.log.Warn("wake data.keyforge.cards", "status", resp.StatusCode)

		return 0, false
	}
}

// retryable reports whether a status is worth another call: the service
// loads (503), or it, or the way to it, is busy or down.
func retryable(status int) bool {
	switch status {
	case http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway,
		http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}

	return false
}

// retryAfter reads a Retry-After header: seconds, or an HTTP date. It
// returns zero for an empty or bad value, and at most maxBackoff.
func retryAfter(v string, now time.Time) time.Duration {
	if v == "" {
		return 0
	}

	var d time.Duration

	if s, err := strconv.Atoi(v); err == nil {
		d = time.Duration(s) * time.Second
	} else if t, err := http.ParseTime(v); err == nil {
		d = t.Sub(now)
	}

	return min(max(d, 0), maxBackoff)
}

// isTimeout reports whether a call ended at the client timeout.
func isTimeout(err error) bool {
	var ne net.Error

	return errors.As(err, &ne) && ne.Timeout()
}

// sleep waits for d, or until ctx ends.
func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
