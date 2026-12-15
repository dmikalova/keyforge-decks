package server

import (
	"net/http"
	"testing"

	"github.com/dmikalova/keyforge-decks/internal/web"
)

func TestCustomFields(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")
	other := e.firstDeck("sort:name")

	// A reader without fields sees the link to the account page.
	expectContains(t, "no fields", e.as(&ada, http.MethodGet, e.deckPath(id), "").Body.String(),
		"Add a field")

	body := e.as(
		&ada,
		http.MethodPost,
		web.AccountPath+"?op=addfield&field=Wins&kind=number",
		`{}`,
	).
		Body.String()
	expectContains(t, "add wins", body, "Field added.", `href="/?q=my.wins%3A"`)

	e.as(&ada, http.MethodPost, web.AccountPath+"?op=addfield&field=location&kind=text", `{}`)

	body = e.as(&ada, http.MethodPost, web.AccountPath+"?op=addfield&field=tags&kind=text", `{}`).
		Body.String()
	expectContains(t, "reserved name", body, "A field name has")

	field := func(deck, params string) string {
		t.Helper()

		w := e.as(&ada, http.MethodPost, "/d/"+deck+"/field?"+params, `{}`)
		if w.Code != http.StatusOK {
			t.Fatalf("field %s: %d %s", params, w.Code, w.Body)
		}

		return w.Body.String()
	}

	body = field(id, "name=wins&add=1")
	expectContains(t, "add 1", body, `id="own-field-wins"`, `value="1"`)

	body = field(id, "name=wins&add=1")
	expectContains(t, "add 2", body, `value="2"`)

	body = field(id, "name=wins&value=many")
	expectContains(t, "not a number", body, "The value of a number field is a whole number.")

	body = field(id, "name=location&add=1")
	expectContains(t, "add to text", body, "The value of a number field")

	field(id, "name=location&value=Box+3")
	field(other, "name=location&value=shelf")

	page := e.as(&ada, http.MethodGet, e.deckPath(id), "").Body.String()
	expectContains(t, "deck page", page, `id="own-field-location"`, `value="Box 3"`)

	for q, want := range map[string]string{
		"my.wins>=2":                      "<strong>1</strong> deck",
		"my.wins>2":                       "<strong>0</strong> decks",
		`my.location:"box"`:               "<strong>1</strong> deck",
		"my.location:":                    "<strong>2</strong> decks",
		"my.location: -my.location:shelf": "<strong>1</strong> deck",
	} {
		expectContains(t, q, e.search(&ada, q), want)
	}

	// The fields are private.
	expectContains(t, "bob", e.search(&bob, "my.location:"), "<strong>0</strong> decks")

	if w := e.as(
		&bob,
		http.MethodPost,
		"/d/"+id+"/field?name=wins&add=1",
		`{}`,
	); w.Code != http.StatusOK {
		t.Errorf("bob field: %d", w.Code)
	} else {
		expectContains(t, "bob field", w.Body.String(), "You have no field with that name.")
	}

	e.as(&ada, http.MethodPost, web.AccountPath+"?op=renamefield&field=location&to=box", `{}`)
	expectContains(t, "renamed", e.search(&ada, "my.box:shelf"), "<strong>1</strong> deck")

	body = e.as(
		&ada,
		http.MethodPost,
		web.AccountPath+"?op=delfield&field=wins",
		`{}`,
	).Body.String()
	expectContains(t, "deleted", body, "Field deleted.")
}
