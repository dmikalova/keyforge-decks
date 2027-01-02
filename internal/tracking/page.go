package tracking

import "context"

// Page is the data of a person that a page with decks shows. The maps are
// by deck ID.
type Page struct {
	// Decks has the marks, notes and tags (Store.Decks).
	Decks map[string]Deck
	// Values has the set values of the custom fields (Store.DecksFields).
	Values map[string][]FieldValue
	// Locations has the location fields (Store.Locations).
	Locations map[string][]LocationText
	// Records has the casual records of the decks that have one (Store.DecksRecords).
	Records map[string]Record
	// Sync is the sync settings (Store.SyncSettings).
	Sync   SyncSettings
	Prefs  ViewPrefs
	Tags   []Tag
	Fields []Field
	// TagOrder and FieldOrder are the lists of Store.ListOrder.
	TagOrder   []string
	FieldOrder []string
}

// pageReader is a Store that reads a Page in one request.
type pageReader interface {
	readPage(ctx context.Context, userID string, deckIDs []string) (Page, error)
}

// ReadPage returns the data of a person for a page with a list of decks. It
// takes one request to Postgres, and one call for each part on another store.
func ReadPage(ctx context.Context, s Store, userID string, deckIDs []string) (Page, error) {
	if r, ok := s.(pageReader); ok {
		return r.readPage(ctx, userID, deckIDs)
	}

	var p Page

	for _, read := range []func() error{
		func() (err error) { p.Decks, err = s.Decks(ctx, userID, deckIDs); return err },
		func() (err error) { p.Values, err = s.DecksFields(ctx, userID, deckIDs); return err },
		func() (err error) { p.Locations, err = s.Locations(ctx, userID, deckIDs); return err },
		func() (err error) { p.Records, err = s.DecksRecords(ctx, userID, deckIDs); return err },
		func() (err error) { p.Sync, err = s.SyncSettings(ctx, userID); return err },
		func() (err error) { p.Prefs, err = s.Prefs(ctx, userID); return err },
		func() (err error) { p.Tags, err = s.Tags(ctx, userID); return err },
		func() (err error) { p.Fields, err = s.Fields(ctx, userID); return err },
		func() (err error) { p.TagOrder, err = s.ListOrder(ctx, userID, OrderTag); return err },
		func() (err error) { p.FieldOrder, err = s.ListOrder(ctx, userID, OrderField); return err },
	} {
		if err := read(); err != nil {
			return Page{}, err
		}
	}

	return p, nil
}
