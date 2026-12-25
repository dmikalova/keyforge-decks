package cardartoverlay

import "math"

// grow returns known with each pixel next to an unknown one unknown.
func grow(known []uint8, w, h int) []uint8 {
	out := clone(known)

	for y := range h {
		for x := range w {
			if known[y*w+x] != 0 {
				continue
			}

			if x > 0 {
				out[y*w+x-1] = 0
			}

			if x < w-1 {
				out[y*w+x+1] = 0
			}

			if y > 0 {
				out[(y-1)*w+x] = 0
			}

			if y < h-1 {
				out[(y+1)*w+x] = 0
			}
		}
	}

	return out
}

// shrink drops the sources next to a non-source: the printed edge of a
// plate or a logo can sit there.
func shrink(src []uint8, w, h int) []uint8 {
	out := clone(src)

	for y := range h {
		for x := range w {
			if src[y*w+x] != 0 {
				continue
			}

			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					u, v := x+dx, y+dy
					if u >= 0 && v >= 0 && u < w && v < h {
						out[v*w+u] = 0
					}
				}
			}
		}
	}

	return out
}

// level is one level of the push-pull fill: the sums of the known colors
// and their weights.
type level struct {
	c    []float64
	k    []float64
	w, h int
}

// bleed fills each pixel that is not known from the known pixels around
// it (push-pull): it halves the image down to 1 px, averaging only the
// known pixels, then fills each unknown pixel from the level above.
func bleed(px, known []uint8, w, h int) {
	levels := []level{pushBase(px, known, w, h)}

	for l := levels[0]; l.w > 1 || l.h > 1; {
		l = halve(l)
		levels = append(levels, l)
	}

	for i := len(levels) - 2; i >= 0; i-- {
		pull(levels[i], levels[i+1])
	}

	f := levels[0].c
	for i := range w * h {
		if known[i] != 0 {
			continue
		}

		for j := range 3 {
			px[4*i+j] = u8(f[3*i+j])
		}
	}
}

func pushBase(px, known []uint8, w, h int) level {
	l := level{c: make([]float64, 3*w*h), k: make([]float64, w*h), w: w, h: h}

	for i := range w * h {
		l.k[i] = float64(known[i])
		if known[i] == 0 {
			continue
		}

		for j := range 3 {
			l.c[3*i+j] = float64(px[4*i+j])
		}
	}

	return l
}

// halve sums each 2 x 2 block of l.
func halve(l level) level {
	nw, nh := (l.w+1)/2, (l.h+1)/2
	n := level{c: make([]float64, 3*nw*nh), k: make([]float64, nw*nh), w: nw, h: nh}

	for y := range l.h {
		for x := range l.w {
			i := y*l.w + x
			o := (y>>1)*nw + (x >> 1)
			n.k[o] += l.k[i]

			for j := range 3 {
				n.c[3*o+j] += l.c[3*i+j]
			}
		}
	}

	return n
}

// pull fills the level l from the filled level u above it.
func pull(l, u level) {
	for y := range l.h {
		for x := range l.w {
			i := y*l.w + x
			a := math.Min(1, l.k[i])
			up := sample(u, (float64(x)+0.5)/2-0.5, (float64(y)+0.5)/2-0.5)

			for j := range 3 {
				own := 0.0
				if l.k[i] > 0 {
					own = l.c[3*i+j] / l.k[i]
				}

				l.c[3*i+j] = a*own + (1-a)*up[j]
			}

			l.k[i] = 1
		}
	}
}

// sample is the bilinear color of a level at (x, y), from the pixels of
// the level that have a weight.
func sample(u level, x, y float64) [3]float64 {
	x0 := max(0, min(u.w-1, int(math.Floor(x))))
	y0 := max(0, min(u.h-1, int(math.Floor(y))))
	x1 := min(u.w-1, x0+1)
	y1 := min(u.h-1, y0+1)
	fx := math.Max(0, math.Min(1, x-float64(x0)))
	fy := math.Max(0, math.Min(1, y-float64(y0)))

	var out [3]float64

	wsum := 0.0
	taps := [4]struct {
		u, v int
		f    float64
	}{
		{x0, y0, (1 - fx) * (1 - fy)}, {x1, y0, fx * (1 - fy)},
		{x0, y1, (1 - fx) * fy}, {x1, y1, fx * fy},
	}

	for _, t := range taps {
		o := t.v*u.w + t.u
		if u.k[o] <= 0 || t.f == 0 {
			continue
		}

		for j := range 3 {
			out[j] += t.f * u.c[3*o+j] / u.k[o]
		}

		wsum += t.f
	}

	if wsum > 0 {
		for j := range 3 {
			out[j] /= wsum
		}
	}

	return out
}

// smudgeRays are the directions to the art that an open pixel takes its
// color from: south-east, so the art smudges north-west into the hole.
var smudgeRays = [][2]float64{{1, 1}, {1, 0.5}, {0.5, 1}}

