package server

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/keyforge-ui/decklist"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/webp"

	"github.com/dmikalova/keyforge-decks/internal/fixture"
)

// edgeMarks are the marks that the deck page of an edge case shows. A token
// creature has no mark icon; it is in the extra column.
var edgeMarks = map[string][]string{
	"legacy maverick; most mavericks": {`mark-icon maverick`, `mark-icon legacy`},
	"most legacy":                     {`mark-icon legacy`},
	"most anomalies":                  {kfui.Icon("rarity/anomaly.svg")},
	"token creature":                  {`class="house extras"`},
}

// TestEdgeDecks renders the deck page and the deck list images of each
// edge deck (fixture.EdgeCases): long names, other scripts, mavericks,
// legacy cards, anomalies, gigantics, prophecies and many bonus icons. Set
// DECKLIST_SAMPLES to a directory to keep the images for a look.
func TestEdgeDecks(t *testing.T) {
	x, err := fixture.EdgeIndex()
	if err != nil {
		t.Fatal(err)
	}

	noFonts := func(context.Context) ([]*opentype.Font, error) { return nil, nil }
	e := newEnvIndex(t, x, Options{Icons: (&fakeIcons{}).get, Fonts: noFonts})
	samples := os.Getenv("DECKLIST_SAMPLES")

	for _, c := range fixture.EdgeCases() {
		t.Run(c.Case, func(t *testing.T) {
			e.t = t

			page := e.get(e.deckPath(c.ID))
			if page.Code != http.StatusOK {
				t.Fatalf("deck page: status %d", page.Code)
			}

			body := page.Body.String()
			expectContains(t, "deck page", body, `class="card-row"`)

			for _, m := range edgeMarks[c.Case] {
				if !strings.Contains(body, m) {
					t.Errorf("the deck page has no %q", m)
				}
			}

			// The rarity icon shows an anomaly: the marks do not.
			if strings.Contains(body, "mark-icon anomaly") {
				t.Error("the deck page has an anomaly mark")
			}

			refs := decklistRef.FindAllString(body, -1)
			if len(refs) < 2 {
				t.Fatalf("the deck page links %d deck list images", len(refs))
			}

			for _, ref := range refs {
				checkEdgeImage(t, e, ref, samples, c.ID)
			}
		})
	}
}

// checkEdgeImage gets one deck list image and checks its size. It keeps
// the image in samples, when set.
func checkEdgeImage(t *testing.T, e *env, ref, samples, id string) {
	t.Helper()

	rec := e.get(ref)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: status %d", ref, rec.Code)
	}

	want := decklist.OG
	img, err := webp.Decode(bytes.NewReader(rec.Body.Bytes()))

	if err != nil {
		t.Fatalf("%s: %v", ref, err)
	}

	if b := img.Bounds(); b.Dx() != want.W || b.Dy() != want.H {
		t.Errorf("%s: size %v", ref, b)
	}

	if samples != "" {
		path := filepath.Join(samples, id+".jpg")
		if err := os.WriteFile(path, rec.Body.Bytes(), 0o600); err != nil {
			t.Error(err)
		}
	}
}
