package web

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/sets"
	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/keyforge-ui/cardview"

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

	if rows[0].Link != "troll" || rows[1].Link != "troll" || rows[2].Link != "troll-2" ||
		v.CardViews[1].Link != "troll-2" {
		t.Errorf("links %q %q %q", rows[0].Link, rows[1].Link, rows[2].Link)
	}

	v.Linked = "troll-2"
	m := deckMeta(v)
	if m.OG.Title != "Troll · "+v.Name || !strings.HasSuffix(m.OG.Image, "cota/100.webp") ||
		m.OG.ImageWidth != CardImageWidth {
		t.Errorf("linked OG = %+v", m.OG)
	}

	v.Linked = "gone"
	if m := deckMeta(v); m.OG.Title != v.Name || strings.HasSuffix(m.OG.Image, ".webp") &&
		strings.Contains(m.OG.Image, "/cards/") {
		t.Errorf("unknown link OG = %+v", m.OG)
	}

	k := v.CardViews[0].Card
	if k.House.Value != "Brobnar" || k.Type.Value != "Creature" || len(k.Rarities) != 1 ||
		k.Rarities[0].Value != "Rare" || len(k.Copy) != 1 || k.Copy[0].Value != "Maverick" ||
		len(k.Stats) != 2 || k.Stats[0].Value != "0" || k.Stats[1].Value != "1" ||
		!strings.HasSuffix(k.Image, "cota/100.webp") {
		t.Errorf("card = %+v", k)
	}

	if len(k.Prints) != 3 || k.Print != 0 || k.Prints[0].Full != "Call of the Archons #100" ||
		k.Prints[1].Full != "aoa #50" || len(k.Prints[0].Flavor) != 1 ||
		k.Prints[0].Flavor[0][0].Text != "Big." || len(k.Prints[1].Text) != 0 {
		t.Errorf("prints = %+v", k.Prints)
	}

	// The deck page shows no Menagerie packets and no related cards: the
	// gallery shows them.
	if len(k.Notes) != 1 || len(k.Related) != 0 || len(k.Packets) != 0 {
		t.Errorf("notes %v, related %+v, packets %+v", k.Notes, k.Related, k.Packets)
	}

	view := render(t, k.Template("card-0", cardview.Standard()))
	for _, want := range []string{
		`<a href="https://gallery.keyforge.cards/card/troll-brobnar" target="_blank" rel="noopener">Troll<svg class="mk-icon mk-card-ext"`,
		`<dt>This copy</dt>`,
		`<p class="kf-cv-flavor"> Big.</p>`,
	} {
		if !strings.Contains(view, want) {
			t.Errorf("no %s in the card view:\n%s", want, view)
		}
	}

	// The view has no set list and no house buttons.
	for _, notWant := range []string{"kf-cv-sets", "kf-cv-print", "kf-cv-related"} {
		if strings.Contains(view, notWant) {
			t.Errorf("has %s in the card view:\n%s", notWant, view)
		}
	}

	html := render(t, cardRow(rows[0]))
	if !strings.Contains(
		html,
		`data-mk-peek="#card-0" data-mk-peek-open data-mk-peek-link="troll"`,
	) ||
		strings.Contains(html, "data-mk-peek-img") {
		t.Errorf("row = %s", html)
	}
}

