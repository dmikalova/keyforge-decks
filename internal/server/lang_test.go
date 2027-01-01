package server

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-data/card"
	kfui "github.com/dmikalova/keyforge-ui"

	"github.com/dmikalova/keyforge-decks/internal/cards"
)

// germanEnv is a server with a German title, text and image of the first
// card of a deck. It returns the env, the deck ID and the English title.
func germanEnv(t *testing.T) (*env, string, string) {
	t.Helper()

	src := cards.NewSource("", nil, nil)
	e := newEnv(t, Options{Cards: src})

	id := e.firstDeck("")

	d, ok := e.x.Deck(id)
	if !ok || len(d.Cards) == 0 || d.Cards[0].Printing == nil {
		t.Fatal("the fixture deck has no card")
	}

	cp := d.Cards[0]
	src.SetLocales(cards.NewLocales([]*card.Localized{{
		Locale: "de", Cards: 10, Translated: 5,
		Printings: map[string]map[string]card.Localization{
			cp.Card.ID: {cp.Printing.Key(): {
				Title: "Deutscher Titel", Text: "Spielen: Deutscher Text.",
				Image: "de/test/001.webp",
			}},
		},
	}}))

	return e, id, cp.Card.Title
}

func TestDeckPageInGerman(t *testing.T) {
	e, id, _ := germanEnv(t)

	w := e.get(e.deckPath(id) + "?lang=de")
	expectContains(t, "the German deck page", w.Body.String(),
		`<html lang="de"`,
		`Deutscher Titel`,
		`Spielen: Deutscher Text.`,
		`images/cards/de/test/001.webp`,
		`hreflang="de"`,
		`hreflang="x-default"`,
		`data-mk-lang="de"`,
		`lang=de`,
	)

	if c := w.Result().
		Cookies(); len(c) != 1 || c[0].Name != kfui.LangCookie ||
		c[0].Value != "de" {
		t.Errorf("cookies = %v, want %s=de", c, kfui.LangCookie)
	}
}

func TestDeckPageEnglishByDefault(t *testing.T) {
	e, id, title := germanEnv(t)

	body := e.get(e.deckPath(id)).Body.String()
	if !strings.Contains(body, `<html lang="en"`) || strings.Contains(body, "Deutscher Titel") ||
		!strings.Contains(body, title) {
		t.Error("the deck page without a language is not English")
	}
}

func TestSearchPreviewsFollowTheCookie(t *testing.T) {
	e, _, _ := germanEnv(t)

	r := e.do(http.MethodGet, "/", nil)
	if bytes.Contains(r.Body.Bytes(), []byte("Deutscher Titel")) {
		t.Fatal("the search page without a language is German")
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: kfui.LangCookie, Value: "de"})

	w := e.serve(req)
	if !strings.Contains(w, "Deutscher Titel") {
		t.Error("the search page with the cookie is not German")
	}
}

// serve sends a request and returns the body.
func (e *env) serve(r *http.Request) string {
	e.t.Helper()

	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)

	return w.Body.String()
}
