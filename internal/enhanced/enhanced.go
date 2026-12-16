// Package enhanced draws the enhanced image of a card copy on the server:
// the Master Vault card image with the generated layers of the bonus icons,
// the house badges, the printed Æmber and the house logo of a maverick. It
// is a port of static/js/enhance.js of the site, which draws the same image
// in the browser. A link preview of a card view needs it, because a link
// preview runs no script.
package enhanced

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/png" // The house circles are PNG.
	"io"
	"net/http"
	"sync"
	"time"

	_ "golang.org/x/image/webp" // The card images and the layers are WebP.
)

// Bucket is the image folder of the public bucket.
const Bucket = "https://storage.googleapis.com/mklv-keyforge-cards-public/images/"

const (
	// layoutAge is how long the compositor keeps the layout.
	layoutAge = 10 * time.Minute
	// maxImages is the most decoded images that the compositor keeps.
	maxImages = 128
	// maxBody is the largest image or layout that the compositor reads.
	maxBody = 8 << 20
)

// ErrNotFound is the error of an image or a layout that the bucket does
// not have.
var ErrNotFound = errors.New("not found")

// Spec is what the image of a copy is drawn from (web.EnhanceSpec): the
// card image URL, the house of the copy, the printed Æmber, the bonus icons
// in the Master Vault order, whether the card is gigantic, and for a logo
// swap the deck house (Logo), the house of the image (Was) and the card
// type.
type Spec struct {
	Card     string
	House    string
	Amber    int
	Icons    []string
	Gigantic bool
	Logo     string
	Was      string
	Type     string
}

// Compositor draws enhanced images. It keeps the layout and the images
// that it loads. It is safe for concurrent use.
type Compositor struct {
	client  *http.Client
	sprites string
	circles string

	mu       sync.Mutex
	layout   *Layout
	layoutAt time.Time
	images   map[string]image.Image
}

// New returns a compositor that loads the layers of the folder sprites
// (Bucket + "enhance/v3/") with client.
func New(client *http.Client, sprites string) *Compositor {
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}

	return &Compositor{
		client:  client,
		sprites: sprites,
		circles: Bucket + "enhance/v2/circle/",
		images:  map[string]image.Image{},
	}
}

// WithCircles sets the folder of the house circles, for a test.
func (c *Compositor) WithCircles(dir string) *Compositor {
	c.circles = dir

	return c
}

// point is a point on the card canvas.
type point struct{ x, y float64 }

// Pt is a point of a polygon of the layout, in Master Vault px of the logo
// box.
type Pt struct {
	X float64 `json:"X"`
	Y float64 `json:"Y"`
}

// Rect is a box of the layout in Master Vault px.
type Rect struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// Layout is layout.json of the layer folder: the build, the card size, the
// boxes of the places and the logo, the polygons and the layer names.
type Layout struct {
	Build string `json:"build"`
	MV    struct {
		W float64 `json:"w"`
		H float64 `json:"h"`
	} `json:"mv"`
	Cell struct {
		X float64   `json:"x"`
		Y []float64 `json:"y"`
		W float64   `json:"w"`
		H float64   `json:"h"`
	} `json:"cell"`
	Badge struct {
		X float64 `json:"x"`
		Y float64 `json:"y"`
		R float64 `json:"r"`
	} `json:"badge"`
	Logo      *Rect           `json:"logo"`
	Banners   map[string][]Pt `json:"banners"`
	Cuts      map[string][]Pt `json:"cuts"`
	Maverick  *Rect           `json:"maverick"`
	Mavericks map[string]Rect `json:"mavericks"`
	Layers    []string        `json:"layers"`

	has map[string]bool
}

// Has reports whether the layout has the layer name.
func (l *Layout) Has(name string) bool { return l.has[name] }

// loadLayout returns the layout, loaded at most layoutAge ago.
func (c *Compositor) loadLayout(ctx context.Context) (*Layout, error) {
	c.mu.Lock()
	l, at := c.layout, c.layoutAt
	c.mu.Unlock()

	if l != nil && time.Since(at) < layoutAge {
		return l, nil
	}

	b, err := c.fetch(ctx, c.sprites+"layout.json")
	if err != nil {
		return nil, fmt.Errorf("layout: %w", err)
	}

	l = &Layout{}
	if err := json.Unmarshal(b, l); err != nil {
		return nil, fmt.Errorf("layout: %w", err)
	}

	if len(l.Cell.Y) < places || l.MV.W <= 0 || l.MV.H <= 0 {
		return nil, errors.New("layout: no card size or places")
	}

	l.has = make(map[string]bool, len(l.Layers))
	for _, n := range l.Layers {
		l.has[n] = true
	}

	c.mu.Lock()
	if c.layout == nil || c.layout.Build != l.Build {
		c.images = map[string]image.Image{}
	}

	c.layout, c.layoutAt = l, time.Now()
	c.mu.Unlock()

	return l, nil
}

// image loads and decodes the image at url, once.
func (c *Compositor) image(ctx context.Context, url string) (image.Image, error) {
	c.mu.Lock()
	m, ok := c.images[url]
	c.mu.Unlock()

	if ok {
		return m, nil
	}

	b, err := c.fetch(ctx, url)
	if err != nil {
		return nil, err
	}

	m, _, err = image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", url, err)
	}

	c.mu.Lock()
	if len(c.images) >= maxImages {
		c.images = map[string]image.Image{}
	}

	c.images[url] = m
	c.mu.Unlock()

	return m, nil
}

func (c *Compositor) fetch(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("request %s: %w", url, err)
	}

	res, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("get %s: %w", url, err)
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("%s: %w", url, ErrNotFound)
	}

	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("get %s: status %d", url, res.StatusCode)
	}

	b, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", url, err)
	}

	return b, nil
}
