package web

import "strings"

// The display settings of a reader are a list of tokens such as
// "no-rarity.together". The script view.js keeps them in the cookie kf_view
// and in the login service (the setting decks.view), and sets them as
// classes on the root before the first paint. The server never reads them.

// ViewOption is one setting of the display menu. Its token is the class
// "v-<token>" on the root while the option is on. A Hide option shows the
// part by default: its token is "no-<key>" when the reader hides it.
type ViewOption struct {
	Key   string
	Label string
	// Off is true for an option that is on by default and that the token
	// turns off, so the token is "no-" + Key.
	Off bool
}

// ViewGroup is a heading of the display menu and its options.
type ViewGroup struct {
	Label   string
	Options []ViewOption
}

// ViewGroups are the display settings, in the order of the menu.
var ViewGroups = []ViewGroup{
	{"Layout", []ViewOption{
		{"together", "Houses together", false},
	}},
	{"Registration time", []ViewOption{
		{"clock12", "12-hour clock", false},
		{"utc", "UTC time zone", false},
	}},
	{"Deck header", []ViewOption{
		{"date", "Scan date", true},
		{"decklist", "Deck list", true},
		{"mv", "Master Vault link", true},
		{"dok", "Decks of KeyForge link", true},
	}},
	{"Card rows", []ViewOption{
		{"rarity", "Rarity", true},
		{"num", "Set number", true},
		{"type", "Type", true},
		{"marks", "Bonus icons and markers", true},
		{"overlay", "Bonus icon overlays", true},
	}},
	{"Stat columns", []ViewOption{
		{"stats", "Stats", true},
		{"bonus", "Bonus icons", true},
		{"abilities", "Abilities", true},
		{"keywords", "Keywords", true},
	}},
	{"Deck page", []ViewOption{
		{"rulings", "Rulings", true},
		{"accolades", "Accolades", true},
	}},
}

// ViewTokens returns the tokens of a setting list that the menu knows,
// without duplicates, as the cookie keeps them. Text that is not a token
// gives none.
func ViewTokens(s string) []string {
	known := map[string]bool{}

	for _, g := range ViewGroups {
		for _, o := range g.Options {
			known[o.Token()] = true
		}
	}

	var out []string

	seen := map[string]bool{}

	for t := range strings.SplitSeq(s, ".") {
		t = strings.TrimSpace(t)
		if known[t] && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}

	return out
}

// Token is the token of the option in the cookie when the reader sets it:
// a hidden part (Off) or a layout switch.
func (o ViewOption) Token() string {
	if o.Off {
		return "no-" + o.Key
	}

	return o.Key
}

// ViewSet is the settings of a reader, as the tokens that are set.
type ViewSet map[string]bool

// NewViewSet reads a cookie value.
func NewViewSet(s string) ViewSet {
	v := ViewSet{}
	for _, t := range ViewTokens(s) {
		v[t] = true
	}

	return v
}

// Shown reports whether the option is on: a part is on until its "no-"
// token is set, and a layout switch is on when its token is set.
func (v ViewSet) Shown(o ViewOption) bool {
	if o.Off {
		return !v[o.Token()]
	}

	return v[o.Token()]
}
