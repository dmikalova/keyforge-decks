package server

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"io/fs"
	"math"
	"sync"

	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/keyforge-ui/decklist"
	"github.com/dmikalova/mklv-ui/preview"
	"golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
	"golang.org/x/image/webp"
)

// pileScale is the size of the top deck list on the pile, a part of
// decklist.OG.
const pileScale = 0.84

// pileSheet is one blank deck list under the top one: its turn in degrees
// and the move of its center from the center of the top one, in parts of
// the image size.
type pileSheet struct{ deg, dx, dy float64 }

// pileSheets are the blank deck lists from the bottom up.
var pileSheets = []pileSheet{
	{deg: -7, dx: -0.035, dy: -0.03},
	{deg: 4.5, dx: 0.03, dy: -0.015},
}

var (
	blankOnce sync.Once
	blankImg  image.Image
	errBlank  error
)

// blankSheet returns the deck list without a deck of keyforge-ui.
func blankSheet() (image.Image, error) {
	blankOnce.Do(func() {
		const prefix = "kfui/"

		b, err := fs.ReadFile(kfui.Previews(), kfui.DecklistBlankFile()[len(prefix):])
		if err != nil {
			errBlank = fmt.Errorf("read the blank deck list: %w", err)

			return
		}

		blankImg, errBlank = webp.Decode(bytes.NewReader(b))
		if errBlank != nil {
			errBlank = fmt.Errorf("decode the blank deck list: %w", errBlank)
		}
	})

	return blankImg, errBlank
}

// pileLayer draws the pile of d at decklist.OG on a clear background: the
// deck list of d on blank deck lists.
func (m *images) pileLayer(ctx context.Context, d decklist.Deck) (*image.RGBA, error) {
	blank, err := blankSheet()
	if err != nil {
		return nil, err
	}

	r, err := m.renderer(ctx, d)
	if err != nil {
		return nil, err
	}

	w := int(math.Round(float64(decklist.OG.W) * pileScale))
	h := int(math.Round(float64(decklist.OG.H) * pileScale))

	top, err := r.Render(ctx, d, preview.Size{W: w, H: h})
	if err != nil {
		return nil, fmt.Errorf("draw the deck list image: %w", err)
	}

	img := image.NewRGBA(image.Rect(0, 0, decklist.OG.W, decklist.OG.H))
	cx, cy := float64(decklist.OG.W)/2, float64(decklist.OG.H)/2+float64(decklist.OG.H)*0.02

	for _, s := range pileSheets {
		placeSheet(img, blank, w, h, s.deg,
			cx+s.dx*float64(decklist.OG.W), cy+s.dy*float64(decklist.OG.H))
	}

	at := image.Pt(int(cx)-w/2, int(cy)-h/2)
	draw.Draw(
		img,
		image.Rectangle{Min: at, Max: at.Add(image.Pt(w, h))},
		top,
		image.Point{},
		draw.Over,
	)

	return img, nil
}

// placeSheet draws src at w by h, turned by deg degrees around its center,
// with its center at cx, cy.
func placeSheet(dst draw.Image, src image.Image, w, h int, deg, cx, cy float64) {
	sb := src.Bounds()
	sx, sy := float64(w)/float64(sb.Dx()), float64(h)/float64(sb.Dy())
	sin, cos := math.Sincos(deg * math.Pi / 180)
	hx, hy := float64(sb.Dx())/2, float64(sb.Dy())/2

	// The map from src to dst: move the src center to 0, scale, turn, and
	// move to cx, cy.
	aff := f64.Aff3{
		cos * sx, -sin * sy, cx - cos*sx*hx + sin*sy*hy,
		sin * sx, cos * sy, cy - sin*sx*hx - cos*sy*hy,
	}

	draw.CatmullRom.Transform(dst, aff, src, sb, draw.Over, nil)
}
