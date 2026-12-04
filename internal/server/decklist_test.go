package server

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/dmikalova/keyforge-ui/decklist"
)

// fakeIcons serves a circle for every icon, and counts the gets.
type fakeIcons struct{ gets atomic.Int64 }

func (f *fakeIcons) get(_ context.Context, path string) ([]byte, error) {
	f.gets.Add(1)

	if !strings.HasSuffix(path, ".svg") {
		return nil, fmt.Errorf("%w: %s", decklist.ErrNoIcon, path)
	}

	return []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">` +
		`<circle cx="12" cy="12" r="9" fill="currentColor"/></svg>`), nil
}

var decklistRef = regexp.MustCompile(`/d/[0-9a-f-]+/decklist\.(jpg|png)\?v=[0-9a-f]+`)

// TestDecklistImage checks the deck list images of a deck: the og:image of
// the deck page, a JPEG at 1200×630 that stays in caches for long at its
// version, and the PNG of the download link at the print size.
func TestDecklistImage(t *testing.T) {
	icons := &fakeIcons{}
	e := newEnv(t, Options{Icons: icons.get})
	id := e.firstDeck("")

	refs := decklistRef.FindAllString(e.get("/d/"+id).Body.String(), -1)
	if len(refs) < 2 {
		t.Fatalf("the deck page links %d deck list images: %q", len(refs), refs)
	}

	for _, ref := range refs {
		rec := e.get(ref)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d", ref, rec.Code)
		}

		if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
			t.Errorf("%s: Cache-Control %q", ref, cc)
		}

		var (
			img image.Image
			err error
		)

		want := decklist.OG

		if strings.Contains(ref, ".png") {
			want = decklist.Print
			img, err = png.Decode(bytes.NewReader(rec.Body.Bytes()))
		} else {
			img, err = jpeg.Decode(bytes.NewReader(rec.Body.Bytes()))
		}

		if err != nil {
			t.Fatalf("%s: %v (%s)", ref, err, rec.Header().Get("Content-Type"))
		}

		if b := img.Bounds(); b.Dx() != want.W || b.Dy() != want.H {
			t.Errorf("%s: size %v", ref, b)
		}
	}

	gets := icons.gets.Load()

	old := e.get("/d/" + id + "/decklist.jpg?v=old")
	if old.Code != http.StatusOK ||
		strings.Contains(old.Header().Get("Cache-Control"), "immutable") {
		t.Errorf(
			"an old version: status %d, Cache-Control %q",
			old.Code,
			old.Header().Get("Cache-Control"),
		)
	}

	if icons.gets.Load() != gets {
		t.Error("a cached image got its icons again")
	}
}

func TestDecklistImageMissing(t *testing.T) {
	e := newEnv(t, Options{Icons: (&fakeIcons{}).get})

	for _, target := range []string{
		"/d/" + unknownID + "/decklist.jpg",
		"/d/not-a-deck/decklist.png",
	} {
		if rec := e.get(target); rec.Code != http.StatusNotFound {
			t.Errorf("%s: status %d", target, rec.Code)
		}
	}
}

func TestImageCacheLimit(t *testing.T) {
	m := newImages((&fakeIcons{}).get, 100)
	m.put("a", make([]byte, 60))
	m.put("b", make([]byte, 60))

	if _, ok := m.cached("a"); ok {
		t.Error("the oldest image stayed over the limit")
	}

	if _, ok := m.cached("b"); !ok {
		t.Error("the newest image is not in the cache")
	}
}
