package tracking_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/query"
	"github.com/google/uuid"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

// The main text is the slots of all the main copies of the deck, as long as
// it is what the slots gave. A copy that leaves takes only its own slot.
func TestMainCopiesShareTheText(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")
			d1, d2 := uuid.NewString(), uuid.NewString()

			a, b := copyOf(d1, "C1", false), copyOf(d1, "C2", false)

			must(t, s.SetCopy(ctx, ada, a))
			must(t, s.SetCopy(ctx, ada, b))

			if got := locOf(t, s, ada.ID, d1)["location"]; got != "C1, C2" {
				t.Fatalf("two main copies: %q", got)
			}

			// B leaves: A still sits at C1.
			must(t, s.DeleteCopy(ctx, ada.ID, b.ID))

			if got := locOf(t, s, ada.ID, d1)["location"]; got != "C1" {
				t.Errorf("after deleting B: %q", got)
			}

			// B again, then A moves within the deck and B moves to another deck.
			must(t, s.SetCopy(ctx, ada, b))

			a.Slot = "C3"
			must(t, s.SetCopy(ctx, ada, a))

			if got := locOf(t, s, ada.ID, d1)["location"]; got != "C2, C3" {
				t.Errorf("A moved: %q", got)
			}

			b.DeckID = d2
			must(t, s.SetCopy(ctx, ada, b))

			if got := locOf(t, s, ada.ID, d1)["location"]; got != "C3" {
				t.Errorf("B left the deck: %q", got)
			}

			if got := locOf(t, s, ada.ID, d2)["location"]; got != "C2" {
				t.Errorf("B arrived: %q", got)
			}

			// A clears its slot: the text goes with the last slot.
			a.Slot = ""
			must(t, s.SetCopy(ctx, ada, a))

			if got := locOf(t, s, ada.ID, d1)["location"]; got != "" {
				t.Errorf("A cleared: %q", got)
			}

			// A text that the person typed stays when a copy leaves.
			c := copyOf(d1, "E5", false)
			must(t, s.SetCopy(ctx, ada, c))
			must(t, s.SetLocationText(ctx, ada, d1, "location", "Shelf 2"))
			must(t, s.DeleteCopy(ctx, ada.ID, c.ID))

			if got := locOf(t, s, ada.ID, d1)["location"]; got != "Shelf 2" {
				t.Errorf("a typed text after a delete: %q", got)
			}

			// Slots past the text limit: whole slots that fit, and the text is
			// still derived, so a leaving copy rebuilds it.
			d3 := uuid.NewString()

			var long []tracking.Copy

			for _, slot := range []string{"AAAAAAAA1", "AAAAAAAA2", "AAAAAAAA3", "AAAAAAAA4"} {
				cp := copyOf(d3, slot, false)
				long = append(long, cp)
				must(t, s.SetCopy(ctx, ada, cp))
			}

			if got := locOf(t, s, ada.ID, d3)["location"]; got != "AAAAAAAA4, AAAAAAAA1, AAAAAAAA2" {
				t.Errorf("a long join: %q", got)
			}

			must(t, s.DeleteCopy(ctx, ada.ID, long[0].ID))

			if got := locOf(t, s, ada.ID, d3)["location"]; got != "AAAAAAAA2, AAAAAAAA3, AAAAAAAA4" {
				t.Errorf("a long join after a delete: %q", got)
			}
		})
	}
}

