package server

import (
	"bytes"
	"context"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/dmikalova/mklv-ui/lazylink"

	"github.com/dmikalova/keyforge-decks/internal/web"
)

var (
	titleRe = regexp.MustCompile(`<title>([^<]*)</title>`)
	h1Re    = regexp.MustCompile(`<h1[^>]*>([^<]*)</h1>`)
	descRe  = regexp.MustCompile(`<meta name="description" content="([^"]*)"`)
	deckRe  = regexp.MustCompile(`href="/d/([0-9a-f-]{36})(?:/[a-z0-9-]+)?"`)
)

// TestBrowsePages checks the head of each kind of browse page: the title,
// the one h1, the count line, the description, the canonical link, and no
// noindex.
func TestBrowsePages(t *testing.T) {
	e := newEnv(t, Options{})

	for _, c := range []struct {
		path, query, title, h1, desc string
	}{
		{
			"/house/mars", "house:mars",
			"Mars decks · KeyForge decks", "Mars decks", "with the house Mars",
		},
		{
			"/set/windsofexchange", "set:windsofexchange",
			"Winds of Exchange decks · KeyForge decks", "Winds of Exchange decks",
			"from Winds of Exchange (WoE)",
		},
		{
			"/set/windsofexchange/house/mars", "set:windsofexchange and house:mars",
			"Mars decks in Winds of Exchange · KeyForge decks", "Mars decks in Winds of Exchange",
			"from Winds of Exchange with the house Mars",
		},
	} {
		w := e.get(c.path)
		if w.Code != http.StatusOK {
			t.Errorf("%s: status %d", c.path, w.Code)

			continue
		}

		body := w.Body.String()

		res, err := e.x.Search(context.Background(), c.query, 0, web.FirstPageSize)
		if err != nil {
			t.Fatal(err)
		}

		if got := html.UnescapeString(titleRe.FindStringSubmatch(body)[1]); got != c.title {
			t.Errorf("%s: title %q, want %q", c.path, got, c.title)
		}

		h1s := h1Re.FindAllStringSubmatch(body, -1)
		if len(h1s) != 1 || h1s[0][1] != c.h1 {
			t.Errorf("%s: h1 %q, want one %q", c.path, h1s, c.h1)
		}

		desc := html.UnescapeString(descRe.FindStringSubmatch(body)[1])
		if !strings.Contains(desc, c.desc) || !strings.Contains(desc, commaInt(res.Total)) {
			t.Errorf("%s: description %q, want %q and %d", c.path, desc, c.desc, res.Total)
		}

		expectContains(t, c.path, body,
			"The catalog has "+commaInt(res.Total)+" decks",
			`"@type":"BreadcrumbList"`,
			`>`+c.query+`</textarea>`,
		)

		if got := canonicalOf(t, body); got != "https://decks.keyforge.cards"+c.path {
			t.Errorf("%s: canonical %q", c.path, got)
		}

		if strings.Contains(body, "noindex") ||
			strings.Contains(w.Header().Get("X-Robots-Tag"), "noindex") {
			t.Errorf("%s: noindex", c.path)
		}

		// The page shows the decks of the search of its query, in its order,
		// and links them to their deck pages.
		var want []string
		for _, d := range res.Decks {
			want = append(want, d.ID)
		}

		var got []string
		for _, m := range deckRe.FindAllStringSubmatch(body, -1) {
			if !slices.Contains(got, m[1]) {
				got = append(got, m[1])
			}
		}

		if !slices.Equal(got, want) {
			t.Errorf("%s: decks %q, want %q", c.path, got, want)
		}
	}

	// The page of a house in a set links to the page of the set in its
	// breadcrumbs. The heading is for screen readers only, so it has no link.
	combined := e.get("/set/windsofexchange/house/mars").Body.String()
	expectContains(
		t,
		"combined page",
		combined,
		`"item":"https://decks.keyforge.cards/set/windsofexchange","name":"Winds of Exchange decks"`,
	)
	expectContains(t, "combined page", combined, `class="browse-head mk-sr"`)

	// The server HTML has the first page of 3 decks. The infinite scroll loads
	// the rest.
	mars := e.get("/house/mars").Body.String()
	if n := strings.Count(mars, `<h2 class="preview-name"><a href="/d/`); n != 3 {
		t.Errorf("/house/mars: %d deck links, want 3", n)
	}
}

