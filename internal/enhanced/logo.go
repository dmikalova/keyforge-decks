package enhanced

import "math"

// plateVariant is the corner plate of a card type.
func plateVariant(typ string) string {
	if typ == "artifact" || typ == "upgrade" {
		return typ
	}

	return "creature"
}

// logoBox is the box of the logo layers on the canvas, in whole px.
func (j *job) logoBox() box {
	l := j.l.Logo
	f := j.f
	x0 := max(0, int(math.Floor(f.x+l.X*f.s)))
	y0 := max(0, int(math.Floor(f.y+l.Y*f.s)))
	x1 := min(int(f.w), int(math.Ceil(f.x+(l.X+l.W)*f.s)))
	y1 := min(int(f.h), int(math.Ceil(f.y+(l.Y+l.H)*f.s)))

	return box{x: x0, y: y0, w: x1 - x0, h: y1 - y0}
}

// drawLayer draws a layer over the logo box.
func (j *job) drawLayer(m *canvas, name string, dx, dy float64) error {
	img, err := j.layer(name)
	if err != nil {
		return err
	}

	l := j.l.Logo
	f := j.f
	m.draw(img, f.x+l.X*f.s+dx, f.y+l.Y*f.s+dy, l.W*f.s, l.H*f.s)

	return nil
}

func (j *job) drawLogo(m *canvas, house string) error {
	return j.drawLayer(m, "logo-"+house, 0, 0)
}

// boxData draws on a canvas of the box and returns its straight pixels.
func boxData(b box, draw func(*canvas) error) ([]uint8, error) {
	m := boxCanvas(b)
	if err := draw(m); err != nil {
		return nil, err
	}

	return m.pixels(m.all()), nil
}

// layerData is the pixels of a layer in the box, or nil if there is none.
func (j *job) layerData(name string, b box) ([]uint8, error) {
	if !j.l.Has(name) {
		return nil, nil
	}

	return boxData(b, func(m *canvas) error { return j.drawLayer(m, name, 0, 0) })
}

// logoPoly is the polygon poly of the logo box as canvas points.
func (j *job) logoPoly(poly []Pt) []point {
	l := j.l.Logo
	f := j.f
	out := make([]point, len(poly))

	for i, p := range poly {
		out[i] = point{x: f.x + (l.X+p.X)*f.s, y: f.y + (l.Y+p.Y)*f.s}
	}

	return out
}

// cutMask is the polygon layout.cuts[name] in the box: 1 inside, 0
// outside; or nil if there is none.
func (j *job) cutMask(name string, b box) []uint8 {
	poly, ok := j.l.Cuts[name]
	if !ok || len(poly) == 0 {
		return nil
	}

	m := boxCanvas(b)
	m.fillPoly(j.logoPoly(poly))

	return alphaMask(m.pixels(m.all()))
}

func alphaMask(d []uint8) []uint8 {
	out := make([]uint8, len(d)/4)

	for i := range out {
		if d[4*i+3] > 127 {
			out[i] = 1
		}
	}

	return out
}

// logoArea draws the area of the old logo of house h to delete: the
// polygon layout.cuts["logo-" + h] if there is one, else the logo grown by
// 2 card px (its print can sit 1 px off, and it has a soft shadow).
func (j *job) logoArea(m *canvas, h string) error {
	if poly, ok := j.l.Cuts["logo-"+h]; ok && len(poly) > 0 {
		m.fillPoly(j.logoPoly(poly))

		return nil
	}

	g := j.f.s
	steps := []float64{-2 * g, -g, 0, g, 2 * g}

	for _, dy := range steps {
		for _, dx := range steps {
			if err := j.drawLayer(m, "logo-"+h, dx, dy); err != nil {
				return err
			}
		}
	}

	return nil
}

// borderTone is the mean color of the card border minus the houseless
// border, over the border pixels that the old logo leaves clear: prints
// differ a little in tone.
func borderTone(px, border, gone []uint8, n int) [3]float64 {
	var sum [3]float64

	m := 0

	for i := range n {
		if border[4*i+3] == 0 || gone[4*i+3] > 0 {
			continue
		}

		for k := range 3 {
			sum[k] += float64(px[4*i+k]) - float64(border[4*i+k])
		}

		m++
	}

	if m > 0 {
		for k := range 3 {
			sum[k] /= float64(m)
		}
	}

	return sum
}

// plate is the empty plate of the old house: its pixels, the pixels of the
// printed banner to delete (cut), and the pixels of the plate title banner.
type plate struct {
	plate, cut, banner []uint8
}

