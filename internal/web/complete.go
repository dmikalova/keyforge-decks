package web

import (
	"slices"
	"strings"

	"github.com/dmikalova/keyforge-data/query"
	"github.com/dmikalova/keyforge-data/sets"
	"github.com/dmikalova/mklv-ui/complete"
)

// The ids of the completion lists.
const (
	queryListID = "q-ac"
	cardListID  = "c-card-ac"
)

// NamesPath is the URL path of the card name list that the completions
// load.
const NamesPath = "/complete/cards.txt"

// completeDocs are the short descriptions of the deck fields in the
// completion list.
var completeDocs = map[string]string{
	"name":     "Deck name",
	"set":      "Set",
	"house":    "House",
	"accolade": "Accolade name, or a count: accolade>=2",
	"packet":   "Menagerie packet",
	"card":     `Card query: card("library access")`,
	"pod":      "One house of the deck: pod(power>=40)",
	"type":     "Cards of a type: type:creature>=20",
	"rarity":   "Cards of a rarity: rarity:rare>=3",
	"bonus":    "Bonus icons: bonus:draw>=3, bonus:order:draw,capture",
	"keyword":  "Cards with a keyword: keyword:elusive>=3",
	"trait":    "Cards with a trait: trait:knight>=4",
	"counter":  "Cards with a counter type: counter:doom, counter:",
	"is":       "Flag: maverick, legacy, unique, anomaly; card(is:maverick)>=2",
	"my.tag":   "Your private tag",
	"my.note":  "Text in your private note",
	"user":     "Decks of a player; user:me for yours",
	"prophecy": "Prophecy card by its two sides",
	"sort":     "Sort key; sort:-key turns the order",
	"limit":    "Most results: limit:10",
	"amber":    "Æmber of all cards; amber:printed without the bonus icons",
	"power":    "Power of all creatures",
	"armor":    "Armor of all creatures",
}

// Completions are the completion data of the search bar and of the card
// name box.
type Completions struct {
	Query complete.Data
	Cards complete.Data
}

// NewCompletions makes the completion data from the deck query schema. The
// set values are the set codes with the set names, and the house values the
// slugs with the house names and icons. names is the URL of the card name
// list.
func NewCompletions(
	schema query.Schema,
	setList []sets.Set,
	houseName func(string) string,
	names string,
) Completions {
	d := complete.Data{Ops: true, Names: names}

	for _, f := range schema.Fields() {
		if f.Hidden {
			continue
		}

		cf := complete.Field{Name: f.Name, Alias: f.Alias, Desc: completeDocs[f.Name]}

		switch {
		case f.Name == "set":
			cf.Labels, cf.Icons = map[string]string{}, map[string]complete.Icon{}

			for _, s := range setList {
				v := strings.ToLower(s.Code)
				cf.Values = append(cf.Values, v)
				cf.Labels[v] = s.Name

				if i := SetIcon(s.Slug, s.Name); i.URL != "" {
					cf.Icons[v] = complete.Icon{URL: i.URL, Mask: i.Mask}
				}
			}
		case f.Name == "house":
			cf.Labels, cf.Icons = map[string]string{}, map[string]complete.Icon{}

			for _, v := range f.Values {
				n := houseName(v)
				if n == v && strings.ContainsAny(v, " ABCDEFGHIJKLMNOPQRSTUVWXYZ") {
					continue // the house name, after its slug
				}

				cf.Values = append(cf.Values, v)
				cf.Labels[v] = n

				if i := HouseIcon(v, n); i.URL != "" {
					cf.Icons[v] = complete.Icon{URL: i.URL, Mask: i.Mask}
				}
			}
		case f.Kind == query.KindSub:
			cf.Sub = true
		case f.Kind == query.KindNumber:
			cf.Num = true
			cf.Values, cf.NumKeys = f.Parts, f.Parts
		case f.Kind == query.KindKeyed:
			keys := canonKeys(f)
			cf.Values, cf.NumKeys = keys, keys

			if f.Ordered != "" {
				cf.Values = append(slices.Clone(keys), f.Ordered)
			}
		case f.Kind == query.KindEnum || f.Kind == query.KindFlag:
			cf.Values, cf.List = f.Values, true
		case f.Kind == query.KindDirective:
			cf.Values = directiveValues(f.Values)
		}

		d.Fields = append(d.Fields, cf)
	}

	return Completions{
		Query: d,
		Cards: complete.Data{Mode: complete.ModeNames, Names: names},
	}
}

// directiveValues drops the old sort keys that the canonical form
// rewrites: podbonus:<icon> is pod().bonus:<icon>, and seen is registered.
func directiveValues(values []string) []string {
	out := make([]string, 0, len(values))

	for _, v := range values {
		if !strings.HasPrefix(v, "podbonus:") && v != "seen" {
			out = append(out, v)
		}
	}

	return out
}

// WithMyFields adds the custom fields of the reader (my.<key>) to the
// completions of the search bar. The shared data does not change.
func WithMyFields(c Completions, fields []FieldCount) Completions {
	if len(fields) == 0 {
		return c
	}

	c.Query.Fields = slices.Clone(c.Query.Fields)

	for _, f := range fields {
		desc := "Your detail " + f.Label
		if f.Number {
			desc += " (numeric)"
		}

		c.Query.Fields = append(c.Query.Fields, complete.Field{
			Name: MyField(f.Name), Desc: desc, Num: f.Number,
		})
	}

	return c
}

// queryBox is the completion of the search bar.
func queryBox(d complete.Data) complete.Box {
	return complete.Box{ID: queryListID, Label: "Query suggestions", Data: d}
}

// cardBox is the completion of the card name box of the sidebar.
func cardBox(d complete.Data) complete.Box {
	return complete.Box{ID: cardListID, Label: "Card names", Data: d}
}

// canonKeys drops the old spellings that Canon rewrites, such as aember.
func canonKeys(f query.FieldInfo) []string {
	keys := make([]string, 0, len(f.Values))

	for _, v := range f.Values {
		if c, ok := f.Canon[query.Normalize(v)]; ok && c != v {
			continue
		}

		keys = append(keys, v)
	}

	return keys
}
