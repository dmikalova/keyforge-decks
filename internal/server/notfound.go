package server

import (
	"net/http"
	"net/url"

	"github.com/dmikalova/mklv-ui/layout"
)

// notFound serves the 404 page: the search page with the "Page not found"
// notice, at the path that the reader asked for. The words of the path are
// the query, so the page shows the decks that the reader likely wanted.
func (s *Server) notFound(w http.ResponseWriter, r *http.Request) {
	s.notFoundWith(w, r, layout.PathWords(r.URL.Path))
}

// notFoundWith serves the 404 page with the query q, or the search page
// without a query for "".
func (s *Server) notFoundWith(w http.ResponseWriter, r *http.Request, q string) {
	r = r.Clone(r.Context())
	r.URL.RawQuery = ""

	if q != "" {
		r.URL.RawQuery = url.Values{"q": {q}}.Encode()
	}

	layout.NotFoundView(s.withUser(s.searchPage)).ServeHTTP(w, r)
}
