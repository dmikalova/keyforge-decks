package tracking_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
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

			if !got.Mine || !got.Notes || !got.Tags || !got.Details || got.Record || got.Location ||
				got.LocationLabel != "Location" {
				t.Errorf(
					"the defaults are mine, notes, tags and details shown, the rest hidden: %+v",
					got,
				)
			}

			// Each switch writes its own column: the others stay.
			must(t, s.SetPref(ctx, bob, tracking.PrefMine, false))
			must(t, s.SetPref(ctx, bob, tracking.PrefDetails, false))
			must(t, s.SetLocationLabel(ctx, bob, "Shelf"))
			must(t, s.SetPref(ctx, bob, tracking.PrefRecord, true))

			if b, _ := s.Prefs(ctx, bob.ID); b != (tracking.ViewPrefs{
				Notes: true, Tags: true, Record: true, LocationLabel: "Shelf",
			}) {
				t.Errorf("bob = %+v", b)
			}

			must(t, s.SetPref(ctx, bob, tracking.PrefMine, true))

			if b, _ := s.Prefs(ctx, bob.ID); !b.Mine || b.Details || b.LocationLabel != "Shelf" {
				t.Errorf("bob after mine on = %+v", b)
			}

			bex, err := s.Export(ctx, bob.ID)
			if err != nil || bex.Prefs == nil || !bex.Prefs.Mine || bex.Prefs.Details ||
				!bex.Prefs.Record || bex.Prefs.LocationLabel != "Shelf" {
				t.Errorf("bob export prefs = %+v %v", bex.Prefs, err)
			}

			must(t, s.Delete(ctx, bob.ID))

			if b, _ := s.Prefs(ctx, bob.ID); b != tracking.DefaultPrefs() {
				t.Errorf("bob after the delete = %+v", b)
			}

			must(t, s.SetPref(ctx, ada, tracking.PrefLocation, true))
			must(t, s.SetPref(ctx, ada, tracking.PrefNotes, false))
			must(t, s.SetLocationLabel(ctx, ada, "  Box  "))

			got, _ = s.Prefs(ctx, ada.ID)
			if got.Notes || !got.Tags || !got.Location || got.LocationLabel != "Box" {
				t.Errorf("saved = %+v", got)
			}

			if err := s.SetPref(ctx, ada, "nope", true); !errors.Is(err, tracking.ErrNoPref) {
				t.Errorf("an unknown field: %v", err)
			}

			must(t, s.SetLocationLabel(ctx, ada, "   "))

			if got, _ = s.Prefs(ctx, ada.ID); got.LocationLabel != "Location" {
				t.Errorf("an empty name = %q, want the default", got.LocationLabel)
			}

			if err := s.SetLocationLabel(
				ctx,
				ada,
				strings.Repeat("x", 33),
			); !errors.Is(
				err,
				tracking.ErrBadLabel,
			) {
				t.Errorf("a long name: %v", err)
			}

			if err := s.SetLocationLabel(ctx, ada, "a\nb"); !errors.Is(err, tracking.ErrBadLabel) {
				t.Errorf("a name with a line break: %v", err)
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

		})
	}
}

func TestLocationStatusSearch(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada, bob := person("Ada"), person("Bob")
			d1, d2, d3, d4 := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
			h := newHash

			// d1 has two copies with different statuses, d2 has one owned
			// copy, d4 has a pending copy, d3 has no copy of Ada.
			for _, c := range []tracking.Copy{
				{ID: h(), DeckID: d1, Slot: "B215", Status: "owned"},
				{ID: h(), DeckID: d1, Slot: "D312", Status: "clone", Clone: true},
				{ID: h(), DeckID: d2, Slot: "B300", Status: "owned"},
				{ID: h(), DeckID: d4, Status: "pending"},
			} {
				must(t, s.SetCopy(ctx, ada, c))
			}

			must(t, s.SetCopy(ctx, bob, tracking.Copy{
				ID: h(), DeckID: d3, Slot: "B215", Status: "claimed",
			}))

			match := func(p tracking.Person, op query.Op, value string) []string {
				t.Helper()

				got, err := s.Match(ctx, p.ID, deckindex.UserTerm{
					Field: "my.location.status", Op: op, Value: value,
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
				{"owned", query.OpEq, "owned", want(d1, d2)},
				{"clone, any case", query.OpEq, "CLONE", want(d1)},
				{"no copy of Ada is claimed", query.OpEq, "claimed", nil},
				{"contains own", query.OpHas, "own", want(d1, d2)},
				{"contains lone", query.OpHas, "lone", want(d1)},
				{"any status", query.OpHas, "", want(d1, d2, d4)},
				// The index complements != (as for tag:), so the store answers as for =.
				{"not clone", query.OpNe, "clone", want(d1)},
				{"not owned", query.OpNe, "owned", want(d1, d2)},
				{"empty not", query.OpNe, "", want(d1, d2, d4)},
			} {
				if got := match(ada, c.op, c.value); !slices.Equal(got, c.want) {
					t.Errorf("%s: got %v, want %v", c.name, got, c.want)
				}
			}

			// A deck without a copy of the person is not in the answer, and a
			// person sees only their own copies.
			if got := match(bob, query.OpEq, "claimed"); !slices.Equal(got, []string{d3}) {
				t.Errorf("bob: %v", got)
			}

			if got := match(bob, query.OpEq, "owned"); len(got) != 0 {
				t.Errorf("bob sees a copy of Ada: %v", got)
			}

			// A number compare has no meaning for a status.
			got, err := s.Match(ctx, ada.ID, deckindex.UserTerm{
				Field: "my.location.status", Op: query.OpGt, Num: 1, Count: true,
			})
			if err != nil || len(got) != 0 {
				t.Errorf("a count compare: %v %v", got, err)
			}
		})
	}
}

