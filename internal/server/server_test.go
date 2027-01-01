package server

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/deckdb"
	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/mklv-ui/gate"
	"github.com/dmikalova/mklv-ui/ratelimit"

	"github.com/dmikalova/keyforge-decks/internal/catalog"
	"github.com/dmikalova/keyforge-decks/internal/fixture"
	"github.com/dmikalova/keyforge-decks/internal/refresh"
	"github.com/dmikalova/keyforge-decks/internal/web"
)

// unknownID is a deck ID that the fixture does not have.
const unknownID = "00000000-0000-4000-8000-000000000000"

// fakeDelta serves delta rows.
type fakeDelta struct {
	mu   sync.Mutex
	rows []deckindex.DeltaRow
	err  error
}

func (f *fakeDelta) DeltaAfter(
	_ context.Context,
	seq int64,
	limit int,
) ([]deckindex.DeltaRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.err != nil {
		return nil, f.err
	}

	var out []deckindex.DeltaRow

	for _, r := range f.rows {
		if r.Seq > seq && len(out) < limit {
			out = append(out, r)
		}
	}

	return out, nil
}

func (f *fakeDelta) add(r deckindex.DeltaRow) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.rows = append(f.rows, r)
}

// env is a server on the fixture, with a memory queue and a fake delta.
type env struct {
	t     *testing.T
	x     *deckindex.Index
	cat   *catalog.Catalog
	queue *refresh.Memory
	delta *fakeDelta
	srv   *Server
	h     http.Handler
	now   time.Time
}

func newEnv(t *testing.T, o Options) *env {
	t.Helper()

	x, err := fixture.Index()
	if err != nil {
		t.Fatal(err)
	}

	return newEnvIndex(t, x, o)
}

// newEnvIndex is newEnv with another deck index.
func newEnvIndex(t *testing.T, x *deckindex.Index, o Options) *env {
	t.Helper()

	e := &env{t: t, x: x, delta: &fakeDelta{}, queue: refresh.NewMemory(), now: time.Now()}
	e.cat = catalog.New(x, e.delta, nil)

	o.Catalog = e.cat
	if o.Queue == nil {
		o.Queue = e.queue
	}

	o.Now = func() time.Time { return e.now }
	o.Seed = func() uint64 { return 42 }
	e.srv = New(o)
	e.h = e.srv.Handler()

	return e
}

// do sends a request and returns the response.
func (e *env) do(method, target string, body io.Reader) *httptest.ResponseRecorder {
	e.t.Helper()

	r := httptest.NewRequest(method, target, body)
	r.Header.Set("X-Forwarded-For", "203.0.113.9")
	r.AddCookie(&http.Cookie{Name: gate.Cookie, Value: "1"})

	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)

	return w
}

func (e *env) get(target string) *httptest.ResponseRecorder {
	return e.do(http.MethodGet, target, nil)
}

// live sends a Datastar request with the bar's query.
func (e *env) live(target, q string) string {
	e.t.Helper()

	sep := "?"
	if strings.Contains(target, "?") {
		sep = "&"
	}

	sig := url.QueryEscape(`{"q":` + quoteJSON(q) + `}`)
	w := e.get(target + sep + "datastar=" + sig)

	if w.Code != http.StatusOK {
		e.t.Fatalf("%s: %d %s", target, w.Code, w.Body)
	}

	return w.Body.String()
}

func quoteJSON(s string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`) + `"`
}

// firstDeck returns the ID of the first deck of a query.
func (e *env) firstDeck(q string) string {
	e.t.Helper()

	res, err := e.x.Search(context.Background(), q, 0, 1)
	if err != nil || len(res.Decks) == 0 {
		e.t.Fatalf("search %q: %v", q, err)
	}

	return res.Decks[0].ID
}

// deckPath returns the canonical path of a deck page: the ID and the slug
// of the deck name.
func (e *env) deckPath(id string) string {
	e.t.Helper()

	d, ok := e.x.Deck(id)
	if !ok {
		e.t.Fatalf("no deck %s", id)
	}

	return web.DeckURL(id, d.Name)
}

func expectContains(t *testing.T, label, body string, wants ...string) {
	t.Helper()

	for _, w := range wants {
		if !strings.Contains(body, w) {
			t.Errorf("%s: no %q in it", label, w)
		}
	}
}

