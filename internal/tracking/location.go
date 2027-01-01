package tracking

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The location texts of a deck (docs/plans/location-and-taken-slots.md): a
// plain text under the key "location", and the text of each clone under
// "location_clone_1", "location_clone_2" and so on. The extension writes the
// texts, and the site knows nothing of the slot that made one.
const locationCloneKey = "location_clone_"

// MaxClones is the most clone texts of one deck: the largest clone ordinal.
const MaxClones = 50

// CloneKey is the key of the location text of the clone with ordinal n, from 1.
func CloneKey(n int) string { return locationCloneKey + strconv.Itoa(n) }

// IsLocationKey reports whether key is the key of a location text: location,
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

// CloneNumber returns the ordinal of a clone key (location_clone_2 is 2), or
// 0 for another key.
func CloneNumber(key string) int {
	rest, ok := strings.CutPrefix(key, locationCloneKey)
	if !ok || !IsLocationKey(key) {
		return 0
	}

	n, _ := strconv.Atoi(rest)

	return n
}

// LocationText is one location text of a deck.
type LocationText struct {
	// Key is location or location_clone_N.
	Key string
	// Text is the text. It is empty for the field location of a deck without a
	// text; a clone field is only there with a text.
	Text string
}

// LocationOutcome is what a write of a location text did.
type LocationOutcome string

// The outcomes of WriteLocations, one for each item.
const (
	// LocationWritten is a text that was set.
	LocationWritten LocationOutcome = "written"
	// LocationCleared is an empty text that removed the text.
	LocationCleared LocationOutcome = "cleared"
	// LocationUnknown is a deck that the person has not claimed: nothing was written.
	LocationUnknown LocationOutcome = "unknown"
	// LocationInvalid is an item that is not valid: nothing was written.
	LocationInvalid LocationOutcome = "invalid"
)

// LocationItem is one text to write: the text of a deck for the main field
// (Clone 0) or for the clone with ordinal Clone. An empty Text removes it.
type LocationItem struct {
	DeckID string
	Clone  int
	Text   string
}

// DeckTexts are the location texts of one deck, for a page of all of them.
type DeckTexts struct {
	DeckID   string
	Location string
	// Clones are the texts of the clones, by ordinal.
	Clones []CloneText
}

// CloneText is the text of the clone with ordinal Clone.
type CloneText struct {
	Clone int
	Text  string
}

// CheckLocationItem returns the key and the text of an item, or false if the
// item is not valid: a deck ID, a clone ordinal of 0 to MaxClones, and a text
// of the detail rules.
func CheckLocationItem(it LocationItem) (key, text string, ok bool) {
	if !ValidID(it.DeckID) || it.Clone < 0 || it.Clone > MaxClones {
		return "", "", false
	}

	text, err := checkLocationText(it.Text)
	if err != nil {
		return "", "", false
	}

	key = LocationKey
	if it.Clone > 0 {
		key = CloneKey(it.Clone)
	}

	return key, text, true
}

// locationList makes the location texts of a deck from its texts by key: the
// field location first, then each clone with a text by ordinal.
func locationList(texts map[string]string) []LocationText {
	out := []LocationText{{Key: LocationKey, Text: texts[LocationKey]}}

	var clones []int

	for k, t := range texts {
		if n := CloneNumber(k); n > 0 && t != "" {
			clones = append(clones, n)
		}
	}

	slices.Sort(clones)

	for _, n := range clones {
		out = append(out, LocationText{Key: CloneKey(n), Text: texts[CloneKey(n)]})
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

// CheckLocationText is checkLocationText for the pages and the routes.
func CheckLocationText(text string) (string, error) { return checkLocationText(text) }

// MatchLocationTexts returns the decks that have a location text that a
// my.location term matches. key is the field of the term: location matches
// the main text and the clones, and location_clone_N one clone. A text is a
// list of places joined by ", " (C1, C2): = is one place (or the whole text),
// : is the start of a place (a box such as B2, or a column such as B), and an
// empty value is any text. != is the same set as =, as for the other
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

		text := strings.ToLower(l.Text)
		if text == "" {
			continue
		}

		if want == "" {
			return true
		}

		if placesMatch(text, op, want) {
			return true
		}
	}

	return false
}

// placesMatch tells whether the text, a list of places joined by ", ", has
// a run of consecutive places that want equals (= and !=), or a place from
// which the text starts with want (:). A run and not a single part, because a
// slot can have a ", " inside it (Box 1, row 2): the parts of the text are
// not the slots, so a want of one slot must match the parts that make it.
func placesMatch(text, op, want string) bool {
	parts := strings.Split(text, ", ")

	for i := range parts {
		if op != "=" && op != "!=" {
			if strings.HasPrefix(strings.Join(parts[i:], ", "), want) {
				return true
			}

			continue
		}

		run := ""

		for j := i; j < len(parts) && len(run) <= len(want); j++ {
			run += parts[j]
			if run == want {
				return true
			}

			run += ", "
		}
	}

	return false
}

// textOps are the changes of the location texts that a copy write makes. The
// stores implement them.
type textOps interface {
	// clear removes the text of a key of a deck if it is still text.
	clear(deck, key, text string) error
	// set keeps the text of a key of a deck. Past MaxLocationTexts it keeps
	// nothing and is no error: the copy saves without a text.
	set(deck, key, text string) error
	// get returns the text of a key of a deck, or "".
	get(deck, key string) (string, error)
	// mainSlots returns the copies of a deck that are not clones and have a slot,
	// but not the copy exceptID.
	mainSlots(deck, exceptID string) ([]Copy, error)
	// freeOrdinal returns the smallest clone ordinal of a deck that no other
	// copy holds and no text has, or 0 if all MaxClones are taken.
	freeOrdinal(deck, copyID string) (int, error)
}

