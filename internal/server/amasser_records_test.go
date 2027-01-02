package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
	"github.com/dmikalova/keyforge-decks/internal/web"
)

type scoreResults struct {
	Mode    string `json:"mode"`
	Results []struct {
		DeckID string `json:"deckId"`
		Result string `json:"result"`
		Wins   *int   `json:"wins"`
		Losses *int   `json:"losses"`
	} `json:"results"`
}

func (e *trackEnv) scores(p tracking.Person, items string) (int, scoreResults) {
	e.t.Helper()

	code, out := e.ext(p, http.MethodPut, "/api/amasser/scores", `{"items":[`+items+`]}`)

	var res scoreResults

	if code == http.StatusOK {
		if err := json.Unmarshal([]byte(out), &res); err != nil {
			e.t.Fatalf("scores: %s", out)
		}
	}

	return code, res
}

func scoreItem(deck string, wins, losses int) string {
	b, _ := json.Marshal(map[string]any{
		"deckId": deck, "source": "mv", "wins": wins, "losses": losses,
	})

	return string(b)
}

func (e *trackEnv) setSync(p tracking.Person, body string) int {
	e.t.Helper()

	code, _ := e.ext(p, http.MethodPut, "/api/amasser/sync", body)

	return code
}

func TestAmasserSyncSettings(t *testing.T) {
	e := newTrackEnv(t)

	code, out := e.ext(ada, http.MethodGet, "/api/amasser/sync", "")
	if code != http.StatusOK ||
		strings.TrimSpace(out) != `{"conflictMode":"keep","syncNotes":false}` {
		t.Fatalf("default: %d %s", code, out)
	}

	if code := e.setSync(ada, `{"conflictMode":"kfc"}`); code != http.StatusNoContent {
		t.Fatalf("put: %d", code)
	}

	_, out = e.ext(ada, http.MethodGet, "/api/amasser/sync", "")
	if strings.TrimSpace(out) != `{"conflictMode":"kfc","syncNotes":false}` {
		t.Errorf("after the put: %s", out)
	}

	// The notes switch is off until the person turns it on, and is its own key.
	if code := e.setSync(ada, `{"syncNotes":true}`); code != http.StatusNoContent {
		t.Fatalf("put notes: %d", code)
	}

	_, out = e.ext(ada, http.MethodGet, "/api/amasser/sync", "")
	if strings.TrimSpace(out) != `{"conflictMode":"kfc","syncNotes":true}` {
		t.Errorf("after the notes switch: %s", out)
	}

	for _, bad := range []string{`{"conflictMode":"newest"}`, `{"conflictMode":""}`, `{"syncNotes":"yes"}`, `nope`} {
		if code := e.setSync(ada, bad); code != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, code)
		}
	}

	_, out = e.ext(bob, http.MethodGet, "/api/amasser/sync", "")
	if strings.TrimSpace(out) != `{"conflictMode":"keep","syncNotes":false}` {
		t.Errorf("bob: %s", out)
	}

	// No token, no settings.
	if w := e.as(nil, http.MethodGet, "/api/amasser/sync", ""); w.Code == http.StatusOK {
		t.Errorf("signed out: %d", w.Code)
	}
}