func TestSearchPage(t *testing.T) {
	e := newEnv(t, Options{})

	w := e.get("/")
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}

	body := w.Body.String()
	if n := strings.Count(body, `class="preview"`); n != 3 {
		t.Errorf("%d rows, want 3", n)
	}

	expectContains(t, "first sentinel", body, "offset=3&#39;)")

	if strings.Contains(body, `class="banner"`) {
		t.Error("the search page has the banner of the crawl")
	}

	expectContains(
		t,
		"search page",
		body,
		"2,000</strong> decks",
		"Winds of Exchange",
		`data-on-intersect__once`,
		`data-mk-src="/syntax/content"`,
		"<title>KeyForge decks</title>",
		`<h1 class="mk-sr">KeyForge decks</h1>`,
		`rel="icon"`,
		// The theme CSS is in the page (mklv-ui layout).
		"--primary:",
		`id="mk-header"`,
		`<span class="mk-name">Decks</span>`,
		`fill="var(--primary-container)"`,
		`"@type":"SearchAction"`,
		`"target":"https://decks.keyforge.cards/?q={search_term_string}"`,
		"Ghost Galaxy",
		`href="https://keyforge.cards/credits"`,
		// The count is a polite live region, and the skip link jumps to the
		// results.
		`<p id="count" class="count" role="status" aria-atomic="true">`,
		`<a class="mk-skip" href="#result-list">Skip to results</a>`,
		`<section id="result-list" class="results">`,
		`placeholder="Try `,
	)

	if n := strings.Count(body, "<h1"); n != 1 {
		t.Errorf("%d h1 elements, want 1", n)
	}

	if strings.Contains(body, "<footer") {
		t.Error("the page has a footer")
	}

	if strings.Contains(body, `id="mk-feedback"`) {
		t.Error("the feedback form shows without a webhook")
	}
}

// TestSearchExamplesPage checks that the old /syntax path still serves the
// page, under its new name.
func TestSearchExamplesPage(t *testing.T) {
	e := newEnv(t, Options{})

	w := e.get("/syntax")
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}

	body := w.Body.String()
	expectContains(t, "search examples page", body,
		"<title>Search examples · KeyForge decks</title>",
		`<h1 id="syntax-title">Search examples</h1>`,
		`data-intro-always="decks.intro"`,
	)

	if strings.Contains(body, "Query syntax") {
		t.Error("the page still says Query syntax")
	}

	// The search page has the quick examples for a first visit. The dialog is
	// open in the HTML, so it paints with the page, also without JavaScript.
	// Its close button is a dialog form, and the script right after it
	// closes it for a reader who has seen it.
	for _, path := range []string{"/", "/?q=" + url.QueryEscape("house:mars set:woe sort:name")} {
		body := e.get(path).Body.String()
		expectContains(t, path, body,
			`<dialog id="intro"`,
			`data-mk-beside open>`,
			`<form method="dialog"><button type="submit"`,
			`</dialog><script>`,
			`data-intro-key="kfdecks.intro"`,
		)
	}
}

func TestSearchQuery(t *testing.T) {
	e := newEnv(t, Options{})

	body := e.get("/?q=" + url.QueryEscape("house:Mars  set:woe sort:name")).Body.String()
	expectContains(
		t,
		"query",
		body,
		`>house:mars and set:windsofexchange sort:name</textarea>`,
		`noindex`,
		`class="active"`,
		`data-term="set:WoE"`,
	)

	body = e.get("/?q=" + url.QueryEscape("houze:mars")).Body.String()
	expectContains(
		t,
		"error",
		body,
		`Unknown field`,
		`<mark>houze</mark>`,
		"Did you mean <code>house</code>",
	)

	body = e.get("/?q=" + url.QueryEscape("name:zzzzzzzz")).Body.String()
	expectContains(t, "empty", body, "No deck matches the query.")

	body = e.get("/?q=" + url.QueryEscape("accolades")).Body.String()
	expectContains(t, "field hint", body, "Did you mean <code>accolade:</code>?")
}

func TestSearchRedirects(t *testing.T) {
	e := newEnv(t, Options{})

	for q, want := range map[string]string{
		unknownID: "/d/" + unknownID,
		"https://www.keyforgegame.com/deck-details/" + strings.ToUpper(unknownID) + "?x=1": "/d/" + unknownID,
		"https://decksofkeyforge.com/decks/" + strings.ReplaceAll(unknownID, "-", ""):      "/d/" + unknownID,
	} {
		w := e.get("/?q=" + url.QueryEscape(q))
		if w.Code != http.StatusSeeOther || w.Header().Get("Location") != want {
			t.Errorf("%q: %d %q", q, w.Code, w.Header().Get("Location"))
		}
	}

	w := e.get("/?q=house%3Amars&sort=name")
	if w.Header().Get("Location") != "/?q=house%3Amars+sort%3Aname" {
		t.Errorf("sort redirect %q", w.Header().Get("Location"))
	}

	w = e.get("/?q=" + url.QueryEscape("house:mars sort:random"))
	if loc := w.Header().Get("Location"); w.Code != http.StatusSeeOther ||
		!regexp.MustCompile(`^/\?q=house%3Amars\+sort%3Arandom%28\d+%29$`).MatchString(loc) {
		t.Errorf("random redirect %d %q", w.Code, loc)
	}

	if w = e.get("/?q=" + url.QueryEscape("sort:random(5)")); w.Code != http.StatusOK {
		t.Errorf("seeded random: %d %q", w.Code, w.Header().Get("Location"))
	}
}