// When the slots do not all fit the text, the slot that is being saved is in
// it: a new copy is never the one that is left out.
func TestNewSlotIsNotLeftOut(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")
			d1 := uuid.NewString()

			a := copyOf(d1, "Shelf A - Box 01 - Row 1", false)
			b := copyOf(d1, "Shelf B - Box 02", false)

			must(t, s.SetCopy(ctx, ada, a))
			must(t, s.SetCopy(ctx, ada, b))

			if got := locOf(t, s, ada.ID, d1)["location"]; got != "Shelf B - Box 02" {
				t.Fatalf("new slot: %q", got)
			}

			ids, err := s.Match(ctx, ada.ID, deckindex.UserTerm{
				Field: "my.location", Op: query.OpEq, Value: "Shelf B - Box 02",
			})
			must(t, err)

			if !slices.Equal(ids, []string{d1}) {
				t.Errorf("my.location finds %v", ids)
			}

			// A leaves: the text is still B's (A was not in it). B leaves: no text.
			must(t, s.DeleteCopy(ctx, ada.ID, a.ID))

			if got := locOf(t, s, ada.ID, d1)["location"]; got != "Shelf B - Box 02" {
				t.Errorf("A left: %q", got)
			}

			// A comes back first and B is saved again at a new slot: B first.
			must(t, s.SetCopy(ctx, ada, a))

			b.Slot = "Shelf C - Box 03"
			must(t, s.SetCopy(ctx, ada, b))

			if got := locOf(t, s, ada.ID, d1)["location"]; got != "Shelf C - Box 03" {
				t.Errorf("B moved: %q", got)
			}

			// B leaves while the text is made of its slot only: A's slot returns.
			must(t, s.DeleteCopy(ctx, ada.ID, b.ID))

			if got := locOf(t, s, ada.ID, d1)["location"]; got != "Shelf A - Box 01 - Row 1" {
				t.Errorf("B left: %q", got)
			}

			// A text that the person typed with the slot in it stays.
			must(t, s.SetLocationText(ctx, ada, d1, "location", "Shelf A - Box 01, mine"))
			must(t, s.DeleteCopy(ctx, ada.ID, a.ID))

			if got := locOf(t, s, ada.ID, d1)["location"]; got != "Shelf A - Box 01, mine" {
				t.Errorf("a typed text: %q", got)
			}
		})
	}
}

// A slot can have ", " in it: the text of such a slot is found by the whole
// slot, and a part of it is still a place.
func TestMatchSlotWithComma(t *testing.T) {
	byDeck := map[string][]tracking.LocationText{
		"d1": {{Key: "location", Text: "Box 1, row 2, C3"}},
	}

	cases := []struct {
		op, want string
		found    bool
	}{
		{"=", "Box 1, row 2", true},
		{"=", "row 2, C3", true},
		{"=", "Box 1, row 2, C3", true},
		{"=", "Box 1", true},
		{"=", "C3", true},
		{"=", "Box 1, C3", false},
		{"=", "Box 1, row", false},
		{":", "Box 1, ro", true},
		{":", "row 2, C", true},
		{":", "Box 1, row 2, C3, x", false},
		{":", "C", true},
		{":", "1, row", false},
	}

	for _, c := range cases {
		got := tracking.MatchLocationTexts(byDeck, "location", c.op, c.want)
		if (len(got) == 1) != c.found {
			t.Errorf("%s %q = %v, want found %v", c.op, c.want, got, c.found)
		}
	}
}

// A text that is a list of places matches each place.
func TestMatchLocationParts(t *testing.T) {
	byDeck := map[string][]tracking.LocationText{
		"d1": {{Key: "location", Text: "C1, C2"}},
		"d2": {{Key: "location", Text: "Shelf"}, {Key: "location_clone_1", Text: "B12"}},
		"d3": {{Key: "location"}},
	}

	cases := []struct {
		key, op, want string
		decks         []string
	}{
		{"location", "=", "C2", []string{"d1"}},
		{"location", "=", "c1", []string{"d1"}},
		{"location", "=", "C1, C2", []string{"d1"}},
		{"location", "=", "C", nil},
		{"location", ":", "C", []string{"d1"}},
		{"location", ":", "B1", []string{"d2"}},
		{"location", ":", "Sh", []string{"d2"}},
		{"location", ":", "2", nil},
		{"location", "=", "", []string{"d1", "d2"}},
		{"location_clone_1", "=", "B12", []string{"d2"}},
		{"location_clone_1", "=", "C2", nil},
	}

	for _, c := range cases {
		got := tracking.MatchLocationTexts(byDeck, c.key, c.op, c.want)
		slices.Sort(got)

		if !slices.Equal(got, c.decks) {
			t.Errorf("%s %s %q = %v, want %v", c.key, c.op, c.want, got, c.decks)
		}
	}
}

