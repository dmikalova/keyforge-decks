package web

import (
	"strings"

	"github.com/dmikalova/keyforge-data/query"
)

// maxValues is the most values that the syntax panel lists for one field.
const maxValues = 24

// SyntaxField is one row of the syntax panel.
type SyntaxField struct {
	Name     string
	Alias    string
	Kind     string
	Values   []string
	More     int
	Examples []string
	Notes    string
}

// syntaxNotes are the notes and examples of the deck fields. A field of the
// schema without an entry gets a generated example.
var syntaxNotes = map[string]struct {
	notes    string
	examples []string
}{
	"name": {
		"The deck name. A bare word searches it too.",
		[]string{`name:ooze`, `"the packleader"`},
	},
	"set":      {"The set, by its code, slug, or name.", []string{"set:WoE", `set:"Dark Tidings"`}},
	"house":    {"One of the three houses.", []string{"house:brobnar house:mars"}},
	"accolade": {"The name of an accolade.", []string{"accolade:champion"}},
	"card": {
		"A card query in parentheses, with the fields of the card gallery. All of its terms " +
			"apply to the same copy. Inside, is:maverick, is:legacy, is:anomaly, is:enhanced, " +
			"deckhouse:, and bonus: test the copy in the deck. house: is the house of the card, and " +
			"deckhouse: is the house that the copy is in: a maverick is in another house. bonus:mars " +
			"finds a copy with the Mars house bonus icon, and bonus:house a house icon of any " +
			"house. icons: counts the printed æmber of the card with the bonus icons of the copy: " +
			"icons:amber>=2 matches 1 printed and 1 bonus æmber. type:prophecy, type:\"archon power\", " +
			"type:tide, and type:\"token creature\" find the cards outside the 36. A prophecy card " +
			"has a prophecy on each side. pair: is the name of the other side: card(\"forge ahead\" " +
			"pair:\"stars aligned\") finds the decks with these two prophecies on one card. pair: " +
			"finds only the decks with a known prophecy order. Master Vault gives the order one deck " +
			"at a time, so the results grow until about early January 2027. Add a count to ask " +
			"for more copies.",
		[]string{
			`card("library access")`, "card(type:creature power>=5)>=3",
			`card("arise" is:maverick deckhouse:logos)`, "card(bonus:capture>=2)",
			"-card(name:ghosthawk)", `card("whirlpool" bonus:house)`, "card(icons:amber>=2)",
			`card(type:"token creature")`,
		},
	},
	"type": {
		"The number of cards of a type.",
		[]string{"type:creature>=20", "type:action<=8"},
	},
	"rarity": {"The number of cards of a rarity.", []string{"rarity:rare>=3"}},
	"bonus": {
		"The number of bonus icons of a kind. A copy can have more than one icon of a kind, " +
			"but at most one house icon. bonus:house counts the house icons of every house.",
		[]string{"bonus:draw>=3", "bonus:damage", "bonus:house>=4", "sort:bonus:damage"},
	},
	"pod": {
		"A card query for one pod: the copies in one of the deck's houses. pod(...)>=n " +
			"matches a deck with n or more matching copies in one house.",
		[]string{"pod(type:creature)>=8", "pod(bonus:capture)>=3"},
	},
	"podbonus": {
		"The most bonus icons of a kind in one pod. It counts icons, not copies.",
		[]string{"podbonus:damage>=6", "sort:podbonus:damage"},
	},
	"keyword": {
		"The number of cards with a keyword. A card counts once, also with assault 3.",
		[]string{"keyword:elusive>=3", "sort:keyword:taunt"},
	},
	"trait": {"The number of cards with a trait.", []string{"trait:knight>=4"}},
	"is": {
		"The deck has 1 or more such cards. is:mverror finds a deck with a Master Vault data " +
			"error: wrong or blank art, a maverick without a house or in its own house, or a card " +
			"outside the deck's houses. card(is:mverror) tests one copy. is:mine finds the decks that you " +
			"marked as yours: sign in first.",
		[]string{"is:maverick", "is:anomaly", "-is:enhanced", "is:mverror", "is:mine"},
	},
	"tag": {
		"Your decks with one of your private tags. Sign in, and add the tags on a deck page.",
		[]string{"tag:sealed", "is:mine -tag:traded"},
	},
	"note": {
		"Your decks with the text in your private note. Sign in, and write the note on a deck page.",
		[]string{"note:trade", `note:"store champs"`},
	},
	"user": {
		"The decks that a player marked as theirs. It finds them only if the player shares " +
			"their decks. The value is the user name of the player.",
		[]string{"user:ada", "user:ada house:mars"},
	},
	"has": {
		"The deck has 1 or more cards with the card flag. has:anomaly is card(is:anomaly). " +
			"Every flag of is: in a card query works.",
		[]string{"has:anomaly", "has:gigantic", "-has:maverick", "has:eviltwin,gigantic"},
	},
	"sort": {
		"The order of the results. The default is the newest deck first.",
		[]string{"sort:name", "sort:power", "sort:random seed:42"},
	},
	"order":     {"The direction of the sort.", []string{"sort:name order:desc"}},
	"seed":      {"Fixes the order of sort:random.", []string{"sort:random seed:7"}},
	"mavericks": {"The number of mavericks.", []string{"mavericks>=1"}},
	"legacies":  {"The number of legacy cards.", []string{"legacies>=2"}},
	"anomalies": {"The number of anomalies.", []string{"anomalies>=1"}},
	"enhanced":  {"The number of enhanced cards.", []string{"enhanced>=6"}},
	"accolades": {"The number of accolades.", []string{"accolades>=1", "sort:accolades"}},
	"aember":    {"The printed æmber of all cards.", []string{"aember>=12"}},
	"power":     {"The power of all creatures.", []string{"power>=80"}},
	"armor":     {"The armor of all creatures.", []string{"armor>=6"}},
	"icons":     {"The number of bonus icons.", []string{"icons>=10"}},
}