// commaInt writes a count with thousands commas, as the pages do.
func commaInt(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}

	return s
}

// TestBrowseRedirects checks that another form of a slug moves to the
// canonical path with a 301, with the query params.
func TestBrowseRedirects(t *testing.T) {
	e := newEnv(t, Options{})

	for from, to := range map[string]string{
		"/house/Mars":                     "/house/mars",
		"/house/MARS":                     "/house/mars",
		"/house/Star-Alliance":            "/house/staralliance",
		"/house/Star%20Alliance":          "/house/staralliance",
		"/set/WoE":                        "/set/windsofexchange",
		"/set/woe":                        "/set/windsofexchange",
		"/set/Winds-of-Exchange":          "/set/windsofexchange",
		"/set/WindsOfExchange?utm_x=1":    "/set/windsofexchange?utm_x=1",
		"/set/WoE/house/Mars":             "/set/windsofexchange/house/mars",
		"/set/windsofexchange/house/MARS": "/set/windsofexchange/house/mars",
		"/house/mars/":                    "/house/mars",
	} {
		w := e.get(from)
		if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != to {
			t.Errorf("%s: %d %q, want 301 %q", from, w.Code, w.Header().Get("Location"), to)
		}
	}
}

// TestBrowseNotFound checks that an unknown slug, a house or a set without
// decks, and a house without decks in a set get the 404 page without a
// canonical link.
func TestBrowseNotFound(t *testing.T) {
	e := newEnv(t, Options{})

	for _, path := range []string{
		"/house/nothing",
		"/house/geistoid",
		"/set/nothing",
		"/set/callofthearchons",
		"/set/darktidings/house/mars",
		"/set/nothing/house/mars",
		"/set/windsofexchange/house/nothing",
	} {
		w := e.get(path)
		if w.Code != http.StatusNotFound {
			t.Errorf("%s: status %d", path, w.Code)

			continue
		}

		if got := canonicalOf(t, w.Body.String()); got != "" {
			t.Errorf("%s: canonical %q on a 404", path, got)
		}
	}
}

// TestBrowseLinks checks the links that let a crawler find the browse
// pages: the sidebar of the home page and of a browse page, and the set and
// the houses of a deck page. A sidebar link to another query is a lazy
// link, and a query page keeps its noindex.
func TestBrowseLinks(t *testing.T) {
	e := newEnv(t, Options{})

	expectContains(t, "home", e.get("/").Body.String(),
		`href="/house/mars" role="button"`,
		`href="/set/windsofexchange" role="button"`,
	)

	house := e.get("/house/mars").Body.String()
	expectContains(t, "house page", house,
		`href="/set/windsofexchange/house/mars" role="button"`,
		// Removing the house leads to the home page.
		`href="/" role="button"`,
		`data-mk-href="`+lazylink.Encode("/?q=house%3Amars+and+house%3Abrobnar")+`"`,
	)

	id := e.firstDeck("house:mars set:woe")
	expectContains(t, "deck page", e.get(e.deckPath(id)).Body.String(),
		`<a class="chip set-chip" href="/set/windsofexchange"`,
		`<a class="chip house-chip" href="/house/mars"`,
	)

	expectContains(t, "query", e.get("/?q=house:mars+sort:name").Body.String(), "noindex")
}

// TestBrowsePathOf checks which queries have a browse page.
func TestBrowsePathOf(t *testing.T) {
	e := newEnv(t, Options{})

	for q, want := range map[string]string{
		"house:mars":                     "/house/mars",
		"house:\"Star Alliance\"":        "/house/staralliance",
		"set:WoE":                        "/set/windsofexchange",
		"house:mars set:woe":             "/set/windsofexchange/house/mars",
		"set:windsofexchange house:mars": "/set/windsofexchange/house/mars",
		"":                               "/",
		"house:mars house:brobnar":       "",
		"-house:mars":                    "",
		"house:mars sort:name":           "",
		"house:mars or house:dis":        "",
		"house:geistoid":                 "",
		"set:dt house:mars":              "",
		"house:mars ooze":                "",
		"houze:mars":                     "",
		"hous:mars":                      "/house/mars",
	} {
		got, ok := e.srv.browsePath(q)
		if got != want || ok != (want != "") {
			t.Errorf("%q: %q %v, want %q", q, got, ok, want)
		}
	}
}

