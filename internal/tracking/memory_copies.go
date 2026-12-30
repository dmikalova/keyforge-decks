package tracking

import (
	"context"
	"maps"
	"slices"
)

// DeckOfHash returns the deck of the copy of a person that has a scan code hash.
func (m *Memory) DeckOfHash(_ context.Context, userID, hash string) (string, bool, error) {
	if err := checkIDs(userID); err != nil {
		return "", false, err
	}

	if !ValidHash(hash) {
		return "", false, ErrBadHash
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if mp := m.people[userID]; mp != nil {
		for _, id := range slices.Sorted(maps.Keys(mp.copies)) {
			if c := mp.copies[id]; c.Hash == hash && c.DeckID != "" {
				return c.DeckID, true, nil
			}
		}
	}

	return "", false, nil
}

// Copies returns the copies of a person in copy ID order.
func (m *Memory) Copies(_ context.Context, userID string) ([]Copy, error) {
	if err := checkIDs(userID); err != nil {
		return nil, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.people[userID]
	if mp == nil {
		return []Copy{}, nil
	}

	out := make([]Copy, 0, len(mp.copies))

	for _, id := range slices.Sorted(maps.Keys(mp.copies)) {
		c := mp.copies[id]
		c.History = slices.Clone(c.History)
		out = append(out, c)
	}

	return out, nil
}

// SetCopy keeps a copy of a person and adds its new history rows.
func (m *Memory) SetCopy(_ context.Context, p Person, c Copy) error {
	if err := checkIDs(p.ID); err != nil {
		return err
	}

	c, err := checkCopy(c)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.person(p)

	old, have := mp.copies[c.ID]
	if !have && len(mp.copies) >= MaxCopies {
		return ErrTooManyCopy
	}

	c.History = mergeHistory(old.History, c.History)
	mp.copies[c.ID] = c

	return nil
}

// DeleteCopy removes a copy of a person.
func (m *Memory) DeleteCopy(_ context.Context, userID, copyID string) error {
	if err := checkIDs(userID); err != nil {
		return err
	}

	if !ValidCopyID(copyID) {
		return ErrBadCopy
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if mp := m.people[userID]; mp != nil {
		delete(mp.copies, copyID)
	}

	return nil
}
