package web

import (
	"slices"
	"testing"
)

func TestViewTokens(t *testing.T) {
	got := ViewTokens("no-rarity. together.bogus.no-rarity..no-overlay")
	want := []string{"no-rarity", "together", "no-overlay"}

	if !slices.Equal(got, want) {
		t.Fatalf("ViewTokens = %v, want %v", got, want)
	}
}

func TestViewSetShown(t *testing.T) {
	v := NewViewSet("no-stats.together")
	stats := ViewOption{Key: "stats", Off: true}
	keywords := ViewOption{Key: "keywords", Off: true}
	together := ViewOption{Key: "together"}

	if v.Shown(stats) || !v.Shown(keywords) || !v.Shown(together) {
		t.Fatalf(
			"Shown: stats %v keywords %v together %v",
			v.Shown(stats),
			v.Shown(keywords),
			v.Shown(together),
		)
	}
}
