package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dmikalova/login/client"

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
	w := e.as(&ada, http.MethodPost, web.ViewPath, "no-rarity.bogus.together")
	if w.Code != http.StatusNoContent {
		t.Fatalf("save: %d %s", w.Code, w.Body)
	}

	if got := viewCookieOf(t, w.Header()); got != "no-rarity.together" {
		t.Errorf("cookie = %q", got)
	}

	if got, _, _ := e.store.ViewSettings(t.Context(), ada.ID); got != "no-rarity.together" {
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

// The cookie value has no comma or space: net/http would quote it, and the
// script would read the quotes as part of the first and last token.
func TestViewCookieIsNotQuoted(t *testing.T) {
	e := newTrackEnv(t)

	w := e.as(nil, http.MethodPost, web.ViewPath, "no-rarity.together")
	if got := w.Header().
		Get("Set-Cookie"); !strings.HasPrefix(
		got,
		web.ViewCookie+"=no-rarity.together;",
	) {
		t.Errorf("Set-Cookie = %q", got)
	}
}

func TestViewReset(t *testing.T) {
	e := newTrackEnv(t)

	// A reset on one device is the account value "", and another device
	// takes it.
	if err := e.store.SetViewSettings(t.Context(), ada, ""); err != nil {
		t.Fatal(err)
	}

	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("Accept", "text/html")
	r.AddCookie(&http.Cookie{Name: web.ViewCookie, Value: "no-type"})
	r.AddCookie(&http.Cookie{Name: client.CookieName, Value: e.token(ada)})
	r.AddCookie(&http.Cookie{Name: gateCookie, Value: "1"})

	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)

	var found bool

	for _, c := range w.Result().Cookies() {
		if c.Name == web.ViewCookie {
			found = c.Value == ""
		}
	}

	if !found {
		t.Errorf("the reset did not reach the device: %v", w.Header()["Set-Cookie"])
	}
}
