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

func copyOf(deck, slot string, clone bool) tracking.Copy {
	status := "owned"
	if clone {
		status = "clone"
	}

	return tracking.Copy{ID: newHash(), DeckID: deck, Slot: slot, Status: status, Clone: clone}
}

// The Location is a plain text: typed, searched and exported like a detail.
func TestLocationTexts(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada, bob := person("Ada"), person("Bob")
			d1, d2 := uuid.NewString(), uuid.NewString()

			// A deck without a text has the empty field location only.
			if got := locOf(t, s, ada.ID, d1); !equalMap(got, map[string]string{"location": ""}) {
				t.Errorf("no text: %v", got)
			}

			must(t, s.SetLocationText(ctx, ada, d1, "location", "  C123 "))
			must(t, s.SetLocationText(ctx, ada, d2, "location", "Drawer"))
			must(t, s.SetLocationText(ctx, bob, d1, "location", "B9"))

			if got := locOf(
				t,
				s,
				ada.ID,
				d1,
			); !equalMap(
				got,
				map[string]string{"location": "C123"},
			) {
				t.Errorf("typed: %v", got)
			}

			// A clone field needs a text: the import makes it.
			if err := s.SetLocationText(
				ctx,
				ada,
				d1,
				"location_clone_1",
				"x",
			); !errors.Is(
				err,
				tracking.ErrNoField,
			) {
				t.Errorf("a clone without a text: %v", err)
			}

			must(t, s.SetMine(ctx, ada, d1, true))

			res, err := s.WriteLocations(ctx, ada, []tracking.LocationItem{
				{DeckID: d1, Clone: 1, Text: "D312"},
				{DeckID: d2, Text: "no"},
				{DeckID: "x", Text: "no"},
				{DeckID: d1, Clone: tracking.MaxClones + 1, Text: "no"},
			}, nil)
			must(t, err)

			want := []tracking.LocationOutcome{
				tracking.LocationWritten, tracking.LocationUnknown, tracking.LocationInvalid,
				tracking.LocationInvalid,
			}
			if !slices.Equal(res, want) {
				t.Errorf("outcomes = %v, want %v", res, want)
			}

			must(t, s.SetLocationText(ctx, ada, d1, "location_clone_1", "D313"))

			// Search: the text, a prefix, a clone field by its name, any text.
			for term, ids := range map[string][]string{
				"location=c123": {d1}, "location:c": {d1}, "location=C1": nil,
				"location_clone_1=D313": {d1}, "location_clone_2:": nil,
				"location=D313": {d1}, "location:": {d1, d2}, "location=drawer": {d2},
			} {
				got, err := s.Match(ctx, ada.ID, parseTerm(t, "my."+term))
				slices.Sort(got)
				slices.Sort(ids)

				if err != nil || !slices.Equal(got, ids) {
					t.Errorf("%s = %v %v, want %v", term, got, err, ids)
				}
			}

			// Bad and long texts, and a bad key.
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

			// Another person is not touched, and an empty text removes the text.
			if got := locOf(t, s, bob.ID, d1); !equalMap(got, map[string]string{"location": "B9"}) {
				t.Errorf("bob: %v", got)
			}

			must(t, s.SetLocationText(ctx, ada, d1, "location_clone_1", ""))
			must(t, s.SetLocationText(ctx, ada, d2, "location", ""))

			if got := locOf(
				t,
				s,
				ada.ID,
				d1,
			); !equalMap(
				got,
				map[string]string{"location": "C123"},
			) {
				t.Errorf("after the clears: %v", got)
			}

			// The export has the texts.
			ex, err := s.Export(ctx, ada.ID)
			if err != nil || len(ex.LocationTexts) != 1 || ex.LocationTexts[0].Body != "C123" ||
				ex.LocationTexts[0].Field != "location" {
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

// The copy write makes the text, and the clone ordinal stays with its copy.
func TestCopyWritesLocationText(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")
			d1, d2 := uuid.NewString(), uuid.NewString()

			main := copyOf(d1, "C123", false)
			a, b := copyOf(d1, "D1", true), copyOf(d1, "E2", true)

			for _, c := range []tracking.Copy{main, a, b} {
				must(t, s.SetCopy(ctx, ada, c))
			}

			want := map[string]string{
				"location":         "C123",
				"location_clone_1": "D1",
				"location_clone_2": "E2",
			}
			if got := locOf(t, s, ada.ID, d1); !equalMap(got, want) {
				t.Fatalf("texts = %v, want %v", got, want)
			}

			// Clone A goes: B keeps its ordinal and its text, A's text goes.
			must(t, s.DeleteCopy(ctx, ada.ID, a.ID))

			want = map[string]string{"location": "C123", "location_clone_2": "E2"}
			if got := locOf(t, s, ada.ID, d1); !equalMap(got, want) {
				t.Errorf("after the delete: %v, want %v", got, want)
			}

			// The new clone takes the free ordinal.
			c := copyOf(d1, "F3", true)
			must(t, s.SetCopy(ctx, ada, c))

			want = map[string]string{
				"location":         "C123",
				"location_clone_1": "F3",
				"location_clone_2": "E2",
			}
			if got := locOf(t, s, ada.ID, d1); !equalMap(got, want) {
				t.Errorf("a new clone: %v, want %v", got, want)
			}

			// Saved again as it was, with more history: the edited text stays.
			must(t, s.SetLocationText(ctx, ada, d1, "location", "Shelf 2"))

			again := main
			again.History = []tracking.CopyRow{{At: 5, Slot: "C123", Status: "owned"}}
			must(t, s.SetCopy(ctx, ada, again))

			if got := locOf(t, s, ada.ID, d1); got["location"] != "Shelf 2" {
				t.Errorf("saved as it was: %v", got)
			}

			// The history trim does not move a clone.
			var rows []tracking.CopyRow
			for i := range tracking.MaxCopyHistory {
				rows = append(
					rows,
					tracking.CopyRow{At: int64(3000 + i), Slot: "E2", Status: "clone"},
				)
			}

			trimmed := b
			trimmed.History = rows
			must(t, s.SetCopy(ctx, ada, trimmed))

			if got := locOf(
				t,
				s,
				ada.ID,
				d1,
			); got["location_clone_2"] != "E2" ||
				got["location_clone_1"] != "F3" {
				t.Errorf("after the trim: %v", got)
			}

			// A copy that moves to another deck takes its text along.
			moved := b
			moved.DeckID = d2
			moved.Slot = "G4"
			must(t, s.SetCopy(ctx, ada, moved))

			if got := locOf(t, s, ada.ID, d1); got["location_clone_2"] != "" {
				t.Errorf("the old deck: %v", got)
			}

			if got := locOf(t, s, ada.ID, d2); got["location_clone_1"] != "G4" {
				t.Errorf("the new deck: %v", got)
			}

			// A text that was edited goes with a delete only if it is the slot.
			must(t, s.DeleteCopy(ctx, ada.ID, main.ID))

			if got := locOf(t, s, ada.ID, d1); got["location"] != "Shelf 2" {
				t.Errorf("after the delete of the main copy: %v", got)
			}
		})
	}
}

