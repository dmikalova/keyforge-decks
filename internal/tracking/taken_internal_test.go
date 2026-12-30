package tracking

import (
	"slices"
	"testing"
)

func TestTakeAndReleaseRanges(t *testing.T) {
	var rs []Range

	take := func(p int) {
		t.Helper()

		var ok bool
		if rs, ok = takeRange(rs, p); !ok {
			t.Fatalf("take %d refused", p)
		}
	}

	for _, p := range []int{5, 3, 4, 10, 0, 1} {
		take(p)
	}

	if want := []Range{{0, 1}, {3, 5}, {10, 10}}; !slices.Equal(rs, want) {
		t.Fatalf("ranges = %v, want %v", rs, want)
	}

	// The position between two ranges joins them.
	take(2)
	take(9)
	take(8)
	take(7)
	take(6)

	if want := []Range{{0, 10}}; !slices.Equal(rs, want) {
		t.Fatalf("joined = %v, want %v", rs, want)
	}

	// A position that is taken stays.
	take(4)

	// A release in the middle opens a gap, at an end it shortens, and the last
	// position removes the range.
	rs = releaseRange(rs, 5)
	rs = releaseRange(rs, 0)
	rs = releaseRange(rs, 10)

	if want := []Range{{1, 4}, {6, 9}}; !slices.Equal(rs, want) {
		t.Fatalf("after the releases = %v, want %v", rs, want)
	}

	if got := releaseRange(rs, 50); !slices.Equal(got, rs) {
		t.Errorf("a free position changed the ranges: %v", got)
	}

	rs = []Range{{7, 7}}
	if rs = releaseRange(rs, 7); len(rs) != 0 {
		t.Errorf("the last position left %v", rs)
	}
}

func TestTakeRangeLimit(t *testing.T) {
	var rs []Range

	for i := range MaxTakenRanges {
		var ok bool
		if rs, ok = takeRange(rs, i*2); !ok {
			t.Fatalf("range %d refused", i)
		}
	}

	// A new range is refused, a position next to a range is not.
	if _, ok := takeRange(rs, 1); !ok {
		t.Error("a position that joins ranges was refused")
	}

	if got, ok := takeRange(rs, 5001); ok || len(got) != MaxTakenRanges {
		t.Errorf("a new range past the limit: %v %d", ok, len(got))
	}
}

func TestBuildTaken(t *testing.T) {
	got := buildTaken(map[string][]int{
		"A1": {3, 0, 1, 1, 2, 7},
		"B2": {9},
	})

	if !slices.Equal(got["A1"], []Range{{0, 3}, {7, 7}}) ||
		!slices.Equal(got["B2"], []Range{{9, 9}}) {
		t.Errorf("buildTaken = %v", got)
	}
}
