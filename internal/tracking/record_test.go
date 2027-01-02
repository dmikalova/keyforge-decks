package tracking_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

func recItem(deck string, wins, losses int) tracking.RecordItem {
	return tracking.RecordItem{DeckID: deck, Source: tracking.SourceMV, Wins: wins, Losses: losses}
}

func sync1(
	t *testing.T,
	s tracking.Store,
	p tracking.Person,
	it tracking.RecordItem,
) tracking.RecordOutcome {
	t.Helper()

	res, err := s.SyncRecords(context.Background(), p, []tracking.RecordItem{it}, nil)
	must(t, err)

	return res[0]
}

func setScores(t *testing.T, s tracking.Store, p tracking.Person, mode string) {
	t.Helper()
	must(t, s.SetSyncSettings(context.Background(), p, tracking.SyncPatch{ConflictMode: &mode}))
}

func TestSyncSettings(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")

			got, err := s.SyncSettings(ctx, ada.ID)
			must(t, err)

			if got != tracking.DefaultSync() || got.ConflictMode != "keep" || got.SyncNotes {
				t.Errorf("default = %+v", got)
			}

			mv, yes := "mv", true

			must(t, s.SetSyncSettings(ctx, ada, tracking.SyncPatch{ConflictMode: &mv}))

			got, _ = s.SyncSettings(ctx, ada.ID)
			if got.ConflictMode != "mv" || got.SyncNotes {
				t.Errorf("mode only = %+v", got)
			}

			// A patch that names the notes switch leaves the mode alone.
			must(t, s.SetSyncSettings(ctx, ada, tracking.SyncPatch{SyncNotes: &yes}))

			got, _ = s.SyncSettings(ctx, ada.ID)
			if got.ConflictMode != "mv" || !got.SyncNotes {
				t.Errorf("notes switch only = %+v", got)
			}

			bad := "newest"
			if err := s.SetSyncSettings(
				ctx,
				ada,
				tracking.SyncPatch{ConflictMode: &bad},
			); !errors.Is(
				err,
				tracking.ErrSyncMode,
			) {
				t.Errorf("a bad mode = %v", err)
			}

			if got, _ = s.SyncSettings(ctx, ada.ID); got.ConflictMode != "mv" {
				t.Errorf("a bad mode changed the setting: %+v", got)
			}

			// Another person has their own.
			if got, _ = s.SyncSettings(ctx, person("Bob").ID); got != tracking.DefaultSync() {
				t.Errorf("bob = %+v", got)
			}
		})
	}
}

