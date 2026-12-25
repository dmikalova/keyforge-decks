package cardartoverlay_test

import (
	"context"
	"errors"
	"image"
	"image/color"
	"testing"

	"github.com/dmikalova/keyforge-decks/internal/cardartoverlay"
	"github.com/dmikalova/keyforge-decks/internal/cardartoverlay/cardartoverlaytest"
)

const cardURL = cardartoverlay.Bucket + "cards/woe/001.webp?v=1"

func compositor() (*cardartoverlay.Compositor, *cardartoverlaytest.Transport) {
	c, t := cardartoverlaytest.Client()

	return cardartoverlay.New(c, cardartoverlay.Bucket+"cardart-overlay/v3/"), t
}

// changed counts the pixels of the box that differ from a plain card.
func changed(t *testing.T, m *image.RGBA, r image.Rectangle) int {
	t.Helper()

	plain, _ := compositor()

	base, err := plain.Compose(context.Background(), cardartoverlay.Spec{Card: cardURL}, 2)
	if err != nil {
		t.Fatal(err)
	}

	n := 0

	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if far(m.RGBAAt(x, y), base.RGBAAt(x, y)) {
				n++
			}
		}
	}

	return n
}

// far reports whether two pixels differ by more than the rounding of a
// draw.
func far(a, b color.RGBA) bool {
	d := func(x, y uint8) bool { return int(x) > int(y)+3 || int(y) > int(x)+3 }

	return d(a.R, b.R) || d(a.G, b.G) || d(a.B, b.B) || d(a.A, b.A)
}

func TestCompose(t *testing.T) {
	// The places from the third down, and the top of the logo box: the
	// column starts inside the logo box.
	column := image.Rect(20, 240, 130, 470)
	logo := image.Rect(0, 0, 190, 85)
	cases := []struct {
		name   string
		spec   cardartoverlay.Spec
		column bool
		logo   bool
	}{
		{
			name: "icons",
			spec: cardartoverlay.Spec{
				House: "brobnar",
				Icons: []string{"draw", "damage", "amber"},
			},
			column: true,
		},
		{name: "printed only", spec: cardartoverlay.Spec{House: "brobnar", Amber: 2}},
		{
			name: "house icon moves the printed Æmber",
			spec: cardartoverlay.Spec{
				House: "brobnar",
				Amber: 2,
				Icons: []string{"brobnar", "elders"},
			},
			column: true,
		},
		{
			name: "upgrade logo swap under printed Æmber",
			spec: cardartoverlay.Spec{
				House: "staralliance", Amber: 1, Icons: []string{"draw", "damage"},
				Logo: "brobnar", Was: "staralliance", Type: "upgrade",
			},
			column: true, logo: true,
		},
		{
			name: "creature logo swap",
			spec: cardartoverlay.Spec{
				House: "staralliance",
				Logo:  "Brobnar",
				Was:   "Star Alliance",
				Type:  "creature",
			},
			logo: true,
		},
		{
			name: "artifact logo swap",
			spec: cardartoverlay.Spec{
				House: "brobnar",
				Logo:  "dis",
				Was:   "brobnar",
				Type:  "artifact",
			},
			logo: true,
		},
		{
			name: "houseless card gets the deck house logo",
			spec: cardartoverlay.Spec{Logo: "brobnar", Type: "creature"},
			logo: true,
		},
		{
			name: "gigantic",
			spec: cardartoverlay.Spec{
				House:    "brobnar",
				Gigantic: true,
				Icons:    []string{"amber", "draw", "draw"},
			},
			column: true,
		},
		{
			name: "no fitted logo keeps the print",
			spec: cardartoverlay.Spec{Logo: "mars", Was: "dis", Type: "creature"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := compositor()
			tc.spec.Card = cardURL

			m, err := c.Compose(context.Background(), tc.spec, 2)
			if err != nil {
				t.Fatal(err)
			}

			if m.Bounds() != image.Rect(0, 0, 600, 840) {
				t.Fatalf("bounds %v", m.Bounds())
			}

			if n := changed(t, m, column); (n > 0) != tc.column {
				t.Errorf("%d column pixels changed", n)
			}

			if n := changed(t, m, logo); (n > 0) != tc.logo {
				t.Errorf("%d logo pixels changed", n)
			}
		})
	}
}

