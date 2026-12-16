package web

import (
	"encoding/json"
	"strings"

	"github.com/a-h/templ"
	"github.com/dmikalova/mklv-ui/layout"
)

// Meta is the head of a page.
type Meta struct {
	Title       string
	Description string
	// NoDescription leaves out the description, also the site description: a
	// chat app then shows only the title and the image of a link.
	NoDescription bool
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
		FullTitle:     m.Title,
		Description:   m.Description,
		NoDescription: m.NoDescription,
		Path:          strings.TrimPrefix(m.Canonical, Origin),
		NoIndex:       m.NoIndex,
		OG:            ogOf(m.OG, m.OGType),
		Body:          templ.Attributes{"data-signals": SignalsJSON(q)},
		Head:          jsonLD(append([]map[string]any{webSite()}, m.LD...)),
		Middle:        searchBar(q, live, c.Complete.Query),
		Wide:          true,
		Reader:        c.Reader,
	}

	// The skip link of the search page jumps to the results.
	if live {
		p.Results = ResultsID
	}

	c.Lang.localize(&p)

	return p
}

// webSite is the structured data of the site: a WebSite with a
// SearchAction, so a search engine can offer the deck search.
func webSite() map[string]any {
	return map[string]any{
		"@context": "https://schema.org",
		"@type":    "WebSite",
		"name":     siteTitle,
		"url":      Origin + "/",
		"potentialAction": map[string]any{
			"@type":       "SearchAction",
			"target":      Origin + "/?q={search_term_string}",
			"query-input": "required name=search_term_string",
		},
	}
}

// breadcrumbs is the structured data of a deck page: the search, then the
// deck.
func breadcrumbs(v DeckView) map[string]any {
	return map[string]any{
		"@context": "https://schema.org",
		"@type":    "BreadcrumbList",
		"itemListElement": []map[string]any{
			{"@type": "ListItem", "position": 1, "name": siteTitle, "item": Origin + "/"},
			{
				"@type":    "ListItem",
				"position": 2,
				"name":     v.Name,
				"item":     Canonical(v.URL(), nil),
			},
		},
	}
}

// jsonLD writes each block of structured data in its own script element.
func jsonLD(blocks []map[string]any) templ.Component {
	var b strings.Builder

	for _, block := range blocks {
		j, err := json.Marshal(block)
		if err != nil {
			continue
		}

		// json.Marshal escapes <, > and &, so the text cannot end the
		// script.
		b.WriteString(`<script type="application/ld+json">` + string(j) + `</script>`)
	}

	return templ.Raw(b.String())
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
		og.ImageAlt = c.Card.Title

		// An enhanced copy previews its enhanced image: the bonus icons
		// and the house logo of the deck.
		if c.Enhance != nil {
			og.Image = Origin + EnhancedURL(v.ID, c.ID)
			og.ImageType = EnhancedType
			og.ImageWidth = EnhancedWidth
			og.ImageHeight = EnhancedHeight
		}
	}

	return Meta{
		Title:         v.Name,
		NoDescription: true,
		Canonical:     Canonical(v.URL(), nil),
		OGType:        "article",
		LD:            []map[string]any{breadcrumbs(v)},
		OG:            og,
	}
}

// The card images of the bucket are 300 × 420 WebP.
const (
	CardImageType   = "image/webp"
	CardImageWidth  = 300
	CardImageHeight = 420
)

// LabEnhancePath is the path of the lab page of the enhanced card composer.
const LabEnhancePath = "/lab/enhance"

// ResultsID is the id of the results of the search page: the target of
// the skip link at the top of the page.
const ResultsID = "result-list"
