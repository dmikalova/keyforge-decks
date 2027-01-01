package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

// decks returns the IDs of n decks of the index.
func (e *trackEnv) decks(n int) []string {
	e.t.Helper()

	res, err := e.x.Search(context.Background(), "", 0, n)
	if err != nil || len(res.Decks) < n {
		e.t.Fatalf("search: %v", err)
	}

	out := make([]string, 0, n)
	for _, d := range res.Decks {
		out = append(out, d.ID)
	}

	return out
}

func (e *trackEnv) locations(p tracking.Person, deck string) map[string]string {
	e.t.Helper()

	got, err := e.store.Locations(context.Background(), p.ID, []string{deck})
	if err != nil {
		e.t.Fatal(err)
	}

	out := map[string]string{}
	for _, l := range got[deck] {
		out[l.Key] = l.Text
	}

	return out
}

// The taken routes are deprecated: they answer an empty list for the token of
// the person, write nothing, and the copy still takes a box and a position.
func TestAmasserTakenDeprecated(t *testing.T) {
	e := newTrackEnv(t)

	put := func(id, body string) int {
		code, _ := e.ext(ada, http.MethodPut, "/api/amasser/copies/"+id, body)

		return code
	}

	deck := uuid.NewString()
	if code := put(
		hash64(),
		`{"deckId":"`+deck+`","slot":"A1-1","status":"owned","box":"A1","pos":1}`,
	); code != http.StatusNoContent {
		t.Errorf("a copy with a box: %d", code)
	}

	// The box and the position still come together, or the copy is refused.
	if code := put(
		hash64(),
		`{"slot":"A1-1","status":"owned","box":"A1"}`,
	); code != http.StatusBadRequest {
		t.Errorf("a box alone: %d", code)
	}

	for _, r := range []struct{ method, target string }{
		{http.MethodGet, "/api/amasser/taken"}, {http.MethodPost, "/api/amasser/taken/rebuild"},
	} {
		code, body := e.ext(ada, r.method, r.target, "")
		if code != http.StatusOK || strings.TrimSpace(body) != `{"boxes":{}}` {
			t.Errorf("%s: %d %s", r.target, code, body)
		}

		if w := e.as(nil, r.method, r.target, ""); w.Code != http.StatusUnauthorized {
			t.Errorf("signed out %s: %d", r.target, w.Code)
		}
	}

	w := e.as(nil, http.MethodGet, "/api/amasser/taken", "", "Origin", "https://evil.example")
	if w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("CORS header: %v", w.Header())
	}

	// The copies no longer return a box and a position.
	if _, body := e.ext(
		ada,
		http.MethodGet,
		"/api/amasser/copies",
		"",
	); strings.Contains(
		body,
		`"box"`,
	) {
		t.Errorf("copies: %s", body)
	}
}

// A saved slot is the location text of the deck; a clone has its own text.
func TestAmasserCopyWritesTheLocation(t *testing.T) {
	e := newTrackEnv(t)
	deck := e.decks(1)[0]
	main, clone := hash64(), hash64()

	put := func(id, body string) {
		t.Helper()

		if code, out := e.ext(
			ada,
			http.MethodPut,
			"/api/amasser/copies/"+id,
			body,
		); code != http.StatusNoContent {
			t.Fatalf("put: %d %s", code, out)
		}
	}

	put(main, `{"deckId":"`+deck+`","slot":"C123","status":"owned"}`)
	put(clone, `{"deckId":"`+deck+`","slot":"D1","status":"clone","clone":true}`)

	got := e.locations(ada, deck)
	if got["location"] != "C123" || got["location_clone_1"] != "D1" || len(got) != 2 {
		t.Fatalf("texts = %v", got)
	}

	// A text that the person edited stays while the copy is saved as it was.
	if err := e.store.SetLocationText(
		context.Background(),
		ada,
		deck,
		"location",
		"Shelf 2",
	); err != nil {
		t.Fatal(err)
	}

	put(
		main,
		`{"deckId":"`+deck+`","slot":"C123","status":"owned","history":[{"at":5,"slot":"C123","status":"owned"}]}`,
	)

	if got := e.locations(ada, deck); got["location"] != "Shelf 2" {
		t.Errorf("the copy saved again: %v", got)
	}

	// A new slot is a new text, and the clone keeps its ordinal.
	put(main, `{"deckId":"`+deck+`","slot":"C124","status":"owned"}`)
	put(clone, `{"deckId":"`+deck+`","slot":"D2","status":"clone","clone":true}`)

	got = e.locations(ada, deck)
	if got["location"] != "C124" || got["location_clone_1"] != "D2" || len(got) != 2 {
		t.Errorf("after the move: %v", got)
	}

	// Another person has no text.
	if got := e.locations(bob, deck); got["location"] != "" || len(got) != 1 {
		t.Errorf("bob: %v", got)
	}

	// A delete removes the text that is still the slot, and keeps an edited one.
	if err := e.store.SetLocationText(
		context.Background(),
		ada,
		deck,
		"location",
		"Shelf 3",
	); err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{main, clone} {
		if code, out := e.ext(
			ada,
			http.MethodDelete,
			"/api/amasser/copies/"+id,
			"",
		); code != http.StatusNoContent {
			t.Fatalf("delete: %d %s", code, out)
		}
	}

	if got := e.locations(ada, deck); got["location"] != "Shelf 3" || len(got) != 1 {
		t.Errorf("after the deletes: %v", got)
	}

	// A cleared slot removes the text too.
	put(main, `{"deckId":"`+deck+`","slot":"C200","status":"owned"}`)
	put(main, `{"deckId":"`+deck+`","status":"owned"}`)

	if got := e.locations(ada, deck); got["location"] != "" {
		t.Errorf("a cleared slot keeps its text: %v", got)
	}

	// ...but not a text that the person edited.
	put(main, `{"deckId":"`+deck+`","slot":"C201","status":"owned"}`)

	if err := e.store.SetLocationText(
		context.Background(),
		ada,
		deck,
		"location",
		"Shelf 4",
	); err != nil {
		t.Fatal(err)
	}

	put(main, `{"deckId":"`+deck+`","status":"owned"}`)

	if got := e.locations(ada, deck); got["location"] != "Shelf 4" {
		t.Errorf("a cleared slot removed an edited text: %v", got)
	}
}

