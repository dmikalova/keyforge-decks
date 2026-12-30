package tracking_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

func TestDeckOfHash(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada, bob := person("Ada"), person("Bob")
			h, deck := newHash(), uuid.NewString()

			if _, ok, err := s.DeckOfHash(ctx, ada.ID, h); err != nil || ok {
				t.Fatalf("unknown hash: %v %v", ok, err)
			}

			// A copy without a deck (a clone) does not answer.
			must(
				t,
				s.SetCopy(ctx, ada, tracking.Copy{ID: h, Hash: h, Status: "clone", Clone: true}),
			)

			if _, ok, _ := s.DeckOfHash(ctx, ada.ID, h); ok {
				t.Error("a clone without a deck answered")
			}

			must(
				t,
				s.SetCopy(ctx, ada, tracking.Copy{ID: h, Hash: h, DeckID: deck, Status: "owned"}),
			)

			if got, ok, err := s.DeckOfHash(ctx, ada.ID, h); err != nil || !ok || got != deck {
				t.Errorf("deck = %q %v %v, want %q", got, ok, err, deck)
			}

			// Only the copies of the person count.
			if _, ok, _ := s.DeckOfHash(ctx, bob.ID, h); ok {
				t.Error("bob found the hash of ada")
			}

			if _, _, err := s.DeckOfHash(ctx, ada.ID, "ABC"); !errors.Is(err, tracking.ErrBadHash) {
				t.Errorf("a bad hash: %v", err)
			}
		})
	}
}

func newHash() string {
	return strings.ReplaceAll(uuid.NewString()+uuid.NewString(), "-", "")[:64]
}

func TestCopies(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada, bob := person("Ada"), person("Bob")
			id, deck := newHash(), uuid.NewString()

			c := tracking.Copy{
				ID: id, Hash: id, DeckID: deck, Slot: "B100", Status: "owned",
				History: []tracking.CopyRow{{At: 1000, Slot: "B100", Status: "pending"}},
			}
			must(t, s.SetCopy(ctx, ada, c))

			// A second write with a new slot adds a row. The last row is the current slot.
			c.Slot = "C200"
			c.History = []tracking.CopyRow{
				{
					At:     1000,
					Slot:   "B100",
					Status: "pending",
				},
				{At: 2000, Slot: "C200", Status: "owned"},
			}
			must(t, s.SetCopy(ctx, ada, c))

			got, err := s.Copies(ctx, ada.ID)
			must(t, err)

			if len(got) != 1 || got[0].Slot != "C200" || got[0].DeckID != deck ||
				got[0].Hash != id || got[0].Status != "owned" || got[0].Clone {
				t.Fatalf("copies = %+v", got)
			}

			if h := got[0].History; len(h) != 2 || h[0].Slot != "B100" || h[1].Slot != "C200" ||
				h[1].At != 2000 {
				t.Errorf("history = %+v", h)
			}

			// Another device sends a row that is not in the list: it joins in time order.
			c.History = []tracking.CopyRow{{At: 1500, Slot: "B150", Status: "owned"}}
			must(t, s.SetCopy(ctx, ada, c))

			got, _ = s.Copies(ctx, ada.ID)
			if h := got[0].History; len(h) != 3 || h[1].Slot != "B150" {
				t.Errorf("merged history = %+v", h)
			}

			// A person with the same copy ID sees nothing and changes nothing.
			if other, err := s.Copies(ctx, bob.ID); err != nil || len(other) != 0 {
				t.Errorf("bob sees %+v %v", other, err)
			}

			must(t, s.DeleteCopy(ctx, bob.ID, id))

			if got, _ = s.Copies(ctx, ada.ID); len(got) != 1 {
				t.Fatalf("bob deleted the copy of ada: %+v", got)
			}

			must(t, s.SetCopy(ctx, bob, tracking.Copy{ID: id, Slot: "A1", Status: "pending"}))

			if got, _ = s.Copies(ctx, ada.ID); got[0].Slot != "C200" {
				t.Errorf("bob wrote the copy of ada: %+v", got)
			}

			// A clone has no deck: it is a copy that a person links later.
			cl := newHash()
			must(
				t,
				s.SetCopy(ctx, ada, tracking.Copy{ID: cl, Hash: cl, Status: "clone", Clone: true}),
			)

			ex, err := s.Export(ctx, ada.ID)
			must(t, err)

			if len(ex.Copies) != 2 || len(ex.Copies[0].History)+len(ex.Copies[1].History) != 3 {
				t.Errorf("export copies = %+v", ex.Copies)
			}

			// A delete is idempotent.
			must(t, s.DeleteCopy(ctx, ada.ID, id))
			must(t, s.DeleteCopy(ctx, ada.ID, id))

			if got, _ = s.Copies(
				ctx,
				ada.ID,
			); len(got) != 1 || !got[0].Clone ||
				got[0].DeckID != "" {
				t.Errorf("after delete = %+v", got)
			}

			// The delete of the person removes the copies.
			must(t, s.Delete(ctx, ada.ID))

			if got, _ = s.Copies(ctx, ada.ID); len(got) != 0 {
				t.Errorf("after the delete of the person = %+v", got)
			}
		})
	}
}