// coverLogo swaps the house logo of the card (was) for the logo of the
// deck house, as enhance.js coverLogo does:
//  1. delete the old logo area;
//  2. fill the deleted border from the border of a houseless print;
//  3. lay the empty plate of the card house over the corner, inside the
//     plate area of the card type;
//  4. fill the deleted pixels still open outside the art window from the
//     plate, the banner and the printed frame around them;
//  5. smudge the deleted art that is still open from the art to its
//     south-east.
//
// compose draws the new logo last. under draws the printed parts of place
// 1 that cover the plate tip, or is nil.
func (j *job) coverLogo(cv *canvas, was, logo, typ string, under func(*canvas) error) error {
	variant := plateVariant(typ)
	b := j.logoBox()

	gone, err := boxData(b, func(m *canvas) error { return j.logoArea(m, was) })
	if err != nil {
		return err
	}

	border, err := j.layerData("border-"+variant, b)
	if err != nil {
		return err
	}

	px := cv.pixels(b)

	empty, err := j.emptyPlate(was, logo, typ, b, gone)
	if err != nil {
		return err
	}

	var pd []uint8
	if empty != nil {
		pd = empty.plate
	}

	if err := j.trimPlate(pd, gone, typ, b, under); err != nil {
		return err
	}

	j.fillLogo(
		&logoFill{
			px:      px,
			border:  border,
			gone:    gone,
			plate:   empty,
			win:     j.cutMask("art-"+typ, b),
			variant: variant,
		},
		b,
	)
	cv.put(px, b)

	return nil
}

// trimPlate clears the parts of the plate pd that must not show.
func (j *job) trimPlate(pd, gone []uint8, typ string, b box, under func(*canvas) error) error {
	if pd == nil {
		return nil
	}

	// The plate area ends the upgrade strip above the Æmber holder. Where the
	// old logo reaches below it, the plate stays: a fill there made lines.
	if area := j.cutMask("plate-"+typ, b); area != nil {
		for i := range area {
			if area[i] == 0 && gone[4*i+3] <= 64 {
				pd[4*i+3] = 0
			}
		}
	}

	// The upgrade plate stops at the text box: its own inner outline would
	// double the printed edge of the text box.
	if win := j.cutMask("art-"+typ, b); win != nil && plateVariant(typ) == "upgrade" {
		for i := range win {
			if win[i] == 1 && gone[4*i+3] <= 64 {
				pd[4*i+3] = 0
			}
		}
	}

	if under == nil {
		return nil
	}

	u, err := boxData(b, under)
	if err != nil {
		return err
	}

	for i := 3; i < len(pd); i += 4 {
		pd[i] = u8(float64(pd[i]) * (255 - float64(u[i])) / 255)
	}

	return nil
}

// logoFill holds the pixels of the logo box for fillLogo.
type logoFill struct {
	px, border, gone, win []uint8
	plate                 *plate
	variant               string
}

// fillLogo fills the deleted old logo in px (steps 2 to 5 of coverLogo).
func (j *job) fillLogo(lf *logoFill, b box) {
	n := b.w * b.h
	px, border, gone, win := lf.px, lf.border, lf.gone, lf.win

	var pd, cut, banner []uint8
	if lf.plate != nil {
		pd, cut, banner = lf.plate.plate, lf.plate.cut, lf.plate.banner
	}

	var tone [3]float64
	if border != nil {
		tone = borderTone(px, border, gone, n)
	}

	open := make([]uint8, n)
	source := make([]uint8, n)
	frameOpen := make([]uint8, n)
	frameSource := make([]uint8, n)
	stop := make([]uint8, n)

	for i := range n {
		del := gone[4*i+3] > 64 || (cut != nil && cut[i] == 1)
		inBorder := border != nil && border[4*i+3] > 0

		pa := uint8(0)
		if pd != nil {
			pa = pd[4*i+3]
		}

		inArt := win == nil || win[i] == 1

		if del && inBorder {
			for k := range 3 {
				px[4*i+k] = u8(float64(border[4*i+k]) + tone[k])
			}
		}

		// A deleted pixel under a soft plate edge still needs a fill.
		isOpen := del && !inBorder && pa < 255
		// Under the soft plate edge sits the plate outline, not art: fill it
		// from the frame. On an upgrade, a hole outside the text box too.
		frame := pa > 0 || (lf.variant == "upgrade" && !inArt)
		open[i] = flag(isOpen && !frame)
		frameOpen[i] = flag(isOpen && frame)
		// The printed banner is no art: the smudge reaches past it.
		source[i] = flag(!del && !inBorder && pa == 0 && inArt && (banner == nil || banner[i] == 0))
		// The outline along a plate cut is no frame to fill from.
		frameSource[i] = flag((!del && !inBorder && !inArt) || pa > 127)
		stop[i] = flag((win != nil && inArt) || (inBorder && pa == 0))
	}

	lit := clone(px)
	if pd != nil {
		composite(lit, pd)
	}

	frameFill(&frameJob{
		px: px, open: frameOpen, src: frameSource, stop: stop, rest: open, fill: lit,
		w: b.w, h: b.h, max: 12 * j.f.s,
	})

	// The print edge next to the hole carries the old logo shadow: skip it.
	pure := source
	for range max(1, jsRound(j.f.s)) {
		pure = shrink(pure, b.w, b.h)
	}

	smudge(px, open, pure, b.w, b.h)

	if pd != nil {
		composite(px, pd)
	}
}

