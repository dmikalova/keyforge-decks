package web

import (
	"cmp"
	"encoding/base64"
	"encoding/json"
	"maps"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/cardquery"
	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/rulingsfeed"
	"github.com/dmikalova/keyforge-data/sets"
	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/keyforge-ui/cardview"
	"github.com/dmikalova/mklv-ui/peek"

	"github.com/dmikalova/keyforge-decks/internal/cards"
)

// CardTemplate is the card view of one card copy of a deck page, in a
// template with the element ID ID.
type CardTemplate struct {
	ID string
	// Link is the link name of the view (CardRow.Link).
	Link string
	// Image is the URL of the card image of the view, for a link preview.
	Image string
	Card  cardview.Card
	// Overlay is the overlay image of an enhanced copy, or nil.
	Overlay *OverlaySpec
	// Links gives the attributes of a card name in the rulings of the view, or is
	// nil for the links to the gallery.
	Links func(id string) templ.Attributes
}

// OverlaySpec is what cardart-overlay.js draws the overlay image of a copy from:
// the card image URL, the house of the copy, the printed Æmber, and the
// bonus icons in the Master Vault order (house slugs and icon kinds).
// Gigantic marks a gigantic card, whose image shows a smaller frame. Logo
// is the deck house when the image shows another house logo (Was) or none:
// a maverick, or a card that prints in the house of the deck. Type is the
// card type of a logo swap: it picks the corner plate under the logo.
// Redraw draws the printed Æmber from the layers: the anomaly frame prints
// it in a grey holder that leaves a gap above the first bonus icon.
// Accolades are the file names of the accolade badges of the deck, the
// best first. Type is set with them: the frame places the badges.
type OverlaySpec struct {
	Card      string   `json:"card"`
	House     string   `json:"house"`
	Amber     int      `json:"amber"`
	Icons     []string `json:"icons,omitempty"`
	Gigantic  bool     `json:"gigantic,omitempty"`
	Logo      string   `json:"logo,omitempty"`
	Was       string   `json:"was,omitempty"`
	Type      string   `json:"type,omitempty"`
	Redraw    bool     `json:"redraw,omitempty"`
	Accolades []string `json:"accolades,omitempty"`
}

// overlayIDPrefix starts the element ID of the image of an enhanced card
// view. The rest of the ID is the spec, as base64 JSON, so cardart-overlay-view.js
// can draw the image in a deck page and in the peek of a deck preview.
const overlayIDPrefix = "kfcao-"

// ImageID is the element ID of the image of an enhanced card view.
func (s OverlaySpec) ImageID() string {
	b, err := json.Marshal(s)
	if err != nil {
		return ""
	}

	return overlayIDPrefix + base64.RawURLEncoding.EncodeToString(b)
}

// Options are the card view options of the template.
func (t CardTemplate) Options() cardview.Options {
	o := cardview.Standard()
	o.CardLink = t.Links
	if t.Overlay != nil {
		o.ImageID = t.Overlay.ImageID()
	}

	o.Value = termLink

	return o
}

// overlaySpec is the overlay image of a card row, or nil for a copy with
// no image, or with no bonus icons, the house logo of its deck house and
// no accolades.
func overlaySpec(row CardRow, accolades []string) *OverlaySpec {
	was := imageHouse(row.copy)
	logo := logoHouse(row.house)
	// An Ironyx Rebels print in an Ironyx Rebels pod already shows its logo.
	swap := logo != "" && was != row.house && logoHouse(was) != logo
	if row.Image == "" || (len(row.bonus) == 0 && !swap && len(accolades) == 0) {
		return nil
	}

	s := &OverlaySpec{
		Card: row.Image, House: row.house, Amber: row.copy.Card.Aember,
		Gigantic: row.copy.Card.HasFlag("gigantic"),
		Redraw:   len(row.bonus) > 0 && anomalyFrame(row.copy),
	}
	if swap {
		s.Logo, s.Was, s.Type = logo, was, row.copy.Card.Type
	}
	if len(accolades) > 0 {
		s.Accolades, s.Type = accolades, row.copy.Card.Type
	}
	for _, b := range row.bonus {
		// The index names the Æmber icon aember; cardart-overlay.js names it amber.
		if b == "aember" {
			b = "amber"
		}

		s.Icons = append(s.Icons, b)
	}

	return s
}

