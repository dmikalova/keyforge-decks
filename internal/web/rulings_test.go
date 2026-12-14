package web

import (
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/rulingsfeed"
)

func TestDeckRulings(t *testing.T) {
	troll := &card.Card{
		ID: "troll-brobnar", Title: "Troll", House: "brobnar", Type: "creature",
		Printings: []card.Printing{{Set: "cota", Number: "100", Image: "cota/100.webp"}},
	}
	anger := &card.Card{
		ID: "anger", Title: "Anger", House: "brobnar", Type: "action",
		Printings: []card.Printing{{Set: "cota", Number: "1"}},
	}

	cp := deckindex.Copy{
		Card:     troll,
		Printing: &troll.Printings[0],
		Print:    deckindex.Print{DeckHouse: "brobnar"},
	}
	mav := cp
	mav.Print.Maverick = true
	ac := deckindex.Copy{
		Card:     anger,
		Printing: &anger.Printings[0],
		Print:    deckindex.Print{DeckHouse: "brobnar"},
	}

	ix := rulingsfeed.NewIndex(&rulingsfeed.File{Version: 1, Rulings: []rulingsfeed.Ruling{
		{
			ID:       "f1",
			Kind:     "faq",
			Question: "Does Troll heal?",
			Answer:   "Yes.",
			Cards:    []string{"troll-brobnar"},
		},
	}})

	v := DeckView{Houses: []HouseGroup{{Cards: []CardRow{
		NewCardRow(cp, titleWords), NewCardRow(mav, titleWords), NewCardRow(ac, titleWords),
	}}}}
	v.AddCardViews(CardData{HouseName: titleWords, Rulings: ix})

	// Two views of Troll list its rulings once, and Anger has none.
	if len(v.Rulings) != 1 || v.Rulings[0].Title != "Troll" || v.Rulings[0].PeekID != "card-0" {
		t.Fatalf("rulings = %+v", v.Rulings)
	}

	if k := v.CardViews[0].Card; len(k.Rulings) != 1 ||
		k.Rulings[0].Question != "Does Troll heal?" {
		t.Errorf("card view rulings = %+v", k.Rulings)
	}

	html := render(t, deckRulings(v.Rulings))
	for _, want := range []string{
		`<h2 id="rulings-head">Rulings</h2>`, `data-mk-peek="#card-0"`, `>Troll</button>`,
		"<strong>Q:</strong> Does Troll heal?", ">FAQ<",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("no %s in:\n%s", want, html)
		}
	}

	w := DeckView{Houses: []HouseGroup{{Cards: []CardRow{NewCardRow(cp, titleWords)}}}}
	w.AddCardViews(CardData{HouseName: titleWords})

	if len(w.Rulings) != 0 {
		t.Errorf("rulings without the feed = %+v", w.Rulings)
	}
}
