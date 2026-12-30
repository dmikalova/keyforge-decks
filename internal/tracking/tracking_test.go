package tracking_test

import (
	"context"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/query"
	"github.com/google/uuid"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

// stores returns the stores to test: the Memory store, and the Postgres
// store when DECKS_TEST_DATABASE_URL names a database with db/schema.hcl
// applied.
func stores(t *testing.T) map[string]tracking.Store {
	t.Helper()

	out := map[string]tracking.Store{"memory": tracking.NewMemory()}

	if url := os.Getenv("DECKS_TEST_DATABASE_URL"); url != "" {
		pg, err := tracking.Open(context.Background(), url)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}

		t.Cleanup(pg.Close)
		out["postgres"] = pg
	}

	return out
}

// person returns a new person, so the tests on one database do not meet.
// The user name has a random part for the same reason.
func person(name string) tracking.Person {
	id := uuid.NewString()

	return tracking.Person{ID: id, Name: name, Username: name + "-" + id[:8]}
}

var mine = deckindex.UserTerm{Field: query.FlagField, Value: deckindex.FlagMine}

func TestStore(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada, bob := person("Ada"), person("Bob")
			d1, d2 := uuid.NewString(), uuid.NewString()

			must(t, s.SetMine(ctx, ada, d1, true))
			must(t, s.SetMine(ctx, ada, d1, true))
			must(t, s.SetMine(ctx, ada, d2, true))
			must(t, s.SetMine(ctx, ada, d2, false))
			must(t, s.SetNote(ctx, ada, d1, "  Trade at the Store Champs  "))
			must(t, s.AddTag(ctx, ada, d1, "Combo Deck"))
			must(t, s.AddTag(ctx, ada, d1, "combo-deck"))
			must(t, s.AddTag(ctx, ada, d2, "sealed"))
			must(t, s.AddTag(ctx, ada, d1, "sealed"))
			must(t, s.RemoveTag(ctx, ada.ID, d1, "SEALED"))
			must(t, s.RemoveTag(ctx, ada.ID, d1, "not a tag!"))

			d, err := s.Deck(ctx, ada.ID, d1)
			must(t, err)

			if !d.Mine || d.Note != "Trade at the Store Champs" ||
				!slices.Equal(d.Tags, []string{"combo-deck"}) {
				t.Errorf("Deck = %+v", d)
			}

			if d, err := s.Deck(
				ctx,
				bob.ID,
				d1,
			); err != nil || d.Mine || d.Note != "" ||
				d.Tags != nil {
				t.Errorf("another person's Deck = %+v, %v", d, err)
			}

			batch, err := s.Decks(ctx, ada.ID, []string{d1, d2, uuid.NewString()})
			must(t, err)

			if len(batch) != 2 || !batch[d1].Mine || batch[d2].Mine ||
				batch[d1].Note != "Trade at the Store Champs" ||
				!slices.Equal(batch[d1].Tags, []string{"combo-deck"}) ||
				batch[d2].Note != "" ||
				!slices.Equal(batch[d2].Tags, []string{"sealed"}) {
				t.Errorf("Decks = %+v", batch)
			}

			if batch, err := s.Decks(ctx, bob.ID, []string{d1}); err != nil || len(batch) != 0 {
				t.Errorf("another person's Decks = %+v, %v", batch, err)
			}

			tags, err := s.Tags(ctx, ada.ID)
			must(t, err)

			want := []tracking.Tag{{Name: "combo-deck", Decks: 1}, {Name: "sealed", Decks: 1}}
			if !slices.Equal(tags, want) {
				t.Errorf("Tags = %v, want %v", tags, want)
			}

			match := func(term deckindex.UserTerm) []string {
				t.Helper()

				ids, err := s.Match(ctx, ada.ID, term)
				must(t, err)

				return ids
			}

			if got := match(mine); !slices.Equal(got, []string{d1}) {
				t.Errorf("is:mine = %v", got)
			}

			if got := match(
				deckindex.UserTerm{Field: deckindex.FieldTag, Value: "Combo-Deck"},
			); !slices.Equal(
				got,
				[]string{d1},
			) {
				t.Errorf("tag:Combo-Deck = %v", got)
			}

			if got := match(
				deckindex.UserTerm{Field: deckindex.FieldTag, Value: "no tag!"},
			); got != nil {
				t.Errorf("a bad tag = %v", got)
			}

			if got := match(
				deckindex.UserTerm{Field: deckindex.FieldNote, Value: "store CHAMPS"},
			); !slices.Equal(
				got,
				[]string{d1},
			) {
				t.Errorf("note:store CHAMPS = %v", got)
			}

			if got := match(
				deckindex.UserTerm{Field: deckindex.FieldNote, Value: "%"},
			); got != nil {
				t.Errorf("note:%% = %v", got)
			}

			if ids, err := s.Match(ctx, bob.ID, mine); err != nil || ids != nil {
				t.Errorf("another person's is:mine = %v, %v", ids, err)
			}

			must(t, s.SetNote(ctx, ada, d1, " "))

			if got := match(
				deckindex.UserTerm{Field: deckindex.FieldNote, Value: "trade"},
			); got != nil {
				t.Errorf("a removed note matches %v", got)
			}
		})
	}
}

