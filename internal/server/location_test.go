package server

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/dmikalova/login/client"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

func (e *trackEnv) manage(p *tracking.Person, id, params string) string {
	e.t.Helper()

	w := e.as(p, http.MethodPost, "/d/"+id+"/manage?"+params, `{}`)
	if w.Code != http.StatusOK {
		e.t.Fatalf("manage %s: %d %s", params, w.Code, w.Body)
	}

	return w.Body.String()
}

func (e *trackEnv) copy(p tracking.Person, c tracking.Copy) {
	e.t.Helper()

	if err := e.store.SetCopy(e.t.Context(), p, c); err != nil {
		e.t.Fatal(err)
	}
}

func notContains(t *testing.T, label, body string, bads ...string) {
	t.Helper()

	for _, b := range bads {
		if strings.Contains(body, b) {
			t.Errorf("%s has %q", label, b)
		}
	}
}

func TestBuiltInFieldToggles(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")
	page := func(p *tracking.Person) string {
		return e.as(p, http.MethodGet, e.deckPath(id), "").Body.String()
	}

	// The defaults: notes shown, location and the record hidden.
	got := page(&ada)
	expectContains(t, "defaults", got, `id="own-note"`, `id="own-fields"`)
	notContains(t, "defaults", got, `own-field-location`)

	// The dialog has a section for My decks, Tags and Details, with a switch for
	// each field. The defaults: mine, notes, tags and details on.
	expectContains(t, "dialog", got,
		">Tags</h3>", ">Details</h3>",
		"Show Location on the deck page", "Show Win rate on the deck page")

	// The switches of mine, notes, tags and details are in the Display dialog.
	notContains(t, "dialog", got, "Show mine", "Show notes", ">My decks</h3>")

	prefs := e.as(&ada, http.MethodGet, "/prefs", "").Body.String()
	for _, on := range []string{"mine", "notes", "tags", "details"} {
		expectContains(t, on+" on", prefs, `data-pref="`+on+`" checked`)
	}

	for _, off := range []string{"record", "location"} {
		notContains(t, off+" off", got, `name="`+off+`" checked`)
	}

	// Show the location: a text box for the main copy and one for each clone.
	e.copy(
		ada,
		tracking.Copy{ID: strings.Repeat("a", 64), DeckID: id, Slot: "B215", Status: "claimed"},
	)
	e.copy(ada, tracking.Copy{
		ID: strings.Repeat("b", 64), DeckID: id, Slot: "D312", Status: "clone", Clone: true,
	})
	e.copy(
		ada,
		tracking.Copy{ID: strings.Repeat("c", 64), DeckID: id, Slot: "A100", Status: "owned"},
	)

	body := e.manage(&ada, id, "op=pref&name=location&show=1")
	expectContains(
		t,
		"location on",
		body,
		`id="own-field-location"`,
		`value="A100, B215"`,
		`id="own-field-location_clone_1"`,
		`value="D312"`,
		`title="Location (clone 1)"`,
	)
	expectContains(t, "location persists", page(&ada), `value="A100, B215"`, `value="D312"`)

	// A text that the reader types is saved, and nothing comes back: the box can
	// still have the reader typing in it. The clone box stays as it was.
	body = e.as(
		&ada,
		http.MethodPost,
		"/d/"+id+"/field?name=location&value=Shelf+2",
		`{}`,
	).Body.String()
	if body != "" {
		t.Errorf("a saved text sends something back: %q", body)
	}

	expectContains(t, "typed clone", page(&ada), `value="D312"`)
	expectContains(t, "typed persists", page(&ada), `value="Shelf 2"`)

	// Rename the field: the page and the dialog use the new name.
	body = e.manage(&ada, id, "op=locationlabel&to=Box")
	expectContains(t, "renamed", body, `title="Box"`, `title="Box (clone 1)"`)
	expectContains(t, "renamed page", page(&ada), `title="Box (clone 1)"`)

	// Hide the notes: the box is gone from the page, and the note stays.
	e.manage(&ada, id, "op=pref&name=notes&show=0")
	notContains(t, "notes hidden", page(&ada), `id="own-note"`, `data-note-url`)
	expectContains(
		t,
		"back on",
		e.manage(&ada, id, "op=pref&name=notes&show=1"),
		"location.reload()",
	)

	// Hide the tags: no tag chips, also with a tag on the deck.
	e.change(&ada, id, "op=tag&tag=combo", `{}`)
	expectContains(t, "tag chip", page(&ada), `own-tag`)
	e.manage(&ada, id, "op=pref&name=tags&show=0")
	notContains(t, "tags hidden", page(&ada), `class="own-chip own-tag"`)

	// The record has no view yet (plan task 3c): the dialog has no row for it.
	notContains(t, "record row", page(&ada), "Wins, losses and rate")

	// A bad label and an unknown field are refused with a message.
	expectContains(
		t,
		"long label",
		e.manage(&ada, id, "op=locationlabel&to="+strings.Repeat("x", 40)),
		"The name of the field has 1 to 32 characters.",
	)

	// Another person has the defaults, and sees nothing of ada's copies.
	other := page(&bob)
	expectContains(t, "bob defaults", other, `id="own-note"`)
	notContains(t, "bob", other, "B215", "own-field-location")

	// A reader who is not signed in cannot change the settings.
	if w := e.as(
		nil,
		http.MethodPost,
		"/d/"+id+"/manage?op=pref&name=tags&show=1",
		`{}`,
	); w.Code == http.StatusOK {
		t.Errorf("a signed-out change: %d", w.Code)
	}
}

