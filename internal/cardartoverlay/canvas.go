package cardartoverlay

import (
	"image"
	"math"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
)

// canvas is a premultiplied image with a translation, as a 2D canvas
// context: a box canvas draws in the coordinates of the card canvas.
type canvas struct {
	img    *image.RGBA
	tx, ty float64
}

func newCanvas(w, h int) *canvas {
	return &canvas{img: image.NewRGBA(image.Rect(0, 0, w, h))}
}

// boxCanvas is a canvas of the box b that draws in card canvas coordinates.
func boxCanvas(b box) *canvas {
	c := newCanvas(b.w, b.h)
	c.tx, c.ty = -float64(b.x), -float64(b.y)

	return c
}

// draw draws src over the canvas in the rectangle x, y, w, h.
func (c *canvas) draw(src image.Image, x, y, w, h float64) {
	sb := src.Bounds()
	if sb.Empty() || w <= 0 || h <= 0 {
		return
	}

	sx := w / float64(sb.Dx())
	sy := h / float64(sb.Dy())
	s2d := f64.Aff3{
		sx, 0, x + c.tx - sx*float64(sb.Min.X),
		0, sy, y + c.ty - sy*float64(sb.Min.Y),
	}
	xdraw.CatmullRom.Transform(c.img, s2d, src, sb, xdraw.Over, nil)
}

// drawNearest draws src as draw does, at the nearest source pixel: a mask
// of class bits must not blend.
func (c *canvas) drawNearest(src image.Image, x, y, w, h float64) {
	sb := src.Bounds()
	if sb.Empty() || w <= 0 || h <= 0 {
		return
	}

	sx := w / float64(sb.Dx())
	sy := h / float64(sb.Dy())
	s2d := f64.Aff3{
		sx, 0, x + c.tx - sx*float64(sb.Min.X),
		0, sy, y + c.ty - sy*float64(sb.Min.Y),
	}
	xdraw.NearestNeighbor.Transform(c.img, s2d, src, sb, xdraw.Over, nil)
}

// pixels returns the straight (not premultiplied) RGBA bytes of the box b
// of the canvas, as getImageData does.
func (c *canvas) pixels(b box) []uint8 {
	out := make([]uint8, 4*b.w*b.h)

	for y := range b.h {
		for x := range b.w {
			i := 4 * (y*b.w + x)
			px, py := b.x+x, b.y+y

			if !(image.Point{X: px, Y: py}).In(c.img.Rect) {
				continue
			}

			s := c.img.PixOffset(px, py)
			a := c.img.Pix[s+3]

			if a == 0 {
				continue
			}

			for k := range 3 {
				out[i+k] = u8(float64(c.img.Pix[s+k]) * 255 / float64(a))
			}

			out[i+3] = a
		}
	}

	return out
}

// put writes the straight RGBA bytes d into the box b, as putImageData.
func (c *canvas) put(d []uint8, b box) {
	for y := range b.h {
		for x := range b.w {
			px, py := b.x+x, b.y+y
			if !(image.Point{X: px, Y: py}).In(c.img.Rect) {
				continue
			}

			i := 4 * (y*b.w + x)
			s := c.img.PixOffset(px, py)
			a := float64(d[i+3])

			for k := range 3 {
				c.img.Pix[s+k] = u8(float64(d[i+k]) * a / 255)
			}

			c.img.Pix[s+3] = d[i+3]
		}
	}
}

// all returns the whole canvas as a box.
func (c *canvas) all() box {
	b := c.img.Bounds()

	return box{w: b.Dx(), h: b.Dy()}
}

// u8 rounds and clamps v as a Uint8ClampedArray does.
func u8(v float64) uint8 {
	switch {
	case math.IsNaN(v) || v <= 0:
		return 0
	case v >= 255:
		return 255
	}

	return uint8(math.RoundToEven(v))
}

// jsRound rounds as Math.round does: a half goes up.
func jsRound(v float64) int { return int(math.Floor(v + 0.5)) }