func TestSharing(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada, bob, cy := person("Ada"), person("Bob"), person("Cy")
			d := uuid.NewString()

			if _, ok, err := s.Profile(ctx, ada.ID); ok || err != nil {
				t.Errorf("a new person has a profile: %v, %v", ok, err)
			}

			must(t, s.SetMine(ctx, ada, d, true))
			must(t, s.SetMine(ctx, bob, d, true))
			must(t, s.SetMine(ctx, cy, d, true))

			if o, n, err := s.Owners(ctx, d, 10); err != nil || n != 0 || len(o) != 0 {
				t.Errorf("Owners without sharing = %v, %d, %v", o, n, err)
			}

			noName := bob
			noName.Username = ""

			if err := s.SetShare(ctx, noName, true); !errors.Is(err, tracking.ErrNoUsername) {
				t.Errorf("SetShare without a user name = %v", err)
			}

			must(t, s.SetShare(ctx, ada, true))
			must(t, s.SetShare(ctx, cy, true))

			o, n, err := s.Owners(ctx, d, 1)
			must(t, err)

			if n != 2 || len(o) != 1 ||
				o[0] != (tracking.Owner{ID: ada.ID, Name: "Ada", Username: ada.Username}) {
				t.Errorf("Owners = %v, %d", o, n)
			}

			p, ok, err := s.Profile(ctx, ada.ID)
			if err != nil || !ok ||
				p != (tracking.Profile{Name: "Ada", Username: ada.Username, Share: true, Decks: 1}) {
				t.Errorf("Profile = %+v, %v, %v", p, ok, err)
			}

			id, sp, ok, err := s.Shared(ctx, strings.ToUpper(ada.Username))
			if err != nil || !ok || id != ada.ID || sp != p {
				t.Errorf("Shared = %q, %+v, %v, %v", id, sp, ok, err)
			}

			if _, _, ok, err := s.Shared(ctx, bob.Username); ok || err != nil {
				t.Errorf("Shared finds a person who does not share: %v, %v", ok, err)
			}

			cy.Username = "renamed-" + cy.ID[:8]
			must(t, s.KeepPerson(ctx, cy))

			if _, sp, ok, _ := s.Shared(ctx, cy.Username); !ok || sp.Username != cy.Username {
				t.Errorf("Shared after a rename = %+v, %v", sp, ok)
			}

			nobody := person("Nobody")
			must(t, s.KeepPerson(ctx, nobody))

			if _, ok, _ := s.Profile(ctx, nobody.ID); ok {
				t.Error("KeepPerson adds a person without data")
			}

			ada.Name = "Ada L."
			must(t, s.SetShare(ctx, ada, false))

			if p, _, _ := s.Profile(ctx, ada.ID); p.Share || p.Name != "Ada L." {
				t.Errorf("Profile after the change = %+v", p)
			}

			if _, _, ok, _ := s.Shared(ctx, ada.Username); ok {
				t.Error("Shared finds a person who stopped sharing")
			}

			must(t, s.AddTag(ctx, cy, d, "x"))
			must(t, s.Delete(ctx, cy.ID))

			if _, ok, _ := s.Profile(ctx, cy.ID); ok {
				t.Error("a deleted person has a profile")
			}

			if ids, _ := s.Match(ctx, cy.ID, mine); ids != nil {
				t.Errorf("a deleted person has decks: %v", ids)
			}
		})
	}
}

