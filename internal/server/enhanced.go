package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"golang.org/x/sync/semaphore"
	"golang.org/x/sync/singleflight"

	"github.com/dmikalova/keyforge-decks/internal/enhanced"
	"github.com/dmikalova/keyforge-decks/internal/web"
)

const (
	// enhancedSlots is the number of enhanced images that draw at once.
	enhancedSlots = 2
	// enhancedCache is the most enhanced images that the site keeps.
	enhancedCache = 64
	// enhancedScale is the size of an enhanced image over 300 x 420, as
	// web.EnhancedWidth and web.EnhancedHeight give it.
	enhancedScale = 2
)

// enhancedImages draws the enhanced card images of the link previews and
// keeps the newest ones.
type enhancedImages struct {
	comp  *enhanced.Compositor
	slots *semaphore.Weighted
	group singleflight.Group

	mu    sync.Mutex
	cache map[string][]byte
}

func newEnhancedImages(c *enhanced.Compositor) *enhancedImages {
	if c == nil {
		c = enhanced.New(nil, enhanced.Bucket+"enhance/v3/")
	}

	return &enhancedImages{
		comp:  c,
		slots: semaphore.NewWeighted(enhancedSlots),
		cache: map[string][]byte{},
	}
}

// get returns the WebP of the spec, drawn once.
func (e *enhancedImages) get(ctx context.Context, key string, spec enhanced.Spec) ([]byte, error) {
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

		img, err := e.comp.Compose(ctx, spec, enhancedScale)
		if err != nil {
			return nil, err
		}

		b, err := encodeWebP(img)
		if err != nil {
			return nil, err
		}

		e.mu.Lock()
		if len(e.cache) >= enhancedCache {
			e.cache = map[string][]byte{}
		}

		e.cache[key] = b
		e.mu.Unlock()

		return b, nil
	})
	if err != nil {
		return nil, fmt.Errorf("enhanced image: %w", err)
	}

	b, ok = v.([]byte)
	if !ok {
		return nil, errors.New("enhanced image: no bytes")
	}

	return b, nil
}

// enhancedImage serves the enhanced image of a card view of a deck
// (web.EnhancedURL), for the link preview of a card link.
func (s *Server) enhancedImage(w http.ResponseWriter, r *http.Request) {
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
	if !ok || t.Enhance == nil {
		http.NotFound(w, r)

		return
	}

	e := t.Enhance
	spec := enhanced.Spec{
		Card: e.Card, House: e.House, Amber: e.Amber, Icons: e.Icons,
		Gigantic: e.Gigantic, Logo: e.Logo, Was: e.Was, Type: e.Type, Redraw: e.Redraw,
	}

	b, err := s.enhanced.get(r.Context(), e.ImageID(), spec)
	if err != nil {
		if errors.Is(err, enhanced.ErrNotFound) {
			http.NotFound(w, r)

			return
		}

		s.log.Warn("enhanced image", "deck", id, "err", err)
		http.Error(w, "The image cannot be drawn now.", http.StatusServiceUnavailable)

		return
	}

	w.Header().Set("Content-Type", web.EnhancedType)
	w.Header().Set("Cache-Control", cardViewAge)
	_, _ = w.Write(b)
}
