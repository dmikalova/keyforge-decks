package web

import (
	"strings"

	"github.com/a-h/templ"
	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/mklv-ui/facets"
)

// facetStore is the localStorage key of the orders of the sidebar values.
// The About dialog names it.
const facetStore = "kfdecks.facetsort"

// sidebar is the sidebar of the search page, drawn by the mklv-ui facets
// package as the sidebar of the card gallery. The text boxes, the sort and
// the number ranges are site parts in wide sections. The sets, the houses
// and the flags are values. The head is the deck count.
func sidebar(c Controls, head templ.Component) facets.Sidebar {
	s := facets.Sidebar{
		Head:     head,
		ID:       "controls",
		Class:    "controls",
		Label:    "Filters",
		Action:   facetAction,
		Store:    facetStore,
		Disabled: c.Disabled,
	}

	for _, sec := range []facets.Section{
		{Key: "Deck name", Wide: true, Body: nameControl(c)},
		sortSection(c.Sorts),
		facetSection("Sets", "Set", facets.OrderNatural, c.Sets),
		facetSection("Houses", "House", facets.OrderNatural, c.Houses),
		facetSection("My decks", "Mine", facets.OrderNone, c.Mine),
		facetSection("Flags", "Flag", facets.OrderNone, c.Flags),
		{
			Key: "Contains cards", Wide: true, Fold: true, Open: len(c.Cards) > 0,
			Body: cardControl(c),
		},
		{
			Key: "Numbers", Wide: true, Fold: true, Open: c.rangeSet(),
			Body: rangeControl(c),
		},
	} {
		// A list without values (no sets yet) is left out.
		if sec.Body != nil || len(sec.Values) > 0 {
			s.Sections = append(s.Sections, sec)
		}
	}
	if c.Disabled {
		s.Hint = "Fix the query to use the filters."
	}

	return s
}

// rangeSet reports whether the query sets a number range.
func (c Controls) rangeSet() bool {
	for _, r := range c.Ranges {
		if r.Min != "" || r.Max != "" {
			return true
		}
	}

	return false
}

// facetSection is a list of sets, houses or flags, with a singular title
// as in the card gallery. The key keeps the stored order. The bars compare the
// counts of the list.
func facetSection(key, title, order string, fs []Facet) facets.Section {
	top := 0
	for _, f := range fs {
		top = max(top, f.N)
	}

	vs := make([]facets.Value, 0, len(fs))

	for i, f := range fs {
		vs = append(vs, facets.Value{
			Label:    f.Label,
			N:        f.N,
			URL:      f.URL,
			Follow:   f.Browse,
			Term:     f.Term,
			Active:   f.Active,
			Excluded: f.Excluded,
			Percent:  facets.Percent(f.N, top),
			Icon:     facets.Icon{URL: f.Icon.URL, Mask: f.Icon.Mask},
			Order:    i,
			Title:    f.Title(),
		})
	}

	return facets.Section{Key: key, Title: title, Order: order, Values: vs}
}

// sortSection is the sort panel: a chip for each deck sort key, as in the
// card gallery. The counts of card types, rarities, keywords and bonus
// icons are in the syntax page. The sort of the query always shows.
func sortSection(chips []SortChip) facets.Section {
	sec := facets.Section{Key: "Sort", Wide: true, Chips: true}

	for _, c := range chips {
		v := facets.Value{
			Label:  c.Label,
			N:      -1,
			URL:    c.URL,
			Active: c.Active,
			Action: action("sort", "key", c.Key),
			Mode:   c.Mode,
			Title:  sortTitle(c),
		}
		if k, ok := strings.CutPrefix(c.Key, "keyword:"); ok {
			v.Icon = facets.Icon{URL: kfui.KeywordIcon(k), Mask: true}
		}

		// The panel has the plain keys. The counts of a keyword, a type, a
		// rarity or a bonus icon, and the pod sorts, are in the syntax page
		// (the ? menu), and show here while the query uses one. aember is the
		// old name of the sort amber.
		if c.Active || (!strings.ContainsAny(c.Key, ":(") && c.Key != "aember") {
			sec.Values = append(sec.Values, v)
		}
	}

	return sec
}

// sortTitle is the hint of a sort chip: what a click does.
func sortTitle(c SortChip) string {
	switch {
	case c.Key == "random":
		return "Shuffle the decks"
	case !c.Active:
		return "Sort by " + c.Label
	case c.Turned:
		return "Show the newest decks first"
	case c.Key == "registered":
		return "Show the oldest decks first"
	}

	return "Turn the order of " + c.Label
}