func TestBatch(t *testing.T) {
	e := newEnv(t, Options{})

	// The page has 3 decks, so the batches start at 3 and have 12 each:
	// 3, 15, 27, ...
	body := e.get("/batch?q=&offset=3").Body.String()
	if n := strings.Count(body, `class="preview"`); n != 12 {
		t.Errorf("%d rows, want 12", n)
	}

	expectContains(t, "batch", body, "selector #decks", "mode append", "offset=15")

	body = e.get("/batch?q=&offset=15").Body.String()
	expectContains(t, "second batch", body, "offset=27")

	// The fixture has 2000 decks, so this batch is the last one.
	body = e.get("/batch?q=&offset=" + strconv.Itoa(2000-web.BatchSize)).Body.String()
	if strings.Contains(body, "offset=2000") ||
		!strings.Contains(body, `<div id="sentinel"></div>`) {
		t.Errorf("last batch has a next batch: %s", body)
	}

	for _, target := range []string{"/batch?q=&offset=x", "/batch?q=&offset=-1", "/batch?q=hous:x&offset=0"} {
		if w := e.get(target); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", target, w.Code)
		}
	}
}

func TestLive(t *testing.T) {
	e := newEnv(t, Options{})

	body := e.live("/results?op=type", "house:mars")
	expectContains(t, "type", body, `id="results"`, "kfdecks.update", `"push":false`)

	if strings.Contains(body, "datastar-patch-signals") {
		t.Error("typing rewrites the bar")
	}

	body = e.live("/results?op=type", "houze:mars")
	expectContains(t, "type error", body, "qerror", "Did you mean house?")

	if strings.Contains(body, `id="results"`) {
		t.Error("a typing error replaces the results")
	}

	body = e.live("/results?op=commit", "House:Mars")
	expectContains(t, "commit", body, `"q":"house:mars"`, `"push":true`)

	body = e.live("/results?op=commit", unknownID)
	expectContains(t, "commit a deck ID", body, "/d/"+unknownID)

	body = e.live("/results?op=toggle&term="+url.QueryEscape("set:WoE"), "house:mars")
	expectContains(t, "toggle on", body, `"q":"house:mars and set:windsofexchange"`)

	body = e.live(
		"/results?op=toggle&term="+url.QueryEscape("set:WoE"),
		"house:mars set:windsofexchange",
	)
	expectContains(t, "toggle off", body, `"q":"house:mars"`)

	body = e.live("/results?op=sort&key=random", "house:mars sort:name order:asc")
	expectContains(t, "sort", body, `"q":"house:mars sort:random(42)"`)

	body = e.live("/results?op=sort&key=registered", "house:mars sort:name")
	expectContains(t, "default sort", body, `"q":"house:mars"`)

	if w := e.get("/results?op=type&datastar=not-json"); w.Code != http.StatusBadRequest {
		t.Errorf("bad signals: %d", w.Code)
	}
}

func TestDeckPage(t *testing.T) {
	e := newEnv(t, Options{})
	id := e.firstDeck("is:accoladed")

	w := e.get(e.deckPath(id))
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}

	body := w.Body.String()
	expectContains(
		t,
		"deck",
		body,
		"https://www.keyforgegame.com/deck-details/"+id,
		"https://decksofkeyforge.com/decks/"+id,
		"https://gallery.keyforge.cards/card/",
		`data-mk-peek="#card-0" data-mk-peek-open`,
		`<template id="card-0"><div class="mk-card"><figure class="mk-card-image"><img src="https://storage.googleapis.com/`,
		`<dl class="kf-cv-facts">`,
		`style="background-image:url(/static/kfui/previews/decklist-blank.webp?v=`,
		`<h2 class="mk-card-title"><a href="https://gallery.keyforge.cards/card/`,
		"Data as of",
		"Refresh accolades",
		"Accolades",
		`class="house"`,
	)

	if n := strings.Count(body, `class="card-row"`); n < 36 {
		t.Errorf("%d card rows", n)
	}

	// A ?card= link previews that card and keeps the deck page canonical.
	link := regexp.MustCompile(`data-mk-peek-link="([^"]+)"`).FindStringSubmatch(body)
	if link == nil {
		t.Fatal("no card link")
	}

	linked := e.get(e.deckPath(id) + "?card=" + link[1]).Body.String()
	expectContains(
		t,
		"linked deck",
		linked,
		`<meta property="og:image" content="https://storage.googleapis.com/mklv-keyforge-cards-public/images/cards/`,
		`<meta property="og:image:width" content="300"`,
	)

	canon := e.deckPath(id)
	if canon == "/d/"+id {
		t.Fatalf("no slug in %s", canon)
	}

	for _, target := range []string{
		"/d/" + strings.ToUpper(strings.ReplaceAll(id, "-", "")),
		"/d/" + id,
		"/d/" + id + "/wrong-name",
		"/d/" + id + "/status",
		"/d/" + strings.ToUpper(id) + strings.TrimPrefix(canon, "/d/"+id),
	} {
		w = e.get(target)
		if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != canon {
			t.Errorf("%s: redirect %d %q", target, w.Code, w.Header().Get("Location"))
		}
	}

	// A missing deck has no name: a slug moves to the ID alone.
	w = e.get("/d/" + unknownID + "/some-name")
	if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != "/d/"+unknownID {
		t.Errorf("missing deck slug: %d %q", w.Code, w.Header().Get("Location"))
	}

	for _, target := range []string{"/d/not-a-deck", "/d/not-a-deck/status", "/d/not-a-deck/x"} {
		if w := e.get(target); w.Code != http.StatusNotFound {
			t.Errorf("%s: %d", target, w.Code)
		}
	}
}

