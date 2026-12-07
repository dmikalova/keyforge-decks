package server

import (
	"container/list"
	"context"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-ui/decklist"
	"github.com/dmikalova/mklv-ui/layout"
	"golang.org/x/image/font/opentype"
	"golang.org/x/sync/semaphore"
	"golang.org/x/sync/singleflight"

	"github.com/dmikalova/keyforge-decks/internal/web"
)

const (
	// renderSlots is the number of deck list images that draw at once. A
	// render takes about 100 ms of one CPU at the print size.
	renderSlots = 2
	// renderTimeout bounds the wait for a slot, the icons and the draw.
	renderTimeout = 15 * time.Second
	// iconTimeout bounds one get of an icon from the bucket.
	iconTimeout = 10 * time.Second
	// fontTimeout bounds the get of the fallback fonts, about 5 MB.
	fontTimeout = 30 * time.Second
	// imageCacheBytes bounds the image cache.
	imageCacheBytes = 48 << 20
	// cacheImmutable is the Cache-Control of an image at its current
	// version: the version changes with the image.
	cacheImmutable = "public, max-age=31536000, immutable"
	// cacheShort is the Cache-Control of an image at an old or missing
	// version.
	cacheShort = "public, max-age=3600"
)

// HomeDeck is the deck whose deck list image is the link preview of the
// home page.
const HomeDeck = "70dd0a22-4966-4a3b-92cd-a5d150e74958"

// images draws the deck list images, keeps the recent ones, and lets one
// draw of an image serve every request that waits for it.
type images struct {
	icons *decklist.Icons
	r     *decklist.Renderer
	// fonts gets the fallback fonts of a deck name, once a name needs them.
	fonts     func(context.Context) ([]*opentype.Font, error)
	fmu       sync.Mutex
	withFonts *decklist.Renderer
	slots     *semaphore.Weighted
	group     singleflight.Group

	mu    sync.Mutex
	lru   *list.List
	byKey map[string]*list.Element
	bytes int
	limit int
}

type imageEntry struct {
	key string
	b   []byte
}

func newImages(
	src decklist.Source,
	fonts func(context.Context) ([]*opentype.Font, error),
	limit int,
) *images {
	icons := decklist.NewIcons(src)

	return &images{
		icons: icons,
		r:     decklist.New(icons),
		fonts: fonts,
		slots: semaphore.NewWeighted(renderSlots),
		lru:   list.New(),
		byKey: map[string]*list.Element{},
		limit: limit,
	}
}

// get returns the image of d in the file type ext, from the cache or drawn.
func (m *images) get(ctx context.Context, d decklist.Deck, ext string) ([]byte, error) {
	key := d.ID + "/" + m.version(d) + "." + ext

	if b, ok := m.cached(key); ok {
		return b, nil
	}

	v, err, _ := m.group.Do(key, func() (any, error) {
		// The draw does not stop when the first caller goes away: the
		// other callers and the cache still want it.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), renderTimeout)
		defer cancel()

		if err := m.slots.Acquire(ctx, 1); err != nil {
			return nil, err
		}

		defer m.slots.Release(1)

		b, err := m.draw(ctx, d, ext)
		if err != nil {
			return nil, err
		}

		m.put(key, b)

		return b, nil
	})
	if err != nil {
		return nil, err
	}

	b, _ := v.([]byte)

	return b, nil
}

func (m *images) draw(ctx context.Context, d decklist.Deck, ext string) ([]byte, error) {
	r, err := m.renderer(ctx, d)
	if err != nil {
		return nil, err
	}

	if ext == web.DecklistPNG {
		return r.PNG(ctx, d, decklist.Print)
	}

	return r.JPEG(ctx, d, decklist.OG, decklist.OGLimit)
}

// version returns the version of the image of d: the deck, the layout and
// the icon set.
func (m *images) version(d decklist.Deck) string { return m.r.Version(d) }

// renderer returns the renderer for d: with the fallback fonts if the deck
// name needs them. It gets the fonts once. A failed get is not kept, so
// the next image tries again, and no image without the fonts is cached.
func (m *images) renderer(ctx context.Context, d decklist.Deck) (*decklist.Renderer, error) {
	if !decklist.NeedsFallback(d.Name) {
		return m.r, nil
	}

	m.fmu.Lock()
	defer m.fmu.Unlock()

	if m.withFonts == nil {
		fonts, err := m.fonts(ctx)
		if err != nil {
			return nil, err
		}

		m.withFonts = decklist.New(m.icons, fonts...)
	}

	return m.withFonts, nil
}