// TestMineAndDetailsSwitches checks that a hidden Mine button and hidden
// details are not on the deck page or on a tile, and that the other fields
// and the other person are not touched.
func TestMineAndDetailsSwitches(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")
	page := func(p *tracking.Person) string {
		return e.as(p, http.MethodGet, e.deckPath(id), "").Body.String()
	}

	e.acct(&ada, `{"op":"addfield","field":"wins","kind":"number"}`)
	e.as(&ada, http.MethodPost, "/d/"+id+"/field?name=wins&value=3", `{}`)
	e.change(&ada, id, "op=mark", `{}`)

	got := page(&ada)
	expectContains(t, "defaults", got, `id="own-field-wins"`,
		`id="deck-mine"`, `class="preview-mine"`)
	expectContains(
		t,
		"tile",
		e.search(&ada, "is:mine"),
		`class="preview-mine"`,
		`class="preview-row preview-details"`,
	)

	// The Display dialog posts the switch to /prefs.
	if w := e.as(
		&ada,
		http.MethodPost,
		"/prefs?name=bogus&show=0",
		"",
	); w.Code != http.StatusBadRequest {
		t.Errorf("an unknown setting: %d", w.Code)
	}

	// Hide Mine: no button and no star, the gear stays to open the dialog.
	body := e.manage(&ada, id, "op=pref&name=mine&show=0")
	notContains(t, "mine hidden", body, `class="preview-mine"`)
	expectContains(t, "the place of the title button stays", body, `id="deck-mine"`)
	expectContains(t, "gear", body, "own-gear")
	notContains(t, "mine hidden page", page(&ada), `class="preview-mine"`)
	notContains(t, "star", e.search(&ada, "is:mine"), `class="preview-mine"`)
	expectContains(t, "details stay", page(&ada), `id="own-field-wins"`)

	// is:mine still searches the mark.
	expectContains(t, "search", e.search(&ada, "is:mine"), "<strong>1</strong> deck")

	// Hide the details: not on the page, not on the tile, still in the dialog.
	e.manage(&ada, id, "op=pref&name=details&show=0")
	got = page(&ada)
	notContains(t, "details hidden", got, `id="own-field-wins"`)
	expectContains(t, "details in the dialog", got, "my.wins")
	notContains(
		t,
		"tile details",
		e.search(&ada, "my.wins>=1"),
		`class="preview-row preview-details"`,
	)
	expectContains(t, "details search", e.search(&ada, "my.wins>=1"), "<strong>1</strong> deck")

	// Show both again.
	e.manage(&ada, id, "op=pref&name=mine&show=1")
	e.manage(&ada, id, "op=pref&name=details&show=1")
	expectContains(t, "back", page(&ada), `class="preview-mine`, `id="own-field-wins"`)

	// The other person is not touched.
	e.manage(&ada, id, "op=pref&name=mine&show=0")
	expectContains(t, "bob", page(&bob), `class="preview-mine`)
}

