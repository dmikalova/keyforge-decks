package tracking

import (
	"cmp"
	"context"
	"slices"
)

// locationsOf returns the location fields of the decks of a person: the decks
// of deckIDs, or all the decks with a copy or a manual text when deckIDs is
// nil. The caller holds the lock.
func locationsOf(mp *memPerson, deckIDs []string) map[string][]LocationText {
	byDeck := map[string][]Copy{}

	for _, c := range mp.copies {
		if c.DeckID != "" {
			byDeck[c.DeckID] = append(byDeck[c.DeckID], c)
		}
	}

	if deckIDs == nil {
		for d := range mp.locTexts {
			if _, ok := byDeck[d]; !ok {
				byDeck[d] = nil
			}
		}
	} else {
		for _, d := range deckIDs {
			if _, ok := byDeck[d]; !ok {
				byDeck[d] = nil
			}
		}
	}

	out := make(map[string][]LocationText, len(byDeck))

	for d, cs := range byDeck {
		if deckIDs != nil && !slices.Contains(deckIDs, d) {
			continue
		}

		out[d] = DeckLocations(cs, mp.locTexts[d])
	}

	return out
}

// Locations returns the location fields of a person on a list of decks.
// Each deck is in the map, with the location field first.
func (m *Memory) Locations(
	_ context.Context,
	userID string,
	deckIDs []string,
) (map[string][]LocationText, error) {
	if err := checkIDs(append([]string{userID}, deckIDs...)...); err != nil {
		return nil, err
	}

	if len(deckIDs) == 0 {
		return map[string][]LocationText{}, nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if mp := m.people[userID]; mp != nil {
		return locationsOf(mp, deckIDs), nil
	}

	out := make(map[string][]LocationText, len(deckIDs))
	for _, d := range deckIDs {
		out[d] = DeckLocations(nil, nil)
	}

	return out, nil
}

// SetLocationText keeps the text that a person typed in a location field of
// a deck. An empty text, or the text that the copies give, removes it.
func (m *Memory) SetLocationText(_ context.Context, p Person, deckID, key, text string) error {
	if err := checkIDs(p.ID, deckID); err != nil {
		return err
	}

	text, err := checkLocationText(text)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.person(p)

	var copies []Copy

	for _, c := range mp.copies {
		if c.DeckID == deckID {
			copies = append(copies, c)
		}
	}

	base, owner, ok := derivedText(copies, key)
	if !ok {
		return ErrNoField
	}

	if text == "" || text == base {
		delete(mp.locTexts[deckID], owner)

		if len(mp.locTexts[deckID]) == 0 {
			delete(mp.locTexts, deckID)
		}

		return nil
	}

	if mp.locTexts[deckID] == nil {
		if n := countLocTexts(mp); n >= MaxLocationTexts {
			return ErrTooManyFld
		}

		mp.locTexts[deckID] = map[string]LocOverride{}
	}

	mp.locTexts[deckID][owner] = LocOverride{Body: text, Base: base}

	return nil
}

func countLocTexts(mp *memPerson) int {
	n := 0
	for _, m := range mp.locTexts {
		n += len(m)
	}

	return n
}

// derivedText returns the text that the copies give for a location key, and
// the owner that keeps a typed text for it (location, or the ID of the copy
// of a clone). It is false for a key that the deck does not have.
func derivedText(copies []Copy, key string) (text, owner string, ok bool) {
	if !IsLocationKey(key) {
		return "", "", false
	}

	for _, l := range DeckLocations(copies, nil) {
		if l.Key == key {
			return l.Text, cmp.Or(l.CopyID, LocationKey), true
		}
	}

	return "", "", false
}

// memExportLocationTexts lists the manual location texts for the export.
func memExportLocationTexts(mp *memPerson) []ExportLocationText {
	out := []ExportLocationText{}

	for _, d := range slices.Sorted(mapsKeysOf(mp.locTexts)) {
		for _, k := range slices.Sorted(mapsKeysOf(mp.locTexts[d])) {
			o := mp.locTexts[d][k]
			out = append(out, ExportLocationText{DeckID: d, Field: k, Body: o.Body, Base: o.Base})
		}
	}

	return out
}

func mapsKeysOf[V any](m map[string]V) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}
