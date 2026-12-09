package server

import (
	"bytes"
	"encoding/json"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	kfui "github.com/dmikalova/keyforge-ui"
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

// TestRenderServiceTile checks the tile route of the render service: a
// deck as JSON gives the picture and the mask of its tile, and a bad body
// gives a 400.
func TestRenderServiceTile(t *testing.T) {
	h := NewRender(RenderOptions{Icons: (&fakeIcons{}).get}).Handler()

	post := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, TilePath, strings.NewReader(body)))

		return w
	}

	w := post(`{"ID":"x","Name":"Lt. Lastbud","Houses":[{"Slug":"brobnar","Name":"Brobnar"}]}`)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("status %d, Content-Type %q: %s", w.Code, w.Header().Get("Content-Type"), w.Body)
	}

	var body tileBody
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}

	if cfg, err := jpeg.DecodeConfig(bytes.NewReader(body.JPEG)); err != nil ||
		cfg.Width != kfui.TileSize || cfg.Height != kfui.TileSize {
		t.Errorf("picture: %+v %v", cfg, err)
	}

	if _, err := png.DecodeConfig(bytes.NewReader(body.Mask)); err != nil {
		t.Errorf("mask: %v", err)
	}

	if w := post(`{}`); w.Code != http.StatusBadRequest {
		t.Errorf("no deck: status %d", w.Code)
	}
}

// TestRandomTileRemote checks that a site with a render service gets the
// random tile from it once for the picture and the mask, keeps it, and
// sends a 503 that no cache keeps when the render service fails.
func TestRandomTileRemote(t *testing.T) {
	var calls atomic.Int64

	var fail atomic.Bool

	rs := NewRender(RenderOptions{Icons: (&fakeIcons{}).get}).Handler()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)

		if r.URL.Path != TilePath || fail.Load() {
			http.Error(w, "down", http.StatusServiceUnavailable)

			return
		}

		rs.ServeHTTP(w, r)
	}))
	t.Cleanup(ts.Close)

	e := newEnv(t, Options{
		Icons:      (&fakeIcons{}).get,
		RenderTile: RemoteTile(ts.Client(), ts.URL),
	})

	pic := e.get(kfui.LiveTilePath + "?s=3")
	if pic.Code != http.StatusOK || pic.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("picture: %d %v", pic.Code, pic.Header())
	}

	if mask := e.get(kfui.LiveMaskPath + "?s=3"); mask.Code != http.StatusOK ||
		mask.Header().Get("Content-Type") != "image/png" {
		t.Errorf("mask: %d %v", mask.Code, mask.Header())
	}

	if calls.Load() != 1 {
		t.Errorf("%d calls of the render service, want 1", calls.Load())
	}

	fail.Store(true)

	if rec := e.get(kfui.LiveTilePath + "?s=4"); rec.Code != http.StatusServiceUnavailable ||
		rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("seed 4 with the render service down: %d %v", rec.Code, rec.Header())
	}
}
