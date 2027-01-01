package tracking

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf8"
)

// The first design of the location (T-66) derived the texts from the copies.
// This code is only for the one-off migration of the stored data to plain
// text (ensureLocations); it is not used by a read or a write.

// legacyText is a location field as the first design showed it.
type legacyText struct {
	Key  string
	Text string
	// CopyID is the copy of a clone field, empty for location.
	CopyID string
}

// LocOverride is a text that a person typed in the first design. Base is the
// text that the copies gave when they typed it.
type LocOverride struct {
	Body string
	Base string
}

// legacyLocations returns the fields of a deck as the first design showed
// them: location is the slots of the copies that are not clones, in slot
// order, joined by ", "; a clone with a slot is location_clone_N, numbered by
// Created and then by copy ID. A typed text (overrides, by owner: location or
// a copy ID) shows while its Base is the derived text.
func legacyLocations(copies []Copy, overrides map[string]LocOverride) []legacyText {
	var mains, clones []Copy

	for _, c := range copies {
		switch {
		case c.Slot == "":
		case c.Clone:
			clones = append(clones, c)
		default:
			mains = append(mains, c)
		}
	}

	slices.SortFunc(mains, func(a, b Copy) int {
		return cmp.Or(cmp.Compare(a.Slot, b.Slot), cmp.Compare(a.ID, b.ID))
	})
	slices.SortFunc(clones, func(a, b Copy) int {
		return cmp.Or(cmp.Compare(a.Created, b.Created), cmp.Compare(a.ID, b.ID))
	})

	var parts []string

	for _, c := range mains {
		// A joined text over the limit keeps the whole slots that fit.
		if len(parts) > 0 &&
			utf8.RuneCountInString(
				strings.Join(append(slices.Clone(parts), c.Slot), ", "),
			) > MaxFieldText {
			break
		}

		parts = append(parts, c.Slot)
	}

	out := []legacyText{{Key: LocationKey, Text: strings.Join(parts, ", ")}}

	for i, c := range clones {
		out = append(out, legacyText{Key: CloneKey(i + 1), Text: c.Slot, CopyID: c.ID})
	}

	for i, l := range out {
		if o, ok := overrides[cmp.Or(l.CopyID, LocationKey)]; ok && o.Base == l.Text {
			out[i].Text = o.Body
		}
	}

	return out
}
