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
	// MaxLocationTexts is the most location texts that one person types.
	MaxLocationTexts = 20000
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
	ID     string
	Hash   string
	DeckID string
	Slot   string
	Status string
	Clone  bool
	// Box and Pos are the box and the position of the slot that the extension
	// computed. A copy with a slot and a Box is tracked in the taken slots. An
	// empty Box is not tracked.
	Box string
	Pos int
	// Created orders the copies by the time that the site first saw them. It
	// is set by the store, and never trimmed as the history is. A write ignores
	// the value that the caller gives.
	Created int64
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

// MaxCopiesPage is the most copies that one read gives.
const MaxCopiesPage = 500

// validLowerID reports whether id is a deck ID in lower case, the form that
// both stores keep.
func validLowerID(id string) bool { return ValidID(id) && id == strings.ToLower(id) }

// ValidCopyID reports whether id is a code hash or "deck:" and a deck ID.
func ValidCopyID(id string) bool {
	if rest, ok := strings.CutPrefix(id, deckCopyIDStart); ok {
		return validLowerID(rest)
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

	if c.DeckID != "" && !validLowerID(c.DeckID) {
		return Copy{}, ErrBadID
	}

	if !slices.Contains(copyStatuses, c.Status) || !validSlot(c.Slot) {
		return Copy{}, ErrBadCopy
	}

	// A copy without a slot is not on a position.
	if c.Slot == "" {
		c.Box, c.Pos = "", 0
	}

	if c.Box != "" && (!validBox(c.Box) || c.Pos < 0 || c.Pos > MaxPos) {
		return Copy{}, ErrBadCopy
	}

	if c.Box == "" {
		c.Pos = 0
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

// mergeHistory returns the rows of a and then b in time order without
// repeats, the newest MaxCopyHistory of them. Rows of one millisecond stay in
// the order in which the store got them. Two devices can send the same row.
func mergeHistory(a, b []CopyRow) []CopyRow {
	seen := map[CopyRow]bool{}
	rows := make([]CopyRow, 0, len(a)+len(b))

	for _, r := range slices.Concat(a, b) {
		if !seen[r] {
			seen[r] = true
			rows = append(rows, r)
		}
	}

	slices.SortStableFunc(rows, func(x, y CopyRow) int { return cmp.Compare(x.At, y.At) })

	if len(rows) > MaxCopyHistory {
		rows = rows[len(rows)-MaxCopyHistory:]
	}

	return rows
}
