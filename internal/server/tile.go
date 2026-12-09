package server

import (
	"context"
	"errors"
	"image"
	"net/http"

	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/keyforge-ui/decklist"
	kfpreview "github.com/dmikalova/keyforge-ui/preview"
	"github.com/dmikalova/mklv-ui/preview"

	"github.com/dmikalova/keyforge-decks/internal/web"
)

// tileCacheSize is the number of seeds whose random tile the site keeps,
// in kfpreview.RandomTile in the site. A pair is about 59 KB (a 56 KB
// JPEG and a 3 KB mask), so a full cache is about 15 MB. The render
// service keeps no tile.
const tileCacheSize = 256

// tileQuery is the order of the decks for a random tile: the index order,
// oldest first. The search steps to an offset in this order at once.
const tileQuery = "order:asc"

// errNoTileDeck is the error of a seed that finds no deck.
var errNoTileDeck = errors.New("no deck for the random tile")

// tileOffset returns the place of the deck of a seed in n decks: a hash of
// the seed, so near seeds give decks far apart.
func tileOffset(seed, n int) int {
	if n <= 0 {
		return 0
	}

	// splitmix64
	z := uint64(seed) + 0x9e3779b97f4a7c15
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	z ^= z >> 31

	return int(z % uint64(n))
}

// tileLayers returns the picture and the mask of the random tile of a
// seed: the deck list image of a deck that the seed picks. The site picks
// the deck, and the render service draws the tile. Without a render
// service, the site draws it.
func (s *Server) tileLayers(ctx context.Context, seed int) (jpg, mask []byte, err error) {
	d, err := s.tileDeck(ctx, seed)
	if err != nil {
		return nil, nil, err
	}

	if s.remoteTile != nil {
		ctx, cancel := context.WithTimeout(ctx, remoteTimeout)
		defer cancel()

		return s.remoteTile(ctx, d)
	}

	return s.images.tile(ctx, d)
}

// tileDeck returns the deck of a seed, with its Menagerie packets.
func (s *Server) tileDeck(ctx context.Context, seed int) (decklist.Deck, error) {
	x := s.index()

	res, err := s.search(ctx, tileQuery, tileOffset(seed, x.Header().Decks), 1)
	if err != nil {
		return decklist.Deck{}, err
	}

	if len(res.Decks) == 0 {
		// The header counts more decks than the search finds.
		res, err = s.search(ctx, tileQuery, tileOffset(seed, res.Total), 1)
		if err != nil {
			return decklist.Deck{}, err
		}
	}

	if len(res.Decks) == 0 {
		return decklist.Deck{}, errNoTileDeck
	}

	dv, ok := x.Deck(res.Decks[0].ID)
	if !ok {
		return decklist.Deck{}, errNoTileDeck
	}

	return s.decklist(x, dv), nil
}

// tile draws the random tile of a deck in a draw slot: the deck list
// image at the tile size, with round corners, in the Decks look of
// keyforge-ui.
func (m *images) tile(ctx context.Context, d decklist.Deck) (jpg, mask []byte, err error) {
	ctx, cancel := context.WithTimeout(ctx, renderTimeout)
	defer cancel()

	if err := m.slots.Acquire(ctx, 1); err != nil {
		return nil, nil, err
	}

	defer m.slots.Release(1)

	r, err := m.renderer(ctx, d)
	if err != nil {
		return nil, nil, err
	}

	img, err := r.Render(ctx, d, decklist.Tile)
	if err != nil {
		return nil, nil, err
	}

	app, _ := kfui.AppByID(kfui.Decks)

	spec, err := kfpreview.Spec(ctx, app, kfpreview.Look{
		Draw: func([]image.Image) preview.Art { return kfpreview.RoundPicture(img) },
	}, nil)
	if err != nil {
		return nil, nil, err
	}

	return kfpreview.TileLayer(spec)
}

// randomDecklist serves kfui.RandomDecklistPath, the Decks tile of the
// landing page: a redirect to the deck list image of the deck of the seed
// in the query, at its versioned URL. The image is the deck page image,
// so the caches share it. The redirect stays in the caches for an hour
// only, because the deck of a seed changes as the index grows. A request
// without a seed gets a random seed, and no cache keeps the answer. A
// seed that is not a number from 0 to kfui.TileSeeds-1 gets a 404.
func (s *Server) randomDecklist(w http.ResponseWriter, r *http.Request) {
	seed, cc := kfui.RandomTileSeed(), "no-store"

	if v := r.URL.Query().Get(kfui.TileSeedParam); v != "" {
		n, ok := kfui.ParseTileSeed(v)
		if !ok {
			http.NotFound(w, r)

			return
		}

		seed, cc = n, cacheShort
	}

	d, err := s.tileDeck(r.Context(), seed)
	if err != nil {
		s.log.Error("pick the deck of a random deck list", "error", err, "seed", seed)
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, "the image is not available now", http.StatusServiceUnavailable)

		return
	}

	w.Header().Set("Cache-Control", cc)
	http.Redirect(
		w,
		r,
		web.DecklistURL(d.ID, s.images.version(d), web.DecklistWebP),
		http.StatusFound,
	)
}