// warm gets every icon that an image can show, so the image version
// covers the icon set.
func (m *images) warm(ctx context.Context) error {
	houses, sets := web.IconSlugs()

	return m.icons.Warm(ctx, decklist.IconPaths(houses, sets))
}

func (m *images) cached(key string) ([]byte, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	e, ok := m.byKey[key]
	if !ok {
		return nil, false
	}

	m.lru.MoveToFront(e)

	ent, _ := e.Value.(imageEntry)

	return ent.b, true
}

func (m *images) put(key string, b []byte) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.byKey[key]; ok || len(b) > m.limit {
		return
	}

	m.byKey[key] = m.lru.PushFront(imageEntry{key, b})
	m.bytes += len(b)

	for m.bytes > m.limit {
		e := m.lru.Back()
		ent, _ := e.Value.(imageEntry)
		m.lru.Remove(e)
		delete(m.byKey, ent.key)
		m.bytes -= len(ent.b)
	}
}

// decklistImage serves the deck list image of a deck: a JPEG at the link
// preview size, or a PNG at the print size. The image at its current
// version stays in caches for a year. Any other version gets the current
// image with a short cache.
func (s *Server) decklistImage(ext string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := deckID(r)
		if !ok || id != r.PathValue("id") {
			http.NotFound(w, r)

			return
		}

		x := s.index()

		dv, ok := x.Deck(id)
		if !ok {
			http.NotFound(w, r)

			return
		}

		d := s.decklist(x, dv)
		ver := s.images.version(d)

		b, err := s.images.get(r.Context(), d, ext)
		if err != nil {
			s.log.Error("draw a deck list image", "error", err, "deck", id, "type", ext)
			w.Header().Set("Cache-Control", "no-store")
			http.Error(w, "the image is not available now", http.StatusServiceUnavailable)

			return
		}

		cc := cacheShort
		if r.URL.Query().Get("v") == ver {
			cc = cacheImmutable
		}

		typ := map[string]string{
			web.DecklistJPEG: "image/jpeg", web.DecklistPNG: "image/png",
		}[ext]

		w.Header().Set("Content-Type", typ)
		w.Header().Set("Content-Length", strconv.Itoa(len(b)))
		w.Header().Set("Cache-Control", cc)
		w.Header().Set("ETag", `"`+ver+`"`)
		_, _ = w.Write(b)
	}
}

// homeOG returns the link preview of the home page: the deck list image of
// HomeDeck, or nil for the Decks preview if the index does not have it.
func (s *Server) homeOG() *layout.OG {
	x := s.index()

	dv, ok := x.Deck(HomeDeck)
	if !ok {
		return nil
	}

	d := s.decklist(x, dv)

	return web.DecklistOG(d.ID, d.Name, s.images.version(d))
}

// searchOG returns the link preview of a search page: the home deck list
// image on the home page, and the Decks preview on a query.
func (s *Server) searchOG(q string) *layout.OG {
	if q != "" {
		return nil
	}

	return s.homeOG()
}

// WarmImages gets the icons of the deck list images, so the image versions
// cover the icon set. Then it draws the deck page images of the home deck,
// the most visited deck. Run it once at the start, in the background. Until
// it ends, the versions cover the deck and the layout only.
func (s *Server) WarmImages(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()

	if err := s.images.warm(ctx); err != nil {
		s.log.Warn("get the deck list icons", "error", err)
	}

	x := s.index()

	dv, ok := x.Deck(HomeDeck)
	if !ok {
		return
	}

	d := s.decklist(x, dv)
	start := s.now()

	for _, ext := range []string{web.DecklistJPEG, web.DecklistPNG} {
		if _, err := s.images.get(ctx, d, ext); err != nil {
			s.log.Warn("draw the home deck list", "type", ext, "error", err)
		}
	}

	s.log.Info("drew the home deck lists", "ms", s.now().Sub(start).Milliseconds())
}

// decklistWebP sends the old WebP path of a deck list image to the PNG.
func decklistWebP(w http.ResponseWriter, r *http.Request) {
	u := "/d/" + url.PathEscape(r.PathValue("id")) + "/decklist." + web.DecklistPNG
	if r.URL.RawQuery != "" {
		u += "?" + r.URL.RawQuery
	}

	http.Redirect(w, r, u, http.StatusMovedPermanently)
}

// decklist returns what the deck list image of a deck shows, with its
// Menagerie packets.
func (s *Server) decklist(x *deckindex.Index, dv *deckindex.View) decklist.Deck {
	v := web.NewDeckView(web.Chrome{}, dv, x.HouseName)
	v.Packets = deckPackets(dv, s.cards.Data())

	return v.Decklist()
}
