package server

import (
	"bytes"
	"context"
	"net/http"
	"regexp"
	"sync"
)

// staticURL is the versioned URL of a static file in a page.
var staticURL = regexp.MustCompile(`"(/static/[^"?]+\?v=[^"&]+)"`)

// WarmStatic compresses the static files of the home page, so the first
// visitor does not wait for them. The compression keeps each file, and it
// takes most of the CPU of a first page. Call it after Handler and before the
// server listens: Cloud Run gives more CPU then.
func (s *Server) WarmStatic(ctx context.Context) {
	start := s.now()

	home := s.warmGet(ctx, "/", "")
	urls := map[string]bool{}

	for _, m := range staticURL.FindAllSubmatch(home, -1) {
		urls[string(m[1])] = true
	}

	var wg sync.WaitGroup

	for u := range urls {
		wg.Go(func() { s.warmGet(ctx, u, "br") })
	}

	wg.Wait()
	s.log.Info("static files compressed", "files", len(urls),
		"ms", s.now().Sub(start).Milliseconds())
}

// warmGet requests a path from the routes inside the rate limit.
func (s *Server) warmGet(ctx context.Context, path, encoding string) []byte {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, path, nil)
	if err != nil {
		s.log.Warn("warm a path", "error", err, "path", path)

		return nil
	}

	r.Header.Set("Accept-Encoding", encoding)

	w := &bodyWriter{header: http.Header{}}
	s.compressed.ServeHTTP(w, r)

	return w.body.Bytes()
}

// bodyWriter is a response that keeps its body in memory.
type bodyWriter struct {
	header http.Header
	body   bytes.Buffer
}

func (w *bodyWriter) Header() http.Header { return w.header }

func (w *bodyWriter) WriteHeader(int) {}

func (w *bodyWriter) Write(b []byte) (int, error) { return w.body.Write(b) }
