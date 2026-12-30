package server

import (
	"context"
	"maps"
	"net/http"
	"strconv"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

const (
	// maxCopyBody is the largest body of a copy write: about 1,500 history rows.
	// The store keeps the newest rows of a longer history.
	maxCopyBody = 256 << 10
)

// amasserCopyRoutes adds the routes of the scan queue (keyforge-amasser ADR 0001
// and 0002). A person reads and writes the copies of their own decks only, and
// asks whether a scan code hash is one of their copies. The site never gets a
// scan code, and the code cannot be made from its hash. The routes answer the
// extension token only (no CORS).
func (s *Server) amasserCopyRoutes(mux *http.ServeMux) {
	api := func(h http.HandlerFunc) http.Handler { return s.track.writes(s.withUser(h)) }

	mux.Handle("GET /api/amasser/hashes/{hash}", api(s.amasserHash))
	mux.Handle("GET /api/amasser/copies", api(s.amasserCopies))
	mux.Handle("PUT /api/amasser/copies/{copyID}", api(s.amasserSetCopy))
	mux.Handle("DELETE /api/amasser/copies/{copyID}", api(s.amasserDeleteCopy))
	mux.Handle("GET /api/amasser/taken", api(s.amasserTaken))
	mux.Handle("POST /api/amasser/taken/rebuild", api(s.amasserRebuildTaken))
}

// amasserHash answers {"deckId": "..."} when the person has a copy of a deck with
// the hash, or 404. A hash that only another person scanned is a 404 too.
func (s *Server) amasserHash(w http.ResponseWriter, r *http.Request) {
	u, ok := s.apiPerson(w, r)
	if !ok {
		return
	}

	hash := r.PathValue("hash")
	if !tracking.ValidHash(hash) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": tracking.ErrBadHash.Error()})

		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), trackTimeout)
	defer cancel()

	deck, ok, err := s.track.store.DeckOfHash(ctx, u.ID, hash)
	if err != nil {
		s.amasserFail(w, "read the deck of a hash", err)

		return
	}

	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})

		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"deckId": deck})
}

type amasserHistoryRow struct {
	At     int64   `json:"at"`
	Slot   *string `json:"slot"`
	Status string  `json:"status"`
}

type amasserCopy struct {
	CopyID string  `json:"copyId"`
	Hash   *string `json:"hash"`
	DeckID *string `json:"deckId"`
	Slot   *string `json:"slot"`
	Status string  `json:"status"`
	Clone  bool    `json:"clone"`
	// Box and Pos are the box and the position of the slot, from the layout of
	// the extension. Both or none. They feed the taken slots.
	Box     *string             `json:"box,omitempty"`
	Pos     *int                `json:"pos,omitempty"`
	History []amasserHistoryRow `json:"history"`
}

func orNil(s string) *string {
	if s == "" {
		return nil
	}

	return &s
}

func orEmpty(s *string) string {
	if s == nil {
		return ""
	}

	return *s
}

// amasserCopies answers {"copies": [...], "next": "..." or null}: a page of the
// copies of the person only, in copy ID order. ?after=<copy ID>&limit=<n> picks
// the page (at most 500). "next" is the copy ID to send as "after" for the next
// page, or null at the end.
func (s *Server) amasserCopies(w http.ResponseWriter, r *http.Request) {
	u, ok := s.apiPerson(w, r)
	if !ok {
		return
	}

	after, limit := r.URL.Query().Get("after"), tracking.MaxCopiesPage

	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_limit"})

			return
		}

		limit = min(n, tracking.MaxCopiesPage)
	}

	if after != "" && !tracking.ValidCopyID(after) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": tracking.ErrBadCopy.Error()})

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
	copies, err := s.track.store.Copies(ctx, u.ID, after, limit+1)
	if err != nil {
		s.amasserFail(w, "read the copies", err)

		return
	}

	var next *string

	if len(copies) > limit {
		copies = copies[:limit]
		next = &copies[limit-1].ID
	}

	out := make([]amasserCopy, 0, len(copies))

	for _, c := range copies {
		ac := amasserCopy{
			CopyID: c.ID, Hash: orNil(c.Hash), DeckID: orNil(c.DeckID), Slot: orNil(c.Slot),
			Status: c.Status, Clone: c.Clone, History: make([]amasserHistoryRow, 0, len(c.History)),
		}

		if c.Box != "" {
			box, pos := c.Box, c.Pos
			ac.Box, ac.Pos = &box, &pos
		}

		for _, h := range c.History {
			ac.History = append(
				ac.History,
				amasserHistoryRow{At: h.At, Slot: orNil(h.Slot), Status: h.Status},
			)
		}

		out = append(out, ac)
	}

	writeJSON(w, http.StatusOK, map[string]any{"copies": out, "next": next})
}

