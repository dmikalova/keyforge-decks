package tracking_test

import (
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

// onlyStore hides the batch read of a store, so ReadPage makes one call for
// each part.
type onlyStore struct{ tracking.Store }

// TestReadPage checks that the one request gives the same data as a call for
// each part, and that it holds no data of another person.
func TestReadPage(t *testing.T) {
	for name, s := range stores(t) {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			ada, bob := person("ada"), person("bob")
			d1, d2, d3 := uuid.NewString(), uuid.NewString(), uuid.NewString()

			must := func(err error) {
				t.Helper()

				if err != nil {
					t.Fatal(err)
				}
			}

			for _, p := range []tracking.Person{ada, bob} {
				must(s.SetMine(ctx, p, d1, true))
				must(s.SetNote(ctx, p, d1, p.Name+"'s note; -- $1"))
				must(s.AddTag(ctx, p, d1, "Trade "+p.Name))
				must(s.AddTag(ctx, p, d3, "Other"))
				must(s.AddField(ctx, p, "Wins", tracking.KindNumber))
				must(s.AddField(ctx, p, "Box", tracking.KindText))
				must(s.SetFieldValue(ctx, p, d1, "wins", "3"))
				must(s.SetFieldValue(ctx, p, d2, "box", "blue"))
				must(s.SetCopy(ctx, p, tracking.Copy{
					ID: "deck:" + d1, DeckID: d1, Slot: "C1", Status: "owned",
				}))
				must(s.SetLocationText(ctx, p, d2, tracking.LocationKey, "shelf"))
				must(s.SetPref(ctx, p, tracking.PrefNotes, false))
				must(s.SetListOrder(ctx, p, tracking.OrderField, []string{"wins", "box"}))
				must(s.SetListOrder(ctx, p, tracking.OrderTag, []string{"trade " + p.Name}))
			}

			got, err := tracking.ReadPage(ctx, s, ada.ID, []string{d1, d2})
			must(err)

			want, err := tracking.ReadPage(ctx, onlyStore{s}, ada.ID, []string{d1, d2})
			must(err)

			if !reflect.DeepEqual(got, want) {
				t.Errorf("one request:\n%+v\none call for each part:\n%+v", got, want)
			}

			if d := got.Decks[d1]; !d.Mine || d.Note != "ada's note; -- $1" ||
				len(got.Decks) != 1 || len(got.Tags) != 2 || len(got.Fields) != 2 ||
				got.Values[d2][0].Text != "blue" || got.Prefs.Notes ||
				got.Locations[d1][0].Text != "C1" || got.Locations[d2][0].Text != "shelf" {
				t.Errorf("page = %+v", got)
			}

			// A page without decks has the lists only.
			got, err = tracking.ReadPage(ctx, s, ada.ID, nil)
			must(err)

			if len(got.Decks)+len(got.Values)+len(got.Locations) != 0 || len(got.Tags) != 2 ||
				len(got.FieldOrder) != 2 {
				t.Errorf("page without decks = %+v", got)
			}

			// A person without data gets the defaults.
			got, err = tracking.ReadPage(ctx, s, uuid.NewString(), []string{d1})
			must(err)

			if len(got.Decks) != 0 || got.Prefs != tracking.DefaultPrefs() {
				t.Errorf("new person = %+v", got)
			}
		})
	}
}