func TestDeckPageWithoutQueue(t *testing.T) {
	e := newEnv(t, Options{})
	e.srv.queue = nil

	body := e.get(e.deckPath(e.firstDeck(""))).Body.String()
	if strings.Contains(body, "Refresh accolades") {
		t.Error("the refresh button shows without a queue")
	}

	body = e.get("/d/" + unknownID).Body.String()
	expectContains(t, "missing without a queue", body, "this server takes no requests")

	body = e.do(http.MethodPost, "/d/"+e.firstDeck("")+"/refresh", nil).Body.String()
	expectContains(t, "refresh without a queue", body, "refresh-off")
}

func TestRefresh(t *testing.T) {
	e := newEnv(t, Options{})
	id := e.firstDeck("")
	fetched, _ := e.x.Fetched(id)

	body := e.do(http.MethodPost, "/d/"+id+"/refresh", nil).Body.String()
	expectContains(t, "refresh", body, "Refresh queued", "data-on-interval__duration.3s",
		"/d/"+id+"/status?since="+itoa64(fetched.Unix()))

	if r, err := e.queue.Request(
		context.Background(),
		id,
	); err != nil ||
		r.Priority != deckdb.PriorityRefresh {
		t.Errorf("queue: %+v %v", r, err)
	}

	// No newer fetch yet: the poll sends nothing.
	status := "/d/" + id + "/status?since=" + itoa64(
		fetched.Unix(),
	) + "&start=" + itoa64(
		e.now.Unix(),
	)
	if body := e.get(status).Body.String(); strings.Contains(body, "datastar") {
		t.Errorf("poll before the fetch: %s", body)
	}

	// The crawler fetches the deck: a delta row with a newer fetch.
	row := deltaRow(e, id, fetched.Add(time.Hour))
	e.delta.add(row)

	if _, err := e.cat.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}

	expectContains(t, "poll after the fetch", e.get(status).Body.String(), "location.reload()")

	e.queue.Finish(id, deckdb.StatusDone)

	body = e.do(http.MethodPost, "/d/"+id+"/refresh", nil).Body.String()
	expectContains(t, "too soon", body, "refreshed in the last 24 hours")

	if w := e.do(http.MethodPost, "/d/"+unknownID+"/refresh", nil); w.Code != http.StatusNotFound {
		t.Errorf("refresh of a missing deck: %d", w.Code)
	}

	if w := e.do(http.MethodPost, "/d/x/refresh", nil); w.Code != http.StatusNotFound {
		t.Errorf("refresh of a bad ID: %d", w.Code)
	}
}

func TestRefreshQueueStates(t *testing.T) {
	e := newEnv(t, Options{})
	id := e.firstDeck("")

	e.queue.Max = 1
	if _, err := e.queue.Enqueue(
		context.Background(),
		unknownID,
		deckdb.PriorityMissing,
	); err != nil {
		t.Fatal(err)
	}

	body := e.do(http.MethodPost, "/d/"+id+"/refresh", nil).Body.String()
	expectContains(t, "full", body, "The refresh queue is full")

	fetched, _ := e.x.Fetched(id)
	e.srv.queue = failingQueue{}

	body = e.do(http.MethodPost, "/d/"+id+"/refresh", nil).Body.String()
	expectContains(t, "error", body, "did not go through")

	body = e.get(
		"/d/" + id + "/status?since=" + itoa64(fetched.Unix()) + "&start=" + itoa64(e.now.Unix()),
	).Body.String()
	if strings.Contains(body, "datastar") {
		t.Errorf("a queue error stops the poll: %s", body)
	}
}

// failingQueue fails every call, as a database without the tables.
type failingQueue struct{}

