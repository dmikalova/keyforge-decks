package tracking

import (
	"context"
	"slices"
	"strings"
)

// Prefs returns the deck page settings of a person, or the default.
func (m *Memory) Prefs(_ context.Context, userID string) (ViewPrefs, error) {
	if err := checkIDs(userID); err != nil {
		return ViewPrefs{}, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if mp := m.people[userID]; mp != nil && mp.prefs != nil {
		return *mp.prefs, nil
	}

	return DefaultPrefs(), nil
}

// SetPref shows or hides one built-in field of the deck page.
func (m *Memory) SetPref(_ context.Context, p Person, name string, show bool) error {
	if err := checkIDs(p.ID); err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.person(p)

	cur := DefaultPrefs()
	if mp.prefs != nil {
		cur = *mp.prefs
	}

	next, ok := cur.Set(name, show)
	if !ok {
		return ErrNoPref
	}

	mp.prefs = &next

	return nil
}

// SetLocationLabel gives the Location field a name.
func (m *Memory) SetLocationLabel(_ context.Context, p Person, label string) error {
	if err := checkIDs(p.ID); err != nil {
		return err
	}

	label, err := CheckLabel(label)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.person(p)

	cur := DefaultPrefs()
	if mp.prefs != nil {
		cur = *mp.prefs
	}

	cur.LocationLabel = label
	mp.prefs = &cur

	return nil
}

// DeckCopies returns the copies of a person on a deck, a clone last, by slot.
func (m *Memory) DeckCopies(_ context.Context, userID, deckID string) ([]Copy, error) {
	if err := checkIDs(userID); err != nil {
		return nil, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	var out []Copy

	if mp := m.people[userID]; mp != nil {
		for _, c := range mp.copies {
			if c.DeckID == deckID && c.Slot != "" {
				out = append(out, c)
			}
		}
	}

	sortCopies(out)

	return out, nil
}

// sortCopies puts the originals first, then the clones, each by slot.
func sortCopies(c []Copy) {
	slices.SortFunc(c, func(a, b Copy) int {
		if a.Clone != b.Clone {
			if a.Clone {
				return 1
			}

			return -1
		}

		return strings.Compare(a.Slot+"\x00"+a.ID, b.Slot+"\x00"+b.ID)
	})
}

// MatchLocation returns the decks where the person has a copy that a
// location term matches: = is the slot, : starts the slot (a box such as B2,
// or a column such as B), and an empty value is any slot. The text compare
// ignores case.
//
// The index complements the answer for a != term, as it does for tag:, so
// != is the same as = here, and my.location!=B215 finds each deck without a
// copy in B215 (as -my.location=B215). An empty != is any slot.
func MatchLocation(copies map[string]Copy, op string, want string) []string {
	want = strings.ToLower(strings.TrimSpace(want))

	var out []string

	seen := map[string]bool{}

	for _, c := range copies {
		if c.DeckID == "" || c.Slot == "" || seen[c.DeckID] {
			continue
		}

		slot := strings.ToLower(c.Slot)

		ok := want == ""

		switch {
		case ok:
		case op == "=" || op == "!=":
			ok = slot == want
		default:
			ok = strings.HasPrefix(slot, want)
		}

		if ok {
			seen[c.DeckID] = true

			out = append(out, c.DeckID)
		}
	}

	return out
}

// MatchCopyStatus returns the decks where a copy of the person has a status
// that a my.location.status term matches (pending, owned, claimed, invalid,
// error or clone). = is a copy with that status, and : is a copy with a
// status that contains the value. An empty value is any copy. The text
// compare ignores case.
//
// The index complements the answer for a != term, as it does for tag:, so
// != is the same as = here, and my.location.status!=owned finds each deck
// without an owned copy, a deck without copies too (as -my.location.status=owned).
func MatchCopyStatus(copies map[string]Copy, op string, want string) []string {
	want = strings.ToLower(strings.TrimSpace(want))

	var out []string

	seen := map[string]bool{}

	for _, c := range copies {
		if c.DeckID == "" || seen[c.DeckID] {
			continue
		}

		status := strings.ToLower(c.Status)

		var hit bool

		switch {
		case want == "":
			hit = true
		case op == "=" || op == "!=":
			hit = status == want
		default:
			hit = strings.Contains(status, want)
		}

		if hit {
			seen[c.DeckID] = true

			out = append(out, c.DeckID)
		}
	}

	return out
}

// DecksCopies returns the copies of a person with a slot on a list of decks,
// by deck. A deck without a copy is not in the map.
func (m *Memory) DecksCopies(
	_ context.Context,
	userID string,
	deckIDs []string,
) (map[string][]Copy, error) {
	if err := checkIDs(userID); err != nil {
		return nil, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	out := map[string][]Copy{}

	if mp := m.people[userID]; mp != nil {
		for _, c := range mp.copies {
			if c.Slot != "" && slices.Contains(deckIDs, c.DeckID) {
				out[c.DeckID] = append(out[c.DeckID], c)
			}
		}
	}

	for _, c := range out {
		sortCopies(c)
	}

	return out, nil
}