// CardData is what the card views of a deck page read besides the deck.
type CardData struct {
	// HouseName returns the name of a house slug.
	HouseName func(string) string
	// Sets are the sets of the index, for the set names.
	Sets []sets.Set
	// Dataset is the card dataset, for the fields that the deck index leaves
	// out (the keywords, the artist, the mentions). Nil shows the index
	// fields only.
	Dataset *cards.Data
	// Cards are the card translations of the page language, or nil.
	Cards *card.Localized
	// Rulings are the published rulings of the cards, or nil for none.
	Rulings *rulingsfeed.Index
}

// CardRulings are the published rulings of one card of a deck.
type CardRulings struct {
	ID    string
	Title string
	// PeekID is the element ID of the card view of the card.
	PeekID  string
	Rulings []DeckRuling
}

// DeckRuling is one ruling in the rulings of a deck. A ruling of two cards
// of the deck shows in full under the first card by title. Under the other
// cards it is a short line that links to it.
type DeckRuling struct {
	cardview.Ruling
	// Anchor is the element ID of the full ruling.
	Anchor string
	// SameAs is the title of the card that shows the full ruling, or "".
	SameAs string
}

// Start is the first words of the ruling, for a short line.
func (r DeckRuling) Start() string {
	words := strings.Fields(cmp.Or(r.Question, r.Answer))
	if len(words) <= startWords {
		return strings.Join(words, " ")
	}

	return strings.Join(words[:startWords], " ") + "…"
}

const startWords = 10

// RulingViews makes the rulings of the card view from the published rulings
// of a card.
func RulingViews(rs []rulingsfeed.Ruling) []cardview.Ruling {
	out := make([]cardview.Ruling, 0, len(rs))
	for _, r := range rs {
		out = append(out, cardview.Ruling{
			Kind: r.Kind, Question: r.Question, Answer: r.Answer, Date: r.Date, Source: r.Source,
			Sources: sourceViews(r.Sources), Mentions: mentionViews(r.Mentions), CodexID: r.Codex,
		})
	}

	return out
}

func sourceViews(ss []rulingsfeed.Source) []cardview.Link {
	if len(ss) == 0 {
		return nil
	}

	out := make([]cardview.Link, 0, len(ss))
	for _, s := range ss {
		out = append(out, cardview.Link{Title: s.Title, URL: s.URL})
	}

	return out
}

func mentionViews(ms []rulingsfeed.Mention) []cardview.Mention {
	if len(ms) == 0 {
		return nil
	}

	out := make([]cardview.Mention, 0, len(ms))
	for _, m := range ms {
		out = append(out, cardview.Mention{ID: m.ID, Title: m.Title})
	}

	return out
}

// RulingCard is a card of the deck that a ruling can name: the card view of
// the page and the link that opens it.
type RulingCard struct{ PeekID, Link, Title string }

// RulingOptions link the card names in the rulings of a deck page: a card of
// the deck opens its card view in the dialog of the page, and another card
// links to the gallery, with a hover peek.
func (v DeckView) RulingOptions() cardview.Options {
	o := cardview.Standard()
	o.CardLink = rulingCardLink(v.RulingCards)

	return o
}

// rulingCardLink gives the attributes of a card name in a ruling. cards is read
// when a page is drawn, so a card that the deck adds later is found.
func rulingCardLink(cards map[string]RulingCard) func(id string) templ.Attributes {
	return func(id string) templ.Attributes {
		if rc, ok := cards[id]; ok {
			return templ.Attributes{
				"href":               "?card=" + url.QueryEscape(rc.Link),
				"data-mk-peek-link":  rc.Link,
				"data-mk-peek":       "#" + rc.PeekID,
				"data-mk-peek-open":  true,
				"data-mk-peek-title": rc.Title,
				"data-mk-peek-touch": "tap",
			}
		}

		return templ.Attributes{
			"href":               kfui.GalleryCardURL(id),
			"target":             "_blank",
			"rel":                "noopener",
			"data-mk-peek":       kfui.PeekURL(id),
			"data-mk-peek-touch": "none",
		}
	}
}

// markShared gives each ruling an element ID, and marks a ruling that an
// earlier card already shows. cs is in title order.
func markShared(cs []CardRulings) {
	first := map[string]string{}
	anchors := map[string]string{}

	for i := range cs {
		for j := range cs[i].Rulings {
			r := &cs[i].Rulings[j]
			id := r.Anchor

			if t, ok := first[id]; ok {
				r.SameAs = t
				r.Anchor = anchors[id]

				continue
			}

			first[id] = cs[i].Title
			anchors[id] = "ruling-" + strconv.Itoa(len(anchors))
			r.Anchor = anchors[id]
		}
	}
}