// TestPacketList checks that each packet name is a chip that searches its
// decks, with the description under it.
func TestPacketList(t *testing.T) {
	html := render(t, packetList([]cards.Packet{
		{Name: "Clocks", Description: "Geistoid Clocks have appeared."},
		{Name: "Leader"},
	}))

	for _, want := range []string{
		`<li class="packet"><a class="chip packet-chip" href="/?q=packet%3A%22Clocks%22"`,
		`>Clocks</a><p class="packet-text">Geistoid Clocks have appeared.</p></li>`,
		`<li class="packet"><a class="chip packet-chip" href="/?q=packet%3A%22Leader%22"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("no %s in %s", want, html)
		}
	}

	if strings.Count(html, "packet-text") != 1 {
		t.Errorf("a packet without a description has a text: %s", html)
	}
}

func TestPreviewPackets(t *testing.T) {
	d := DeckView{ID: "abc", Name: "Deck", Packets: []cards.Packet{
		{Name: "Clocks", Description: "Geistoid Clocks have appeared."},
		{Name: "Leader"},
	}}
	if !d.HasExtras() {
		t.Error("a deck with packets has no extras")
	}

	html := render(t, preview(d))
	for _, want := range []string{
		`<div class="preview-extra preview-packets"><h3><span>Packets</span></h3>`,
		`<li class="packet"><a class="tile-term mk-hit" href="/?q=packet%3A%22Clocks%22" data-term="packet:&#34;Clocks&#34;"`,
		`>Clocks</a><p class="packet-text">Geistoid Clocks have appeared.</p></li>`,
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

func TestKeywordValuesAbilityIcon(t *testing.T) {
	_, abilities, _ := keywordValues(&card.Card{Abilities: []string{"beforefight"}}, nil)

	if len(abilities) != 1 || abilities[0].Icon.URL != kfui.AbilityIcon("beforefight") {
		t.Errorf("abilities: %+v", abilities)
	}
}

func TestEnhancedCards(t *testing.T) {
	troll := &card.Card{
		ID: "troll-brobnar", Title: "Troll", House: "brobnar", Type: "creature", Aember: 1,
		Printings: []card.Printing{{Set: "cota", Number: "100", Image: "cota/100.webp"}},
	}
	plain := deckindex.Copy{
		Card: troll, Printing: &troll.Printings[0],
		Print: deckindex.Print{DeckHouse: "brobnar"},
	}
	enhanced := plain
	enhanced.Bonus = []string{"untamed", "aember", "capture"}

	v := DeckView{Houses: []HouseGroup{{Cards: []CardRow{
		NewCardRow(plain, titleWords), NewCardRow(enhanced, titleWords),
	}}}}
	v.AddCardViews(CardData{HouseName: titleWords})

	// An enhanced copy has its own view, with its own image.
	if len(v.CardViews) != 2 || v.CardViews[0].Overlay != nil {
		t.Fatalf("views %+v", v.CardViews)
	}

	s := v.CardViews[1].Overlay
	if s.House != "brobnar" || s.Amber != 1 ||
		strings.Join(s.Icons, ",") != "untamed,amber,capture" ||
		!strings.HasSuffix(s.Card, "cota/100.webp") {
		t.Fatalf("enhance = %+v", s)
	}

	// The image ID carries the spec, so a peek of a deck preview has it.
	id := s.ImageID()
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(id, overlayIDPrefix))
	if err != nil || !bytes.Contains(b, []byte(`"icons":["untamed","amber","capture"]`)) {
		t.Fatalf("image ID %s: %s %v", id, b, err)
	}

	view := render(t, v.CardViews[1].Card.Template("card-1", v.CardViews[1].Options()))
	if !strings.Contains(view, `id="`+id+`"`) {
		t.Errorf("no image ID in the card view:\n%s", view)
	}

	// This copy lists the bonus icons.
	if c := v.CardViews[1].Card.Copy; len(c) != 3 || c[1].Value != "Æmber" {
		t.Errorf("copy = %+v", c)
	}

	// A gigantic card says so, and a normal card leaves the field out of the ID.
	if s.Gigantic || bytes.Contains(b, []byte("gigantic")) {
		t.Errorf("normal card: %+v %s", s, b)
	}

	troll.Flags = []string{"gigantic"}
	if g := overlaySpec(NewCardRow(enhanced, titleWords), nil); !g.Gigantic {
		t.Errorf("gigantic card: %+v", g)
	}
}

func TestOverlayLogo(t *testing.T) {
	troll := &card.Card{
		ID: "troll-brobnar", Title: "Troll", House: "brobnar", Type: "creature",
		Printings: []card.Printing{
			{Set: "cota", Number: "100", Image: "cota/100.webp"},
			{Set: "wc", Number: "5", Image: "wc/5.webp", House: card.HouseNone},
		},
	}
	same := deckindex.Copy{
		Card: troll, Printing: &troll.Printings[0],
		Print: deckindex.Print{DeckHouse: "brobnar"},
	}
	if s := overlaySpec(NewCardRow(same, titleWords), nil); s != nil {
		t.Errorf("same house: %+v", s)
	}

	// Accolades give every card an overlay, and the frame places them.
	if s := overlaySpec(NewCardRow(same, titleWords), []string{"KFC25_ArchonOpen"}); s == nil ||
		s.Type != "creature" || len(s.Accolades) != 1 || s.Logo != "" {
		t.Errorf("accolades: %+v", s)
	}

	maverick := same
	maverick.Print = deckindex.Print{DeckHouse: "dis", Maverick: true}
	if s := overlaySpec(NewCardRow(maverick, titleWords), nil); s == nil ||
		s.Logo != "dis" || s.Was != "brobnar" || s.Type != "creature" || len(s.Icons) != 0 {
		t.Errorf("maverick: %+v", s)
	}
	// cardart-overlay.js reads icons as a list: a copy with no bonus icons leaves
	// the field out, not null.
	if b, err := json.Marshal(overlaySpec(NewCardRow(maverick, titleWords), nil)); err != nil ||
		bytes.Contains(b, []byte(`"icons"`)) {
		t.Errorf("maverick JSON: %s", b)
	}

	// A houseless printing shows no logo to cover.
	houseless := same
	houseless.Printing = &troll.Printings[1]
	if s := overlaySpec(NewCardRow(houseless, titleWords), nil); s == nil ||
		s.Logo != "brobnar" || s.Was != "" {
		t.Errorf("houseless: %+v", s)
	}

	// A Martian Civil War faction shows the Mars logo: Clone Home in an
	// Elders pod gets it, and a Mars print in an Elders pod needs no swap.
	elders := houseless
	elders.Print = deckindex.Print{DeckHouse: "elders"}
	if s := overlaySpec(NewCardRow(elders, titleWords), nil); s == nil ||
		s.Logo != "mars" || s.Was != "" || s.House != "elders" {
		t.Errorf("houseless in elders: %+v", s)
	}

	marsCard := &card.Card{
		ID: "mars-card", Title: "Mars Card", House: "mars", Type: "creature",
		Printings: []card.Printing{{Set: "mcw", Number: "2", Image: "mcw/2.webp"}},
	}
	rebel := deckindex.Copy{
		Card: marsCard, Printing: &marsCard.Printings[0],
		Print: deckindex.Print{DeckHouse: "ironyxrebels"},
	}
	if s := overlaySpec(NewCardRow(rebel, titleWords), nil); s != nil {
		t.Errorf("mars print in ironyx rebels: %+v", s)
	}

	// An Ironyx Rebels print in its own pod keeps its logo.
	ironyxCard := &card.Card{
		ID: "ironyx-card", Title: "Ironyx Card", House: "ironyxrebels", Type: "creature",
		Printings: []card.Printing{{Set: "mcw", Number: "67", Image: "mcw/67.webp"}},
	}
	own := deckindex.Copy{
		Card: ironyxCard, Printing: &ironyxCard.Printings[0],
		Print: deckindex.Print{DeckHouse: "ironyxrebels"},
	}
	if s := overlaySpec(NewCardRow(own, titleWords), nil); s != nil {
		t.Errorf("ironyx print in ironyx rebels: %+v", s)
	}
}

func TestOverlayAnomaly(t *testing.T) {
	ecto := &card.Card{
		ID: "ectocharge-geistoid", Title: "Ecto-Charge", House: "geistoid", Type: "action",
		Aember: 1,
		Printings: []card.Printing{
			{Set: "dm", Number: "71", Image: "dm/71.webp"},
			{
				Set: "woe", Number: "A11", Image: "woe/A11.webp", Rarity: "Anomaly",
				Anomaly: true, House: card.HouseNone,
			},
		},
	}
	anomaly := deckindex.Copy{
		Card: ecto, Printing: &ecto.Printings[1],
		Print: deckindex.Print{DeckHouse: "staralliance"},
	}
	anomaly.Bonus = []string{"draw"}
	if s := overlaySpec(NewCardRow(anomaly, titleWords), nil); s == nil || !s.Redraw ||
		s.Logo != "staralliance" || s.Was != "" {
		t.Errorf("anomaly: %+v", s)
	}

	// A copy of the house printing keeps the printed Æmber.
	house := anomaly
	house.Printing = &ecto.Printings[0]
	house.Print.DeckHouse = "geistoid"
	if s := overlaySpec(NewCardRow(house, titleWords), nil); s == nil || s.Redraw {
		t.Errorf("house printing: %+v", s)
	}
}

// TestTwinList checks that the deck page and the deck preview link the
// other deck of a twin pair.
func TestTwinList(t *testing.T) {
	d := DeckView{ID: "abc", Name: "Pastoral Estelle", Twins: []TwinDeck{
		{ID: "def", Name: "Evil Twin of Pastoral Estelle"},
	}}
	if !d.HasExtras() {
		t.Error("a deck with a twin has no extras")
	}

	link := `<a class="chip packet-chip" href="/d/def/evil-twin-of-pastoral-estelle"`
	for name, html := range map[string]string{
		"deck page": render(t, extraColumn(d)),
		"preview":   render(t, preview(d)),
	} {
		if !strings.Contains(html, link) || !strings.Contains(html, "Deck twin<") {
			t.Errorf("%s: no twin link in %s", name, html)
		}
	}

	d.Twins = append(d.Twins, TwinDeck{ID: "ghi", Name: "Other"})
	if d.TwinHeading() != "Deck twins" {
		t.Errorf("heading of 2 twins = %q", d.TwinHeading())
	}
}