func TestPrefsConcurrent(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")

			// A label change and an eye click at once keep both.
			for i := range 30 {
				var wg sync.WaitGroup

				wg.Add(2)

				go func() {
					defer wg.Done()

					must(t, s.SetLocationLabel(ctx, ada, "Box "+strconv.Itoa(i)))
				}()

				go func() {
					defer wg.Done()

					must(t, s.SetPref(ctx, ada, tracking.PrefLocation, i%2 == 0))
				}()

				wg.Wait()

				got, err := s.Prefs(ctx, ada.ID)
				if err != nil || got.LocationLabel != "Box "+strconv.Itoa(i) ||
					got.Location != (i%2 == 0) {
					t.Fatalf("round %d: %+v %v", i, got, err)
				}
			}
		})
	}
}

func TestBuiltinDetailNames(t *testing.T) {
	builtin := map[string]error{
		"Tag": tracking.ErrFieldName, "my.tags": tracking.ErrFieldName,
		"Note": tracking.ErrFieldName, " NOTES ": tracking.ErrFieldName,
		"Location": tracking.ErrFieldLocation, "Location clone 1": tracking.ErrFieldLocation,
		"Win rate": tracking.ErrFieldWinRate, "my.win_rate": tracking.ErrFieldWinRate,
		" WIN  RATE %": tracking.ErrFieldWinRate,
	}

	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")

			must(t, s.AddField(ctx, ada, "Spot", tracking.KindText))

			for name, want := range builtin {
				if err := s.AddField(ctx, ada, name, tracking.KindNumber); !errors.Is(err, want) {
					t.Errorf("add %q = %v, want %v", name, err, want)
				}

				if err := s.RenameField(ctx, ada.ID, "spot", name); !errors.Is(err, want) {
					t.Errorf("rename to %q = %v, want %v", name, err, want)
				}
			}

			must(t, s.AddField(ctx, ada, "Win rate at home", tracking.KindNumber))
		})
	}
}

func TestLocationDetailName(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")

			// A new detail cannot take the key of the built-in field.
			for _, name := range []string{"Location", "my.location", " LOCATION "} {
				if err := s.AddField(
					ctx,
					ada,
					name,
					tracking.KindText,
				); !errors.Is(
					err,
					tracking.ErrFieldLocation,
				) {
					t.Errorf("add %q: %v", name, err)
				}
			}

			must(t, s.AddField(ctx, ada, "Spot", tracking.KindText))

			if err := s.RenameField(
				ctx,
				ada.ID,
				"spot",
				"Location",
			); !errors.Is(
				err,
				tracking.ErrFieldLocation,
			) {
				t.Errorf("rename to location: %v", err)
			}

			// A longer name with the same words is a different key.
			must(t, s.AddField(ctx, ada, "Location of box", tracking.KindText))
		})
	}
}

func TestLocationCountOps(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")
			d1 := uuid.NewString()

			must(t, s.SetCopy(ctx, ada, tracking.Copy{
				ID: newHash(), DeckID: d1, Slot: "B215", Status: "owned",
			}))

			for _, t0 := range []deckindex.UserTerm{
				{Field: "my.location", Op: query.OpGt, Num: 3, Count: true},
			} {
				got, err := s.Match(ctx, ada.ID, t0)
				if err != nil || len(got) != 0 {
					t.Errorf("%+v matched %v %v, want no deck", t0, got, err)
				}
			}

			got, _ := s.Match(ctx, ada.ID, deckindex.UserTerm{
				Field: "my.location", Op: query.OpNe, Value: "A1",
			})
			if len(got) != 0 {
				t.Errorf("!= another slot is the set of =, the index complements it: %v", got)
			}

			// != is the same set as =, and an empty != is any slot.
			for value, want := range map[string]int{"B215": 1, "b215": 1, "": 1} {
				got, _ := s.Match(ctx, ada.ID, deckindex.UserTerm{
					Field: "my.location", Op: query.OpNe, Value: value,
				})
				if len(got) != want {
					t.Errorf("!=%q: %v, want %d deck", value, got, want)
				}
			}
		})
	}
}
