package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"golang.org/x/sync/semaphore"
	"golang.org/x/sync/singleflight"

	"github.com/dmikalova/keyforge-decks/internal/cardartoverlay"
	"github.com/dmikalova/keyforge-decks/internal/web"
)

const (
	// overlaySlots is the number of overlay images that draw at once.
	overlaySlots = 2
	// overlayCache is the most overlay images that the site keeps.
	overlayCache = 64
	// overlayScale is the size of an overlay image over 300 x 420, as
	// web.OverlayWidth and web.OverlayHeight give it.
	overlayScale = 2
)

// overlayImages draws the overlay images of the link previews and
// keeps the newest ones.
type overlayImages struct {
	comp  *cardartoverlay.Compositor
	slots *semaphore.Weighted
	group singleflight.Group

	mu    sync.Mutex
	cache map[string][]byte
}

func newOverlayImages(c *cardartoverlay.Compositor) *overlayImages {
	if c == nil {
		c = cardartoverlay.New(nil, cardartoverlay.Bucket+"cardart-overlay/v3/")
	}

	return &overlayImages{
		comp:  c,
		slots: semaphore.NewWeighted(overlaySlots),
		cache: map[string][]byte{},
	}
}

// get returns the WebP of the spec, drawn once.
func (e *overlayImages) get(
	ctx context.Context,
	key string,
	spec cardartoverlay.Spec,
) ([]byte, error) {
	e.mu.Lock()
	b, ok := e.cache[key]
	e.mu.Unlock()

	if ok {
		return b, nil
	}

	v, err, _ := e.group.Do(key, func() (any, error) {
		if err := e.slots.Acquire(ctx, 1); err != nil {
			return nil, fmt.Errorf("wait for a draw slot: %w", err)
		}
		defer e.slots.Release(1)

		img, err := e.comp.Compose(ctx, spec, overlayScale)
		if err != nil {
			return nil, err
		}

		b, err := encodeWebP(img)
		if err != nil {
			return nil, err
		}

		e.mu.Lock()
		if len(e.cache) >= overlayCache {
			e.cache = map[string][]byte{}
		}

		e.cache[key] = b
		e.mu.Unlock()

		return b, nil
	})
	if err != nil {
		return nil, fmt.Errorf("overlay image: %w", err)
	}

	b, ok = v.([]byte)
	if !ok {
		return nil, errors.New("overlay image: no bytes")
	}

	return b, nil
}

// overlayImage serves the overlay image of a card view of a deck
// (web.OverlayURL), for the link preview of a card link.
func (s *Server) overlayImage(w http.ResponseWriter, r *http.Request) {
	id, ok := deckID(r)
	if !ok {
		http.NotFound(w, r)

		return
	}

	x := s.index()

	d, ok := x.Deck(id)
	if !ok {
		http.NotFound(w, r)

		return
	}

	v := web.NewDeckView(web.Chrome{}, d, x.HouseName)
	v.AddCardViews(web.CardData{HouseName: x.HouseName, Sets: x.Sets()})

	t, ok := v.CardTemplate(r.PathValue("view"))
	if !ok || t.Overlay == nil {
		http.NotFound(w, r)

		return
	}

	e := t.Overlay
	spec := cardartoverlay.Spec{
		Card: e.Card, House: e.House, Amber: e.Amber, Icons: e.Icons,
		Gigantic: e.Gigantic, Logo: e.Logo, Was: e.Was, Type: e.Type, Redraw: e.Redraw,
		Accolades: e.Accolades,
	}

	b, err := s.overlay.get(r.Context(), e.ImageID(), spec)
	if err != nil {
		if errors.Is(err, cardartoverlay.ErrNotFound) {
			http.NotFound(w, r)

			return
		}

		s.log.Warn("overlay image", "deck", id, "err", err)
		http.Error(w, "The image cannot be drawn now.", http.StatusServiceUnavailable)

		return
	}

	w.Header().Set("Content-Type", web.OverlayType)
	w.Header().Set("Cache-Control", cardViewAge)
	_, _ = w.Write(b)
}
