package server

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-decks/internal/web"
)

func TestCustomFields(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")
	other := e.firstDeck("sort:name")

	// The gear opens the dialog of the tags and the fields.
	expectContains(t, "gear", e.as(&ada, http.MethodGet, e.deckPath(id), "").Body.String(),
		`data-mk-open="own-manage"`, `id="own-manage-body"`)

	body := e.as(
		&ada,
		http.MethodPost,
		web.AccountPath+"?op=addfield&field=Wins&kind=number",
		`{}`,
	).
		Body.String()
	expectContains(t, "add wins", body, "Property added.", `href="/?q=my.wins%3A"`)

	e.as(&ada, http.MethodPost, web.AccountPath+"?op=addfield&field=location&kind=text", `{}`)

	body = e.as(&ada, http.MethodPost, web.AccountPath+"?op=addfield&field=tags&kind=text", `{}`).
		Body.String()
	expectContains(t, "reserved name", body, "A property name has")

	// The search bar completes the fields of the reader, and only of them.
	home := e.as(&ada, http.MethodGet, "/", "")
	expectContains(
		t,
		"my completions",
		home.Body.String(),
		"my.wins",
		"Your property Wins (numeric)",
		"my.location",
	)

	if cc := home.Header().Get("Cache-Control"); !strings.Contains(cc, "private") {
		t.Errorf("a page with the fields of the reader has Cache-Control %q", cc)
	}

	if bytes.Contains(e.get("/").Body.Bytes(), []byte("Your property")) {
		t.Error("an anonymous page completes the fields of a reader")
	}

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
	expectContains(t, "not a number", body, "The value of a numeric property is a whole number.")

	body = field(id, "name=location&add=1")
	expectContains(t, "add to text", body, "The value of a numeric property")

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
		expectContains(t, "bob field", w.Body.String(), "You have no property with that name.")
	}

	e.as(&ada, http.MethodPost, web.AccountPath+"?op=renamefield&field=location&to=box", `{}`)
	expectContains(t, "renamed", e.search(&ada, "my.box:shelf"), "<strong>1</strong> deck")

	body = e.as(
		&ada,
		http.MethodPost,
		web.AccountPath+"?op=delfield&field=wins",
		`{}`,
	).Body.String()
	expectContains(t, "deleted", body, "Property deleted.")
}

func TestManageDialog(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")

	manage := func(params, signals string) string {
		t.Helper()

		w := e.as(&ada, http.MethodPost, "/d/"+id+"/manage?"+params, signals)
		if w.Code != http.StatusOK {
			t.Fatalf("manage %s: %d %s", params, w.Code, w.Body)
		}

		return w.Body.String()
	}

	body := manage("op=tag", `{"ownTag":"Sealed Box"}`)
	expectContains(t, "tag", body, "Tag added.", `id="own-chips"`,
		`aria-pressed="true" title="Remove the tag sealed-box from this deck"`)

	body = manage("op=addfield", `{"fieldName":"Box Spot 🏠","fieldKind":"text"}`)
	expectContains(
		t,
		"field",
		body,
		"Property added.",
		`id="own-field-box_spot_🏠"`,
		"my.box_spot_🏠",
	)

	body = manage("op=renamefield&field=box_spot_🏠&to=Ящик", `{}`)
	expectContains(t, "rename", body, "Property renamed.", `id="own-field-ящик"`)

	body = manage("op=addfield", `{"fieldName":"!!!","fieldKind":"text"}`)
	expectContains(t, "bad name", body, "A property name has")

	body = manage("op=rename&tag=sealed-box&to=boxed", `{}`)
	expectContains(t, "rename tag", body, "Tag renamed.", "Remove the tag boxed from this deck")

	body = manage("op=delfield&field=ящик", `{}`)
	if strings.Contains(body, `id="own-field-ящик"`) {
		t.Error("the deleted field is still on the deck")
	}
}
