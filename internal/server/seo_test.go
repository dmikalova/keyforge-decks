package server

import (
	"bytes"
	"encoding/xml"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-data/deckdb"

	"github.com/dmikalova/keyforge-decks/internal/web"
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
	deck := e.deckPath(id)

	for target, want := range map[string]string{
		"/":                                 "https://decks.keyforge.cards/",
		"/?utm_source=x&fbclid=y":           "https://decks.keyforge.cards/",
		"/?q=":                              "https://decks.keyforge.cards/",
		"/syntax":                           "https://decks.keyforge.cards/syntax",
		"/syntax?utm_source=x":              "https://decks.keyforge.cards/syntax",
		deck:                                "https://decks.keyforge.cards" + deck,
		deck + "?utm_source=x&q=mars":       "https://decks.keyforge.cards" + deck,
		"/d/" + unknownID + "?utm_source=x": "https://decks.keyforge.cards/d/" + unknownID,
		"/?q=" + url.QueryEscape("house:Mars  set:woe sort:name") + "&utm_source=x&theme=dark": "https://decks.keyforge.cards/?q=" +
			url.QueryEscape("house:mars and set:windsofexchange sort:name"),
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
	expectContains(t, "query", e.get("/?q=house:mars+sort:name").Body.String(), "noindex")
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

	// The home page and the search examples come first, then the browse
	// pages: each house, each set, and each house of each set.
	want := []string{"https://decks.keyforge.cards/", "https://decks.keyforge.cards/syntax"}
	if len(locs) < len(want) || !slices.Equal(locs[:len(want)], want) {
		t.Errorf("urls %q, want %q first", locs, want)
	}

	for _, w := range []string{
		"https://decks.keyforge.cards/house/mars",
		"https://decks.keyforge.cards/house/staralliance",
		"https://decks.keyforge.cards/set/windsofexchange",
		"https://decks.keyforge.cards/set/darktidings",
		"https://decks.keyforge.cards/set/windsofexchange/house/mars",
	} {
		if !slices.Contains(locs, w) {
			t.Errorf("no %s in the sitemap", w)
		}
	}

	browse := regexp.MustCompile(
		`^https://decks\.keyforge\.cards/(house/[a-z0-9]+|set/[a-z0-9]+(/house/[a-z0-9]+)?)$`,
	)

	for _, l := range locs[len(want):] {
		if !browse.MatchString(l) {
			t.Errorf("%s is not a browse page", l)
		}

		// Each page of the sitemap is a page for an index.
		path := strings.TrimPrefix(l, "https://decks.keyforge.cards")
		if w := e.get(path); w.Code != http.StatusOK ||
			strings.Contains(w.Header().Get("X-Robots-Tag"), "noindex") {
			t.Errorf("%s: %d %q", path, w.Code, w.Header().Get("X-Robots-Tag"))
		}
	}

	// No set has decks of the house Geistoid in the fixture, so the
	// sitemap does not list an empty page.
	if slices.ContainsFunc(locs, func(l string) bool { return strings.HasSuffix(l, "/geistoid") }) {
		t.Errorf("the sitemap lists a house without decks: %q", locs)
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
		"Disallow: /lab/",
		"Disallow: /cardart-overlay/",
		"Disallow: /enhanced/",
	)
}

// TestLabOverlayPage checks the card art overlay lab: it serves, with a noindex
// in the head and the robots tag, and the sitemap leaves it out.
func TestLabOverlayPage(t *testing.T) {
	e := newEnv(t, Options{})

	w := e.get("/lab/cardart-overlay")
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}

	expectContains(
		t,
		"lab page",
		w.Body.String(),
		`<meta name="robots" content="noindex`,
		"js/cardart-overlay.js",
		"js/cardart-overlay-lab.js",
	)

	if got := w.Header().Get("X-Robots-Tag"); !strings.Contains(got, "noindex") {
		t.Errorf("X-Robots-Tag %q", got)
	}

	if bytes.Contains(e.get("/sitemap.xml").Body.Bytes(), []byte("/lab/")) {
		t.Error("the sitemap lists the lab page")
	}
}

