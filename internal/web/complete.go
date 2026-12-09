package web

import (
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
	"name":      "Deck name",
	"set":       "Set",
	"house":     "House",
	"accolade":  "Accolade name",
	"card":      `Card query: card("library access")`,
	"pod":       "Card query in one house: pod(type:creature)>=8",
	"podbonus":  "Most bonus icons in one house",
	"type":      "Cards of a type: type:creature>=20",
	"rarity":    "Cards of a rarity: rarity:rare>=3",
	"bonus":     "Bonus icons: bonus:draw>=3",
	"keyword":   "Cards with a keyword: keyword:elusive>=3",
	"trait":     "Cards with a trait: trait:knight>=4",
	"is":        "Flag: maverick, legacy, anomaly",
	"has":       "Card flag of a copy: has:anomaly",
	"sort":      "Sort key",
	"order":     "asc or desc",
	"seed":      "Seed of sort:random",
	"mavericks": "Number of mavericks",
	"legacies":  "Number of legacy cards",
	"anomalies": "Number of anomalies",
	"enhanced":  "Number of enhanced cards",
	"accolades": "Number of accolades",
	"aember":    "Printed æmber of all cards",
	"power":     "Power of all creatures",
	"armor":     "Armor of all creatures",
	"icons":     "Number of bonus icons",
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
		case f.Kind == query.KindKeyed:
			cf.Values, cf.NumKeys = f.Values, f.Values
		case f.Kind == query.KindEnum || f.Kind == query.KindFlag:
			cf.Values, cf.List = f.Values, true
		case f.Kind == query.KindDirective:
			cf.Values = f.Values
		}

		d.Fields = append(d.Fields, cf)
	}

	return Completions{
		Query: d,
		Cards: complete.Data{Mode: complete.ModeNames, Names: names},
	}
}

// queryBox is the completion of the search bar.
func queryBox(d complete.Data) complete.Box {
	return complete.Box{ID: queryListID, Label: "Query suggestions", Data: d}
}

// cardBox is the completion of the card name box of the sidebar.
func cardBox(d complete.Data) complete.Box {
	return complete.Box{ID: cardListID, Label: "Card names", Data: d}
}
