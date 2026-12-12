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
	// AmasserSettings is the settings of the Amasser extension, or null.
	AmasserSettings json.RawMessage `json:"amasser_settings"`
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

// emptyExport returns an Export with empty lists, so the JSON has [] and
// not null.
func emptyExport() Export {
	return Export{Marks: []ExportMark{}, Notes: []ExportNote{}, Tags: []ExportTag{}}
}
