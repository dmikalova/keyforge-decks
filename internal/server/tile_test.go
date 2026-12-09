package server

import (
	"bytes"
	"image/jpeg"
	"image/png"
	"net/http"
	"regexp"
	"testing"

	kfui "github.com/dmikalova/keyforge-ui"
)

// TestRandomTile checks the random tile of the landing page: a deck list
// picture and its mask of the tile size, with CORS, kept for a year. The
// same seed gives the same picture, and another seed another deck.
func TestRandomTile(t *testing.T) {
	e := newEnv(t, Options{Icons: (&fakeIcons{}).get})

	pic := e.get(kfui.LiveTilePath + "?s=3")
	if pic.Code != http.StatusOK || pic.Header().Get("Access-Control-Allow-Origin") != "*" ||
		pic.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Fatalf("picture: %d %v", pic.Code, pic.Header())
	}

	cfg, err := jpeg.DecodeConfig(bytes.NewReader(pic.Body.Bytes()))
	if err != nil || cfg.Width != kfui.TileSize || cfg.Height != kfui.TileSize {
		t.Errorf("picture: %+v %v", cfg, err)
	}

	mask := e.get(kfui.LiveMaskPath + "?s=3")
	if _, err := png.DecodeConfig(bytes.NewReader(mask.Body.Bytes())); mask.Code != http.StatusOK ||
		err != nil {
		t.Errorf("mask: %d %v", mask.Code, err)
	}

	if again := e.get(
		kfui.LiveTilePath + "?s=3",
	); !bytes.Equal(
		again.Body.Bytes(),
		pic.Body.Bytes(),
	) {
		t.Error("the same seed gives another picture")
	}

	if bad := e.get(kfui.LiveTilePath + "?s=1000"); bad.Code != http.StatusNotFound {
		t.Errorf("seed 1000: %d, want 404", bad.Code)
	}
}

// TestTileOffset checks that the seeds spread over the decks and stay in
// range.
func TestTileOffset(t *testing.T) {
	seen := map[int]bool{}

	for seed := range kfui.TileSeeds {
		o := tileOffset(seed, 2000)
		if o < 0 || o >= 2000 {
			t.Fatalf("seed %d: offset %d", seed, o)
		}

		seen[o] = true
	}

	if len(seen) < 700 {
		t.Errorf("%d offsets of %d seeds", len(seen), kfui.TileSeeds)
	}

	if tileOffset(5, 0) != 0 {
		t.Error("no decks: want offset 0")
	}
}

// decklistTarget is the versioned path of a deck list image.
var decklistTarget = regexp.MustCompile(`^/d/[0-9a-f-]{36}/decklist\.webp\?v=\w+$`)

// TestRandomDecklist checks the random deck list of the landing page: a
// redirect to the versioned deck list image of a deck. A seed keeps its
// deck and the redirect stays in the caches for an hour. A request without
// a seed is not cached. A bad seed gets a 404. The target is the image.
func TestRandomDecklist(t *testing.T) {
	e := newEnv(t, Options{Icons: (&fakeIcons{}).get})

	r := e.get(kfui.RandomDecklistPath + "?s=3")
	to := r.Header().Get("Location")

	if r.Code != http.StatusFound || !decklistTarget.MatchString(to) ||
		r.Header().Get("Cache-Control") != cacheShort {
		t.Fatalf("seed 3: %d %q %v", r.Code, to, r.Header())
	}

	if again := e.get(kfui.RandomDecklistPath + "?s=3"); again.Header().Get("Location") != to {
		t.Errorf("seed 3 again: %q, want %q", again.Header().Get("Location"), to)
	}

	if other := e.get(kfui.RandomDecklistPath + "?s=4"); other.Header().Get("Location") == to {
		t.Error("seed 4 gives the deck of seed 3")
	}

	if none := e.get(kfui.RandomDecklistPath); none.Code != http.StatusFound ||
		!decklistTarget.MatchString(none.Header().Get("Location")) ||
		none.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("no seed: %d %v", none.Code, none.Header())
	}

	if bad := e.get(kfui.RandomDecklistPath + "?s=1000"); bad.Code != http.StatusNotFound {
		t.Errorf("seed 1000: %d, want 404", bad.Code)
	}

	if img := e.get(
		to,
	); img.Code != http.StatusOK ||
		img.Header().Get("Content-Type") != "image/webp" {
		t.Errorf("target: %d %v", img.Code, img.Header())
	}
}
