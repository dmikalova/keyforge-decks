package server

import (
	"bytes"
	"net/url"
	"strings"
	"testing"

	"github.com/dmikalova/mklv-ui/lazylink"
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
		`href="`+e.deckPath(id)+`" data-mk-href="`+
			lazylink.Encode(e.deckPath(id)+"?q="+url.QueryEscape(q))+`"`,
	)

	if strings.Contains(search, e.deckPath(id)+"?q=") {
		t.Error("the HTML has a deck URL for each query")
	}

	deck := e.get(e.deckPath(id) + "?q=" + url.QueryEscape(q)).Body.String()
	// The search bar keeps the query, so the reviewer can go back to it.
	expectContains(
		t,
		"deck page",
		deck,
		`class="card-row match"`,
		`>type:creature&gt;=1</textarea>`,
	)

	plain := e.get(e.deckPath(id)).Body.String()
	if strings.Contains(plain, `class="card-row match"`) ||
		strings.Contains(plain, `>type:creature`) {
		t.Error("a deck page without a query marks cards")
	}

	if bytes.Contains(e.get("/?q=house:mars").Body.Bytes(), []byte(`class="card-row match"`)) {
		t.Error("a query without a card condition marks cards")
	}
}
