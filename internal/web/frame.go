package web

import (
	"strings"

	"github.com/a-h/templ"
	"github.com/dmikalova/mklv-ui/layout"
)

// Meta is the head of a page.
type Meta struct {
	Title       string
	Description string
	// Canonical is the absolute canonical URL of the page, from Canonical.
	// og:url uses the same value. An error page has none.
	Canonical string
	// NoIndex keeps search engines off the page: a query, a missing deck.
	NoIndex bool
	// OGType is the og:type of the page. The default is "website".
	OGType string
	// LD is the structured data of the page, in addition to the WebSite.
	LD []map[string]any
	// OG is the link preview of the page. Nil is the Decks preview of
	// keyforge-ui.
	OG *layout.OG
}

// frame returns the part of the page shell that the page gives: the head,
// the search bar in the header, and the Datastar signals of the bar. q is
// the query of the bar, and live makes the bar update the results as the
// user types (the search page).
func frame(m Meta, c Chrome, q string, live bool) layout.Page {
	p := layout.Page{
		FullTitle:   m.Title,
		Description: m.Description,
		Path:        strings.TrimPrefix(m.Canonical, Origin),
		NoIndex:     m.NoIndex,
		OG:          ogOf(m.OG, m.OGType),
		Body:        templ.Attributes{"data-signals": SignalsJSON(q)},
		Head:        jsonLD(append([]map[string]any{webSite()}, m.LD...)),
		Middle:      searchBar(q, live, c.Complete.Query),
		Wide:        true,
		Reader:      c.Reader,
		Actions:     []layout.Action{viewAction(), myDecksAction(c.Reader)},
	}

	// The skip link of the search page jumps to the results.
	if live {
		p.Results = ResultsID
	}

	c.Lang.localize(&p)

	return p
}

// viewAction is the eye icon of the header: it opens the display menu.
func viewAction() layout.Action {
	return layout.Action{
		ID:    "view-btn",
		Label: "Display",
		Title: "Choose what the decks show",
		Icon:  eyeIcon(),
		Attrs: templ.Attributes{"popovertarget": "view-menu", "aria-haspopup": "dialog"},
	}
}

// MyDecksURL is the search of the decks of the signed-in reader.
const MyDecksURL = "/?q=user%3Ame"

// myDecksAction is the My Decks item of the menu. Only a signed-in reader
// sees it: the server hides it for any other reader, and account-cache.js
// shows it when the sign-in state changes in the browser.
func myDecksAction(r *layout.Reader) layout.Action {
	attrs := templ.Attributes{"data-mk-signed-in": true}
	if r == nil || !r.SignedIn {
		attrs["hidden"] = true
	}

	return layout.Action{
		ItemID:   "my-decks",
		Label:    "My Decks",
		Icon:     decklistIcon(),
		Href:     MyDecksURL,
		Attrs:    attrs,
		MenuOnly: true,
	}
}

// webSite is the structured data of the site: a WebSite with a
// SearchAction, so a search engine can offer the deck search.
func webSite() map[string]any {
	return layout.WebSite(siteTitle, Origin+"/", "", Origin+"/?q={search_term_string}")
}

// breadcrumbs is the structured data of a deck page: the search, then the
// deck.
func breadcrumbs(v DeckView) map[string]any {
	return layout.Breadcrumbs(
		layout.Crumb{Name: siteTitle, URL: Origin + "/"},
		layout.Crumb{Name: v.Name, URL: Canonical(v.URL(), nil)},
	)
}

// jsonLD writes each block of structured data in its own script element.
func jsonLD(blocks []map[string]any) templ.Component {
	out := make([]any, len(blocks))
	for i, b := range blocks {
		out[i] = b
	}

	return layout.JSONLD(out...)
}

// deckMeta is the head of a deck page. The page title is the deck name. The
// link preview is the deck name and the deck list image, without a
// description.
func deckMeta(v DeckView) Meta {
	og := DecklistOG(v.ID, v.DecklistVersion)
	og.Title = v.Name

	// A link to a card view previews the card, and the page stays the
	// canonical deck page.
	if c, ok := v.LinkedView(); ok && c.Image != "" {
		og.Title = c.Card.Title + " · " + v.Name
		og.Image = c.Image
		og.ImageType = CardImageType
		og.ImageWidth = CardImageWidth
		og.ImageHeight = CardImageHeight

		// An enhanced copy previews its overlay image: the bonus icons
		// and the house logo of the deck.
		if c.Overlay != nil {
			og.Image = Origin + OverlayURL(v.ID, c.ID)
			og.ImageType = OverlayType
			og.ImageWidth = OverlayWidth
			og.ImageHeight = OverlayHeight
		}
	}

	return Meta{
		Title:       v.Name,
		Description: deckDescription(v),
		Canonical:   Canonical(v.URL(), nil),
		OGType:      "article",
		LD:          []map[string]any{breadcrumbs(v)},
		OG:          og,
	}
}

// deckDescription is the description of a deck page: its set and its three
// houses.
func deckDescription(v DeckView) string {
	var houses []string
	for _, h := range v.Houses {
		if !h.Extra {
			houses = append(houses, h.Name)
		}
	}

	d := "A KeyForge deck"
	if v.Set.Name != "" {
		d += " from " + v.Set.Name
	}
	if len(houses) > 0 {
		d += ": " + strings.Join(houses, ", ")
	}

	return d + "."
}

// The card images of the bucket are 300 × 420 WebP.
const (
	CardImageType   = "image/webp"
	CardImageWidth  = 300
	CardImageHeight = 420
)

// LabOverlayPath is the path of the lab page of the card art overlay composer.
const LabOverlayPath = "/lab/cardart-overlay"

// ResultsID is the id of the results of the search page: the target of
// the skip link at the top of the page.
const ResultsID = "result-list"
