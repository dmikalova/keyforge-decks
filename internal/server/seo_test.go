package server

import (
	"encoding/xml"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-data/deckdb"
)

var (
	canonicalRe = regexp.MustCompile(`<link rel="canonical" href="([^"]*)"`)
	ogURLRe     = regexp.MustCompile(`<meta property="og:url" content="([^"]*)"`)
)

// canonicalOf returns the canonical URL of a page, and "" if it has none.
// It fails if the page has more than one, or if og:url differs.
func canonicalOf(t *testing.T, body string) string {
	t.Helper()

	links := canonicalRe.FindAllStringSubmatch(body, -1)
	og := ogURLRe.FindAllStringSubmatch(body, -1)

	if len(links) > 1 || len(og) != len(links) {
		t.Fatalf("%d canonical links, %d og:url", len(links), len(og))
	}

	if len(links) == 0 {
		return ""
	}

	got := html.UnescapeString(links[0][1])
	if o := html.UnescapeString(og[0][1]); o != got {
		t.Errorf("og:url %q, canonical %q", o, got)
	}

	return got
}

func TestCanonical(t *testing.T) {
	e := newEnv(t, Options{})
	id := e.firstDeck("")

	for target, want := range map[string]string{
		"/":                                 "https://decks.keyforge.cards/",
		"/?utm_source=x&fbclid=y":           "https://decks.keyforge.cards/",
		"/?q=":                              "https://decks.keyforge.cards/",
		"/syntax":                           "https://decks.keyforge.cards/syntax",
		"/syntax?utm_source=x":              "https://decks.keyforge.cards/syntax",
		"/d/" + id:                          "https://decks.keyforge.cards/d/" + id,
		"/d/" + id + "?utm_source=x&q=mars": "https://decks.keyforge.cards/d/" + id,
		"/d/" + unknownID + "?utm_source=x": "https://decks.keyforge.cards/d/" + unknownID,
		"/?q=" + url.QueryEscape("house:Mars  set:woe") + "&utm_source=x&theme=dark": "https://decks.keyforge.cards/?q=" +
			url.QueryEscape("house:mars set:woe"),
	} {
		w := e.get(target)
		if w.Code != http.StatusOK {
			t.Errorf("%s: status %d", target, w.Code)

			continue
		}

		if got := canonicalOf(t, w.Body.String()); got != want {
			t.Errorf("%s: canonical %q, want %q", target, got, want)
		}
	}

	// The search page keeps its noindex with the canonical.
	expectContains(t, "query", e.get("/?q=house:mars").Body.String(), "noindex")
}

func TestCanonicalNotOnErrors(t *testing.T) {
	e := newEnv(t, Options{})

	e.get("/d/" + unknownID)
	e.queue.Finish(unknownID, deckdb.StatusMissing)

	w := e.get("/d/" + unknownID)
	if w.Code != http.StatusNotFound {
		t.Fatalf("status %d", w.Code)
	}

	if got := canonicalOf(t, w.Body.String()); got != "" {
		t.Errorf("404 page has the canonical %q", got)
	}
}

func TestSitemap(t *testing.T) {
	e := newEnv(t, Options{})

	w := e.get("/sitemap.xml")
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}

	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/xml") {
		t.Errorf("content type %q", ct)
	}

	var set struct {
		XMLName xml.Name `xml:"urlset"`
		URLs    []struct {
			Loc     string `xml:"loc"`
			LastMod string `xml:"lastmod"`
		} `xml:"url"`
	}

	if err := xml.Unmarshal(w.Body.Bytes(), &set); err != nil {
		t.Fatalf("parse: %v\n%s", err, w.Body)
	}

	var locs []string

	for _, u := range set.URLs {
		locs = append(locs, u.Loc)

		if u.LastMod != "" {
			t.Errorf("%s has the lastmod %q", u.Loc, u.LastMod)
		}
	}

	want := []string{"https://decks.keyforge.cards/", "https://decks.keyforge.cards/syntax"}
	if !slices.Equal(locs, want) {
		t.Errorf("urls %q, want %q", locs, want)
	}

	if w := e.get("/sitemaps/1.xml"); w.Code != http.StatusNotFound {
		t.Errorf("a part of a one-file sitemap: %d", w.Code)
	}
}

func TestRobots(t *testing.T) {
	e := newEnv(t, Options{})

	body := e.get("/robots.txt").Body.String()
	expectContains(t, "robots.txt", body,
		"\nSitemap: https://decks.keyforge.cards/sitemap.xml\n",
		"User-agent: GPTBot",
		"Content-Signal: search=yes, ai-train=no, ai-input=no",
		"Disallow: /*?",
	)
}
