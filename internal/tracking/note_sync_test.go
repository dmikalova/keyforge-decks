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

func notesOn(t *testing.T, s tracking.Store, p tracking.Person, mode string) {
	t.Helper()

	on := true
	must(t, s.SetSyncSettings(context.Background(), p,
		tracking.SyncPatch{ConflictMode: &mode, SyncNotes: &on}))
}

func noteOf(t *testing.T, s tracking.Store, p tracking.Person, deck string) string {
	t.Helper()

	ex, err := s.Export(context.Background(), p.ID)
	must(t, err)

	for _, n := range ex.Notes {
		if n.DeckID == deck {
			return n.Body
		}
	}

	return ""
}

func syncNote(
	t *testing.T,
	s tracking.Store,
	p tracking.Person,
	deck, note string,
) tracking.NoteOutcome {
	t.Helper()

	res, err := s.SyncNotes(
		context.Background(),
		p,
		[]tracking.NoteItem{{DeckID: deck, Note: note}},
		nil,
	)
	must(t, err)

	return res[0]
}

// The switch is off until the person turns it on: nothing is read or written.
func TestSyncNotesOff(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada, deck := person("Ada"), uuid.NewString()

			must(t, s.AddMarks(ctx, ada, []string{deck}, tracking.SourceAmasser))

			_, err := s.SyncNotes(ctx, ada, []tracking.NoteItem{{DeckID: deck, Note: "x"}}, nil)
			if !errors.Is(err, tracking.ErrNotesOff) {
				t.Fatalf("off = %v", err)
			}

			// The mode alone does not turn it on.
			mode := "mv"
			must(t, s.SetSyncSettings(ctx, ada, tracking.SyncPatch{ConflictMode: &mode}))

			_, err = s.SyncNotes(ctx, ada, []tracking.NoteItem{{DeckID: deck, Note: "x"}}, nil)
			if !errors.Is(err, tracking.ErrNotesOff) || noteOf(t, s, ada, deck) != "" {
				t.Errorf("mode only = %v", err)
			}

			// A person who never wrote anything is off too.
			_, err = s.SyncNotes(
				ctx,
				person("Bob"),
				[]tracking.NoteItem{{DeckID: deck, Note: "x"}},
				nil,
			)
			if !errors.Is(err, tracking.ErrNotesOff) {
				t.Errorf("new person = %v", err)
			}
		})
	}
}

func TestSyncNotesRule(t *testing.T) {
	cases := []struct {
		mode, kf, mv string
		result       tracking.RecordResult
		note         string // the note of kf.c in the answer ("" when not there)
		after        string // the note of kf.c after
	}{
		{"keep", "", "from mv", "ok", "", "from mv"},
		{"mv", "", "from mv", "ok", "", "from mv"},
		{"kfc", "", "from mv", "ok", "", "from mv"},
		{"keep", "", "", "same", "", ""},
		{"keep", "mine", "mine", "same", "", "mine"},
		{"keep", "mine", "  mine \n", "same", "", "mine"},
		{"mv", "mine", "theirs", "ok", "", "theirs"},
		{"kfc", "mine", "theirs", "push", "mine", "mine"},
		{"keep", "mine", "theirs", "kept", "mine", "mine"},
		{"mv", "mine", "", "ok", "", ""},
		{"kfc", "mine", "", "push", "mine", "mine"},
		{"keep", "mine", "", "push", "mine", "mine"},
	}

	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()

			for _, c := range cases {
				ada, deck := person("Ada"), uuid.NewString()
				must(t, s.AddMarks(ctx, ada, []string{deck}, tracking.SourceAmasser))

				if c.kf != "" {
					must(t, s.SetNote(ctx, ada, deck, c.kf))
				}

				notesOn(t, s, ada, c.mode)

				got := syncNote(t, s, ada, deck, c.mv)
				if got.Result != c.result || got.Note != c.note ||
					noteOf(t, s, ada, deck) != c.after {
					t.Errorf("%s kf %q mv %q = %+v, after %q; want %s %q %q", c.mode, c.kf, c.mv,
						got, noteOf(t, s, ada, deck), c.result, c.note, c.after)
				}
			}
		})
	}
}

