package tracking

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The limits of the taken slots of one person (docs/plans/location-and-taken-slots.md).
const (
	// MaxBoxName is the most characters of the name of a box.
	MaxBoxName = 16
	// MaxPos is the largest position in a box.
	MaxPos = 99999
	// MaxTakenBoxes is the most boxes with a taken position for a person.
	MaxTakenBoxes = 500
	// MaxTakenRanges is the most ranges in a box. A release can split a range
	// past it (each range holds a position of a copy, so there are never more
	// than MaxCopies ranges), but a take does not make a new range then.
	MaxTakenRanges = 1000
)

// Range is a run of taken positions of a box, both ends included.
type Range [2]int

// Taken is the taken positions of the boxes of a person, as sorted ranges
// with a gap between two of them.
type Taken map[string][]Range

func validBox(b string) bool {
	return b != "" && utf8.RuneCountInString(b) <= MaxBoxName && b == strings.TrimSpace(b) &&
		!strings.ContainsFunc(b, unicode.IsControl)
}

// takeRange returns the ranges with the position taken. It reports false, and
// returns the ranges as they are, when the position would need a new range
// and the box has MaxTakenRanges.
func takeRange(rs []Range, pos int) ([]Range, bool) {
	i, found := slices.BinarySearchFunc(rs, pos, func(r Range, p int) int {
		switch {
		case r[1] < p:
			return -1
		case r[0] > p:
			return 1
		}

		return 0
	})
	if found {
		return rs, true
	}

	// i is the first range that starts after pos.
	left := i > 0 && rs[i-1][1] == pos-1
	right := i < len(rs) && rs[i][0] == pos+1

	switch {
	case left && right:
		rs[i-1][1] = rs[i][1]

		return slices.Delete(rs, i, i+1), true
	case left:
		rs[i-1][1] = pos

		return rs, true
	case right:
		rs[i][0] = pos

		return rs, true
	case len(rs) >= MaxTakenRanges:
		return rs, false
	}

	return slices.Insert(rs, i, Range{pos, pos}), true
}

// releaseRange returns the ranges with the position free: a range that holds
// it is cut in two.
func releaseRange(rs []Range, pos int) []Range {
	for i, r := range rs {
		if pos < r[0] || pos > r[1] {
			continue
		}

		var keep []Range
		if r[0] < pos {
			keep = append(keep, Range{r[0], pos - 1})
		}

		if pos < r[1] {
			keep = append(keep, Range{pos + 1, r[1]})
		}

		return slices.Replace(rs, i, i+1, keep...)
	}

	return rs
}

// buildTaken makes the ranges of the positions of each box, up to the limits.
// A position past a limit is left out.
func buildTaken(pos map[string][]int) Taken {
	out := Taken{}

	for _, box := range slices.Sorted(mapsKeys(pos)) {
		if len(out) >= MaxTakenBoxes {
			break
		}

		ps := slices.Clone(pos[box])
		slices.Sort(ps)

		var rs []Range

		for _, p := range slices.Compact(ps) {
			rs, _ = takeRange(rs, p)
		}

		if len(rs) > 0 {
			out[box] = rs
		}
	}

	return out
}

func mapsKeys[V any](m map[string]V) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// cloneTaken copies the ranges, so a caller cannot change the store.
func cloneTaken(t Taken) Taken {
	out := make(Taken, len(t))
	for b, rs := range t {
		out[b] = slices.Clone(rs)
	}

	return out
}
