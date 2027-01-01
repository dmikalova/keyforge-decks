package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/deckdb"
	"github.com/dmikalova/mklv-ui/gate"
	"github.com/google/uuid"

	"github.com/dmikalova/keyforge-decks/internal/refresh"
	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

func (e *trackEnv) mine(p tracking.Person, ids ...string) int {
	e.t.Helper()

	body, _ := json.Marshal(map[string]any{"ids": ids})
	code, _ := e.ext(p, http.MethodPost, "/api/amasser/mine", string(body))

	return code
}

func (e *trackEnv) queued(id string) (deckdb.Request, bool) {
	r, err := e.queue.Request(context.Background(), id)

	return r, err == nil
}

// A claim of a deck that the index does not have queues it at the priority of
// a missing deck. A known deck is not queued.
func TestMineQueuesUnknownDecks(t *testing.T) {
	e := newTrackEnv(t)
	known := e.decks(1)[0]
	unknown := uuid.NewString()

	if code := e.mine(
		ada,
		known,
		unknown,
		strings.ToUpper(uuid.NewString()),
	); code != http.StatusNoContent {
		t.Fatalf("mine: %d", code)
	}

	if r, ok := e.queued(unknown); !ok || r.Priority != deckdb.PriorityMissing {
		t.Errorf("unknown deck: %+v %v", r, ok)
	}

	if _, ok := e.queued(known); ok {
		t.Error("a known deck was queued")
	}

	// A bad id fails the claim and queues nothing.
	if code := e.mine(ada, "nope", uuid.NewString()); code == http.StatusNoContent {
		t.Error("a bad id was accepted")
	}

	// A removal queues nothing.
	gone := uuid.NewString()
	body := `{"ids":["` + gone + `"]}`

	if code, _ := e.ext(
		ada,
		http.MethodPost,
		"/api/amasser/unmine",
		body,
	); code != http.StatusNoContent {
		t.Logf("unmine route: %d", code)
	}

	if _, ok := e.queued(gone); ok {
		t.Error("a removal queued a deck")
	}
}

// One person queues at most loadsPerHour unknown decks an hour, and the claims
// stand past it. Another person has their own budget, and the next hour a new
// one.
func TestMineQueueBudget(t *testing.T) {
	e := newTrackEnv(t)

	var ids []string
	for range loadsPerHour + 5 {
		ids = append(ids, uuid.NewString())
	}

	if code := e.mine(ada, ids...); code != http.StatusNoContent {
		t.Fatalf("mine: %d", code)
	}

	n := 0

	for _, id := range ids {
		if _, ok := e.queued(id); ok {
			n++
		}
	}

	if n != loadsPerHour {
		t.Errorf("queued %d, want %d", n, loadsPerHour)
	}

	mineIDs, err := e.store.Export(context.Background(), ada.ID)
	if err != nil || len(mineIDs.Marks) != len(ids) {
		t.Errorf("claims = %d, want %d (%v)", len(mineIDs.Marks), len(ids), err)
	}

	other := uuid.NewString()
	if e.mine(bob, other); true {
		if _, ok := e.queued(other); !ok {
			t.Error("bob has no budget of his own")
		}
	}

	// The next hour.
	e.srv.now = func() time.Time { return time.Now().Add(time.Hour) }

	next := uuid.NewString()
	e.mine(ada, next)

	if _, ok := e.queued(next); !ok {
		t.Error("no new budget in the next hour")
	}
}

// A queue that fails does not change the claim.
func TestMineQueueFailure(t *testing.T) {
	e := newTrackEnv(t)
	e.srv.queue = failingQueue{}
	id := uuid.NewString()

	if code := e.mine(ada, id); code != http.StatusNoContent {
		t.Fatalf("mine: %d", code)
	}

	ex, err := e.store.Export(context.Background(), ada.ID)
	if err != nil || len(ex.Marks) != 1 || ex.Marks[0].DeckID != id {
		t.Errorf("marks = %+v %v", ex.Marks, err)
	}

	// No queue at all.
	e.srv.queue = nil

	if code := e.mine(ada, uuid.NewString()); code != http.StatusNoContent {
		t.Errorf("no queue: %d", code)
	}
}

// The flow of a new deck: the person claims it, the queue loads it, and the
// same PUT /locations turns from unknown to ok with nothing else.
func TestNewDeckFlow(t *testing.T) {
	e := newTrackEnv(t)
	item := `{"items":[{"deckId":"` + unknownID + `","location":"C123"}]}`

	result := func() string {
		t.Helper()

		code, out := e.ext(ada, http.MethodPut, "/api/amasser/locations", item)

		var res locResult
		if err := json.Unmarshal(
			[]byte(out),
			&res,
		); err != nil || code != http.StatusOK ||
			len(res.Results) != 1 {
			t.Fatalf("locations: %d %s", code, out)
		}

		return res.Results[0].Result
	}

	if r := result(); r != "unknown" {
		t.Fatalf("before the claim: %s", r)
	}

	if code := e.mine(ada, unknownID); code != http.StatusNoContent {
		t.Fatalf("mine: %d", code)
	}

	// Claimed, but the deck is not in the index yet.
	if r := result(); r != "unknown" {
		t.Fatalf("claimed, not loaded: %s", r)
	}

	if got := e.locations(ada, unknownID); got["location"] != "" {
		t.Fatalf("a poll wrote: %v", got)
	}

	if r, ok := e.queued(unknownID); !ok || r.Status != deckdb.StatusQueued {
		t.Fatalf("not queued: %+v %v", r, ok)
	}

	// The crawler fetches the deck and the delta brings it in.
	e.delta.add(deltaRow(e.env, unknownID, time.Now()))

	if w := e.do(http.MethodPost, "/admin/apply-delta", nil); w.Code != http.StatusOK {
		t.Fatalf("apply: %d %s", w.Code, w.Body)
	}

	if r := result(); r != "ok" {
		t.Fatalf("loaded and claimed: %s", r)
	}

	if got := e.locations(ada, unknownID); got["location"] != "C123" {
		t.Errorf("text = %v", got)
	}

	// Another person has not claimed it.
	code, out := e.ext(bob, http.MethodPut, "/api/amasser/locations", item)
	if code != http.StatusOK || !strings.Contains(out, `"unknown"`) {
		t.Errorf("bob: %d %s", code, out)
	}
}