func TestComposeCaches(t *testing.T) {
	c, tr := compositor()
	spec := cardartoverlay.Spec{Card: cardURL, Icons: []string{"draw"}}

	if _, err := c.Compose(context.Background(), spec, 1); err != nil {
		t.Fatal(err)
	}

	n := tr.Requests.Load()
	if _, err := c.Compose(context.Background(), spec, 1); err != nil {
		t.Fatal(err)
	}

	if tr.Requests.Load() != n {
		t.Errorf("%d requests, then %d", n, tr.Requests.Load())
	}
}

func TestComposeErrors(t *testing.T) {
	c, _ := compositor()

	if _, err := c.Compose(
		context.Background(),
		cardartoverlay.Spec{Card: "https://example.com/a.webp"},
		2,
	); err == nil {
		t.Error("a card image outside the bucket draws")
	}

	_, err := c.Compose(
		context.Background(),
		cardartoverlay.Spec{Card: cardartoverlay.Bucket + "cards/missing.webp"},
		2,
	)
	if !errors.Is(err, cardartoverlay.ErrNotFound) {
		t.Errorf("missing card: %v", err)
	}

	cl, _ := cardartoverlaytest.Client()
	bad := cardartoverlay.New(cl, cardartoverlay.Bucket+"missing/")

	if _, err := bad.Compose(
		context.Background(),
		cardartoverlay.Spec{Card: cardURL},
		2,
	); !errors.Is(
		err,
		cardartoverlay.ErrNotFound,
	) {
		t.Errorf("missing layout: %v", err)
	}

	gone := cardartoverlay.New(cl, cardartoverlay.Bucket+"cardart-overlay/v3/").
		WithCircles(cardartoverlay.Bucket + "missing/")
	spec := cardartoverlay.Spec{Card: cardURL, Icons: []string{"elders"}}

	if _, err := gone.Compose(
		context.Background(),
		spec,
		2,
	); !errors.Is(
		err,
		cardartoverlay.ErrNotFound,
	) {
		t.Errorf("missing circle: %v", err)
	}
}

func TestComposeAccolades(t *testing.T) {
	// The test badge is a 48 x 48 disc, so one badge is 40 x 40 at scale 1,
	// right of the art: x 228 to 268, from y 55 (creature) or y 75
	// (gigantic), or from y 98 below the creature maverick marker. The boxes
	// are at scale 2, inside the badge.
	creature := image.Rect(464, 118, 528, 182)
	gigantic := image.Rect(464, 158, 528, 222)
	belowMark := image.Rect(464, 204, 528, 268)
	cases := []struct {
		name string
		spec cardartoverlay.Spec
		box  image.Rectangle
		want bool
	}{
		{
			name: "creature",
			spec: cardartoverlay.Spec{Type: "creature", Accolades: []string{"a"}},
			box:  creature,
			want: true,
		},
		{
			name: "missing badge",
			spec: cardartoverlay.Spec{Type: "creature", Accolades: []string{"missing"}},
			box:  creature,
		},
		{
			name: "below the maverick marker",
			spec: cardartoverlay.Spec{
				Type: "creature", Logo: "dis", Was: "brobnar", Accolades: []string{"a"},
			},
			box:  belowMark,
			want: true,
		},
		{
			name: "upgrade",
			spec: cardartoverlay.Spec{Type: "upgrade", Accolades: []string{"a"}},
			box:  creature,
		},
		{
			name: "gigantic",
			spec: cardartoverlay.Spec{Type: "creature", Gigantic: true, Accolades: []string{"a"}},
			box:  gigantic,
			want: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := compositor()
			tc.spec.Card = cardURL

			m, err := c.Compose(context.Background(), tc.spec, 2)
			if err != nil {
				t.Fatal(err)
			}

			if n := changed(t, m, tc.box); (n > 0) != tc.want {
				t.Errorf("%d badge pixels changed", n)
			}
		})
	}
}
