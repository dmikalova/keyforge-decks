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
