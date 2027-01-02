// Package tracking keeps the deck data of each person: the decks that they
// marked as theirs, their private notes and tags, and their sharing setting.
// The rows are in the keyforge_decks schema, which only this service uses.
// The site reads them for each request and keeps none of them in memory, so
// they do not take the memory of the deck index.
//
// Anyone can mark any deck as theirs. The site does not check it. A mark
// keeps its source: the site, or a sync from Master Vault (the Amasser
// extension). When the person turns on deletes in the extension, a sync
// removes the mark of a deck that left Master Vault, whatever its source.
package tracking

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/query"
	"github.com/google/uuid"
)

// The limits of the data of one person.
const (
	// MaxNote is the most characters of one note.
	MaxNote = 5000
	// MaxTagLen is the most characters of one tag.
	MaxTagLen = 32
	// MaxDeckTags is the most tags on one deck.
	MaxDeckTags = 20
	// MaxTags is the most different tags of one person.
	MaxTags = 200
	// MaxMine is the most decks that one person can mark as theirs.
	MaxMine = 20000
	// maxName is the most characters of a display name that the store keeps.
	maxName = 100
)

// The errors of a write that the limits refuse.
var (
	ErrBadTag = errors.New(
		"a tag has letters, digits, emoji, - and _ only, and at most 32 characters",
	)
	ErrLongNote   = errors.New("a note has at most 5,000 characters")
	ErrDeckTags   = errors.New("a deck has at most 20 tags")
	ErrTooManyTag = errors.New("you have the most tags: remove a tag from all its decks first")
	ErrTooMany    = errors.New("you marked the most decks")
	ErrBadID      = errors.New("not a valid ID")
	// ErrNoUsername refuses to share the decks of a person without a user
	// name: the profile URL and the user: term use the user name.
	ErrNoUsername = errors.New("set a user name on your account first")
)

// Person is the signed-in person of a write. The store keeps the name and
// the user name for the public profile and the owner badge.
type Person struct {
	ID       string
	Name     string
	Username string
	// Avatar is the JSON of the login avatar (client.Avatar), or empty.
	Avatar string
}

// Deck is the data of one person on one deck.
type Deck struct {
	Mine bool
	Note string
	Tags []string
}

// Tag is one tag of a person, with the number of decks that have it.
type Tag struct {
	Name  string
	Decks int
}

// Owner is a person who marked a deck as theirs and shares their decks.
type Owner struct {
	ID       string
	Name     string
	Username string
	// Avatar is the JSON of the login avatar, or empty.
	Avatar string
}

// Profile is the public part of a person.
type Profile struct {
	Name     string
	Username string
	Share    bool
	// Decks is the number of decks that the person marked as theirs.
	Decks int
}

