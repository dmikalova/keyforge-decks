package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

func hash64() string {
	return strings.ReplaceAll(uuid.NewString()+uuid.NewString(), "-", "")[:64]
}

type copiesAnswer struct {
	Copies []struct {
		CopyID  string  `json:"copyId"`
		Hash    *string `json:"hash"`
		DeckID  *string `json:"deckId"`
		Slot    *string `json:"slot"`
		Status  string  `json:"status"`
		Clone   bool    `json:"clone"`
		History []struct {
			At     int64   `json:"at"`
			Slot   *string `json:"slot"`
			Status string  `json:"status"`
		} `json:"history"`
	} `json:"copies"`
}

func TestAmasserHashAPI(t *testing.T) {
	e := newTrackEnv(t)
	h, deck := hash64(), uuid.NewString()
	path := "/api/amasser/hashes/" + h

	if code, body := e.ext(ada, http.MethodGet, path, ""); code != http.StatusNotFound {
		t.Fatalf("unknown hash: %d %s", code, body)
	}

	put := `{"hash":"` + h + `","deckId":"` + deck + `","status":"owned"}`
	if code, body := e.ext(
		ada,
		http.MethodPut,
		"/api/amasser/copies/"+h,
		put,
	); code != http.StatusNoContent {
		t.Fatalf("put copy: %d %s", code, body)
	}

	code, body := e.ext(ada, http.MethodGet, path, "")
	if code != http.StatusOK || strings.TrimSpace(body) != `{"deckId":"`+deck+`"}` {
		t.Errorf("get: %d %s", code, body)
	}

	// The hash answers for the person with the copy only.
	if code, _ := e.ext(bob, http.MethodGet, path, ""); code != http.StatusNotFound {
		t.Errorf("bob: %d", code)
	}

	// There is no shared write of a hash.
	if code, _ := e.ext(
		ada,
		http.MethodPut,
		path,
		`{"deckId":"`+deck+`"}`,
	); code != http.StatusMethodNotAllowed {
		t.Errorf("put hash: %d", code)
	}

	for name, target := range map[string]string{
		"a bad hash":         "/api/amasser/hashes/ABC",
		"an upper case hash": "/api/amasser/hashes/" + strings.ToUpper(h),
	} {
		if code, _ := e.ext(ada, http.MethodGet, target, ""); code != http.StatusBadRequest {
			t.Errorf("%s: %d", name, code)
		}
	}

	// A reader who is not signed in gets nothing.
	if w := e.as(nil, http.MethodGet, path, ""); w.Code != http.StatusUnauthorized {
		t.Errorf("signed out: %d", w.Code)
	}
}

