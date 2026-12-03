// Package server holds the HTTP routes of decks.keyforge.cards. The pages
// are templ pages, and the live parts are Datastar event streams. The site
// has no JSON API (project-standards ADR 0009).
package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/a-h/templ"
	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/mklv-ui/sitemap"
	"github.com/dmikalova/project-standards/web/compress"
	"github.com/dmikalova/project-standards/web/ratelimit"

	"github.com/dmikalova/keyforge-decks/internal/catalog"
	"github.com/dmikalova/keyforge-decks/internal/feedback"
	"github.com/dmikalova/keyforge-decks/internal/refresh"
	"github.com/dmikalova/keyforge-decks/internal/web"
)

// The defaults of the search limits (keyforge-data ADR 0009).
const (
	// DefaultTimeout bounds one search.
	DefaultTimeout = 5 * time.Second
	// applyTimeout bounds a delta apply that /admin/apply-delta waits for.
	applyTimeout = time.Minute
)

// Options configure a Server.
type Options struct {
	Catalog *catalog.Catalog
	// Queue is the refresh queue. Nil turns the refresh button and the
	// requests of missing decks off.
	Queue refresh.Queue
	// Feedback is the feedback form. Nil or off hides the form.
	Feedback *feedback.Handler
	Logger   *slog.Logger
	// Now is the clock. Nil means time.Now.
	Now func() time.Time
	// Slots is the number of searches that run at once. Zero means
	// GOMAXPROCS.
	Slots int
	// Timeout bounds one search. Zero means DefaultTimeout.
	Timeout time.Duration
	// Seed gives the seed of a "sort:random" from the sort select. Nil
	// means a seed from the clock.
	Seed func() uint64
}

// Server serves the pages.
type Server struct {
	cat      *catalog.Catalog
	queue    refresh.Queue
	feedback *feedback.Handler
	log      *slog.Logger
	now      func() time.Time
	seed     func() uint64
	slots    chan struct{}
	timeout  time.Duration

	// all caches the sets and the houses of every deck, for the sidebar.
	mu       sync.Mutex
	all      *deckindex.Result
	allDecks int
}

// New returns a Server.
func New(o Options) *Server {
	s := &Server{
		cat:      o.Catalog,
		queue:    o.Queue,
		feedback: o.Feedback,
		log:      o.Logger,
		now:      o.Now,
		seed:     o.Seed,
		timeout:  o.Timeout,
	}

	if s.log == nil {
		s.log = slog.Default()
	}

	if s.now == nil {
		s.now = time.Now
	}

	if s.seed == nil {
		s.seed = func() uint64 { return uint64(s.now().UnixNano()) }
	}

	if s.timeout == 0 {
		s.timeout = DefaultTimeout
	}

	n := o.Slots
	if n == 0 {
		n = runtime.GOMAXPROCS(0)
	}

	s.slots = make(chan struct{}, n)

	return s
}

// limits are the per-IP request limits (project-standards ADR 0010). The icons
// come from the public bucket, not from this site.
var limits = ratelimit.Config{
	PerSecond: ratelimit.Default.PerSecond,
	Burst:     ratelimit.Default.Burst,
	PerHour:   ratelimit.Default.PerHour,
	Exempt:    slices.Concat(ratelimit.Default.Exempt, []string{"/favicon.svg"}),
}

// Handler returns the routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", s.searchPage)
	mux.HandleFunc("GET /results", s.live)
	mux.HandleFunc("GET /batch", s.batch)
	mux.HandleFunc("GET /syntax", s.syntaxPage)
	mux.HandleFunc("GET /d/{id}", s.deckPage)
	mux.HandleFunc("POST /d/{id}/refresh", s.refreshDeck)
	mux.HandleFunc("GET /d/{id}/status", s.status)
	mux.HandleFunc("GET /admin/apply-delta", s.applyDelta)
	mux.HandleFunc("POST /admin/apply-delta", s.applyDelta)
	mux.HandleFunc("GET /health", s.health)
	mux.HandleFunc("GET /favicon.svg", favicon)
	mux.Handle("GET /robots.txt", robotsHandler())

	sm := sitemapHandler()
	mux.Handle("GET "+sitemap.Path, sm)
	mux.Handle("GET "+sitemap.PartPattern, sm)
	mux.Handle("GET /static/", web.StaticHandler())

	if s.feedback.Enabled() {
		mux.Handle("POST /api/feedback", s.feedback)
	}

	return ratelimit.Wrap(compress.Wrap(securityHeaders(s.kick(mux)), compress.Default), limits)
}

// kick starts a background delta apply on any request when the last one is
// older than catalog.ApplyEvery.
func (s *Server) kick(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.cat.Kick(catalog.ApplyEvery)
		next.ServeHTTP(w, r)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) index() *deckindex.Index { return s.cat.Index() }

// chrome returns the parts that every page shows.
func (s *Server) chrome() web.Chrome {
	return web.Chrome{Feedback: s.feedback.Enabled()}
}

func (s *Server) syntaxPage(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, web.SyntaxPage(s.chrome(), web.NewSyntax(s.index().Schema())))
}

// health reports the index. The mklv warming service pings it every 10
// minutes, so each ping also starts a delta apply (ADR 0009). It never
// waits for the database.
func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	s.cat.Kick(0)

	h := s.index().Header()
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = fmt.Fprintf(w, "ok decks=%d version=%s seq=%d\n", h.Decks, h.Version, h.DeltaSeq)
}

// applyDelta applies the deck_delta rows now and reports the result.
func (s *Server) applyDelta(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), applyTimeout)
	defer cancel()

	n, err := s.cat.Apply(ctx)

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")

	switch {
	case errors.Is(err, catalog.ErrNoDelta):
		http.Error(w, err.Error(), http.StatusServiceUnavailable)

		return
	case err != nil:
		http.Error(w, "the delta apply failed", http.StatusBadGateway)

		return
	}

	h := s.index().Header()
	_, _ = fmt.Fprintf(w, "applied %d rows, seq=%d decks=%d\n", n, h.DeltaSeq, h.Decks)
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)

	if err := c.Render(r.Context(), w); err != nil {
		s.log.Error("render a page", "error", err, "path", r.URL.Path)
	}
}

// favicon serves the key logo that every keyforge.cards site shares.
func favicon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeFileFS(w, r, web.Static, "img/favicon.svg")
}