type locResult struct {
	Results []struct {
		DeckID string `json:"deckId"`
		Clone  int    `json:"clone"`
		Result string `json:"result"`
	} `json:"results"`
}

func TestAmasserWriteLocations(t *testing.T) {
	e := newTrackEnv(t)
	ids := e.decks(3)
	claimed, other := ids[0], ids[1]

	if err := e.store.SetMine(context.Background(), ada, claimed, true); err != nil {
		t.Fatal(err)
	}

	write := func(p tracking.Person, body string) (int, locResult) {
		t.Helper()

		code, out := e.ext(p, http.MethodPut, "/api/amasser/locations", body)

		var res locResult
		_ = json.Unmarshal([]byte(out), &res)

		return code, res
	}

	code, res := write(ada, `{"items":[
		{"deckId":"`+claimed+`","location":"B5"},
		{"deckId":"`+claimed+`","location":"D9","clone":2},
		{"deckId":"`+other+`","location":"A1"},
		{"deckId":"`+uuid.NewString()+`","location":"A1"},
		{"deckId":"not-an-id","location":"A1"},
		{"deckId":"`+claimed+`","location":"`+strings.Repeat("x", 40)+`"},
		{"deckId":"`+claimed+`","location":"x","clone":99}]}`)
	if code != http.StatusOK || len(res.Results) != 7 {
		t.Fatalf("write: %d %+v", code, res)
	}

	for i, want := range []string{"ok", "ok", "unknown", "unknown", "invalid", "invalid", "invalid"} {
		if res.Results[i].Result != want {
			t.Errorf("item %d = %s, want %s", i, res.Results[i].Result, want)
		}
	}

	if res.Results[1].Clone != 2 {
		t.Errorf("the clone is not in the answer: %+v", res.Results[1])
	}

	if got := e.locations(
		ada,
		claimed,
	); got["location"] != "B5" ||
		got["location_clone_2"] != "D9" {
		t.Errorf("texts = %v", got)
	}

	if got := e.locations(ada, other); got["location"] != "" {
		t.Errorf("an unclaimed deck got a text: %v", got)
	}

	// The clone field is searchable by its name, and the text is editable.
	expectContains(t, "search", e.search(&ada, "my.location_clone_2=D9"), "<strong>1</strong> deck")

	// An empty text clears it.
	_, res = write(ada, `{"items":[{"deckId":"`+claimed+`","location":""}]}`)
	if res.Results[0].Result != "ok" {
		t.Errorf("clear: %+v", res)
	}

	if got := e.locations(ada, claimed); got["location"] != "" {
		t.Errorf("after the clear: %v", got)
	}

	// Another person cannot write on the deck of ada, or read it.
	_, res = write(bob, `{"items":[{"deckId":"`+claimed+`","location":"Z9"}]}`)
	if res.Results[0].Result != "unknown" {
		t.Errorf("bob: %+v", res)
	}

	// Too many items, no items, a bad body and no token.
	var many []string
	for range 201 {
		many = append(many, `{"deckId":"`+claimed+`","location":"A1"}`)
	}

	for _, bad := range []string{`{"items":[` + strings.Join(many, ",") + `]}`, `{"items":[]}`, `{`} {
		if code, _ := write(ada, bad); code != http.StatusBadRequest {
			t.Errorf("%.30s: %d, want 400", bad, code)
		}
	}

	if w := e.as(
		nil,
		http.MethodPut,
		"/api/amasser/locations",
		`{"items":[]}`,
	); w.Code != http.StatusUnauthorized {
		t.Errorf("signed out: %d", w.Code)
	}

	if w := e.as(
		nil,
		http.MethodPut,
		"/api/amasser/locations",
		`{"items":[]}`,
		"Origin",
		"https://evil.example",
	); w.Header().
		Get("Access-Control-Allow-Origin") !=
		"" {
		t.Errorf("CORS header: %v", w.Header())
	}
}

