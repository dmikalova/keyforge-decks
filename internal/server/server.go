// Package server holds the HTTP routes of decks.keyforge.cards. The pages
// are templ pages, and the live parts are Datastar event streams. The site
// has no JSON API (project-standards ADR 0009), except the sharing setting
// the account data endpoints of the login service, and the sync API of the
// Amasser extension.
package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime"
	"sync"
	"time"

	"github.com/a-h/templ"
	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/rulingsfeed"
	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/keyforge-ui/decklist"
	"github.com/dmikalova/login/client"
	"github.com/dmikalova/login/idtoken"
	"github.com/dmikalova/mklv-ui/feedback"
	"github.com/dmikalova/mklv-ui/gate"
	"github.com/dmikalova/mklv-ui/httpx"
	"github.com/dmikalova/mklv-ui/ratelimit"
	"github.com/dmikalova/mklv-ui/robots"
	"github.com/dmikalova/mklv-ui/sitemap"
	"github.com/dmikalova/project-standards/web/compress"
	"golang.org/x/image/font/opentype"

	"github.com/dmikalova/keyforge-decks/internal/cardartoverlay"
	"github.com/dmikalova/keyforge-decks/internal/cards"
	"github.com/dmikalova/keyforge-decks/internal/catalog"
	"github.com/dmikalova/keyforge-decks/internal/refresh"
	"github.com/dmikalova/keyforge-decks/internal/tracking"
	"github.com/dmikalova/keyforge-decks/internal/web"
)

// The defaults of the search limits (keyforge-data ADR 0009).
const (
	// DefaultTimeout bounds one search. A slow search shows a notice on the
	// page (decks.js), so the bound is long: a query fails only when it
	// cannot finish.
	DefaultTimeout = 30 * time.Second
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
	// Seed gives the seed of a "sort:random" from a sort chip. Nil
	// means a seed from the clock.
	Seed func() uint64
	// Icons gives the icons of the deck list images. Nil means the public
	// bucket.
	Icons decklist.Source
	// Fonts gets the fallback fonts of a deck name for the deck list
	// images. Nil means decklist.FetchFonts from the public bucket.
	Fonts func(context.Context) ([]*opentype.Font, error)
	// Render draws a deck list image in the render service (RemoteRender).
	// Nil draws it in this process.
	Render func(context.Context, decklist.Deck) ([]byte, error)
	// Cards is the card dataset: the Menagerie packets and the related
	// cards. Nil turns them off.
	Cards *cards.Source
	// Rulings gives the published rulings of the cards, such as
	// rulingsfeed.Loader. Nil shows none.
	Rulings Rulings
	// QueryErrors counts the search errors of the pages that people load.
	// Nil counts nothing.
	QueryErrors *feedback.QueryErrors
	// Tracking keeps the deck data of each person: the marks, the notes, the
	// tags and the sharing. Nil turns the deck tracking off.
	Tracking tracking.Store
	// Auth checks the session cookie of the login service. Nil means the
	// login service of keyforge.cards.
	Auth *client.Client
	// AccountData checks the calls of the login service to the account data
	// endpoints. Nil turns every call away.
	AccountData *idtoken.Verifier
	// DevSignIn signs a test person in at /dev/sign-in, for local work and
	// the browser checks. Nil turns the route off. It also lets the
	// changes come from a localhost origin.
	DevSignIn http.Handler
	// Overlay draws the overlay images of the link previews. Nil
	// loads the layers from the public bucket.
	Overlay *cardartoverlay.Compositor
}

// Rulings gives the newest index of the published rulings. A nil index has
// no rulings.
type Rulings interface {
	Current() *rulingsfeed.Index
}

// rulingsIndex returns the index of the published rulings, or nil.
func (s *Server) rulingsIndex() *rulingsfeed.Index {
	if s.rulings == nil {
		return nil
	}

	return s.rulings.Current()
}

// Server serves the pages.
type Server struct {
	cat *catalog.Catalog
	// shares are the shares of the counts on the deck pages.
	shares   shareCache
	queue    refresh.Queue
	feedback *feedback.Handler
	qerrs    *feedback.QueryErrors
	// track is the deck tracking (tracking.go).
	track *tracker
	// aliases counts the old query spellings of the searches (aliases.go).
	aliases aliasCounter
	// hints is the daily budget of the accolade hints of Amasser (accolades.go).
	hints hintBudget
	// loads is the hourly budget of the unknown decks that a claim queues (load.go).
	loads loadBudget
	// accountData checks the calls of the login service (accountdata.go).
	accountData *idtoken.Verifier
	devSignIn   http.Handler
	// overlay draws the overlay images (cardartoverlay.go).
	overlay *overlayImages
	log     *slog.Logger
	now     func() time.Time
	seed    func() uint64
	slots   chan struct{}
	// replace lets a newer search bar search of a page stop the older one
	// (replace.go).
	replace *replacer
	timeout time.Duration
	cards   *cards.Source
	rulings Rulings
	// images draws and caches the deck list images (decklist.go).
	images *images
	// compressed is the routes with the compression, inside the rate limit.
	// Handler sets it for WarmStatic.
	compressed http.Handler

	// all caches the sets and the houses of every deck, for the sidebar.
	mu       sync.Mutex
	all      *deckindex.Result
	allDecks int
	// complete caches the completion data (complete.go).
	cmu      sync.Mutex
	complete *completeCache
	// browsed caches the houses and the sets of the browse pages
	// (browse.go).
	bmu          sync.Mutex
	browsed      *browseList
	browsedDecks int
}

