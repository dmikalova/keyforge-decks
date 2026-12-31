package server

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/dmikalova/login/client"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

// countingStore counts the reads of the settings, one for each read of the
// deck data of a page. fail makes them fail.
type countingStore struct {
	tracking.Store
	reads atomic.Int32
	fail  atomic.Bool
}

func (c *countingStore) Prefs(ctx context.Context, userID string) (tracking.ViewPrefs, error) {
	c.reads.Add(1)

	if c.fail.Load() {
		return tracking.ViewPrefs{}, errors.New("read failed")
	}

	return c.Store.Prefs(ctx, userID)
}

// TestPageReadsOnce checks that each page reads the deck data of the reader
// one time, and that a failed read is not tried again for the same page.
func TestPageReadsOnce(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	mem := tracking.NewMemory()
	store := &countingStore{Store: mem}
	auth := client.New(client.Config{Keys: client.StaticKeys{"k1": pub}})
	e := &trackEnv{
		env:   newEnv(t, Options{Tracking: store, Auth: auth}),
		store: mem, priv: priv,
	}
	id := e.firstDeck("")

	if err := mem.SetNote(t.Context(), ada, id, "My first note"); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"/", e.deckPath(id), "/syntax", "/u/" + ada.ID} {
		store.reads.Store(0)

		w := e.as(&ada, http.MethodGet, path, "")
		if n := store.reads.Load(); w.Code != http.StatusOK || n != 1 {
			t.Errorf("%s: status %d with %d reads, want 200 with 1", path, w.Code, n)
		}
	}

	page := func() string { return e.as(&ada, http.MethodGet, e.deckPath(id), "").Body.String() }
	expectContains(t, "note", page(), "My first note")

	store.fail.Store(true)
	store.reads.Store(0)

	body := page()
	if n := store.reads.Load(); n != 1 || strings.Contains(body, "My first note") {
		t.Errorf("a failed read: %d reads, want 1 and no note", n)
	}

	expectContains(t, "failed read", body, "not available now")

	store.reads.Store(0)
	e.as(nil, http.MethodGet, "/", "")

	if n := store.reads.Load(); n != 0 {
		t.Errorf("a signed-out page made %d reads", n)
	}
}
