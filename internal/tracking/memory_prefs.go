package tracking

import (
	"context"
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
