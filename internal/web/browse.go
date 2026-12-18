package web

import "github.com/dmikalova/mklv-ui/layout"

// The paths of the browse pages. The slugs are the lowercase house and set
// slugs of the dataset ("staralliance", "windsofexchange").
const (
	housePrefix = "/house/"
	setPrefix   = "/set/"
)

// HouseURL returns the path of the browse page of a house.
func HouseURL(house string) string { return housePrefix + house }

// SetURL returns the path of the browse page of a set.
func SetURL(set string) string { return setPrefix + set }

// SetHouseURL returns the path of the browse page of a house in a set.
func SetHouseURL(set, house string) string { return SetURL(set) + HouseURL(house) }

// BrowseView is a browse page: the decks of one house, one set, or one
// house of one set. Set or House is empty for a page of the other one.
type BrowseView struct {
	Chrome
	// Path is the canonical path of the page.
	Path string
	// Query is the query of the page, which the search bar shows.
	Query   string
	Set     string
	SetCode string
	// SetPath is the page of the set, for a page of a house in a set.
	SetPath string
	House   string
	// Total is the number of decks of the page.
	Total int
	// NoIndex marks a thin page of a house in a set: it keeps its
	// canonical, as a search page does.
	NoIndex bool
	Results Results
	// OG is the link preview of the page, or nil for the Decks preview.
	OG *layout.OG
}

// Heading is the h1 of the page: "Brobnar decks", "Winds of Exchange
// decks", "Brobnar decks in Winds of Exchange".
func (v BrowseView) Heading() string {
	switch {
	case v.Set != "" && v.House != "":
		return v.House + " decks in " + v.Set
	case v.Set != "":
		return v.Set + " decks"
	}

	return v.House + " decks"
}

// Intro is the count line under the h1.
func (v BrowseView) Intro() string {
	n := commas(v.Total) + " " + plural(v.Total, "deck", "decks")

	switch {
	case v.Set != "" && v.House != "":
		return "The catalog has " + n + " from " + v.Set + " with the house " + v.House + "."
	case v.Set != "":
		return "The catalog has " + n + " from " + v.Set + " (" + v.SetCode + "), newest first."
	}

	return "The catalog has " + n + " with the house " + v.House + ", newest first."
}

// Meta is the head of the page. A browse page is its own canonical. Only a
// thin page has a noindex.
func (v BrowseView) Meta() Meta {
	canon := Canonical(v.Path, nil)
	crumbs := []map[string]any{
		{"@type": "ListItem", "position": 1, "name": siteTitle, "item": Origin + "/"},
	}

	if v.SetPath != "" && v.House != "" {
		crumbs = append(crumbs, map[string]any{
			"@type": "ListItem", "position": 2, "name": v.Set + " decks",
			"item": Canonical(v.SetPath, nil),
		})
	}

	crumbs = append(crumbs, map[string]any{
		"@type": "ListItem", "position": len(crumbs) + 1, "name": v.Heading(), "item": canon,
	})

	return Meta{
		Title:       v.Heading() + " · " + siteTitle,
		Description: v.description(),
		Canonical:   canon,
		NoIndex:     v.NoIndex,
		OG:          v.OG,
		LD: []map[string]any{{
			"@context":        "https://schema.org",
			"@type":           "BreadcrumbList",
			"itemListElement": crumbs,
		}},
	}
}

// description is the meta description: the count, and what a deck shows.
func (v BrowseView) description() string {
	n := commas(v.Total) + " KeyForge " + plural(v.Total, "deck", "decks")

	var what string

	switch {
	case v.Set != "" && v.House != "":
		what = n + " from " + v.Set + " with the house " + v.House
	case v.Set != "":
		what = n + " from " + v.Set + " (" + v.SetCode + ")"
	default:
		what = n + " with the house " + v.House
	}

	return "Browse " + what + ". Each deck shows its cards, its stats, and its accolades."
}
