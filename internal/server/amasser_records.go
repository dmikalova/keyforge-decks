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
	// maxRecordItems is the most items of one sync request of the scores.
	maxRecordItems = 200
	// maxRecordBody is the largest body of a sync request: 200 items with room
	// for the longest ID and the numbers.
	maxRecordBody = 64 << 10
	// maxRecordPage is the most records of one page.
	maxRecordPage = 500
	// maxSyncBody is the largest body of a sync settings request.
	maxSyncBody = 1 << 10
)

// amasserSyncRoutes adds the routes of the sync with Master Vault
// (docs/plans/mv-record-sync.md).
func (s *Server) amasserSyncRoutes(mux *http.ServeMux) {
	api := func(h http.HandlerFunc) http.Handler { return s.track.writes(s.withUser(h)) }

	mux.Handle("GET /api/amasser/sync", api(s.amasserSync))
	mux.Handle("PUT /api/amasser/sync", api(s.amasserSetSync))
	mux.Handle("GET /api/amasser/scores", api(s.amasserScores))
	mux.Handle("PUT /api/amasser/scores", api(s.amasserSyncScores))
	mux.Handle("PUT /api/amasser/notes/mv", api(s.amasserSyncNotes))
}

// amasserSync answers the sync settings: {"conflictMode": mv, kfc or keep,
// "syncNotes": false}.
func (s *Server) amasserSync(w http.ResponseWriter, r *http.Request) {
	u, ok := s.apiPerson(w, r)
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), trackTimeout)
	defer cancel()

	set, err := s.track.store.SyncSettings(ctx, u.ID)
	if err != nil {
		s.amasserFail(w, "read the sync settings", err)

		return
	}

	writeJSON(w, http.StatusOK, set)
}

// amasserSetSync changes the settings that {"conflictMode", "syncNotes"} names.
func (s *Server) amasserSetSync(w http.ResponseWriter, r *http.Request) {
	u, ok := s.apiPerson(w, r)
	if !ok {
		return
	}

	var body struct {
		ConflictMode *string `json:"conflictMode"`
		SyncNotes    *bool   `json:"syncNotes"`
	}

	if !s.amasserBody(w, r, maxSyncBody, &body) || !s.amasserAllow(w, u.ID) {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), trackTimeout)
	defer cancel()

	err := s.track.store.SetSyncSettings(ctx, personOf(u),
		tracking.SyncPatch{ConflictMode: body.ConflictMode, SyncNotes: body.SyncNotes})
	if errors.Is(err, tracking.ErrSyncMode) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})

		return
	}

	if err != nil {
		s.amasserFail(w, "keep the sync settings", err)

		return
	}

	w.WriteHeader(http.StatusNoContent)
}

type amasserRecordItem struct {
	DeckID string `json:"deckId"`
	Source string `json:"source"`
	Wins   int    `json:"wins"`
	Losses int    `json:"losses"`
}

type amasserRecordResult struct {
	DeckID string `json:"deckId"`
	Result string `json:"result"`
	// Wins and Losses are the numbers of kf.c, for push and kept.
	Wins   *int `json:"wins,omitempty"`
	Losses *int `json:"losses,omitempty"`
}

