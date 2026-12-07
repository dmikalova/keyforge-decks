package server

import (
	"context"
	"errors"
	"image"

	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/keyforge-ui/decklist"
	kfpreview "github.com/dmikalova/keyforge-ui/preview"
	"github.com/dmikalova/mklv-ui/preview"
)

// tileCacheSize is the number of seeds whose random tile the server keeps.
// A pair is about 60 KB, so a full cache is about 15 MB.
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

// tileSpec returns the random tile of a seed: the deck list image of a deck
// that the seed picks, with round corners, in the Decks look of
// keyforge-ui.
func (s *Server) tileSpec(ctx context.Context, seed int) (preview.Spec, error) {
	x := s.index()

	res, err := s.search(ctx, tileQuery, tileOffset(seed, x.Header().Decks), 1)
	if err != nil {
		return preview.Spec{}, err
	}

	if len(res.Decks) == 0 {
		// The header counts more decks than the search finds.
		res, err = s.search(ctx, tileQuery, tileOffset(seed, res.Total), 1)
		if err != nil {
			return preview.Spec{}, err
		}
	}

	if len(res.Decks) == 0 {
		return preview.Spec{}, errNoTileDeck
	}

	dv, ok := x.Deck(res.Decks[0].ID)
	if !ok {
		return preview.Spec{}, errNoTileDeck
	}

	d := s.decklist(x, dv)

	r, err := s.images.renderer(ctx, d)
	if err != nil {
		return preview.Spec{}, err
	}

	img, err := r.Render(ctx, d, decklist.Tile)
	if err != nil {
		return preview.Spec{}, err
	}

	app, _ := kfui.AppByID(kfui.Decks)

	return kfpreview.Spec(ctx, app, kfpreview.Look{
		Draw: func([]image.Image) preview.Art { return kfpreview.RoundPicture(img) },
	}, nil)
}