func TestAmasserCopiesAPI(t *testing.T) {
	e := newTrackEnv(t)
	id, deck := hash64(), uuid.NewString()
	path := "/api/amasser/copies/" + id
	put := `{"copyId":"` + id + `","hash":"` + id + `","deckId":"` + deck +
		`","slot":"B100","status":"owned","clone":false,` +
		`"history":[{"at":1000,"slot":"B100","status":"pending"}]}`

	if code, body := e.ext(ada, http.MethodPut, path, put); code != http.StatusNoContent {
		t.Fatalf("put: %d %s", code, body)
	}

	refile := `{"hash":"` + id + `","deckId":"` + deck + `","slot":"C200","status":"owned",` +
		`"history":[{"at":1000,"slot":"B100","status":"pending"},{"at":2000,"slot":"C200","status":"owned"}]}`
	if code, body := e.ext(ada, http.MethodPut, path, refile); code != http.StatusNoContent {
		t.Fatalf("refile: %d %s", code, body)
	}

	code, body := e.ext(ada, http.MethodGet, "/api/amasser/copies", "")

	var got copiesAnswer
	if err := json.Unmarshal([]byte(body), &got); err != nil || code != http.StatusOK ||
		len(got.Copies) != 1 {
		t.Fatalf("get: %d %s", code, body)
	}

	c := got.Copies[0]
	if c.CopyID != id || c.Slot == nil || *c.Slot != "C200" || len(c.History) != 2 ||
		c.History[1].At != 2000 || c.Clone || c.DeckID == nil || *c.DeckID != deck {
		t.Errorf("copy = %+v", c)
	}

	// A clone has no deck, hash or slot yet: those are null, and the history is a list.
	cl := hash64()
	if code, body := e.ext(ada, http.MethodPut, "/api/amasser/copies/"+cl,
		`{"status":"clone","clone":true}`); code != http.StatusNoContent {
		t.Fatalf("clone: %d %s", code, body)
	}

	_, body = e.ext(ada, http.MethodGet, "/api/amasser/copies", "")
	if !strings.Contains(
		body,
		`"hash":null,"deckId":null,"slot":null,"status":"clone","clone":true,"history":[]`,
	) {
		t.Errorf("clone body = %s", body)
	}

	// Bob sees nothing of Ada, cannot delete her copy, and his write is his own.
	if _, body := e.ext(
		bob,
		http.MethodGet,
		"/api/amasser/copies",
		"",
	); strings.TrimSpace(
		body,
	) != `{"copies":[],"next":null}` {
		t.Errorf("bob sees %s", body)
	}

	if code, _ := e.ext(bob, http.MethodDelete, path, ""); code != http.StatusNoContent {
		t.Errorf("bob delete: %d", code)
	}

	if code, _ := e.ext(
		bob,
		http.MethodPut,
		path,
		`{"slot":"A1","status":"pending"}`,
	); code != http.StatusNoContent {
		t.Errorf("bob put: %d", code)
	}

	_, body = e.ext(ada, http.MethodGet, "/api/amasser/copies", "")
	if !strings.Contains(body, `"slot":"C200"`) || strings.Contains(body, `"slot":"A1"`) {
		t.Errorf("ada after bob = %s", body)
	}

	// A delete is idempotent.
	for range 2 {
		if code, _ := e.ext(ada, http.MethodDelete, path, ""); code != http.StatusNoContent {
			t.Errorf("delete: %d", code)
		}
	}

	_, body = e.ext(ada, http.MethodGet, "/api/amasser/copies", "")
	if strings.Contains(body, id) {
		t.Errorf("the copy is still there: %s", body)
	}
}

func TestAmasserCopiesRefuse(t *testing.T) {
	e := newTrackEnv(t)
	id := hash64()
	path := "/api/amasser/copies/" + id

	for name, c := range map[string]struct{ path, body string }{
		"a bad status":      {path, `{"status":"filed"}`},
		"a bad deck":        {path, `{"status":"owned","deckId":"x"}`},
		"another copy ID":   {path, `{"copyId":"` + hash64() + `","status":"owned"}`},
		"a bad copy ID":     {"/api/amasser/copies/nope", `{"status":"owned"}`},
		"a long slot":       {path, `{"status":"owned","slot":"` + strings.Repeat("x", 33) + `"}`},
		"a bad hash":        {path, `{"status":"owned","hash":"ABC"}`},
		"a bad history row": {path, `{"status":"owned","history":[{"at":1,"status":"x"}]}`},
		"bad JSON":          {path, `[`},
	} {
		if code, _ := e.ext(ada, http.MethodPut, c.path, c.body); code != http.StatusBadRequest {
			t.Errorf("%s: %d", name, code)
		}
	}

	// A longer history than the store keeps is not refused: the newest rows stay.
	rows := strings.Repeat(
		`{"at":1,"status":"owned"},`,
		700,
	) + `{"at":9,"slot":"Z1","status":"owned"}`
	big := `{"status":"owned","history":[` + rows + `]}`

	if code, body := e.ext(ada, http.MethodPut, path, big); code != http.StatusNoContent {
		t.Errorf("many rows: %d %s", code, body)
	}

	// An upper case deck copy ID is refused with a 400.
	up := "/api/amasser/copies/deck:" + strings.ToUpper(uuid.NewString())
	if code, _ := e.ext(
		ada,
		http.MethodPut,
		up,
		`{"status":"owned"}`,
	); code != http.StatusBadRequest {
		t.Errorf("upper case copy ID: %d", code)
	}

	if code, _ := e.ext(ada, http.MethodDelete, up, ""); code != http.StatusBadRequest {
		t.Errorf("upper case delete: %d", code)
	}

	if code, _ := e.ext(
		ada,
		http.MethodDelete,
		"/api/amasser/copies/nope",
		"",
	); code != http.StatusBadRequest {
		t.Errorf("delete a bad ID: %d", code)
	}

	// No token, no copies: the routes need the extension token of a person.
	for m, target := range map[string]string{
		http.MethodGet: "/api/amasser/copies", http.MethodPut: path, http.MethodDelete: path,
	} {
		if w := e.as(nil, m, target, `{"status":"owned"}`); w.Code != http.StatusUnauthorized {
			t.Errorf("signed out %s: %d", m, w.Code)
		}
	}

	// The routes have no CORS.
	w := e.as(nil, http.MethodGet, "/api/amasser/copies", "", "Origin", "https://evil.example")
	if w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("CORS header: %v", w.Header())
	}

}

