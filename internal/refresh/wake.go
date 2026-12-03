package refresh

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/dmikalova/keyforge-data/deckdb"
	"google.golang.org/api/idtoken"
)

// RunURLEnv is the /run URL of data.keyforge.cards. The site calls it after
// it adds a request, so the service fetches the deck at once.
const RunURLEnv = "DATA_RUN_URL"

// wakeTimeout is how long the site waits for the call. The service runs the
// queue after the call ends, so the site does not wait for the fetch.
const wakeTimeout = 2 * time.Second

// Waking is a queue that wakes data.keyforge.cards after each request it
// adds. The call carries a Google ID token of the site's service account.
type Waking struct {
	Queue
	url    string
	client *http.Client
	log    *slog.Logger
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

	return &Waking{Queue: q, url: url, client: client, log: log}
}

// Enqueue adds the request, then wakes the service. A failed call is
// logged: the scheduled run fetches the deck within 10 minutes.
func (w *Waking) Enqueue(ctx context.Context, deckID string, priority int) (deckdb.Request, error) {
	req, err := w.Queue.Enqueue(ctx, deckID, priority)
	if err == nil {
		w.wake(ctx)
	}

	return req, err
}

func (w *Waking) wake(ctx context.Context) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.url, nil)
	if err != nil {
		w.log.Warn("wake data.keyforge.cards", "error", err)

		return
	}

	resp, err := w.client.Do(req)
	if err != nil {
		// A timeout is normal: the service holds the call while it runs.
		w.log.Debug("wake data.keyforge.cards", "error", err)

		return
	}

	_ = resp.Body.Close()
	if resp.StatusCode >= http.StatusBadRequest {
		w.log.Warn("wake data.keyforge.cards", "status", resp.StatusCode)
	}
}