// A batch that reaches MaxLocationTexts answers invalid for the new texts that
// do not fit and writes the rest, and the gate is asked only for a write.
func TestWriteLocationsAtTheLimit(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")

			// 400 decks of 50 texts: the main text and 49 clones.
			per := tracking.MaxLocationTexts / 50
			decks := make([]string, per)

			for i := range decks {
				decks[i] = uuid.NewString()
			}

			must(t, s.AddMarks(ctx, ada, decks, tracking.SourceAmasser))

			var batch []tracking.LocationItem

			flush := func() {
				t.Helper()

				res, err := s.WriteLocations(ctx, ada, batch, nil)
				must(t, err)

				for i, r := range res {
					if r != tracking.LocationWritten {
						t.Fatalf("fill %d: %s", i, r)
					}
				}

				batch = batch[:0]
			}

			for _, d := range decks {
				for c := range 50 {
					batch = append(batch, tracking.LocationItem{DeckID: d, Clone: c, Text: "T"})
					if len(batch) == 200 {
						flush()
					}
				}
			}

			if len(batch) > 0 {
				flush()
			}

			asked := 0
			gate := func() bool { asked++; return true }

			res, err := s.WriteLocations(ctx, ada, []tracking.LocationItem{
				{DeckID: decks[0], Clone: 50, Text: "new"},   // new, past the limit
				{DeckID: decks[0], Text: "changed"},          // a change of a text
				{DeckID: decks[1], Clone: 1, Text: ""},       // a clear frees a place
				{DeckID: decks[1], Clone: 50, Text: "fits"},  // new, in the place
				{DeckID: decks[2], Clone: 50, Text: "again"}, // new, no place left
				{DeckID: uuid.NewString(), Text: "x"},        // not claimed
			}, gate)
			must(t, err)

			want := []tracking.LocationOutcome{
				tracking.LocationInvalid, tracking.LocationWritten, tracking.LocationCleared,
				tracking.LocationWritten, tracking.LocationInvalid, tracking.LocationUnknown,
			}
			if !slices.Equal(res, want) || asked != 1 {
				t.Errorf("outcomes = %v (gate %d), want %v", res, asked, want)
			}

			if got := locOf(t, s, ada.ID, decks[0]); got["location"] != "changed" ||
				got["location_clone_50"] != "" {
				t.Errorf("deck 0: %v", got)
			}

			if got := locOf(t, s, ada.ID, decks[1]); got["location_clone_50"] != "fits" ||
				got["location_clone_1"] != "" {
				t.Errorf("deck 1: %v", got)
			}

			// A poll of unknown decks never asks the gate; a gate that says no
			// stops a write and writes nothing.
			asked = 0

			_, err = s.WriteLocations(ctx, ada,
				[]tracking.LocationItem{{DeckID: uuid.NewString(), Text: "x"}}, gate)
			must(t, err)

			if asked != 0 {
				t.Errorf("a poll asked the gate %d times", asked)
			}

			_, err = s.WriteLocations(
				ctx,
				ada,
				[]tracking.LocationItem{
					{DeckID: decks[3], Text: "no"},
				},
				func() bool { return false },
			)
			if !errors.Is(err, tracking.ErrWriteLimit) {
				t.Errorf("a closed gate = %v", err)
			}

			if got := locOf(t, s, ada.ID, decks[3]); got["location"] != "T" {
				t.Errorf("a closed gate wrote: %v", got)
			}
		})
	}
}

// A person who is deleted and comes back starts with plain texts: what they
// edit stays, in this process and in a second one.
func TestDeletedPersonComesBack(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")
			d1 := uuid.NewString()

			must(t, s.SetCopy(ctx, ada, copyOf(d1, "A1", false)))
			must(t, s.SetLocationText(ctx, ada, d1, "location", "Hand"))
			must(t, s.Delete(ctx, ada.ID))

			if got := locOf(t, s, ada.ID, d1); got["location"] != "" {
				t.Fatalf("after the delete: %v", got)
			}

			cp := copyOf(d1, "B2", false)
			cl := copyOf(d1, "C3", true)

			must(t, s.SetCopy(ctx, ada, cp))
			must(t, s.SetCopy(ctx, ada, cl))
			must(t, s.SetLocationText(ctx, ada, d1, "location", "Edited"))
			must(t, s.SetLocationText(ctx, ada, d1, "location_clone_1", "Clone edited"))

			check := func(t *testing.T, s tracking.Store, why string) {
				t.Helper()

				want := map[string]string{"location": "Edited", "location_clone_1": "Clone edited"}
				if got := locOf(t, s, ada.ID, d1); !equalMap(got, want) {
					t.Errorf("%s: %v, want %v", why, got, want)
				}
			}

			check(t, s, "same process")

			// A copy saved as it was keeps the edit.
			must(t, s.SetCopy(ctx, ada, cp))
			check(t, s, "a copy saved again")
		})
	}
}
