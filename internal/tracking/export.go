package tracking

import (
	"encoding/json"
	"time"
)

// SourceSite is the source of a mark that the Mine button made.
const SourceSite = "site"

// Export is all the deck data of one person, for the data export of the
// login service. The lists are in deck order, never nil.
type Export struct {
	// Account is nil for a person without deck data.
	Account *ExportAccount `json:"account"`
	Marks   []ExportMark   `json:"marks"`
	Notes   []ExportNote   `json:"notes"`
	Tags    []ExportTag    `json:"tags"`
	// Fields are the custom deck fields, and FieldValues their values.
	Fields      []ExportField      `json:"fields"`
	FieldValues []ExportFieldValue `json:"field_values"`
	// AmasserSettings is the settings of the Amasser extension, or null.
	AmasserSettings json.RawMessage `json:"amasser_settings"`
	// LocationTexts are the location texts of the person.
	LocationTexts []ExportLocationText `json:"location_texts"`
	// Records are the casual wins and losses of the person, Sync the conflict
	// settings or null for the defaults.
	Records []ExportRecord `json:"records"`
	Sync    *SyncSettings  `json:"sync"`
	// Copies are the places of the decks that the person scanned.
	Copies []ExportCopy `json:"copies"`
	// Prefs are the deck page settings, or null for the defaults.
	Prefs *ExportPrefs `json:"prefs"`
}

// ExportLocationText is the location text of a deck: Field is location or
// location_clone_N.
type ExportLocationText struct {
	DeckID    string    `json:"deck_id"`
	Field     string    `json:"field"`
	Body      string    `json:"body"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ExportRecord is the casual record of a deck.
type ExportRecord struct {
	DeckID    string    `json:"deck_id"`
	Wins      int       `json:"wins"`
	Losses    int       `json:"losses"`
	Source    string    `json:"source"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ExportCopy is a copy of a deck in a place of the person. The hash is the
// hash of a scan code. The history has the newest row last.
type ExportCopy struct {
	CopyID    string          `json:"copy_id"`
	Hash      string          `json:"hash,omitempty"`
	DeckID    string          `json:"deck_id,omitempty"`
	Slot      string          `json:"slot,omitempty"`
	Status    string          `json:"status"`
	Clone     bool            `json:"clone"`
	History   []ExportCopyRow `json:"history"`
	UpdatedAt time.Time       `json:"updated_at,omitzero"`
}

// ExportCopyRow is one entry of the history of a copy.
type ExportCopyRow struct {
	At     time.Time `json:"at"`
	Slot   string    `json:"slot,omitempty"`
	Status string    `json:"status"`
}

// ExportAccount is the account row of a person.
type ExportAccount struct {
	Name      string    `json:"name"`
	Share     bool      `json:"share"`
	CreatedAt time.Time `json:"created_at,omitzero"`
	UpdatedAt time.Time `json:"updated_at,omitzero"`
}

// ExportMark is a deck that the person marked as theirs.
type ExportMark struct {
	DeckID    string    `json:"deck_id"`
	Source    string    `json:"source"`
	CreatedAt time.Time `json:"created_at,omitzero"`
}

// ExportNote is the private note of the person on a deck.
type ExportNote struct {
	DeckID    string    `json:"deck_id"`
	Body      string    `json:"body"`
	UpdatedAt time.Time `json:"updated_at,omitzero"`
}

// ExportTag is a private tag of the person on a deck.
type ExportTag struct {
	DeckID    string    `json:"deck_id"`
	Tag       string    `json:"tag"`
	CreatedAt time.Time `json:"created_at,omitzero"`
}

// ExportField is a custom deck field of the person: its name, and the key
// that the search reads (my.<key>).
type ExportField struct {
	Name      string    `json:"name"`
	Key       string    `json:"key"`
	Kind      string    `json:"kind"`
	CreatedAt time.Time `json:"created_at,omitzero"`
}

// ExportFieldValue is the value of a custom field of the person on a deck.
// Number is set for a number field and Text for a text field.
type ExportFieldValue struct {
	DeckID string `json:"deck_id"`
	// Field is the key of the field.
	Field     string    `json:"field"`
	Number    *int      `json:"number,omitempty"`
	Text      *string   `json:"text,omitempty"`
	UpdatedAt time.Time `json:"updated_at,omitzero"`
}

// emptyExport returns an Export with empty lists, so the JSON has [] and
// not null.
func emptyExport() Export {
	return Export{
		Marks:         []ExportMark{},
		Notes:         []ExportNote{},
		Tags:          []ExportTag{},
		Fields:        []ExportField{},
		FieldValues:   []ExportFieldValue{},
		Copies:        []ExportCopy{},
		LocationTexts: []ExportLocationText{},
		Records:       []ExportRecord{},
	}
}
