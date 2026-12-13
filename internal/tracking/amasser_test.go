package tracking_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

func TestAmasserMarks(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")
			site, synced, both := uuid.NewString(), uuid.NewString(), uuid.NewString()

			must(t, s.SetMine(ctx, ada, site, true))
			must(t, s.SetMine(ctx, ada, both, true))
			must(t, s.AddMarks(ctx, ada, []string{synced, both, synced}, tracking.SourceAmasser))

			ids, err := s.Match(ctx, ada.ID, mine)
			must(t, err)

			if slices.Sort(ids); len(ids) != 3 {
				t.Fatalf("mine = %v", ids)
			}

			ex, err := s.Export(ctx, ada.ID)
			must(t, err)

			sources := map[string]string{}
			for _, m := range ex.Marks {
				sources[m.DeckID] = m.Source
			}

			// A mark of the site keeps its source.
			if sources[site] != tracking.SourceSite || sources[both] != tracking.SourceSite ||
				sources[synced] != tracking.SourceAmasser {
				t.Errorf("sources = %v", sources)
			}

			// A sync removes the marks it names, whatever their source.
			must(t, s.RemoveMarks(ctx, ada.ID, []string{synced, both}))

			for id, want := range map[string]bool{site: true, both: false, synced: false} {
				d, err := s.Deck(ctx, ada.ID, id)
				must(t, err)

				if d.Mine != want {
					t.Errorf("mine of %s = %v, want %v", sources[id], d.Mine, want)
				}
			}

			if err := s.AddMarks(
				ctx,
				ada,
				[]string{synced},
				tracking.SourceSite,
			); !errors.Is(
				err,
				tracking.ErrBadSource,
			) {
				t.Errorf("site source = %v", err)
			}

			if err := s.AddMarks(
				ctx,
				ada,
				[]string{"x"},
				tracking.SourceAmasser,
			); !errors.Is(
				err,
				tracking.ErrBadID,
			) {
				t.Errorf("bad ID = %v", err)
			}

			must(t, s.RemoveMarks(ctx, person("Nobody").ID, []string{site}))

			if err := s.RemoveMarks(
				ctx,
				ada.ID,
				[]string{"x"},
			); !errors.Is(
				err,
				tracking.ErrBadID,
			) {
				t.Errorf("bad ID = %v", err)
			}
		})
	}
}

func TestAmasserMarksLimit(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")

			ids := make([]string, tracking.MaxMine)
			for i := range ids {
				ids[i] = uuid.NewString()
			}

			must(t, s.AddMarks(ctx, ada, ids[:tracking.MaxMine-1], tracking.SourceAmasser))

			// The marks that the person has do not count twice.
			if err := s.AddMarks(
				ctx,
				ada,
				append(ids[:10:10], uuid.NewString(), uuid.NewString()),
				tracking.SourceAmasser,
			); !errors.Is(
				err,
				tracking.ErrTooMany,
			) {
				t.Errorf("over the limit = %v", err)
			}

			must(t, s.AddMarks(ctx, ada, ids[tracking.MaxMine-11:], tracking.SourceAmasser))

			ex, err := s.Export(ctx, ada.ID)
			must(t, err)

			if len(ex.Marks) != tracking.MaxMine {
				t.Errorf("marks = %d", len(ex.Marks))
			}
		})
	}
}