// smudge fills each open pixel from the first source pixel along each
// ray, weighted by the inverse distance. A pixel no ray reaches takes the
// push-pull fill of the sources.
func smudge(px, open, src []uint8, w, h int) {
	if !anySet(open) {
		return
	}

	fill := clone(px)
	bleed(fill, src, w, h)

	for y := range h {
		for x := range w {
			i := y*w + x
			if open[i] == 0 {
				continue
			}

			acc, sum := smudgeAt(px, src, w, h, x, y)
			for k := range 3 {
				if sum > 0 {
					px[4*i+k] = u8(acc[k] / sum)
				} else {
					px[4*i+k] = fill[4*i+k]
				}
			}
		}
	}
}

func smudgeAt(px, src []uint8, w, h, x, y int) ([3]float64, float64) {
	var acc [3]float64

	sum := 0.0

	for _, r := range smudgeRays {
		for t := 1; ; t++ {
			u := jsRound(float64(x) + r[0]*float64(t))
			v := jsRound(float64(y) + r[1]*float64(t))

			if u >= w || v >= h {
				break
			}

			j := v*w + u
			if src[j] == 0 {
				continue
			}

			wt := 1 / math.Hypot(r[0]*float64(t), r[1]*float64(t))
			for k := range 3 {
				acc[k] += float64(px[4*j+k]) * wt
			}

			sum += wt

			break
		}
	}

	return acc, sum
}

// frameMatch is the most color difference (summed over R, G and B) of the
// two ends of an axis that frameFill blends: ends across an edge of the
// frame do not match.
const frameMatch = 60

// frameAxes are the axes of frameFill: across, down, the diagonals, and
// the slopes of the title banner.
var frameAxes = [][2]float64{{1, 0}, {0, 1}, {1, 1}, {1, -1}, {1, -0.18}, {1, -0.5}, {1, 0.5}}

// frameJob holds the inputs of frameFill.
type frameJob struct {
	px, open, src, stop, rest, fill []uint8
	w, h                            int
	max                             float64
}

// rayEnd is the first source along a ray: its pixel and its distance.
type rayEnd struct {
	j int
	d float64
}

func (f *frameJob) end(x, y int, dx, dy float64) (rayEnd, bool) {
	for t := 1; float64(t) <= f.max; t++ {
		u := jsRound(float64(x) + dx*float64(t))
		v := jsRound(float64(y) + dy*float64(t))

		if u < 0 || v < 0 || u >= f.w || v >= f.h {
			return rayEnd{}, false
		}

		j := v*f.w + u
		if f.src[j] != 0 {
			return rayEnd{j: j, d: float64(t) * math.Hypot(dx, dy)}, true
		}

		if f.stop[j] != 0 {
			return rayEnd{}, false
		}
	}

	return rayEnd{}, false
}

// frameFill fills the open pixels from the frame sources around them (the
// plate, the banner, the printed strip), along the frame: for each axis it
// finds the first source both ways, up to max px, and takes the axis whose
// two ends match best, blended by distance. With no axis that has two
// ends, the nearest end fills the pixel; with none at all, the pixel goes
// to rest, for the art smudge.
func frameFill(f *frameJob) {
	for y := range f.h {
		for x := range f.w {
			i := y*f.w + x
			if f.open[i] != 0 {
				f.fillAt(i, x, y)
			}
		}
	}
}

func (f *frameJob) fillAt(i, x, y int) {
	var (
		best     [2]rayEnd
		bestDiff = -1.0
		near     rayEnd
		haveNear bool
		consider = func(e rayEnd) {
			if !haveNear || e.d < near.d {
				near, haveNear = e, true
			}
		}
	)

	for _, ax := range frameAxes {
		a, okA := f.end(x, y, ax[0], ax[1])
		b, okB := f.end(x, y, -ax[0], -ax[1])

		if okA {
			consider(a)
		}

		if okB {
			consider(b)
		}

		if !okA || !okB {
			continue
		}

		diff := 0.0
		for k := range 3 {
			diff += math.Abs(float64(f.fill[4*a.j+k]) - float64(f.fill[4*b.j+k]))
		}

		if diff < frameMatch && (bestDiff < 0 || diff < bestDiff) {
			best, bestDiff = [2]rayEnd{a, b}, diff
		}
	}

	switch {
	case bestDiff >= 0:
		a, b := best[0], best[1]
		for k := range 3 {
			f.px[4*i+k] = u8(
				(float64(f.fill[4*a.j+k])*b.d + float64(f.fill[4*b.j+k])*a.d) / (a.d + b.d),
			)
		}
	case haveNear:
		for k := range 3 {
			f.px[4*i+k] = f.fill[4*near.j+k]
		}
	default:
		f.rest[i] = 1
	}
}

// composite draws the straight pixels d over the pixels px (source-over).
func composite(px, d []uint8) {
	for i := 0; i < len(px); i += 4 {
		a := float64(d[i+3])
		if a == 0 {
			continue
		}

		for k := range 3 {
			px[i+k] = u8((float64(d[i+k])*a + float64(px[i+k])*(255-a)) / 255)
		}
	}
}

func clone(s []uint8) []uint8 { return append([]uint8(nil), s...) }

func anySet(s []uint8) bool {
	for _, v := range s {
		if v != 0 {
			return true
		}
	}

	return false
}