// The contract of the extension: send what MV has, do what the answer says.
func TestAmasserScoresContract(t *testing.T) {
	e := newTrackEnv(t)
	deck := uuid.NewString()

	// Not claimed: unknown, nothing written.
	code, res := e.scores(ada, scoreItem(deck, 5, 3))
	if code != http.StatusOK || res.Mode != "keep" || res.Results[0].Result != "unknown" ||
		res.Results[0].DeckID != deck {
		t.Fatalf("before the claim: %d %+v", code, res)
	}

	// A deck that the index does not know is claimed too (and queued).
	if c := e.mine(ada, deck); c != http.StatusNoContent {
		t.Fatalf("mine: %d", c)
	}

	_, res = e.scores(ada, scoreItem(deck, 5, 3))
	if res.Results[0].Result != "ok" || res.Results[0].Wins != nil {
		t.Fatalf("first: %+v", res)
	}

	_, res = e.scores(ada, scoreItem(deck, 5, 3))
	if res.Results[0].Result != "same" {
		t.Errorf("again: %+v", res)
	}

	// keep: two numbers stay, and the answer has the numbers of kf.c.
	_, res = e.scores(ada, scoreItem(deck, 6, 3))

	if r := res.Results[0]; r.Result != "kept" || r.Wins == nil || *r.Wins != 5 || *r.Losses != 3 {
		t.Errorf("keep: %+v", res)
	}

	// kfc: push the numbers of kf.c to MV.
	if c := e.setSync(ada, `{"conflictMode":"kfc"}`); c != http.StatusNoContent {
		t.Fatalf("setSync: %d", c)
	}

	_, res = e.scores(ada, scoreItem(deck, 6, 3))

	if r := res.Results[0]; res.Mode != "kfc" || r.Result != "push" || *r.Wins != 5 ||
		*r.Losses != 3 {
		t.Errorf("kfc: %+v", res)
	}

	// mv: kf.c takes the numbers of MV.
	e.setSync(ada, `{"conflictMode":"mv"}`)

	_, res = e.scores(ada, scoreItem(deck, 6, 3))
	if res.Mode != "mv" || res.Results[0].Result != "ok" {
		t.Errorf("mv: %+v", res)
	}

	// The page of the records.
	code, out := e.ext(ada, http.MethodGet, "/api/amasser/scores", "")
	want := `{"items":[{"deckId":"` + deck + `","wins":6,"losses":3,"total":9,"source":"mv"}],"next":null}`

	if code != http.StatusOK || strings.TrimSpace(out) != want {
		t.Errorf("page: %d %s", code, out)
	}

	// A bad item does not stop the others; an empty or a long batch is a 400.
	_, res = e.scores(
		ada,
		scoreItem(deck, 7, 3)+`,{"deckId":"x","source":"mv","wins":1,"losses":1},`+
			`{"deckId":"`+deck+`","source":"kfo","wins":1,"losses":1}`,
	)

	if got := []string{
		res.Results[0].Result, res.Results[1].Result, res.Results[2].Result,
	}; strings.Join(got, " ") != "ok invalid invalid" {
		t.Errorf("mixed: %v", got)
	}

	if code, _ := e.scores(ada, ""); code != http.StatusBadRequest {
		t.Errorf("empty: %d", code)
	}

	many := strings.TrimSuffix(strings.Repeat(scoreItem(deck, 1, 1)+",", 201), ",")
	if code, _ := e.scores(ada, many); code != http.StatusBadRequest {
		t.Errorf("201 items: %d", code)
	}

	// The paging: limit 1 and a next.
	other := uuid.NewString()
	e.mine(ada, other)
	e.scores(ada, scoreItem(other, 1, 0))

	_, out = e.ext(ada, http.MethodGet, "/api/amasser/scores?limit=1", "")

	var page struct {
		Items []struct{ DeckID string } `json:"items"`
		Next  *string                   `json:"next"`
	}

	if err := json.Unmarshal(
		[]byte(out),
		&page,
	); err != nil || len(page.Items) != 1 ||
		page.Next == nil ||
		*page.Next != page.Items[0].DeckID {
		t.Fatalf("page 1: %s", out)
	}

	_, out = e.ext(ada, http.MethodGet, "/api/amasser/scores?limit=1&after="+*page.Next, "")
	if !strings.Contains(out, `"next":null`) || strings.Contains(out, *page.Next) {
		t.Errorf("page 2: %s", out)
	}

	if code, _ := e.ext(
		ada,
		http.MethodGet,
		"/api/amasser/scores?after=zz",
		"",
	); code != http.StatusBadRequest {
		t.Errorf("a bad after: %d", code)
	}

	// Bob has no record of the deck.
	if _, out := e.ext(
		bob,
		http.MethodGet,
		"/api/amasser/scores",
		"",
	); !strings.Contains(
		out,
		`"items":[]`,
	) {
		t.Errorf("bob: %s", out)
	}
}

// A poll with nothing to write takes no token of the write limit; a request
// that writes does, and is refused without one.
func TestAmasserScoresLimits(t *testing.T) {
	e := newTrackEnv(t)
	deck := uuid.NewString()

	e.mine(ada, deck)
	e.scores(ada, scoreItem(deck, 1, 1))
	e.setSync(ada, `{"conflictMode":"mv"}`)

	for e.srv.allow(ada.ID) {
	}

	// The same numbers, and an unknown deck: nothing to write.
	if code, res := e.scores(
		ada,
		scoreItem(deck, 1, 1)+","+scoreItem(uuid.NewString(), 1, 1),
	); code != 200 ||
		res.Results[0].Result != "same" ||
		res.Results[1].Result != "unknown" {
		t.Errorf("poll: %d %+v", code, res)
	}

	// A change: no token, no write.
	if code, _ := e.scores(ada, scoreItem(deck, 2, 1)); code != http.StatusTooManyRequests {
		t.Errorf("write without a token: %d", code)
	}

	_, out := e.ext(ada, http.MethodGet, "/api/amasser/scores", "")
	if !strings.Contains(out, `"wins":1,`) {
		t.Errorf("a refused write wrote: %s", out)
	}

	// Its own limit: over it the poll is refused too, and the write limit of
	// the person is not the one that answered.
	for e.srv.allowLocate(ada.ID) {
	}

	if code, _ := e.scores(ada, scoreItem(deck, 1, 1)); code != http.StatusTooManyRequests {
		t.Errorf("over the poll limit: %d", code)
	}
}

