package tracking_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

func locOf(t *testing.T, s tracking.Store, user, deck string) map[string]string {
	t.Helper()

	got, err := s.Locations(context.Background(), user, []string{deck})
	if err != nil {
		t.Fatal(err)
	}

	out := map[string]string{}
	for _, l := range got[deck] {
		out[l.Key] = l.Text
	}

	return out
}

func TestLocationFields(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada, bob := person("Ada"), person("Bob")
			d1, d2 := uuid.NewString(), uuid.NewString()
			main, c1, c2 := newHash(), newHash(), newHash()

			must(
				t,
				s.SetCopy(
					ctx,
					ada,
					tracking.Copy{ID: main, DeckID: d1, Slot: "C123", Status: "owned"},
				),
			)
			must(t, s.SetCopy(ctx, ada, tracking.Copy{
				ID: c1, DeckID: d1, Slot: "D312", Status: "clone", Clone: true,
				History: []tracking.CopyRow{{At: 1000, Slot: "D312", Status: "clone"}},
			}))
			must(t, s.SetCopy(ctx, ada, tracking.Copy{
				ID: c2, DeckID: d1, Slot: "E7", Status: "clone", Clone: true,
				History: []tracking.CopyRow{{At: 2000, Slot: "E7", Status: "clone"}},
			}))
			must(
				t,
				s.SetCopy(
					ctx,
					bob,
					tracking.Copy{ID: newHash(), DeckID: d1, Slot: "A1", Status: "owned"},
				),
			)

			// The copies give the texts: the main slot, and a field per clone.
			want := map[string]string{
				"location": "C123", "location_clone_1": "D312", "location_clone_2": "E7",
			}
			if got := locOf(t, s, ada.ID, d1); !equalMap(got, want) {
				t.Errorf("locations = %v, want %v", got, want)
			}

			// A deck without a copy has the Location field, empty.
			if got := locOf(t, s, ada.ID, d2); !equalMap(got, map[string]string{"location": ""}) {
				t.Errorf("no copy: %v", got)
			}

			// A manual text wins while the copy stays.
			must(t, s.SetLocationText(ctx, ada, d1, "location", "Shelf 2"))
			must(t, s.SetLocationText(ctx, ada, d1, "location_clone_1", "Bob's shelf"))

			if got := locOf(t, s, ada.ID, d1); got["location"] != "Shelf 2" ||
				got["location_clone_1"] != "Bob's shelf" || got["location_clone_2"] != "E7" {
				t.Errorf("manual: %v", got)
			}

			// Search finds the manual text and the clone field by its name.
			for term, ids := range map[string][]string{
				`location="Shelf 2"`: {d1}, "location:shelf": {d1}, "location=C123": nil,
				`location_clone_1="Bob's shelf"`: {d1}, "location_clone_2=e7": {d1},
				"location=E7": {d1}, "location_clone_2:D": nil,
			} {
				got, err := s.Match(ctx, ada.ID, parseTerm(t, "my."+term))
				if err != nil || !slices.Equal(got, ids) {
					t.Errorf("%s = %v %v, want %v", term, got, err, ids)
				}
			}

			// The copy changes: the derived text wins again.
			must(
				t,
				s.SetCopy(
					ctx,
					ada,
					tracking.Copy{ID: main, DeckID: d1, Slot: "C124", Status: "owned"},
				),
			)

			if got := locOf(t, s, ada.ID, d1); got["location"] != "C124" {
				t.Errorf("after the move: %v", got)
			}

			// Clearing the text goes back to the copies.
			must(t, s.SetLocationText(ctx, ada, d1, "location_clone_1", ""))

			if got := locOf(t, s, ada.ID, d1); got["location_clone_1"] != "D312" {
				t.Errorf("after clear: %v", got)
			}

			// A deck without a copy keeps a manual text.
			must(t, s.SetLocationText(ctx, ada, d2, "location", "Drawer"))

			if got := locOf(t, s, ada.ID, d2); got["location"] != "Drawer" {
				t.Errorf("no copy manual: %v", got)
			}

			// Another person is not touched.
			if got := locOf(t, s, bob.ID, d1); !equalMap(got, map[string]string{"location": "A1"}) {
				t.Errorf("bob: %v", got)
			}

			// A clone key that the deck lacks, a bad key and a bad text fail.
			if err := s.SetLocationText(
				ctx,
				ada,
				d1,
				"location_clone_9",
				"x",
			); !errors.Is(
				err,
				tracking.ErrNoField,
			) {
				t.Errorf("no clone: %v", err)
			}

			if err := s.SetLocationText(
				ctx,
				ada,
				d1,
				"notes",
				"x",
			); !errors.Is(
				err,
				tracking.ErrNoField,
			) {
				t.Errorf("bad key: %v", err)
			}

			if err := s.SetLocationText(
				ctx,
				ada,
				d1,
				"location",
				strings.Repeat("x", 40),
			); !errors.Is(
				err,
				tracking.ErrFieldText,
			) {
				t.Errorf("long text: %v", err)
			}

			// The export has the manual texts.
			ex, err := s.Export(ctx, ada.ID)
			if err != nil || len(ex.LocationTexts) != 2 ||
				!slices.ContainsFunc(
					ex.LocationTexts,
					func(e tracking.ExportLocationText) bool { return e.DeckID == d2 && e.Body == "Drawer" },
				) {
				t.Errorf("export = %+v %v", ex.LocationTexts, err)
			}

			// A detail cannot take a location name.
			if err := s.AddField(
				ctx,
				ada,
				"location_clone_1",
				"text",
			); !errors.Is(
				err,
				tracking.ErrFieldLocation,
			) {
				t.Errorf("add field: %v", err)
			}
		})
	}
}

func equalMap(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}

	for k, v := range a {
		if b[k] != v {
			return false
		}
	}

	return true
}
