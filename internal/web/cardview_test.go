package web

import (
	"context"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/sets"

	"github.com/dmikalova/keyforge-decks/internal/cards"
)

func render(t *testing.T, c templ.Component) string {
	t.Helper()

	var b strings.Builder
	if err := c.Render(context.Background(), &b); err != nil {
		t.Fatal(err)
	}

	return b.String()
}

func TestAddCardViews(t *testing.T) {
	power := card.Power{}
	troll := &card.Card{
		ID: "troll-brobnar", Title: "Troll", House: "brobnar", Type: "creature",
		Traits: []string{"giant"}, Text: "Troll cannot reap.", Power: &power, Armor: 1,
		Notes:   []card.Note{{Kind: "copies", Text: "Always 2+ copies"}},
		Related: []card.Related{{Label: "Evil twin", Cards: []string{"troll-et", "gone"}}},
		Printings: []card.Printing{
			{Set: "cota", Number: "100", Rarity: "Rare", Image: "cota/100.webp", Flavor: "Big."},
			{Set: "aoa", Number: "50", Rarity: "Rare", Image: "aoa/50.webp"},
			{Set: "cota", Number: "100", Rarity: "Rare"},
		},
	}
	ds := cards.NewData(&card.Dataset{Cards: []card.Card{{ID: "troll-et", Title: "Troll"}}})

	cp := deckindex.Copy{
		Card: troll, Printing: &troll.Printings[0],
		Print: deckindex.Print{DeckHouse: "brobnar", Maverick: true},
	}
	other := cp
	other.Print.Maverick = false

	v := DeckView{Houses: []HouseGroup{{Cards: []CardRow{
		NewCardRow(cp, titleWords), NewCardRow(cp, titleWords), NewCardRow(other, titleWords),
	}}}}
	v.AddCardViews(CardData{
		HouseName: titleWords,
		Sets:      []sets.Set{{Slug: "cota", Name: "Call of the Archons"}},
		Dataset:   ds,
	})

	rows := v.Houses[0].Cards
	if len(v.CardViews) != 2 || rows[0].PeekID != "card-0" || rows[1].PeekID != "card-0" ||
		rows[2].PeekID != "card-1" {
		t.Fatalf("views %d, rows %q %q %q", len(v.CardViews), rows[0].PeekID, rows[1].PeekID,
			rows[2].PeekID)
	}

	k := v.CardViews[0].Card
	if k.House != "Brobnar" || k.Type != "Creature" || k.Rarity != "Rare" || !k.Maverick ||
		k.Power != "0" || k.Armor != "1" || k.Flavor != "Big." ||
		!strings.HasSuffix(k.Image, "cota/100.webp") {
		t.Errorf("card = %+v", k)
	}

	if len(k.Sets) != 2 || k.Sets[0].Name != "Call of the Archons" || k.Sets[1].Name != "aoa" {
		t.Errorf("sets = %+v", k.Sets)
	}

	if len(k.Notes) != 1 || len(k.Related) != 1 || len(k.Related[0].Cards) != 1 ||
		k.Related[0].Cards[0].Title != "Troll" {
		t.Errorf("notes %v, related %+v", k.Notes, k.Related)
	}

	html := render(t, cardRow(rows[0]))
	if !strings.Contains(html, `data-mk-peek="#card-0" data-mk-peek-open`) ||
		strings.Contains(html, "data-mk-peek-img") {
		t.Errorf("row = %s", html)
	}

	// Without the dataset, the view has no related cards.
	v.CardViews = nil
	v.AddCardViews(CardData{HouseName: titleWords})

	if len(v.CardViews[0].Card.Related) != 0 {
		t.Errorf("related without the dataset: %+v", v.CardViews[0].Card.Related)
	}
}

func TestPacketList(t *testing.T) {
	html := render(t, packetList([]cards.Packet{
		{Name: "Clocks", Description: "Geistoid Clocks have appeared."},
		{Name: "Leader", Likely: true},
	}))

	for _, want := range []string{
		`<li class="packet" tabindex="0" aria-describedby="packet-0"><span class="title">Clocks</span>`,
		`<span class="packet-tip" id="packet-0" role="tooltip">Geistoid Clocks have appeared.</span>`,
		`<li class="packet"><span class="mark-tag likely" title="The packet model is not sure of this packet">likely</span> <span class="title">Leader</span>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("no %s in %s", want, html)
		}
	}

	if strings.Count(html, "packet-tip") != 1 {
		t.Errorf("a packet without a description has a tip: %s", html)
	}
}

func TestPreviewPackets(t *testing.T) {
	d := DeckView{ID: "abc", Name: "Deck", Packets: []cards.Packet{
		{Name: "Clocks", Description: "Geistoid Clocks have appeared."},
		{Name: "Leader", Likely: true},
	}}
	if !d.HasExtras() {
		t.Error("a deck with packets has no extras")
	}

	html := render(t, preview(d))
	for _, want := range []string{
		`<div class="preview-extra preview-packets"><h3><span>Packets</span></h3>`,
		`<li class="packet" tabindex="0" aria-describedby="packet-abc-0">`,
		`<span class="packet-tip" id="packet-abc-0" role="tooltip">Geistoid Clocks have appeared.</span>`,
		`<span class="mark-tag likely"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("no %s in %s", want, html)
		}
	}

	d.Packets = nil
	if html := render(t, preview(d)); strings.Contains(html, "preview-packets") {
		t.Errorf("a deck without packets shows packets: %s", html)
	}
}

// TestExtraColumn checks that the deck page has one column for the token
// creature and then the packets, and that the token creature heading and
// row have no extra token icon.
func TestExtraColumn(t *testing.T) {
	v := DeckView{
		Houses: []HouseGroup{
			{
				Slug:  "token",
				Name:  "Token creature",
				Extra: true,
				Cards: []CardRow{{Title: "Disciple", Token: true}},
			},
		},
		Packets: []cards.Packet{{Name: "Grey Monks"}},
	}

	html := render(t, extraColumn(v))
	token := strings.Index(html, "Token creature")
	packets := strings.Index(html, "Menagerie packets")

	if strings.Count(html, `class="house extras"`) != 1 || token < 0 || packets < token {
		t.Errorf("extra column: %s", html)
	}

	if strings.Contains(html, "mark-icon token") || strings.Contains(html, "<h2><img") {
		t.Errorf("extra token icon: %s", html)
	}
}
