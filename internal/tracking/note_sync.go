package tracking

// The sync of the notes with Master Vault (docs/plans/mv-record-sync.md): the
// note of kf.c is the hub. The extension already copies it to and from Decks of
// KeyForge, so a note that MV gave kf.c goes on to DoK by that path.

// NoteItem is the note that Master Vault has on a deck. An empty Note is a deck
// that the extension read and that has no note.
type NoteItem struct {
	DeckID string
	Note   string
}

// NoteOutcome is the result for an item, and the note of kf.c after the sync
// (for RecordPush and RecordKept). The results are those of the records.
type NoteOutcome struct {
	Result RecordResult
	Note   string
}

// notePlan is the answer for a note request and what to write for it.
type notePlan struct {
	out    []NoteOutcome
	acts   []recordAct
	notes  []string
	writes int
}

// planNotes decides each item in order, as planRecords does: claimed is the
// decks that the person has claimed and cur the notes of kf.c on those decks.
func planNotes(
	mode string,
	items []NoteItem,
	claimed map[string]bool,
	cur map[string]string,
) notePlan {
	p := notePlan{
		out:   make([]NoteOutcome, len(items)),
		acts:  make([]recordAct, len(items)),
		notes: make([]string, len(items)),
	}

	for i, it := range items {
		note, err := CheckNote(it.Note)

		switch {
		case err != nil || !ValidID(it.DeckID):
			p.out[i].Result = RecordInvalid

			continue
		case !claimed[it.DeckID]:
			p.out[i].Result = RecordUnknown

			continue
		}

		kf := cur[it.DeckID]
		res, act := decideSync(mode, kf == note, kf == "", note == "")
		p.out[i].Result, p.acts[i], p.notes[i] = res, act, note

		switch act {
		case actStore:
			cur[it.DeckID] = note
			p.writes++
		case actClear:
			delete(cur, it.DeckID)

			p.writes++
		case actNone:
			if res == RecordPush || res == RecordKept {
				p.out[i].Note = kf
			}
		}
	}

	return p
}
