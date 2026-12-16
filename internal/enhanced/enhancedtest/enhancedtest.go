// Package enhancedtest is a bucket for the tests of the enhanced images: a
// layout and plain images, with no network.
package enhancedtest

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
)

// Layers are the layers of the test layout. The Elders badge is missing,
// so a bonus Elders icon draws the house circle.
var Layers = []string{
	"badge-brobnar",
	"logo-brobnar",
	"logo-staralliance",
	"logo-dis",
	"plate-creature-staralliance",
	"plate-artifact-staralliance",
	"plate-upgrade-staralliance",
	"plate-creature-brobnar",
	"border-creature",
	"border-upgrade",
	"border-artifact",
	"maverick",
	"maverick-upgrade",
	"icon-draw",
	"icon-damage",
	"icon-amber",
	"lightning-1",
	"lightning-2",
	"lightning-3",
	"lightning-4",
	"lightning-5",
	"lightning-amber-1",
	"lightning-amber-2",
	"lightning-amber-3",
	"lightning-amber-4",
	"lightning-amber-5",
	"gem-1",
	"gem-2",
	"gem-3",
	"gem-4",
	"gem-5",
	"ribbon-brobnar-1",
	"ribbon-mars-1",
}

// Layout is the test layout.json.
func Layout() []byte {
	tri := []map[string]float64{{"X": 0, "Y": 0}, {"X": 60, "Y": 0}, {"X": 0, "Y": 60}}
	quad := []map[string]float64{
		{"X": 20, "Y": 40},
		{"X": 96, "Y": 40},
		{"X": 96, "Y": 96},
		{"X": 20, "Y": 96},
	}
	l := map[string]any{
		"build": "test",
		"mv":    map[string]float64{"w": 300, "h": 420},
		"cell": map[string]any{
			"x": 13.6,
			"y": []float64{57.2, 88.4, 119.6, 150.4, 181.6},
			"w": 48.8,
			"h": 51.6,
		},
		"badge": map[string]float64{"x": 24.2, "y": 25.4, "r": 13.8},
		"logo":  map[string]float64{"x": 0, "y": 0, "w": 96, "h": 96},
		"banners": map[string]any{
			"brobnar": []map[string]float64{
				{"X": 30, "Y": 40},
				{"X": 60, "Y": 40},
				{"X": 60, "Y": 70},
				{"X": 30, "Y": 70},
			},
		},
		"cuts": map[string]any{
			"logo-staralliance": tri,
			"art-upgrade":       quad,
			"plate-upgrade":     tri,
			"art-creature":      quad,
		},
		"maverick": map[string]float64{"x": 204, "y": 0, "w": 96, "h": 96},
		"mavericks": map[string]any{
			"upgrade": map[string]float64{"x": 224, "y": 164, "w": 76, "h": 76},
		},
		"layers": Layers,
	}

	b, err := json.Marshal(l)
	if err != nil {
		panic(err)
	}

	return b
}

// Transport serves the test bucket: layout.json, an opaque card image for
// a path under cards/, and a disc for every other image. A path with
// "missing" is a 404. It counts the requests.
type Transport struct {
	Requests atomic.Int64
}

// RoundTrip answers a request of the test bucket.
func (t *Transport) RoundTrip(r *http.Request) (*http.Response, error) {
	t.Requests.Add(1)

	p := r.URL.Path

	switch {
	case strings.Contains(p, "missing"):
		return answer(http.StatusNotFound, nil), nil
	case strings.HasSuffix(p, "layout.json"):
		return answer(http.StatusOK, Layout()), nil
	case strings.Contains(p, "/cards/"):
		return answer(http.StatusOK, card()), nil
	}

	return answer(http.StatusOK, disc(p)), nil
}

func answer(code int, body []byte) *http.Response {
	return &http.Response{
		StatusCode: code,
		Body:       io.NopCloser(bytes.NewReader(body)),
		Header:     http.Header{},
	}
}

// card is an opaque 300 x 420 image with a gradient.
func card() []byte {
	m := image.NewNRGBA(image.Rect(0, 0, 300, 420))
	for y := range 420 {
		for x := range 300 {
			m.SetNRGBA(
				x,
				y,
				color.NRGBA{R: uint8(x * 255 / 300), G: uint8(y * 255 / 420), B: 90, A: 255},
			)
		}
	}

	return encode(m)
}

// disc is a 48 x 48 image with a disc of a color of the path and a soft
// edge.
func disc(path string) []byte {
	var h uint8
	for _, c := range path {
		h = h*31 + uint8(c)
	}

	m := image.NewNRGBA(image.Rect(0, 0, 48, 48))

	for y := range 48 {
		for x := range 48 {
			d := (x-24)*(x-24) + (y-24)*(y-24)

			switch {
			case d < 18*18:
				m.SetNRGBA(x, y, color.NRGBA{R: h, G: 255 - h, B: 40, A: 255})
			case d < 22*22:
				m.SetNRGBA(x, y, color.NRGBA{R: h, G: 255 - h, B: 40, A: 120})
			}
		}
	}

	return encode(m)
}

func encode(m image.Image) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		panic(err)
	}

	return b.Bytes()
}

// Client is an HTTP client of a new test bucket.
func Client() (*http.Client, *Transport) {
	t := &Transport{}

	return &http.Client{Transport: t}, t
}