func TestAmasserLocationsPage(t *testing.T) {
	e := newTrackEnv(t)
	ids := e.decks(3)

	for i, d := range ids {
		if err := e.store.SetLocationText(
			context.Background(),
			ada,
			d,
			"location",
			"A"+string(rune('1'+i)),
		); err != nil {
			t.Fatal(err)
		}
	}

	// A clone text for the first deck in sorted order.
	first := ids[0]
	for _, d := range ids {
		if d < first {
			first = d
		}
	}

	if _, err := e.store.WriteLocations(context.Background(), ada, nil, nil); err != nil {
		t.Fatal(err)
	}

	if err := e.store.SetMine(context.Background(), ada, first, true); err != nil {
		t.Fatal(err)
	}

	if code, out := e.ext(
		ada,
		http.MethodPut,
		"/api/amasser/locations",
		`{"items":[{"deckId":"`+first+`","location":"Q1","clone":1}]}`,
	); code != http.StatusOK {
		t.Fatalf("write: %d %s", code, out)
	}

	type page struct {
		Items []struct {
			DeckID   string `json:"deckId"`
			Location string `json:"location"`
			Clones   []struct {
				Clone    int    `json:"clone"`
				Location string `json:"location"`
			} `json:"clones"`
		} `json:"items"`
		Next *string `json:"next"`
	}

	get := func(p tracking.Person, q string) (int, page) {
		t.Helper()

		code, out := e.ext(p, http.MethodGet, "/api/amasser/locations"+q, "")

		var pg page
		_ = json.Unmarshal([]byte(out), &pg)

		return code, pg
	}

	code, p1 := get(ada, "?limit=2")
	if code != http.StatusOK || len(p1.Items) != 2 || p1.Next == nil ||
		*p1.Next != p1.Items[1].DeckID {
		t.Fatalf("page 1: %d %+v", code, p1)
	}

	if p1.Items[0].DeckID != first || len(p1.Items[0].Clones) != 1 ||
		p1.Items[0].Clones[0].Location != "Q1" || p1.Items[0].Clones[0].Clone != 1 {
		t.Errorf("the clone text: %+v", p1.Items[0])
	}

	code, p2 := get(ada, "?limit=2&after="+*p1.Next)
	if code != http.StatusOK || len(p2.Items) != 1 || p2.Next != nil || p2.Items[0].Location == "" {
		t.Errorf("page 2: %d %+v", code, p2)
	}

	// A person sees their own texts only.
	if _, pb := get(bob, ""); len(pb.Items) != 0 {
		t.Errorf("bob: %+v", pb)
	}

	for _, q := range []string{"?limit=0", "?limit=x", "?after=nope"} {
		if code, _ := get(ada, q); code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", q, code)
		}
	}

	if w := e.as(
		nil,
		http.MethodGet,
		"/api/amasser/locations",
		"",
	); w.Code != http.StatusUnauthorized {
		t.Errorf("signed out: %d", w.Code)
	}
}

// The extension polls the route until the deck is claimed: unknown writes
// nothing, the same text again is ok, and the route has its own limit.
func TestAmasserLocationsPoll(t *testing.T) {
	e := newTrackEnv(t)
	deck := e.decks(1)[0]
	body := `{"items":[{"deckId":"` + deck + `","location":"C1"}]}`

	result := func() (int, string) {
		code, out := e.ext(ada, http.MethodPut, "/api/amasser/locations", body)

		var res locResult
		_ = json.Unmarshal([]byte(out), &res)

		if len(res.Results) == 1 {
			return code, res.Results[0].Result
		}

		return code, ""
	}

	for range 3 {
		if code, r := result(); code != http.StatusOK || r != "unknown" {
			t.Fatalf("not claimed yet: %d %s", code, r)
		}
	}

	if got := e.locations(ada, deck); got["location"] != "" {
		t.Fatalf("a poll wrote: %v", got)
	}

	if err := e.store.SetMine(context.Background(), ada, deck, true); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		if code, r := result(); code != http.StatusOK || r != "ok" {
			t.Fatalf("claimed: %d %s", code, r)
		}
	}

	// The limit is its own: the writes of the copies still pass.
	limited := false

	for range locateBurst + 10 {
		if !e.srv.allowLocate(ada.ID) {
			limited = true

			break
		}
	}

	if !limited {
		t.Error("no limit on the location writes")
	}

	if code, _ := result(); code != http.StatusTooManyRequests {
		t.Errorf("over the limit: %d", code)
	}

	if !e.srv.allow(ada.ID) {
		t.Error("the polls used the write limit")
	}

}