// amasserSetCopy keeps the copy of the path for the person. The history is
// the list of the device; the store adds the rows that it does not have.
func (s *Server) amasserSetCopy(w http.ResponseWriter, r *http.Request) {
	u, ok := s.apiPerson(w, r)
	if !ok {
		return
	}

	var body amasserCopy
	if !s.amasserBody(w, r, maxCopyBody, &body) {
		return
	}

	id := r.PathValue("copyID")
	if body.CopyID != "" && body.CopyID != id {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": tracking.ErrBadCopy.Error()})

		return
	}

	// The box and the position come together, or not at all.
	if (body.Box == nil) != (body.Pos == nil) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": tracking.ErrBadCopy.Error()})

		return
	}

	c := tracking.Copy{
		ID: id, Hash: orEmpty(body.Hash), DeckID: orEmpty(body.DeckID), Slot: orEmpty(body.Slot),
		Status: body.Status, Clone: body.Clone, Box: orEmpty(body.Box),
	}
	if body.Pos != nil {
		c.Pos = *body.Pos
	}

	for _, h := range body.History {
		c.History = append(
			c.History,
			tracking.CopyRow{At: h.At, Slot: orEmpty(h.Slot), Status: h.Status},
		)
	}

	if !s.amasserAllow(w, u.ID) {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), trackTimeout)
	defer cancel()

	if err := s.track.store.SetCopy(ctx, personOf(u), c); err != nil {
		s.amasserFail(w, "keep a copy", err)

		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// amasserDeleteCopy removes the copy of the path, also when it is not there.
func (s *Server) amasserDeleteCopy(w http.ResponseWriter, r *http.Request) {
	u, ok := s.apiPerson(w, r)
	if !ok {
		return
	}

	if !s.amasserAllow(w, u.ID) {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), trackTimeout)
	defer cancel()

	if err := s.track.store.DeleteCopy(ctx, u.ID, r.PathValue("copyID")); err != nil {
		s.amasserFail(w, "remove a copy", err)

		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// takenBody is the answer of the taken slots: the ranges of each box, both
// ends included, with a gap between two ranges.
func takenBody(t tracking.Taken) map[string]any {
	boxes := make(map[string][]tracking.Range, len(t))
	maps.Copy(boxes, t)

	return map[string]any{"boxes": boxes}
}

// amasserTaken answers {"boxes": {"A1": [[0,14],[16,59]]}}: the taken positions
// of the boxes of the person. The copy writes keep them, so this reads a small
// table and not the copies.
func (s *Server) amasserTaken(w http.ResponseWriter, r *http.Request) {
	u, ok := s.apiPerson(w, r)
	if !ok {
		return
	}

	if !s.allowRead(u.ID) {
		w.Header().Set("Retry-After", "60")
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too_many"})

		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), trackTimeout)
	defer cancel()

	t, err := s.track.store.Taken(ctx, u.ID)
	if err != nil {
		s.amasserFail(w, "read the taken slots", err)

		return
	}

	writeJSON(w, http.StatusOK, takenBody(t))
}

// amasserRebuildTaken makes the taken slots of the person again from their
// copies, for a repair, and answers like the GET. It counts as a write.
func (s *Server) amasserRebuildTaken(w http.ResponseWriter, r *http.Request) {
	u, ok := s.apiPerson(w, r)
	if !ok {
		return
	}

	if !s.amasserAllow(w, u.ID) {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), trackTimeout)
	defer cancel()

	t, err := s.track.store.RebuildTaken(ctx, u.ID)
	if err != nil {
		s.amasserFail(w, "rebuild the taken slots", err)

		return
	}

	writeJSON(w, http.StatusOK, takenBody(t))
}
