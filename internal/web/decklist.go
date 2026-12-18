package web

import (
	"maps"
	"net/url"
	"slices"

	"github.com/dmikalova/keyforge-data/deckindex"
	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/keyforge-ui/decklist"
	"github.com/dmikalova/mklv-ui/layout"
)

// DecklistWebP is the file type of the deck list image, and DecklistType
// its media type.
const (
	DecklistWebP = "webp"
	DecklistType = "image/webp"
)

// imageExtras are the groups of cards outside the houses that the deck
// list image shows in its extras row.
var imageExtras = map[string]bool{"prophecy": true, "archonpower": true, "thetide": true}

// Decklist returns what the deck list image of the deck shows: the three
// houses with their cards in page order, the token creature, the
// prophecies, the archon power and the tide, and the named accolades.
func (v DeckView) Decklist() decklist.Deck {
	d := decklist.Deck{
		ID:   v.ID,
		Name: v.Name,
		Set:  decklist.Set{Slug: v.Set.Slug, Name: v.Set.Name},
	}

	for _, p := range v.Packets {
		d.Packets = append(d.Packets, decklist.Packet{Name: p.Name})
	}

	// An accolade without a known name has no image, so the image leaves
	// it out.
	for _, a := range v.Accolades {
		if a.Name != deckindex.UnknownAccolade {
			d.Accolades = append(d.Accolades, decklist.Accolade{Name: a.Name, Image: a.Image})
		}
	}

	for _, h := range v.Houses {
		switch {
		case !h.Extra:
			d.Houses = append(d.Houses, decklist.House{
				Slug: h.Slug, Name: h.Name, Cards: decklistCards(h.Cards),
			})
		case h.Slug == "token" && len(h.Cards) > 0 && d.Token == nil:
			t := decklistCard(h.Cards[0])
			d.Token = &t
		case imageExtras[h.Slug]:
			for _, c := range decklistCards(h.Cards) {
				c.Group = h.Slug
				d.Extras = append(d.Extras, c)
			}
		}
	}

	return d
}

func decklistCards(rows []CardRow) []decklist.Card {
	out := make([]decklist.Card, len(rows))
	for i, r := range rows {
		out[i] = decklistCard(r)
	}

	return out
}

func decklistCard(r CardRow) decklist.Card {
	ir := r.iconRow()

	return decklist.Card{
		Number:   r.Number,
		Title:    r.Title,
		Rarity:   r.Rarity,
		Type:     r.Type,
		Group:    ir.Group,
		Maverick: r.Maverick,
		Legacy:   r.Legacy,
		Unique:   r.Unique,
		Anomaly:  r.Anomaly,
		Enhanced: r.Enhanced,
		Bonus:    r.bonus,
	}
}

// DecklistURL returns the path of the deck list image of a deck in a file
// type, with the version of the image. The version changes when the image
// changes, so the image can stay in a cache for long.
func DecklistURL(id, version, ext string) string {
	return "/d/" + id + "/decklist." + ext + "?v=" + version
}

// DecklistFull is the path of the deck list image of the deck: the WebP.
// The popover shows it, and it is the link preview and the download.
func (v DeckView) DecklistFull() string {
	return DecklistURL(v.ID, v.DecklistVersion, DecklistWebP)
}

// DecklistOG returns the link preview of a deck: its deck list image. It has
// no og:image:alt: Discord shows the alt text over the image, and the deck
// list is hard to read under it. The page itself keeps the alt text.
func DecklistOG(id, version string) *layout.OG {
	return &layout.OG{
		Image:       Origin + DecklistURL(id, version, DecklistWebP),
		ImageType:   DecklistType,
		ImageWidth:  decklist.OG.W,
		ImageHeight: decklist.OG.H,
	}
}

// SearchOGPath is the path of the link preview image of a search page.
const SearchOGPath = "/og/search.webp"

// SearchOGURL is the URL of the link preview image of the search page of q,
// with the pile of a deck at a version.
func SearchOGURL(q, id, version string) string {
	v := url.Values{"d": {id}, "v": {version}}
	if q != "" {
		v.Set("q", q)
	}

	return SearchOGPath + "?" + v.Encode()
}

// SearchOG returns the link preview of a search page: the Decks preview
// with the page text and the pile of a deck. It has no og:image:alt, as
// DecklistOG.
func SearchOG(q, id, version string) *layout.OG {
	return &layout.OG{
		Image:       Origin + SearchOGURL(q, id, version),
		ImageType:   DecklistType,
		ImageWidth:  kfui.PreviewWidth,
		ImageHeight: kfui.PreviewHeight,
	}
}

// IconSlugs returns the house and set slugs that have an icon, for
// decklist.IconPaths.
func IconSlugs() (houses, sets []string) {
	return slices.Sorted(maps.Keys(houseIcons)), slices.Sorted(maps.Keys(setIcons))
}
