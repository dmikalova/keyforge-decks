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
