package server

import (
	"context"
	"slices"
	"time"

	"github.com/dmikalova/keyforge-data/deckindex"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

// pageKey is the context key of a readerPage.
type pageKey struct{}

// readerPage is the deck data of the reader that a request read.
type readerPage struct {
	userID string
	ids    []string
	page   tracking.Page
	err    error
}

// has reports whether rp holds the data of a person on the decks.
func (rp *readerPage) has(userID string, ids []string) bool {
	return rp != nil && rp.userID == userID &&
		!slices.ContainsFunc(ids, func(id string) bool { return !slices.Contains(rp.ids, id) })
}

// withPage reads the deck data of the reader for the decks of a page, in at
// most wait, and keeps it in the context. Each part of the page then takes it
// from there (page), so a page makes one request to the database.
func (s *Server) withPage(ctx context.Context, wait time.Duration, ids ...string) context.Context {
	u := person(ctx)
	if u == nil || !s.trackOn() {
		return ctx
	}

	if rp, _ := ctx.Value(pageKey{}).(*readerPage); rp.has(u.ID, ids) {
		return ctx
	}

	rctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()

	p, err := tracking.ReadPage(rctx, s.track.store, u.ID, ids)
	if err != nil {
		s.log.Warn("read the deck data of a page", "error", err)

		p = tracking.Page{Prefs: tracking.DefaultPrefs()}
	}

	return context.WithValue(ctx, pageKey{}, &readerPage{userID: u.ID, ids: ids, page: p, err: err})
}

// page returns the deck data of a signed-in reader on the decks: the data
// of withPage, or a new read. A failed read gives the default settings.
func (s *Server) page(ctx context.Context, userID string, ids ...string) (tracking.Page, error) {
	rp, _ := s.withPage(ctx, trackTimeout, ids...).Value(pageKey{}).(*readerPage)
	if !rp.has(userID, ids) {
		return tracking.Page{Prefs: tracking.DefaultPrefs()}, nil
	}

	return rp.page, rp.err
}

// resultIDs returns the IDs of the decks of a result, or nil.
func resultIDs(res *deckindex.Result) []string {
	if res == nil {
		return nil
	}

	ids := make([]string, len(res.Decks))
	for i, d := range res.Decks {
		ids[i] = d.ID
	}

	return ids
}

// orderedTags returns the tags of a person in the order of the person.
func orderedTags(p tracking.Page) []tracking.Tag {
	return tracking.InOrder(p.Tags, p.TagOrder,
		func(t tracking.Tag) string { return tracking.TagKey(t.Name) })
}

// fieldNames returns the names of the custom fields of a person.
func fieldNames(p tracking.Page) map[string]bool {
	out := make(map[string]bool, len(p.Fields))
	for _, f := range p.Fields {
		out[f.Name] = true
	}

	return out
}