func (failingQueue) Enqueue(context.Context, string, int) (deckdb.Request, error) {
	return deckdb.Request{}, errors.New(`relation "deck_refresh" does not exist`)
}

func (failingQueue) Request(context.Context, string) (deckdb.Request, error) {
	return deckdb.Request{}, errors.New(`relation "deck_refresh" does not exist`)
}

func TestMissingDeck(t *testing.T) {
	e := newEnv(t, Options{})

	w := e.get("/d/" + unknownID)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}

	expectContains(t, "missing", w.Body.String(), "not indexed yet", "hourglass", "noindex",
		"/d/"+unknownID+"/status?since=0")

	status := "/d/" + unknownID + "/status?since=0&start=" + itoa64(e.now.Unix())
	if body := e.get(status).Body.String(); strings.Contains(body, "datastar") {
		t.Errorf("poll while queued: %s", body)
	}

	// The poll gives up after maxWait.
	late := "/d/" + unknownID + "/status?since=0&start=" + itoa64(
		e.now.Add(-maxWait-time.Minute).Unix(),
	)
	expectContains(t, "slow", e.get(late).Body.String(), "still queued")

	// Master Vault has no such deck.
	e.queue.Finish(unknownID, deckdb.StatusMissing)
	expectContains(
		t,
		"poll of a missing deck",
		e.get(status).Body.String(),
		"Master Vault has no deck",
	)

	w = e.get("/d/" + unknownID)
	if w.Code != http.StatusNotFound {
		t.Errorf("missing deck status %d", w.Code)
	}

	expectContains(t, "missing page", w.Body.String(), "Master Vault has no deck")

	// More visits do not queue the bad ID again: it waits out its backoff.
	for range 3 {
		if w := e.get("/d/" + unknownID); w.Code != http.StatusNotFound {
			t.Errorf("visit of a missing deck: %d", w.Code)
		}
	}

	if r, _ := e.queue.Request(context.Background(), unknownID); r.Status != deckdb.StatusMissing ||
		r.Misses != 1 {
		t.Errorf("a visit queued the missing deck again: %+v", r)
	}

	e.queue.Finish(unknownID, deckdb.StatusFailed)
	expectContains(t, "failed", e.get(status).Body.String(), "could not fetch")
	expectContains(t, "failed page", e.get("/d/"+unknownID).Body.String(), "could not fetch")

	// The crawler fetched it, and the delta brings it.
	e.queue.Finish(unknownID, deckdb.StatusDone)
	expectContains(t, "done page", e.get("/d/"+unknownID).Body.String(), "hourglass")

	e.delta.add(deltaRow(e, unknownID, time.Now()))

	if _, err := e.cat.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}

	expectContains(t, "poll after the delta", e.get(status).Body.String(), "location.reload()")

	// The reload of the page moves to the slug of the new deck.
	w = e.get("/d/" + unknownID)
	if loc := w.Header().Get("Location"); w.Code != http.StatusMovedPermanently ||
		loc != "/d/"+unknownID+"/a-delta-deck" {
		t.Fatalf("reload after the delta: %d %q", w.Code, loc)
	}

	if w := e.get(w.Header().Get("Location")); w.Code != http.StatusOK ||
		!bytes.Contains(w.Body.Bytes(), []byte("A Delta Deck")) {
		t.Errorf("deck after the delta: %d", w.Code)
	}
}

// deltaRow makes a delta row of a deck with the cards of the first deck of
// the fixture.
func deltaRow(e *env, id string, fetched time.Time) deckindex.DeltaRow {
	v, _ := e.x.Deck(e.firstDeck(""))
	d := deckindex.Deck{
		ID:        id,
		Name:      "A Delta Deck",
		Expansion: v.Set.Expansion,
		Fetched:   fetched.UTC(),
	}

	for _, h := range v.Houses {
		d.Houses = append(d.Houses, e.x.HouseName(h))
	}

	for _, c := range v.Cards {
		d.Cards = append(d.Cards, c.Print.MVID)
	}

	return deckindex.DeltaRow{Seq: e.x.DeltaSeq() + 1, Deck: d}
}

func itoa64(n int64) string { return strconv.FormatInt(n, 10) }

func TestHealthAndApply(t *testing.T) {
	e := newEnv(t, Options{})

	w := e.get("/health")
	expectContains(t, "health", w.Body.String(), "ok decks=2000")

	e.delta.add(deltaRow(e, unknownID, time.Now()))

	w = e.do(http.MethodPost, "/admin/apply-delta", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("apply: %d %s", w.Code, w.Body)
	}

	expectContains(t, "apply", w.Body.String(), "applied 1 rows", "decks=2001")

	// A health check applies the new rows before it answers, while Cloud
	// Run still gives the instance CPU.
	e.delta.add(deltaRow(e, "00000000-0000-4000-8000-0000000000aa", time.Now()))
	expectContains(t, "health apply", e.get("/health").Body.String(), "ok decks=2002")

	e.delta.err = errors.New("no table")
	if w := e.get("/admin/apply-delta"); w.Code != http.StatusBadGateway {
		t.Errorf("apply error: %d", w.Code)
	}

	off := newEnv(t, Options{})
	off.cat = catalog.New(off.x, nil, nil)
	off.srv.cat = off.cat

	if w := off.get("/admin/apply-delta"); w.Code != http.StatusServiceUnavailable {
		t.Errorf("apply without a delta: %d", w.Code)
	}
}