func TestLimits(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")
			d := uuid.NewString()

			for i := range tracking.MaxDeckTags {
				must(t, s.AddTag(ctx, ada, d, "t"+strconv.Itoa(i)))
			}

			if err := s.AddTag(ctx, ada, d, "one-more"); !errors.Is(err, tracking.ErrDeckTags) {
				t.Errorf("tag 21 = %v", err)
			}

			must(t, s.AddTag(ctx, ada, d, "t0"))

			if err := s.SetNote(
				ctx,
				ada,
				d,
				strings.Repeat("é", tracking.MaxNote+1),
			); !errors.Is(
				err,
				tracking.ErrLongNote,
			) {
				t.Errorf("a long note = %v", err)
			}

			must(t, s.SetNote(ctx, ada, d, strings.Repeat("é", tracking.MaxNote)))

			if err := s.SetMine(
				ctx,
				tracking.Person{ID: "not-a-uuid"},
				d,
				true,
			); !errors.Is(
				err,
				tracking.ErrBadID,
			) {
				t.Errorf("a bad person ID = %v", err)
			}

			if err := s.SetMine(ctx, ada, "not-a-deck", true); !errors.Is(err, tracking.ErrBadID) {
				t.Errorf("a bad deck ID = %v", err)
			}
		})
	}
}

func TestMaxTags(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")

			for i := range tracking.MaxTags {
				must(t, s.AddTag(ctx, ada, uuid.NewString(), "t"+strconv.Itoa(i)))
			}

			if err := s.AddTag(
				ctx,
				ada,
				uuid.NewString(),
				"new",
			); !errors.Is(
				err,
				tracking.ErrTooManyTag,
			) {
				t.Errorf("a new tag over the limit = %v", err)
			}

			must(t, s.AddTag(ctx, ada, uuid.NewString(), "t7"))
		})
	}
}

