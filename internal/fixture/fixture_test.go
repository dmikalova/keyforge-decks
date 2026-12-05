package fixture

import "testing"

func TestIndex(t *testing.T) {
	x, err := Index()
	if err != nil {
		t.Fatal(err)
	}

	if n := x.Header().Decks; n < 1000 {
		t.Errorf("the fixture has %d decks", n)
	}
}

// TestEdgeIndex checks that the edge index has the deck of each edge case.
func TestEdgeIndex(t *testing.T) {
	x, err := EdgeIndex()
	if err != nil {
		t.Fatal(err)
	}

	cases := EdgeCases()
	if len(cases) < 10 {
		t.Fatalf("%d edge cases", len(cases))
	}

	have := 0

	for _, c := range cases {
		if _, ok := x.Deck(c.ID); ok {
			have++
		} else {
			t.Logf("not in the edge index: %s (%s)", c.ID, c.Case)
		}
	}

	if have != len(cases) {
		t.Errorf("the edge index has %d of %d edge decks", have, len(cases))
	}
}