func TestSetDecks(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")
			d1, d2, d3 := uuid.NewString(), uuid.NewString(), uuid.NewString()

			must(t, s.SetNote(ctx, ada, d1, "old"))
			must(t, s.AddTag(ctx, ada, d1, "keep"))
			must(t, s.AddTag(ctx, ada, d1, "drop"))
			must(t, s.SetNote(ctx, ada, d3, "untouched"))

			must(t, s.SetDecks(ctx, ada, []tracking.Edit{
				{DeckID: d1, Note: " new ", Tags: []string{"Keep", "added one", "keep"}},
				{DeckID: d2, Note: "first", Tags: []string{"x"}},
				{DeckID: d2, Note: "second"},
			}))

			got, err := s.Decks(ctx, ada.ID, []string{d1, d2, d3})
			must(t, err)

			if d := got[d1]; d.Note != "new" ||
				!slices.Equal(d.Tags, []string{"added-one", "keep"}) {
				t.Errorf("d1 = %+v", d)
			}

			if d := got[d2]; d.Note != "second" || len(d.Tags) != 0 {
				t.Errorf("d2: the last edit wins: %+v", d)
			}

			if d := got[d3]; d.Note != "untouched" {
				t.Errorf("d3 = %+v", d)
			}

			must(t, s.SetDecks(ctx, ada, []tracking.Edit{{DeckID: d1}}))

			if got, err := s.Decks(ctx, ada.ID, []string{d1}); err != nil || len(got) != 0 {
				t.Errorf("an empty edit removes all: %+v %v", got, err)
			}

			bad := []struct {
				name string
				e    tracking.Edit
				want error
			}{
				{"bad ID", tracking.Edit{DeckID: "x"}, tracking.ErrBadID},
				{
					"long note",
					tracking.Edit{DeckID: d1, Note: strings.Repeat("a", tracking.MaxNote+1)},
					tracking.ErrLongNote,
				},
				{"bad tag", tracking.Edit{DeckID: d1, Tags: []string{"a/b"}}, tracking.ErrBadTag},
				{
					"many tags",
					tracking.Edit{DeckID: d1, Tags: tagNames(tracking.MaxDeckTags + 1)},
					tracking.ErrDeckTags,
				},
			}
			for _, b := range bad {
				if err := s.SetDecks(ctx, ada, []tracking.Edit{b.e}); !errors.Is(err, b.want) {
					t.Errorf("%s = %v", b.name, err)
				}
			}
		})
	}
}

func TestSetDecksMaxTags(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")
			keep := uuid.NewString()

			must(t, s.AddTag(ctx, ada, keep, "kept"))

			edits := make([]tracking.Edit, 0, tracking.MaxTags/10)
			for i := range tracking.MaxTags / 10 {
				tags := make([]string, 10)
				for j := range tags {
					tags[j] = "t" + strconv.Itoa(i*10+j)
				}

				edits = append(edits, tracking.Edit{DeckID: uuid.NewString(), Tags: tags})
			}

			// "kept" and MaxTags new names pass the limit: nothing changes.
			if err := s.SetDecks(ctx, ada, edits); !errors.Is(err, tracking.ErrTooManyTag) {
				t.Fatalf("over the limit = %v", err)
			}

			tags, err := s.Tags(ctx, ada.ID)
			must(t, err)

			if len(tags) != 1 {
				t.Errorf("a refused write changed the tags: %v", tags)
			}

			// An edit that drops "kept" makes room.
			must(t, s.SetDecks(ctx, ada, append(edits, tracking.Edit{DeckID: keep})))
		})
	}
}

func TestAmasserSettings(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")

			got, err := s.AmasserSettings(ctx, ada.ID)
			if err != nil || got != nil {
				t.Fatalf("no settings = %s %v", got, err)
			}

			must(t, s.SetAmasserSettings(ctx, ada, []byte(`{"auto":true,"updatedAt":5}`)))
			must(t, s.SetAmasserSettings(ctx, ada, []byte(`{"auto":false,"updatedAt":6}`)))

			got, err = s.AmasserSettings(ctx, ada.ID)
			must(t, err)

			var v struct {
				Auto      bool `json:"auto"`
				UpdatedAt int  `json:"updatedAt"`
			}
			if err := json.Unmarshal(got, &v); err != nil || v.Auto || v.UpdatedAt != 6 {
				t.Errorf("settings = %s %v", got, err)
			}

			for _, bad := range []string{`[]`, `null`, `"x"`, `{`, `{"a":"` + strings.Repeat("x", tracking.MaxSettings) + `"}`} {
				if err := s.SetAmasserSettings(
					ctx,
					ada,
					[]byte(bad),
				); !errors.Is(
					err,
					tracking.ErrBadSettings,
				) {
					t.Errorf("%.20s = %v", bad, err)
				}
			}

			ex, err := s.Export(ctx, ada.ID)
			must(t, err)

			if !json.Valid(ex.AmasserSettings) ||
				!strings.Contains(string(ex.AmasserSettings), "updatedAt") {
				t.Errorf("export = %s", ex.AmasserSettings)
			}

			must(t, s.Delete(ctx, ada.ID))

			if got, err := s.AmasserSettings(ctx, ada.ID); err != nil || got != nil {
				t.Errorf("after Delete = %s %v", got, err)
			}
		})
	}
}

func tagNames(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "t" + strconv.Itoa(i)
	}

	return out
}
