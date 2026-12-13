package server

import (
	"bytes"
	"net/url"
	"strings"
	"testing"
)

// TestCardMatchMarks checks that the search tiles and the deck page mark
// the cards that a card condition of the query matches.
func TestCardMatchMarks(t *testing.T) {
	e := newEnv(t, Options{})
	q := "type:creature>=1"
	id := e.firstDeck(q)

	search := e.get("/?q=" + url.QueryEscape(q)).Body.String()
	expectContains(t, "search page", search,
		`class="card-row match"`,
		e.deckPath(id)+"?q=",
	)

	deck := e.get(e.deckPath(id) + "?q=" + url.QueryEscape(q)).Body.String()
	expectContains(t, "deck page", deck, `class="card-row match"`, `class="match-note"`)

	plain := e.get(e.deckPath(id)).Body.String()
	if strings.Contains(plain, `class="card-row match"`) ||
		strings.Contains(plain, `class="match-note"`) {
		t.Error("a deck page without a query marks cards")
	}

	if bytes.Contains(e.get("/?q=house:mars").Body.Bytes(), []byte(`class="card-row match"`)) {
		t.Error("a query without a card condition marks cards")
	}
}