// New returns a Server.
func New(o Options) *Server {
	s := &Server{
		cat:         o.Catalog,
		queue:       o.Queue,
		feedback:    o.Feedback,
		qerrs:       o.QueryErrors,
		track:       newTracker(o.Tracking, o.Auth, o.DevSignIn != nil),
		accountData: o.AccountData,
		devSignIn:   o.DevSignIn,
		log:         o.Logger,
		cards:       o.Cards,
		rulings:     o.Rulings,
		now:         o.Now,
		seed:        o.Seed,
		timeout:     o.Timeout,
		replace:     newReplacer(),
		overlay:     newOverlayImages(o.Overlay),
	}

	if s.log == nil {
		s.log = slog.Default()
	}

	if s.accountData == nil {
		s.accountData = AccountDataVerifier(nil)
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

	icons, fonts := imageSources(o.Icons, o.Fonts)
	s.images = newImages(icons, fonts, imageCacheBytes)
	s.images.remote = o.Render

	n := o.Slots
	if n == 0 {
		n = runtime.GOMAXPROCS(0)
	}

	s.slots = make(chan struct{}, n)

	return s
}

// Handler returns the routes. The per-IP request limits (project-standards
// ADR 0010) skip the static files and the favicons. The icons come from the
// public bucket, not from this site.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.Handle("GET /{$}", s.withUser(s.searchPage))
	mux.Handle("GET /results", s.withUser(s.live))
	mux.Handle("GET /batch", s.withUser(s.batch))
	mux.Handle("GET /syntax", s.withUser(s.syntaxPage))
	mux.HandleFunc("GET "+web.LabOverlayPath, s.labOverlay)
	// The Help dialog loads the search examples from here.
	mux.HandleFunc("GET /syntax/content", s.syntaxHelp)
	mux.HandleFunc("GET "+web.NamesPath, s.cardNames)
	mux.Handle("GET /house/{house}", s.withUser(s.housePage))
	mux.Handle("GET /set/{set}", s.withUser(s.setPage))
	mux.Handle("GET /set/{set}/house/{house}", s.withUser(s.setHousePage))
	mux.Handle("GET /d/{id}", s.withUser(s.deckPage))
	mux.Handle("GET /d/{id}/{slug}", s.withUser(s.deckPage))
	mux.HandleFunc("POST /d/{id}/refresh", s.refreshDeck)
	mux.HandleFunc("POST /d/{id}/retry", s.retryDeck)
	mux.HandleFunc("GET /d/{id}/status", s.status)
	mux.HandleFunc("GET /d/{id}/card/{view}", s.cardView)
	mux.HandleFunc("GET /d/{id}/card/{view}/cardart-overlay.webp", s.overlayImage)
	// Keep the old preview URL: chat apps keep link previews for a long time.
	mux.HandleFunc("GET /d/{id}/card/{view}/enhanced.webp", s.overlayImage)
	mux.HandleFunc("GET /d/{id}/decklist.webp", s.deckImage(decklistKind))
	mux.HandleFunc("GET "+web.SearchOGPath, s.searchOGImage)
	// The Decks tile of the landing page: the deck list that the seed picks.
	mux.HandleFunc("GET "+kfui.RandomDecklistPath, s.randomDecklist)
	// The deck list image was a PNG, then a JPEG, before it was a WebP.
	mux.HandleFunc("GET /d/{id}/decklist.png", decklistOld)
	mux.HandleFunc("GET /d/{id}/decklist.jpg", decklistOld)
	// The QR code of a deck list image holds the deck URL in capitals.
	mux.HandleFunc("GET /D/{id}", upperDeck)
	mux.HandleFunc("GET /admin/apply-delta", s.applyDelta)
	mux.HandleFunc("POST /admin/apply-delta", s.applyDelta)
	s.trackRoutes(mux)
	s.amasserRoutes(mux)
	s.accountDataRoutes(mux)

	if s.devSignIn != nil {
		mux.Handle("GET /dev/sign-in", s.devSignIn)
	}

	mux.HandleFunc("GET /health", s.health)
	mux.Handle("GET /favicon.svg", web.FaviconHandler())
	mux.Handle("GET /robots.txt", robotsHandler())

	// Opt this site into the scope of the installed app of keyforge.cards.
	// Handler has no error result, and a bad build panics, as web.Site does.
	if err := kfui.MountPWA(mux, kfui.Decks); err != nil {
		panic(err)
	}

	sm := s.sitemapHandler()
	mux.Handle("GET "+sitemap.Path, sm)
	mux.Handle("GET "+sitemap.PartPattern, sm)
	mux.Handle("GET /static/", web.StaticHandler())
	mux.Handle("GET /sw.js", web.ServiceWorker())
	mux.Handle("GET "+web.OverlayPath, web.OverlayHandler())
	mux.Handle("GET "+web.LegacyOverlayPath, web.OverlayHandler())

	mux.Handle("GET "+gate.RedirectPath, gate.Redirect(gateConfig))
	mux.HandleFunc("GET /api/search", s.apiSearch)
	mux.HandleFunc("GET /api/complete", s.apiComplete)

	if s.feedback.Enabled() {
		mux.Handle("POST /api/feedback", s.feedback)
	} else {
		mux.HandleFunc("POST /api/feedback", func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "feedback is off", http.StatusServiceUnavailable)
		})
	}

	// Every other path gets the 404 page in the page shell.
	mux.HandleFunc("GET /", s.notFound)

	h := httpx.Headers(
		httpx.TrimSlash(gate.Wrap(s.kick(mux), gateConfig)),
		httpx.WithFunc("X-Robots-Tag", func(r *http.Request) string {
			return robots.Tag(r, noIndex...)
		}),
	)

	s.compressed = compress.Wrap(h, compress.Default)

	return ratelimit.Wrap(s.hold(s.compressed))
}

