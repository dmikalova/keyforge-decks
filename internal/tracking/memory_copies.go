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
	c.Created = old.Created

	if !have {
		c.Created = int64(m.seq)
	}

	if old.Box != c.Box || old.Pos != c.Pos {
		mp.releaseTaken(c.ID, old)

		if c.Box != "" && !mp.takeTaken(c.Box, c.Pos) {
			// Past a limit: the copy is saved and not tracked.
			c.Box, c.Pos = "", 0
		}
	}

	mp.copies[c.ID] = c

	return nil
}

// takeTaken marks a position taken. It reports false past a limit.
func (mp *memPerson) takeTaken(box string, pos int) bool {
	if mp.taken == nil {
		mp.taken = Taken{}
	}

	rs, have := mp.taken[box]
	if !have && len(mp.taken) >= MaxTakenBoxes {
		return false
	}

	rs, ok := takeRange(rs, pos)
	if ok {
		mp.taken[box] = rs
	}

	return ok
}

// releaseTaken frees the position of a copy, unless another tracked copy is on
// it. id is the copy that is being changed or removed.
func (mp *memPerson) releaseTaken(id string, c Copy) {
	if c.Box == "" {
		return
	}

	for oid, o := range mp.copies {
		if oid != id && o.Box == c.Box && o.Pos == c.Pos {
			return
		}
	}

	rs := releaseRange(mp.taken[c.Box], c.Pos)
	if len(rs) == 0 {
		delete(mp.taken, c.Box)

		return
	}

	mp.taken[c.Box] = rs
}

// Taken returns the taken positions of a person.
func (m *Memory) Taken(_ context.Context, userID string) (Taken, error) {
	if err := checkIDs(userID); err != nil {
		return nil, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if mp := m.people[userID]; mp != nil {
		return cloneTaken(mp.taken), nil
	}

	return Taken{}, nil
}

// RebuildTaken makes the taken positions of a person again from their copies.
func (m *Memory) RebuildTaken(_ context.Context, userID string) (Taken, error) {
	if err := checkIDs(userID); err != nil {
		return nil, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.people[userID]
	if mp == nil {
		return Taken{}, nil
	}

	pos := map[string][]int{}

	for _, c := range mp.copies {
		if c.Box != "" {
			pos[c.Box] = append(pos[c.Box], c.Pos)
		}
	}

	mp.taken = buildTaken(pos)

	return cloneTaken(mp.taken), nil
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
		if old, ok := mp.copies[copyID]; ok {
			mp.releaseTaken(copyID, old)
			delete(mp.copies, copyID)

			// The text of a clone goes with its copy.
			delete(mp.locTexts[old.DeckID], copyID)
		}
	}

	return nil
}