func TestNormalizeTag(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Combo", "combo"},
		{" two   words ", "two-words"},
		{"tier_1", "tier_1"},
		{"Ællo", "ællo"},
		{"🏠 Box", "🏠-box"},
		{"👍🏽", "👍🏽"},
		{"", ""},
		{"a,b", ""},
		{`quote"`, ""},
		{"tag:x", ""},
		{strings.Repeat("a", 33), ""},
	}
	for _, c := range cases {
		in, want := c.in, c.want
		got, err := tracking.NormalizeTag(in)
		if got != want || (want == "") != (err != nil) {
			t.Errorf("NormalizeTag(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

func must(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func TestExport(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada, bob := person("Ada"), person("Bob")
			d1, d2 := uuid.NewString(), uuid.NewString()

			ex, err := s.Export(ctx, ada.ID)
			must(t, err)

			if ex.Account != nil || ex.Marks == nil || len(ex.Marks) != 0 ||
				ex.Notes == nil || ex.Tags == nil {
				t.Errorf("Export without data = %+v", ex)
			}

			must(t, s.SetMine(ctx, ada, d1, true))
			must(t, s.SetNote(ctx, ada, d2, "sealed pool"))
			must(t, s.AddTag(ctx, ada, d1, "combo"))
			must(t, s.AddTag(ctx, ada, d1, "aember"))
			must(t, s.SetShare(ctx, ada, true))
			must(t, s.SetMine(ctx, bob, d2, true))
			must(t, s.SetNote(ctx, bob, d1, "Bob's note"))

			ex, err = s.Export(ctx, ada.ID)
			must(t, err)

			if ex.Account == nil || ex.Account.Name != "Ada" || !ex.Account.Share {
				t.Errorf("Account = %+v", ex.Account)
			}

			if len(ex.Marks) != 1 || ex.Marks[0].DeckID != d1 ||
				ex.Marks[0].Source != tracking.SourceSite {
				t.Errorf("Marks = %+v", ex.Marks)
			}

			if len(ex.Notes) != 1 || ex.Notes[0].DeckID != d2 || ex.Notes[0].Body != "sealed pool" {
				t.Errorf("Notes = %+v", ex.Notes)
			}

			if len(ex.Tags) != 2 || ex.Tags[0].Tag != "aember" || ex.Tags[1].Tag != "combo" {
				t.Errorf("Tags = %+v", ex.Tags)
			}

			must(t, s.Delete(ctx, ada.ID))

			if ex, err := s.Export(ctx, ada.ID); err != nil || ex.Account != nil ||
				len(ex.Marks)+len(ex.Notes)+len(ex.Tags) != 0 {
				t.Errorf("Export after Delete = %+v, %v", ex, err)
			}

			if ex, err := s.Export(ctx, bob.ID); err != nil || len(ex.Marks) != 1 ||
				len(ex.Notes) != 1 {
				t.Errorf("Bob's Export after Ada's Delete = %+v, %v", ex, err)
			}

			if _, err := s.Export(ctx, "not-an-id"); !errors.Is(err, tracking.ErrBadID) {
				t.Errorf("Export of a bad ID: %v", err)
			}
		})
	}
}

// TestTagCase checks that a tag keeps the case that the person typed, that
// two tags that differ by case are one tag with the label typed last, and that
// the match ignores the case.
func TestTagCase(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada, bob := person("Ada"), person("Bob")
			d1, d2 := uuid.NewString(), uuid.NewString()

			must(t, s.AddTag(ctx, ada, d1, "  Combo Deck "))
			must(t, s.AddTag(ctx, bob, d1, "bobs"))

			got, err := s.Deck(ctx, ada.ID, d1)
			must(t, err)

			if !slices.Equal(got.Tags, []string{"Combo-Deck"}) {
				t.Errorf("tags of the deck = %v, want the typed case", got.Tags)
			}

			// The same tag in another case is one tag, with the new label on
			// all its decks.
			must(t, s.AddTag(ctx, ada, d2, "COMBO-deck"))
			must(t, s.AddTag(ctx, ada, d1, "combo-DECK"))

			tags, err := s.Tags(ctx, ada.ID)
			must(t, err)

			if len(tags) != 1 || tags[0] != (tracking.Tag{Name: "combo-DECK", Decks: 2}) {
				t.Errorf("tags = %v, want one tag, the last typed form, on 2 decks", tags)
			}

			for _, d := range []string{d1, d2} {
				if got, _ := s.Deck(
					ctx,
					ada.ID,
					d,
				); !slices.Equal(
					got.Tags,
					[]string{"combo-DECK"},
				) {
					t.Errorf("deck %s tags = %v", d, got.Tags)
				}
			}

			decks, err := s.Decks(ctx, ada.ID, []string{d1, d2})
			must(t, err)

			if !slices.Equal(decks[d2].Tags, []string{"combo-DECK"}) {
				t.Errorf("Decks tags = %v", decks[d2].Tags)
			}

			// The match ignores the case.
			for _, v := range []string{"combo-deck", "COMBO-DECK", "Combo-Deck"} {
				m, err := s.Match(
					ctx,
					ada.ID,
					deckindex.UserTerm{Field: deckindex.FieldTag, Value: v},
				)
				must(t, err)
				slices.Sort(m)

				want := []string{d1, d2}
				slices.Sort(want)

				if !slices.Equal(m, want) {
					t.Errorf("Match(%s) = %v, want %v", v, m, want)
				}
			}

			// A tag of another person is its own.
			if m, _ := s.Match(
				ctx,
				bob.ID,
				deckindex.UserTerm{Field: deckindex.FieldTag, Value: "combo-deck"},
			); len(
				m,
			) != 0 {
				t.Errorf("bob matches the tags of ada: %v", m)
			}

			// A new case in a rename changes the label only.
			must(t, s.RenameTag(ctx, ada.ID, "COMBO-deck", "Combo-Deck"))

			if tags, _ := s.Tags(ctx, ada.ID); len(tags) != 1 ||
				tags[0] != (tracking.Tag{Name: "Combo-Deck", Decks: 2}) {
				t.Errorf("after a case rename tags = %v", tags)
			}

			// Remove and delete ignore the case.
			must(t, s.RemoveTag(ctx, ada.ID, d2, "COMBO-DECK"))

			if got, _ := s.Deck(ctx, ada.ID, d2); len(got.Tags) != 0 {
				t.Errorf("RemoveTag in another case left %v", got.Tags)
			}

			ex, err := s.Export(ctx, ada.ID)
			must(t, err)

			if len(ex.Tags) != 1 || ex.Tags[0].Tag != "Combo-Deck" {
				t.Errorf("export tags = %+v, want the label", ex.Tags)
			}

			must(t, s.DeleteTag(ctx, ada.ID, "combo-deck"))

			if tags, _ := s.Tags(ctx, ada.ID); len(tags) != 0 {
				t.Errorf("DeleteTag in another case left %v", tags)
			}

			// The sync of the extension keeps the case and one label for a tag.
			must(t, s.SetDecks(ctx, ada, []tracking.Edit{
				{DeckID: d1, Tags: []string{"Fast", "fast", "Slow"}},
				{DeckID: d2, Tags: []string{"FAST"}},
			}))

			tags, err = s.Tags(ctx, ada.ID)
			must(t, err)

			if !slices.Equal(
				tags,
				[]tracking.Tag{{Name: "FAST", Decks: 2}, {Name: "Slow", Decks: 1}},
			) {
				t.Errorf("tags after the sync = %v", tags)
			}
		})
	}
}

