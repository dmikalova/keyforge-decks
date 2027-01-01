package tracking

import (
	"context"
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

// SetRecordLabel gives the win rate field a name.
func (m *Memory) SetRecordLabel(_ context.Context, p Person, label string) error {
	if err := checkIDs(p.ID); err != nil {
		return err
	}

	label, err := CheckRecordLabel(label)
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

	cur.RecordLabel = label
	mp.prefs = &cur

	return nil
}