// Store keeps the deck data of each person.
type Store interface {
	// Deck returns the data of a person on a deck.
	Deck(ctx context.Context, userID, deckID string) (Deck, error)
	// Decks returns the marks, notes and tags of a person on a list of decks.
	// A deck without a mark, a note or a tag is not in the map.
	Decks(ctx context.Context, userID string, deckIDs []string) (map[string]Deck, error)
	// SetMine marks a deck as the person's, or removes the mark.
	SetMine(ctx context.Context, p Person, deckID string, mine bool) error
	// SetNote keeps the note of a person on a deck. An empty note removes it.
	SetNote(ctx context.Context, p Person, deckID, note string) error
	// AddTag adds a tag that the person typed to a deck. The typed form is the
	// label of the tag on all its decks.
	AddTag(ctx context.Context, p Person, deckID, tag string) error
	// PickTag adds a tag that the person picked from their list (a chip) to
	// a deck. Unlike AddTag it keeps the label that the store has for the key.
	PickTag(ctx context.Context, p Person, deckID, tag string) error
	// RemoveTag removes a tag of a person from a deck.
	RemoveTag(ctx context.Context, userID, deckID, tag string) error
	// RenameTag gives a tag of a person a new name on all its decks. A deck
	// that has both names keeps one.
	RenameTag(ctx context.Context, userID, tag, to string) error
	// DeleteTag removes a tag of a person from all its decks.
	DeleteTag(ctx context.Context, userID, tag string) error
	// ListOrder returns the keys of a list (OrderTag or OrderField) in the order
	// of the person, or nil. SetListOrder keeps that order.
	ListOrder(ctx context.Context, userID, kind string) ([]string, error)
	SetListOrder(ctx context.Context, p Person, kind string, keys []string) error
	// Tags returns the tags of a person by name.
	Tags(ctx context.Context, userID string) ([]Tag, error)
	// Match returns the IDs of the decks that a user term of a query
	// matches for a person.
	Match(ctx context.Context, userID string, t deckindex.UserTerm) ([]string, error)
	// Owners returns up to limit people who marked a deck as theirs and
	// share their decks, the first mark first, and the number of all of them.
	Owners(ctx context.Context, deckID string, limit int) ([]Owner, int, error)
	// Profile returns the public part of a person. ok is false for a person
	// without data.
	Profile(ctx context.Context, userID string) (p Profile, ok bool, err error)
	// SetShare turns the sharing of the person's decks on or off.
	// It returns ErrNoUsername to share without a user name.
	SetShare(ctx context.Context, p Person, share bool) error
	// KeepPerson keeps the newest name and user name of a person who has
	// data. It adds no row for a person without data.
	KeepPerson(ctx context.Context, p Person) error
	// Shared returns the ID and the profile of the person with a user name
	// who shares their decks. ok is false if no such person shares.
	Shared(ctx context.Context, username string) (userID string, p Profile, ok bool, err error)
	// AddMarks marks decks as the person's, with a source that is not the
	// site. A deck that the person marked keeps its mark and its source. It
	// returns ErrTooMany, and adds no mark, if the marks pass MaxMine.
	AddMarks(ctx context.Context, p Person, deckIDs []string, source string) error
	// RemoveMarks removes the marks of a person on the decks, whatever
	// their source.
	RemoveMarks(ctx context.Context, userID string, deckIDs []string) error
	// SetDecks sets the note and all the tags of a person on each deck. It
	// returns ErrTooManyTag, and changes nothing, if the tags pass MaxTags.
	SetDecks(ctx context.Context, p Person, edits []Edit) error
	// AmasserSettings returns the settings of the Amasser extension of a
	// person, or nil.
	AmasserSettings(ctx context.Context, userID string) ([]byte, error)
	// SetAmasserSettings keeps the settings of the Amasser extension of a
	// person: a JSON object of at most MaxSettings bytes.
	SetAmasserSettings(ctx context.Context, p Person, data []byte) error
	// AddAliasUses adds the uses of the old query spellings (keyforge-data
	// ADR 0015) on a day to the daily counts.
	AddAliasUses(ctx context.Context, day time.Time, uses map[string]int) error
	// Fields returns the custom deck fields of a person by name.
	Fields(ctx context.Context, userID string) ([]Field, error)
	// AddField adds a custom deck field of a person: KindNumber or
	// KindText. It returns ErrTooManyFld past MaxFields.
	AddField(ctx context.Context, p Person, name, kind string) error
	// RenameField gives a custom field of a person a new name. Its values
	// keep their decks.
	RenameField(ctx context.Context, userID, name, to string) error
	// SetFieldKind gives a custom field a new kind (KindText or KindNumber). It
	// returns ErrFieldConvert, and changes nothing, if a text value is not a
	// whole number.
	SetFieldKind(ctx context.Context, userID, name, kind string) error
	// DeleteField removes a custom field of a person and all its values.
	DeleteField(ctx context.Context, userID, name string) error
	// DeckFields returns each custom field of a person with its value on a
	// deck, by name.
	DeckFields(ctx context.Context, userID, deckID string) ([]FieldValue, error)
	// DecksFields returns the set custom field values of a person on a list
	// of decks, by deck. A deck without a value is not in the map.
	DecksFields(
		ctx context.Context,
		userID string,
		deckIDs []string,
	) (map[string][]FieldValue, error)
	// SetFieldValue keeps the value of a custom field of a person on a
	// deck. An empty value removes it.
	SetFieldValue(ctx context.Context, p Person, deckID, name, value string) error
	// DeckOfHash returns the deck of the copy of a person that has a scan code
	// hash. It reads the copies of that person only.
	DeckOfHash(ctx context.Context, userID, hash string) (deckID string, ok bool, err error)
	// Copies returns at most limit copies of a person with a copy ID after the
	// given one ("" for the first page), in copy ID order.
	Copies(ctx context.Context, userID, after string, limit int) ([]Copy, error)
	// SetCopy keeps a copy of a person. It adds the history rows that the
	// store does not have.
	SetCopy(ctx context.Context, p Person, c Copy) error
	// DeleteCopy removes a copy of a person. A copy that is not there is no error.
	DeleteCopy(ctx context.Context, userID, copyID string) error
	// Prefs returns the deck page settings of a person, or the default.
	Prefs(ctx context.Context, userID string) (ViewPrefs, error)
	// SetPref shows or hides one built-in field of the deck page (PrefNotes,
	// PrefTags, PrefRecord or PrefLocation). It writes that setting only, so
	// two changes at once both stay. It returns ErrNoPref for another name.
	SetPref(ctx context.Context, p Person, name string, show bool) error
	// SetLocationLabel gives the Location field a name. An empty name is the
	// default. It writes that setting only.
	SetLocationLabel(ctx context.Context, p Person, label string) error
	// SetRecordLabel gives the win rate field a name. An empty name is the
	// default. It writes that setting only.
	SetRecordLabel(ctx context.Context, p Person, label string) error
	// Locations returns the location texts of a person on a list of decks, by
	// deck: the field location first, then a field for each clone that has a
	// text. Each deck is in the map.
	Locations(
		ctx context.Context,
		userID string,
		deckIDs []string,
	) (map[string][]LocationText, error)
	// SetLocationText keeps the text that a person typed in a location field
	// of a deck. An empty text removes it. ErrNoField is for a clone key
	// without a text.
	SetLocationText(ctx context.Context, p Person, deckID, key, text string) error
	// WriteLocations sets the location texts of decks that the person has
	// claimed (a mark), for the import of the extension: one outcome for each
	// item, in order. A deck that is not claimed is LocationUnknown and gets
	// no text. A new text past MaxLocationTexts is LocationInvalid; the other
	// items still write. gate, if not nil, is asked once when at least one item
	// would write, before any write: false is ErrWriteLimit and nothing is
	// written. A request that only finds unknown decks never asks it.
	WriteLocations(
		ctx context.Context,
		p Person,
		items []LocationItem,
		gate func() bool,
	) ([]LocationOutcome, error)
	// LocationTexts returns a page of the location texts of a person: at most
	// limit decks with a text, in deck ID order, after the deck ID after.
	LocationTexts(ctx context.Context, userID, after string, limit int) ([]DeckTexts, error)
	// SyncSettings returns the conflict settings of a person (mv, kfc or keep
	// for the scores and for the notes), or the defaults (keep).
	SyncSettings(ctx context.Context, userID string) (SyncSettings, error)
	// SetSyncSettings changes the settings that the patch names. It returns
	// ErrSyncMode for another value.
	SetSyncSettings(ctx context.Context, p Person, patch SyncPatch) error
	// SyncRecords syncs the casual wins and losses that a source has with the
	// records of the person by their setting: one outcome for each item, in
	// order (docs/plans/mv-record-sync.md). A deck that is not claimed is
	// RecordUnknown. gate, if not nil, is asked once when at least one item
	// writes, before any write: false is ErrWriteLimit and nothing is written.
	SyncRecords(
		ctx context.Context,
		p Person,
		items []RecordItem,
		gate func() bool,
	) ([]RecordOutcome, error)
	// SyncNotes syncs the notes that Master Vault has with the notes of the
	// person by their conflict mode, as SyncRecords does for the records. It
	// returns ErrNotesOff, and writes nothing, while the person has not turned
	// on the sync of the MV notes. A note that is empty is a deck without one.
	SyncNotes(
		ctx context.Context,
		p Person,
		items []NoteItem,
		gate func() bool,
	) ([]NoteOutcome, error)
	// DecksRecords returns the casual records of a person on a list of decks,
	// by deck. A deck without a record is not in the map (the map is never nil).
	DecksRecords(ctx context.Context, userID string, deckIDs []string) (map[string]Record, error)
	// Records returns a page of the records of a person: at most limit, in deck
	// ID order, after the deck ID after ("" for the first page).
	Records(ctx context.Context, userID, after string, limit int) ([]Record, error)
	// Export returns all the data of a person.
	Export(ctx context.Context, userID string) (Export, error)
	// Delete removes all the data of a person.
	Delete(ctx context.Context, userID string) error
}

