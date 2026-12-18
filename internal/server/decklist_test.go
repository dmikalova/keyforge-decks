package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/keyforge-ui/decklist"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/webp"

	"github.com/dmikalova/keyforge-decks/internal/web"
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

var decklistRef = regexp.MustCompile(`/d/[0-9a-f-]+/decklist\.webp\?v=[0-9a-f]+`)

// TestDecklistImage checks the deck list images of a deck: the og:image of
// the deck page and the popover: a WebP at the link preview size that stays in
// caches for long at its version.
func TestDecklistImage(t *testing.T) {
	icons := &fakeIcons{}
	e := newEnv(t, Options{Icons: icons.get})
	id := e.firstDeck("")

	refs := decklistRef.FindAllString(e.get(e.deckPath(id)).Body.String(), -1)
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

		want := decklist.OG
		img, err := webp.Decode(bytes.NewReader(rec.Body.Bytes()))

		if err != nil {
			t.Fatalf("%s: %v (%s)", ref, err, rec.Header().Get("Content-Type"))
		}

		if b := img.Bounds(); b.Dx() != want.W || b.Dy() != want.H {
			t.Errorf("%s: size %v", ref, b)
		}
	}

	gets := icons.gets.Load()

	// An old version and no version redirect to the current version,
	// without a draw.
	for _, target := range []string{
		"/d/" + id + "/decklist.webp?v=old",
		"/d/" + id + "/decklist.webp",
	} {
		old := e.get(target)
		if loc := old.Header().Get("Location"); old.Code != http.StatusFound ||
			!decklistRef.MatchString(loc) || !strings.HasPrefix(loc, "/d/"+id+"/") ||
			strings.Contains(old.Header().Get("Cache-Control"), "immutable") {
			t.Errorf(
				"%s: status %d, Location %q, Cache-Control %q",
				target, old.Code, loc, old.Header().Get("Cache-Control"),
			)
		}
	}

	if icons.gets.Load() != gets {
		t.Error("a cached image got its icons again")
	}
}

func TestDecklistImageMissing(t *testing.T) {
	e := newEnv(t, Options{Icons: (&fakeIcons{}).get})

	for _, target := range []string{
		"/d/" + unknownID + "/decklist.webp",
		"/d/not-a-deck/decklist.webp",
	} {
		if rec := e.get(target); rec.Code != http.StatusNotFound {
			t.Errorf("%s: status %d", target, rec.Code)
		}
	}
}

func TestImageCacheLimit(t *testing.T) {
	m := newImages((&fakeIcons{}).get, nil, 100)
	m.put("a", make([]byte, 60))
	m.put("b", make([]byte, 60))

	if _, ok := m.cached("a"); ok {
		t.Error("the oldest image stayed over the limit")
	}

	if _, ok := m.cached("b"); !ok {
		t.Error("the newest image is not in the cache")
	}
}

// TestDecklistPopover checks the deck list popover of a deck page: the
// button and the lazy image, without links: a click on the image closes it.
func TestDecklistPopover(t *testing.T) {
	e := newEnv(t, Options{Icons: (&fakeIcons{}).get})
	id := e.firstDeck("")
	body := e.get(e.deckPath(id)).Body.String()

	expectContains(t, "deck page", body,
		`popovertarget="decklist"`,
		`<div id="decklist" class="decklist-pop" popover`,
		`loading="lazy"`,
		`/d/`+id+`/decklist.webp?v=`,
	)

	_, pop, _ := strings.Cut(body, `<div id="decklist"`)
	pop, _, _ = strings.Cut(pop, "</div>")

	if strings.Contains(pop, "<a ") || strings.Contains(pop, "<button") {
		t.Errorf("the deck list popover has a link or a button: %s", pop)
	}
}

// TestDecklistFonts checks that a deck name in Chinese gets the fallback
// fonts once, and that a failed get serves no image and caches nothing.
func TestDecklistFonts(t *testing.T) {
	var calls atomic.Int64

	fail := true
	fonts := func(context.Context) ([]*opentype.Font, error) {
		calls.Add(1)

		if fail {
			return nil, errors.New("no fonts")
		}

		return nil, nil
	}

	m := newImages((&fakeIcons{}).get, fonts, 1<<20)
	d := decklist.Deck{ID: "x", Name: "来自原野的尤兰达"}

	if _, err := m.get(t.Context(), d); err == nil {
		t.Fatal("an image without the fonts")
	}

	fail = false

	for range 2 {
		if _, err := m.get(t.Context(), d); err != nil {
			t.Fatal(err)
		}
	}

	if calls.Load() != 2 {
		t.Errorf("%d font gets, want 2", calls.Load())
	}

	latin := decklist.Deck{ID: "y", Name: "Lt. Lastbud"}
	if _, err := m.get(t.Context(), latin); err != nil || calls.Load() != 2 {
		t.Errorf("a Latin name got the fonts: %v %d", err, calls.Load())
	}
}

