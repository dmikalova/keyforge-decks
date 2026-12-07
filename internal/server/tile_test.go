package server

import (
	"bytes"
	"image/jpeg"
	"image/png"
	"net/http"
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
