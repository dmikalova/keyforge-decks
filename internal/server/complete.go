package server

import (
	"net/http"

	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/mklv-ui/complete"

	"github.com/dmikalova/keyforge-decks/internal/web"
)

// completeCache holds the completion data of one index state. A new index,
// or a delta apply that can add cards, makes it again.
type completeCache struct {
	index *deckindex.Index
	seq   int64
	names *complete.Names
	data  web.Completions
}

// completionsFor returns the completion data and the card name list of
// the index. It makes them again after a new index or a delta apply.
func (s *Server) completionsFor() (web.Completions, *complete.Names) {
	x := s.index()
	seq := x.DeltaSeq()

	s.cmu.Lock()
	defer s.cmu.Unlock()

	if c := s.complete; c != nil && c.index == x && c.seq == seq {
		return c.data, c.names
	}

	names := complete.NewNames(x.CardNames())
	data := web.NewCompletions(x.Schema(), x.Sets(), x.HouseName, names.URL(web.NamesPath))
	s.complete = &completeCache{index: x, seq: seq, names: names, data: data}

	return data, names
}

// completions returns the completion data of the search bar and the card
// box.
func (s *Server) completions() web.Completions {
	d, _ := s.completionsFor()

	return d
}

// cardNames serves the card names, one per line, for the completions of
// card("...") and the card box. It is plain text that the completion
// script reads, not an API: the versioned URL is cached for a year.
func (s *Server) cardNames(w http.ResponseWriter, r *http.Request) {
	_, names := s.completionsFor()
	names.ServeHTTP(w, r)
}
