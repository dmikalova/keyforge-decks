package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dmikalova/keyforge-ui/decklist"
	"golang.org/x/image/font/opentype"

	"github.com/dmikalova/keyforge-decks/internal/web"
)

// The render service draws the deck list images for the main service, so a
// burst of image requests does not take the CPU of the pages. It runs the
// same image as the site, with MODE=render. The main service posts the deck
// as JSON to RenderPath, with a Google ID token. IAM lets only the main
// service call it (infrastructure ADR 0011).
const (
	// RenderPath is the route of the render service that draws an image.
	RenderPath = "/render"
	// TilePath is the route of the render service that draws a random tile
	// of the landing page.
	TilePath = "/render/tile"
	// remoteTimeout bounds a draw in the render service: a new instance, the
	// wait for a slot, the icons and the draw.
	remoteTimeout = 30 * time.Second
	// maxDeckBytes bounds the JSON of a deck. A deck is about 4 KB.
	maxDeckBytes = 1 << 20
	// maxImageBytes bounds the image from the render service. An image is
	// about 670 KB.
	maxImageBytes = 16 << 20
)

// errRender is the error of a draw that the render service refused.
var errRender = errors.New("the render service did not draw the image")

// RenderOptions configure a Render.
type RenderOptions struct {
	Logger *slog.Logger
	// Icons gives the icons of the images. Nil means the public bucket.
	Icons decklist.Source
	// Fonts gets the fallback fonts of a deck name. Nil means
	// decklist.FetchFonts from the public bucket.
	Fonts func(context.Context) ([]*opentype.Font, error)
}

// Render serves the render service: it draws the deck list image of a deck
// that it gets as JSON. It keeps no image: the main service caches them.
type Render struct {
	images *images
	log    *slog.Logger
}

// NewRender returns a Render.
func NewRender(o RenderOptions) *Render {
	log := o.Logger
	if log == nil {
		log = slog.Default()
	}

	icons, fonts := imageSources(o.Icons, o.Fonts)

	return &Render{images: newImages(icons, fonts, 0), log: log}
}

// Warm gets the icons of the images, so the first image does not wait for
// them. Run it once at the start, in the background.
func (rs *Render) Warm(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()

	if err := rs.images.warm(ctx); err != nil {
		rs.log.Warn("get the deck list icons", "error", err)
	}
}

// Handler returns the routes of the render service.
func (rs *Render) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+RenderPath, rs.render)
	mux.HandleFunc("POST "+TilePath, rs.tile)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, "ok render\n")
	})

	return mux
}

// readDeck reads the deck of a render request. It answers 400 and returns
// false for a body that is not a deck.
func readDeck(w http.ResponseWriter, r *http.Request) (decklist.Deck, bool) {
	var d decklist.Deck

	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxDeckBytes))
	if err := dec.Decode(&d); err != nil || d.ID == "" {
		http.Error(w, "the body is not a deck", http.StatusBadRequest)

		return d, false
	}

	return d, true
}

func (rs *Render) render(w http.ResponseWriter, r *http.Request) {
	d, ok := readDeck(w, r)
	if !ok {
		return
	}

	start := time.Now()

	b, err := rs.images.get(r.Context(), d)
	if err != nil {
		rs.log.Error("draw a deck list image", "error", err, "deck", d.ID)
		http.Error(w, "the image is not available now", http.StatusServiceUnavailable)

		return
	}

	rs.log.Info("drew a deck list image", "deck", d.ID, "ms", time.Since(start).Milliseconds())

	w.Header().Set("Content-Type", web.DecklistType)
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	_, _ = w.Write(b)
}

// RemoteRender returns a draw in the render service at base. The client
// adds the ID token of the render service.
func RemoteRender(
	client *http.Client,
	base string,
) func(context.Context, decklist.Deck) ([]byte, error) {
	target := strings.TrimSuffix(base, "/") + RenderPath

	return func(ctx context.Context, d decklist.Deck) ([]byte, error) {
		return post(ctx, client, target, d, web.DecklistType)
	}
}

// tileBody is the answer of TilePath: the picture and the mask of a
// random tile (kfpreview.TileLayer).
type tileBody struct {
	JPEG []byte `json:"jpeg"`
	Mask []byte `json:"mask"`
}

// tile draws the random tile of a deck that it gets as JSON. It keeps no
// tile: the site caches them.
func (rs *Render) tile(w http.ResponseWriter, r *http.Request) {
	d, ok := readDeck(w, r)
	if !ok {
		return
	}

	start := time.Now()

	jpg, mask, err := rs.images.tile(r.Context(), d)
	if err != nil {
		rs.log.Error("draw a random tile", "error", err, "deck", d.ID)
		http.Error(w, "the tile is not available now", http.StatusServiceUnavailable)

		return
	}

	rs.log.Info("drew a random tile", "deck", d.ID, "ms", time.Since(start).Milliseconds())

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(tileBody{JPEG: jpg, Mask: mask})
}

// post sends a deck to a route of the render service and returns the body
// of a 200 answer with the content type want, up to maxImageBytes.
func post(
	ctx context.Context,
	client *http.Client,
	target string,
	d decklist.Deck,
	want string,
) ([]byte, error) {
	body, err := json.Marshal(d)
	if err != nil {
		return nil, fmt.Errorf("encode the deck: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("call the render service: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != want {
		return nil, fmt.Errorf("%w: status %d", errRender, resp.StatusCode)
	}

	b, err := io.ReadAll(io.LimitReader(resp.Body, maxImageBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read the answer: %w", err)
	}

	if len(b) > maxImageBytes {
		return nil, fmt.Errorf("%w: the answer is too large", errRender)
	}

	return b, nil
}

// RemoteTile returns a draw of a random tile in the render service at
// base. The client adds the ID token of the render service.
func RemoteTile(
	client *http.Client,
	base string,
) func(context.Context, decklist.Deck) (jpg, mask []byte, err error) {
	target := strings.TrimSuffix(base, "/") + TilePath

	return func(ctx context.Context, d decklist.Deck) ([]byte, []byte, error) {
		b, err := post(ctx, client, target, d, "application/json")
		if err != nil {
			return nil, nil, err
		}

		var t tileBody
		if err := json.Unmarshal(b, &t); err != nil || len(t.JPEG) == 0 || len(t.Mask) == 0 {
			return nil, nil, fmt.Errorf("%w: the tile is not complete", errRender)
		}

		return t.JPEG, t.Mask, nil
	}
}
