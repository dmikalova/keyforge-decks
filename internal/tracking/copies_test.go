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

func TestDeckOfHash(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada, bob := person("Ada"), person("Bob")
			h, deck := newHash(), uuid.NewString()

			if _, ok, err := s.DeckOfHash(ctx, ada.ID, h); err != nil || ok {
				t.Fatalf("unknown hash: %v %v", ok, err)
			}

			// A clone does not answer, also when it is linked to a deck.
			must(t, s.SetCopy(ctx, ada, tracking.Copy{
				ID: h, Hash: h, DeckID: deck, Status: "clone", Clone: true,
			}))

			if _, ok, _ := s.DeckOfHash(ctx, ada.ID, h); ok {
				t.Error("a linked clone answered")
			}

			// A copy without a deck does not answer.
			must(
				t,
				s.SetCopy(ctx, ada, tracking.Copy{ID: h, Hash: h, Status: "clone", Clone: true}),
			)

			if _, ok, _ := s.DeckOfHash(ctx, ada.ID, h); ok {
				t.Error("a copy without a deck answered")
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

// allCopies reads all the copies of a person in small pages.
func allCopies(t *testing.T, s tracking.Store, userID string) ([]tracking.Copy, error) {
	t.Helper()

	var out []tracking.Copy

	after := ""

	for {
		page, err := s.Copies(context.Background(), userID, after, 3)
		if err != nil {
			return nil, err
		}

		out = append(out, page...)

		if len(page) < 3 {
			return out, nil
		}

		after = page[len(page)-1].ID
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

			got, err := allCopies(t, s, ada.ID)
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

			got, _ = allCopies(t, s, ada.ID)
			if h := got[0].History; len(h) != 3 || h[1].Slot != "B150" {
				t.Errorf("merged history = %+v", h)
			}

			// A person with the same copy ID sees nothing and changes nothing.
			if other, err := allCopies(t, s, bob.ID); err != nil || len(other) != 0 {
				t.Errorf("bob sees %+v %v", other, err)
			}

			must(t, s.DeleteCopy(ctx, bob.ID, id))

			if got, _ = allCopies(t, s, ada.ID); len(got) != 1 {
				t.Fatalf("bob deleted the copy of ada: %+v", got)
			}

			must(t, s.SetCopy(ctx, bob, tracking.Copy{ID: id, Slot: "A1", Status: "pending"}))

			if got, _ = allCopies(t, s, ada.ID); got[0].Slot != "C200" {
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

			if got, _ = allCopies(t, s, ada.ID); len(got) != 1 || !got[0].Clone ||
				got[0].DeckID != "" {
				t.Errorf("after delete = %+v", got)
			}

			// The delete of the person removes the copies.
			must(t, s.Delete(ctx, ada.ID))

			if got, _ = allCopies(t, s, ada.ID); len(got) != 0 {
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

			got, err := allCopies(t, s, ada.ID)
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
	got, _ := s.Copies(ctx, ada.ID, "", 1)
	must(t, s.SetCopy(ctx, ada, tracking.Copy{ID: got[0].ID, Status: "owned", Slot: "A100"}))
}

func TestCopyPages(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")

			var ids []string

			for range 8 {
				id := newHash()
				ids = append(ids, id)
				must(t, s.SetCopy(ctx, ada, tracking.Copy{ID: id, Status: "pending", Slot: "A1"}))
			}

			slices.Sort(ids)

			got, err := allCopies(t, s, ada.ID)
			must(t, err)

			if len(got) != 8 {
				t.Fatalf("copies = %d", len(got))
			}

			for i, c := range got {
				if c.ID != ids[i] {
					t.Fatalf("copy %d = %s, want %s", i, c.ID, ids[i])
				}
			}

			page, err := s.Copies(ctx, ada.ID, ids[2], 2)
			must(t, err)

			if len(page) != 2 || page[0].ID != ids[3] || page[1].ID != ids[4] {
				t.Errorf("page after %s = %+v", ids[2], page)
			}

			if _, err := s.Copies(ctx, ada.ID, "", 0); !errors.Is(err, tracking.ErrBadCopy) {
				t.Errorf("limit 0: %v", err)
			}

			if _, err := s.Copies(ctx, ada.ID, "nope", 5); !errors.Is(err, tracking.ErrBadCopy) {
				t.Errorf("a bad after: %v", err)
			}
		})
	}
}

func TestCopyLowerCaseAndOrder(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")
			deck := uuid.NewString()
			upper := strings.ToUpper(deck)

			for name, c := range map[string]tracking.Copy{
				"a deck copy ID": {ID: "deck:" + upper, Status: "owned"},
				"a deck ID":      {ID: "deck:" + deck, DeckID: upper, Status: "owned"},
			} {
				if err := s.SetCopy(ctx, ada, c); err == nil {
					t.Errorf("%s in upper case: no error", name)
				}
			}

			if err := s.DeleteCopy(
				ctx,
				ada.ID,
				"deck:"+upper,
			); !errors.Is(
				err,
				tracking.ErrBadCopy,
			) {
				t.Errorf("delete in upper case: %v", err)
			}

			// Rows of one millisecond keep the order in which the store got them.
			id := newHash()
			rows := []tracking.CopyRow{
				{At: 5, Slot: "Z9", Status: "owned"}, {At: 5, Slot: "A1", Status: "owned"},
				{At: 5, Slot: "M5", Status: "owned"}, {At: 4, Slot: "Q1", Status: "pending"},
			}
			must(t, s.SetCopy(ctx, ada, tracking.Copy{ID: id, Status: "owned", History: rows}))
			must(
				t,
				s.SetCopy(
					ctx,
					ada,
					tracking.Copy{ID: id, Status: "owned", History: []tracking.CopyRow{
						{At: 5, Slot: "B2", Status: "owned"},
					}},
				),
			)

			got, err := allCopies(t, s, ada.ID)
			must(t, err)

			var slots []string
			for _, r := range got[0].History {
				slots = append(slots, r.Slot)
			}

			if want := "Q1 Z9 A1 M5 B2"; strings.Join(slots, " ") != want {
				t.Errorf("history order = %v, want %s", slots, want)
			}

			// A long history keeps the newest rows.
			long := newHash()

			var many []tracking.CopyRow
			for i := range 1200 {
				many = append(many, tracking.CopyRow{At: int64(i + 1), Slot: "S", Status: "owned"})
			}

			must(t, s.SetCopy(ctx, ada, tracking.Copy{ID: long, Status: "owned", History: many}))

			all, _ := allCopies(t, s, ada.ID)
			for _, c := range all {
				if c.ID == long &&
					(len(c.History) != tracking.MaxCopyHistory || c.History[len(c.History)-1].At != 1200) {
					t.Errorf("long history = %d rows", len(c.History))
				}
			}
		})
	}
}
