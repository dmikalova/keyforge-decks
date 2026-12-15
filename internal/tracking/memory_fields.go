package tracking

import (
	"cmp"
	"context"
	"maps"
	"slices"
)

// Fields returns the custom fields of a person by name.
func (m *Memory) Fields(_ context.Context, userID string) ([]Field, error) {
	if err := checkIDs(userID); err != nil {
		return nil, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.people[userID]
	if mp == nil {
		return nil, nil
	}

	var out []Field
	for _, name := range slices.Sorted(maps.Keys(mp.fields)) {
		out = append(out, Field{Name: name, Kind: mp.fields[name], Decks: len(mp.values[name])})
	}

	return out, nil
}

// AddField adds a custom field of a person.
func (m *Memory) AddField(_ context.Context, p Person, name, kind string) error {
	if err := checkIDs(p.ID); err != nil {
		return err
	}

	n, err := NormalizeFieldName(name)
	if err != nil {
		return err
	}

	if err := checkKind(kind); err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.person(p)
	if _, ok := mp.fields[n]; ok {
		return ErrFieldExists
	}

	if len(mp.fields) >= MaxFields {
		return ErrTooManyFld
	}

	mp.fields[n] = kind

	return nil
}

// RenameField gives a custom field of a person a new name.
func (m *Memory) RenameField(_ context.Context, userID, name, to string) error {
	if err := checkIDs(userID); err != nil {
		return err
	}

	from, err := NormalizeFieldName(name)
	if err != nil {
		return ErrNoField
	}

	n, err := NormalizeFieldName(to)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.people[userID]
	if mp == nil {
		return ErrNoField
	}

	kind, ok := mp.fields[from]
	switch {
	case !ok:
		return ErrNoField
	case n == from:
		return nil
	}

	if _, taken := mp.fields[n]; taken {
		return ErrFieldExists
	}

	delete(mp.fields, from)
	mp.fields[n] = kind

	if vs := mp.values[from]; vs != nil {
		for d, v := range vs {
			v.Name = n
			vs[d] = v
		}

		mp.values[n] = vs
		delete(mp.values, from)
	}

	return nil
}

// DeleteField removes a custom field of a person and all its values.
func (m *Memory) DeleteField(_ context.Context, userID, name string) error {
	if err := checkIDs(userID); err != nil {
		return err
	}

	n, err := NormalizeFieldName(name)
	if err != nil {
		return nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if mp := m.people[userID]; mp != nil {
		delete(mp.fields, n)
		delete(mp.values, n)
	}

	return nil
}

// DeckFields returns each custom field of a person with its value on a
// deck, by name.
func (m *Memory) DeckFields(_ context.Context, userID, deckID string) ([]FieldValue, error) {
	if err := checkIDs(userID, deckID); err != nil {
		return nil, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.people[userID]
	if mp == nil {
		return nil, nil
	}

	var out []FieldValue

	for _, name := range slices.Sorted(maps.Keys(mp.fields)) {
		v, ok := mp.values[name][deckID]
		if !ok {
			v = FieldValue{Name: name, Kind: mp.fields[name]}
		}

		out = append(out, v)
	}

	return out, nil
}

// SetFieldValue keeps the value of a custom field of a person on a deck.
func (m *Memory) SetFieldValue(_ context.Context, p Person, deckID, name, value string) error {
	if err := checkIDs(p.ID, deckID); err != nil {
		return err
	}

	n, err := NormalizeFieldName(name)
	if err != nil {
		return ErrNoField
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.people[p.ID]
	if mp == nil {
		return ErrNoField
	}

	kind, ok := mp.fields[n]
	if !ok {
		return ErrNoField
	}

	num, text, set, err := parseValue(kind, value)
	if err != nil {
		return err
	}

	mp = m.person(p)
	if !set {
		delete(mp.values[n], deckID)

		return nil
	}

	if mp.values[n] == nil {
		mp.values[n] = map[string]FieldValue{}
	}

	mp.values[n][deckID] = FieldValue{Name: n, Kind: kind, Set: true, Num: num, Text: text}

	return nil
}

// memFieldValues returns the field values of a person in export order.
func memFieldValues(mp *memPerson) []ExportFieldValue {
	var out []ExportFieldValue

	for name, vs := range mp.values {
		for d, v := range vs {
			e := ExportFieldValue{DeckID: d, Field: name}

			if v.Kind == KindNumber {
				num := v.Num
				e.Number = &num
			} else {
				text := v.Text
				e.Text = &text
			}

			out = append(out, e)
		}
	}

	slices.SortFunc(out, func(a, b ExportFieldValue) int {
		return cmp.Or(cmp.Compare(a.DeckID, b.DeckID), cmp.Compare(a.Field, b.Field))
	})

	return out
}
