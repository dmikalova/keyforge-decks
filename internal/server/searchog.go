package server

import (
	"context"
	"image"
	"net/http"
	"strconv"

	"github.com/dmikalova/keyforge-data/deckindex"
	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/keyforge-ui/decklist"
	kfpreview "github.com/dmikalova/keyforge-ui/preview"
	"github.com/dmikalova/mklv-ui/layout"
	"github.com/dmikalova/mklv-ui/preview"

	"github.com/dmikalova/keyforge-decks/internal/web"
)

// searchOGLayout is the part of the search preview version that changes
// with the layout of the image.
const searchOGLayout = "s1"

// maxSubtitle bounds the query text of a search preview.
const maxSubtitle = 160

// searchOGVersion returns the version of the search preview with the pile
// of d.
func (m *images) searchOGVersion(d decklist.Deck) string {
	return searchOGLayout + "-" + m.version(d)
}

// searchOG returns the link preview of a search page or a browse page: the
// Decks preview of keyforge-ui with the page text as its subtitle and the
// pile of the newest deck of res as its picture. A page without decks has
// the static Decks preview.
func (s *Server) searchOG(q string, res *deckindex.Result) *layout.OG {
	d, ok := s.homeDeck(res)
	if !ok {
		return nil
	}

	return web.SearchOG(q, d.ID, s.images.searchOGVersion(d))
}

// searchSubtitle returns the subtitle of the search preview of q: the app
// line for the home page, the heading of a browse page, or the query.
func (s *Server) searchSubtitle(q string) string {
	app, _ := kfui.AppByID(kfui.Decks)
	if q == "" {
		return app.Description
	}

	if b, ok := s.browseOf(q); ok && b.heading != "" {
		return b.heading
	}

	sub := "Search: " + canonical(s.index(), q)
	if len(sub) > maxSubtitle {
		sub = sub[:maxSubtitle-3] + "..."
	}

	return sub
}

// searchOGImage serves the search preview (web.SearchOGPath): ?q= is the
// query of the page and ?d= the deck of the pile. The image at its current
// version stays in caches for a year. Any other version redirects to the
// current version.
func (s *Server) searchOGImage(w http.ResponseWriter, r *http.Request) {
	qs := r.URL.Query()
	q, id := qs.Get("q"), qs.Get("d")
	x := s.index()

	if len(q) > maxQuery {
		http.NotFound(w, r)

		return
	}

	if _, err := x.Parse(q); err != nil {
		http.NotFound(w, r)

		return
	}

	dv, ok := x.Deck(id)
	if !ok {
		http.NotFound(w, r)

		return
	}

	d := s.decklist(x, dv)
	ver := s.images.searchOGVersion(d)

	if qs.Get("v") != ver {
		w.Header().Set("Cache-Control", cacheShort)
		http.Redirect(w, r, web.SearchOGURL(q, d.ID, ver), http.StatusFound)

		return
	}

	sub := s.searchSubtitle(q)

	b, err := s.images.load(r.Context(), "og/"+ver+"/"+d.ID+"/"+sub,
		func(ctx context.Context) ([]byte, error) {
			return s.images.inSlot(ctx, func(ctx context.Context) ([]byte, error) {
				return s.images.drawSearchOG(ctx, d, sub)
			})
		})
	if err != nil {
		s.log.Error("draw a search preview", "error", err, "deck", id)
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, "the image is not available now", http.StatusServiceUnavailable)

		return
	}

	w.Header().Set("Content-Type", web.DecklistType)
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	w.Header().Set("Cache-Control", cacheImmutable)
	_, _ = w.Write(b)
}

// drawSearchOG draws the Decks preview with sub and the pile of d.
func (m *images) drawSearchOG(ctx context.Context, d decklist.Deck, sub string) ([]byte, error) {
	pile, err := m.pileLayer(ctx, d)
	if err != nil {
		return nil, err
	}

	app, _ := kfui.AppByID(kfui.Decks)
	look := kfpreview.Look{
		Subtitle: sub,
		Draw:     func([]image.Image) preview.Art { return kfpreview.Picture(pile) },
	}

	spec, err := kfpreview.Spec(ctx, app, look, nil)
	if err != nil {
		return nil, err
	}

	img, err := preview.Render(spec, preview.OG)
	if err != nil {
		return nil, err
	}

	return encodeWebP(img)
}
