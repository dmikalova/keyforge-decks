package tracking

import (
	"context"
	"maps"
	"slices"
	"time"
)

// SyncSettings returns the conflict settings of a person, or the defaults.
func (m *Memory) SyncSettings(_ context.Context, userID string) (SyncSettings, error) {
	if err := checkIDs(userID); err != nil {
		return SyncSettings{}, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if mp := m.people[userID]; mp != nil && mp.sync != nil {
		return *mp.sync, nil
	}

	return DefaultSync(), nil
}

// SetSyncSettings changes the conflict settings that the patch names.
func (m *Memory) SetSyncSettings(_ context.Context, p Person, patch SyncPatch) error {
	if err := checkIDs(p.ID); err != nil {
		return err
	}

	if err := patch.check(); err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.person(p)

	cur := DefaultSync()
	if mp.sync != nil {
		cur = *mp.sync
	}

	if patch.ConflictMode != nil {
		cur.ConflictMode = *patch.ConflictMode
	}

	if patch.SyncNotes != nil {
		cur.SyncNotes = *patch.SyncNotes
	}

	mp.sync = &cur

	return nil
}

// SyncRecords syncs the numbers of a source with the records of kf.c by the
// setting of the person (planRecords). The outcome of each item is in the
// answer, in order.
func (m *Memory) SyncRecords(
	_ context.Context,
	p Person,
	items []RecordItem,
	gate func() bool,
) ([]RecordOutcome, error) {
	if err := checkIDs(p.ID); err != nil {
		return nil, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.person(p)

	mode := SyncKeep
	if mp.sync != nil {
		mode = mp.sync.ConflictMode
	}

	claimed, cur := map[string]bool{}, map[string][2]int{}

	for _, it := range items {
		if _, ok := mp.mine[it.DeckID]; ok {
			claimed[it.DeckID] = true
		}

		if r, ok := mp.records[it.DeckID]; ok {
			cur[it.DeckID] = [2]int{r.Wins, r.Losses}
		}
	}

	plan, err := planRecords(mode, items, claimed, cur, func() (int, error) {
		return len(mp.records), nil
	})
	if err != nil {
		return nil, err
	}

	if plan.writes == 0 {
		return plan.out, nil
	}

	if gate != nil && !gate() {
		return nil, ErrWriteLimit
	}

	for i, it := range items {
		switch plan.acts[i] {
		case actStore:
			mp.records[it.DeckID] = Record{
				DeckID: it.DeckID, Wins: it.Wins, Losses: it.Losses, Source: it.Source,
				Updated: time.Now().UTC(),
			}
		case actClear:
			delete(mp.records, it.DeckID)
		case actNone:
		}
	}

	return plan.out, nil
}

// DecksRecords returns the casual records of a person on a list of decks, by
// deck. A deck without a record is not in the map.
func (m *Memory) DecksRecords(
	_ context.Context,
	userID string,
	deckIDs []string,
) (map[string]Record, error) {
	if err := checkIDs(append([]string{userID}, deckIDs...)...); err != nil {
		return nil, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	out := map[string]Record{}

	if mp := m.people[userID]; mp != nil {
		for _, d := range deckIDs {
			if r, ok := mp.records[d]; ok {
				out[d] = r
			}
		}
	}

	return out, nil
}

// Records returns a page of the records of a person: at most limit records
// with a deck ID after the given one ("" for the first page), in deck ID order.
func (m *Memory) Records(_ context.Context, userID, after string, limit int) ([]Record, error) {
	if err := checkIDs(userID); err != nil {
		return nil, err
	}

	if limit < 1 || (after != "" && !ValidID(after)) {
		return nil, ErrBadID
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	out := []Record{}

	mp := m.people[userID]
	if mp == nil {
		return out, nil
	}

	for _, d := range slices.Sorted(maps.Keys(mp.records)) {
		if d > after && len(out) < limit {
			out = append(out, mp.records[d])
		}
	}

	return out, nil
}

// memExportRecords lists the records and the settings for the export.
func memExportRecords(mp *memPerson) ([]ExportRecord, *SyncSettings) {
	out := []ExportRecord{}

	for _, d := range slices.Sorted(maps.Keys(mp.records)) {
		r := mp.records[d]
		out = append(out, ExportRecord{
			DeckID: d, Wins: r.Wins, Losses: r.Losses, Source: r.Source, UpdatedAt: r.Updated,
		})
	}

	var sync *SyncSettings

	if mp.sync != nil {
		v := *mp.sync
		sync = &v
	}

	return out, sync
}

// SyncNotes syncs the notes that a source has with the notes of kf.c by the
// setting of the person (planNotes). It returns ErrNotesOff while the person
// has not turned on the sync of the MV notes.
func (m *Memory) SyncNotes(
	_ context.Context,
	p Person,
	items []NoteItem,
	gate func() bool,
) ([]NoteOutcome, error) {
	if err := checkIDs(p.ID); err != nil {
		return nil, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	set := DefaultSync()
	if mp := m.people[p.ID]; mp != nil && mp.sync != nil {
		set = *mp.sync
	}

	if !set.SyncNotes {
		return nil, ErrNotesOff
	}

	mp := m.person(p)
	claimed, cur := map[string]bool{}, map[string]string{}

	for _, it := range items {
		if _, ok := mp.mine[it.DeckID]; ok {
			claimed[it.DeckID] = true
		}

		if n, ok := mp.notes[it.DeckID]; ok {
			cur[it.DeckID] = n
		}
	}

	plan := planNotes(set.ConflictMode, items, claimed, cur)
	if plan.writes == 0 {
		return plan.out, nil
	}

	if gate != nil && !gate() {
		return nil, ErrWriteLimit
	}

	for i, it := range items {
		switch plan.acts[i] {
		case actStore:
			mp.notes[it.DeckID] = plan.notes[i]
		case actClear:
			delete(mp.notes, it.DeckID)
		case actNone:
		}
	}

	return plan.out, nil
}