// A request that writes takes a token of the write limit; a poll that finds
// only unknown decks does not.
func TestLocationsWriteLimit(t *testing.T) {
	e := newTrackEnv(t)
	d := e.decks(2)

	if code := e.mine(ada, d[0]); code != http.StatusNoContent {
		t.Fatalf("mine: %d", code)
	}

	for e.srv.allow(ada.ID) {
	}

	poll := `{"items":[{"deckId":"` + d[1] + `","location":"A1"}]}`
	write := `{"items":[{"deckId":"` + d[0] + `","location":"A1"}]}`

	// Not claimed: a poll, the write limit does not matter.
	if code, out := e.ext(
		ada,
		http.MethodPut,
		"/api/amasser/locations",
		poll,
	); code != http.StatusOK ||
		!strings.Contains(out, `"unknown"`) {
		t.Errorf("poll with no write tokens: %d %s", code, out)
	}

	code, _ := e.ext(ada, http.MethodPut, "/api/amasser/locations", write)
	if code != http.StatusTooManyRequests {
		t.Errorf("write with no write tokens: %d", code)
	}

	if got := e.locations(ada, d[0]); got["location"] != "" {
		t.Errorf("a refused write wrote: %v", got)
	}

	// Another person has a limit of their own.
	if code := e.mine(bob, d[0]); code != http.StatusNoContent {
		t.Fatalf("mine: %d", code)
	}

	if code, _ := e.ext(
		bob,
		http.MethodPut,
		"/api/amasser/locations",
		write,
	); code != http.StatusOK {
		t.Errorf("bob: %d", code)
	}
}

// A store that says invalid for an item (the person has the most texts) gives
// that item invalid and a 200 for the request, so the extension stops retrying.
func TestLocationsInvalidWhenFull(t *testing.T) {
	e := newTrackEnv(t)
	d := e.decks(1)[0]

	e.srv.track.store = fullStore{e.srv.track.store}

	if code := e.mine(ada, d); code != http.StatusNoContent {
		t.Fatalf("mine: %d", code)
	}

	code, out := e.ext(ada, http.MethodPut, "/api/amasser/locations",
		`{"items":[{"deckId":"`+d+`","location":"A1"}]}`)
	if code != http.StatusOK || !strings.Contains(out, `"invalid"`) {
		t.Errorf("full: %d %s", code, out)
	}
}

type fullStore struct{ tracking.Store }

func (fullStore) WriteLocations(
	_ context.Context,
	_ tracking.Person,
	items []tracking.LocationItem,
	_ func() bool,
) ([]tracking.LocationOutcome, error) {
	out := make([]tracking.LocationOutcome, len(items))
	for i := range out {
		out[i] = tracking.LocationInvalid
	}

	return out, nil
}

// blockingQueue holds each Enqueue until release is closed.
type blockingQueue struct {
	refresh.Queue
	started chan string
	release chan struct{}
}

func (q blockingQueue) Enqueue(
	ctx context.Context,
	id string,
	priority int,
) (deckdb.Request, error) {
	q.started <- id

	select {
	case <-q.release:
	case <-ctx.Done():
		return deckdb.Request{}, ctx.Err()
	}

	return q.Queue.Enqueue(ctx, id, priority)
}

// The answer of POST /api/amasser/mine goes out before the queue calls: the
// extension does not wait for them. A real server, because a recorder cannot
// tell when the client gets the answer.
func TestMineAnswersBeforeTheQueue(t *testing.T) {
	e := newTrackEnv(t)
	q := blockingQueue{Queue: e.queue, started: make(chan string, 1), release: make(chan struct{})}
	e.srv.queue = q

	released := false
	release := func() {
		if !released {
			released = true

			close(q.release)
		}
	}

	t.Cleanup(release)

	ts := httptest.NewServer(e.h)
	t.Cleanup(ts.Close)

	id := uuid.NewString()

	req, err := http.NewRequest(http.MethodPost, ts.URL+"/api/amasser/mine",
		strings.NewReader(`{"ids":["`+id+`"]}`))
	if err != nil {
		t.Fatal(err)
	}

	req.Header.Set("X-Forwarded-For", "203.0.113.9")
	req.AddCookie(&http.Cookie{Name: gate.Cookie, Value: "1"})
	req.Header.Set("Authorization", "Bearer "+e.token(ada))
	req.Header.Set("Origin", "chrome-extension://abcdefghijklmnop")
	req.Header.Set("Content-Type", "application/json")

	hc := &http.Client{Timeout: 5 * time.Second}

	resp, err := hc.Do(req)
	if err != nil {
		t.Fatalf("no answer while the queue is blocked: %v", err)
	}

	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status %d", resp.StatusCode)
	}

	// The queue is called (after the answer), and waits for the release.
	select {
	case got := <-q.started:
		if got != id {
			t.Errorf("queued %s", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the queue was not called")
	}

	if _, ok := e.queued(id); ok {
		t.Error("queued before the release")
	}

	release()

	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, ok := e.queued(id); ok {
			break
		}

		if time.Now().After(deadline) {
			t.Fatal("not queued after the release")
		}

		time.Sleep(10 * time.Millisecond)
	}
}