// amasserSyncScores syncs the casual wins and losses that Master Vault has:
// {"items": [{"deckId", "source": "mv", "wins", "losses"}]}, at most 200. It
// answers {"mode", "results": [{"deckId", "result", "wins"?, "losses"?}]} in
// the order of the request, where the result is ok, same, push (write the
// numbers to MV), kept, unknown (not claimed) or invalid. The extension sends
// all its decks on each sync, so the route has the limit of the location
// import, and a request that writes also takes a token of the write limit.
func (s *Server) amasserSyncScores(w http.ResponseWriter, r *http.Request) {
	u, ok := s.apiPerson(w, r)
	if !ok {
		return
	}

	var body struct {
		Items []amasserRecordItem `json:"items"`
	}

	if !s.amasserBody(w, r, maxRecordBody, &body) {
		return
	}

	if len(body.Items) == 0 || len(body.Items) > maxRecordItems {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_items"})

		return
	}

	if !s.allowLocate(u.ID) {
		w.Header().Set("Retry-After", "60")
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too_many"})

		return
	}

	items := make([]tracking.RecordItem, len(body.Items))
	for i, it := range body.Items {
		items[i] = tracking.RecordItem{
			DeckID: strings.ToLower(it.DeckID), Source: it.Source, Wins: it.Wins, Losses: it.Losses,
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), trackTimeout)
	defer cancel()

	res, err := s.track.store.SyncRecords(ctx, personOf(u), items, func() bool {
		return s.allow(u.ID)
	})
	if errors.Is(err, tracking.ErrWriteLimit) {
		w.Header().Set("Retry-After", "60")
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too_many"})

		return
	}

	if err != nil {
		s.amasserFail(w, "sync the scores", err)

		return
	}

	mode, err := s.track.store.SyncSettings(ctx, u.ID)
	if err != nil {
		s.amasserFail(w, "read the sync settings", err)

		return
	}

	out := make([]amasserRecordResult, len(items))

	for i, o := range res {
		out[i] = amasserRecordResult{DeckID: items[i].DeckID, Result: string(o.Result)}

		if o.Result == tracking.RecordPush || o.Result == tracking.RecordKept {
			out[i].Wins, out[i].Losses = &o.Wins, &o.Losses
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{"mode": mode.ConflictMode, "results": out})
}

// amasserScores answers {"items": [{"deckId", "wins", "losses", "total",
// "source"}], "next": "..." or null}: a page of the records of the person, in
// deck ID order. ?after=<deck ID>&limit=<n> picks the page (at most 500).
func (s *Server) amasserScores(w http.ResponseWriter, r *http.Request) {
	u, ok := s.apiPerson(w, r)
	if !ok {
		return
	}

	after, limit := strings.ToLower(r.URL.Query().Get("after")), maxRecordPage

	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_limit"})

			return
		}

		limit = min(n, maxRecordPage)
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
	recs, err := s.track.store.Records(ctx, u.ID, after, limit+1)
	if err != nil {
		s.amasserFail(w, "read the records", err)

		return
	}

	var next *string

	if len(recs) > limit {
		recs = recs[:limit]
		next = &recs[limit-1].DeckID
	}

	type item struct {
		DeckID string `json:"deckId"`
		Wins   int    `json:"wins"`
		Losses int    `json:"losses"`
		Total  int    `json:"total"`
		Source string `json:"source"`
	}

	items := make([]item, 0, len(recs))
	for _, v := range recs {
		items = append(items, item{v.DeckID, v.Wins, v.Losses, v.Total(), v.Source})
	}

	writeJSON(w, http.StatusOK, map[string]any{"items": items, "next": next})
}

type amasserNoteItem struct {
	DeckID string `json:"deckId"`
	Note   string `json:"note"`
}

type amasserNoteResult struct {
	DeckID string `json:"deckId"`
	Result string `json:"result"`
	// Note is the note of kf.c, for push and kept.
	Note *string `json:"note,omitempty"`
}

// amasserSyncNotes syncs the notes that Master Vault has: {"items": [{"deckId",
// "note"}]}, at most 200, a deck that the extension read with no note having an
// empty note. It answers {"mode", "results": [{"deckId", "result", "note"?}]}
// like the scores do, where push and kept have the note of kf.c. It answers 403
// notes_off while the person has not turned on Sync MV notes. The tags stay as
// they are: the route of the notes and the tags is POST /api/amasser/notes.
// The extension copies the note of kf.c to Decks of KeyForge by its own sync.
func (s *Server) amasserSyncNotes(w http.ResponseWriter, r *http.Request) {
	u, ok := s.apiPerson(w, r)
	if !ok {
		return
	}

	var body struct {
		Items []amasserNoteItem `json:"items"`
	}

	if !s.amasserBody(w, r, maxDecksBody, &body) {
		return
	}

	if len(body.Items) == 0 || len(body.Items) > maxSyncDecks {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_items"})

		return
	}

	if !s.allowLocate(u.ID) {
		w.Header().Set("Retry-After", "60")
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too_many"})

		return
	}

	items := make([]tracking.NoteItem, len(body.Items))
	for i, it := range body.Items {
		items[i] = tracking.NoteItem{DeckID: strings.ToLower(it.DeckID), Note: it.Note}
	}

	ctx, cancel := context.WithTimeout(r.Context(), trackTimeout)
	defer cancel()

	res, err := s.track.store.SyncNotes(ctx, personOf(u), items, func() bool {
		return s.allow(u.ID)
	})

	switch {
	case errors.Is(err, tracking.ErrNotesOff):
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "notes_off"})

		return
	case errors.Is(err, tracking.ErrWriteLimit):
		w.Header().Set("Retry-After", "60")
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too_many"})

		return
	case err != nil:
		s.amasserFail(w, "sync the notes", err)

		return
	}

	mode, err := s.track.store.SyncSettings(ctx, u.ID)
	if err != nil {
		s.amasserFail(w, "read the sync settings", err)

		return
	}

	out := make([]amasserNoteResult, len(items))

	for i, o := range res {
		out[i] = amasserNoteResult{DeckID: items[i].DeckID, Result: string(o.Result)}

		if o.Result == tracking.RecordPush || o.Result == tracking.RecordKept {
			out[i].Note = &res[i].Note
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{"mode": mode.ConflictMode, "results": out})
}
