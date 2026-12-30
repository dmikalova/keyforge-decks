package server

import (
	"net/http"
	"testing"

	"github.com/dmikalova/keyforge-decks/internal/web"
)

func viewCookieOf(t *testing.T, h http.Header) string {
	t.Helper()

	r := http.Response{Header: h}
	for _, c := range r.Cookies() {
		if c.Name == web.ViewCookie {
			return c.Value
		}
	}

	return ""
}

func TestViewSave(t *testing.T) {
	e := newTrackEnv(t)

	// A signed-in reader keeps the settings in the account, and a token that
	// the menu does not have is dropped.
	w := e.as(&ada, http.MethodPost, web.ViewPath, "no-rarity,bogus,together")
	if w.Code != http.StatusNoContent {
		t.Fatalf("save: %d %s", w.Code, w.Body)
	}

	if got := viewCookieOf(t, w.Header()); got != "no-rarity,together" {
		t.Errorf("cookie = %q", got)
	}

	if got, _ := e.store.ViewSettings(t.Context(), ada.ID); got != "no-rarity,together" {
		t.Errorf("account = %q", got)
	}

	// A reader who is not signed in gets the cookie only.
	w = e.as(nil, http.MethodPost, web.ViewPath, "no-peek")
	if w.Code != http.StatusNoContent || viewCookieOf(t, w.Header()) != "no-peek" {
		t.Errorf("anonymous save: %d, cookie %q", w.Code, viewCookieOf(t, w.Header()))
	}
}

func TestViewSync(t *testing.T) {
	e := newTrackEnv(t)

	if err := e.store.SetViewSettings(t.Context(), ada, "no-type"); err != nil {
		t.Fatal(err)
	}

	// A page on a new device gets the cookie of the account.
	w := e.as(&ada, http.MethodGet, "/", "", "Accept", "text/html")
	if got := viewCookieOf(t, w.Header()); got != "no-type" {
		t.Errorf("page cookie = %q", got)
	}

	// A patch of the search does not read the account.
	w = e.as(&ada, http.MethodGet, "/results?q=house%3Amars", "", "Accept", "text/event-stream")
	if got := viewCookieOf(t, w.Header()); got != "" {
		t.Errorf("patch cookie = %q", got)
	}
}
