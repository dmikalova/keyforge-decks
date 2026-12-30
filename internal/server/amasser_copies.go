package server

import (
	"context"
	"net/http"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

const (
	// maxCopyRows is the most history rows of one copy write, and maxCopyBody
	// the largest body of it: a slot, a status and a time on each row.
	maxCopyRows = 500
	maxCopyBody = 1<<10 + maxCopyRows*160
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
	CopyID  string              `json:"copyId"`
	Hash    *string             `json:"hash"`
	DeckID  *string             `json:"deckId"`
	Slot    *string             `json:"slot"`
	Status  string              `json:"status"`
	Clone   bool                `json:"clone"`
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

// amasserCopies answers {"copies": [...]}: the copies of the person only.
func (s *Server) amasserCopies(w http.ResponseWriter, r *http.Request) {
	u, ok := s.apiPerson(w, r)
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), trackTimeout)
	defer cancel()

	copies, err := s.track.store.Copies(ctx, u.ID)
	if err != nil {
		s.amasserFail(w, "read the copies", err)

		return
	}

	out := make([]amasserCopy, 0, len(copies))

	for _, c := range copies {
		ac := amasserCopy{
			CopyID: c.ID, Hash: orNil(c.Hash), DeckID: orNil(c.DeckID), Slot: orNil(c.Slot),
			Status: c.Status, Clone: c.Clone, History: make([]amasserHistoryRow, 0, len(c.History)),
		}

		for _, h := range c.History {
			ac.History = append(
				ac.History,
				amasserHistoryRow{At: h.At, Slot: orNil(h.Slot), Status: h.Status},
			)
		}

		out = append(out, ac)
	}

	writeJSON(w, http.StatusOK, map[string]any{"copies": out})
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
	if (body.CopyID != "" && body.CopyID != id) || len(body.History) > maxCopyRows {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": tracking.ErrBadCopy.Error()})

		return
	}

	c := tracking.Copy{
		ID: id, Hash: orEmpty(body.Hash), DeckID: orEmpty(body.DeckID), Slot: orEmpty(body.Slot),
		Status: body.Status, Clone: body.Clone,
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