// rulingCount is the number of rulings of a deck. A shared ruling counts
// once.
func rulingCount(cs []CardRulings) int {
	n := 0

	for _, c := range cs {
		for _, r := range c.Rulings {
			if r.SameAs == "" {
				n++
			}
		}
	}

	return n
}

// eachView calls f with each card row that has a card, the element ID of
// its card view, and whether the row is the first with that view. Two
// copies with the same view share one ID. The IDs follow the order of the
// rows, so a deck page and a deck preview give a row the same ID.
func (v *DeckView) eachView(f func(row *CardRow, id string, first bool)) {
	ids := map[string]string{}

	for i := range v.Houses {
		for j := range v.Houses[i].Cards {
			row := &v.Houses[i].Cards[j]
			if row.copy.Card == nil {
				continue
			}

			key := viewKey(row.copy)
			if id, ok := ids[key]; ok {
				f(row, id, false)

				continue
			}

			id := "card-" + strconv.Itoa(len(ids))
			ids[key] = id
			f(row, id, true)
		}
	}
}

// AddCardViews makes the card view of each card row of the deck page: the
// row names the template of its view. Two copies with the same view share
// one template.
func (v *DeckView) AddCardViews(cd CardData) {
	if v.RulingCards == nil {
		v.RulingCards = map[string]RulingCard{}
	}

	seen := map[string]bool{}
	links := map[string]int{}

	setByID := make(map[string]sets.Set, len(cd.Sets))
	for _, s := range cd.Sets {
		setByID[s.Slug] = s
	}

	v.eachView(func(row *CardRow, id string, first bool) {
		row.PeekID = id
		if first {
			row.Link = cardLink(row.Title, id, links)
			k := deckCard(row.copy, *row, cd, setByID)
			k.Rulings = RulingViews(cd.Rulings.Card(k.ID))
			v.CardViews = append(v.CardViews, CardTemplate{
				ID:      id,
				Link:    row.Link,
				Image:   row.Image,
				Card:    k,
				Overlay: overlaySpec(*row, v.cardAccolades),
				Links:   rulingCardLink(v.RulingCards),
			})

			// Two views of one card, such as two houses, list its rulings
			// once.
			if v.RulingCards == nil {
				v.RulingCards = map[string]RulingCard{}
			}

			v.RulingCards[k.ID] = RulingCard{PeekID: id, Link: row.Link, Title: k.Title}

			if len(k.Rulings) > 0 && !seen[k.ID] {
				seen[k.ID] = true
				rs := cd.Rulings.Card(k.ID)
				c := CardRulings{ID: k.ID, Title: k.Title, PeekID: id}

				for i, r := range k.Rulings {
					c.Rulings = append(c.Rulings, DeckRuling{Ruling: r, Anchor: rs[i].ID})
				}

				v.Rulings = append(v.Rulings, c)
			}
		} else {
			row.Link = v.linkOf(id)
		}
	})

	slices.SortStableFunc(v.Rulings, func(a, b CardRulings) int {
		return strings.Compare(a.Title, b.Title)
	})

	markShared(v.Rulings)
}

// cardLink returns the link name of a card view: the slug of the card
// title. Two views of one title, such as two houses, get "-2", "-3" in
// view order. A title without a slug uses the view ID.
func cardLink(title, id string, links map[string]int) string {
	base := Slug(title)
	if base == "" {
		base = id
	}

	links[base]++
	if n := links[base]; n > 1 {
		return base + "-" + strconv.Itoa(n)
	}

	return base
}

// linkOf returns the link name of the card view id, or "".
func (v *DeckView) linkOf(id string) string {
	for i := range v.CardViews {
		if v.CardViews[i].ID == id {
			return v.CardViews[i].Link
		}
	}

	return ""
}

// LinkedView returns the card view whose link name is the ?card= value of
// the page (Linked), for the link preview of the page.
func (v DeckView) LinkedView() (CardTemplate, bool) {
	if v.Linked == "" {
		return CardTemplate{}, false
	}

	for i := range v.CardViews {
		if v.CardViews[i].Link == v.Linked {
			return v.CardViews[i], true
		}
	}

	return CardTemplate{}, false
}

// AddCardViewURLs gives each card row of a deck preview the URL of its
// card view on this site (CardViewURL): the view of the deck page, loaded
// when the peek shows.
func (v *DeckView) AddCardViewURLs() {
	v.eachView(func(row *CardRow, id string, _ bool) {
		row.Peek = withLang(CardViewURL(v.ID, id), v.Lang.Code)
	})
}

// revision names the running Cloud Run revision. A browser keeps a card
// view for a day, so the view URL carries it: a deploy changes the URL and
// the browser gets the new markup.
var revision = os.Getenv("K_REVISION")

