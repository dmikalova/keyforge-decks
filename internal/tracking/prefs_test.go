package tracking_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/query"
	"github.com/google/uuid"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

func TestPrefs(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada, bob := person("Ada"), person("Bob")

			got, err := s.Prefs(ctx, ada.ID)
			if err != nil || got != tracking.DefaultPrefs() {
				t.Fatalf("default = %+v %v", got, err)
			}

			if !got.Notes || !got.Tags || got.Record || got.Location ||
				got.LocationLabel != "Location" {
				t.Errorf("the defaults are notes and tags shown, the rest hidden: %+v", got)
			}

			next, ok := got.Set(tracking.PrefLocation, true)
			if !ok {
				t.Fatal("location is a built-in field")
			}

			next.Notes = false
			next.LocationLabel = "  Box  "

			must(t, s.SetPrefs(ctx, ada, next))

			got, _ = s.Prefs(ctx, ada.ID)
			if got.Notes || !got.Tags || !got.Location || got.LocationLabel != "Box" {
				t.Errorf("saved = %+v", got)
			}

			if other, _ := s.Prefs(ctx, bob.ID); other != tracking.DefaultPrefs() {
				t.Errorf("bob has the prefs of ada: %+v", other)
			}

			next.LocationLabel = "   "
			must(t, s.SetPrefs(ctx, ada, next))

			if got, _ = s.Prefs(ctx, ada.ID); got.LocationLabel != "Location" {
				t.Errorf("an empty name = %q, want the default", got.LocationLabel)
			}

			next.LocationLabel = strings.Repeat("x", 33)
			if err := s.SetPrefs(ctx, ada, next); !errors.Is(err, tracking.ErrBadLabel) {
				t.Errorf("a long name: %v", err)
			}

			next.LocationLabel = "a\nb"
			if err := s.SetPrefs(ctx, ada, next); !errors.Is(err, tracking.ErrBadLabel) {
				t.Errorf("a name with a line break: %v", err)
			}

			if _, ok := got.Set("nope", true); ok {
				t.Error("a name that is not a built-in field")
			}

			ex, err := s.Export(ctx, ada.ID)
			if err != nil || ex.Prefs == nil || !ex.Prefs.Location {
				t.Errorf("export prefs = %+v %v", ex.Prefs, err)
			}

			must(t, s.Delete(ctx, ada.ID))

			if got, _ = s.Prefs(ctx, ada.ID); got != tracking.DefaultPrefs() {
				t.Errorf("the prefs stay after the delete: %+v", got)
			}
		})
	}
}

func TestLocationSearch(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada, bob := person("Ada"), person("Bob")
			d1, d2, d3 := uuid.NewString(), uuid.NewString(), uuid.NewString()
			h := newHash

			// Two copies in one slot, a clone, a copy without a slot.
			must(t, s.SetCopy(ctx, ada, tracking.Copy{
				ID: h(), DeckID: d1, Slot: "B215", Status: "owned",
			}))
			must(t, s.SetCopy(ctx, ada, tracking.Copy{
				ID: h(), DeckID: d2, Slot: "B215", Status: "claimed",
			}))
			must(t, s.SetCopy(ctx, ada, tracking.Copy{
				ID: h(), DeckID: d1, Slot: "D312", Status: "clone", Clone: true,
			}))
			must(t, s.SetCopy(ctx, ada, tracking.Copy{
				ID: h(), DeckID: d3, Slot: "B300", Status: "owned",
			}))
			must(
				t,
				s.SetCopy(
					ctx,
					ada,
					tracking.Copy{ID: h(), DeckID: uuid.NewString(), Status: "owned"},
				),
			)
			must(t, s.SetCopy(ctx, bob, tracking.Copy{
				ID: h(), DeckID: d1, Slot: "B215", Status: "owned",
			}))

			match := func(p tracking.Person, op query.Op, value string) []string {
				t.Helper()

				got, err := s.Match(ctx, p.ID, deckindex.UserTerm{
					Field: "my.location", Op: op, Value: value,
				})
				if err != nil {
					t.Fatal(err)
				}

				slices.Sort(got)

				return got
			}

			want := func(ids ...string) []string {
				slices.Sort(ids)

				return ids
			}

			for _, c := range []struct {
				name  string
				op    query.Op
				value string
				want  []string
			}{
				{"exact slot, two decks", query.OpEq, "B215", want(d1, d2)},
				{"exact, any case", query.OpEq, "b215", want(d1, d2)},
				{"the clone slot", query.OpEq, "D312", want(d1)},
				{"box prefix B2", query.OpHas, "B2", want(d1, d2)},
				{"column prefix B", query.OpHas, "B", want(d1, d2, d3)},
				{"box prefix B3", query.OpHas, "B3", want(d3)},
				{"a box that is not there", query.OpHas, "Z", nil},
				{"any slot", query.OpHas, "", want(d1, d2, d3)},
			} {
				if got := match(ada, c.op, c.value); !slices.Equal(got, c.want) {
					t.Errorf("%s: got %v, want %v", c.name, got, c.want)
				}
			}

			// Another person sees only their own copies.
			if got := match(bob, query.OpHas, ""); !slices.Equal(got, []string{d1}) {
				t.Errorf("bob: %v", got)
			}

			if got := match(person("Cy"), query.OpHas, ""); len(got) != 0 {
				t.Errorf("a person without copies: %v", got)
			}

			// A detail that the person made first keeps the name.
			must(t, s.AddField(ctx, ada, "Location", tracking.KindText))
			must(t, s.SetFieldValue(ctx, ada, d3, "location", "shelf"))

			if got := match(ada, query.OpEq, "B215"); len(got) != 0 {
				t.Errorf("a detail named location still matched copies: %v", got)
			}

			if got := match(ada, query.OpEq, "shelf"); !slices.Equal(got, []string{d3}) {
				t.Errorf("the detail: %v", got)
			}
		})
	}
}

func TestDeckCopies(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada, bob := person("Ada"), person("Bob")
			d1 := uuid.NewString()

			must(t, s.SetCopy(ctx, ada, tracking.Copy{
				ID: newHash(), DeckID: d1, Slot: "D312", Status: "clone", Clone: true,
			}))
			must(t, s.SetCopy(ctx, ada, tracking.Copy{
				ID: newHash(), DeckID: d1, Slot: "B215", Status: "claimed",
			}))
			must(t, s.SetCopy(ctx, ada, tracking.Copy{ID: newHash(), DeckID: d1, Status: "owned"}))
			must(t, s.SetCopy(ctx, bob, tracking.Copy{
				ID: newHash(), DeckID: d1, Slot: "A100", Status: "owned",
			}))

			got, err := s.DeckCopies(ctx, ada.ID, d1)
			if err != nil || len(got) != 2 || got[0].Slot != "B215" || got[1].Slot != "D312" {
				t.Errorf("copies = %+v %v, want B215 then the clone D312", got, err)
			}

			if got, _ := s.DeckCopies(ctx, person("Cy").ID, d1); len(got) != 0 {
				t.Errorf("a stranger: %v", got)
			}
		})
	}
}
