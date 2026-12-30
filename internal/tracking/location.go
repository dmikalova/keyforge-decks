package tracking

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The location fields of a deck (docs/plans/location-and-taken-slots.md): the
// text of the main copy under the key "location", and the text of each clone
// under "location_clone_1", "location_clone_2" and so on.
const locationCloneKey = "location_clone_"

// CloneKey is the key of the location field of the n-th clone, from 1.
func CloneKey(n int) string { return locationCloneKey + strconv.Itoa(n) }

// IsLocationKey reports whether key is the key of a location field: location,
// or location_clone_ and a number from 1. A detail cannot have such a name.
func IsLocationKey(key string) bool {
	if key == LocationKey {
		return true
	}

	rest, ok := strings.CutPrefix(key, locationCloneKey)
	if !ok || rest == "" || rest[0] == '0' {
		return false
	}

	n, err := strconv.Atoi(rest)

	return err == nil && n > 0 && rest == strconv.Itoa(n)
}

// LocationText is one location field of a deck as the person sees it.
type LocationText struct {
	// Key is location or location_clone_N.
	Key string
	// Text is the text that shows: the manual text, or else the slots of the
	// copies. It is empty for a deck without a slot.
	Text string
	// Manual is true when Text is the text that the person typed.
	Manual bool
	// CopyID is the copy of a clone field. It is empty for the field location.
	CopyID string
	// Parts are the texts that a search matches: each slot of the main copies,
	// the slot of a clone, or the manual text.
	Parts []string
}

// LocOverride is the manual text of a location field. Base is the text that
// the copies gave when the person typed it. The text of the field location is
// kept under the owner "location", and the text of a clone under the ID of
// its copy: it stays with its copy when the numbers of the clones change.
type LocOverride struct {
	Body string
	Base string
}

// DeckLocations returns the location fields of a deck from its copies, with
// the manual texts applied (overrides, by owner: location, or a copy ID). The
// clones are numbered by Created, then by copy ID. The first field is always location. A copy
// without a slot, or a copy that is not of the deck, is not in it. The rule of
// a manual text: it wins while the text of the copies is still its Base.
func DeckLocations(copies []Copy, overrides map[string]LocOverride) []LocationText {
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
		parts = append(parts, c.Slot)
	}

	out := []LocationText{{Key: LocationKey, Text: strings.Join(parts, ", "), Parts: parts}}

	for i, c := range clones {
		out = append(out, LocationText{
			Key: CloneKey(i + 1), Text: c.Slot, CopyID: c.ID, Parts: []string{c.Slot},
		})
	}

	for i, l := range out {
		if o, ok := overrides[cmp.Or(l.CopyID, LocationKey)]; ok && o.Base == l.Text {
			out[i].Text, out[i].Manual, out[i].Parts = o.Body, true, []string{o.Body}
		}
	}

	return out
}

// checkLocationText returns the text to keep for a location field: trimmed,
// one line, at most MaxFieldText characters.
func checkLocationText(text string) (string, error) {
	t := strings.TrimSpace(text)
	if utf8.RuneCountInString(t) > MaxFieldText || strings.IndexFunc(t, unicode.IsControl) >= 0 {
		return "", ErrFieldText
	}

	return t, nil
}

// MatchLocationTexts returns the decks that have a location text that a
// my.location term matches. key is the field of the term: location matches
// the main copies and the clones, and location_clone_N one clone. = is the
// text, : is the start of the text (a box such as B2, or a column such as B),
// and an empty value is any text. != is the same set as =, as for the other
// my. terms (the index complements it). The compare ignores case.
func MatchLocationTexts(byDeck map[string][]LocationText, key, op, want string) []string {
	want = strings.ToLower(strings.TrimSpace(want))

	var out []string

	for deck, ls := range byDeck {
		if locationHas(ls, key, op, want) {
			out = append(out, deck)
		}
	}

	return out
}

func locationHas(ls []LocationText, key, op, want string) bool {
	for _, l := range ls {
		if key != LocationKey && l.Key != key {
			continue
		}

		for _, p := range l.Parts {
			part := strings.ToLower(p)

			switch {
			case part == "":
			case want == "":
				return true
			case op == "=" || op == "!=":
				if part == want {
					return true
				}
			case strings.HasPrefix(part, want):
				return true
			}
		}
	}

	return false
}

// CloneNumber returns the number of a clone key (location_clone_2 is 2), or
// 0 for another key.
func CloneNumber(key string) int {
	rest, ok := strings.CutPrefix(key, locationCloneKey)
	if !ok || !IsLocationKey(key) {
		return 0
	}

	n, _ := strconv.Atoi(rest)

	return n
}