// TagLabel returns the label of a tag: the text as typed, without the
// whitespace at both ends, with a dash for each run of spaces inside (a tag
// is one word in a query). A tag has the characters of a detail name, such
// as emoji, and dashes. It returns ErrBadTag for an empty or long tag, or for
// a tag with another character.
//
// Two tags that differ only by case are one tag. The store keeps its key
// (TagKey) for the match and the unique key, and the label for the display.
// The label of a tag is the form that the person typed last: adding or
// renaming a tag with another case changes the label on all its decks.
func TagLabel(tag string) (string, error) {
	t := strings.Join(strings.Fields(tag), "-")
	if t == "" || utf8.RuneCountInString(t) > MaxTagLen {
		return "", ErrBadTag
	}

	for _, r := range t {
		if !query.NameRune(r) && r != '-' {
			return "", ErrBadTag
		}
	}

	return t, nil
}

// TagKey returns the key of a tag label: the lower case form. The search and
// the unique key of a tag use it.
func TagKey(label string) string { return strings.ToLower(label) }

// NormalizeTag returns the key of a tag (TagKey of TagLabel), or ErrBadTag.
func NormalizeTag(tag string) (string, error) {
	l, err := TagLabel(tag)
	if err != nil {
		return "", err
	}

	return TagKey(l), nil
}

