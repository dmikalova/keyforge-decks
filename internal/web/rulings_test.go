package web

import (
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/rulingsfeed"
	kfui "github.com/dmikalova/keyforge-ui"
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
			Answer:   "Yes, after Anger.",
			Cards:    []string{"troll-brobnar"},
			Mentions: []rulingsfeed.Mention{{ID: "anger", Title: "Anger"}},
		},
		{ID: "c1", Kind: "commentary", Answer: "Anger is fine.", Cards: []string{"anger"}},
		{
			ID:     "s1",
			Kind:   "commentary",
			Answer: "Both cards ready a creature after the fight ends.",
			Cards:  []string{"anger", "troll-brobnar"},
		},
	}})

	v := DeckView{Houses: []HouseGroup{{Cards: []CardRow{
		NewCardRow(cp, titleWords), NewCardRow(mav, titleWords), NewCardRow(ac, titleWords),
	}}}}
	v.AddCardViews(CardData{HouseName: titleWords, Rulings: ix})

	// Two views of Troll list its rulings once.
	// The cards are in title order.
	if len(v.Rulings) != 2 || v.Rulings[0].Title != "Anger" ||
		v.Rulings[1].Title != "Troll" || v.Rulings[1].PeekID != "card-0" {
		t.Fatalf("rulings = %+v", v.Rulings)
	}

	// The card view of Troll has its own ruling and the shared one.
	if k := v.CardViews[0].Card; len(k.Rulings) != 2 ||
		k.Rulings[0].Question != "Does Troll heal?" {
		t.Errorf("card view rulings = %+v", k.Rulings)
	}

	html := render(t, deckRulings(v.Rulings, v.RulingOptions()))

	// A shared ruling shows in full once.
	if n := strings.Count(
		html,
		"<p>Both cards ready",
	); n != 1 ||
		strings.Contains(html, "continue") {
		t.Errorf("the shared ruling shows %d times in full:\n%s", n, html)
	}
	for _, want := range []string{
		`<h2 id="rulings-head">Rulings in this deck</h2>`,
		`<span class="deck-rulings-count">3</span>`,
		`<li id="ruling-1">`,
		`Same as <a href="#ruling-1">Anger</a>: Both cards ready a creature after the fight ends.`, `data-mk-peek="#card-0"`, `>Troll</button>`,
		"<strong>Q:</strong> Does Troll heal?", ">FAQ<",
		`<a class="kf-cv-mention" data-mk-peek="#card-2"`, `data-mk-peek-open`, `href="?card=`,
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

// TestDeckRulingCodexLink checks that a ruling with a Codex record has the
// link to it, and a ruling without one has none.
func TestDeckRulingCodexLink(t *testing.T) {
	t.Parallel()

	cs := []CardRulings{{ID: "anger", Title: "Anger", PeekID: "card-0", Rulings: []DeckRuling{
		{Kind: "faq", Answer: "Yes.", CodexID: "anger-2", Anchor: "r0"},
		{Kind: "commentary", Answer: "No link.", Anchor: "r1"},
	}}}

	html := render(t, deckRulings(cs, DeckView{}.RulingOptions()))
	if !strings.Contains(html, `href="https://codex.keyforge.cards/#anger-2"`) {
		t.Errorf("no Codex link in:\n%s", html)
	}

	if n := strings.Count(html, "deck-rulings-codex"); n != 1 {
		t.Errorf("%d Codex links, want 1", n)
	}
}

// TestRulingCardLink checks that a card of the deck opens its view on the
// page and another card links to the gallery, also for a card added after
// the link function was made.
func TestRulingCardLink(t *testing.T) {
	t.Parallel()

	cards := map[string]RulingCard{}
	link := rulingCardLink(cards)

	cards["anger"] = RulingCard{PeekID: "card-2", Link: "anger", Title: "Anger"}

	in := link("anger")
	if in["data-mk-peek"] != "#card-2" || in["href"] != "?card=anger" || in["target"] != nil {
		t.Errorf("a card of the deck = %v", in)
	}

	out := link("troll-brobnar")
	if out["target"] != "_blank" || out["href"] != kfui.GalleryCardURL("troll-brobnar") {
		t.Errorf("another card = %v", out)
	}
}