// CardViewURL is the path of the card view id of a deck: the HTML of the
// view, for a peek. It names the revision when one runs.
func CardViewURL(deckID, id string) string {
	u := "/d/" + deckID + "/card/" + id
	if revision != "" {
		u += "?r=" + url.QueryEscape(revision)
	}

	return u
}

// CardTemplate returns the card view template id of the deck page
// (AddCardViews).
func (v DeckView) CardTemplate(id string) (CardTemplate, bool) {
	for i := range v.CardViews {
		if v.CardViews[i].ID == id {
			return v.CardViews[i], true
		}
	}

	return CardTemplate{}, false
}

// OverlayURL is the path of the overlay image of the card view id of a
// deck, drawn on the server for a link preview.
func OverlayURL(deckID, id string) string {
	return "/d/" + deckID + "/card/" + id + "/cardart-overlay.webp"
}

// The overlay images of the server are WebP at twice the card size.
const (
	OverlayType   = "image/webp"
	OverlayWidth  = 600
	OverlayHeight = 840
)

// CardView returns the card view id of the deck page (AddCardViews), as an
// HTML fragment for a peek.
func (v DeckView) CardView(id string) (templ.Component, bool) {
	for i := range v.CardViews {
		if v.CardViews[i].ID == id {
			return peek.Card(v.CardViews[i].Card.View(v.CardViews[i].Options())), true
		}
	}

	return nil, false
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
		strconv.FormatBool(cp.Unique),
		// An enhanced copy shows its own image.
		strings.Join(cp.Bonus, ","),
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
		Type:  cardview.TypeValue(c.Type, group(full, cp), titleWords(c.Type)),
		Print: -1,
	}
	k.Type.Term = cardTerm("type", c.Type)

	if h := cp.Print.DeckHouse; h != "" && cd.HouseName != nil {
		name := cd.HouseName(h)
		k.House = cardview.Value{
			Value: name, Icon: cardview.HouseIcon(h, name), Term: "house:" + h,
		}
	}

	rarity, rarityTerm := titleWords(row.Rarity), cardTerm("rarity", row.Rarity)
	if row.Anomaly {
		rarity, rarityTerm = "Anomaly", "is:anomaly"
	}

	if rarity != "" {
		k.Rarities = []cardview.Value{
			{Value: rarity, Icon: cardview.RarityIcon(rarity), Term: rarityTerm},
		}
	}

	k.Copy = copyMarks(cp)
	for _, b := range row.Bonus {
		k.Copy = append(k.Copy, cardview.Value{
			Value: b.Label, Icon: cardview.Icon{URL: b.Icon.URL, Mask: b.Icon.Mask},
			Term: "bonus:" + b.Key,
		})
	}
	k.Stats = stats(c)
	k.Keywords, k.Abilities, k.Enhance = keywordValues(full, cd.Dataset)

	for _, n := range c.Notes {
		k.Notes = append(k.Notes, n.Text)
	}

	text, flavor, traits := c.Text, "", c.Traits
	if p := cp.Printing; p != nil {
		flavor = p.Flavor
		text = c.PrintedText(p)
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

	for i, t := range traits {
		// A translated trait searches by its English name, in the same place.
		en := t
		if len(c.Traits) == len(traits) {
			en = c.Traits[i]
		}

		k.Traits = append(
			k.Traits,
			cardview.Value{Value: titleWords(t), Term: cardTerm("trait", en)},
		)
	}

	for _, co := range c.Counters {
		k.Counters = append(
			k.Counters,
			cardview.Value{Value: titleWords(co), Term: cardTerm("counter", co)},
		)
	}

	k.Prints, k.Print = prints(full, cp.Printing, setByID)
	if k.Print >= 0 {
		ms := mentions(full.Mentions)
		p := &k.Prints[k.Print]
		p.Text = cardview.TextLines(text, ms, c.ID)
		p.Flavor = cardview.FlavorLines(flavor, ms, c.ID)
		artist := full.Printings[k.Print].Artist
		p.Artist = cardview.Value{Value: artist, Term: cardTerm("artist", artist)}

		for _, e := range full.Printings[k.Print].Errors {
			p.Errors = append(p.Errors, cardview.Capitalize(e))
		}
	}

	return k
}

