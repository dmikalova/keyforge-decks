package web

import (
	"slices"
	"strconv"
	"strings"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/sets"
	kfui "github.com/dmikalova/keyforge-ui"

	"github.com/dmikalova/keyforge-decks/internal/cards"
)

// DeckSections are the sections of the card view of a deck page: all of
// them. The hover peek hides the sets, the related cards and the gallery
// link. A click or a tap opens the view in a dialog with all of them.
const DeckSections = kfui.Full

// CardTemplate is the card view of one card copy of a deck page, in a
// template with the element ID ID.
type CardTemplate struct {
	ID   string
	Card kfui.Card
}

// CardData is what the card views of a deck page read besides the deck.
type CardData struct {
	// HouseName returns the name of a house slug.
	HouseName func(string) string
	// Sets are the sets of the index, for the set names.
	Sets []sets.Set
	// Dataset is the card dataset, for the titles of the related cards. Nil
	// shows no related cards.
	Dataset *cards.Data
	// Cards are the card translations of the page language, or nil.
	Cards *card.Localized
}

// AddCardViews makes the card view of each card row of the deck page: the
// row names the template of its view. Two copies with the same view share
// one template.
func (v *DeckView) AddCardViews(cd CardData) {
	setByID := make(map[string]sets.Set, len(cd.Sets))
	for _, s := range cd.Sets {
		setByID[s.Slug] = s
	}

	ids := map[string]string{}

	for i := range v.Houses {
		for j := range v.Houses[i].Cards {
			row := &v.Houses[i].Cards[j]
			if row.copy.Card == nil {
				continue
			}

			key := viewKey(row.copy)
			if id, ok := ids[key]; ok {
				row.PeekID = id

				continue
			}

			id := "card-" + strconv.Itoa(len(v.CardViews))
			ids[key] = id
			row.PeekID = id
			v.CardViews = append(v.CardViews, CardTemplate{
				ID:   id,
				Card: deckCard(row.copy, *row, cd, setByID),
			})
		}
	}
}

// packetTipID is the element ID of the description of the packet i. scope
// is empty on a deck page. In a list of decks, scope is the deck ID, so
// that two decks do not have the same IDs.
func packetTipID(scope string, i int) string {
	if scope == "" {
		return "packet-" + strconv.Itoa(i)
	}

	return "packet-" + scope + "-" + strconv.Itoa(i)
}

// viewKey tells two copies with the same card view apart from the others.
func viewKey(cp deckindex.Copy) string {
	img := ""
	if cp.Printing != nil {
		img = cp.Printing.Set + "/" + cp.Printing.Number + "/" + cp.Printing.Image
	}

	return strings.Join([]string{
		cp.Card.ID, img, cp.Print.DeckHouse,
		strconv.FormatBool(cp.Print.Maverick), strconv.FormatBool(cp.Legacy),
	}, "|")
}

// deckCard is the card view data of one copy: the printing of the deck,
// the house of the copy, and the marks.
func deckCard(cp deckindex.Copy, row CardRow, cd CardData, setByID map[string]sets.Set) kfui.Card {
	c := cp.Card
	k := kfui.Card{
		ID:       c.ID,
		Title:    c.Title,
		Image:    row.Image,
		Type:     titleWords(c.Type),
		Rarity:   titleWords(row.Rarity),
		Maverick: cp.Print.Maverick,
		Legacy:   cp.Legacy,
		Traits:   c.Traits,
		Text:     c.Text,
	}

	if row.Anomaly {
		k.Rarity = "Anomaly"
	}

	if h := cp.Print.DeckHouse; h != "" && cd.HouseName != nil {
		k.House = cd.HouseName(h)
		k.HouseIcon = HouseIcon(h, k.House).URL
	}

	if c.Power != nil {
		k.Power = c.Power.String()
		k.Armor = strconv.Itoa(c.Armor)
	}

	if c.Aember > 0 {
		k.Aember = strconv.Itoa(c.Aember)
	}

	if p := cp.Printing; p != nil {
		k.Flavor = p.Flavor
		if p.Text != "" {
			k.Text = p.Text
		}
	}

	for _, n := range c.Notes {
		k.Notes = append(k.Notes, n.Text)
	}

	localizeCard(&k, cp, cd.Cards)

	k.Sets = cardSets(c, setByID)
	k.Related = related(c, cd.Dataset)

	return k
}

// cardSets are the sets that print a card, oldest first, each one once.
func cardSets(c *card.Card, setByID map[string]sets.Set) []kfui.Set {
	var out []kfui.Set

	seen := map[string]bool{}

	for _, p := range c.Printings {
		if seen[p.Set] {
			continue
		}

		seen[p.Set] = true

		name := p.Set
		if s, ok := setByID[p.Set]; ok {
			name = s.Name
		}

		i := SetIcon(p.Set, name)
		out = append(out, kfui.Set{Name: name, Icon: i.URL, Mask: i.Mask})
	}

	return out
}

// related are the threads of related cards of a card, with the titles from
// the dataset. A card that the dataset does not have is left out.
func related(c *card.Card, ds *cards.Data) []kfui.Thread {
	var out []kfui.Thread

	for _, r := range c.Related {
		t := kfui.Thread{Label: r.Label}

		for _, id := range r.Cards {
			if rc := ds.Card(
				id,
			); rc != nil &&
				!slices.ContainsFunc(t.Cards, func(x kfui.CardRef) bool {
					return x.ID == id
				}) {
				t.Cards = append(t.Cards, kfui.CardRef{ID: id, Title: rc.Title})
			}
		}

		if len(t.Cards) > 0 {
			out = append(out, t)
		}
	}

	return out
}