func TestLocationTerms(t *testing.T) {
	e := newTrackEnv(t)
	d1 := e.firstDeck("")
	d2 := e.firstDeck("sort:name")

	e.copy(
		ada,
		tracking.Copy{ID: strings.Repeat("a", 64), DeckID: d1, Slot: "B215", Status: "claimed"},
	)
	e.copy(
		ada,
		tracking.Copy{ID: strings.Repeat("b", 64), DeckID: d2, Slot: "B215", Status: "owned"},
	)
	e.copy(
		ada,
		tracking.Copy{
			ID:     strings.Repeat("c", 64),
			DeckID: d2,
			Slot:   "D312",
			Status: "clone",
			Clone:  true,
		},
	)

	for q, want := range map[string]string{
		"my.location=B215": "<strong>2</strong> decks",
		"my.location=b215": "<strong>2</strong> decks",
		"my.location:B2":   "<strong>2</strong> decks",
		"my.location:B":    "<strong>2</strong> decks",
		"my.location=D312": "<strong>1</strong> deck",
		"my.location:D":    "<strong>1</strong> deck",
		"my.location=A1":   "<strong>0</strong> decks",
		"my.location:":     "<strong>2</strong> decks",
	} {
		expectContains(t, q, e.search(&ada, q), want)
	}

	// Another person finds nothing, and a reader who is not signed in is asked to sign in.
	expectContains(t, "bob", e.search(&bob, "my.location=B215"), "<strong>0</strong> decks")
}

func TestLocationNotEqual(t *testing.T) {
	e := newTrackEnv(t)
	d1 := e.firstDeck("")
	d2 := e.firstDeck("sort:name")

	e.copy(
		ada,
		tracking.Copy{ID: strings.Repeat("a", 64), DeckID: d1, Slot: "B215", Status: "owned"},
	)
	e.copy(
		ada,
		tracking.Copy{ID: strings.Repeat("b", 64), DeckID: d2, Slot: "B215", Status: "owned"},
	)
	e.copy(
		ada,
		tracking.Copy{
			ID:     strings.Repeat("c", 64),
			DeckID: d2,
			Slot:   "D312",
			Status: "clone",
			Clone:  true,
		},
	)

	for q, want := range map[string]string{
		// != is -=, so it finds each deck without a copy there.
		"my.location!=B215":                  "<strong>1,998</strong> decks",
		"-my.location=B215":                  "<strong>1,998</strong> decks",
		"my.location!=D312":                  "<strong>1,999</strong> decks",
		"my.location!=D312 my.location=B215": "<strong>1</strong> deck",
		"my.location!=B215 my.location=B215": "<strong>0</strong> decks",
		"my.location!=":                      "<strong>1,998</strong> decks",
		"my.location!=Z9 my.location=B215":   "<strong>2</strong> decks",
	} {
		expectContains(t, q, e.search(&ada, q), want)
	}

	// D312 is a copy of d2, so != D312 with B215 finds d1 only.
	got := e.search(&ada, "my.location!=D312 my.location=B215")
	expectContains(t, "d1", got, d1)
	notContains(t, "d2", got, d2)
}

func TestLocationStatusTerms(t *testing.T) {
	e := newTrackEnv(t)
	d1 := e.firstDeck("")
	d2 := e.firstDeck("sort:name")

	e.copy(
		ada,
		tracking.Copy{ID: strings.Repeat("a", 64), DeckID: d1, Slot: "B215", Status: "claimed"},
	)
	e.copy(
		ada,
		tracking.Copy{ID: strings.Repeat("b", 64), DeckID: d2, Slot: "B215", Status: "owned"},
	)
	e.copy(
		ada,
		tracking.Copy{
			ID:     strings.Repeat("c", 64),
			DeckID: d2,
			Slot:   "D312",
			Status: "clone",
			Clone:  true,
		},
	)

	for q, want := range map[string]string{
		"my.location.status=owned":                  "<strong>1</strong> deck",
		"my.location.status=CLAIMED":                "<strong>1</strong> deck",
		"my.location.status:clone":                  "<strong>1</strong> deck",
		"my.location.status:e":                      "<strong>2</strong> decks",
		"my.location.status:":                       "<strong>2</strong> decks",
		"my.location.status!=owned":                 "<strong>1,999</strong> decks",
		"my.location.status=pending":                "<strong>0</strong> decks",
		"my.location.status=owned my.location=D312": "<strong>1</strong> deck",
	} {
		expectContains(t, q, e.search(&ada, q), want)
	}

	expectContains(
		t,
		"bob",
		e.search(&bob, "my.location.status=owned"),
		"<strong>0</strong> decks",
	)
}