// copyMarks are the marks of the copy in the deck: Maverick, Legacy and
// Unique.
// deckCard adds the bonus icons of the copy after them.
func copyMarks(cp deckindex.Copy) []cardview.Value {
	var out []cardview.Value

	if cp.Print.Maverick {
		out = append(out, cardview.Value{
			Value: "Maverick", Icon: cardview.Icon{URL: kfui.MarkIcon("maverick"), Mask: true},
			Term: "is:maverick",
		})
	}

	if cp.Legacy {
		out = append(out, cardview.Value{
			Value: "Legacy", Icon: cardview.Icon{URL: kfui.MarkIcon("legacy"), Mask: true},
			Term: "is:legacy",
		})
	}

	if cp.Unique {
		out = append(out, cardview.Value{
			Value: "Unique", Icon: cardview.Icon{URL: kfui.MarkIcon("unique"), Mask: true},
			Term: "is:unique",
		})
	}

	return out
}

// stats are the power, the armor and the Æmber of a card.
func stats(c *card.Card) []cardview.Value {
	var out []cardview.Value

	if c.Power != nil {
		power := c.Power.String()
		out = append(out,
			cardview.Value{
				Label: "Power", Value: power, Badge: "power", Term: numberTerm("power", power),
			},
			cardview.Value{
				Label: "Armor", Value: strconv.Itoa(c.Armor), Badge: "armor",
				Term: numberTerm("armor", strconv.Itoa(c.Armor)),
			},
		)
	}

	if c.Aember > 0 {
		out = append(out, cardview.Value{
			Label: "Æmber", Value: strconv.Itoa(c.Aember), Icon: cardview.StatIcon("Æmber"),
			Term: numberTerm(cardquery.FieldAmber, strconv.Itoa(c.Aember)),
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

		keywords = append(keywords, cardview.Value{
			Value: v,
			Icon:  cardview.Icon{URL: kfui.KeywordIcon(k), Mask: true},
			Term:  cardTerm("keyword", k),
		})
	}

	for _, a := range c.Abilities {
		abilities = append(abilities, cardview.Value{
			Value: label("abilities", a),
			Icon:  cardview.Icon{URL: kfui.AbilityIcon(a), Mask: true},
			Term:  cardTerm("ability", a),
		})
	}

	enhance = cardview.EnhanceValues(
		c.Enhance,
		func(k string) string { return label("enhance", k) },
	)

	return keywords, abilities, enhance
}

// prints are the printings of a card, and the index of the printing of the
// deck, or -1. Only the printing of the deck gets its text and its artist.
// The deck page shows no set list (cardview.Standard).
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

// group is the reference card group of a copy, such as "prophecy": the
// group of the card, or the house of the copy in the deck.
func group(c *card.Card, cp deckindex.Copy) string {
	if c.Group != "" {
		return c.Group
	}

	return cp.Print.DeckHouse
}

// imageHouse is the house whose logo the card image of a copy shows, or ""
// for an image with no house logo.
func imageHouse(cp deckindex.Copy) string {
	// A dataset before anomaly printings had the house none.
	if anomalyFrame(cp) {
		return ""
	}

	if p := cp.Printing; p != nil && p.House != "" {
		if p.House == card.HouseNone {
			return ""
		}

		return p.House
	}

	return cp.Card.House
}

// anomalyFrame reports whether the image of a copy has the anomaly frame.
// Master Vault also flags the house printings of an anomaly card, so only
// the anomaly rarity marks the frame.
func anomalyFrame(cp deckindex.Copy) bool {
	return cp.Printing != nil && cp.Printing.Anomaly && cp.Printing.Rarity == "Anomaly"
}

// cardTerm returns the deck search for a card with a value, such as
// card(trait:giant). The search lifts a lone condition out of card(). It
// returns "" for an empty value.
func cardTerm(field, value string) string {
	v := strings.ToLower(strings.TrimSpace(value))
	if v == "" {
		return ""
	}

	if strings.ContainsAny(v, ` "():,`) {
		v = `"` + strings.ReplaceAll(v, `"`, "") + `"`
	}

	return "card(" + field + ":" + v + ")"
}

// numberTerm returns the deck search for a card with a number, such as
// card(power=5), or "" for a value that is not a number, such as X.
func numberTerm(field, value string) string {
	if _, err := strconv.Atoi(value); err != nil {
		return ""
	}

	return "card(" + field + "=" + value + ")"
}

// logoParents are the Martian Civil War factions, which have no logo layer
// of their own: a swap to one of them draws the Mars logo.
var logoParents = map[string]string{"elders": "mars", "ironyxrebels": "mars"}

// logoHouse returns the house whose logo a copy in the deck house shows:
// Clone Home, a houseless print, in an Elders pod gets the Mars logo.
func logoHouse(house string) string {
	if p, ok := logoParents[house]; ok {
		return p
	}

	return house
}
