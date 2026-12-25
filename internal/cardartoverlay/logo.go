package cardartoverlay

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

// swapKey is the key of the swap layers of a plate variant: the plate of
// an artifact or an upgrade depends on the new logo too.
func swapKey(variant, was, logo string) string {
	if variant == "creature" {
		return variant + "-" + was
	}

	return variant + "-" + was + "-" + logo
}

// The class bits of a swap mask pixel, one class a channel: R the old logo
// to delete, G the card border, B the art window (128), a pixel the smudge
// may take art from (64) and a pixel the old logo touches (32).
const (
	maskDel uint8 = 1 << iota
	maskBorder
	maskArt
	maskArtSource
	maskTouched
)

// maskBits reads the swap mask layer of key in the box, at the nearest
// pixel, as class bits.
func (j *job) maskBits(key string, b box) ([]uint8, error) {
	img, err := j.layer("swapmask-" + key)
	if err != nil {
		return nil, err
	}

	m := boxCanvas(b)
	l := j.l.Logo
	f := j.f
	m.drawNearest(img, f.x+l.X*f.s, f.y+l.Y*f.s, l.W*f.s, l.H*f.s)
	d := m.pixels(m.all())
	out := make([]uint8, len(d)/4)

	for i := range out {
		c := jsRound(float64(d[4*i+2]) / 32)
		out[i] = bit(d[4*i] > 127, maskDel) |
			bit(d[4*i+1] > 127, maskBorder) |
			bit(c&4 != 0, maskArt) |
			bit(c&2 != 0, maskArtSource) |
			bit(c&1 != 0, maskTouched)
	}

	return out, nil
}

func bit(b bool, v uint8) uint8 {
	if b {
		return v
	}

	return 0
}

// borderTone is the mean color of the card border minus the houseless
// border, over the border pixels that the old logo leaves clear: prints
// differ a little in tone.
func borderTone(px, border, bits []uint8, n int) [3]float64 {
	var sum [3]float64

	m := 0

	for i := range n {
		if border[4*i+3] == 0 || bits[i]&maskTouched != 0 {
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

// coverLogo swaps the house logo of the card (was) for the logo of the
// deck house, as cardart-overlay.js coverLogo does. The publish step drew the empty
// plate of the swap (swap-<key>) and the class of each pixel
// (swapmask-<key>), so only the fill that needs the card is left:
//  1. fill the deleted border from the border of a houseless print, toned
//     to the card;
//  2. fill the deleted pixels still open outside the art window from the
//     plate, the banner and the printed frame around them;
//  3. smudge the deleted art that is still open from the art to its
//     south-east;
//  4. lay the plate over it all.
//
// compose draws the new logo last. under draws the printed parts of place
// 1 that cover the plate tip, or is nil.
func (j *job) coverLogo(cv *canvas, was, logo, typ string, under func(*canvas) error) error {
	variant := plateVariant(typ)
	key := swapKey(variant, was, logo)
	b := j.logoBox()

	bits, err := j.maskBits(key, b)
	if err != nil {
		return err
	}

	border, err := j.layerData("border-"+variant, b)
	if err != nil {
		return err
	}

	pd, err := j.layerData("swap-"+key, b)
	if err != nil {
		return err
	}

	if pd != nil && under != nil {
		u, err := boxData(b, under)
		if err != nil {
			return err
		}

		for i := 3; i < len(pd); i += 4 {
			pd[i] = u8(float64(pd[i]) * (255 - float64(u[i])) / 255)
		}
	}

	px := cv.pixels(b)
	j.fillLogo(&logoFill{px: px, border: border, bits: bits, plate: pd, variant: variant}, b)
	cv.put(px, b)

	return nil
}

// logoFill holds the pixels of the logo box for fillLogo.
type logoFill struct {
	px, border, bits, plate []uint8
	variant                 string
}

// fillLogo fills the deleted old logo in px and lays the plate over it.
func (j *job) fillLogo(lf *logoFill, b box) {
	n := b.w * b.h
	px, border, bits, pd := lf.px, lf.border, lf.bits, lf.plate

	var tone [3]float64
	if border != nil {
		tone = borderTone(px, border, bits, n)
	}

	open := make([]uint8, n)
	source := make([]uint8, n)
	frameOpen := make([]uint8, n)
	frameSource := make([]uint8, n)
	stop := make([]uint8, n)
	hasWin := lf.variant != "creature"

	for i := range n {
		del := bits[i]&maskDel != 0
		inBorder := bits[i]&maskBorder != 0
		inArt := bits[i]&maskArt != 0

		pa := uint8(0)
		if pd != nil {
			pa = pd[4*i+3]
		}

		if del && inBorder && border != nil {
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
		source[i] = flag(!del && !inBorder && pa == 0 && inArt && bits[i]&maskArtSource != 0)
		// The outline along a plate cut is no frame to fill from.
		frameSource[i] = flag((!del && !inBorder && !inArt) || pa > 127)
		stop[i] = flag((hasWin && inArt) || (inBorder && pa == 0))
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