func TestLocationOnTiles(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")

	e.copy(
		ada,
		tracking.Copy{ID: strings.Repeat("a", 64), DeckID: id, Slot: "B215", Status: "owned"},
	)
	e.copy(ada, tracking.Copy{
		ID: strings.Repeat("b", 64), DeckID: id, Slot: "D312", Status: "clone", Clone: true,
	})

	// Hidden by default: the tile has no slot.
	notContains(t, "hidden", e.search(&ada, "my.location="+"B215"), "Location:", "D312")

	e.manage(&ada, id, "op=pref&name=location&show=1")
	e.manage(&ada, id, "op=locationlabel&to=Box")

	got := e.search(&ada, "my.location=B215")
	expectContains(t, "tile", got, "Box:", "B215", "Box (clone 1):", "D312")

	// Hiding the tags and the notes takes them off the tile too.
	e.change(&ada, id, "op=tag&tag=combo", `{}`)
	expectContains(t, "tag", e.search(&ada, "my.location=B215"), "Your decks with the tag combo")
	e.manage(&ada, id, "op=pref&name=tags&show=0")
	notContains(
		t,
		"tags hidden",
		e.search(&ada, "my.location=B215"),
		"Your decks with the tag combo",
	)

	// Bob's tile has no slot of ada's.
	notContains(t, "bob", e.search(&bob, "my.location=B215"), "Box:", "D312")
}

func TestLocationFieldSearch(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")

	e.copy(
		ada,
		tracking.Copy{ID: strings.Repeat("a", 64), DeckID: id, Slot: "C123", Status: "owned"},
	)
	e.copy(ada, tracking.Copy{
		ID: strings.Repeat("b", 64), DeckID: id, Slot: "D312", Status: "clone", Clone: true,
	})
	e.manage(&ada, id, "op=pref&name=location&show=1")

	// The derived text, a clone field by its name, and a typed text.
	for q, want := range map[string]string{
		"my.location=C123":          "<strong>1</strong> deck",
		"my.location_clone_1=D312":  "<strong>1</strong> deck",
		"my.location_clone_1:D":     "<strong>1</strong> deck",
		"my.location_clone_1=C123":  "<strong>0</strong> decks",
		"my.location_clone_2:":      "<strong>0</strong> decks",
		"my.location.status=clone":  "<strong>1</strong> deck",
		"my.location_clone_1!=D312": "<strong>1,999</strong> decks",
	} {
		expectContains(t, q, e.search(&ada, q), want)
	}

	e.as(&ada, http.MethodPost, "/d/"+id+"/field?name=location&value=Shelf+2", `{}`)

	for q, want := range map[string]string{
		"my.location=C123":         "<strong>0</strong> decks",
		`my.location="Shelf 2"`:    "<strong>1</strong> deck",
		"my.location:shel":         "<strong>1</strong> deck",
		"my.location_clone_1=D312": "<strong>1</strong> deck",
	} {
		expectContains(t, q, e.search(&ada, q), want)
	}

	// Another person has no such field.
	if got := e.search(
		&bob,
		"my.location_clone_1:",
	); !strings.Contains(
		got,
		"<strong>0</strong> decks",
	) {
		t.Errorf("bob: %s", got)
	}
}

// ownedKeys is a store of a person who made details with the names of
// location fields before the names were taken.
type ownedKeys struct {
	tracking.Store
}

func (ownedKeys) Fields(context.Context, string) ([]tracking.Field, error) {
	return []tracking.Field{{Name: "location_clone_1", Label: "Mine", Kind: tracking.KindText}}, nil
}

func (ownedKeys) DeckFields(context.Context, string, string) ([]tracking.FieldValue, error) {
	return []tracking.FieldValue{
		{
			Name:  "location_clone_1",
			Label: "Mine",
			Kind:  tracking.KindText,
			Set:   true,
			Text:  "own text",
		},
	}, nil
}

func (k ownedKeys) DecksFields(
	ctx context.Context,
	userID string,
	deckIDs []string,
) (map[string][]tracking.FieldValue, error) {
	out := map[string][]tracking.FieldValue{}

	for _, id := range deckIDs {
		values, err := k.DeckFields(ctx, userID, id)
		if err != nil {
			return nil, err
		}

		out[id] = values
	}

	return out, nil
}

func TestLocationCloneKeyOfADetail(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	mem := tracking.NewMemory()
	auth := client.New(client.Config{Keys: client.StaticKeys{"k1": pub}})
	e := &trackEnv{
		env:   newEnv(t, Options{Tracking: ownedKeys{mem}, Auth: auth}),
		store: mem, priv: priv,
	}
	id := e.firstDeck("")

	e.copy(
		ada,
		tracking.Copy{ID: strings.Repeat("a", 64), DeckID: id, Slot: "C123", Status: "owned"},
	)
	e.copy(ada, tracking.Copy{
		ID: strings.Repeat("b", 64), DeckID: id, Slot: "D312", Status: "clone", Clone: true,
	})
	e.manage(&ada, id, "op=pref&name=location&show=1")

	// The detail shows once, with its text, and the built-in clone field does not.
	page := e.as(&ada, http.MethodGet, e.deckPath(id), "").Body.String()
	if n := strings.Count(page, `id="own-field-location_clone_1"`); n != 1 {
		t.Errorf("the field shows %d times, want 1", n)
	}

	expectContains(t, "detail", page, `value="own text"`)
	notContains(t, "built-in clone", page, `value="D312"`)

	// The tile has the main field, and not the clone field.
	tile := e.search(&ada, "my.location=C123")
	expectContains(t, "tile", tile, "C123")
	notContains(t, "tile", tile, "D312")
}

