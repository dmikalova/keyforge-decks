package server

import (
	"container/list"
	"context"
	"fmt"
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
	// cacheShort is the Cache-Control of the redirect from an old or missing
	// version.
	cacheShort = "public, max-age=3600"
)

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
	// remote draws an image in the render service. Nil draws it here. The
	// render service holds the slots of its draws.
	remote func(context.Context, decklist.Deck) ([]byte, error)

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

// imageSources returns the icons and the fonts of the images: the given
// ones, or the ones of the public bucket for nil.
func imageSources(
	icons decklist.Source,
	fonts func(context.Context) ([]*opentype.Font, error),
) (decklist.Source, func(context.Context) ([]*opentype.Font, error)) {
	if icons == nil {
		icons = decklist.BucketSource(&http.Client{Timeout: iconTimeout})
	}

	if fonts == nil {
		client := &http.Client{Timeout: fontTimeout}
		fonts = func(ctx context.Context) ([]*opentype.Font, error) {
			return decklist.FetchFonts(ctx, client)
		}
	}

	return icons, fonts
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

// get returns the WebP of d, from the cache or drawn.
func (m *images) get(ctx context.Context, d decklist.Deck) ([]byte, error) {
	return m.load(ctx, d.ID+"/"+m.version(d), func(ctx context.Context) ([]byte, error) {
		if m.remote != nil {
			return m.drawRemote(ctx, d)
		}

		return m.drawHere(ctx, d)
	})
}

// load returns the image of key from the cache, or from draw. One draw of
// a key serves every caller that waits for it.
func (m *images) load(
	ctx context.Context,
	key string,
	draw func(context.Context) ([]byte, error),
) ([]byte, error) {
	if b, ok := m.cached(key); ok {
		return b, nil
	}

	v, err, _ := m.group.Do(key, func() (any, error) {
		// The draw does not stop when the first caller goes away: the
		// other callers and the cache still want it.
		b, err := draw(context.WithoutCancel(ctx))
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

// drawHere draws the image in this process, in a slot.
func (m *images) drawHere(ctx context.Context, d decklist.Deck) ([]byte, error) {
	return m.inSlot(ctx, func(ctx context.Context) ([]byte, error) { return m.draw(ctx, d) })
}

// inSlot runs draw in a render slot, within renderTimeout.
func (m *images) inSlot(
	ctx context.Context,
	draw func(context.Context) ([]byte, error),
) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, renderTimeout)
	defer cancel()

	if err := m.slots.Acquire(ctx, 1); err != nil {
		return nil, err
	}

	defer m.slots.Release(1)

	return draw(ctx)
}

// drawRemote draws the image in the render service.
func (m *images) drawRemote(ctx context.Context, d decklist.Deck) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, remoteTimeout)
	defer cancel()

	return m.remote(ctx, d)
}