func TestLocationTextsPage(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada, bob := person("Ada"), person("Bob")

			var ids []string

			for range 3 {
				d := uuid.NewString()
				ids = append(ids, d)

				must(t, s.SetLocationText(ctx, ada, d, "location", "A1"))
			}

			slices.Sort(ids)
			must(t, s.SetMine(ctx, ada, ids[0], true))

			_, err := s.WriteLocations(
				ctx,
				ada,
				[]tracking.LocationItem{{DeckID: ids[0], Clone: 2, Text: "Q"}},
				nil,
			)
			must(t, err)

			pg, err := s.LocationTexts(ctx, ada.ID, "", 2)
			if err != nil || len(pg) != 2 || pg[0].DeckID != ids[0] || pg[1].DeckID != ids[1] {
				t.Fatalf("page 1 = %+v %v", pg, err)
			}

			if len(pg[0].Clones) != 1 ||
				pg[0].Clones[0] != (tracking.CloneText{Clone: 2, Text: "Q"}) {
				t.Errorf("clones = %+v", pg[0].Clones)
			}

			pg, err = s.LocationTexts(ctx, ada.ID, ids[1], 5)
			if err != nil || len(pg) != 1 || pg[0].DeckID != ids[2] || pg[0].Location != "A1" {
				t.Errorf("page 2 = %+v %v", pg, err)
			}

			if pg, err := s.LocationTexts(ctx, bob.ID, "", 5); err != nil || len(pg) != 0 {
				t.Errorf("bob = %+v %v", pg, err)
			}

			if _, err := s.LocationTexts(ctx, ada.ID, "nope", 5); err == nil {
				t.Error("a bad after")
			}
		})
	}
}
