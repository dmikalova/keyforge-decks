package web

import (
	"maps"
	"slices"

	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-ui/decklist"
	"github.com/dmikalova/mklv-ui/layout"
)

// The file types of the deck list image: the link preview and the print
// size.
const (
	DecklistJPEG = "jpg"
	DecklistPNG  = "png"
	// DecklistWebP is the print size as lossless WebP, for a download. It
	// is slow to encode: the deck page does not show it.
	DecklistWebP = "webp"
)

// extraTypes are the type icons of the groups of cards outside the houses
// that the deck list image shows in its extras row.
var extraTypes = map[string]string{
	"prophecy":    "prophecy",
	"archonpower": "archonpower",
	"thetide":     "tide",
}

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
		case extraTypes[h.Slug] != "":
			for _, c := range decklistCards(h.Cards) {
				c.Type = extraTypes[h.Slug]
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
	return decklist.Card{
		Number:   r.Number,
		Title:    r.Title,
		Rarity:   r.Rarity,
		Type:     r.Type,
		Maverick: r.Maverick,
		Legacy:   r.Legacy,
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

// DecklistPreview is the deck list image of the deck page: the JPEG that
// the popover shows, and the print size PNG that its link opens.
func (v DeckView) DecklistPreview() string {
	return DecklistURL(v.ID, v.DecklistVersion, DecklistJPEG)
}

// DecklistFull is the path of the print size deck list image of the deck:
// the PNG. The popover shows it on a high density screen. The lossless WebP
// is smaller, but its encoder (WASM in the static build) takes about 10 s
// for each deck, and the PNG takes about 0.4 s.
func (v DeckView) DecklistFull() string {
	return DecklistURL(v.ID, v.DecklistVersion, DecklistPNG)
}

// DecklistOG returns the link preview of a deck: its deck list image.
func DecklistOG(id, name, version string) *layout.OG {
	return &layout.OG{
		Image:       Origin + DecklistURL(id, version, DecklistJPEG),
		ImageType:   "image/jpeg",
		ImageAlt:    "Deck list of " + name + ": the cards of each house",
		ImageWidth:  decklist.OG.W,
		ImageHeight: decklist.OG.H,
	}
}

// IconSlugs returns the house and set slugs that have an icon, for
// decklist.IconPaths.
func IconSlugs() (houses, sets []string) {
	return slices.Sorted(maps.Keys(houseIcons)), slices.Sorted(maps.Keys(setIcons))
}
