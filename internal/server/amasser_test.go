package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

// ext sends a request of the Amasser extension: an access token in the
// Authorization header, an extension origin, and no cookie.
func (e *trackEnv) ext(p tracking.Person, method, target, body string) (int, string) {
	e.t.Helper()

	w := e.as(nil, method, target, body,
		"Authorization", "Bearer "+e.token(p),
		"Origin", "chrome-extension://abcdefghijklmnop",
		"Content-Type", "application/json")

	return w.Code, w.Body.String()
}

func TestAmasserSettingsAPI(t *testing.T) {
	e := newTrackEnv(t)

	if code, body := e.ext(
		ada,
		http.MethodGet,
		"/api/amasser/settings",
		"",
	); code != http.StatusOK ||
		strings.TrimSpace(body) != `{"settings":null}` {
		t.Fatalf("no settings: %d %s", code, body)
	}

	put := `{"settings":{"auto":true,"updatedAt":7}}`
	if code, body := e.ext(
		ada,
		http.MethodPut,
		"/api/amasser/settings",
		put,
	); code != http.StatusNoContent {
		t.Fatalf("put: %d %s", code, body)
	}

	code, body := e.ext(ada, http.MethodGet, "/api/amasser/settings", "")

	var got struct {
		Settings struct {
			Auto      bool `json:"auto"`
			UpdatedAt int  `json:"updatedAt"`
		} `json:"settings"`
	}
	if err := json.Unmarshal([]byte(body), &got); code != http.StatusOK || err != nil ||
		!got.Settings.Auto || got.Settings.UpdatedAt != 7 {
		t.Fatalf("get: %d %s", code, body)
	}

	if code, _ := e.ext(bob, http.MethodGet, "/api/amasser/settings", ""); code != http.StatusOK {
		t.Fatalf("bob: %d", code)
	}

	if code, _ := e.ext(
		ada,
		http.MethodPut,
		"/api/amasser/settings",
		`{"settings":[1]}`,
	); code != http.StatusBadRequest {
		t.Errorf("not an object: %d", code)
	}

	if code, _ := e.ext(
		ada,
		http.MethodPut,
		"/api/amasser/settings",
		`{`,
	); code != http.StatusBadRequest {
		t.Errorf("bad JSON: %d", code)
	}

	big := `{"settings":{"a":"` + strings.Repeat("x", tracking.MaxSettings+2<<10) + `"}}`
	if code, _ := e.ext(
		ada,
		http.MethodPut,
		"/api/amasser/settings",
		big,
	); code != http.StatusRequestEntityTooLarge {
		t.Errorf("large: %d", code)
	}
}

func TestAmasserAPIAuth(t *testing.T) {
	e := newTrackEnv(t)

	if w := e.as(nil, http.MethodGet, "/api/amasser/notes", ""); w.Code != http.StatusUnauthorized {
		t.Errorf("signed out: %d", w.Code)
	}

	// A cookie from another site is a forged write.
	w := e.as(&ada, http.MethodPost, "/api/amasser/mine", `{"ids":[]}`,
		"Origin", "https://evil.example", "Sec-Fetch-Site", "cross-site")
	if w.Code != http.StatusForbidden {
		t.Errorf("cross-site cookie write: %d", w.Code)
	}

	if w := e.as(
		nil,
		http.MethodGet,
		"/api/amasser/notes",
		"",
		"Authorization",
		"Bearer junk",
	); w.Code != http.StatusUnauthorized {
		t.Errorf("bad token: %d", w.Code)
	}
}

func TestAmasserMarksAPI(t *testing.T) {
	e := newTrackEnv(t)

	if err := e.store.SetMine(t.Context(), ada, deckA, true); err != nil {
		t.Fatal(err)
	}

	if code, body := e.ext(
		ada,
		http.MethodPost,
		"/api/amasser/mine",
		`{"ids":["`+deckA+`","`+deckB+`"]}`,
	); code != http.StatusNoContent {
		t.Fatalf("mine: %d %s", code, body)
	}

	for _, id := range []string{deckA, deckB} {
		if d, _ := e.store.Deck(t.Context(), ada.ID, id); !d.Mine {
			t.Errorf("%s not mine", id)
		}
	}

	if code, body := e.ext(
		ada,
		http.MethodPost,
		"/api/amasser/unmine",
		`{"ids":["`+deckA+`","`+deckB+`"]}`,
	); code != http.StatusNoContent {
		t.Fatalf("unmine: %d %s", code, body)
	}

	// A delete from Master Vault removes the mark of the Mine button too.
	if d, _ := e.store.Deck(t.Context(), ada.ID, deckA); d.Mine {
		t.Error("unmine kept a site mark")
	}

	if d, _ := e.store.Deck(t.Context(), ada.ID, deckB); d.Mine {
		t.Error("unmine kept an Amasser mark")
	}

	if code, _ := e.ext(
		ada,
		http.MethodPost,
		"/api/amasser/mine",
		`{"ids":["x"]}`,
	); code != http.StatusBadRequest {
		t.Errorf("bad ID: %d", code)
	}

	ids := make([]string, maxSyncIDs+1)
	for i := range ids {
		ids[i] = `"` + deckA + `"`
	}

	if code, _ := e.ext(
		ada,
		http.MethodPost,
		"/api/amasser/mine",
		`{"ids":[`+strings.Join(ids, ",")+`]}`,
	); code != http.StatusRequestEntityTooLarge {
		t.Errorf("too many IDs: %d", code)
	}
}

func TestAmasserNotesAPI(t *testing.T) {
	e := newTrackEnv(t)

	if code, body := e.ext(ada, http.MethodGet, "/api/amasser/notes", ""); code != http.StatusOK ||
		strings.TrimSpace(body) != `{"decks":[]}` {
		t.Fatalf("empty: %d %s", code, body)
	}

	set := `{"decks":[{"id":"` + deckA + `","note":"combo","tags":["Fast","x"]},{"id":"` + deckB + `","note":"","tags":["only"]}]}`
	if code, body := e.ext(
		ada,
		http.MethodPost,
		"/api/amasser/notes",
		set,
	); code != http.StatusNoContent {
		t.Fatalf("set: %d %s", code, body)
	}

	code, body := e.ext(ada, http.MethodGet, "/api/amasser/notes", "")
	want := `{"decks":[{"id":"` + deckA + `","note":"combo","tags":["fast","x"]},{"id":"` + deckB + `","note":"","tags":["only"]}]}`

	if code != http.StatusOK || strings.TrimSpace(body) != want {
		t.Fatalf("get: %d %s", code, body)
	}

	if code, body := e.ext(
		bob,
		http.MethodGet,
		"/api/amasser/notes",
		"",
	); strings.TrimSpace(
		body,
	) != `{"decks":[]}` {
		t.Errorf("bob sees: %d %s", code, body)
	}

	if code, _ := e.ext(
		ada,
		http.MethodPost,
		"/api/amasser/notes",
		`{"decks":[{"id":"`+deckA+`","tags":["a/b"]}]}`,
	); code != http.StatusBadRequest {
		t.Errorf("bad tag: %d", code)
	}
}

func TestAmasserWriteLimit(t *testing.T) {
	e := newTrackEnv(t)

	code := 0
	for range writeBurst + 1 {
		code, _ = e.ext(ada, http.MethodPost, "/api/amasser/mine", `{"ids":["`+deckA+`"]}`)
	}

	if code != http.StatusTooManyRequests {
		t.Errorf("over the limit: %d", code)
	}
}
