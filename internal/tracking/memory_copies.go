package tracking

import (
	"context"
	"maps"
	"slices"
)

// DeckOfHash returns the deck of the copy of a person that has a scan code hash.
// A clone does not answer: its code is not the code of the deck.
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
			if c := mp.copies[id]; c.Hash == hash && c.DeckID != "" && !c.Clone {
				return c.DeckID, true, nil
			}
		}
	}

	return "", false, nil
}

// Copies returns a page of the copies of a person in copy ID order.
func (m *Memory) Copies(_ context.Context, userID, after string, limit int) ([]Copy, error) {
	if err := checkIDs(userID); err != nil {
		return nil, err
	}

	if limit < 1 || (after != "" && !ValidCopyID(after)) {
		return nil, ErrBadCopy
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.people[userID]
	if mp == nil {
		return []Copy{}, nil
	}

	out := make([]Copy, 0, len(mp.copies))

	for _, id := range slices.Sorted(maps.Keys(mp.copies)) {
		if id <= after {
			continue
		}

		if len(out) == limit {
			break
		}

		c := mp.copies[id]
		c.History = slices.Clone(c.History)
		out = append(out, c)
	}

	return out, nil
}

// SetCopy keeps a copy of a person and adds its new history rows. A new slot
// is also the location text of the deck (copyText).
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
	if err := moveCopyText(memTexts{mp}, old, have, &c); err != nil {
		return err
	}

	mp.copies[c.ID] = c

	return nil
}

// DeleteCopy removes a copy of a person. Its location text goes too, if it is
// still the slot of the copy.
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
		if old, ok := mp.copies[copyID]; ok {
			_ = dropCopyText(memTexts{mp}, old)
			delete(mp.copies, copyID)
		}
	}

	return nil
}
