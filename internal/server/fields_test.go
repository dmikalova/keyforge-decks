package server

import (
	"bytes"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestCustomFields(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")
	other := e.firstDeck("sort:name")

	// The gear opens the dialog of the tags and the fields.
	expectContains(t, "gear", e.as(&ada, http.MethodGet, e.deckPath(id), "").Body.String(),
		`data-mk-open="own-manage"`, `id="own-manage-body"`)

	body := e.acct(&ada, `{"op":"addfield","field":"Wins","kind":"number"}`).Body.String()
	expectContains(t, "add wins", body, "Detail added.", `"name":"wins"`)

	e.acct(&ada, `{"op":"addfield","field":"spot","kind":"text"}`)

	body = e.acct(&ada, `{"op":"addfield","field":"tags","kind":"text"}`).Body.String()
	expectContains(t, "reserved name", body, "A detail name has")

	body = e.acct(&ada, `{"op":"addfield","field":"Win rate","kind":"number"}`).Body.String()
	expectContains(t, "win rate name", body, "Win rate is the name of the built-in win rate")

	// The search bar completes the fields of the reader, and only of them.
	home := e.as(&ada, http.MethodGet, "/", "")
	expectContains(
		t,
		"my completions",
		home.Body.String(),
		"my.wins",
		"Your detail Wins (numeric)",
		"my.spot",
	)

	if cc := home.Header().Get("Cache-Control"); !strings.Contains(cc, "private") {
		t.Errorf("a page with the fields of the reader has Cache-Control %q", cc)
	}

	if bytes.Contains(e.get("/").Body.Bytes(), []byte("Your detail")) {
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
	expectContains(t, "not a number", body, "The value of a numeric detail is a whole number.")

	body = field(id, "name=spot&add=1")
	expectContains(t, "add to text", body, "The value of a numeric detail")

	field(id, "name=spot&value=Box+3")
	field(other, "name=spot&value=shelf")

	page := e.as(&ada, http.MethodGet, e.deckPath(id), "").Body.String()
	expectContains(t, "deck page", page, `id="own-field-spot"`, `value="Box 3"`)

	for q, want := range map[string]string{
		"my.wins>=2":              "<strong>1</strong> deck",
		"my.wins>2":               "<strong>0</strong> decks",
		`my.spot:"box"`:           "<strong>1</strong> deck",
		"my.spot:":                "<strong>2</strong> decks",
		"my.spot: -my.spot:shelf": "<strong>1</strong> deck",
	} {
		expectContains(t, q, e.search(&ada, q), want)
	}

	// The fields are private.
	expectContains(t, "bob", e.search(&bob, "my.spot:"), "<strong>0</strong> decks")

	if w := e.as(
		&bob,
		http.MethodPost,
		"/d/"+id+"/field?name=wins&add=1",
		`{}`,
	); w.Code != http.StatusOK {
		t.Errorf("bob field: %d", w.Code)
	} else {
		expectContains(t, "bob field", w.Body.String(), "You have no detail with that name.")
	}

	e.acct(&ada, `{"op":"renamefield","field":"spot","to":"box"}`)
	expectContains(t, "renamed", e.search(&ada, "my.box:shelf"), "<strong>1</strong> deck")

	body = e.acct(&ada, `{"op":"delfield","field":"wins"}`).Body.String()
	expectContains(t, "deleted", body, "Detail deleted.")
}

// TestDetailNotEqual checks that != on a detail is the complement of =: the
// store answers as for =, and the index complements it.
func TestDetailNotEqual(t *testing.T) {
	e := newTrackEnv(t)
	d1 := e.firstDeck("")
	d2 := e.firstDeck("sort:name")

	e.acct(&ada, `{"op":"addfield","field":"wins","kind":"number"}`)
	e.acct(&ada, `{"op":"addfield","field":"shelf","kind":"text"}`)

	set := func(deck, params string) {
		t.Helper()

		w := e.as(&ada, http.MethodPost, "/d/"+deck+"/field?"+params, `{}`)
		if w.Code != http.StatusOK {
			t.Fatalf("field %s: %d %s", params, w.Code, w.Body)
		}
	}

	set(d1, "name=wins&value=3")
	set(d2, "name=wins&value=5")
	set(d1, "name=shelf&value=top")

	for q, want := range map[string]string{
		"my.wins!=3":                 "<strong>1,999</strong> decks",
		"-my.wins=3":                 "<strong>1,999</strong> decks",
		"my.wins!=3 my.wins=3":       "<strong>0</strong> decks",
		"my.wins!=5 my.wins=3":       "<strong>1</strong> deck",
		"my.shelf!=top":              "<strong>1,999</strong> decks",
		"my.shelf!=bottom":           "<strong>2,000</strong> decks",
		"my.wins!=":                  "<strong>1,998</strong> decks",
		"my.shelf!=top my.shelf:top": "<strong>0</strong> decks",
	} {
		expectContains(t, q, e.search(&ada, q), want)
	}

	notContains(t, "my.shelf!=top", e.search(&ada, "my.shelf!=top"), d1)
	expectContains(t, "my.shelf!=bottom", e.search(&ada, "my.shelf!=bottom"), d1)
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
		`aria-pressed="true" title="Remove the tag Sealed-Box from this deck"`)

	body = manage("op=addfield", `{"fieldName":"Box Spot 🏠","fieldKind":"text"}`)
	expectContains(
		t,
		"field",
		body,
		"Detail added.",
		`id="own-field-box_spot_🏠"`,
		`data-key="box_spot_🏠"`,
	)
	notContains(t, "no key line", body, "my.box_spot_🏠")

	body = manage("op=renamefield&field=box_spot_🏠&to=Ящик", `{}`)
	expectContains(t, "rename", body, "Detail renamed.", `id="own-field-ящик"`)

	body = manage("op=addfield", `{"fieldName":"!!!","fieldKind":"text"}`)
	expectContains(t, "bad name", body, "A detail name has")

	body = manage("op=rename&tag=sealed-box&to=boxed", `{}`)
	expectContains(t, "rename tag", body, "Tag renamed.", "Remove the tag boxed from this deck")

	// The edit of a row sets the kind and the name. A text value that is not a
	// whole number keeps the detail text, and the name stays.
	if w := e.as(
		&ada,
		http.MethodPost,
		"/d/"+id+"/field?name="+url.QueryEscape("ящик")+"&value=top+row",
		`{}`,
	); w.Code != http.StatusOK {
		t.Fatalf("set the value: %d", w.Code)
	}

	body = manage("op=editfield&field=ящик&to=Ящик+2&kind=number", `{}`)
	expectContains(t, "refused", body, "not a whole number")
	notContains(t, "refused", body, "Detail saved.")

	// A name that is taken changes nothing, not even the kind.
	manage("op=addfield", `{"fieldName":"Taken","fieldKind":"text"}`)

	body = manage("op=editfield&field=ящик&to=Taken&kind=text", `{}`)
	expectContains(t, "taken", body, "You have a detail with that name")

	body = manage("op=editfield&field=ящик&to=Ящик+2&kind=text", `{}`)
	expectContains(t, "edit", body, "Detail saved.", `id="own-field-ящик_2"`)

	body = manage("op=delfield&field=ящик_2", `{}`)
	if strings.Contains(body, `id="own-field-ящик_2"`) {
		t.Error("the deleted field is still on the deck")
	}
}

// TestListOrder checks that the order a person gives to their tags and details
// shows on the deck page and in the dialog.
func TestListOrder(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")

	for _, tag := range []string{"alpha", "beta", "gamma"} {
		e.change(&ada, id, "op=tag", `{"ownTag":"`+tag+`"}`)
	}

	e.manage(&ada, id, "op=addfield&field=Apple&kind=text")
	e.manage(&ada, id, "op=addfield&field=Zebra&kind=text")

	at := func(s, a, b string) bool { return strings.Index(s, a) < strings.Index(s, b) }

	page := e.as(&ada, http.MethodGet, e.deckPath(id), "").Body.String()
	if !at(page, `data-key="alpha"`, `data-key="gamma"`) ||
		!at(page, `data-key="apple"`, `data-key="zebra"`) {
		t.Fatalf("the default order is by key")
	}

	body := e.manage(&ada, id, "op=order&kind=tag&keys=gamma%0Aalpha%0Abeta")
	expectContains(t, "order", body, "Order saved.")
	e.manage(&ada, id, "op=order&kind=field&keys=zebra%0Aapple")

	page = e.as(&ada, http.MethodGet, e.deckPath(id), "").Body.String()
	if !at(page, `data-key="gamma"`, `data-key="alpha"`) ||
		!at(page, `data-key="alpha"`, `data-key="beta"`) {
		t.Errorf("the tags are not in the order of the person")
	}

	if !at(page, `data-key="zebra"`, `data-key="apple"`) {
		t.Errorf("the details are not in the order of the person")
	}

	// A bad kind changes nothing.
	body = e.manage(&ada, id, "op=order&kind=decks&keys=a")
	notContains(t, "bad kind", body, "Order saved.")
}
