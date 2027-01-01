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

// legacyDropped counts what a migration could not keep: main slots left out
// of a joined text that is over MaxFieldText, and clone texts past MaxClones.
type legacyDropped struct {
	Slots  int
	Clones int
}

// legacyLocations returns the fields of a deck as the first design showed
// them: location is the slots of the copies that are not clones, in slot
// order, joined by ", "; a clone with a slot is location_clone_N, numbered by
// Created and then by copy ID, up to MaxClones (a clone past it has no text
// and is counted). A typed text (overrides, by owner: location or a copy ID)
// shows while its Base is the full derived text. Only a joined text with no
// typed text over it is cut to the whole slots that fit MaxFieldText, and
// the slots left out are counted.
func legacyLocations(
	copies []Copy,
	overrides map[string]LocOverride,
) ([]legacyText, legacyDropped) {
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

	var (
		dropped legacyDropped
		all     = make([]string, 0, len(mains))
	)

	for _, c := range mains {
		all = append(all, c.Slot)
	}

	full := strings.Join(all, ", ")
	var text string

	// The typed text is compared with the full joined text, as the first design
	// did. Without one, a text over the limit keeps the whole slots that fit.
	if o, ok := overrides[LocationKey]; ok && o.Base == full {
		text = o.Body
	} else {
		var kept int

		text, kept = joinSlots(all)
		dropped.Slots = len(all) - kept
	}

	out := []legacyText{{Key: LocationKey, Text: text}}

	for i, c := range clones {
		if i >= MaxClones {
			dropped.Clones++

			continue
		}

		l := legacyText{Key: CloneKey(i + 1), Text: c.Slot, CopyID: c.ID}
		if o, ok := overrides[c.ID]; ok && o.Base == c.Slot {
			l.Text = o.Body
		}

		out = append(out, l)
	}

	return out, dropped
}

// joinSlots joins slots with ", " and keeps the whole slots that fit
// MaxFieldText (the first always stays). It returns the text and how many
// slots it kept.
func joinSlots(slots []string) (string, int) {
	var b strings.Builder

	n := 0

	for _, s := range slots {
		if n > 0 && utf8.RuneCountInString(b.String())+2+utf8.RuneCountInString(s) > MaxFieldText {
			break
		}

		if n > 0 {
			b.WriteString(", ")
		}

		b.WriteString(s)

		n++
	}

	return b.String(), n
}
