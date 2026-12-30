package tracking

import (
	"context"
	"slices"
)

// ListOrder returns the keys of a list in the order of the person, or nil.
func (m *Memory) ListOrder(_ context.Context, userID, kind string) ([]string, error) {
	if err := checkIDs(userID); err != nil {
		return nil, err
	}

	if _, err := checkOrder(kind, nil); err != nil {
		return nil, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if mp := m.people[userID]; mp != nil {
		return slices.Clone(mp.orders[kind]), nil
	}

	return nil, nil
}

// SetListOrder keeps the order of a list of a person.
func (m *Memory) SetListOrder(_ context.Context, p Person, kind string, keys []string) error {
	if err := checkIDs(p.ID); err != nil {
		return err
	}

	keys, err := checkOrder(kind, keys)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.person(p)
	if mp.orders == nil {
		mp.orders = map[string][]string{}
	}

	mp.orders[kind] = keys

	return nil
}

// moveOrderKey keeps the place of a renamed item in the order of its list.
func (mp *memPerson) moveOrderKey(kind, from, to string) {
	if keys := mp.orders[kind]; keys != nil && from != to {
		mp.orders[kind] = renameKey(keys, from, to)
	}
}
