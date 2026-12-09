package server

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-decks/internal/web"
)

// liveFrom sends a search bar request of a page in the background, and
// returns the channel of the response body.
func (e *env) liveFrom(page, q string) <-chan string {
	sig := url.QueryEscape(`{"q":` + quoteJSON(q) + `,"` + web.PageSignal + `":"` + page + `"}`)
	out := make(chan string, 1)

	go func() { out <- e.get("/results?op=type&datastar=" + sig).Body.String() }()

	return out
}

// waitRunning waits until n pages have a search that runs or waits.
func (e *env) waitRunning(n int) {
	e.t.Helper()

	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		if e.srv.replace.running() == n {
			return
		}

		time.Sleep(time.Millisecond)
	}

	e.t.Fatalf("%d pages with a search, want %d", e.srv.replace.running(), n)
}

// TestNewerSearchReplacesOlder checks that a newer search bar search of a
// page stops the older one, which waits for the slot, and that the search
// of another page waits on.
func TestNewerSearchReplacesOlder(t *testing.T) {
	e := newEnv(t, Options{Slots: 1})

	// Hold the only slot, so the searches wait.
	e.srv.slots <- struct{}{}

	older := e.liveFrom("p1", "house:mars")
	other := e.liveFrom("p2", "house:brobnar")
	e.waitRunning(2)

	newer := e.liveFrom("p1", "house:logos")

	select {
	case body := <-older:
		if strings.Contains(body, "kfdecks.update") {
			t.Errorf("the replaced search sent results: %s", body)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the older search of the page still waits for the slot")
	}

	select {
	case <-other:
		t.Fatal("the search of another page stopped")
	case <-time.After(20 * time.Millisecond):
	}

	<-e.srv.slots

	for name, ch := range map[string]<-chan string{"newer": newer, "other": other} {
		if body := <-ch; !strings.Contains(body, "kfdecks.update") {
			t.Errorf("the %s search sent no results: %q", name, body)
		}
	}

	e.waitRunning(0)
}

// TestSearchContextEnds checks that a search whose request ends while it
// waits for the slot stops with the context error, not errBusy, and
// takes no slot.
func TestSearchContextEnds(t *testing.T) {
	e := newEnv(t, Options{Slots: 1})
	e.srv.slots <- struct{}{}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()

	if _, err := e.srv.search(ctx, "house:mars", 0, 1); !errors.Is(err, errBusy) {
		t.Errorf("the timeout of the request: %v, want errBusy", err)
	}

	ctx, cancel = context.WithCancel(context.Background())
	cancel()

	if _, err := e.srv.search(ctx, "house:mars", 0, 1); !errors.Is(err, context.Canceled) {
		t.Errorf("an ended request: %v, want context.Canceled", err)
	}

	ctx, stop := context.WithCancelCause(context.Background())
	stop(errReplaced)

	if _, err := e.srv.search(ctx, "house:mars", 0, 1); !errors.Is(err, errReplaced) {
		t.Errorf("a replaced search: %v, want errReplaced", err)
	}

	if n := len(e.srv.slots); n != 1 {
		t.Errorf("%d slots taken, want 1", n)
	}
}

func TestReplacerWithoutPage(t *testing.T) {
	rp := newReplacer()
	ctx := context.Background()

	for _, page := range []string{"", strings.Repeat("x", maxPageID+1)} {
		got, done := rp.start(ctx, page)
		if got != ctx || rp.running() != 0 {
			t.Errorf("page %q: a new context or a run", page)
		}

		done()
	}
}

// TestSearchBarPageID checks that the search bar of the search page makes
// a page ID, and that the bar of another page does not.
func TestSearchBarPageID(t *testing.T) {
	e := newEnv(t, Options{})
	attr := "data-signals:" + web.PageSignal + "="

	if body := e.get("/").Body.String(); !strings.Contains(body, attr) {
		t.Errorf("the search page has no %s", attr)
	}

	if body := e.get("/syntax").Body.String(); strings.Contains(body, attr) {
		t.Errorf("the syntax page has %s", attr)
	}
}
