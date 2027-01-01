package tracking_test

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

// The first design derived the texts from the copies. A person with data of
// that design gets plain texts with the values that they saw, once.
func TestMigrateLocationsToPlainText(t *testing.T) {
	url := os.Getenv("DECKS_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("DECKS_TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()

	pool, err := pgxpool.New(ctx, url)
	must(t, err)
	t.Cleanup(pool.Close)

	s, err := tracking.Open(ctx, url)
	must(t, err)
	t.Cleanup(s.Close)

	ada, bob := person("Ada"), person("Bob")
	d1, d2, d3, d4 := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	main1, cl1, cl2 := newHash(), newHash(), newHash()
	main2, m4a, m4b, bobCopy := newHash(), newHash(), newHash(), newHash()

	exec := func(q string, args ...any) {
		t.Helper()

		_, err := pool.Exec(ctx, q, args...)
		must(t, err)
	}

	for _, p := range []tracking.Person{ada, bob} {
		exec(`INSERT INTO keyforge_decks.accounts (user_id, name) VALUES ($1, $2)`, p.ID, p.Name)
	}

	addCopy := func(user, id, deck, slot string, clone bool, age int) {
		exec(`INSERT INTO keyforge_decks.deck_copies
			(user_id, copy_id, deck_id, slot, status, clone, created_at)
			VALUES ($1, $2, $3, $4, 'owned', $5, now() - make_interval(mins => $6))`,
			user, id, deck, slot, clone, age)
	}
	text := func(user, deck, field, body, base string) {
		exec(`INSERT INTO keyforge_decks.location_texts (user_id, deck_id, field, body, base)
			VALUES ($1, $2, $3, $4, $5)`, user, deck, field, body, base)
	}

	// d1: a main copy with a typed text, and two clones, the second typed.
	addCopy(ada.ID, main1, d1, "C123", false, 10)
	addCopy(ada.ID, cl1, d1, "D1", true, 9)
	addCopy(ada.ID, cl2, d1, "E2", true, 5)
	text(ada.ID, d1, "location", "Shelf", "C123")
	text(ada.ID, d1, cl2, "mine", "E2")
	// d2: a typed text that a new slot overrode: the slot shows today.
	addCopy(ada.ID, main2, d2, "A1", false, 4)
	text(ada.ID, d2, "location", "Old", "Z0")
	// d3: a typed text on a deck without a copy.
	text(ada.ID, d3, "location", "Drawer", "")
	// d4: two main copies.
	addCopy(ada.ID, m4a, d4, "B2", false, 3)
	addCopy(ada.ID, m4b, d4, "B1", false, 2)
	// Bob has a copy of d1 too.
	addCopy(bob.ID, bobCopy, d1, "Z9", false, 1)

	want := map[string]map[string]string{
		d1: {"location": "Shelf", "location_clone_1": "D1", "location_clone_2": "mine"},
		d2: {"location": "A1"},
		d3: {"location": "Drawer"},
		d4: {"location": "B1, B2"},
	}

	for d, w := range want {
		if got := locOf(t, s, ada.ID, d); !equalMap(got, w) {
			t.Errorf("deck %s: %v, want %v", d[:4], got, w)
		}
	}

	if got := locOf(t, s, bob.ID, d1); !equalMap(got, map[string]string{"location": "Z9"}) {
		t.Errorf("bob: %v", got)
	}

	// The clones have their ordinals, and the flag is set: no second run.
	var n1, n2, rows int

	must(t, pool.QueryRow(ctx, `SELECT clone_n FROM keyforge_decks.deck_copies
		WHERE user_id = $1 AND copy_id = $2`, ada.ID, cl1).Scan(&n1))
	must(t, pool.QueryRow(ctx, `SELECT clone_n FROM keyforge_decks.deck_copies
		WHERE user_id = $1 AND copy_id = $2`, ada.ID, cl2).Scan(&n2))

	if n1 != 1 || n2 != 2 {
		t.Errorf("clone ordinals = %d, %d", n1, n2)
	}

	must(t, pool.QueryRow(ctx, `SELECT count(*) FROM keyforge_decks.location_texts
		WHERE user_id = $1`, ada.ID).Scan(&rows))

	if rows != 6 {
		t.Errorf("rows = %d, want 6", rows)
	}

	// The search and the export read the plain texts. A copy saved as it was
	// keeps the typed text, and the clone keeps its key.
	ex, err := s.Export(ctx, ada.ID)
	must(t, err)

	if len(ex.LocationTexts) != 6 {
		t.Errorf("export has %d texts", len(ex.LocationTexts))
	}

	must(t, s.SetCopy(ctx, ada, tracking.Copy{
		ID: cl2, DeckID: d1, Slot: "E2", Status: "owned", Clone: true,
	}))

	if got := locOf(t, s, ada.ID, d1); got["location_clone_2"] != "mine" {
		t.Errorf("a clone saved as it was: %v", got)
	}

	// Again: the texts do not change when the person has written since.
	must(t, s.SetLocationText(ctx, ada, d1, "location", "Moved"))

	s2, err := tracking.Open(ctx, url)
	must(t, err)
	t.Cleanup(s2.Close)

	if got := locOf(t, s2, ada.ID, d1); got["location"] != "Moved" {
		t.Errorf("a second process: %v", got)
	}
}
