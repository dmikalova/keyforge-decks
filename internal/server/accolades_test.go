package server

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/deckdb"
)

func TestAmasserAccoladesAPI(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")

	d, _ := e.x.Deck(id)
	hint := func(n int) string { return fmt.Sprintf(`{"decks":[{"id":%q,"accolades":%d}]}`, id, n) }
	post := func(body string) (int, string) {
		return e.ext(ada, http.MethodPost, "/api/amasser/accolades", body)
	}
	queued := func() bool {
		r, err := e.queue.Request(context.Background(), id)

		return err == nil && r.Priority == deckdb.PriorityRefresh
	}

	// The site trusts no hint: a deck that the person did not mark stays.
	if code, body := post(hint(d.Summary.Accolades + 1)); code != http.StatusOK ||
		body != `{"queued":0}`+"\n" || queued() {
		t.Fatalf("not mine: %d %s", code, body)
	}

	if err := e.store.SetMine(t.Context(), ada, id, true); err != nil {
		t.Fatal(err)
	}

	if code, body := post(hint(d.Summary.Accolades)); code != http.StatusOK ||
		body != `{"queued":0}`+"\n" || queued() {
		t.Fatalf("same count: %d %s", code, body)
	}

	if code, body := post(hint(d.Summary.Accolades + 1)); code != http.StatusOK ||
		body != `{"queued":1}`+"\n" || !queued() {
		t.Fatalf("more accolades: %d %s", code, body)
	}

	decks := make([]string, maxHintDecks+1)
	for i := range decks {
		decks[i] = fmt.Sprintf(`{"id":%q,"accolades":1}`, id)
	}

	if code, _ := post(`{"decks":[` + strings.Join(decks, ",") + `]}`); code !=
		http.StatusRequestEntityTooLarge {
		t.Errorf("too many decks: %d", code)
	}
}

func TestHintBudget(t *testing.T) {
	var b hintBudget

	day := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)

	if got := b.take("ada", hintsPerDay-1, day); got != hintsPerDay-1 {
		t.Fatalf("first take: %d", got)
	}

	if got := b.take("ada", 5, day); got != 1 {
		t.Errorf("past the budget: %d", got)
	}

	b.give("ada", 1)

	if got := b.take("ada", 5, day); got != 1 {
		t.Errorf("after a give: %d", got)
	}

	if got := b.take("bob", 5, day); got != 5 {
		t.Errorf("another person: %d", got)
	}

	if got := b.take("ada", 5, day.Add(24*time.Hour)); got != 5 {
		t.Errorf("the next day: %d", got)
	}
}