// kindNames name the value types of the fields.
var kindNames = map[query.Kind]string{
	query.KindText:      "text",
	query.KindName:      "text",
	query.KindEnum:      "value",
	query.KindNumber:    "number",
	query.KindKeyed:     "key and count",
	query.KindFlag:      "flag",
	query.KindDirective: "directive",
	query.KindSub:       "card query",
}

// NewSyntax makes the rows of the syntax panel from the deck query schema.
func NewSyntax(schema query.Schema) []SyntaxField {
	fields := schema.Fields()
	out := make([]SyntaxField, 0, len(fields))

	for _, f := range fields {
		row := SyntaxField{Name: f.Name, Alias: f.Alias, Kind: kindNames[f.Kind]}

		if f.Kind != query.KindSub && f.Kind != query.KindName {
			row.Values = f.Values
			if len(row.Values) > maxValues {
				row.More = len(row.Values) - maxValues
				row.Values = row.Values[:maxValues]
			}
		}

		if n, ok := syntaxNotes[f.Name]; ok {
			row.Notes = n.notes
			row.Examples = n.examples
		} else {
			row.Examples = []string{example(f)}
		}

		out = append(out, row)
	}

	return out
}

// example makes an example term of a field without a written one.
func example(f query.FieldInfo) string {
	v := "x"
	if len(f.Values) > 0 {
		v = f.Values[0]
	}

	switch f.Kind {
	case query.KindNumber:
		return f.Name + ">=1"
	case query.KindKeyed:
		return f.Name + ":" + v + ">=1"
	default:
		if strings.ContainsRune(v, ' ') {
			v = `"` + v + `"`
		}

		return f.Name + ":" + v
	}
}

// listSep is the text after value i of n in a list: a comma, or nothing
// after the last value.
func listSep(i, n int) string {
	if i < n-1 {
		return ", "
	}

	return ""
}
