package tracking_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

// The number of a clone does not change with its history, and the text that
// the person typed stays with its copy.
func TestCloneNumbersAndTexts(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")
			deck := uuid.NewString()
			a, b := newHash(), newHash()

			must(t, s.SetCopy(ctx, ada, tracking.Copy{
				ID: a, DeckID: deck, Slot: "C1", Status: "clone", Clone: true,
				History: []tracking.CopyRow{{At: 1000, Slot: "C1", Status: "clone"}},
			}))
			must(t, s.SetCopy(ctx, ada, tracking.Copy{
				ID: b, DeckID: deck, Slot: "C2", Status: "clone", Clone: true,
				History: []tracking.CopyRow{{At: 2000, Slot: "C2", Status: "clone"}},
			}))
			must(t, s.SetLocationText(ctx, ada, deck, "location_clone_1", "first"))
			must(t, s.SetLocationText(ctx, ada, deck, "location_clone_2", "second"))

			// A keeps its place when a PUT trims its history to rows that are newer.
			var rows []tracking.CopyRow
			for i := range tracking.MaxCopyHistory {
				rows = append(
					rows,
					tracking.CopyRow{At: int64(3000 + i), Slot: "C1", Status: "clone"},
				)
			}

			must(t, s.SetCopy(ctx, ada, tracking.Copy{
				ID: a, DeckID: deck, Slot: "C1", Status: "clone", Clone: true, History: rows,
			}))

			got := locOf(t, s, ada.ID, deck)
			if got["location_clone_1"] != "first" || got["location_clone_2"] != "second" {
				t.Fatalf("after the history trim: %v", got)
			}

			// The clone A goes: B becomes clone 1 with its own text.
			must(t, s.DeleteCopy(ctx, ada.ID, a))

			got = locOf(t, s, ada.ID, deck)
			if got["location_clone_1"] != "second" || got["location_clone_2"] != "" {
				t.Errorf("after the delete: %v", got)
			}

			// A new clone is not given the text of the deleted one.
			c := newHash()
			must(t, s.SetCopy(ctx, ada, tracking.Copy{
				ID: c, DeckID: deck, Slot: "C3", Status: "clone", Clone: true,
			}))

			got = locOf(t, s, ada.ID, deck)
			if got["location_clone_1"] != "second" || got["location_clone_2"] != "C3" {
				t.Errorf("after a new clone: %v", got)
			}

			// The export has no text of the deleted copy.
			ex, err := s.Export(ctx, ada.ID)
			must(t, err)

			for _, e := range ex.LocationTexts {
				if e.Field == a {
					t.Errorf("the text of a deleted copy is kept: %+v", e)
				}
			}
		})
	}
}
