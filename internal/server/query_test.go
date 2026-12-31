package server

import (
	"testing"

	"github.com/dmikalova/keyforge-data/query"

	"github.com/dmikalova/keyforge-decks/internal/fixture"
)

func TestDeckIDOf(t *testing.T) {
	want := "680535ac-4a37-4e1b-8508-670765d5bbb8"

	for _, q := range []string{
		want,
		" 680535AC4A374E1B8508670765D5BBB8 ",
		"https://www.keyforgegame.com/deck-details/" + want,
		"decksofkeyforge.com/decks/" + want + "?powerLevel=1",
	} {
		if got, ok := deckIDOf(q); !ok || got != want {
			t.Errorf("deckIDOf(%q) = %q, %t", q, got, ok)
		}
	}

	for _, q := range []string{"", "house:mars", "name:" + want, want + " house:mars"} {
		if got, ok := deckIDOf(q); ok {
			t.Errorf("deckIDOf(%q) = %q", q, got)
		}
	}
}

func TestQueryHelpers(t *testing.T) {
	x, err := fixture.Index()
	if err != nil {
		t.Fatal(err)
	}

	if got := canonical(x, "  hous:x "); got != "hous:x" {
		t.Errorf("canonical of an error = %q", got)
	}

	if got := toggleTerm(x, "hous:x", "set:WoE"); got != "hous:x set:WoE" {
		t.Errorf("toggle on an error = %q", got)
	}

	if got := toggleTerm(x, "house:mars", "nocolon"); got != "house:mars" {
		t.Errorf("toggle of a bad term = %q", got)
	}

	if got := toggleTerm(x, `set:"Winds of Exchange" house:mars`, "set:WoE"); got != "house:mars" {
		t.Errorf("toggle off by name = %q", got)
	}

	if got := toggleTerm(x, "", "house:staralliance"); got != "house:staralliance" {
		t.Errorf("toggle on empty = %q", got)
	}

	if hasTerm(x, "hous:x", "house", "mars") || !hasTerm(x, "house:mars", "house", "mars") {
		t.Error("hasTerm")
	}

	if got := withSort(x, "house:mars", "nope", 1); got != "house:mars" {
		t.Errorf("unknown sort = %q", got)
	}

	if got := withSort(x, "hous:x", "name", 1); got != "hous:x" {
		t.Errorf("sort of an error = %q", got)
	}

	if got := withSort(
		x,
		"sort:random seed:3 house:mars",
		"power",
		1,
	); got != "house:mars sort:power" {
		t.Errorf("sort = %q", got)
	}

	if sortKey(x, "hous:x") != "" || sortKey(x, "sort:name") != "name" {
		t.Error("sortKey")
	}

	if facetTerm("set", "Dark Tidings") != `set:"Dark Tidings"` {
		t.Error(facetTerm("set", "Dark Tidings"))
	}

	if got := cut("abc def", []query.Span{{Start: -1, End: 99}}); got != "" {
		t.Errorf("cut = %q", got)
	}

	if setSlug(x, "nope") != "" || setSlug(x, "WoE") != "windsofexchange" {
		t.Error("setSlug")
	}
}

// TestCycleSort checks the clicks on a sort chip: the key, the key turned,
// then the newest decks.
func TestCycleSort(t *testing.T) {
	x, err := fixture.Index()
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct{ src, key, want string }{
		{"house:mars", "power", "house:mars sort:power"},
		{"house:mars sort:power", "power", "house:mars sort:-power"},
		{"house:mars sort:-power", "power", "house:mars"},
		{"house:mars sort:power order:asc", "power", "house:mars"},
		{"sort:name", "name", "sort:-name"},
		{"house:mars", "registered", "house:mars sort:-registered"},
		{"house:mars order:asc", "registered", "house:mars"},
		{"sort:-power", "name", "sort:name"},
		{"sort:random seed:1", "random", "sort:random(7)"},
		{"sort:random(1) limit:5", "power", "sort:power limit:5"},
		{"hous:x", "power", "hous:x"},
	} {
		if got := cycleSort(x, tc.src, tc.key, 7); got != tc.want {
			t.Errorf("cycleSort(%q, %q) = %q, want %q", tc.src, tc.key, got, tc.want)
		}
	}
}

// TestCanonicalRewrite checks the rewrite that Enter writes in the search
// bar: the fixes of a typed query and the full form.
func TestCanonicalRewrite(t *testing.T) {
	x, err := fixture.Index()
	if err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct{ in, want string }{
		{"s:woe h:mars", "set:windsofexchange and house:mars"},
		{"set: woe", "set:windsofexchange"},
		{"power >= 60", "power>=60"},
		{"name:the big one set:woe", `name:"the big one" and set:windsofexchange`},
		{"card(n:troll", "card(name:troll)"},
		{"card(n:troll))", "card(name:troll)"},
		{"card(bonus=5 is:anomaly,maverick,)", "card(bonus=5 and is:anomaly,maverick)"},
		{"has:anom", "is:anomaly"},
		{"has:maverick,", "is:maverick"},
	} {
		if got := canonical(x, c.in); got != c.want {
			t.Errorf("canonical(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
