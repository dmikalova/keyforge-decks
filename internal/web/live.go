package web

import (
	"encoding/json"
	"net/url"
	"strings"
)

// placeholder is the hint of the search bar. It fits the bar on a 390px
// phone. placeholderLong takes its place when the bar has room for it
// (decks.js).
const (
	placeholder     = `house:dis card("troll")`
	placeholderLong = `house:brobnar card("library access"), or a deck link`
)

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

// sortAction is the Datastar expression of the sort select.
const sortAction = "@get('/results?op=sort&key=' + evt.target.value)"

func boolString(b bool) string {
	if b {
		return "true"
	}

	return "false"
}