// One item, each mode: the rule of the design note.
func TestSyncRecordsRule(t *testing.T) {
	type step struct {
		mv     [2]int
		result tracking.RecordResult
		wins   int // the numbers of kf.c after, or -1 when not in the answer
		losses int
		kf     [2]int // the record of kf.c after
	}

	none := [2]int{0, 0}

	cases := []struct {
		mode  string
		start [2]int // kf.c has it before (0/0: no record)
		step  step
	}{
		// kf.c has nothing: each mode takes MV.
		{"keep", none, step{[2]int{5, 3}, "ok", -1, 0, [2]int{5, 3}}},
		{"mv", none, step{[2]int{5, 3}, "ok", -1, 0, [2]int{5, 3}}},
		{"kfc", none, step{[2]int{5, 3}, "ok", -1, 0, [2]int{5, 3}}},
		// Nothing anywhere: no record.
		{"keep", none, step{[2]int{0, 0}, "same", -1, 0, none}},
		// The same numbers.
		{"keep", [2]int{5, 3}, step{[2]int{5, 3}, "same", -1, 0, [2]int{5, 3}}},
		// Different numbers.
		{"mv", [2]int{5, 3}, step{[2]int{6, 3}, "ok", -1, 0, [2]int{6, 3}}},
		{"kfc", [2]int{5, 3}, step{[2]int{6, 3}, "push", 5, 3, [2]int{5, 3}}},
		{"keep", [2]int{5, 3}, step{[2]int{6, 3}, "kept", 5, 3, [2]int{5, 3}}},
		// MV has nothing, kf.c has a record.
		{"mv", [2]int{5, 3}, step{[2]int{0, 0}, "ok", -1, 0, none}},
		{"kfc", [2]int{5, 3}, step{[2]int{0, 0}, "push", 5, 3, [2]int{5, 3}}},
		{"keep", [2]int{5, 3}, step{[2]int{0, 0}, "push", 5, 3, [2]int{5, 3}}},
		// A loss only is a record.
		{"keep", none, step{[2]int{0, 2}, "ok", -1, 0, [2]int{0, 2}}},
	}

	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()

			for _, c := range cases {
				ada, deck := person("Ada"), uuid.NewString()
				must(t, s.AddMarks(ctx, ada, []string{deck}, tracking.SourceAmasser))

				if c.start != none {
					setScores(t, s, ada, "mv")
					sync1(t, s, ada, recItem(deck, c.start[0], c.start[1]))
				}

				setScores(t, s, ada, c.mode)

				got := sync1(t, s, ada, recItem(deck, c.step.mv[0], c.step.mv[1]))

				wantW, wantL := c.step.wins, c.step.losses
				if c.step.wins < 0 {
					wantW, wantL = 0, 0
				}

				if got.Result != c.step.result || got.Wins != wantW || got.Losses != wantL {
					t.Errorf("%s kf %v mv %v = %+v, want %s %d/%d", c.mode, c.start, c.step.mv,
						got, c.step.result, wantW, wantL)
				}

				recs, err := s.Records(ctx, ada.ID, "", 10)
				must(t, err)

				var have [2]int
				if len(recs) == 1 {
					have = [2]int{recs[0].Wins, recs[0].Losses}
				}

				if have != c.step.kf || (c.step.kf == none) != (len(recs) == 0) {
					t.Errorf("%s kf %v mv %v: record %v, want %v", c.mode, c.start, c.step.mv,
						recs, c.step.kf)
				}
			}
		})
	}
}

func TestSyncRecordsRequest(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada, bob := person("Ada"), person("Bob")
			d1, d2, d3 := uuid.NewString(), uuid.NewString(), uuid.NewString()

			// Both people claim d1; only ada claims d2.
			must(t, s.AddMarks(ctx, ada, []string{d1, d2}, tracking.SourceAmasser))
			must(t, s.AddMarks(ctx, bob, []string{d1}, tracking.SourceAmasser))

			asked := 0
			gate := func() bool { asked++; return true }

			items := []tracking.RecordItem{
				recItem(d1, 4, 1),
				recItem(d3, 1, 1), // not claimed
				{DeckID: d2, Source: "kfo", Wins: 1},
				{DeckID: "nope", Source: tracking.SourceMV},
				recItem(d2, -1, 0),
				recItem(d2, tracking.MaxRecordCount+1, 0),
				recItem(d2, 7, 2),
				recItem(d2, 7, 2), // twice: the second is the same
			}

			res, err := s.SyncRecords(ctx, ada, items, gate)
			must(t, err)

			want := []tracking.RecordResult{
				"ok", "unknown", "invalid", "invalid", "invalid", "invalid", "ok", "same",
			}

			got := make([]tracking.RecordResult, len(res))
			for i, r := range res {
				got[i] = r.Result
			}

			if !slices.Equal(got, want) || asked != 1 {
				t.Errorf("results = %v (gate %d), want %v", got, asked, want)
			}

			// A request that writes nothing never asks the gate, and a closed
			// gate stops a write.
			asked = 0

			_, err = s.SyncRecords(
				ctx,
				ada,
				[]tracking.RecordItem{recItem(d1, 4, 1), recItem(d3, 1, 1)},
				gate,
			)
			must(t, err)

			if asked != 0 {
				t.Errorf("a request with no write asked the gate %d times", asked)
			}

			setScores(t, s, ada, "mv")

			_, err = s.SyncRecords(
				ctx,
				ada,
				[]tracking.RecordItem{recItem(d1, 9, 9)},
				func() bool { return false },
			)
			if !errors.Is(err, tracking.ErrWriteLimit) {
				t.Errorf("a closed gate = %v", err)
			}

			recs, err := s.Records(ctx, ada.ID, "", 10)
			must(t, err)

			if len(recs) != 2 {
				t.Fatalf("records = %+v", recs)
			}

			for _, r := range recs {
				if r.Source != "mv" || r.Total() != r.Wins+r.Losses || r.Updated.IsZero() {
					t.Errorf("record = %+v", r)
				}
			}

			// Bob has no record of d1, and a record of ada is not his.
			if r, _ := s.Records(ctx, bob.ID, "", 10); len(r) != 0 {
				t.Errorf("bob = %+v", r)
			}

			// The same deck for bob: a record of his own.
			must(t, s.SetSyncSettings(ctx, bob, tracking.SyncPatch{}))

			if r := sync1(t, s, bob, recItem(d1, 1, 0)); r.Result != "ok" {
				t.Errorf("bob = %+v", r)
			}

			// The export has the records and the settings.
			ex, err := s.Export(ctx, ada.ID)
			must(t, err)

			if len(ex.Records) != 2 || ex.Sync == nil || ex.Sync.ConflictMode != "mv" {
				t.Errorf("export = %+v %+v", ex.Records, ex.Sync)
			}

			// A page.
			first, err := s.Records(ctx, ada.ID, "", 1)
			must(t, err)

			second, err := s.Records(ctx, ada.ID, first[0].DeckID, 5)
			must(t, err)

			if len(first) != 1 || len(second) != 1 || first[0].DeckID >= second[0].DeckID {
				t.Errorf("pages %+v %+v", first, second)
			}

			// A deleted person has no record and comes back without one.
			must(t, s.Delete(ctx, ada.ID))

			if r, _ := s.Records(ctx, ada.ID, "", 10); len(r) != 0 {
				t.Errorf("after the delete: %+v", r)
			}
		})
	}
}

