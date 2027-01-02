package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

// The limits of one request of the Amasser extension. The extension sends
// its writes in batches of these sizes.
const (
	// maxSyncIDs is the most deck IDs of one mark request.
	maxSyncIDs = 500
	// maxSyncDecks is the most decks of one note request.
	maxSyncDecks = 200
	// maxIDsBody is the largest body of a mark request.
	maxIDsBody = maxSyncIDs*40 + 1<<10
	// maxDecksBody is the largest body of a note request: a full note of
	// 4-byte characters and full tags on each deck.
	maxDecksBody = maxSyncDecks * (maxNoteBody + 1<<10)
	// maxSettingsBody is the largest body of a settings request.
	maxSettingsBody = tracking.MaxSettings + 1<<10
)

// amasserRoutes adds the API of the Amasser extension. The extension calls
// it with an access token in the Authorization header, and no cookie
// (login/client). The API reads and writes the deck data of the person only.
func (s *Server) amasserRoutes(mux *http.ServeMux) {
	api := func(h http.HandlerFunc) http.Handler { return s.track.writes(s.withUser(h)) }

	mux.Handle("GET /api/amasser/settings", api(s.amasserSettings))
	mux.Handle("PUT /api/amasser/settings", api(s.amasserSetSettings))
	mux.Handle("POST /api/amasser/mine", api(s.amasserMarks(true)))
	mux.Handle("POST /api/amasser/unmine", api(s.amasserMarks(false)))
	mux.Handle("GET /api/amasser/notes", api(s.amasserNotes))
	mux.Handle("POST /api/amasser/notes", api(s.amasserSetNotes))
	mux.Handle("POST /api/amasser/accolades", api(s.amasserAccolades))
	s.amasserCopyRoutes(mux)
	s.amasserSyncRoutes(mux)
}

type amasserSettingsBody struct {
	Settings json.RawMessage `json:"settings"`
}

// amasserSettings answers {"settings": {...}}, or {"settings": null}.
func (s *Server) amasserSettings(w http.ResponseWriter, r *http.Request) {
	u, ok := s.apiPerson(w, r)
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), trackTimeout)
	defer cancel()

	data, err := s.track.store.AmasserSettings(ctx, u.ID)
	if err != nil {
		s.amasserFail(w, "read the Amasser settings", err)

		return
	}

	if data == nil {
		data = json.RawMessage("null")
	}

	writeJSON(w, http.StatusOK, amasserSettingsBody{Settings: data})
}

// amasserSetSettings keeps {"settings": {...}}.
func (s *Server) amasserSetSettings(w http.ResponseWriter, r *http.Request) {
	u, ok := s.apiPerson(w, r)
	if !ok {
		return
	}

	var body amasserSettingsBody
	if !s.amasserBody(w, r, maxSettingsBody, &body) || !s.amasserAllow(w, u.ID) {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), trackTimeout)
	defer cancel()

	if err := s.track.store.SetAmasserSettings(ctx, personOf(u), body.Settings); err != nil {
		s.amasserFail(w, "keep the Amasser settings", err)

		return
	}

	w.WriteHeader(http.StatusNoContent)
}

type amasserIDs struct {
	IDs []string `json:"ids"`
}

// amasserMarks adds or removes the Amasser marks of {"ids": [...]}. A
// removal leaves the marks of the Mine button.
func (s *Server) amasserMarks(add bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := s.apiPerson(w, r)
		if !ok {
			return
		}

		var body amasserIDs
		if !s.amasserBody(w, r, maxIDsBody, &body) {
			return
		}

		if len(body.IDs) > maxSyncIDs {
			writeJSON(
				w,
				http.StatusRequestEntityTooLarge,
				map[string]string{"error": "too_many_ids"},
			)

			return
		}

		if !s.amasserAllow(w, u.ID) {
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), trackTimeout)
		defer cancel()

		var err error
		if add {
			err = s.track.store.AddMarks(ctx, personOf(u), body.IDs, tracking.SourceAmasser)
		} else {
			err = s.track.store.RemoveMarks(ctx, u.ID, body.IDs)
		}

		if err != nil {
			s.amasserFail(w, "change the Amasser marks", err)

			return
		}

		w.WriteHeader(http.StatusNoContent)

		// The claim stands whatever the queue does, and the extension does not
		// wait for it: the answer goes out first, and the queue calls run in
		// this handler with a context of their own (load.go).
		if add {
			_ = http.NewResponseController(w).Flush()

			s.queueUnknown(context.WithoutCancel(r.Context()), u.ID, body.IDs)
		}
	}
}