// TestDecklistIconVersion checks that the image version changes after the
// icons are warm.
func TestDecklistIconVersion(t *testing.T) {
	e := newEnv(t, Options{Icons: (&fakeIcons{}).get})
	id := e.firstDeck("")

	before := decklistRef.FindString(e.get(e.deckPath(id)).Body.String())

	e.srv.WarmImages(t.Context())

	after := decklistRef.FindString(e.get(e.deckPath(id)).Body.String())
	if before == "" || before == after {
		t.Errorf("the image URL did not change after the warm: %q", after)
	}
}

// TestDecklistOldRedirect checks that the old PNG and JPEG paths of a deck
// list image send a client to the WebP, with the query.
func TestDecklistOldRedirect(t *testing.T) {
	e := newEnv(t, Options{Icons: (&fakeIcons{}).get})
	id := e.firstDeck("")

	for _, ext := range []string{"png", "jpg"} {
		rec := e.get("/d/" + id + "/decklist." + ext + "?v=abc")
		if rec.Code != http.StatusMovedPermanently ||
			rec.Header().Get("Location") != "/d/"+id+"/decklist.webp?v=abc" {
			t.Errorf("%s path: %d to %q", ext, rec.Code, rec.Header().Get("Location"))
		}
	}
}

var searchOGRef = regexp.MustCompile(
	`https://decks\.keyforge\.cards(/og/search\.webp\?d=([0-9a-f-]+)(?:&amp;q=[^&"]*)?&amp;v=s1-[0-9a-f]+)"`,
)

// TestSearchOGImage checks the link previews of the search pages: the
// Decks preview with the pile of the newest deck of the page, a WebP at the
// preview size that stays in caches for long at its version.
func TestSearchOGImage(t *testing.T) {
	e := newEnv(t, Options{Icons: (&fakeIcons{}).get})

	for _, page := range []string{"/", "/?q=" + url.QueryEscape("card(bonus:draw)"), "/house/mars"} {
		m := searchOGRef.FindStringSubmatch(e.get(page).Body.String())
		if m == nil {
			t.Fatalf("%s: no search preview", page)
		}

		ref := html.UnescapeString(m[1])

		rec := e.get(ref)
		if rec.Code != http.StatusOK ||
			!strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
			t.Fatalf(
				"%s: status %d, Cache-Control %q",
				ref,
				rec.Code,
				rec.Header().Get("Cache-Control"),
			)
		}

		img, err := webp.Decode(bytes.NewReader(rec.Body.Bytes()))
		if err != nil {
			t.Fatal(err)
		}

		if b := img.Bounds(); b.Dx() != kfui.PreviewWidth || b.Dy() != kfui.PreviewHeight {
			t.Errorf("%s: size %v", ref, b)
		}

		old := e.get(strings.Replace(ref, "v=s1-", "v=old-", 1))
		if old.Code != http.StatusFound || old.Header().Get("Location") != ref {
			t.Errorf(
				"%s old version: status %d, Location %q",
				page,
				old.Code,
				old.Header().Get("Location"),
			)
		}
	}

	if rec := e.get(web.SearchOGURL("", unknownID, "s1-x")); rec.Code != http.StatusNotFound {
		t.Errorf("unknown deck: status %d", rec.Code)
	}
}

// TestSearchSubtitle checks the text of the search previews.
func TestSearchSubtitle(t *testing.T) {
	e := newEnv(t, Options{Icons: (&fakeIcons{}).get})

	for q, want := range map[string]string{
		"":                 "Search KeyForge decks by the cards in them",
		"house:mars":       "Mars decks",
		"card(bonus:draw)": "Search: card(bonus:draw)",
	} {
		if got := e.srv.searchSubtitle(q); got != want {
			t.Errorf("%q: %q, want %q", q, got, want)
		}
	}
}
