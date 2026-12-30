package tracking_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

func TestRebuildTakenPastTheRangeLimit(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")
			ids := map[int]string{}

			// Positions 0-2001, then the odd ones up to 1999 go: a delete splits
			// a range past the limit, so the box has one range more than the limit.
			for i := range 2002 {
				c := tracked(uuid.NewString(), "A1", i)
				ids[i] = c.ID
				must(t, s.SetCopy(ctx, ada, c))
			}

			for i := 1; i < 2000; i += 2 {
				must(t, s.DeleteCopy(ctx, ada.ID, ids[i]))
			}

			want := takenOf(t, s, ada)
			if len(want["A1"]) != tracking.MaxTakenRanges+1 {
				t.Fatalf("ranges = %d, want %d", len(want["A1"]), tracking.MaxTakenRanges+1)
			}

			got, err := s.RebuildTaken(ctx, ada.ID)
			must(t, err)

			if !reflect.DeepEqual(got, want) {
				t.Errorf("rebuild has %d ranges, want the same %d", len(got["A1"]), len(want["A1"]))
			}

			if again := takenOf(t, s, ada); !reflect.DeepEqual(again, want) {
				t.Errorf("after the rebuild: %d ranges", len(again["A1"]))
			}

			if last := got["A1"][len(got["A1"])-1]; last != (tracking.Range{2000, 2001}) {
				t.Errorf("last range = %v, want position 2000 taken", last)
			}
		})
	}
}
