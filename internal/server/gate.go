package server

import (
	_ "embed"
	"net/http"
	"strings"

	"github.com/dmikalova/login/client"
)

// gateCookie shows that the browser runs scripts. gate.html and decks.js set
// it. It is not a secret and it identifies nobody.
const gateCookie = "kf_decks_js"

//go:embed gate.html
var gatePage []byte

// previewAgents are parts of the user agents of the link preview bots, in
// lower case. They run no scripts, and a shared search must have a preview.
var previewAgents = []string{
	"discordbot", "slackbot", "twitterbot", "facebookexternalhit", "telegrambot",
	"whatsapp", "linkedinbot", "redditbot", "mastodon", "bluesky", "skypeuripreview",
}

// gate answers a query page with a small page that sets gateCookie and loads
// the URL again. A search costs much CPU, and a crawler with thousands of IPs
// passes every limit for each IP. It runs no scripts, so it stops here.
func gate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !gated(r) {
			next.ServeHTTP(w, r)

			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusForbidden)

		if r.Method != http.MethodHead {
			_, _ = w.Write(gatePage)
		}
	})
}

// gated reports whether r is a query page for a client that has not shown
// that it runs scripts.
func gated(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}

	if !queryPage(r.URL.Path) {
		return false
	}

	if q := r.URL.Query(); q.Get("q") == "" && q.Get("sort") == "" {
		return false
	}

	for _, name := range []string{gateCookie, client.CookieName} {
		if c, err := r.Cookie(name); err == nil && c.Value != "" {
			return false
		}
	}

	agent := strings.ToLower(r.UserAgent())
	for _, a := range previewAgents {
		if strings.Contains(agent, a) {
			return false
		}
	}

	return true
}

// queryPage reports whether path is the search page or a deck page. The
// parts of a deck page, such as its images and its status, are not pages.
func queryPage(path string) bool {
	if path == "/" {
		return true
	}

	deck, ok := strings.CutPrefix(path, "/d/")
	if !ok {
		return false
	}

	_, slug, _ := strings.Cut(strings.TrimSuffix(deck, "/"), "/")

	return slug != "status" && !strings.Contains(slug, "/") && !strings.HasPrefix(slug, "decklist.")
}

// gateRedirectPath is where the Cloudflare edge sends a request that gated
// would stop, with the URL of the request after a "#". The fragment never
// reaches the server, so the page is the same for everybody and the edge
// keeps it (infrastructure ADR 0015). It sets gateCookie and goes back.
const gateRedirectPath = "/_gate"

//go:embed gate_redirect.html
var gateRedirectPage []byte

// gateRedirect serves gateRedirectPage.
func gateRedirect(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600, s-maxage=86400")
	_, _ = w.Write(gateRedirectPage)
}