// TestTagLabelStays checks that only typing a tag sets its label: a chip
// pick and the sync of the extension keep the label that the store has.
func TestTagLabelStays(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")
			d1, d2, d3 := uuid.NewString(), uuid.NewString(), uuid.NewString()

			labels := func() []string {
				t.Helper()

				var out []string

				for _, d := range []string{d1, d2, d3} {
					got, err := s.Deck(ctx, ada.ID, d)
					must(t, err)

					out = append(out, strings.Join(got.Tags, ","))
				}

				return out
			}

			check := func(what string, want ...string) {
				t.Helper()

				if got := labels(); !slices.Equal(got, want) {
					t.Errorf("%s: labels = %q, want %q", what, got, want)
				}
			}

			// A chip pick of a stale text keeps the renamed label.
			must(t, s.AddTag(ctx, ada, d1, "Combo"))
			must(t, s.RenameTag(ctx, ada.ID, "combo", "COMBO"))
			must(t, s.PickTag(ctx, ada, d2, "Combo"))
			check("pick after the rename", "COMBO", "COMBO", "")

			// A pick of a tag that the store does not have takes the text.
			must(t, s.PickTag(ctx, ada, d3, "New"))
			check("pick of a new tag", "COMBO", "COMBO", "New")

			// Typing the tag again sets the label.
			must(t, s.AddTag(ctx, ada, d3, "combo"))
			check("typed", "combo", "combo", "combo,New")

			// The sync of the extension pushes the lower case key: it does
			// not relabel, also for a tag on another deck.
			must(t, s.AddTag(ctx, ada, d1, "Combo"))
			must(t, s.SetDecks(ctx, ada, []tracking.Edit{
				{DeckID: d1, Tags: []string{"combo"}},
				{DeckID: d2, Tags: []string{"combo", "fresh"}},
				{DeckID: d3, Tags: []string{"NEW"}},
			}))
			check("sync", "Combo", "Combo,fresh", "New")

			// A tag that moves to another deck in a sync keeps its label.
			must(t, s.SetDecks(ctx, ada, []tracking.Edit{
				{DeckID: d1, Tags: nil},
				{DeckID: d2, Tags: nil},
				{DeckID: d3, Tags: []string{"combo"}},
			}))
			check("moved", "", "", "Combo")
		})
	}
}

func TestRenameTag(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")
			d1, d2 := uuid.NewString(), uuid.NewString()

			must(t, s.AddTag(ctx, ada, d1, "combo"))
			must(t, s.AddTag(ctx, ada, d2, "combo"))
			must(t, s.AddTag(ctx, ada, d2, "trade"))

			must(t, s.RenameTag(ctx, ada.ID, "combo", "Trade"))

			tags, err := s.Tags(ctx, ada.ID)
			must(t, err)

			if len(tags) != 1 || tags[0] != (tracking.Tag{Name: "Trade", Decks: 2}) {
				t.Errorf("after the rename, tags %v, want trade on 2 decks", tags)
			}

			if err := s.RenameTag(ctx, ada.ID, "trade", "no way"); err != nil {
				t.Errorf("a name with a space: %v", err)
			}

			if err := s.RenameTag(
				ctx,
				ada.ID,
				"no-way",
				"#bad",
			); !errors.Is(
				err,
				tracking.ErrBadTag,
			) {
				t.Errorf("a bad name: %v, want ErrBadTag", err)
			}

			must(t, s.DeleteTag(ctx, ada.ID, "no-way"))

			tags, err = s.Tags(ctx, ada.ID)
			must(t, err)

			if len(tags) != 0 {
				t.Errorf("after the delete, tags %v", tags)
			}

			d, err := s.Deck(ctx, ada.ID, d2)
			must(t, err)

			if len(d.Tags) != 0 {
				t.Errorf("the deck keeps the tags %v", d.Tags)
			}
		})
	}
}

// TestAliasUses checks that the alias uses of a day add up, also on a
// second write of the same alias.
func TestAliasUses(t *testing.T) {
	day := time.Date(2026, 12, 13, 15, 4, 0, 0, time.UTC)

	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			alias := "test-" + uuid.NewString()[:8]

			must(t, s.AddAliasUses(ctx, day, map[string]int{alias: 2, "has": 1}))
			must(t, s.AddAliasUses(ctx, day, map[string]int{alias: 3}))
			must(t, s.AddAliasUses(ctx, day, nil))

			if m, ok := s.(*tracking.Memory); ok {
				if got := m.AliasUses(day)[alias]; got != 5 {
					t.Errorf("uses = %d, want 5", got)
				}
			}
		})
	}
}
