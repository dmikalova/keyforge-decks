package tracking

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxLocationLabel is the most characters of the name of the Location field.
const MaxLocationLabel = 32

// DefaultLocationLabel is the name of the Location field until the person
// renames it.
const DefaultLocationLabel = "Location"

// DefaultRecordLabel is the name of the win rate field until the person
// gives it another.
const DefaultRecordLabel = "Win rate"

// ErrBadLabel is a name of the Location field that is empty, long or has a
// control character.
var ErrBadLabel = errors.New("the name of the field has 1 to 32 characters")

// ErrNoPref is a setting that is not a built-in field of the deck page.
var ErrNoPref = errors.New("not a field of the deck page")

// prefColumn is the column of a built-in field. It is a fixed list: a name
// from a request never goes into a statement.
func prefColumn(name string) (string, bool) {
	switch name {
	case PrefMine:
		return "mine", true
	case PrefDetails:
		return "details", true
	case PrefNotes:
		return "notes", true
	case PrefTags:
		return "tags", true
	case PrefRecord:
		return "record", true
	case PrefLocation:
		return "location", true
	}

	return "", false
}

// The built-in fields of a deck page that a person can show or hide.
const (
	PrefMine     = "mine"
	PrefNotes    = "notes"
	PrefRecord   = "record"
	PrefLocation = "location"
	PrefTags     = "tags"
	PrefDetails  = "details"
)

// ViewPrefs is which built-in fields the deck page of a person shows, and
// the name of the Location field. The zero value is not the default: use
// DefaultPrefs.
type ViewPrefs struct {
	Mine          bool // the Mine button and the star of a tile
	Notes         bool
	Record        bool // wins, losses and rate
	Location      bool
	Tags          bool
	Details       bool // the custom details
	LocationLabel string
	RecordLabel   string
}

// DefaultPrefs shows the Mine button, the notes, the tags and the details,
// and hides the record and the location.
func DefaultPrefs() ViewPrefs {
	return ViewPrefs{
		Mine: true, Notes: true, Tags: true, Details: true, LocationLabel: DefaultLocationLabel,
		RecordLabel: DefaultRecordLabel,
	}
}

// Set returns p with the built-in field name shown or hidden. It returns
// false for a name that is not a built-in field.
func (p ViewPrefs) Set(name string, show bool) (ViewPrefs, bool) {
	switch name {
	case PrefMine:
		p.Mine = show
	case PrefDetails:
		p.Details = show
	case PrefNotes:
		p.Notes = show
	case PrefTags:
		p.Tags = show
	case PrefRecord:
		p.Record = show
	case PrefLocation:
		p.Location = show
	default:
		return p, false
	}

	return p, true
}

// Shown reports whether the built-in field name is shown.
func (p ViewPrefs) Shown(name string) bool {
	switch name {
	case PrefMine:
		return p.Mine
	case PrefDetails:
		return p.Details
	case PrefNotes:
		return p.Notes
	case PrefTags:
		return p.Tags
	case PrefRecord:
		return p.Record
	case PrefLocation:
		return p.Location
	}

	return false
}

// CheckLabel returns the name of the Location field to keep: trimmed, one
// line, 1 to MaxLocationLabel characters. An empty name goes back to the
// default.
func CheckLabel(label string) (string, error) { return checkLabel(label, DefaultLocationLabel) }

// CheckRecordLabel is CheckLabel for the win rate field.
func CheckRecordLabel(label string) (string, error) { return checkLabel(label, DefaultRecordLabel) }

func checkLabel(label, def string) (string, error) {
	label = strings.TrimSpace(label)
	if label == "" {
		return def, nil
	}

	if utf8.RuneCountInString(label) > MaxLocationLabel || !utf8.ValidString(label) {
		return "", ErrBadLabel
	}

	for _, r := range label {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return "", ErrBadLabel
		}
	}

	return label, nil
}

// LocationKey is the search key of the Location field: my.location.
const LocationKey = "location"

// WinRateKey is the search key that the name of the built-in win rate gives.
// It has no search yet, and a detail cannot take it.
const WinRateKey = "win_rate"

func exportPrefs(v ViewPrefs) *ExportPrefs {
	return &ExportPrefs{
		Mine: v.Mine, Notes: v.Notes, Tags: v.Tags, Details: v.Details, Record: v.Record,
		Location: v.Location, LocationLabel: v.LocationLabel, RecordLabel: v.RecordLabel,
	}
}

func hasField(mp *memPerson, key string) bool {
	_, ok := mp.fields[key]

	return ok
}

// ExportPrefs is the deck page settings of a person.
type ExportPrefs struct {
	Mine          bool   `json:"mine"`
	Notes         bool   `json:"notes"`
	Tags          bool   `json:"tags"`
	Details       bool   `json:"details"`
	Record        bool   `json:"record"`
	Location      bool   `json:"location"`
	LocationLabel string `json:"location_label"`
	RecordLabel   string `json:"record_label"`
}
