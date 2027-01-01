package tracking

import (
	"context"
	"maps"
	"slices"
)

// locationsOf returns the location texts of the decks of deckIDs, or of all
// the decks with a text when deckIDs is nil. The caller holds the lock.
func locationsOf(mp *memPerson, deckIDs []string) map[string][]LocationText {
	out := map[string][]LocationText{}

	if deckIDs == nil {
		for d, texts := range mp.locTexts {
			out[d] = locationList(texts)
		}

		return out
	}

	for _, d := range deckIDs {
		out[d] = locationList(mp.locTexts[d])
	}

	return out
}

// Locations returns the location texts of a person on a list of decks. Each
// deck is in the map, with the field location first.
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
		out[d] = locationList(nil)
	}

	return out, nil
}

// setText keeps the text of a key of a deck; an empty text removes it. It
// reports false when a new text would pass MaxLocationTexts.
func (mp *memPerson) setText(deck, key, text string) bool {
	if text == "" {
		delete(mp.locTexts[deck], key)

		if len(mp.locTexts[deck]) == 0 {
			delete(mp.locTexts, deck)
		}

		return true
	}

	if _, have := mp.locTexts[deck][key]; !have && mp.countTexts() >= MaxLocationTexts {
		return false
	}

	if mp.locTexts[deck] == nil {
		mp.locTexts[deck] = map[string]string{}
	}

	mp.locTexts[deck][key] = text

	return true
}

func (mp *memPerson) countTexts() int {
	n := 0
	for _, m := range mp.locTexts {
		n += len(m)
	}

	return n
}

// clearText removes the text of a key of a deck if it is still text.
func (mp *memPerson) clearText(deck, key, text string) {
	if mp.locTexts[deck][key] == text {
		mp.setText(deck, key, "")
	}
}

// SetLocationText keeps the text that a person typed in a location field of a
// deck; an empty text removes it. A clone field must have a text already.
func (m *Memory) SetLocationText(_ context.Context, p Person, deckID, key, text string) error {
	if err := checkIDs(p.ID, deckID); err != nil {
		return err
	}

	if !IsLocationKey(key) {
		return ErrNoField
	}

	text, err := checkLocationText(text)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.person(p)

	if _, have := mp.locTexts[deckID][key]; key != LocationKey && !have {
		return ErrNoField
	}

	if !mp.setText(deckID, key, text) {
		return ErrTooManyFld
	}

	return nil
}

// WriteLocations sets the location texts of decks that the person has claimed.
// The outcome of each item is in the answer, in the order of items. A new
// text past MaxLocationTexts is LocationInvalid and the other items still
// write. gate is asked once, before a write (see Store.WriteLocations).
func (m *Memory) WriteLocations(
	_ context.Context,
	p Person,
	items []LocationItem,
	gate func() bool,
) ([]LocationOutcome, error) {
	if err := checkIDs(p.ID); err != nil {
		return nil, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.person(p)
	out := make([]LocationOutcome, len(items))
	writes := 0

	for i, it := range items {
		if _, _, ok := CheckLocationItem(it); !ok {
			out[i] = LocationInvalid
		} else if _, claimed := mp.mine[it.DeckID]; !claimed {
			out[i] = LocationUnknown
		} else {
			writes++
		}
	}

	if writes == 0 {
		return out, nil
	}

	if gate != nil && !gate() {
		return nil, ErrWriteLimit
	}

	for i, it := range items {
		if out[i] != "" {
			continue
		}

		key, text, _ := CheckLocationItem(it)

		switch {
		case !mp.setText(it.DeckID, key, text):
			out[i] = LocationInvalid
		case text == "":
			out[i] = LocationCleared
		default:
			out[i] = LocationWritten
		}
	}

	return out, nil
}

// LocationTexts returns a page of the location texts of a person, by deck ID:
// at most limit decks with a text, after the deck ID after.
func (m *Memory) LocationTexts(
	_ context.Context,
	userID, after string,
	limit int,
) ([]DeckTexts, error) {
	if err := checkIDs(userID); err != nil {
		return nil, err
	}

	if limit < 1 || (after != "" && !ValidID(after)) {
		return nil, ErrBadID
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.people[userID]
	if mp == nil {
		return []DeckTexts{}, nil
	}

	out := []DeckTexts{}

	for _, d := range slices.Sorted(maps.Keys(mp.locTexts)) {
		if d <= after || len(out) == limit {
			continue
		}

		out = append(out, deckTexts(d, mp.locTexts[d]))
	}

	return out, nil
}

// deckTexts makes the page entry of a deck from its texts by key.
func deckTexts(deck string, texts map[string]string) DeckTexts {
	dt := DeckTexts{DeckID: deck, Location: texts[LocationKey]}

	for _, l := range locationList(texts)[1:] {
		dt.Clones = append(dt.Clones, CloneText{Clone: CloneNumber(l.Key), Text: l.Text})
	}

	return dt
}

// memExportLocationTexts lists the location texts for the export.
func memExportLocationTexts(mp *memPerson) []ExportLocationText {
	out := []ExportLocationText{}

	for _, d := range slices.Sorted(maps.Keys(mp.locTexts)) {
		for _, k := range slices.Sorted(maps.Keys(mp.locTexts[d])) {
			out = append(out, ExportLocationText{DeckID: d, Field: k, Body: mp.locTexts[d][k]})
		}
	}

	return out
}

// memTexts is the textOps of a person in memory.
type memTexts struct{ mp *memPerson }

func (t memTexts) clear(deck, key, text string) error {
	t.mp.clearText(deck, key, text)

	return nil
}

func (t memTexts) set(deck, key, text string) error {
	t.mp.setText(deck, key, text)

	return nil
}

func (t memTexts) get(deck, key string) (string, error) {
	return t.mp.locTexts[deck][key], nil
}

func (t memTexts) mainSlots(deck, exceptID string) ([]Copy, error) {
	var out []Copy

	for id, c := range t.mp.copies {
		if id != exceptID && c.DeckID == deck && !c.Clone && c.Slot != "" {
			out = append(out, c)
		}
	}

	return out, nil
}

// freeOrdinal returns the smallest clone ordinal of a deck that no other copy
// holds and no text has, or 0 if all MaxClones are taken.
func (t memTexts) freeOrdinal(deck, copyID string) (int, error) {
	used := map[int]bool{}

	for id, o := range t.mp.copies {
		if id != copyID && o.DeckID == deck && o.CloneN > 0 {
			used[o.CloneN] = true
		}
	}

	for n := 1; n <= MaxClones; n++ {
		if _, has := t.mp.locTexts[deck][CloneKey(n)]; !used[n] && !has {
			return n, nil
		}
	}

	return 0, nil
}
