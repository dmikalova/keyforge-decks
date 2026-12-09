package server

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/dmikalova/keyforge-ui/decklist"
	"golang.org/x/image/webp"
)

// TestRenderService checks the routes of the render service: a deck as
// JSON gives its WebP at the link preview size, and a bad body gives a 400.
func TestRenderService(t *testing.T) {
	h := NewRender(RenderOptions{Icons: (&fakeIcons{}).get}).Handler()

	post := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, RenderPath, strings.NewReader(body)))

		return w
	}

	w := post(`{"ID":"x","Name":"Lt. Lastbud","Houses":[{"Slug":"brobnar","Name":"Brobnar"}]}`)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/webp" {
		t.Fatalf("status %d, Content-Type %q: %s", w.Code, w.Header().Get("Content-Type"), w.Body)
	}

	img, err := webp.Decode(bytes.NewReader(w.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}

	if b := img.Bounds(); b.Dx() != decklist.OG.W || b.Dy() != decklist.OG.H {
		t.Errorf("size %v", b)
	}

	for _, body := range []string{`not json`, `{}`} {
		if w := post(body); w.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d", body, w.Code)
		}
	}

	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/health", nil))

	if w.Code != http.StatusOK {
		t.Errorf("health: status %d", w.Code)
	}
}

// TestDecklistImageRemote checks that a site with a render service sends
// the draw to it, keeps the image in its cache, and sends a 503 when the
// render service fails.
func TestDecklistImageRemote(t *testing.T) {
	var calls atomic.Int64

	fail := false
	rs := NewRender(RenderOptions{Icons: (&fakeIcons{}).get}).Handler()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)

		if fail {
			http.Error(w, "down", http.StatusServiceUnavailable)

			return
		}

		rs.ServeHTTP(w, r)
	}))
	t.Cleanup(ts.Close)

	e := newEnv(t, Options{
		Icons:  (&fakeIcons{}).get,
		Render: RemoteRender(ts.Client(), ts.URL+"/"),
	})
	res, err := e.x.Search(t.Context(), "", 0, 2)
	if err != nil || len(res.Decks) < 2 {
		t.Fatalf("search: %v", err)
	}

	ids := []string{res.Decks[0].ID, res.Decks[1].ID}

	ref := decklistRef.FindString(e.get(e.deckPath(ids[0])).Body.String())

	for range 2 {
		rec := e.get(ref)
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/webp" {
			t.Fatalf("%s: status %d", ref, rec.Code)
		}
	}

	if calls.Load() != 1 {
		t.Errorf("%d calls of the render service, want 1", calls.Load())
	}

	fail = true

	ref = decklistRef.FindString(e.get(e.deckPath(ids[1])).Body.String())
	if rec := e.get(ref); rec.Code != http.StatusServiceUnavailable ||
		rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("%s with the render service down: status %d", ref, rec.Code)
	}
}