type amasserDeck struct {
	ID   string   `json:"id"`
	Note string   `json:"note"`
	Tags []string `json:"tags"`
}

type amasserDecks struct {
	Decks []amasserDeck `json:"decks"`
}

// amasserNotes answers the decks of the person with a note or a tag:
// {"decks": [{"id", "note", "tags"}]}.
func (s *Server) amasserNotes(w http.ResponseWriter, r *http.Request) {
	u, ok := s.apiPerson(w, r)
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), trackTimeout)
	defer cancel()

	ex, err := s.track.store.Export(ctx, u.ID)
	if err != nil {
		s.amasserFail(w, "read the notes", err)

		return
	}

	out := amasserDecks{Decks: []amasserDeck{}}
	at := map[string]int{}

	deck := func(id string) *amasserDeck {
		i, ok := at[id]
		if !ok {
			i = len(out.Decks)
			at[id] = i
			out.Decks = append(out.Decks, amasserDeck{ID: id, Tags: []string{}})
		}

		return &out.Decks[i]
	}

	for _, n := range ex.Notes {
		deck(n.DeckID).Note = n.Body
	}

	for _, t := range ex.Tags {
		d := deck(t.DeckID)
		// The extension compares tags as exact strings and lower-cases them, so
		// it gets the key and not the label.
		d.Tags = append(d.Tags, tracking.TagKey(t.Tag))
	}

	writeJSON(w, http.StatusOK, out)
}

// amasserSetNotes sets the note and all the tags of each deck of
// {"decks": [{"id", "note", "tags"}]}.
func (s *Server) amasserSetNotes(w http.ResponseWriter, r *http.Request) {
	u, ok := s.apiPerson(w, r)
	if !ok {
		return
	}

	var body amasserDecks
	if !s.amasserBody(w, r, maxDecksBody, &body) {
		return
	}

	if len(body.Decks) > maxSyncDecks {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "too_many_decks"})

		return
	}

	if !s.amasserAllow(w, u.ID) {
		return
	}

	edits := make([]tracking.Edit, len(body.Decks))
	for i, d := range body.Decks {
		edits[i] = tracking.Edit{DeckID: d.ID, Note: d.Note, Tags: d.Tags}
	}

	ctx, cancel := context.WithTimeout(r.Context(), trackTimeout)
	defer cancel()

	if err := s.track.store.SetDecks(ctx, personOf(u), edits); err != nil {
		s.amasserFail(w, "set the notes", err)

		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// amasserBody reads a JSON body of at most limit bytes into v, or answers
// 400 or 413.
func (s *Server) amasserBody(w http.ResponseWriter, r *http.Request, limit int, v any) bool {
	raw, err := io.ReadAll(io.LimitReader(r.Body, int64(limit)+1))

	switch {
	case err != nil:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_body"})
	case len(raw) > limit:
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "too_large"})
	case json.Unmarshal(raw, v) != nil:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_body"})
	default:
		return true
	}

	return false
}

// amasserAllow counts one write of the person against the write limit, or
// answers 429. One batch of the extension is one write.
func (s *Server) amasserAllow(w http.ResponseWriter, userID string) bool {
	if s.allow(userID) {
		return true
	}

	w.Header().Set("Retry-After", "60")
	writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too_many"})

	return false
}

// amasserFail answers a store error: 400 with the message for a write that
// the limits refuse, or 503.
func (s *Server) amasserFail(w http.ResponseWriter, step string, err error) {
	for _, e := range []error{
		tracking.ErrBadID, tracking.ErrBadTag, tracking.ErrLongNote, tracking.ErrBadNote,
		tracking.ErrDeckTags,
		tracking.ErrTooManyTag, tracking.ErrTooMany, tracking.ErrBadSettings,
		tracking.ErrBadHash, tracking.ErrBadCopy, tracking.ErrTooManyCopy,
	} {
		if errors.Is(err, e) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": e.Error()})

			return
		}
	}

	s.log.Warn(step, "error", err)
	writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "unavailable"})
}
