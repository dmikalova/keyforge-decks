package tracking_test

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

// tracked is a copy on a position of a box, with the slot that the layout
// of the extension would make.
func tracked(deck, box string, pos int) tracking.Copy {
	return tracking.Copy{
		ID: newHash(), DeckID: deck, Slot: fmt.Sprintf("%s-%03d", box, pos), Status: "owned",
		Box: box, Pos: pos,
	}
}

func takenOf(t *testing.T, s tracking.Store, p tracking.Person) tracking.Taken {
	t.Helper()

	got, err := s.Taken(context.Background(), p.ID)
	must(t, err)

	return got
}

func TestTaken(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada, bob := person("Ada"), person("Bob")

			if got := takenOf(t, s, ada); len(got) != 0 {
				t.Fatalf("a new person has %v", got)
			}

			// Add: positions 0-14 and 16-59 of A1, with a gap at 15.
			var cs []tracking.Copy

			for pos := range 60 {
				if pos == 15 {
					continue
				}

				c := tracked(uuid.NewString(), "A1", pos)
				cs = append(cs, c)

				must(t, s.SetCopy(ctx, ada, c))
			}

			want := tracking.Taken{"A1": {{0, 14}, {16, 59}}}
			if got := takenOf(t, s, ada); !equalTaken(got, want) {
				t.Fatalf("after the adds = %v, want %v", got, want)
			}

			// The same write again changes nothing.
			must(t, s.SetCopy(ctx, ada, cs[3]))

			if got := takenOf(t, s, ada); !equalTaken(got, want) {
				t.Errorf("a repeated write = %v", got)
			}

			// Isolation: another person has their own boxes.
			must(t, s.SetCopy(ctx, bob, tracked(uuid.NewString(), "A1", 15)))

			if got := takenOf(t, s, bob); !equalTaken(got, tracking.Taken{"A1": {{15, 15}}}) {
				t.Errorf("bob = %v", got)
			}

			if got := takenOf(t, s, ada); !equalTaken(got, want) {
				t.Errorf("a copy of bob changed ada: %v", got)
			}

			// Gap reopens: a copy that is deleted frees its position.
			must(t, s.DeleteCopy(ctx, ada.ID, cs[20].ID)) // position 21

			want = tracking.Taken{"A1": {{0, 14}, {16, 20}, {22, 59}}}
			if got := takenOf(t, s, ada); !equalTaken(got, want) {
				t.Errorf("after a delete = %v, want %v", got, want)
			}

			// Move (a trade): the copy goes to another box and position.
			moved := cs[0] // position 0 of A1
			moved.Box, moved.Pos, moved.Slot = "B2", 7, "B2-007"
			must(t, s.SetCopy(ctx, ada, moved))

			want = tracking.Taken{"A1": {{1, 14}, {16, 20}, {22, 59}}, "B2": {{7, 7}}}
			if got := takenOf(t, s, ada); !equalTaken(got, want) {
				t.Errorf("after a move = %v, want %v", got, want)
			}

			// Moving within the box, onto a free position, takes it and frees
			// the old one.
			within := cs[1] // position 1
			within.Pos, within.Slot = 15, "A1-015"
			must(t, s.SetCopy(ctx, ada, within))

			want = tracking.Taken{"A1": {{2, 20}, {22, 59}}, "B2": {{7, 7}}}
			if got := takenOf(t, s, ada); !equalTaken(got, want) {
				t.Errorf("after a move in the box = %v, want %v", got, want)
			}

			// A cleared slot is not tracked any more.
			cleared := cs[2] // position 2
			cleared.Slot, cleared.Box, cleared.Pos = "", "", 0
			must(t, s.SetCopy(ctx, ada, cleared))

			want = tracking.Taken{"A1": {{3, 20}, {22, 59}}, "B2": {{7, 7}}}
			if got := takenOf(t, s, ada); !equalTaken(got, want) {
				t.Errorf("after a cleared slot = %v, want %v", got, want)
			}

			// The last copy of a box leaves no box.
			must(t, s.DeleteCopy(ctx, ada.ID, moved.ID))

			if got := takenOf(t, s, ada); len(got["B2"]) != 0 {
				t.Errorf("an empty box stays: %v", got)
			}

			// Two copies on one position: the position stays until both go.
			a, b := tracked(uuid.NewString(), "C3", 4), tracked(uuid.NewString(), "C3", 4)
			must(t, s.SetCopy(ctx, ada, a))
			must(t, s.SetCopy(ctx, ada, b))
			must(t, s.DeleteCopy(ctx, ada.ID, a.ID))

			if got := takenOf(
				t,
				s,
				ada,
			); !equalTaken(
				tracking.Taken{"C3": got["C3"]},
				tracking.Taken{"C3": {{4, 4}}},
			) {
				t.Errorf("a shared position went with one copy: %v", got)
			}

			must(t, s.DeleteCopy(ctx, ada.ID, b.ID))

			if got := takenOf(t, s, ada); len(got["C3"]) != 0 {
				t.Errorf("the shared position stays: %v", got)
			}

			// A copy without a box is saved and not tracked, a delete of a
			// copy that is not there is no error.
			plain := tracking.Copy{
				ID:     newHash(),
				DeckID: uuid.NewString(),
				Slot:   "Z9",
				Status: "owned",
			}
			must(t, s.SetCopy(ctx, ada, plain))
			must(t, s.DeleteCopy(ctx, ada.ID, plain.ID))
			must(t, s.DeleteCopy(ctx, ada.ID, newHash()))

			// A bad box or position is refused.
			for _, bad := range []tracking.Copy{
				{ID: newHash(), Slot: "X", Status: "owned", Box: "A1", Pos: -1},
				{ID: newHash(), Slot: "X", Status: "owned", Box: "A1", Pos: tracking.MaxPos + 1},
				{ID: newHash(), Slot: "X", Status: "owned", Box: "this box name is too long"},
			} {
				if err := s.SetCopy(ctx, ada, bad); err == nil {
					t.Errorf("%+v was saved", bad)
				}
			}

			// The copies keep their box and position, in the export too.
			got, err := s.Copies(ctx, ada.ID, "", 500)
			must(t, err)

			found := false

			for _, c := range got {
				if c.ID == cs[5].ID {
					found = c.Box == "A1" && c.Pos == 5
				}
			}

			if !found {
				t.Error("Copies has no box and position")
			}

			// Delete removes the person's ranges with the account.
			must(t, s.Delete(ctx, bob.ID))

			if got := takenOf(t, s, bob); len(got) != 0 {
				t.Errorf("bob after the delete = %v", got)
			}
		})
	}
}

