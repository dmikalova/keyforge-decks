package tracking

import (
	"errors"
	"time"
)

// The casual record of a deck (docs/plans/mv-record-sync.md): the wins and
// losses that Master Vault (MV) has, synced two ways with a conflict setting.
// 0 wins and 0 losses is no record. The total and the rate are computed.

// SourceMV is the source of numbers that the extension read from Master Vault.
const SourceMV = "mv"

const (
	// MaxRecordCount is the most wins, and the most losses, of a record.
	MaxRecordCount = 1_000_000
	// MaxRecords is the most records of one person.
	MaxRecords = MaxMine
)

// The conflict settings: what a sync does when MV and kf.c have different values.
const (
	// SyncMV is MV authoritative: what MV has replaces kf.c.
	SyncMV = "mv"
	// SyncKfc is kf.c authoritative: what kf.c has is written to MV, and MV
	// only fills what kf.c lacks.
	SyncKfc = "kfc"
	// SyncKeep is no overwrites: a side with nothing gets the value of the other.
	SyncKeep = "keep"
)

// ErrSyncMode is a conflict setting that is not mv, kfc or keep.
var ErrSyncMode = errors.New("a sync setting is mv, kfc or keep")

// ErrNotesOff is a note sync of a person who did not turn on Sync MV notes.
var ErrNotesOff = errors.New("the sync of the MV notes is off")

// SyncSettings is what the extension gets: what a sync does when MV and kf.c
// differ (ConflictMode, for the scores and the notes), and whether it syncs the
// MV notes at all (SyncNotes, off by default: it costs one MV call for each deck).
type SyncSettings struct {
	ConflictMode string `json:"conflictMode"`
	SyncNotes    bool   `json:"syncNotes"`
}

// DefaultSync is the setting of a person who has not set one: no overwrites.
func DefaultSync() SyncSettings { return SyncSettings{ConflictMode: SyncKeep} }

// SyncPatch is a change of the settings: a nil field stays as it is.
type SyncPatch struct {
	ConflictMode *string
	SyncNotes    *bool
}

// CheckSyncMode returns ErrSyncMode for a value that is not a conflict setting.
func CheckSyncMode(mode string) error {
	if mode != SyncMV && mode != SyncKfc && mode != SyncKeep {
		return ErrSyncMode
	}

	return nil
}

func (p SyncPatch) check() error {
	if p.ConflictMode != nil {
		return CheckSyncMode(*p.ConflictMode)
	}

	return nil
}

// Record is the casual wins and losses of a person on a deck.
type Record struct {
	DeckID  string
	Wins    int
	Losses  int
	Source  string
	Updated time.Time
}

// Total is the games of the record.
func (r Record) Total() int { return r.Wins + r.Losses }

// RecordItem is the numbers that a source has for a deck.
type RecordItem struct {
	DeckID string
	Source string
	Wins   int
	Losses int
}

// RecordResult is what a sync did with one item.
type RecordResult string

// The results of SyncRecords, one for each item.
const (
	// RecordOK is numbers that kf.c took.
	RecordOK RecordResult = "ok"
	// RecordSame is numbers that both sides already had.
	RecordSame RecordResult = "same"
	// RecordPush is numbers of kf.c that the extension writes to MV.
	RecordPush RecordResult = "push"
	// RecordKept is two different numbers that the setting keeps.
	RecordKept RecordResult = "kept"
	// RecordUnknown is a deck that the person has not claimed.
	RecordUnknown RecordResult = "unknown"
	// RecordInvalid is an item that is not valid, or one past MaxRecords.
	RecordInvalid RecordResult = "invalid"
)

// RecordOutcome is the result for an item, and the numbers of kf.c after the
// sync (for RecordPush and RecordKept).
type RecordOutcome struct {
	Result RecordResult
	Wins   int
	Losses int
}

// CheckRecordItem reports whether an item is valid: a deck ID, the source mv,
// and wins and losses from 0 to MaxRecordCount.
func CheckRecordItem(it RecordItem) bool {
	return ValidID(it.DeckID) && it.Source == SourceMV &&
		it.Wins >= 0 && it.Wins <= MaxRecordCount &&
		it.Losses >= 0 && it.Losses <= MaxRecordCount
}

type recordAct int

const (
	actNone recordAct = iota
	actStore
	actClear
)

// decideRecord is the rule of the sync for one item: kf is the numbers of
// kf.c (0, 0 without a record) and mv the numbers sent.
func decideRecord(mode string, kfWins, kfLosses, mvWins, mvLosses int) (RecordResult, recordAct) {
	return decideSync(mode, kfWins == mvWins && kfLosses == mvLosses,
		kfWins == 0 && kfLosses == 0, mvWins == 0 && mvLosses == 0)
}

// decideSync is the rule of the design note for any value: equal says that the
// two sides have the same value, and a blank side has nothing.
func decideSync(mode string, equal, kfBlank, mvBlank bool) (RecordResult, recordAct) {
	switch {
	case equal:
		return RecordSame, actNone
	case kfBlank:
		return RecordOK, actStore
	case mode == SyncMV && mvBlank:
		return RecordOK, actClear
	case mode == SyncMV:
		return RecordOK, actStore
	case mode == SyncKfc || mvBlank:
		return RecordPush, actNone
	default:
		return RecordKept, actNone
	}
}

// recordPlan is the answer for a request and what to write for it.
type recordPlan struct {
	out    []RecordOutcome
	acts   []recordAct
	writes int
}

// planRecords decides each item in order. claimed is the decks that the
// person has claimed, cur the numbers of kf.c of those decks with a record, and
// total counts the records of the person (asked at most once, when a new
// record needs room). The items run one after the other, so a deck that is in
// the request twice is decided against the first.
func planRecords(
	mode string,
	items []RecordItem,
	claimed map[string]bool,
	cur map[string][2]int,
	total func() (int, error),
) (recordPlan, error) {
	p := recordPlan{out: make([]RecordOutcome, len(items)), acts: make([]recordAct, len(items))}
	count := -1

	for i, it := range items {
		switch {
		case !CheckRecordItem(it):
			p.out[i].Result = RecordInvalid

			continue
		case !claimed[it.DeckID]:
			p.out[i].Result = RecordUnknown

			continue
		}

		have, has := cur[it.DeckID]
		res, act := decideRecord(mode, have[0], have[1], it.Wins, it.Losses)

		if act == actStore && !has {
			if count < 0 {
				n, err := total()
				if err != nil {
					return recordPlan{}, err
				}

				count = n
			}

			if count >= MaxRecords {
				p.out[i].Result = RecordInvalid

				continue
			}

			count++
		}

		if act == actClear && count > 0 {
			count--
		}

		p.out[i].Result, p.acts[i] = res, act

		switch act {
		case actStore:
			cur[it.DeckID] = [2]int{it.Wins, it.Losses}
			p.writes++
		case actClear:
			delete(cur, it.DeckID)

			p.writes++
		case actNone:
			if res == RecordPush || res == RecordKept {
				p.out[i].Wins, p.out[i].Losses = have[0], have[1]
			}
		}
	}

	return p, nil
}