// A person has at most MaxRecords records: the request answers invalid for the
// new ones that do not fit, the other items still write.
func TestSyncRecordsAtTheLimit(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")

			decks := make([]string, tracking.MaxRecords+2)
			for i := range decks {
				decks[i] = uuid.NewString()
			}

			// The most marks is MaxMine: the last two decks are claimed after two
			// marks go (their records stay).
			for i := 0; i < tracking.MaxRecords; i += 1000 {
				must(
					t,
					s.AddMarks(
						ctx,
						ada,
						decks[i:min(i+1000, tracking.MaxRecords)],
						tracking.SourceAmasser,
					),
				)
			}

			for i := 0; i < tracking.MaxRecords; i += 200 {
				var batch []tracking.RecordItem
				for _, d := range decks[i:min(i+200, tracking.MaxRecords)] {
					batch = append(batch, recItem(d, 1, 0))
				}

				_, err := s.SyncRecords(ctx, ada, batch, nil)
				must(t, err)
			}

			must(t, s.RemoveMarks(ctx, ada.ID, []string{decks[2], decks[3]}))
			must(t, s.AddMarks(ctx, ada, decks[tracking.MaxRecords:], tracking.SourceAmasser))
			setScores(t, s, ada, "mv")

			res, err := s.SyncRecords(ctx, ada, []tracking.RecordItem{
				recItem(decks[tracking.MaxRecords], 1, 0),   // new: no room
				recItem(decks[0], 2, 0),                     // a change: fits
				recItem(decks[1], 0, 0),                     // MV has nothing: the record goes
				recItem(decks[tracking.MaxRecords+1], 3, 0), // new: the room of the one above
			}, nil)
			must(t, err)

			got := []tracking.RecordResult{
				res[0].Result,
				res[1].Result,
				res[2].Result,
				res[3].Result,
			}
			if !slices.Equal(got, []tracking.RecordResult{"invalid", "ok", "ok", "ok"}) {
				t.Errorf("results = %v", got)
			}
		})
	}
}