func TestSyncNotesRequest(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada, bob := person("Ada"), person("Bob")
			d1, d2, d3 := uuid.NewString(), uuid.NewString(), uuid.NewString()

			must(t, s.AddMarks(ctx, ada, []string{d1, d2}, tracking.SourceAmasser))
			must(t, s.AddMarks(ctx, bob, []string{d1}, tracking.SourceAmasser))
			must(t, s.AddTag(ctx, ada, d1, "keeper"))
			notesOn(t, s, ada, "mv")

			asked := 0
			gate := func() bool { asked++; return true }

			res, err := s.SyncNotes(ctx, ada, []tracking.NoteItem{
				{DeckID: d1, Note: "one"},
				{DeckID: d3, Note: "not claimed"},
				{DeckID: "nope", Note: "x"},
				{DeckID: d2, Note: strings.Repeat("x", tracking.MaxNote+1)},
				{DeckID: d2, Note: "two"},
				{DeckID: d2, Note: "two"}, // twice: the second is the same
			}, gate)
			must(t, err)

			got := make([]tracking.RecordResult, len(res))
			for i, r := range res {
				got[i] = r.Result
			}

			want := []tracking.RecordResult{"ok", "unknown", "invalid", "invalid", "ok", "same"}
			if !slices.Equal(got, want) || asked != 1 {
				t.Errorf("results = %v (gate %d), want %v", got, asked, want)
			}

			// Nothing to write: the gate is not asked. A closed gate stops a write.
			asked = 0

			_, err = s.SyncNotes(ctx, ada, []tracking.NoteItem{{DeckID: d1, Note: "one"}}, gate)
			must(t, err)

			if asked != 0 {
				t.Errorf("a request with no write asked the gate %d times", asked)
			}

			_, err = s.SyncNotes(ctx, ada, []tracking.NoteItem{{DeckID: d1, Note: "other"}},
				func() bool { return false })
			if !errors.Is(err, tracking.ErrWriteLimit) || noteOf(t, s, ada, d1) != "one" {
				t.Errorf("a closed gate = %v", err)
			}

			// The tags are not touched, and bob has his own note.
			ex, err := s.Export(ctx, ada.ID)
			must(t, err)

			if len(ex.Tags) != 1 {
				t.Errorf("tags = %+v", ex.Tags)
			}

			if noteOf(t, s, bob, d1) != "" {
				t.Error("bob has the note of ada")
			}
		})
	}
}

// A NUL makes Postgres refuse the whole transaction, so a note with a control
// A NUL makes Postgres refuse the whole transaction, and a pasted note can have
// a form feed or an escape. CheckNote strips them on every write path, so no
// note fails a batch, and the stored note has none.
func TestNoteControlCharacters(t *testing.T) {
	for in, want := range map[string]string{
		"a\x00b":            "ab",
		"\x00":              "",
		"a\x01b\x7f":        "ab",
		"a\fb\vc\x1bd":      "abcd",
		"  a\tb\r\nc é \n":  "a\tb\r\nc é",
		" \x00 kept \x0c  ": "kept",
	} {
		if n, err := tracking.CheckNote(in); err != nil || n != want {
			t.Errorf("CheckNote(%q) = %q, %v; want %q", in, n, err, want)
		}
	}

	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")
			d1, d2, d3, d4 := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()

			must(t, s.AddMarks(ctx, ada, []string{d1, d2, d3, d4}, tracking.SourceAmasser))
			notesOn(t, s, ada, "keep")

			// The MV sync: the stripped note is stored, the rest of the request writes.
			res, err := s.SyncNotes(ctx, ada, []tracking.NoteItem{
				{DeckID: d1, Note: "bad\x00note"},
				{DeckID: d2, Note: "good"},
			}, nil)
			must(t, err)

			if res[0].Result != "ok" || res[1].Result != "ok" {
				t.Errorf("results = %+v", res)
			}

			if noteOf(t, s, ada, d1) != "badnote" || noteOf(t, s, ada, d2) != "good" {
				t.Errorf("notes = %q, %q", noteOf(t, s, ada, d1), noteOf(t, s, ada, d2))
			}

			// The DoK sync: a batch with a form feed, a NUL and a good note stores all.
			must(t, s.SetDecks(ctx, ada, []tracking.Edit{
				{DeckID: d1, Note: "a\fb"},
				{DeckID: d3, Note: "x\x00y"},
				{DeckID: d4, Note: "good"},
			}))

			for d, want := range map[string]string{d1: "ab", d3: "xy", d4: "good"} {
				if got := noteOf(t, s, ada, d); got != want {
					t.Errorf("note of %s = %q, want %q", d, got, want)
				}
			}

			must(t, s.SetNote(ctx, ada, d2, "a\x00b\x1b"))

			if got := noteOf(t, s, ada, d2); got != "ab" {
				t.Errorf("SetNote = %q", got)
			}
		})
	}
}
