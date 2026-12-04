package web

import "github.com/dmikalova/mklv-ui/complete"

// Controls is the sidebar of the search page. Each control writes terms to
// the query, and the server renders the controls from the query, so the
// text query stays the state (gallery ADR 0001).
type Controls struct {
	// Complete is the completion data of the card name box.
	Complete complete.Data
	// Disabled is true for a query that does not parse: the controls cannot
	// read it, so they wait for the fix.
	Disabled bool
	Name     string
	Sets     []Facet
	Houses   []Facet
	Flags    []Facet
	// Cards are the card subqueries of the query, in canonical form.
	Cards  []string
	Ranges []Range
	Sorts  []SortGroup
	Orders []SortOption
}

// Facet is one value of a sidebar list: a set, a house, or a flag. A click
// adds its term or removes it. An Alt-click or a long press excludes it.
type Facet struct {
	Term string
	// URL is the search page with the term toggled, for a page without
	// JavaScript. A query with a browse page links to the page.
	URL string
	// Browse is true when URL is a browse page, which search engines may
	// follow.
	Browse bool
	Label  string
	// N is the number of matching decks with the value, or -1 for no count.
	N        int
	Active   bool
	Excluded bool
	Icon     Icon
}

// Title is the hint of a facet value.
func (f Facet) Title() string {
	switch {
	case f.Active:
		return "Remove the filter " + f.Label
	case f.Excluded:
		return "Remove the exclusion of " + f.Label
	}

	return "Add " + f.Term + " (Alt-click or long press to exclude)"
}

// FlagField is one deck flag of the sidebar.
type FlagField struct {
	Value string
	Label string
}

// FlagFields are the deck flags (is:) that the sidebar shows.
var FlagFields = []FlagField{
	{"maverick", "Maverick"},
	{"legacy", "Legacy"},
	{"anomaly", "Anomaly"},
	{"enhanced", "Enhanced"},
	{"accoladed", "Accolades"},
	{"token", "Token creature"},
}

// RangeField is one number field of the sidebar. Key is the key of a keyed
// field: type:creature counts the creatures.
type RangeField struct {
	Field string
	Key   string
	Label string
}

// Name is the field as the query writes it.
func (f RangeField) Name() string {
	if f.Key == "" {
		return f.Field
	}

	return f.Field + ":" + f.Key
}

// RangeFields are the number fields that the sidebar shows.
var RangeFields = []RangeField{
	{"type", "creature", "Creatures"},
	{"aember", "", "Æmber"},
	{"power", "", "Power"},
	{"armor", "", "Armor"},
	{"mavericks", "", "Mavericks"},
	{"icons", "", "Bonus icons"},
}

// Range is a number field with the bounds that the query sets.
type Range struct {
	RangeField
	Min string
	Max string
}

// NewOrders makes the order select. current is the order of the query, or
// "" for the default order of the sort.
func NewOrders(current string) []SortOption {
	return []SortOption{
		{Key: "", Label: "Default", Selected: current == ""},
		{Key: "desc", Label: "Descending", Selected: current == "desc"},
		{Key: "asc", Label: "Ascending", Selected: current == "asc"},
	}
}

// The Datastar expressions of the sidebar controls. decks.js builds the
// URLs from the control's values.
const (
	facetAction = "@get('/results?op=toggle&term=' + encodeURIComponent(mkfacets.term(el, evt)))"
	nameAction  = "@get('/results?op=name&value=' + encodeURIComponent(el.value))"
	rangeAction = "@get(kfdecks.rangeURL(el))"
	cardAction  = "@get(kfdecks.cardURL(el))"
	orderAction = "@get('/results?op=order&value=' + evt.target.value)"
)

// dropAction removes a card subquery from the query.
func dropAction(term string) string {
	return action("drop", "term", term)
}
