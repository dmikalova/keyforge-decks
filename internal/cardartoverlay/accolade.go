package cardartoverlay

import (
	"errors"
	"image"
	"net/url"
)

// accoladeBox places the accolade badges at the right of the art, as
// config.accolades of cardart-overlay.js does, in 300 x 420 px: the badge
// width, the gap, the right edge, and for each frame the top of the first
// badge and the bottom of the art. The best badge is at the top. A
// gigantic card shows one large art over the whole image.
var accoladeBox = struct {
	w, gap, right float64
	top, bottom   map[string]float64
}{
	w: 40, gap: 2, right: 268,
	top:    map[string]float64{"creature": 55, "artifact": 85, "upgrade": 225, "gigantic": 75},
	bottom: map[string]float64{"creature": 205, "artifact": 235, "upgrade": 375, "gigantic": 225},
}

// AccoladeURL is the URL of the accolade badge with the file name name.
func AccoladeURL(name string) string {
	return Bucket + "accolades/" + url.PathEscape(name) + ".webp"
}

// accolades stacks the accolade badges at the right of the art, from the
// top. A badge that the bucket does not have is left out, as in the
// browser. The badges start below a maverick marker (markBottom) where
// they fit above the art bottom.
func (j *job) accolades(
	cv *canvas,
	names []string,
	typ string,
	gigantic bool,
	markBottom float64,
) error {
	imgs := make([]image.Image, 0, len(names))
	heights := make([]float64, 0, len(names))
	total := 0.0

	for _, n := range names {
		img, err := j.c.image(j.ctx, AccoladeURL(n))
		if errors.Is(err, ErrNotFound) {
			continue
		}

		if err != nil {
			return err
		}

		b := img.Bounds()
		h := accoladeBox.w * float64(b.Dy()) / float64(b.Dx())
		imgs = append(imgs, img)
		heights = append(heights, h)
		total += h
	}

	if len(imgs) == 0 {
		return nil
	}

	total += accoladeBox.gap * float64(len(imgs)-1)
	f, frameKey := j.f, plateVariant(typ)
	if gigantic {
		f, frameKey = frame{s: f.w / j.l.MV.W, w: f.w, h: f.h}, "gigantic"
	}

	x := accoladeBox.right - accoladeBox.w
	y := max(
		accoladeBox.top[frameKey],
		min(markBottom+accoladeBox.gap, accoladeBox.bottom[frameKey]-total),
	)

	for i, img := range imgs {
		cv.draw(img, f.x+x*f.s, f.y+y*f.s, accoladeBox.w*f.s, heights[i]*f.s)
		y += heights[i] + accoladeBox.gap
	}

	return nil
}
