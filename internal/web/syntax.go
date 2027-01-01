package web

import (
	_ "embed"
	"slices"
	"strings"

	"github.com/dmikalova/keyforge-ui/searchdoc"
	"github.com/dmikalova/mklv-ui/layout"
)

// syntaxTOML is the text of the search examples page. Edit it to change
// the page.
//
//go:embed syntax.toml
var syntaxTOML []byte

var syntaxDoc = searchdoc.MustParse(syntaxTOML)

// syntaxIcons are the icons that a row of the syntax file can name, with
// their text for a screen reader: the order icons of the sidebar.
var syntaxIcons = map[string]string{
	"natural": "Default order",
	"alpha":   "A to Z",
	"ralpha":  "Z to A",
	"count":   "Most decks first",
	"rcount":  "Fewest decks first",
}

// syntaxPage is the search examples of the site for searchdoc. It is a
// function: Site uses shortcuts, and the page uses Site.
func syntaxPage() searchdoc.Page {
	return searchdoc.Page{
		Doc:       syntaxDoc,
		SearchURL: SearchURL,
		Icons:     syntaxIcons,
		Keys:      layout.KeysTable(Site),
		Setting:   "decks.intro",
		Storage:   "kfdecks.intro",
	}
}

// SyntaxQueries returns every query that the search examples page runs, so
// a test can parse each one.
func SyntaxQueries() []string { return syntaxDoc.Queries() }

// SyntaxIcons returns the icon names of the rows of the syntax file that
// the page does not know, so a test can fail on a typo.
func SyntaxIcons() []string { return syntaxPage().UnknownIcons() }

// SyntaxRows returns the examples of each row of a table of the syntax
// file, such as "flag", so a test can check that the flags and directives
// of the site have a row.
func SyntaxRows(table string) [][]string {
	rows := syntaxDoc.Rows(table)
	out := make([][]string, 0, len(rows))

	for _, r := range rows {
		out = append(out, r.Examples)
	}

	return out
}

// SyntaxFields returns the field names of the field table, and of the detail
// table, which has the my. fields of the schema.
func SyntaxFields() []string {
	rows := slices.Concat(syntaxDoc.Fields(), syntaxDoc.Rows("detail"))
	out := make([]string, 0, len(rows))

	for _, r := range rows {
		if r.Name != "" {
			out = append(out, r.Name)
		}
	}

	return out
}

// shortcuts are the keys of the site from the syntax file, for the Help
// dialog and the Keys section.
func shortcuts() []layout.Shortcut {
	rows := syntaxDoc.Rows(searchdoc.KeyTable)
	out := make([]layout.Shortcut, 0, len(rows))

	for _, r := range rows {
		out = append(out, layout.Shortcut{Keys: strings.Join(r.Keys, ", "), Text: r.Notes})
	}

	return out
}
