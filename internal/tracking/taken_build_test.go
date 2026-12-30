package tracking

import (
	"strconv"
	"testing"
)

func TestBuildTakenPastTheLimits(t *testing.T) {
	var ps []int
	for i := range 2*MaxTakenRanges + 5 {
		ps = append(ps, i*2)
	}

	pos := map[string][]int{"A1": ps}
	for i := range MaxTakenBoxes + 3 {
		pos["box"+strconv.Itoa(i)] = []int{i}
	}

	got := buildTaken(pos)

	if len(got["A1"]) != 2*MaxTakenRanges+5 || len(got) != MaxTakenBoxes+4 {
		t.Errorf("ranges = %d, boxes = %d: a rebuild must not drop a position",
			len(got["A1"]), len(got))
	}
}
