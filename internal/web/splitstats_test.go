package web

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

// TestSplitStats checks that the stats take two columns only when they are
// longer than the cards, and that the abilities are before the keywords.
func TestSplitStats(t *testing.T) {
	deck := func(cards, abilities, keywords int) DeckView {
		return DeckView{
			Houses:    []HouseGroup{{Slug: "mars", Cards: make([]CardRow, cards)}},
			Stats:     make([]Stat, 6),
			Abilities: make([]Stat, abilities),
			Keywords:  make([]Stat, keywords),
		}
	}

	if deck(12, 2, 2).SplitStats() {
		t.Error("short stats are in two columns")
	}

	long := deck(12, 6, 6)
	if !long.SplitStats() {
		t.Error("long stats are in one column")
	}

	// Cards outside the houses make the deck taller, so the stats fit.
	long.Houses = append(long.Houses, HouseGroup{Extra: true, Cards: make([]CardRow, 8)})
	if long.SplitStats() {
		t.Error("stats beside a tall deck are in two columns")
	}

	var b bytes.Buffer
	if err := previewStats(deck(12, 6, 6)).Render(context.Background(), &b); err != nil {
		t.Fatal(err)
	}

	html := b.String()
	if !strings.Contains(html, `class="preview-stats split"`) {
		t.Error("the stats have no split class")
	}

	a, k := strings.Index(html, "pstat-abilities"), strings.Index(html, "pstat-keywords")
	if a < 0 || k < a {
		t.Errorf("the abilities are at %d and the keywords at %d", a, k)
	}
}