func TestStaticAndMeta(t *testing.T) {
	e := newEnv(t, Options{})

	for target, ctype := range map[string]string{
		"/favicon.svg":                 "image/svg+xml",
		"/robots.txt":                  "text/plain",
		"/static/js/decks.js":          "javascript",
		"/static/css/app.css":          "text/css",
		"/static/mklv-theme/theme.css": "text/css",
		"/static/mklv-ui/js/ui.js":     "javascript",
		"/syntax":                      "text/html",
		"/syntax/content":              "text/html",
	} {
		w := e.get(target)
		if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Type"), ctype) {
			t.Errorf("%s: %d %q", target, w.Code, w.Header().Get("Content-Type"))
		}
	}

	if w := e.get("/static/nothing.js"); w.Code != http.StatusNotFound {
		t.Errorf("missing static: %d", w.Code)
	}

	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("Accept-Encoding", "br")

	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)

	if w.Header().Get("Content-Encoding") != "br" || w.Header().Get("X-Frame-Options") != "DENY" {
		t.Errorf("headers %v", w.Header())
	}
}

func TestFeedbackRoute(t *testing.T) {
	discord := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer discord.Close()

	e := newEnv(t, Options{Feedback: Feedback(discord.URL, nil)})

	expectContains(
		t,
		"feedback dialog",
		e.get("/").Body.String(),
		`data-mk-open="mk-feedback"`,
		`id="feedback-form"`,
	)

	w := e.do(http.MethodPost, "/api/feedback", strings.NewReader(`{"message":"hi"}`))
	if w.Code != http.StatusNoContent {
		t.Errorf("feedback: %d", w.Code)
	}

	off := newEnv(t, Options{})
	if w := off.do(
		http.MethodPost,
		"/api/feedback",
		strings.NewReader(`{"message":"hi"}`),
	); w.Code != http.StatusServiceUnavailable {
		t.Errorf("feedback without a webhook: %d, want 503", w.Code)
	}
}

func TestSearchLimits(t *testing.T) {
	e := newEnv(t, Options{Slots: 1, Timeout: 50 * time.Millisecond})

	// Hold the only slot: the next search waits, then gives up.
	e.srv.slots <- struct{}{}

	body := e.get("/?q=house%3Amars+sort%3Aname").Body.String()
	expectContains(t, "busy", body, "The server is busy")

	<-e.srv.slots

	res, err := e.srv.search(context.Background(), "house:mars", 0, 1)
	if err != nil || res.Total == 0 {
		t.Errorf("search after the slot frees: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := e.srv.search(ctx, "", 0, 1); err == nil {
		t.Error("a canceled search ran")
	}
}

func TestLimit(t *testing.T) {
	e := newEnv(t, Options{})

	send := func(path, ip string) int {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Header.Set("X-Forwarded-For", ip)

		w := httptest.NewRecorder()
		e.h.ServeHTTP(w, r)

		return w.Code
	}

	// A bad batch request is fast, so the bucket does not refill during the
	// loop on a slow CI runner. The exempt paths take no token.
	for range ratelimit.Config().Burst {
		send("/robots.txt?x", "203.0.113.1")
		send("/favicon.svg?x", "203.0.113.1")
		send("/batch?offset=x", "203.0.113.1")
	}

	if got := send("/syntax", "203.0.113.1"); got != http.StatusTooManyRequests {
		t.Errorf("over the burst: %d, want 429", got)
	}

	if got := send("/syntax", "203.0.113.2"); got != http.StatusOK {
		t.Errorf("another IP: %d", got)
	}
}

// TestCompletions checks the completion data of the search bar and the
// card box, and the card name list that they load.
func TestCompletions(t *testing.T) {
	e := newEnv(t, Options{})

	body := e.get("/").Body.String()
	expectContains(
		t,
		"search page",
		body,
		`role="combobox"`,
		`aria-controls="q-ac"`,
		`data-mk-complete="q-ac-data"`,
		`<ul id="q-ac" class="mk-ac" role="listbox"`,
		`<script type="application/json" id="q-ac-data">`,
		`"name":"house"`,
		`"name":"card","alias":"c"`,
		`"sub":true`,
		`aria-controls="c-card-ac"`,
		`"mode":"names"`,
		`/complete/cards.txt?v=`,
		`role="button" aria-pressed=`,
		`<h2 class="preview-name"><a href="/d/`,
	)

	names := e.x.CardNames()
	if len(names) < 100 {
		t.Fatalf("the fixture has %d card names", len(names))
	}

	_, list := e.srv.completionsFor()

	w := e.get(list.URL(web.NamesPath))
	if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("names: %d %q", w.Code, w.Header().Get("Cache-Control"))
	}

	if got := strings.Split(
		strings.TrimSuffix(w.Body.String(), "\n"),
		"\n",
	); !slices.Equal(
		got,
		names,
	) {
		t.Errorf("names: %d lines, want %d", len(got), len(names))
	}

	// The deck page has the completions of the search bar too.
	expectContains(
		t,
		"deck page",
		e.get(e.deckPath(e.firstDeck(""))).Body.String(),
		`aria-controls="q-ac"`,
	)
}