func TestCopyLimits(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")
			id := newHash()
			ok := tracking.Copy{ID: id, Hash: id, Status: "owned"}

			bad := map[string]tracking.Copy{
				"id":           {ID: "nope", Status: "owned"},
				"hash":         {ID: id, Hash: "ABC", Status: "owned"},
				"another hash": {ID: id, Hash: newHash(), Status: "owned"},
				"deck":         {ID: id, DeckID: "x", Status: "owned"},
				"status":       {ID: id, Status: "filed"},
				"slot": {
					ID:     id,
					Slot:   strings.Repeat("x", tracking.MaxSlot+1),
					Status: "owned",
				},
				"slot line": {ID: id, Slot: "B1\n2", Status: "owned"},
				"row status": {
					ID:      id,
					Status:  "owned",
					History: []tracking.CopyRow{{At: 1, Status: "x"}},
				},
				"row time": {
					ID:      id,
					Status:  "owned",
					History: []tracking.CopyRow{{At: -1, Status: "owned"}},
				},
			}
			for name, c := range bad {
				if err := s.SetCopy(ctx, ada, c); err == nil {
					t.Errorf("%s: no error", name)
				}
			}

			// The history keeps the newest rows.
			for i := range tracking.MaxCopyHistory + 5 {
				ok.History = append(ok.History, tracking.CopyRow{
					At: int64(i + 1), Slot: "B1" + string(rune('A'+i%20)), Status: "owned",
				})
			}

			must(t, s.SetCopy(ctx, ada, ok))

			got, err := s.Copies(ctx, ada.ID)
			must(t, err)

			if h := got[0].History; len(h) != tracking.MaxCopyHistory ||
				h[len(h)-1].At != int64(tracking.MaxCopyHistory+5) {
				t.Errorf("history rows = %d", len(h))
			}

			if err := s.DeleteCopy(ctx, ada.ID, "nope"); !errors.Is(err, tracking.ErrBadCopy) {
				t.Errorf("a bad copy ID: %v", err)
			}
		})
	}
}

func TestMaxCopies(t *testing.T) {
	ctx := context.Background()
	s, ada := tracking.NewMemory(), person("Ada")

	for range tracking.MaxCopies {
		id := newHash()
		must(t, s.SetCopy(ctx, ada, tracking.Copy{ID: id, Status: "pending"}))
	}

	if err := s.SetCopy(ctx, ada, tracking.Copy{ID: newHash(), Status: "pending"}); !errors.Is(
		err, tracking.ErrTooManyCopy) {
		t.Errorf("one copy too many: %v", err)
	}

	// A copy that is there can still change.
	got, _ := s.Copies(ctx, ada.ID)
	must(t, s.SetCopy(ctx, ada, tracking.Copy{ID: got[0].ID, Status: "owned", Slot: "A100"}))
}
