package tracking_test

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

func TestInOrder(t *testing.T) {
	id := func(s string) string { return s }
	in := []string{"a", "b", "c", "d"}

	if got := tracking.InOrder(
		in,
		[]string{"c", "a"},
		id,
	); !slices.Equal(
		got,
		[]string{"c", "a", "b", "d"},
	) {
		t.Errorf("listed first, the rest after in their order: %v", got)
	}

	if got := tracking.InOrder(
		in,
		[]string{"x", "d"},
		id,
	); !slices.Equal(
		got,
		[]string{"d", "a", "b", "c"},
	) {
		t.Errorf("a key without an item is ignored: %v", got)
	}

	if got := tracking.InOrder(in, nil, id); !slices.Equal(got, in) {
		t.Errorf("no order: %v", got)
	}

	if !slices.Equal(in, []string{"a", "b", "c", "d"}) {
		t.Errorf("the input changed: %v", in)
	}
}

func TestListOrder(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada, bob := person("Ada"), person("Bob")

			if got, err := s.ListOrder(ctx, ada.ID, tracking.OrderTag); err != nil || got != nil {
				t.Fatalf("no order yet = %v %v", got, err)
			}

			// Repeated and empty keys are dropped.
			must(t, s.SetListOrder(ctx, ada, tracking.OrderTag, []string{"b", "", "a", "b"}))
			must(t, s.SetListOrder(ctx, ada, tracking.OrderField, []string{"z"}))

			if got, _ := s.ListOrder(
				ctx,
				ada.ID,
				tracking.OrderTag,
			); !slices.Equal(
				got,
				[]string{"b", "a"},
			) {
				t.Errorf("tags = %v", got)
			}

			if got, _ := s.ListOrder(
				ctx,
				ada.ID,
				tracking.OrderField,
			); !slices.Equal(
				got,
				[]string{"z"},
			) {
				t.Errorf("fields = %v", got)
			}

			// A new order replaces the old one, and is the person's own.
			must(t, s.SetListOrder(ctx, ada, tracking.OrderTag, []string{"a", "b"}))

			if got, _ := s.ListOrder(
				ctx,
				ada.ID,
				tracking.OrderTag,
			); !slices.Equal(
				got,
				[]string{"a", "b"},
			) {
				t.Errorf("tags after = %v", got)
			}

			if got, _ := s.ListOrder(ctx, bob.ID, tracking.OrderTag); got != nil {
				t.Errorf("bob = %v", got)
			}

			if err := s.SetListOrder(ctx, ada, "decks", nil); err != tracking.ErrNoOrder {
				t.Errorf("another list = %v", err)
			}

			// A key is limited in characters, not bytes: 32 emoji are 128 bytes.
			long := strings.Repeat("🏠", 32)
			must(t, s.SetListOrder(ctx, ada, tracking.OrderTag, []string{long}))

			if got, _ := s.ListOrder(
				ctx,
				ada.ID,
				tracking.OrderTag,
			); !slices.Equal(
				got,
				[]string{long},
			) {
				t.Errorf("a long key was dropped: %v", got)
			}

			var many []string
			for i := range 300 {
				many = append(many, "k"+strconv.Itoa(i))
			}

			must(t, s.SetListOrder(ctx, ada, tracking.OrderField, many))

			if got, _ := s.ListOrder(
				ctx,
				ada.ID,
				tracking.OrderField,
			); len(
				got,
			) != tracking.MaxFields+2 {
				t.Errorf("too many keys kept: %d", len(got))
			}
		})
	}
}

// TestRenameKeepsOrder checks that a renamed tag or detail keeps its place.
func TestRenameKeepsOrder(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")
			deck := "0b1c2d3e-0000-4000-8000-000000000001"

			must(t, s.AddTag(ctx, ada, deck, "alpha"))
			must(t, s.AddTag(ctx, ada, deck, "beta"))
			must(t, s.SetListOrder(ctx, ada, tracking.OrderTag, []string{"beta", "alpha"}))
			must(t, s.RenameTag(ctx, ada.ID, "beta", "zeta"))

			if got, _ := s.ListOrder(
				ctx,
				ada.ID,
				tracking.OrderTag,
			); !slices.Equal(
				got,
				[]string{"zeta", "alpha"},
			) {
				t.Errorf("tags = %v", got)
			}

			must(t, s.AddField(ctx, ada, "Apple", tracking.KindText))
			must(t, s.AddField(ctx, ada, "Pear", tracking.KindText))
			must(t, s.SetListOrder(ctx, ada, tracking.OrderField, []string{"pear", "apple"}))
			must(t, s.RenameField(ctx, ada.ID, "pear", "Zucchini"))

			if got, _ := s.ListOrder(
				ctx,
				ada.ID,
				tracking.OrderField,
			); !slices.Equal(
				got,
				[]string{"zucchini", "apple"},
			) {
				t.Errorf("fields = %v", got)
			}
		})
	}
}

// TestSetFieldKind checks the change of the kind of a detail: the values
// convert, and a text that is not a number stops the change and stays.
func TestSetFieldKind(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")
			deck := "0b1c2d3e-0000-4000-8000-000000000002"

			must(t, s.AddField(ctx, ada, "Shelf", tracking.KindText))
			must(t, s.SetFieldValue(ctx, ada, deck, "shelf", "12"))
			must(t, s.SetFieldKind(ctx, ada.ID, "shelf", tracking.KindNumber))

			got, err := s.DeckFields(ctx, ada.ID, deck)
			if err != nil || len(got) != 1 || got[0].Kind != tracking.KindNumber ||
				got[0].Num != 12 {
				t.Fatalf("to number = %+v %v", got, err)
			}

			must(t, s.SetFieldKind(ctx, ada.ID, "shelf", tracking.KindText))

			if got, _ = s.DeckFields(
				ctx,
				ada.ID,
				deck,
			); got[0].Kind != tracking.KindText ||
				got[0].Text != "12" {
				t.Fatalf("to text = %+v", got)
			}

			must(t, s.SetFieldValue(ctx, ada, deck, "shelf", "top row"))

			if err := s.SetFieldKind(
				ctx,
				ada.ID,
				"shelf",
				tracking.KindNumber,
			); err != tracking.ErrFieldConvert {
				t.Fatalf("a text value = %v", err)
			}

			if got, _ = s.DeckFields(
				ctx,
				ada.ID,
				deck,
			); got[0].Kind != tracking.KindText ||
				got[0].Text != "top row" {
				t.Errorf("a refused change changed the detail: %+v", got)
			}

			if err := s.SetFieldKind(
				ctx,
				ada.ID,
				"none",
				tracking.KindText,
			); err != tracking.ErrNoField {
				t.Errorf("no detail = %v", err)
			}
		})
	}
}
