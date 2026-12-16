package web

import (
	"slices"
	"testing"

	"github.com/dmikalova/keyforge-data/rulingsfeed"
	"github.com/dmikalova/keyforge-ui/cardview"
)

func TestRulingViewsSources(t *testing.T) {
	t.Parallel()

	got := RulingViews([]rulingsfeed.Ruling{
		{
			Kind:   "commentary",
			Answer: "A.",
			Source: "Rulebook, Issue #34 (https://x.example/34)",
			Sources: []rulingsfeed.Source{
				{Title: "Rulebook"},
				{Title: "Issue #34", URL: "https://x.example/34"},
			},
		},
		{Kind: "faq", Answer: "B."},
	})

	want := []cardview.Link{{Title: "Rulebook"}, {Title: "Issue #34", URL: "https://x.example/34"}}
	if !slices.Equal(got[0].Sources, want) || got[1].Sources != nil {
		t.Errorf("sources %+v, %+v", got[0].Sources, got[1].Sources)
	}
}