func TestAmasserCopiesInExport(t *testing.T) {
	e := newDataEnv(t, true)
	e.fill()

	id := hash64()
	if err := e.store.SetCopy(t.Context(), ada, tracking.Copy{
		ID: id, Hash: id, Slot: "B100", Status: "owned",
		History: []tracking.CopyRow{{At: 5, Slot: "B100", Status: "owned"}},
	}); err != nil {
		t.Fatal(err)
	}

	w := e.call(
		http.MethodGet,
		"/internal/users/"+ada.ID+"/export",
		loginRun,
		"https://decks.keyforge.cards",
	)
	if w.Code != http.StatusOK ||
		!bytes.Contains(w.Body.Bytes(), []byte(`"copies":[{"copy_id":"`+id+`"`)) {
		t.Errorf("export: %d %s", w.Code, w.Body)
	}
}

func TestAmasserCopiesPaging(t *testing.T) {
	e := newTrackEnv(t)

	var ids []string

	for range 7 {
		id := hash64()
		ids = append(ids, id)

		if code, body := e.ext(ada, http.MethodPut, "/api/amasser/copies/"+id,
			`{"status":"pending"}`); code != http.StatusNoContent {
			t.Fatalf("put: %d %s", code, body)
		}
	}

	slices.Sort(ids)

	var (
		got   []string
		after string
	)

	for range 10 {
		target := "/api/amasser/copies?limit=3"
		if after != "" {
			target += "&after=" + after
		}

		code, body := e.ext(ada, http.MethodGet, target, "")

		var page struct {
			Copies []struct {
				CopyID string `json:"copyId"`
			} `json:"copies"`
			Next *string `json:"next"`
		}
		if err := json.Unmarshal([]byte(body), &page); err != nil || code != http.StatusOK {
			t.Fatalf("page: %d %s", code, body)
		}

		for _, c := range page.Copies {
			got = append(got, c.CopyID)
		}

		if page.Next == nil {
			break
		}

		after = *page.Next
	}

	if !slices.Equal(got, ids) {
		t.Errorf("pages = %v, want %v", got, ids)
	}

	for _, q := range []string{"?limit=0", "?limit=x", "?after=nope"} {
		if code, _ := e.ext(
			ada,
			http.MethodGet,
			"/api/amasser/copies"+q,
			"",
		); code != http.StatusBadRequest {
			t.Errorf("%s: %d", q, code)
		}
	}

	// A big limit is a page of at most 500, and the reads have a limit.
	limited := false

	for range readBurst + 5 {
		if code, _ := e.ext(
			ada,
			http.MethodGet,
			"/api/amasser/copies?limit=9999",
			"",
		); code == http.StatusTooManyRequests {
			limited = true
		}
	}

	if !limited {
		t.Error("the reads of the copies have no limit")
	}
}

