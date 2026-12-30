package tracking

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The limits of the copies of one person.
const (
	// MaxCopies is the most copies of one person.
	MaxCopies = 20000
	// MaxCopyHistory is the most history rows that the store keeps for a copy.
	MaxCopyHistory = 50
	// MaxSlot is the most characters of a slot.
	MaxSlot = 32
	// maxCopyAt is the latest time of a history row, in milliseconds (year 2100).
	maxCopyAt = 4102444800000
)

// The errors of a copy or a hash write that the limits refuse.
var (
	ErrBadHash     = errors.New("not a valid code hash")
	ErrBadCopy     = errors.New("not a valid copy")
	ErrTooManyCopy = errors.New("you have the most copies")
)

var copyStatuses = []string{"pending", "owned", "claimed", "invalid", "error", "clone"}

const deckCopyIDStart = "deck:"

// CopyRow is one entry of the history of a copy. At is in milliseconds.
type CopyRow struct {
	At     int64
	Slot   string
	Status string
}

// Copy is a copy of a deck in a place of a person (keyforge-amasser ADR 0002).
// An empty Hash, DeckID or Slot is not set.
type Copy struct {
	// ID is the hash of the scan code, or "deck:" and the deck ID.
	ID      string
	Hash    string
	DeckID  string
	Slot    string
	Status  string
	Clone   bool
	History []CopyRow
}

// ValidHash reports whether h is a code hash: 64 lower case hex digits.
func ValidHash(h string) bool {
	if len(h) != 64 {
		return false
	}

	for _, c := range h {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}

	return true
}

// ValidCopyID reports whether id is a code hash or "deck:" and a deck ID.
func ValidCopyID(id string) bool {
	if rest, ok := strings.CutPrefix(id, deckCopyIDStart); ok {
		return ValidID(rest)
	}

	return ValidHash(id)
}

func validSlot(s string) bool {
	if s == "" {
		return true
	}

	return utf8.RuneCountInString(s) <= MaxSlot && s == strings.TrimSpace(s) &&
		!strings.ContainsFunc(s, unicode.IsControl)
}

// checkCopy returns the stored form of a copy, or ErrBadCopy or ErrBadHash.
// The history is in time order, without repeats, at most MaxCopyHistory rows.
func checkCopy(c Copy) (Copy, error) {
	if !ValidCopyID(c.ID) {
		return Copy{}, ErrBadCopy
	}

	if c.Hash != "" && !ValidHash(c.Hash) {
		return Copy{}, ErrBadHash
	}

	// The ID of a scan copy is its hash.
	if ValidHash(c.ID) && c.Hash != "" && c.Hash != c.ID {
		return Copy{}, ErrBadCopy
	}

	if c.DeckID != "" && !ValidID(c.DeckID) {
		return Copy{}, ErrBadID
	}

	if !slices.Contains(copyStatuses, c.Status) || !validSlot(c.Slot) {
		return Copy{}, ErrBadCopy
	}

	for _, r := range c.History {
		if r.At < 0 || r.At > maxCopyAt || !validSlot(r.Slot) ||
			!slices.Contains(copyStatuses, r.Status) {
			return Copy{}, ErrBadCopy
		}
	}

	c.History = mergeHistory(nil, c.History)

	return c, nil
}

// mergeHistory returns the rows of a and b in time order without repeats,
// the newest MaxCopyHistory of them. Two devices can send the same row.
func mergeHistory(a, b []CopyRow) []CopyRow {
	rows := slices.Concat(a, b)
	slices.SortStableFunc(rows, func(x, y CopyRow) int {
		return cmp.Or(
			cmp.Compare(x.At, y.At),
			cmp.Compare(x.Slot, y.Slot),
			cmp.Compare(x.Status, y.Status),
		)
	})
	rows = slices.Compact(rows)

	if len(rows) > MaxCopyHistory {
		rows = rows[len(rows)-MaxCopyHistory:]
	}

	return rows
}