func equalTaken(a, b tracking.Taken) bool {
	if len(a) != len(b) {
		return false
	}

	for box, rs := range a {
		if !slices.Equal(rs, b[box]) {
			return false
		}
	}

	return true
}

func TestRebuildTaken(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada, bob := person("Ada"), person("Bob")

			for _, pos := range []int{0, 1, 2, 5, 6} {
				must(t, s.SetCopy(ctx, ada, tracked(uuid.NewString(), "A1", pos)))
			}

			must(t, s.SetCopy(ctx, bob, tracked(uuid.NewString(), "A1", 40)))

			// A person without copies rebuilds to nothing.
			if got, err := s.RebuildTaken(ctx, person("Cy").ID); err != nil || len(got) != 0 {
				t.Errorf("a person without copies: %v %v", got, err)
			}

			want := tracking.Taken{"A1": {{0, 2}, {5, 6}}}

			got, err := s.RebuildTaken(ctx, ada.ID)
			must(t, err)

			if !equalTaken(got, want) || !equalTaken(takenOf(t, s, ada), want) {
				t.Errorf("rebuilt = %v, stored %v, want %v", got, takenOf(t, s, ada), want)
			}

			if b := takenOf(t, s, bob); !equalTaken(b, tracking.Taken{"A1": {{40, 40}}}) {
				t.Errorf("the rebuild of ada changed bob: %v", b)
			}
		})
	}
}

func TestTakenLimits(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")

			// MaxTakenRanges ranges in a box: every second position.
			for i := range tracking.MaxTakenRanges {
				must(t, s.SetCopy(ctx, ada, tracked(uuid.NewString(), "A1", i*2)))
			}

			if got := takenOf(t, s, ada); len(got["A1"]) != tracking.MaxTakenRanges {
				t.Fatalf("ranges = %d", len(got["A1"]))
			}

			// One more range is not tracked, and the copy is saved.
			over := tracked(uuid.NewString(), "A1", 5001)
			must(t, s.SetCopy(ctx, ada, over))

			if got := takenOf(t, s, ada); len(got["A1"]) != tracking.MaxTakenRanges {
				t.Errorf("a range past the limit: %d", len(got["A1"]))
			}

			cs, err := s.Copies(ctx, ada.ID, over.ID[:0], 5000)
			must(t, err)

			for _, c := range cs {
				if c.ID == over.ID && (c.Box != "" || c.Slot == "") {
					t.Errorf("the copy past the limit = %+v, want saved and not tracked", c)
				}
			}

			// A position that joins two ranges is tracked.
			must(t, s.SetCopy(ctx, ada, tracked(uuid.NewString(), "A1", 1)))

			if got := takenOf(t, s, ada); len(got["A1"]) != tracking.MaxTakenRanges-1 {
				t.Errorf("a joining position: %d ranges", len(got["A1"]))
			}

			// The deleted copy that was not tracked does not free a position.
			must(t, s.DeleteCopy(ctx, ada.ID, over.ID))

			if got := takenOf(t, s, ada); len(got["A1"]) != tracking.MaxTakenRanges-1 {
				t.Errorf("the delete of an untracked copy: %d ranges", len(got["A1"]))
			}
		})
	}
}

func TestTakenBoxLimit(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")

			for i := range tracking.MaxTakenBoxes {
				must(t, s.SetCopy(ctx, ada, tracked(uuid.NewString(), fmt.Sprintf("b%d", i), 0)))
			}

			must(t, s.SetCopy(ctx, ada, tracked(uuid.NewString(), "one-more", 0)))

			got := takenOf(t, s, ada)
			if len(got) != tracking.MaxTakenBoxes || got["one-more"] != nil {
				t.Errorf("boxes = %d, one-more = %v", len(got), got["one-more"])
			}
		})
	}
}