// noIndex is the path prefixes that search engines skip, with a query too:
// the live results, the batches, the help text, the admin routes and the lab
// pages.
var noIndex = []string{
	"/results",
	"/batch",
	"/syntax/content",
	"/admin/",
	"/api/",
	"/lab/",
	"/account",
	"/u/",
	"/dev/",
}

// Feedback returns the handler of the feedback form. On Cloud Run it sends
// each message to the admin inbox, with the Discord webhook as the fallback
// (feedback.NewSender). Elsewhere it posts to the Discord webhook, and an
// empty webhook turns the form off.
func Feedback(webhook string, log *slog.Logger) *feedback.Handler {
	return feedback.New(feedback.Config{
		Site:     "decks.keyforge.cards",
		Identify: signedIn(),
		Sender:   feedback.NewSender(webhook),
		Logger:   log,
	})
}

// kick starts a background delta apply on any request when the last one is
// older than catalog.ApplyEvery.
func (s *Server) kick(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.cat.Kick(catalog.ApplyEvery)
		next.ServeHTTP(w, r)
	})
}

// hold keeps a request open for the batch of an apply that runs at its end
// (catalog.Catalog.Open). It sends the whole response before it waits, so it
// goes outside the compression, which writes the last bytes at its end.
func (s *Server) hold(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer s.cat.Open()()

		next.ServeHTTP(w, r)

		if s.cat.Applying() {
			_ = http.NewResponseController(w).Flush()
		}
	})
}

func (s *Server) index() *deckindex.Index { return s.cat.Index() }

// chrome returns the parts that every page shows.
func (s *Server) chrome(w http.ResponseWriter, r *http.Request) web.Chrome {
	return web.Chrome{
		Feedback: s.feedback.Enabled(),
		Complete: web.WithMyFields(s.completions(), s.myFields(r.Context())),
		Lang:     s.pageLang(w, r),
		Reader:   s.reader(r),
		UserID:   userID(r.Context()),
	}
}

func (s *Server) syntaxPage(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, web.SyntaxPage(s.chrome(w, r)))
}

// syntaxHelp sends the search examples alone, for the Help dialog.
func (s *Server) syntaxHelp(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=3600")
	s.render(w, r, http.StatusOK, web.SyntaxHelp())
}

// healthApplyWait bounds the wait of a health check for its delta apply.
const healthApplyWait = 5 * time.Second

// health reports the index. The mklv warming service pings it every 10
// minutes, so each ping also applies the deck delta (ADR 0009). It waits for
// the apply, at most healthApplyWait: the rows apply only while a request is
// open (catalog.Catalog.Open), and at night no other request comes. A slow
// database or an error does not fail the check.
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), healthApplyWait)
	defer cancel()

	_, _ = s.cat.Apply(ctx)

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
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", htmlCache)
	}
	w.WriteHeader(status)

	if err := c.Render(r.Context(), w); err != nil {
		s.log.Error("render a page", "error", err, "path", r.URL.Path)
	}
}

// htmlCache is the Cache-Control of a page. A page shows the reader's own
// marks and the newest decks, so the browser asks again each time and no
// shared cache keeps it.
const htmlCache = "private, no-cache"

// labOverlay serves the lab page of the card art overlay composer.
func (s *Server) labOverlay(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, web.LabOverlayPage(s.chrome(w, r)))
}

// upperDeck sends the upper case deck URL of a QR code (/D/<ID>) to the deck
// page. A QR code stores capitals in a compact mode, so the deck list image
// writes the URL in capitals.
func upperDeck(w http.ResponseWriter, r *http.Request) {
	id, ok := deckID(r)
	if !ok {
		http.NotFound(w, r)

		return
	}

	http.Redirect(w, r, "/d/"+id, http.StatusMovedPermanently)
}
