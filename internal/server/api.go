package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/dmikalova/keyforge-decks/internal/web"
)

// The limits of the JSON search: the default page and the most decks that
// one request gets.
const (
	apiDefaultLimit = 5
	apiMaxLimit     = 25
)

// APIDeck is one deck of the JSON search.
type APIDeck struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Set       string   `json:"set"`
	SetName   string   `json:"set_name"`
	Houses    []string `json:"houses"`
	Accolades int      `json:"accolades"`
	// URL is the deck page. Decklist is the deck list image, which the
	// render service makes on the first request.
	URL      string `json:"url"`
	Decklist string `json:"decklist"`
}

// APISearch is the answer of the JSON search.
type APISearch struct {
	// Query is the canonical form of the query.
	Query string    `json:"query"`
	Total int       `json:"total"`
	Decks []APIDeck `json:"decks"`
	// Error is the query error for a person to read, such as an unknown
	// field. The answer is 400 with it.
	Error string `json:"error,omitempty"`
}

// apiSearch runs a deck query for a script, such as the KF Cards Discord
// bot: GET /api/search?q=<query>&limit=<n>. It uses the same search slots
// and time limit as the search bar. A user term (user:me, my.tag:) matches
// no deck, because the request has no session.
func (s *Server) apiSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(q) > maxQuery {
		q = q[:maxQuery]
	}

	limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || limit < 1 {
		limit = apiDefaultLimit
	}

	limit = min(limit, apiMaxLimit)

	if q == "" {
		writeAPI(
			w,
			http.StatusBadRequest,
			APISearch{Decks: []APIDeck{}, Error: "the query is empty"},
		)

		return
	}

	res, err := s.searchWith(r.Context(), q, 0, limit, nil)

	switch {
	case errors.Is(err, errBusy), errors.Is(err, errTimeout):
		writeAPI(
			w,
			http.StatusServiceUnavailable,
			APISearch{Query: q, Decks: []APIDeck{}, Error: err.Error()},
		)

		return
	case err != nil:
		writeAPI(
			w,
			http.StatusBadRequest,
			APISearch{Query: q, Decks: []APIDeck{}, Error: err.Error()},
		)

		return
	}

	out := APISearch{
		Query: canonical(s.index(), q),
		Total: res.Total,
		Decks: make([]APIDeck, 0, len(res.Decks)),
	}

	for _, d := range res.Decks {
		out.Decks = append(out.Decks, APIDeck{
			ID:        d.ID,
			Name:      d.Name,
			Set:       d.Set.Code,
			SetName:   d.Set.Name,
			Houses:    d.Houses,
			Accolades: d.Accolades,
			URL:       web.Origin + web.DeckURL(d.ID, d.Name),
			Decklist:  web.Origin + "/d/" + d.ID + "/decklist." + web.DecklistWebP,
		})
	}

	writeAPI(w, http.StatusOK, out)
}

// apiComplete serves the fields of the deck query language, with their
// short descriptions and values, for the completions of a script.
func (s *Server) apiComplete(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=3600")
	writeAPI(w, http.StatusOK, s.completions().Query)
}

func writeAPI(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
