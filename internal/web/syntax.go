package web

import (
	_ "embed"
	"strings"

	"github.com/dmikalova/keyforge-data/query"
	"github.com/dmikalova/keyforge-ui/searchdoc"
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

// syntaxTOML is the text of the search examples page. Edit it to change
// the page.
//
//go:embed syntax.toml
var syntaxTOML []byte

var syntaxDoc = searchdoc.MustParse(syntaxTOML)

// SyntaxQueries returns every query that the search examples page runs, so
// a test can parse each one.
func SyntaxQueries() []string { return syntaxDoc.Queries() }

// SyntaxFieldNames returns the fields that syntax.toml writes notes for.
func SyntaxFieldNames() []string {
	fields := syntaxDoc.Fields()
	out := make([]string, 0, len(fields))

	for _, f := range fields {
		out = append(out, f.Name)
	}

	return out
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
		if f.Hidden {
			continue
		}

		row := SyntaxField{Name: f.Name, Alias: f.Alias, Kind: kindNames[f.Kind]}

		if f.Kind != query.KindSub && f.Kind != query.KindName {
			row.Values = f.Values
			if len(row.Values) > maxValues {
				row.More = len(row.Values) - maxValues
				row.Values = row.Values[:maxValues]
			}
		}

		if n, ok := syntaxDoc.Field(f.Name); ok {
			row.Notes = n.Notes
			row.Examples = n.Examples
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