// sortTags sorts tag labels by key, then by label.
func sortTags(tags []string) {
	slices.SortFunc(tags, func(a, b string) int {
		return cmp.Or(cmp.Compare(TagKey(a), TagKey(b)), cmp.Compare(a, b))
	})
}

// CheckNote returns the stored form of a note: without the spaces at the
// ends, and without a control character other than a new line, a return and a
// tab (Postgres cannot store a NUL, and a pasted note can have a form feed or
// an escape). It returns ErrLongNote for a long note. It never refuses a note
// for its characters, so one note cannot fail a batch.
func CheckNote(note string) (string, error) {
	n := strings.TrimSpace(strings.Map(func(r rune) rune {
		if badNoteRune(r) {
			return -1
		}

		return r
	}, note))
	if utf8.RuneCountInString(n) > MaxNote {
		return "", ErrLongNote
	}

	return n, nil
}

func badNoteRune(r rune) bool {
	return (r < ' ' && r != '\n' && r != '\r' && r != '\t') || r == 0x7f
}

// ValidID reports whether an ID is a UUID: a person ID or a deck ID.
func ValidID(id string) bool {
	_, err := uuid.Parse(id)

	return err == nil && len(id) == 36
}

// name returns the display name that the store keeps.
func name(n string) string {
	n = strings.TrimSpace(n)
	if utf8.RuneCountInString(n) <= maxName {
		return n
	}

	return string([]rune(n)[:maxName])
}

// checkIDs returns ErrBadID if an ID is not a UUID.
func checkIDs(ids ...string) error {
	for _, id := range ids {
		if !ValidID(id) {
			return ErrBadID
		}
	}

	return nil
}

// noteMatch reports whether a note has the text of a note: term, in any case.
func noteMatch(note, text string) bool {
	return strings.Contains(strings.ToLower(note), strings.ToLower(strings.TrimSpace(text)))
}