func (m *images) draw(ctx context.Context, d decklist.Deck) ([]byte, error) {
	r, err := m.renderer(ctx, d)
	if err != nil {
		return nil, err
	}

	img, err := r.Render(ctx, d, decklist.OG)
	if err != nil {
		return nil, fmt.Errorf("draw the deck list image: %w", err)
	}

	return encodeWebP(img)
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

// imageKind is one kind of deck image: the deck list or the pile.
type imageKind struct {
	name    string
	version func(*images, decklist.Deck) string
	get     func(*images, context.Context, decklist.Deck) ([]byte, error)
	url     func(id, version string) string
}

var (
	decklistKind = imageKind{
		name:    "deck list",
		version: (*images).version,
		get:     (*images).get,
		url: func(id, ver string) string {
			return web.DecklistURL(id, ver, web.DecklistWebP)
		},
	}
	pileKind = imageKind{
		name:    "pile",
		version: (*images).pileVersion,
		get:     (*images).pile,
		url:     web.PileURL,
	}
)

// deckImage serves an image of a deck: a WebP at the link preview size
// (decklist.OG). The deck list image is the link preview of a deck, the
// popover and the download. The pile image is the link preview of the home
// page. The image at its current version stays in caches for a year. Any
// other version, or none, redirects to the current version.
func (s *Server) deckImage(kind imageKind) http.HandlerFunc {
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
		ver := kind.version(s.images, d)

		// A link without the current version (an old link preview, a
		// GitHub page) goes to the current version. The redirect needs no
		// draw, and the caches keep the image at that address for a year.
		if r.URL.Query().Get("v") != ver {
			w.Header().Set("Cache-Control", cacheShort)
			http.Redirect(w, r, kind.url(id, ver), http.StatusFound)

			return
		}

		b, err := kind.get(s.images, r.Context(), d)
		if err != nil {
			s.log.Error("draw a deck image", "error", err, "kind", kind.name, "deck", id)
			w.Header().Set("Cache-Control", "no-store")
			http.Error(w, "the image is not available now", http.StatusServiceUnavailable)

			return
		}

		w.Header().Set("Content-Type", web.DecklistType)
		w.Header().Set("Content-Length", strconv.Itoa(len(b)))
		w.Header().Set("Cache-Control", cacheImmutable)
		w.Header().Set("ETag", `"`+ver+`"`)
		_, _ = w.Write(b)
	}
}

// homeDeck returns what the deck list image of the newest deck of res
// shows, or false if res has no deck.
func (s *Server) homeDeck(res *deckindex.Result) (decklist.Deck, bool) {
	if res == nil || len(res.Decks) == 0 {
		return decklist.Deck{}, false
	}

	x := s.index()

	dv, ok := x.Deck(res.Decks[0].ID)
	if !ok {
		return decklist.Deck{}, false
	}

	return s.decklist(x, dv), true
}

// searchOG returns the link preview of a search page. The home page shows
// the pile image of its first deck, the newest deck. A query page shows the
// Decks preview.
func (s *Server) searchOG(q string, res *deckindex.Result) *layout.OG {
	if q != "" {
		return nil
	}

	d, ok := s.homeDeck(res)
	if !ok {
		return nil
	}

	return web.PileOG(d.ID, s.images.pileVersion(d))
}

// WarmImages gets the icons of the deck list images, so the image versions
// cover the icon set. Then it draws the pile image of the newest deck, the
// link preview of the home page. Run it once at the start, in the
// background. Until it ends, the versions cover the deck and the layout
// only.
func (s *Server) WarmImages(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()

	if err := s.images.warm(ctx); err != nil {
		s.log.Warn("get the deck list icons", "error", err)
	}

	res, err := s.index().Search(ctx, "", 0, 1)
	if err != nil {
		s.log.Warn("find the newest deck", "error", err)

		return
	}

	d, ok := s.homeDeck(res)
	if !ok {
		return
	}

	start := s.now()

	if _, err := s.images.pile(ctx, d); err != nil {
		s.log.Warn("draw the home pile", "error", err)
	}

	s.log.Info("drew the home pile", "ms", s.now().Sub(start).Milliseconds())
}

// decklistOld sends an old PNG or JPEG path of a deck list image to the
// WebP.
func decklistOld(w http.ResponseWriter, r *http.Request) {
	u := "/d/" + url.PathEscape(r.PathValue("id")) + "/decklist." + web.DecklistWebP
	if r.URL.RawQuery != "" {
		u += "?" + r.URL.RawQuery
	}

	http.Redirect(w, r, u, http.StatusMovedPermanently)
}

// decklist returns what the deck list image of a deck shows, with its
// Menagerie packets.
func (s *Server) decklist(x *deckindex.Index, dv *deckindex.View) decklist.Deck {
	v := web.NewDeckView(web.Chrome{}, dv, x.HouseName)
	v.Packets = deckPackets(x, dv.ID)

	return v.Decklist()
}