// flakyQueue fails until up is set, as a database that is down for a while.
type flakyQueue struct {
	refresh.Queue
	up *bool
}

func (q flakyQueue) Enqueue(ctx context.Context, id string, p int) (deckdb.Request, error) {
	if !*q.up {
		return failingQueue{}.Enqueue(ctx, id, p)
	}

	return q.Queue.Enqueue(ctx, id, p)
}

// TestRefreshRetriesDatabase checks that a refresh that the database did
// not take tries again with a growing wait, goes through when the database
// is back, and gives up after maxRetries.
func TestRefreshRetriesDatabase(t *testing.T) {
	e := newEnv(t, Options{})
	id := e.firstDeck("")
	fetched, _ := e.x.Fetched(id)
	up := false
	e.srv.queue = flakyQueue{Queue: e.queue, up: &up}
	since := itoa64(fetched.Unix())

	body := e.do(http.MethodPost, "/d/"+id+"/refresh", nil).Body.String()
	expectContains(t, "first try", body, "refresh-retry", "tries again",
		"data-init__delay.3s", "/d/"+id+"/retry?since="+since+"&amp;attempt=2")

	body = e.do(http.MethodPost, "/d/"+id+"/retry?since="+since+"&attempt=2", nil).Body.String()
	expectContains(t, "second try", body, "data-init__delay.6s", "attempt=3")

	body = e.do(http.MethodPost, "/d/"+id+"/retry?since="+since+"&attempt=9", nil).Body.String()
	expectContains(t, "late try", body, "data-init__delay.60s")

	last := "/d/" + id + "/retry?since=" + since + "&attempt=" + strconv.Itoa(maxRetries)
	body = e.do(http.MethodPost, last, nil).Body.String()
	expectContains(t, "last try", body, "refresh-error", "Try again later")

	if strings.Contains(body, "data-init") || strings.Contains(body, "data-on-interval") {
		t.Errorf("the last try polls: %s", body)
	}

	up = true
	body = e.do(http.MethodPost, "/d/"+id+"/retry?since="+since+"&attempt=4", nil).Body.String()
	expectContains(t, "database back", body, "Refresh queued", "/d/"+id+"/status?since="+since)

	if r, err := e.queue.Request(context.Background(), id); err != nil ||
		r.Priority != deckdb.PriorityRefresh {
		t.Errorf("queue: %+v %v", r, err)
	}
}

// TestMissingDeckRetriesDatabase checks the page of a deck that the index
// does not have while the database is down: it tries again, and when
// Master Vault has no such deck, the page says so with a 404.
func TestMissingDeckRetriesDatabase(t *testing.T) {
	e := newEnv(t, Options{})
	up := false
	e.srv.queue = flakyQueue{Queue: e.queue, up: &up}

	w := e.get("/d/" + unknownID)
	if w.Code != http.StatusOK {
		t.Errorf("status %d while the database is down", w.Code)
	}

	expectContains(t, "down", w.Body.String(), "refresh-retry", "hourglass",
		"/d/"+unknownID+"/retry?since=0&amp;attempt=2")

	up = true
	retry := "/d/" + unknownID + "/retry?since=0&attempt=2"
	expectContains(t, "back", e.do(http.MethodPost, retry, nil).Body.String(),
		"not indexed yet", "/d/"+unknownID+"/status?since=0")

	e.queue.Finish(unknownID, deckdb.StatusMissing)

	w = e.get("/d/" + unknownID)
	if w.Code != http.StatusNotFound {
		t.Errorf("missing deck status %d", w.Code)
	}

	expectContains(t, "missing page", w.Body.String(), "Master Vault has no deck")

	// A deck that the index has now reloads the page.
	id := e.firstDeck("")
	expectContains(t, "indexed", e.do(http.MethodPost, "/d/"+id+"/retry?since=0&attempt=2", nil).
		Body.String(), "location.reload()")

	if w := e.do(http.MethodPost, "/d/x/retry", nil); w.Code != http.StatusNotFound {
		t.Errorf("retry of a bad ID: %d", w.Code)
	}
}

