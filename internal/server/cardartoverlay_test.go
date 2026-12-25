package server

import (
	"bytes"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-decks/internal/cardartoverlay"
	"github.com/dmikalova/keyforge-decks/internal/cardartoverlay/cardartoverlaytest"
	"github.com/dmikalova/keyforge-decks/internal/web"
)

// enhancedRow finds a deck page with an enhanced card view, and returns
// the deck path, the view ID and the link name of the view.
func enhancedRow(t *testing.T, e *env) (path, view, link string) {
	t.Helper()

	tmpl := regexp.MustCompile(`<template id="(card-\d+)">(?:[^<]|<[^/]|</[^t])*?id="kfcao-`)

	for _, q := range []string{"is:maverick", "bonus:draw", "bonus:capture", ""} {
		id := e.firstDeck(q)
		if id == "" {
			continue
		}

		path = e.deckPath(id)
		body := e.get(path).Body.String()

		m := tmpl.FindStringSubmatch(body)
		if m == nil {
			continue
		}

		row := regexp.MustCompile(
			`data-mk-peek="#` + m[1] + `" data-mk-peek-open data-mk-peek-link="([^"]+)"`,
		)
		if l := row.FindStringSubmatch(body); l != nil {
			return path, m[1], l[1]
		}
	}

	t.Skip("the fixture has no enhanced card view")

	return "", "", ""
}

func TestOverlayImage(t *testing.T) {
	client, tr := cardartoverlaytest.Client()
	e := newEnv(
		t,
		Options{Overlay: cardartoverlay.New(client, cardartoverlay.Bucket+"cardart-overlay/v3/")},
	)

	path, view, link := enhancedRow(t, e)
	id := strings.Split(path, "/")[2]
	img := web.OverlayURL(id, view)

	page := e.get(path + "?card=" + link).Body.String()
	expectContains(t, "overlay link", page,
		`<meta property="og:image" content="`+web.Origin+img+`"`,
		`<meta property="og:image:width" content="600"`,
		`<meta property="og:image:type" content="image/webp"`,
	)

	w := e.get(img)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/webp" ||
		!bytes.HasPrefix(w.Body.Bytes(), []byte("RIFF")) {
		t.Fatalf("image: status %d, type %q", w.Code, w.Header().Get("Content-Type"))
	}

	legacy := strings.TrimSuffix(img, "cardart-overlay.webp") + "enhanced.webp"
	if w := e.get(legacy); w.Code != http.StatusOK {
		t.Errorf("legacy image: status %d", w.Code)
	}

	n := tr.Requests.Load()
	if again := e.get(img); again.Code != http.StatusOK || tr.Requests.Load() != n {
		t.Errorf("second image: status %d, %d requests then %d", again.Code, n, tr.Requests.Load())
	}

	for _, bad := range []string{
		web.OverlayURL(id, "card-999"),
		web.OverlayURL("00000000-0000-0000-0000-000000000000", view),
		"/d/not-an-id/card/card-0/cardart-overlay.webp",
	} {
		if w := e.get(bad); w.Code != http.StatusNotFound {
			t.Errorf("%s: status %d", bad, w.Code)
		}
	}
}

func TestOverlayImageNoLayers(t *testing.T) {
	client, _ := cardartoverlaytest.Client()
	e := newEnv(t, Options{Overlay: cardartoverlay.New(client, cardartoverlay.Bucket+"missing/")})

	path, view, _ := enhancedRow(t, e)

	if w := e.get(
		web.OverlayURL(strings.Split(path, "/")[2], view),
	); w.Code != http.StatusNotFound {
		t.Errorf("status %d", w.Code)
	}
}
