package server

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dmikalova/login/client"
	"github.com/dmikalova/mklv-ui/gate"
)

const (
	chromeAgent  = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/150.0.0.0 Safari/537.36"
	discordAgent = "Mozilla/5.0 (compatible; Discordbot/2.0; +https://discordapp.com)"
)

// TestGate checks that a query page needs the script cookie, and that all
// other requests pass.
func TestGate(t *testing.T) {
	e := newEnv(t, Options{})
	deck := e.deckPath(e.firstDeck("house:mars"))

	get := func(target, agent, cookie string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, target, nil)
		r.Header.Set("User-Agent", agent)

		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: cookie, Value: "1"})
		}

		w := httptest.NewRecorder()
		e.h.ServeHTTP(w, r)

		return w
	}

	const search = "/?q=house%3Amars+sort%3Aname"

	for _, c := range []struct {
		name, target, agent, cookie string
		gated                       bool
	}{
		{"search", search, chromeAgent, "", true},
		{"no agent", search, "", "", true},
		{"sort", "/?sort=name", chromeAgent, "", true},
		{"deck with a query", deck + "?q=type%3Acreature", chromeAgent, "", true},
		{"script cookie", search, chromeAgent, gate.Cookie, false},
		{"session cookie", search, chromeAgent, client.CookieName, false},
		{"home", "/", chromeAgent, "", false},
		{"empty query", "/?q=", chromeAgent, "", false},
		{"deck", deck, chromeAgent, "", false},
		{"browse page", "/house/mars", chromeAgent, "", false},
		{"api", "/api/search?q=house%3Amars", "", "", false},
		{"batch", "/batch?q=house%3Amars&offset=3", chromeAgent, "", false},
		{"robots", "/robots.txt", chromeAgent, "", false},
	} {
		w := get(c.target, c.agent, c.cookie)
		if got := w.Code == http.StatusForbidden; got != c.gated {
			t.Errorf("%s: status %d, gated %t, want %t", c.name, w.Code, got, c.gated)
		}

		if c.gated && (w.Header().Get("Cache-Control") != "no-store" ||
			!bytes.Contains(w.Body.Bytes(), []byte(gate.Cookie+"=1"))) {
			t.Errorf("%s: a cache can keep the page, or it sets no cookie", c.name)
		}
	}

	// A link preview bot runs no scripts and must get the preview tags.
	for _, target := range []string{search, deck + "?q=type%3Acreature"} {
		w := get(target, discordAgent, "")
		if w.Code != http.StatusOK {
			t.Errorf("Discord on %s: status %d", target, w.Code)
		}

		expectContains(t, "Discord on "+target, w.Body.String(),
			`property="og:title"`, `property="og:image"`)
	}
}

// TestGateRedirectPage checks that the page the edge redirects to is a plain
// 200 that the edge may cache, and that it sets the cookie and only goes back
// to a path on the site.
func TestGateRedirectPage(t *testing.T) {
	e := newEnv(t, Options{})
	r := httptest.NewRequest(http.MethodGet, gate.RedirectPath, nil)
	r.Header.Set("User-Agent", chromeAgent)

	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", w.Code)
	}

	if cc := w.Header().Get("Cache-Control"); cc != "public, max-age=3600, s-maxage=86400" {
		t.Errorf("Cache-Control %q, want a public one", cc)
	}

	if len(w.Result().Cookies()) != 0 {
		t.Error("the page must set no cookie from the server, or the edge would cache it")
	}

	for _, want := range []string{gate.Cookie, "location.hash", "location.replace"} {
		if !bytes.Contains(w.Body.Bytes(), []byte(want)) {
			t.Errorf("page lacks %q", want)
		}
	}
}