// TestUpperDeck checks that the upper case deck URL of a QR code goes to
// the deck page.
func TestUpperDeck(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /D/{id}", upperDeck)

	for path, want := range map[string]string{
		"/D/68BC0BBC-333F-4FD2-81D1-9AA101A954F4": "/d/68bc0bbc-333f-4fd2-81d1-9aa101a954f4",
		"/D/NOT-AN-ID": "",
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

		if got := rec.Header().Get("Location"); got != want {
			t.Errorf("%s: Location %q, want %q (status %d)", path, got, want, rec.Code)
		}
	}
}

// TestNotFoundPage checks that the 404 page keeps the search bar of the
// other pages, with its completions, and has no canonical link.
func TestNotFoundPage(t *testing.T) {
	e := newEnv(t, Options{})

	for path, words := range map[string]string{
		"/no/such/page":     "no such page",
		"/d/some-typo-name": "some typo name",
		"/house/brobnr":     "brobnr",
		"/wp-login.php":     "",
	} {
		w := e.get(path)
		if w.Code != http.StatusNotFound {
			t.Fatalf("%s: status %d", path, w.Code)
		}

		// The 404 page is the search page with the notice, and the words of
		// the path as the query.
		body := w.Body.String()
		expectContains(t, "404 page "+path, body,
			`<p class="mk-not-found-note">Page not found</p>`,
			`<meta name="robots" content="noindex">`,
			`<form id="bar" class="mk-query" action="/"`,
			`id="q"`, `data-mk-complete="q-ac-data"`, `id="q-ac-data"`,
			`<a class="mk-skip" href="#result-list">Skip to results</a>`,
		)

		if words != "" {
			expectContains(t, "404 query "+path, body, `>`+words+`</textarea>`)
		}

		if strings.Contains(body, "canonical") {
			t.Errorf("the 404 page %s has a canonical link", path)
		}
	}
}

// TestCardView checks the card view of a deck preview: the view of the deck
// page, as an HTML fragment that a cache can keep.
func TestCardView(t *testing.T) {
	e := newEnv(t, Options{})
	id := e.firstDeck("")

	body := e.get("/batch?q=&offset=0").Body.String()
	expectContains(t, "preview rows", body, `data-mk-peek="/d/`, `/card/card-0"`, `class="num"`)

	w := e.get(web.CardViewURL(id, "card-0"))
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}

	if got := w.Header().Get("Cache-Control"); got != cardViewAge {
		t.Errorf("Cache-Control %q", got)
	}

	view := w.Body.String()
	expectContains(t, "card view", view,
		`<div class="mk-card"><figure class="mk-card-image">`,
		`<dl class="kf-cv-facts">`,
		`<h2 class="mk-card-title"><a href="https://gallery.keyforge.cards/card/`,
	)

	if strings.Contains(view, "<html") || strings.Contains(view, "<template") {
		t.Error("the card view is not a fragment")
	}

	for _, target := range []string{
		web.CardViewURL(id, "card-999"),
		web.CardViewURL(unknownID, "card-0"),
		"/d/not-a-deck/card/card-0",
	} {
		if w := e.get(target); w.Code != http.StatusNotFound {
			t.Errorf("%s: %d", target, w.Code)
		}
	}
}

// TestPageCache checks that a page asks the browser to check again each
// time, and that no shared cache keeps it.
func TestPageCache(t *testing.T) {
	e := newEnv(t, Options{})
	for _, path := range []string{"/", e.deckPath(e.firstDeck(""))} {
		if got := e.get(path).Header().Get("Cache-Control"); got != htmlCache {
			t.Errorf("GET %s: Cache-Control %q, want %q", path, got, htmlCache)
		}
	}
}

// TestPWAAssociation checks that the site joins the installed app of
// keyforge.cards: a public association file, and no manifest of its own.
func TestPWAAssociation(t *testing.T) {
	e := newEnv(t, Options{})

	w := e.get("/.well-known/web-app-origin-association")
	if w.Code != http.StatusOK {
		t.Fatalf("association: status %d", w.Code)
	}

	if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "json") {
		t.Errorf("association: Content-Type %q", ct)
	}

	if c := w.Header().Get("Set-Cookie"); c != "" {
		t.Errorf("association sets a cookie: %q", c)
	}

	const want = `{"https://keyforge.cards/":{"scope":"/"}}`
	if got := strings.TrimSpace(w.Body.String()); got != want {
		t.Errorf("association body %s, want %s", got, want)
	}

	if w := e.get("/manifest.webmanifest"); w.Code != http.StatusNotFound {
		t.Errorf("manifest: status %d, want 404", w.Code)
	}
}