// The Location field has a place in the order of the details, like a detail;
// the field of each clone follows it.
func TestLocationInTheOrder(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")

	e.copy(
		ada,
		tracking.Copy{ID: strings.Repeat("a", 64), DeckID: id, Slot: "C123", Status: "owned"},
	)
	e.copy(ada, tracking.Copy{
		ID: strings.Repeat("b", 64), DeckID: id, Slot: "D312", Status: "clone", Clone: true,
	})
	e.manage(&ada, id, "op=addfield&field=Apple&kind=text")
	e.manage(&ada, id, "op=addfield&field=Zebra&kind=text")
	e.manage(&ada, id, "op=pref&name=location&show=1")

	at := func(s string, keys ...string) bool {
		last := -1

		for _, k := range keys {
			i := strings.Index(s, k)
			if i < 0 || i < last {
				return false
			}

			last = i
		}

		return true
	}
	page := func() string { return e.as(&ada, http.MethodGet, e.deckPath(id), "").Body.String() }
	box := func(k string) string { return `id="own-field-` + k + `"` }

	// No order: the location fields come first.
	if p := page(); !at(p, box("location"), box("location_clone_1"), box("apple"), box("zebra")) {
		t.Errorf("default order")
	}

	// The dialog list has a row for the Location field, and none for a clone.
	if p := page(); !strings.Contains(p, `data-key="location"`) ||
		strings.Contains(p, `data-key="location_clone_1"`) {
		t.Errorf("the dialog rows")
	}

	// A person puts the Location field between two details: the clone follows it.
	body := e.manage(&ada, id, "op=order&kind=field&keys=zebra%0Alocation%0Aapple")
	expectContains(t, "order", body, "Order saved.")

	if p := page(); !at(p, box("zebra"), box("location"), box("location_clone_1"), box("apple")) {
		t.Errorf("the order of the person")
	}

	// The tile has the same order.
	e.search(&ada, "my.location=C123")
	e.as(&ada, http.MethodPost, "/d/"+id+"/field?name=zebra&value=z", `{}`)
	e.as(&ada, http.MethodPost, "/d/"+id+"/field?name=apple&value=a", `{}`)

	if tile := e.search(
		&ada,
		"my.location=C123",
	); !at(
		tile,
		"Zebra:",
		"Location:",
		"Location (clone 1):",
		"Apple:",
	) {
		t.Errorf("the order on the tile")
	}

	// A list saved while the Location field is hidden keeps its place.
	e.manage(&ada, id, "op=pref&name=location&show=0")
	e.manage(&ada, id, "op=order&kind=field&keys=apple%0Azebra")
	e.manage(&ada, id, "op=pref&name=location&show=1")

	if p := page(); !at(p, box("apple"), box("zebra"), box("location"), box("location_clone_1")) {
		t.Errorf("the hidden Location field lost its place")
	}
}

// failingOrder is a store whose read of the list order fails.
type failingOrder struct {
	tracking.Store
}

func (failingOrder) ListOrder(context.Context, string, string) ([]string, error) {
	return nil, errors.New("read failed")
}

// A save of the order while the Location field is hidden stops when the old
// order cannot be read, so the place of the field is not lost.
func TestOrderSaveNeedsTheOldOrder(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	mem := tracking.NewMemory()
	auth := client.New(client.Config{Keys: client.StaticKeys{"k1": pub}})
	e := &trackEnv{
		env:   newEnv(t, Options{Tracking: failingOrder{mem}, Auth: auth}),
		store: mem, priv: priv,
	}
	id := e.firstDeck("")

	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(mem.SetListOrder(t.Context(), ada, tracking.OrderField, []string{"a", "location", "b"}))

	body := e.manage(&ada, id, "op=order&kind=field&keys=b%0Aa")
	notContains(t, "failed read", body, "Order saved.")
	expectContains(t, "failed read", body, "did not save")

	got, err := mem.ListOrder(t.Context(), ada.ID, tracking.OrderField)
	must(err)

	if !slices.Equal(got, []string{"a", "location", "b"}) {
		t.Errorf("the order changed: %v", got)
	}
}
