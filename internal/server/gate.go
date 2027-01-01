package server

import (
	"net/http"
	"strings"

	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/login/client"
	"github.com/dmikalova/mklv-ui/gate"
)

// gateConfig is the gate of the site: a query page needs the script cookie.
// A search costs much CPU, and a crawler with thousands of IPs passes every
// limit for each IP. It runs no scripts, so it stops at the gate.
//
// The Cloudflare edge runs the same check and sends a stopped request to
// gate.RedirectPath (infrastructure ADR 0015). Keep its rule equal to
// gateLevel.
var gateConfig = gate.Config{
	Title:  "KF Cards Decks",
	Task:   "search the decks",
	Domain: kfui.Domain,
	Pass:   []string{client.CookieName},
	Level:  gateLevel,
}

// gateLevel gives the clients that get r: a query page is for a client that
// runs scripts.
func gateLevel(r *http.Request) gate.Level {
	if !queryPage(r.URL.Path) {
		return gate.Open
	}

	if q := r.URL.Query(); q.Get("q") == "" && q.Get("sort") == "" {
		return gate.Open
	}

	return gate.Scripts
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
