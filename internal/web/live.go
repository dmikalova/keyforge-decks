package web

import (
	"encoding/json"
	"math/rand/v2"
	"net/url"
	"strings"

	"github.com/a-h/templ"
	"github.com/dmikalova/mklv-ui/complete"
	"github.com/dmikalova/mklv-ui/layout"
)

// examples are the short queries that the empty search bar shows as a hint
// ("Try house:mars"), one at random on each page load. Each one fits the bar
// on a 390px phone.
var examples = []string{
	"house:mars", `card("troll")`, "set:WoE", "accolade:champion", "mavericks>=1",
	"is:anomaly", "keyword:elusive>=3", "power>=80", "aember>=12", "bonus:draw>=3",
	"trait:knight>=4", "type:creature>=20", "card(power>=5)>=3", "sort:power",
}

// ExampleCount returns the number of example queries.
func ExampleCount() int { return len(examples) }

// Example returns one example query for the seed.
func Example(seed uint64) string { return examples[seed%uint64(len(examples))] }

// searchBar is the search bar of mklv-ui with the deck query completion. On
// the search page (live), the results change as the user types, and Enter
// writes the query in canonical form. On the other pages and without
// JavaScript, the form sends the query to the search page. A deck ID or a
// Master Vault link opens the deck.
func searchBar(q string, live bool, cd complete.Data) templ.Component {
	box := queryBox(cd)
	b := layout.Bar{
		Query:   q,
		Example: Example(rand.Uint64()),
		Input:   box.Attrs(),
		List:    box.List(),
	}

	if live {
		b.Form = templ.Attributes{"data-on:submit__prevent": action("commit")}
		b.Input["data-bind:q"] = true
		b.Input["data-signals:"+PageSignal] = pageID
		b.Input["data-on:input__debounce.300ms"] = action("type")
	}

	return layout.SearchBar(b)
}

// PageSignal is the Datastar signal with the page ID: a random ID that the
// browser makes when it loads the page. The server stops the search of a
// page when a newer search of the page starts. The ID is not page state,
// so the page does not keep it in the URL.
const PageSignal = "page"

// pageID is the Datastar expression of a new page ID.
const pageID = "Math.random().toString(36).slice(2)"

// SignalsJSON returns the Datastar signals of the search bar: the query.
func SignalsJSON(q string) string {
	b, err := json.Marshal(map[string]any{"q": q})
	if err != nil {
		return "{}"
	}

	return string(b)
}

// action returns the Datastar expression of a search bar operation: a GET
// of /results with the operation and its parameters.
func action(op string, params ...string) string {
	var u strings.Builder

	u.WriteString("/results?op=" + op)

	for i := 0; i+1 < len(params); i += 2 {
		u.WriteString("&" + params[i] + "=" + url.QueryEscape(params[i+1]))
	}

	return "@get('" + u.String() + "')"
}

// QueryError is the short error line under the search bar while the user
// types.
func QueryError(msg string) templ.Component { return layout.QueryError(msg) }
