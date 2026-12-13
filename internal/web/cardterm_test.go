package web

import (
	"context"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/dmikalova/keyforge-ui/cardview"
)

// TestCardTerms checks the searches of the values of a card view.
func TestCardTerms(t *testing.T) {
	for _, c := range []struct{ got, want string }{
		{cardTerm("trait", "Giant"), "card(trait:giant)"},
		{cardTerm("type", "Token Creature"), `card(type:"token creature")`},
		{cardTerm("artist", `Ramon "R" Puasa Jr.`), `card(artist:"ramon r puasa jr.")`},
		{cardTerm("keyword", "splash-attack"), "card(keyword:splash-attack)"},
		{cardTerm("rarity", ""), ""},
		{numberTerm("power", "5"), "card(power=5)"},
		{numberTerm("power", "X"), ""},
	} {
		if c.got != c.want {
			t.Errorf("term = %q, want %q", c.got, c.want)
		}
	}
}

// TestTermLink checks that a value with a term links to its search, and a
// value without one stays text.
func TestTermLink(t *testing.T) {
	label := templ.Raw("Giant")

	var b strings.Builder
	if err := termLink(
		cardview.Value{Term: "card(trait:giant)"},
		label,
	).Render(context.Background(), &b); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(b.String(), `href="/?q=card%28trait%3Agiant%29"`) ||
		!strings.Contains(b.String(), `data-term="card(trait:giant)"`) {
		t.Errorf("termLink = %s", b.String())
	}

	b.Reset()

	if err := termLink(cardview.Value{}, label).Render(context.Background(), &b); err != nil {
		t.Fatal(err)
	}

	if b.String() != "Giant" {
		t.Errorf("termLink without a term = %s", b.String())
	}
}
