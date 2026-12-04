package web

import (
	"github.com/dmikalova/keyforge-ui/decklist"
	"github.com/dmikalova/mklv-ui/layout"
)

// The file types of the deck list image: the link preview and the print
// size.
const (
	DecklistJPEG = "jpg"
	DecklistPNG  = "png"
)

// Decklist returns what the deck list image of the deck shows: the three
// houses with their cards in page order, and the token creature.
func (v DeckView) Decklist() decklist.Deck {
	d := decklist.Deck{
		ID:   v.ID,
		Name: v.Name,
		Set:  decklist.Set{Slug: v.Set.Slug, Name: v.Set.Name},
	}

	for _, h := range v.Houses {
		if !h.Extra {
			d.Houses = append(d.Houses, decklist.House{
				Slug: h.Slug, Name: h.Name, Cards: decklistCards(h.Cards),
			})

			continue
		}

		if h.Slug == "token" && len(h.Cards) > 0 && d.Token == nil {
			t := decklistCard(h.Cards[0])
			d.Token = &t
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
func DecklistURL(d decklist.Deck, ext string) string {
	return DeckURL(d.ID) + "/decklist." + ext + "?v=" + d.Version()
}

// DecklistImage is the path of the print size deck list image of the deck,
// for the download link of the deck page.
func (v DeckView) DecklistImage() string { return DecklistURL(v.Decklist(), DecklistPNG) }

// DecklistFile is the file name of the downloaded deck list image.
func (v DeckView) DecklistFile() string { return "decklist-" + v.ID + "." + DecklistPNG }

// DecklistOG returns the link preview of a deck: its deck list image.
func DecklistOG(d decklist.Deck) *layout.OG {
	return &layout.OG{
		Image:       Origin + DecklistURL(d, DecklistJPEG),
		ImageType:   "image/jpeg",
		ImageAlt:    "Deck list of " + d.Name + ": the cards of each house",
		ImageWidth:  decklist.OG.W,
		ImageHeight: decklist.OG.H,
	}
}