// A deck that another person claimed too is marked for each of them: the
// claim does not look at the others, and the Location, the record and the note
// are of the person.
func TestTwoPeopleClaimTheSameDeck(t *testing.T) {
	e := newTrackEnv(t)
	d := e.decks(1)[0]

	if code := e.mine(ada, d); code != http.StatusNoContent {
		t.Fatalf("ada: %d", code)
	}

	if code := e.mine(bob, d); code != http.StatusNoContent {
		t.Fatalf("bob: %d", code)
	}

	// The deck is in the search of each as mine.
	for _, p := range []tracking.Person{ada, bob} {

		expectContains(t, p.Name+" search", e.search(&p, "is:mine"), "<strong>1</strong> deck")
	}

	// Each writes a Location and a record of their own.
	for i, p := range []tracking.Person{ada, bob} {
		loc := `{"items":[{"deckId":"` + d + `","location":"` + []string{"A1", "B2"}[i] + `"}]}`

		if code, out := e.ext(p, http.MethodPut, "/api/amasser/locations", loc); code != 200 ||
			!strings.Contains(out, `"ok"`) {
			t.Fatalf("%s location: %d %s", p.Name, code, out)
		}

		if _, res := e.scores(p, scoreItem(d, i+1, 0)); res.Results[0].Result != "ok" {
			t.Fatalf("%s scores: %+v", p.Name, res)
		}
	}

	if got := e.locations(ada, d)["location"]; got != "A1" {
		t.Errorf("ada location %q", got)
	}

	if got := e.locations(bob, d)["location"]; got != "B2" {
		t.Errorf("bob location %q", got)
	}

	// One removes the claim: the other keeps theirs.
	if code, _ := e.ext(
		ada,
		http.MethodPost,
		"/api/amasser/unmine",
		`{"ids":["`+d+`"]}`,
	); code != http.StatusNoContent {
		t.Fatalf("unmine: %d", code)
	}

	bobPerson := bob
	expectContains(t, "bob still", e.search(&bobPerson, "is:mine"), "<strong>1</strong> deck")
}

type noteResults struct {
	Mode    string `json:"mode"`
	Results []struct {
		DeckID string  `json:"deckId"`
		Result string  `json:"result"`
		Note   *string `json:"note"`
	} `json:"results"`
}

func (e *trackEnv) mvNotes(p tracking.Person, items string) (int, string, noteResults) {
	e.t.Helper()

	code, out := e.ext(p, http.MethodPut, "/api/amasser/notes/mv", `{"items":[`+items+`]}`)

	var res noteResults
	if code == http.StatusOK {
		if err := json.Unmarshal([]byte(out), &res); err != nil {
			e.t.Fatalf("notes: %s", out)
		}
	}

	return code, out, res
}

func noteItem(deck, note string) string {
	b, _ := json.Marshal(map[string]string{"deckId": deck, "note": note})

	return string(b)
}

