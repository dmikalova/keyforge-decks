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

	for _, key := range slices.Sorted(maps.Keys(mp.fields)) {
		f := mp.fields[key]
		f.Decks = len(mp.values[key])
		out = append(out, f)
	}

	return out, nil
}

// AddField adds a custom field of a person.
func (m *Memory) AddField(_ context.Context, p Person, name, kind string) error {
	if err := checkIDs(p.ID); err != nil {
		return err
	}

	label, key, err := FieldLabel(name)
	if err != nil {
		return err
	}

	if err := checkKind(kind); err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.person(p)
	if _, ok := mp.fields[key]; ok {
		return ErrFieldExists
	}

	// A new detail cannot take my.location from the built-in field.
	if IsLocationKey(key) {
		return ErrFieldLocation
	}

	if len(mp.fields) >= MaxFields {
		return ErrTooManyFld
	}

	mp.fields[key] = Field{Name: key, Label: label, Kind: kind}

	return nil
}

// RenameField gives a custom field of a person a new name.
func (m *Memory) RenameField(_ context.Context, userID, name, to string) error {
	if err := checkIDs(userID); err != nil {
		return err
	}

	label, key, err := FieldLabel(to)
	if err != nil {
		return err
	}

	from := fieldKey(name)

	// Check the name before the lookup, as Postgres does.
	if IsLocationKey(key) && from != key {
		return ErrFieldLocation
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.people[userID]
	if mp == nil {
		return ErrNoField
	}

	f, ok := mp.fields[from]
	if !ok {
		return ErrNoField
	}

	if _, taken := mp.fields[key]; taken && key != from {
		return ErrFieldExists
	}

	delete(mp.fields, from)
	f.Name, f.Label = key, label
	mp.fields[key] = f
	mp.moveOrderKey(OrderField, from, key)

	if vs := mp.values[from]; vs != nil && key != from {
		for d, v := range vs {
			v.Name, v.Label = key, label
			vs[d] = v
		}

		mp.values[key] = vs
		delete(mp.values, from)
	}

	return nil
}

// DeleteField removes a custom field of a person and all its values.
func (m *Memory) DeleteField(_ context.Context, userID, name string) error {
	if err := checkIDs(userID); err != nil {
		return err
	}

	key := fieldKey(name)

	m.mu.Lock()
	defer m.mu.Unlock()

	if mp := m.people[userID]; mp != nil {
		delete(mp.fields, key)
		delete(mp.values, key)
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

	for _, key := range slices.Sorted(maps.Keys(mp.fields)) {
		f := mp.fields[key]

		v, ok := mp.values[key][deckID]
		if !ok {
			v = FieldValue{Name: key, Kind: f.Kind}
		}

		v.Label = f.Label
		out = append(out, v)
	}

	return out, nil
}

// DecksFields returns the set custom field values of a person on a list of
// decks, by deck.
func (m *Memory) DecksFields(
	_ context.Context,
	userID string,
	deckIDs []string,
) (map[string][]FieldValue, error) {
	if err := checkIDs(append([]string{userID}, deckIDs...)...); err != nil {
		return nil, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.people[userID]
	if mp == nil {
		return nil, nil
	}

	out := map[string][]FieldValue{}

	for _, key := range slices.Sorted(maps.Keys(mp.fields)) {
		for _, id := range deckIDs {
			if v, ok := mp.values[key][id]; ok {
				v.Label = mp.fields[key].Label
				out[id] = append(out[id], v)
			}
		}
	}

	return out, nil
}

// SetFieldValue keeps the value of a custom field of a person on a deck.
func (m *Memory) SetFieldValue(_ context.Context, p Person, deckID, name, value string) error {
	if err := checkIDs(p.ID, deckID); err != nil {
		return err
	}

	key := fieldKey(name)

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.people[p.ID]
	if mp == nil {
		return ErrNoField
	}

	f, ok := mp.fields[key]
	if !ok {
		return ErrNoField
	}

	num, text, set, err := parseValue(f.Kind, value)
	if err != nil {
		return err
	}

	mp = m.person(p)
	if !set {
		delete(mp.values[key], deckID)

		return nil
	}

	if mp.values[key] == nil {
		mp.values[key] = map[string]FieldValue{}
	}

	mp.values[key][deckID] = FieldValue{Name: key, Kind: f.Kind, Set: true, Num: num, Text: text}

	return nil
}

// memFieldValues returns the field values of a person in export order.
func memFieldValues(mp *memPerson) []ExportFieldValue {
	var out []ExportFieldValue

	for key, vs := range mp.values {
		for d, v := range vs {
			e := ExportFieldValue{DeckID: d, Field: key}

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