// TestAmasserTakenAPI checks that the copy writes keep the taken slots, and
// that the routes answer the extension token of the person only.
func TestAmasserTakenAPI(t *testing.T) {
	e := newTrackEnv(t)

	put := func(p tracking.Person, id, body string) {
		t.Helper()

		if code, out := e.ext(
			p,
			http.MethodPut,
			"/api/amasser/copies/"+id,
			body,
		); code != http.StatusNoContent {
			t.Fatalf("put: %d %s", code, out)
		}
	}
	taken := func(p tracking.Person) string {
		t.Helper()

		code, body := e.ext(p, http.MethodGet, "/api/amasser/taken", "")
		if code != http.StatusOK {
			t.Fatalf("taken: %d %s", code, body)
		}

		return strings.TrimSpace(body)
	}

	if got := taken(ada); got != `{"boxes":{}}` {
		t.Errorf("a new person: %s", got)
	}

	ids := []string{hash64(), hash64(), hash64()}
	for i, pos := range []int{0, 1, 3} {
		put(
			ada,
			ids[i],
			`{"deckId":"`+uuid.NewString()+`","slot":"A1","status":"owned","box":"A1","pos":`+strconv.Itoa(
				pos,
			)+`}`,
		)
	}

	if got := taken(ada); got != `{"boxes":{"A1":[[0,1],[3,3]]}}` {
		t.Errorf("after the puts: %s", got)
	}

	// A trade: the copy at position 1 leaves, and the gap opens.
	if code, out := e.ext(
		ada,
		http.MethodDelete,
		"/api/amasser/copies/"+ids[1],
		"",
	); code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", code, out)
	}

	if got := taken(ada); got != `{"boxes":{"A1":[[0,0],[3,3]]}}` {
		t.Errorf("after the delete: %s", got)
	}

	// Another person has their own boxes.
	put(bob, hash64(), `{"slot":"A1-9","status":"owned","box":"A1","pos":9}`)

	if got := taken(bob); got != `{"boxes":{"A1":[[9,9]]}}` {
		t.Errorf("bob: %s", got)
	}

	// The box and the position come together.
	for _, bad := range []string{
		`{"slot":"A1-1","status":"owned","box":"A1"}`,
		`{"slot":"A1-1","status":"owned","pos":1}`,
		`{"slot":"A1-1","status":"owned","box":"A1","pos":-1}`,
	} {
		if code, _ := e.ext(
			ada,
			http.MethodPut,
			"/api/amasser/copies/"+hash64(),
			bad,
		); code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", bad, code)
		}
	}

	// The copies give the box and the position back.
	code, body := e.ext(ada, http.MethodGet, "/api/amasser/copies", "")
	if code != http.StatusOK || !strings.Contains(body, `"box":"A1","pos":3`) {
		t.Errorf("copies: %d %s", code, body)
	}

	// A rebuild gives the same boxes.
	code, body = e.ext(ada, http.MethodPost, "/api/amasser/taken/rebuild", "")
	if code != http.StatusOK || strings.TrimSpace(body) != `{"boxes":{"A1":[[0,0],[3,3]]}}` {
		t.Errorf("rebuild: %d %s", code, body)
	}

	// No token, no boxes, and no CORS.
	for m, target := range map[string]string{
		http.MethodGet: "/api/amasser/taken", http.MethodPost: "/api/amasser/taken/rebuild",
	} {
		if w := e.as(nil, m, target, ""); w.Code != http.StatusUnauthorized {
			t.Errorf("signed out %s: %d", m, w.Code)
		}
	}

	w := e.as(nil, http.MethodGet, "/api/amasser/taken", "", "Origin", "https://evil.example")
	if w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("CORS header: %v", w.Header())
	}
}
