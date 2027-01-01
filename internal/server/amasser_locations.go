package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

const (
	// maxLocationItems is the most items of one import request.
	maxLocationItems = 200
	// maxLocationBody is the largest body of an import request: 200 items with
	// room for the longest text and ID.
	maxLocationBody = 64 << 10
	// maxLocationPage is the most decks of one page of the location texts.
	maxLocationPage = 500
)

type amasserLocationItem struct {
	DeckID   string `json:"deckId"`
	Location string `json:"location"`
	// Clone is the ordinal of a clone, from 1. Without it, the item is the
	// main text of the deck.
	Clone int `json:"clone,omitempty"`
}

type amasserLocationResult struct {
	DeckID string `json:"deckId"`
	Clone  int    `json:"clone,omitempty"`
	// Result is ok, unknown or invalid.
	Result string `json:"result"`
}

const (
	locationOK      = "ok"
	locationUnknown = "unknown"
	locationInvalid = "invalid"
)

// amasserWriteLocations sets the location texts of decks of the person, for
// the import of Archivist data and the text that the extension made: {"items":
// [{"deckId", "location", "clone"?}]}, at most 200. It writes the decks that
// the person has claimed and that the index knows. It answers {"results":
// [{"deckId", "clone"?, "result"}]} in the order of the request, where the
// result is ok (the text is written, or cleared by an empty text; the same
// text again is ok), unknown (the deck is not in the index yet, or the person
// has not claimed it: nothing written) or invalid (nothing written). The
// extension also uses it to ask whether a deck is loaded, so an unknown deck
// costs no write.
func (s *Server) amasserWriteLocations(w http.ResponseWriter, r *http.Request) {
	u, ok := s.apiPerson(w, r)
	if !ok {
		return
	}

	var body struct {
		Items []amasserLocationItem `json:"items"`
	}

	if !s.amasserBody(w, r, maxLocationBody, &body) {
		return
	}

	if len(body.Items) == 0 || len(body.Items) > maxLocationItems {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_items"})

		return
	}

	out := make([]amasserLocationResult, len(body.Items))

	var (
		todo  []tracking.LocationItem
		where []int
	)

	for i, it := range body.Items {
		id := strings.ToLower(it.DeckID)
		out[i] = amasserLocationResult{DeckID: id, Clone: it.Clone}
		li := tracking.LocationItem{DeckID: id, Clone: it.Clone, Text: it.Location}

		switch _, _, valid := tracking.CheckLocationItem(li); {
		case !valid:
			out[i].Result = locationInvalid
		case !s.index().Has(id):
			out[i].Result = locationUnknown
		default:
			todo, where = append(todo, li), append(where, i)
		}
	}

	// The extension polls this route until the deck is loaded, so it has its
	// own, larger limit. A request that writes also takes a token of the write
	// limit (the gate below), so a poll of unknown decks costs no write.
	if !s.allowLocate(u.ID) {
		w.Header().Set("Retry-After", "60")
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too_many"})

		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), trackTimeout)
	defer cancel()

	if len(todo) > 0 {
		res, err := s.track.store.WriteLocations(ctx, personOf(u), todo, func() bool {
			return s.allow(u.ID)
		})
		if errors.Is(err, tracking.ErrWriteLimit) {
			w.Header().Set("Retry-After", "60")
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too_many"})

			return
		}

		if err != nil {
			s.amasserFail(w, "write the location texts", err)

			return
		}

		for j, i := range where {
			switch res[j] {
			case tracking.LocationUnknown:
				out[i].Result = locationUnknown
			case tracking.LocationInvalid:
				// A text past the most texts of a person.
				out[i].Result = locationInvalid
			default:
				out[i].Result = locationOK
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{"results": out})
}

// amasserLocations answers {"items": [{"deckId", "location", "clones":
// [{"clone", "location"}]}], "next": "..." or null}: a page of the location
// texts of the person, in deck ID order, for the extension to compute the
// taken slots from the text. ?after=<deck ID>&limit=<n> picks the page (at
// most 500 decks). "next" is the deck ID to send as "after", or null.
func (s *Server) amasserLocations(w http.ResponseWriter, r *http.Request) {
	u, ok := s.apiPerson(w, r)
	if !ok {
		return
	}

	after, limit := strings.ToLower(r.URL.Query().Get("after")), maxLocationPage

	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_limit"})

			return
		}

		limit = min(n, maxLocationPage)
	}

	if after != "" && !tracking.ValidID(after) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": tracking.ErrBadID.Error()})

		return
	}

	if !s.allowRead(u.ID) {
		w.Header().Set("Retry-After", "60")
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too_many"})

		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), trackTimeout)
	defer cancel()

	// One more than the page tells whether there is a next page.
	decks, err := s.track.store.LocationTexts(ctx, u.ID, after, limit+1)
	if err != nil {
		s.amasserFail(w, "read the location texts", err)

		return
	}

	var next *string

	if len(decks) > limit {
		decks = decks[:limit]
		next = &decks[limit-1].DeckID
	}

	type clone struct {
		Clone    int    `json:"clone"`
		Location string `json:"location"`
	}

	type item struct {
		DeckID   string  `json:"deckId"`
		Location string  `json:"location"`
		Clones   []clone `json:"clones"`
	}

	items := make([]item, 0, len(decks))

	for _, d := range decks {
		it := item{DeckID: d.DeckID, Location: d.Location, Clones: []clone{}}
		for _, c := range d.Clones {
			it.Clones = append(it.Clones, clone{Clone: c.Clone, Location: c.Text})
		}

		items = append(items, it)
	}

	writeJSON(w, http.StatusOK, map[string]any{"items": items, "next": next})
}
