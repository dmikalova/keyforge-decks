package cardartoverlay

import (
	"context"
	"fmt"
	"image"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// places is the most places of the column.
const places = 5

// gigantic is where the column of the first half of a gigantic card sits:
// the column of a card at scale, moved by x, y (in 300 x 420 px).
var gigantic = struct{ scale, x, y float64 }{0.69, -0.9, 3.5}

// kinds are the bonus icon kinds; any other icon is a house.
var kinds = map[string]bool{
	"amber": true, "capture": true, "damage": true, "draw": true, "discard": true, "power": true,
}

// houseOf is the house whose ribbon and badge a faction prints with: Elders
// is a Mars faction and shows the Mars logo.
var houseOf = map[string]string{"elders": "mars"}

// asHouse returns the house of a faction, or the house itself.
func asHouse(h string) string {
	if o, ok := houseOf[h]; ok {
		return o
	}

	return h
}

var notSlug = regexp.MustCompile(`[^a-z0-9]`)

func slug(s string) string { return notSlug.ReplaceAllString(strings.ToLower(s), "") }

// place is one place of the column: kind is "printed", "bonus" (a house
// icon) or a bonus icon kind.
type place struct{ kind, house string }

// column returns the places of the column, top to bottom: the house bonus
// icons, the printed Æmber, then the other bonus icons.
func column(amber int, icons []string, house string) []place {
	var houses, others []place

	for _, i := range icons {
		if kinds[strings.ToLower(i)] {
			others = append(others, place{kind: strings.ToLower(i)})
		} else {
			houses = append(houses, place{kind: "bonus", house: slug(i)})
		}
	}

	col := houses
	for range max(0, amber) {
		col = append(col, place{kind: "printed", house: slug(house)})
	}

	col = append(col, others...)

	return col[:min(len(col), places)]
}

// part is one layer of a place: a layer name, or the URL of a house circle
// for a house with no badge layer.
type part struct{ layer, circle string }

// frame is the scale and the origin of the column, and the canvas size.
type frame struct{ s, x, y, w, h float64 }

// box is a box of the canvas in whole px.
type box struct{ x, y, w, h int }

// job is one compose: the compositor, the request context and the layout.
type job struct {
	c   *Compositor
	ctx context.Context
	l   *Layout
	f   frame
}

func (j *job) pick(names ...string) string {
	for _, n := range names {
		if j.l.Has(n) {
			return n
		}
	}

	return ""
}

// parts are the layers of the place k (from 1) of p, bottom first.
func (j *job) parts(p place, k int) []part {
	n := strconv.Itoa(k)

	switch p.kind {
	case "printed":
		r := asHouse(p.house)

		return []part{{layer: j.pick("ribbon-"+r+"-"+n, "lightning-amber-"+n)}, {layer: "gem-" + n}}
	case "amber":
		return []part{{layer: "lightning-amber-" + n}, {layer: "gem-" + n}}
	case "bonus":
		h := asHouse(p.house)

		badge := part{layer: j.pick("badge-" + h)}
		if badge.layer == "" {
			badge = part{circle: j.c.circles + h + ".png"}
		}

		return []part{{layer: "lightning-" + n}, badge}
	}

	return []part{
		{layer: j.pick("lightning-"+p.kind+"-"+n, "lightning-"+n)},
		{layer: "icon-" + p.kind},
	}
}

func (j *job) layerURL(name string) string {
	return j.c.sprites + "layers/" + name + ".webp?v=" + j.l.Build
}

func (j *job) layer(name string) (image.Image, error) {
	return j.c.image(j.ctx, j.layerURL(name))
}

// cellBox is the box of place k on the canvas: x, y, w, h.
func (j *job) cellBox(k int) (x, y, w, h float64) {
	c := j.l.Cell
	f := j.f

	return f.x + c.X*f.s, f.y + c.Y[k-1]*f.s, c.W * f.s, c.H * f.s
}

func (j *job) drawPart(m *canvas, p part, k int) error {
	x, y, w, h := j.cellBox(k)

	if p.layer != "" {
		img, err := j.layer(p.layer)
		if err != nil {
			return err
		}

		m.draw(img, x, y, w, h)

		return nil
	}

	if p.circle == "" {
		return nil
	}

	img, err := j.c.image(j.ctx, p.circle)
	if err != nil {
		return err
	}

	// The circle files have a 4 % margin around the circle.
	b := j.l.Badge
	size := 2 * b.R * j.f.s / 0.92
	m.draw(img, x+b.X*j.f.s-size/2, y+b.Y*j.f.s-size/2, size, size)

	return nil
}

func (j *job) drawPlace(m *canvas, p place, k int) error {
	for _, pt := range j.parts(p, k) {
		if err := j.drawPart(m, pt, k); err != nil {
			return err
		}
	}

	return nil
}

// stripBox is the part of the canvas that the column covers, with a margin
// of art at the sides and the bottom.
func (j *job) stripBox() box {
	c := j.l.Cell
	f := j.f

	const m = 8

	x0 := max(0, int(math.Floor(f.x+(c.X-m)*f.s)))
	// The top of the first cell is under the house logo: leave it.
	y0 := int(math.Floor(f.y + c.Y[0]*f.s))
	x1 := min(int(f.w), int(math.Ceil(f.x+(c.X+c.W+m)*f.s)))
	y1 := min(int(f.h), int(math.Ceil(f.y+(c.Y[places-1]+c.H+m)*f.s)))

	return box{x: x0, y: y0, w: x1 - x0, h: y1 - y0}
}

// coverMoved hides the printed Æmber of the base card that a house icon
// pushed down: where the new layers do not cover the old printed parts,
// the art around them bleeds in.
func (j *job) coverMoved(ctx *canvas, col []place, amber int, house string) error {
	b := j.stripBox()

	old := boxCanvas(b)
	for k := 1; k <= amber; k++ {
		if err := j.drawPlace(old, place{kind: "printed", house: house}, k); err != nil {
			return err
		}
	}

	cover := boxCanvas(b)
	for i, p := range col {
		if err := j.drawPlace(cover, p, i+1); err != nil {
			return err
		}
	}

	oldA, coverA := old.pixels(old.all()), cover.pixels(cover.all())
	open := false

	for i := 3; i < len(oldA); i += 4 {
		// destination-out: the old mask that the new layers leave.
		left := float64(oldA[i]) * (255 - float64(coverA[i])) / 255
		if left > 64 {
			open = true

			break
		}
	}

	if !open {
		return nil
	}

	// Fill the whole old mask from the art outside it. Grow the mask by 2
	// card px first: the printed parts sit up to 2 px off the layers.
	n := b.w * b.h

	known := make([]uint8, n)
	for i := range n {
		if oldA[4*i+3] <= 128 {
			known[i] = 1
		}
	}

	for range int(math.Ceil(2 * j.f.s)) {
		known = grow(known, b.w, b.h)
	}

	px := ctx.pixels(b)
	bleed(px, known, b.w, b.h)
	ctx.put(px, b)

	return nil
}

// keepPrinted draws the base image again inside the printed parts of
// places 1 to n, so the printed Æmber covers the top of the first bonus
// plate, as on a printed card.
func (j *job) keepPrinted(ctx *canvas, col []place, n int, base *image.RGBA) error {
	mask := newCanvas(int(j.f.w), int(j.f.h))
	for k := 1; k <= n; k++ {
		if err := j.drawPlace(mask, col[k-1], k); err != nil {
			return err
		}
	}

	// source-in: the base where the mask is.
	m := mask.img.Pix
	for i := 0; i < len(m); i += 4 {
		a := float64(m[i+3])
		for k := range 4 {
			m[i+k] = u8(float64(base.Pix[i+k]) * a / 255)
		}
	}

	ctx.draw(mask.img, 0, 0, j.f.w, j.f.h)

	return nil
}

// Compose draws the overlay image of s at scale (the canvas size over
// 300 x 420).
func (c *Compositor) Compose(ctx context.Context, s Spec, scale float64) (*image.RGBA, error) {
	l, err := c.loadLayout(ctx)
	if err != nil {
		return nil, err
	}

	if !strings.HasPrefix(s.Card, Bucket) && !strings.HasPrefix(s.Card, c.sprites) {
		return nil, fmt.Errorf("card image %q is not in the bucket", s.Card)
	}

	base, err := c.image(ctx, s.Card)
	if err != nil {
		return nil, err
	}

	w, h := l.MV.W*scale, l.MV.H*scale
	cv := newCanvas(int(w), int(h))
	cv.draw(base, 0, 0, w, h)

	f := frame{s: scale, w: w, h: h}
	if s.Gigantic {
		f = frame{
			s: scale * gigantic.scale,
			x: gigantic.x * scale,
			y: gigantic.y * scale,
			w: w,
			h: h,
		}
	}

	j := &job{c: c, ctx: ctx, l: l, f: f}

	if err := j.compose(cv, s); err != nil {
		return nil, err
	}

	return cv.img, nil
}

func (j *job) compose(cv *canvas, s Spec) error {
	base := clonePix(cv.img)
	logo, was := slug(s.Logo), slug(s.Was)
	// A maverick card shows the logo of the deck house on the plate of its own.
	maverick := logo != "" && logo != was
	// A houseless print has the grey plate of the old house "none".
	from := was
	if from == "" {
		from = "none"
	}
	// A printed logo with no swap layers cannot be deleted: keep it.
	swap := maverick && j.l.Logo != nil && j.l.Has("logo-"+logo) &&
		j.l.Has("swapmask-"+swapKey(plateVariant(s.Type), from, logo))
	col := column(s.Amber, s.Icons, s.House)

	if swap {
		var under func(*canvas) error
		// Printed Æmber at place 1 covers the plate tip, as on a print.
		if len(col) > 0 && col[0].kind == "printed" {
			under = func(m *canvas) error { return j.drawPlace(m, col[0], 1) }
		}

		if err := j.coverLogo(cv, from, logo, s.Type, under); err != nil {
			return err
		}

		base = clonePix(cv.img)
	}

	if s.Amber > 0 && len(col) > 0 && col[0].kind == "bonus" {
		if err := j.coverMoved(cv, col, min(s.Amber, places), slug(s.House)); err != nil {
			return err
		}
	}

	// Printed Æmber that no house icon moved is right on the base image.
	// Redraw draws it from the layers.
	keep := slices.IndexFunc(col, func(p place) bool { return p.kind != "printed" })
	if keep == -1 {
		keep = len(col)
	}

	if s.Redraw {
		keep = 0
	}

	// Lower places go first, so each place covers the top of the place
	// below, as on a printed card.
	for k := len(col); k > keep; k-- {
		if err := j.drawPlace(cv, col[k-1], k); err != nil {
			return err
		}
	}

	if keep > 0 {
		if err := j.keepPrinted(cv, col, keep, base); err != nil {
			return err
		}
	}

	if swap {
		if err := j.drawLogo(cv, logo); err != nil {
			return err
		}
	}

	markBottom := 0.0

	if maverick && was != "" && !s.Gigantic {
		b, err := j.maverickMark(cv, s.Type)
		if err != nil {
			return err
		}

		markBottom = b
	}

	return j.accolades(cv, s.Accolades, s.Type, s.Gigantic, markBottom)
}

// maverickMark draws the maverick marker of a printed maverick card: a
// plate at the top right of a creature, and a marker of its own on an
// artifact or an upgrade. It returns the bottom of the marker in 300 x 420
// px, or 0 with no marker.
func (j *job) maverickMark(cv *canvas, typ string) (float64, error) {
	v := plateVariant(typ)

	m, ok := j.l.Mavericks[v]
	if !ok {
		if v != "creature" || j.l.Maverick == nil {
			return 0, nil
		}

		m = *j.l.Maverick
	}

	mark := "maverick"
	if v != "creature" {
		mark = "maverick-" + v
	}

	if !j.l.Has(mark) {
		return 0, nil
	}

	img, err := j.layer(mark)
	if err != nil {
		return 0, err
	}

	f := j.f
	cv.draw(img, f.x+m.X*f.s, f.y+m.Y*f.s, m.W*f.s, m.H*f.s)

	return m.Y + m.H, nil
}

func clonePix(m *image.RGBA) *image.RGBA {
	c := *m
	c.Pix = slices.Clone(m.Pix)

	return &c
}
