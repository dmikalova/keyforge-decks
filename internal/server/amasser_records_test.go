package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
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