// moveCopyText keeps the location text for a copy write (the copy was old, if
// have, and is c now): when the copy moved, the text of the old place goes if
// it is still the slot, and a new slot is the text of the new place. A write
// that leaves the copy where it was writes no text, so a text that the person
// edited stays. It sets c.CloneN: the ordinal stays while the copy stays a
// clone of the same deck, and a new one takes the first free ordinal.
func moveCopyText(ops textOps, old Copy, have bool, c *Copy) error {
	sameSpot := have && old.DeckID == c.DeckID && old.Clone == c.Clone

	c.CloneN = 0
	if c.Clone && sameSpot {
		c.CloneN = old.CloneN
	}

	if have && old.DeckID != "" && old.Slot != "" && (!sameSpot || old.Slot != c.Slot) {
		old.ID = c.ID

		if err := dropCopyText(ops, old); err != nil {
			return err
		}
	}

	if c.DeckID == "" || c.Slot == "" || (sameSpot && old.Slot == c.Slot) {
		return nil
	}

	if c.Clone && c.CloneN == 0 {
		n, err := ops.freeOrdinal(c.DeckID, c.ID)
		if err != nil {
			return err
		}

		c.CloneN = n
	}

	if !c.Clone {
		// The text of the main field is all the slots of the deck.
		others, err := ops.mainSlots(c.DeckID, c.ID)
		if err != nil {
			return err
		}

		return ops.set(c.DeckID, LocationKey, deriveMain(append(others, *c), c.ID))
	}

	if key := copyKey(*c); key != "" {
		return ops.set(c.DeckID, key, c.Slot)
	}

	return nil
}

// dropCopyText takes the text of a copy out of the location of its deck, when
// the copy leaves its slot or is deleted (old has the ID of the copy). A clone
// text goes if it is still the slot. The main text is the slots of all the main
// copies of the deck, so the copy leaves it and the other slots stay (C1, C2
// becomes C1); but only while the text is still what the slots gave. A text
// that the person edited stays as it is.
func dropCopyText(ops textOps, old Copy) error {
	if old.DeckID == "" || old.Slot == "" {
		return nil
	}

	if old.Clone {
		if key := copyKey(old); key != "" {
			return ops.clear(old.DeckID, key, old.Slot)
		}

		return nil
	}

	others, err := ops.mainSlots(old.DeckID, old.ID)
	if err != nil {
		return err
	}

	text, err := ops.get(old.DeckID, LocationKey)
	if err != nil {
		return err
	}

	// The text is still what the slots gave when it is made only of slots of
	// the deck that were there (the others and this copy) and has this one. The
	// text of a longer join has only the slots that fit, so it cannot be
	// compared with the whole join.
	slots := []string{}
	for _, o := range others {
		slots = append(slots, o.Slot)
	}

	if text == "" || !madeOf(text, append(slots, old.Slot), old.Slot) {
		return nil
	}

	return ops.set(old.DeckID, LocationKey, deriveMain(others, ""))
}

// madeOf tells whether text is a list of some of the slots joined by ", ", with
// must among them. (A slot can have a ", " inside it, so the text is read by the
// slots and not by its parts.)
func madeOf(text string, slots []string, must string) bool {
	if text == "" {
		return must == ""
	}

	for _, s := range slots {
		rest, ok := strings.CutPrefix(text, s)
		if !ok {
			continue
		}

		next := must
		if s == must {
			next = ""
		}

		if rest == "" {
			if next == "" {
				return true
			}

			continue
		}

		if rest, ok = strings.CutPrefix(rest, ", "); ok && madeOf(rest, slots, next) {
			return true
		}
	}

	return false
}

// deriveMain is the main text that the slots of the main copies of a deck
// give: the slots in slot order (then copy ID), joined by ", ". When the join
// is over MaxFieldText only whole slots that fit stay, and the slot of the copy
// first (the one that is being saved) comes first, so that it is never the
// one that is left out; the others follow in order.
func deriveMain(copies []Copy, first string) string {
	sorted := slices.Clone(copies)
	slices.SortFunc(sorted, func(a, b Copy) int {
		return cmp.Or(cmp.Compare(a.Slot, b.Slot), cmp.Compare(a.ID, b.ID))
	})

	slots := make([]string, 0, len(sorted))
	for _, c := range sorted {
		slots = append(slots, c.Slot)
	}

	if text, kept := joinSlots(slots); kept == len(slots) || first == "" {
		return text
	}

	slots = slots[:0]

	for _, c := range sorted {
		if c.ID == first {
			slots = append(slots, c.Slot)
		}
	}

	for _, c := range sorted {
		if c.ID != first {
			slots = append(slots, c.Slot)
		}
	}

	text, _ := joinSlots(slots)

	return text
}

// copyKey is the location key of the text of a copy: location, or the clone
// key of its ordinal, or "" for a clone without an ordinal.
func copyKey(c Copy) string {
	switch {
	case !c.Clone:
		return LocationKey
	case c.CloneN > 0:
		return CloneKey(c.CloneN)
	}

	return ""
}
