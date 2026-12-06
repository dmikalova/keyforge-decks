package web

import (
	"testing"

	"github.com/dmikalova/keyforge-data/deckindex"
)

// TestDecklistParts checks what the deck list image gets from the page: the
// houses, the token, the extras with their type icons, and the named
// accolades only.
func TestDecklistParts(t *testing.T) {
	img := "https://mastervault-storage-prod.s3.amazonaws.com/media/accolades/TDVN2026.png"
	v := DeckView{
		ID:   "c0d25666-8505-4a99-88a0-077ac1da822a",
		Name: "Deck",
		Houses: []HouseGroup{
			{Slug: "mars", Name: "Mars", Cards: []CardRow{{Title: "A", Number: "001"}}},
			{Slug: "token", Extra: true, Cards: []CardRow{{Title: "Grunt"}}},
			{Slug: "prophecy", Extra: true, Cards: []CardRow{{Title: "Overreach"}}},
		},
		Accolades: []AccoladeView{
			{Name: "Treasure Deck Vietnam 2026", Image: img},
			{Name: deckindex.UnknownAccolade},
		},
	}

	d := v.Decklist()

	if len(d.Houses) != 1 || d.Token == nil || d.Token.Title != "Grunt" {
		t.Errorf("houses %v, token %v", d.Houses, d.Token)
	}

	if len(d.Extras) != 1 || d.Extras[0].Type != "prophecy" {
		t.Errorf("extras = %v", d.Extras)
	}

	if len(d.Accolades) != 1 || d.Accolades[0].Image != img {
		t.Errorf("accolades = %v, want the named one", d.Accolades)
	}
}
