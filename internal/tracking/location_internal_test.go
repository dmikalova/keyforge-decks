package tracking

import (
	"context"
	"os"
	"testing"

	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/query"
	"github.com/google/uuid"
)

// A person who made a detail named location before the built-in field
// existed keeps it: my.location reads the detail, not the copies.
func TestOldLocationDetailKeepsTheKey(t *testing.T) {
	ctx := context.Background()
	d1, d2 := uuid.NewString(), uuid.NewString()
	ada := Person{ID: uuid.NewString(), Name: "Ada"}
	term := deckindex.UserTerm{Field: "my.location", Op: query.OpEq, Value: "shelf"}

	check := func(t *testing.T, s Store) {
		t.Helper()

		if err := s.SetCopy(ctx, ada, Copy{
			ID: "deck:" + d1, DeckID: d1, Slot: "shelf", Status: "owned",
		}); err != nil {
			t.Fatal(err)
		}

		if err := s.SetFieldValue(ctx, ada, d2, "location", "shelf"); err != nil {
			t.Fatal(err)
		}

		got, err := s.Match(ctx, ada.ID, term)
		if err != nil || len(got) != 1 || got[0] != d2 {
			t.Errorf("my.location=shelf = %v %v, want the detail deck %s only", got, err, d2)
		}
	}

	t.Run("memory", func(t *testing.T) {
		m := NewMemory()
		m.person(ada).fields["location"] = Field{
			Name:  "location",
			Label: "Location",
			Kind:  KindText,
		}
		check(t, m)
	})

	if url := os.Getenv("DECKS_TEST_DATABASE_URL"); url != "" {
		t.Run("postgres", func(t *testing.T) {
			pg, err := Open(ctx, url)
			if err != nil {
				t.Fatal(err)
			}

			t.Cleanup(pg.Close)

			if err := pg.SetNote(ctx, ada, d2, "x"); err != nil {
				t.Fatal(err)
			}

			_, err = pg.pool.Exec(
				ctx,
				`INSERT INTO keyforge_decks.fields (user_id, name, label, kind)
				VALUES ($1::uuid, 'location', 'Location', 'text')`,
				ada.ID,
			)
			if err != nil {
				t.Fatal(err)
			}

			check(t, pg)
		})
	}
}

// The first design's text is migrated as it showed: a typed text is compared
// with the full join, a cut happens only without one, and what does not fit
// is counted.
func TestLegacyLocationsDropped(t *testing.T) {
	var mains []Copy
	for i, s := range []string{"AAAAAAAA1", "AAAAAAAA2", "AAAAAAAA3", "AAAAAAAA4"} {
		mains = append(mains, Copy{ID: string(rune('a' + i)), DeckID: "d", Slot: s})
	}

	full := "AAAAAAAA1, AAAAAAAA2, AAAAAAAA3, AAAAAAAA4"

	got, dropped := legacyLocations(mains, nil)
	if got[0].Text != "AAAAAAAA1, AAAAAAAA2, AAAAAAAA3" || dropped.Slots != 1 {
		t.Errorf("cut: %q %+v", got[0].Text, dropped)
	}

	got, dropped = legacyLocations(
		mains,
		map[string]LocOverride{LocationKey: {Body: "Shelf", Base: full}},
	)
	if got[0].Text != "Shelf" || dropped.Slots != 0 {
		t.Errorf("typed over the full join: %q %+v", got[0].Text, dropped)
	}

	got, _ = legacyLocations(
		mains,
		map[string]LocOverride{LocationKey: {Body: "Old", Base: "AAAAAAAA1"}},
	)
	if got[0].Text == "Old" {
		t.Error("a typed text over an older join showed")
	}

	var clones []Copy
	for i := range MaxClones + 3 {
		clones = append(
			clones,
			Copy{ID: CloneKey(i + 1), Slot: "S", Clone: true, Created: int64(i)},
		)
	}

	got, dropped = legacyLocations(clones, nil)
	if len(got) != MaxClones+1 || dropped.Clones != 3 {
		t.Errorf("clones: %d texts, %+v", len(got), dropped)
	}
}