func flag(b bool) uint8 {
	if b {
		return 1
	}

	return 0
}

// emptyPlate is the empty plate of house was in the box, or nil. On an
// artifact it is the artifact plate with its title banner, on an upgrade
// the upgrade plate. Inside the banner clip of the new logo the plain
// (creature) plate shows; an upgrade keeps its strip there. The printed
// banner inside the clip goes too: cut marks those pixels.
func (j *job) emptyPlate(was, logo, typ string, b box, gone []uint8) (*plate, error) {
	variant := plateVariant(typ)

	name := "plate-" + variant + "-" + was
	if !j.l.Has(name) {
		return nil, nil
	}

	d, err := j.layerData(name, b)
	if err != nil {
		return nil, err
	}

	if variant == "creature" {
		return &plate{plate: d}, nil
	}

	c, err := j.layerOr("plate-creature-"+was, b, d)
	if err != nil {
		return nil, err
	}

	// The upgrade banner is the artifact banner: the strip is no banner.
	ref := d
	if variant == "upgrade" {
		if ref, err = j.layerOr("plate-artifact-"+was, b, d); err != nil {
			return nil, err
		}
	}

	logoPx, err := boxData(b, func(m *canvas) error { return j.drawLogo(m, logo) })
	if err != nil {
		return nil, err
	}

	clip := boxCanvas(b)
	clip.fillPoly(j.logoPoly(j.l.Banners[logo]))

	inClip := alphaMask(clip.pixels(clip.all()))
	n := b.w * b.h
	banner := make([]uint8, n)

	for i := range n {
		banner[i] = flag(d[4*i+3] > 127 && ref[4*i+3] > 127 && c[4*i+3] < 128)
	}

	cut := make([]uint8, n)

	for i := range n {
		if inClip[i] == 0 {
			continue
		}

		cut[i] = banner[i]

		// An upgrade has no corner plate: its strip turns into the banner.
		switch {
		case variant != "upgrade":
			copy(d[4*i:4*i+4], c[4*i:4*i+4])
		case banner[i] == 1:
			d[4*i+3] = 0
		}
	}

	trimBanner(d, logoPx, inClip, banner, gone, b)

	return &plate{plate: d, cut: cut, banner: banner}, nil
}

// layerOr is the pixels of a layer in the box, or or if there is none.
func (j *job) layerOr(name string, b box, or []uint8) ([]uint8, error) {
	d, err := j.layerData(name, b)
	if err != nil || d != nil {
		return d, err
	}

	return or, nil
}

// trimBanner clears the plate banner right of the new logo, where the
// printed banner shows, except where the old logo was.
func trimBanner(d, logoPx, inClip, banner, gone []uint8, b box) {
	right := make([]int, b.h)
	all, low := -1, -1

	for y := range b.h {
		right[y] = -1

		for x := range b.w {
			if logoPx[4*(y*b.w+x)+3] > 64 {
				right[y] = x
			}
		}

		all = max(all, right[y])
		if right[y] >= 0 {
			low = y
		}
	}

	// Below the logo the banner overhang goes right of its lowest pixel.
	for y := range b.h {
		r := all

		switch {
		case right[y] >= 0:
			r = right[y]
		case low >= 0 && y > low:
			r = right[low]
		}

		for x := r + 1; x < b.w; x++ {
			i := y*b.w + x
			if inClip[i] == 0 && banner[i] == 1 && gone[4*i+3] <= 64 {
				d[4*i+3] = 0
			}
		}
	}

	// A tall logo passes the plate top: keep the plate edge until the logo
	// ends.
	for y := range b.h {
		for x := all + 1; x < b.w; x++ {
			i := y*b.w + x
			if inClip[i] == 0 && banner[i] == 0 && gone[4*i+3] <= 64 {
				d[4*i+3] = 0
			}
		}
	}
}
