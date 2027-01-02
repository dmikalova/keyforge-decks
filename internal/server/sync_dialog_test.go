package server

import (
	"net/http"
	"strings"
	"testing"
)

// The settings of the MV sync are on the Amasser page of keyforge.cards, where
// the extension writes them: the dialog of the deck page has no section for them.
func TestNoSyncSettingsInTheDialog(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")

	a := ada
	page := e.as(&a, http.MethodGet, e.deckPath(id), "").Body.String()

	expectContains(t, "dialog", page, `id="own-manage"`, ">Tags</h3>", ">Details</h3>")
	notContains(t, "dialog", page, "own-manage-sync", "own-sync-mode", "sync-notes",
		"Master Vault sync")

	// The ops are gone: nothing is written, and the extension's setting stays.
	e.manage(&a, id, "op=syncmode&to=kfc")
	e.manage(&a, id, "op=syncnotes&show=1")

	if _, out := e.ext(ada, http.MethodGet, "/api/amasser/sync", ""); strings.TrimSpace(out) !=
		`{"conflictMode":"keep","syncNotes":false}` {
		t.Errorf("extension: %s", out)
	}
}

// The casual record that Master Vault gave shows next to the other details,
// while the win rate switch is on. It is read only.
func TestRecordDisplay(t *testing.T) {
	e := newTrackEnv(t)
	d := e.decks(2)
	id, other := d[0], d[1]

	a := ada

	if code := e.mine(ada, id); code != http.StatusNoContent {
		t.Fatalf("mine: %d", code)
	}

	if _, res := e.scores(ada, scoreItem(id, 5, 3)); res.Results[0].Result != "ok" {
		t.Fatalf("scores: %+v", res)
	}

	deck := func(id string) string { return e.as(&a, http.MethodGet, e.deckPath(id), "").Body.String() }

	// The switch is off by default: no record on the page.
	notContains(t, "off", deck(id), `id="own-record"`)

	e.manage(&a, id, "op=pref&name=record&show=1")

	body := deck(id)
	expectContains(t, "on", body, `id="own-record"`, `readonly`,
		`value="5 wins, 3 losses, 8 games (MV)"`, `for="own-record">Win rate</label>`)

	// A deck without a record shows none.
	notContains(t, "no record", deck(other), `id="own-record"`)

	// A change of a detail sends the fields again, and the record stays.
	e.manage(&a, id, "op=addfield&field=Games&kind=number")

	w := e.as(&a, http.MethodPost, "/d/"+id+"/field?name=games&add=1", `{}`)
	expectContains(t, "after a field", w.Body.String(), `id="own-record"`, `id="own-field-games"`)

	// One win and one loss are singular; the name of the field is the reader's.
	e.setSync(ada, `{"conflictMode":"mv"}`)

	if _, res := e.scores(ada, scoreItem(id, 1, 1)); res.Results[0].Result != "ok" {
		t.Fatalf("scores: %+v", res)
	}

	e.manage(&a, id, "op=recordlabel&to=Casual")
	expectContains(t, "singular", deck(id), `value="1 win, 1 loss, 2 games (MV)"`,
		`for="own-record">Casual</label>`)

	// The record of one person is not shown to another.
	b := bob
	e.manage(&b, id, "op=pref&name=record&show=1")
	notContains(
		t,
		"bob",
		e.as(&b, http.MethodGet, e.deckPath(id), "").Body.String(),
		`id="own-record"`,
	)

}

// The record is the row "Win rate" of the list of details: it follows the
// order of the reader, as a detail does.
func TestRecordFollowsTheOrder(t *testing.T) {
	e := newTrackEnv(t)
	id := e.decks(1)[0]
	a := ada

	e.mine(ada, id)

	if _, res := e.scores(ada, scoreItem(id, 2, 1)); res.Results[0].Result != "ok" {
		t.Fatalf("scores: %+v", res)
	}

	e.manage(&a, id, "op=pref&name=record&show=1")
	e.manage(&a, id, "op=addfield&field=Shelf&kind=text")
	e.manage(&a, id, "op=addfield&field=Games&kind=number")

	at := func(body, sub string) int {
		i := strings.Index(body, sub)
		if i < 0 {
			t.Fatalf("no %q in the fields", sub)
		}

		return i
	}

	fields := func() string {
		w := e.as(&a, http.MethodPost, "/d/"+id+"/field?name=games&add=1", `{}`)

		return w.Body.String()
	}

	// No order yet: the record is first, as the row of the dialog is.
	b := fields()
	if at(b, `id="own-record"`) >= at(b, `id="own-field-shelf"`) ||
		at(b, `id="own-record"`) >= at(b, `id="own-field-games"`) {
		t.Errorf("default order: %s", b)
	}

	// The reader drags the win rate between the two details.
	e.manage(&a, id, "op=order&kind=field&keys=shelf%0Abuiltin:record%0Agames")

	b = fields()
	if at(b, `id="own-field-shelf"`) >= at(b, `id="own-record"`) ||
		at(b, `id="own-record"`) >= at(b, `id="own-field-games"`) {
		t.Errorf("middle: %s", b)
	}

	// And to the end.
	e.manage(&a, id, "op=order&kind=field&keys=shelf%0Agames%0Abuiltin:record")

	b = fields()
	if at(b, `id="own-field-games"`) >= at(b, `id="own-record"`) {
		t.Errorf("last: %s", b)
	}

	// The deck page has the same order.
	page := e.as(&a, http.MethodGet, e.deckPath(id), "").Body.String()
	if at(page, `id="own-field-games"`) >= at(page, `id="own-record"`) {
		t.Errorf("the page does not follow the order")
	}
}