// TestDeckPageMeta checks the head of a deck page: a title and a
// description with the deck name, its houses and its set, og:type, one h1
// with the deck name, and the breadcrumbs.
func TestDeckPageMeta(t *testing.T) {
	e := newEnv(t, Options{})
	id := e.firstDeck("")

	d, ok := e.x.Deck(id)
	if !ok {
		t.Fatal("no deck")
	}

	body := e.get(e.deckPath(id)).Body.String()
	name := html.EscapeString(d.Name)

	expectContains(
		t,
		"deck page",
		body,
		"<title>"+name+"</title>",
		`<meta property="og:type" content="article">`,
		`<meta property="og:title" content="`+name+`">`,
		`"@type":"BreadcrumbList"`,
		`"item":"https://decks.keyforge.cards`+e.deckPath(id)+`"`,
		`"@type":"SearchAction"`,
		`<meta property="og:image" content="https://decks.keyforge.cards/d/`+id+`/decklist.webp?v=`,
		`<meta name="twitter:image" content="https://decks.keyforge.cards/d/`+id+`/decklist.webp?v=`,
		`<meta property="og:image:width" content="1200">`,
		`/d/`+id+`/decklist.webp?v=`,
	)

	if n := strings.Count(body, "<h1"); n != 1 {
		t.Errorf("%d h1 elements, want 1", n)
	}

	if !strings.Contains(body, "<h1>"+name+"</h1>") {
		t.Errorf("the h1 is not the deck name %q", d.Name)
	}

	want := "A KeyForge deck from " + html.EscapeString(web.NewSet(d.Set).Name)
	if m := descRe.FindStringSubmatch(body); m == nil || !strings.HasPrefix(m[1], want) {
		t.Errorf("deck page description %v, want the prefix %q", m, want)
	}

	// Discord shows alt text over the preview image.
	if strings.Contains(body, `og:image:alt`) {
		t.Error("the deck page has og:image:alt")
	}
}

// TestOneH1 checks that each page has one h1.
func TestOneH1(t *testing.T) {
	e := newEnv(t, Options{})

	for _, target := range []string{"/", "/?q=house:mars+sort:name", "/syntax", "/d/" + unknownID, "/nothing"} {
		if n := bytes.Count(e.get(target).Body.Bytes(), []byte("<h1")); n != 1 {
			t.Errorf("%s: %d h1 elements, want 1", target, n)
		}
	}
}

// TestNotFound checks the 404 page in the page shell.
func TestNotFound(t *testing.T) {
	e := newEnv(t, Options{})

	w := e.get("/nothing/here")
	if w.Code != http.StatusNotFound {
		t.Fatalf("status %d", w.Code)
	}

	expectContains(t, "404", w.Body.String(), `id="mk-header"`, "Page not found")

	if got := canonicalOf(t, w.Body.String()); got != "" {
		t.Errorf("404 page has the canonical %q", got)
	}
}

// TestTrailingSlash checks that a path with a trailing slash moves to the
// path without it, with the query.
func TestTrailingSlash(t *testing.T) {
	e := newEnv(t, Options{})

	for from, to := range map[string]string{
		"/syntax/":              "/syntax",
		"/syntax/?q=house:x":    "/syntax?q=house:x",
		"/d/" + unknownID + "/": "/d/" + unknownID,
	} {
		w := e.get(from)
		if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != to {
			t.Errorf("%s: %d %q, want 301 %q", from, w.Code, w.Header().Get("Location"), to)
		}
	}

	if w := e.get("/"); w.Code != http.StatusOK {
		t.Errorf("/: %d", w.Code)
	}
}

// TestSecurityHeaders checks the shared headers, HSTS on HTTPS, and the
// robot tag of a query.
func TestSecurityHeaders(t *testing.T) {
	e := newEnv(t, Options{})

	r := httptest.NewRequest(http.MethodGet, "/?q=house:mars", nil)
	r.Header.Set("X-Forwarded-Proto", "https")
	r.Header.Set("X-Forwarded-For", "203.0.113.9")

	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)

	for k, v := range map[string]string{
		"X-Content-Type-Options":    "nosniff",
		"Referrer-Policy":           "strict-origin-when-cross-origin",
		"X-Frame-Options":           "DENY",
		"Strict-Transport-Security": "max-age=63072000; includeSubDomains",
		"X-Robots-Tag":              "noindex, nofollow, noai, noimageai",
	} {
		if got := w.Header().Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}

	if got := e.get("/").Header().Get("Strict-Transport-Security"); got != "" {
		t.Errorf("HSTS on plain HTTP: %q", got)
	}
}