// The MV notes are opt-in. A note that MV gave is the note of kf.c, so the
// sync of the extension with Decks of KeyForge reads it from the route it
// already uses (GET /api/amasser/notes), tags untouched.
func TestAmasserMVNotes(t *testing.T) {
	e := newTrackEnv(t)
	deck := uuid.NewString()

	// Off by default: 403 notes_off, nothing written.
	e.mine(ada, deck)

	code, out, _ := e.mvNotes(ada, noteItem(deck, "from mv"))
	if code != http.StatusForbidden || !strings.Contains(out, "notes_off") {
		t.Fatalf("off: %d %s", code, out)
	}

	if _, out := e.ext(
		ada,
		http.MethodGet,
		"/api/amasser/notes",
		"",
	); strings.Contains(
		out,
		"from mv",
	) {
		t.Fatalf("a refused note was written: %s", out)
	}

	// Scores do not need the switch.
	if _, res := e.scores(ada, scoreItem(deck, 1, 0)); res.Results[0].Result != "ok" {
		t.Errorf("scores with the notes off: %+v", res)
	}

	// The tags of the person, from the route that the DoK sync writes.
	if c, _ := e.ext(ada, http.MethodPost, "/api/amasser/notes",
		`{"decks":[{"id":"`+deck+`","note":"","tags":["keeper"]}]}`); c != http.StatusNoContent {
		t.Fatalf("tags: %d", c)
	}

	e.setSync(ada, `{"syncNotes":true}`)

	code, _, res := e.mvNotes(ada, noteItem(deck, "from mv")+","+noteItem(uuid.NewString(), "x"))
	if code != http.StatusOK || res.Mode != "keep" || res.Results[0].Result != "ok" ||
		res.Results[1].Result != "unknown" {
		t.Fatalf("on: %d %+v", code, res)
	}

	// The route that the extension reads for the DoK sync has the note and
	// the tag.
	_, out = e.ext(ada, http.MethodGet, "/api/amasser/notes", "")
	if !strings.Contains(out, `"note":"from mv"`) || !strings.Contains(out, `"tags":["keeper"]`) {
		t.Errorf("GET notes: %s", out)
	}

	// keep: a different note stays, and the answer has the note of kf.c.
	_, _, res = e.mvNotes(ada, noteItem(deck, "changed on mv"))
	if r := res.Results[0]; r.Result != "kept" || r.Note == nil || *r.Note != "from mv" {
		t.Errorf("keep: %+v", res)
	}

	// kfc: push the note of kf.c to MV. mv: kf.c takes the note of MV.
	e.setSync(ada, `{"conflictMode":"kfc"}`)

	_, _, res = e.mvNotes(ada, noteItem(deck, "changed on mv"))
	if r := res.Results[0]; res.Mode != "kfc" || r.Result != "push" || *r.Note != "from mv" {
		t.Errorf("kfc: %+v", res)
	}

	e.setSync(ada, `{"conflictMode":"mv"}`)

	_, _, res = e.mvNotes(ada, noteItem(deck, "changed on mv"))
	if res.Results[0].Result != "ok" {
		t.Errorf("mv: %+v", res)
	}

	if _, out = e.ext(
		ada,
		http.MethodGet,
		"/api/amasser/notes",
		"",
	); !strings.Contains(
		out,
		`"note":"changed on mv"`,
	) ||
		!strings.Contains(out, `"tags":["keeper"]`) {
		t.Errorf("after mv: %s", out)
	}

	// Limits: an empty or a long batch, a long note, and bob's own setting.
	if code, _, _ := e.mvNotes(ada, ""); code != http.StatusBadRequest {
		t.Errorf("empty: %d", code)
	}

	if code, _, _ := e.mvNotes(bob, noteItem(deck, "x")); code != http.StatusForbidden {
		t.Errorf("bob: %d", code)
	}

	_, _, res = e.mvNotes(ada, noteItem(deck, strings.Repeat("x", tracking.MaxNote+1)))
	if res.Results[0].Result != "invalid" {
		t.Errorf("long: %+v", res)
	}

	// A write takes a token of the write limit; a poll with nothing to write does not.
	for e.srv.allow(ada.ID) {
	}

	if _, _, res = e.mvNotes(
		ada,
		noteItem(deck, "changed on mv"),
	); res.Results[0].Result != "same" {
		t.Errorf("poll: %+v", res)
	}

	if code, _, _ := e.mvNotes(
		ada,
		noteItem(deck, "new text"),
	); code != http.StatusTooManyRequests {
		t.Errorf("write without a token: %d", code)
	}
}

// A control character in a note is stripped on every route, and one note
// never fails the request: the batch of the DoK sync stores the good notes.
func TestNoteWithControlCharacters(t *testing.T) {
	e := newTrackEnv(t)
	d1, d2 := e.firstDeck(""), uuid.NewString()

	e.mine(ada, d1, d2)
	e.setSync(ada, `{"syncNotes":true}`)

	code, out, res := e.mvNotes(ada, noteItem(d1, "a\x00b")+","+noteItem(d2, "fine"))
	if code != http.StatusOK || res.Results[0].Result != "ok" || res.Results[1].Result != "ok" {
		t.Fatalf("mv notes: %d %s", code, out)
	}

	if c, out := e.ext(ada, http.MethodPost, "/api/amasser/notes",
		`{"decks":[{"id":"`+d1+`","note":"x\u0000y\u000cz","tags":[]},`+
			`{"id":"`+d2+`","note":"good","tags":[]}]}`); c != http.StatusNoContent {
		t.Fatalf("POST notes: %d %s", c, out)
	}

	if d, _ := e.store.Deck(t.Context(), ada.ID, d1); d.Note != "xyz" {
		t.Errorf("the note is %q", d.Note)
	}

	if w := e.as(
		&ada,
		http.MethodPost,
		web.NoteURL(d1),
		"a\x00b\fc",
	); w.Code != http.StatusNoContent {
		t.Errorf("deck page note: %d %s", w.Code, w.Body)
	}

	if d, _ := e.store.Deck(t.Context(), ada.ID, d1); d.Note != "abc" {
		t.Errorf("the note is %q", d.Note)
	}
}
