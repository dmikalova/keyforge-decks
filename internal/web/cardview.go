package web

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/sets"
	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/keyforge-ui/cardview"

	"github.com/dmikalova/keyforge-decks/internal/cards"
)

// deckOptions are the options of the card view of a deck page: the shared
// card view of keyforge-ui, with the title, the sets and the related cards
// as links to the gallery in a new tab. The hover peek hides the sets and
// the related cards. A click or a tap opens the view in a dialog with all
// of them.
func deckOptions() cardview.Options {
	return cardview.Options{GalleryTitle: true}
}

// CardTemplate is the card view of one card copy of a deck page, in a
// template with the element ID ID.
type CardTemplate struct {
	ID   string
	Card cardview.Card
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

// deckCard is the card view data of one copy: the printing of the deck, the
// house of the copy, and the marks. The fields that the deck index leaves
// out (the keywords, the artist, the mentions) come from the dataset.
func deckCard(
	cp deckindex.Copy,
	row CardRow,
	cd CardData,
	setByID map[string]sets.Set,
) cardview.Card {
	c := cp.Card
	full := c
	if dc := cd.Dataset.Card(c.ID); dc != nil {
		full = dc
	}

	k := cardview.Card{
		ID:    c.ID,
		Title: c.Title,
		Image: row.Image,
		Type:  cardview.Value{Value: titleWords(c.Type), Icon: cardview.TypeIcon(c.Type, c.Type)},
		Print: -1,
	}

	if h := cp.Print.DeckHouse; h != "" && cd.HouseName != nil {
		name := cd.HouseName(h)
		k.House = cardview.Value{Value: name, Icon: cardview.HouseIcon(h, name)}
	}

	rarity := titleWords(row.Rarity)
	if row.Anomaly {
		rarity = "Anomaly"
	}

	if rarity != "" {
		k.Rarities = []cardview.Value{{Value: rarity, Icon: cardview.RarityIcon(rarity)}}
	}

	k.Copy = copyMarks(cp)
	k.Stats = stats(c)
	k.Keywords, k.Abilities, k.Enhance = keywordValues(full, cd.Dataset)

	for _, n := range c.Notes {
		k.Notes = append(k.Notes, n.Text)
	}

	for _, p := range cd.Dataset.CardPackets(c.Title) {
		k.Packets = append(k.Packets, cardview.Packet{Name: p.Name, Description: p.Description})
	}

	text, flavor, traits := c.Text, "", c.Traits
	if p := cp.Printing; p != nil {
		flavor = p.Flavor
		if p.Text != "" {
			text = p.Text
		}
	}

	if l := cd.Cards; l != nil {
		t := l.Printing(c, cp.Printing)
		k.Title = l.Title(c)

		if len(t.Traits) > 0 {
			traits = t.Traits
		}

		if t.Text != "" {
			text = t.Text
		}

		if t.Flavor != "" {
			flavor = t.Flavor
		}
	}

	for _, t := range traits {
		k.Traits = append(k.Traits, cardview.Value{Value: titleWords(t)})
	}

	k.Prints, k.Print = prints(full, cp.Printing, setByID)
	if k.Print >= 0 {
		ms := mentions(full.Mentions)
		p := &k.Prints[k.Print]
		p.Text = cardview.TextLines(text, ms, c.ID)
		p.Flavor = cardview.FlavorLines(flavor, ms, c.ID)
		p.Artist = cardview.Value{Value: full.Printings[k.Print].Artist}

		for _, e := range full.Printings[k.Print].Errors {
			p.Errors = append(p.Errors, cardview.Capitalize(e))
		}
	}

	k.Related = related(c, cd)

	return k
}

// copyMarks are the marks of the copy in the deck: Maverick and Legacy.
func copyMarks(cp deckindex.Copy) []cardview.Value {
	var out []cardview.Value

	if cp.Print.Maverick {
		out = append(out, cardview.Value{
			Value: "Maverick", Icon: cardview.Icon{URL: kfui.MarkIcon("maverick"), Mask: true},
		})
	}

	if cp.Legacy {
		out = append(out, cardview.Value{
			Value: "Legacy", Icon: cardview.Icon{URL: kfui.MarkIcon("legacy"), Mask: true},
		})
	}

	return out
}

// stats are the power, the armor and the Æmber of a card.
func stats(c *card.Card) []cardview.Value {
	var out []cardview.Value

	if c.Power != nil {
		out = append(out,
			cardview.Value{Label: "Power", Value: c.Power.String(), Badge: "power"},
			cardview.Value{Label: "Armor", Value: strconv.Itoa(c.Armor), Badge: "armor"},
		)
	}

	if c.Aember > 0 {
		out = append(out, cardview.Value{
			Label: "Æmber", Value: strconv.Itoa(c.Aember), Icon: cardview.StatIcon("Æmber"),
		})
	}

	return out
}

// keywordValues are the keywords, the ability triggers and the enhance
// icons of a card, with their names from the dataset labels.
func keywordValues(c *card.Card, ds *cards.Data) (keywords, abilities, enhance []cardview.Value) {
	label := func(kind, v string) string {
		if l := ds.Label(kind, v); l != "" {
			return l
		}

		return titleWords(strings.ReplaceAll(v, "-", " "))
	}

	for _, k := range slices.Sorted(maps.Keys(c.Keywords)) {
		v := label("keywords", k)
		if n := c.Keywords[k]; n > 0 {
			v += " " + strconv.Itoa(n)
		}

		keywords = append(keywords, cardview.Value{Value: v})
	}

	for _, a := range c.Abilities {
		abilities = append(abilities, cardview.Value{Value: label("abilities", a)})
	}

	for _, k := range slices.Sorted(maps.Keys(c.Enhance)) {
		name := label("enhance", k)
		enhance = append(enhance, cardview.Value{
			Value: name + " ×" + strconv.Itoa(c.Enhance[k]),
			Icon:  cardview.EnhanceIcon(k, name),
		})
	}

	return keywords, abilities, enhance
}

// prints are the printings of a card for the set list, and the index of
// the printing of the deck, or -1. Only the printing of the deck gets its
// text: the view shows the other printings as links to the gallery.
func prints(
	c *card.Card,
	shown *card.Printing,
	setByID map[string]sets.Set,
) ([]cardview.Print, int) {
	out := make([]cardview.Print, len(c.Printings))
	at := -1

	for i := range c.Printings {
		p := &c.Printings[i]
		code, name := p.Set, p.Set

		if s, ok := setByID[p.Set]; ok {
			code, name = s.Code, s.Name
		}

		out[i] = cardview.Print{
			Index:   i,
			Label:   code + " #" + p.Number,
			Full:    name + " #" + p.Number,
			Name:    name + " #" + p.Number,
			SetIcon: cardview.SetIcon(p.Set, name),
			Set:     cardview.Value{Value: name},
			Changed: p.Text != "",
		}

		if shown != nil && at < 0 && p.Set == shown.Set && p.Number == shown.Number &&
			p.House == shown.House && p.Image == shown.Image {
			at = i
		}
	}

	return out, at
}

// mentions are the mentions of a card for the card view.
func mentions(ms []card.Mention) []cardview.Mention {
	out := make([]cardview.Mention, len(ms))
	for i, m := range ms {
		out[i] = cardview.Mention{ID: m.ID, Title: m.Title}
	}

	return out
}

// related are the threads of related cards of a card, with the titles and
// the thumbnails from the dataset. A card that the dataset does not have
// is left out, and each card shows one time.
func related(c *card.Card, cd CardData) []cardview.Thread {
	var out []cardview.Thread

	seen := map[string]bool{c.ID: true}

	for _, r := range c.Related {
		t := cardview.Thread{Label: r.Label}

		for _, id := range r.Cards {
			rc := cd.Dataset.Card(id)
			if rc == nil || seen[id] {
				continue
			}

			seen[id] = true

			title := rc.Title
			if cd.Cards != nil {
				title = cd.Cards.Title(rc)
			}

			t.Cards = append(t.Cards, cardview.Ref{ID: id, Title: title, Image: thumb(rc)})
		}

		if len(t.Cards) > 0 {
			out = append(out, t)
		}
	}

	return out
}

// thumb is the image URL of the default printing of a card: the newest
// printing that is not an anomaly, a maverick or in another house, as in the
// card gallery.
func thumb(c *card.Card) string {
	for _, ok := range []func(p card.Printing) bool{
		func(p card.Printing) bool { return !p.Anomaly && !p.Maverick && p.House == "" },
		func(p card.Printing) bool { return !p.Anomaly },
		func(card.Printing) bool { return true },
	} {
		for _, p := range slices.Backward(c.Printings) {
			if p.Image != "" && ok(p) {
				return card.ImageBase + p.Image
			}
		}
	}

	return ""
}
