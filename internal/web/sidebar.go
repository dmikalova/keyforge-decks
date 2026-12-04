package web

import "github.com/dmikalova/mklv-ui/facets"

// facetStore is the localStorage key of the orders of the sidebar values.
// The About dialog names it.
const facetStore = "kfdecks.facetsort"

// sidebar is the sidebar of the search page, drawn by the mklv-ui facets
// package as the sidebar of the card gallery. The text boxes, the sort and
// the number ranges are site parts in wide sections. The sets, the houses
// and the flags are values.
func sidebar(c Controls) facets.Sidebar {
	s := facets.Sidebar{
		ID:       "controls",
		Class:    "controls",
		Label:    "Filters",
		Action:   facetAction,
		Store:    facetStore,
		Disabled: c.Disabled,
	}

	for _, sec := range []facets.Section{
		{Key: "Deck name", Wide: true, Body: nameControl(c)},
		{Key: "Sort", Wide: true, Body: sortControl(c)},
		facetSection("Sets", facets.OrderNatural, c.Sets),
		facetSection("Houses", facets.OrderNatural, c.Houses),
		facetSection("Flags", facets.OrderNone, c.Flags),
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

// facetSection is a list of sets, houses or flags. The bars compare the
// counts of the list.
func facetSection(key, order string, fs []Facet) facets.Section {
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

	return facets.Section{Key: key, Order: order, Values: vs}
}
