package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/dmikalova/project-standards/web/compress"

	"github.com/dmikalova/keyforge-decks/internal/web"
)

// TestWarmStatic checks that the static files of the home page are compressed
// before the first request: the compression answers it and does not run the
// routes.
func TestWarmStatic(t *testing.T) {
	e := newEnv(t, Options{})
	routes := e.srv.compressed

	var ran atomic.Int32

	e.srv.compressed = compress.Wrap(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ran.Add(1)
			r.Header.Del("Accept-Encoding")
			routes.ServeHTTP(w, r)
		}), compress.Default)

	e.srv.WarmStatic(t.Context())

	if n := ran.Load(); n < 10 {
		t.Fatalf("the warm-up made %d requests, want the static files", n)
	}

	ran.Store(0)

	for _, name := range []string{"js/decks.js", "js/view.js"} {
		r := httptest.NewRequest(http.MethodGet, web.Asset(name), nil)
		r.Header.Set("Accept-Encoding", "gzip, br")

		w := httptest.NewRecorder()
		e.srv.compressed.ServeHTTP(w, r)

		if w.Code != http.StatusOK || w.Header().Get("Content-Encoding") != "br" ||
			!strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
			t.Errorf("%s: status %d, headers %v", name, w.Code, w.Header())
		}
	}

	if n := ran.Load(); n != 0 {
		t.Errorf("%d warm files ran the routes, want 0", n)
	}
}