// TestThinBrowsePage checks a page of a house in a set with thinDecks decks
// or fewer: it serves, with a noindex in the head and the robots tag, and
// its canonical. The sitemap leaves it out, and the sidebar links to the
// search page with a lazy link.
func TestThinBrowsePage(t *testing.T) {
	e := newEnv(t, Options{})

	const thin = "/set/darktidings/house/logos"

	w := e.get(thin)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}

	body := w.Body.String()
	expectContains(t, "thin page", body, `<meta name="robots" content="noindex`)

	if got := w.Header().Get("X-Robots-Tag"); !strings.Contains(got, "noindex") {
		t.Errorf("X-Robots-Tag %q", got)
	}

	if got := canonicalOf(t, body); got != "https://decks.keyforge.cards"+thin {
		t.Errorf("canonical %q", got)
	}

	if bytes.Contains(e.get("/sitemap.xml").Body.Bytes(), []byte(thin)) {
		t.Error("the sitemap lists the thin page")
	}

	set := e.get("/set/darktidings").Body.String()
	expectContains(
		t,
		"set page",
		set,
		`data-mk-href="`+lazylink.Encode("/?q=set%3Adarktidings+and+house%3Alogos")+`"`,
	)

	if strings.Contains(set, `href="`+thin+`"`) {
		t.Error("the sidebar links to the thin page")
	}

	// A page above the limit is for an index.
	big := e.get("/set/windsofexchange/house/mars")
	if bytes.Contains(big.Body.Bytes(), []byte("noindex")) ||
		strings.Contains(big.Header().Get("X-Robots-Tag"), "noindex") {
		t.Error("a page above the limit has a noindex")
	}
}

// TestSearchToBrowse checks that the search page of a browse query moves to
// the browse page with a 301, in any form the parser reads as the same
// query, with the other params. A query with more than the terms of a page
// stays a search page.
func TestSearchToBrowse(t *testing.T) {
	e := newEnv(t, Options{})

	for from, to := range map[string]string{
		"/?q=house:brobnar": "/house/brobnar",
		"/?q=HOUSE:Brobnar": "/house/brobnar",
		"/?q=" + url.QueryEscape(`house:"Star Alliance"`): "/house/staralliance",
		"/?q=set:WoE": "/set/windsofexchange",
		"/?q=set:woe": "/set/windsofexchange",
		"/?q=" + url.QueryEscape("set:woe house:mars"):      "/set/windsofexchange/house/mars",
		"/?q=" + url.QueryEscape("  house:Mars   set:WoE "): "/set/windsofexchange/house/mars",
		"/?q=house:mars&utm_source=x":                       "/house/mars?utm_source=x",
		// A thin page exists, so its query moves to it too.
		"/?q=" + url.QueryEscape("set:dt house:logos"): "/set/darktidings/house/logos",
	} {
		w := e.get(from)
		if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != to {
			t.Errorf("%s: %d %q, want 301 %q", from, w.Code, w.Header().Get("Location"), to)
		}
	}

	for _, target := range []string{
		"/",
		"/?q=",
		"/?q=" + url.QueryEscape("house:mars sort:name"),
		"/?q=" + url.QueryEscape("house:mars house:brobnar"),
		"/?q=" + url.QueryEscape("-house:mars"),
		"/?q=" + url.QueryEscape("house:mars ooze"),
		"/?q=house:geistoid",
		"/?q=" + url.QueryEscape("set:dt house:mars"),
	} {
		if w := e.get(target); w.Code != http.StatusOK {
			t.Errorf("%s: %d %q, want 200", target, w.Code, w.Header().Get("Location"))
		}
	}

	// ?sort= moves into the query first, so the page stays a search page.
	if w := e.get("/?q=house:mars&sort=name"); w.Code != http.StatusSeeOther {
		t.Errorf("sort param: %d", w.Code)
	}
}
