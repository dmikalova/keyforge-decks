package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/dmikalova/login/idtoken/idtokentest"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
	"github.com/dmikalova/keyforge-decks/internal/web"
)

const (
	loginRun = "login-run@example.iam.gserviceaccount.com"
	otherRun = "keyforge-gallery-run@example.iam.gserviceaccount.com"
	deckA    = "00000000-0000-4000-8000-00000000d0a1"
	deckB    = "00000000-0000-4000-8000-00000000d0b1"
)

// dataEnv is an env with deck data in memory and a login service of the
// test that signs the ID tokens.
type dataEnv struct {
	*env

	store  *tracking.Memory
	issuer *idtokentest.Issuer
}

func newDataEnv(t *testing.T, trackingOn bool) *dataEnv {
	t.Helper()

	iss, err := idtokentest.New()
	if err != nil {
		t.Fatal(err)
	}

	v := AccountDataVerifier([]string{loginRun})
	v.Keys = iss.Keys()

	store := tracking.NewMemory()
	o := Options{AccountData: v}

	if trackingOn {
		o.Tracking = store
	}

	return &dataEnv{env: newEnv(t, o), store: store, issuer: iss}
}

// call sends a request with the ID token of a service account; "" sends
// none.
func (e *dataEnv) call(method, target, account, audience string) *httptest.ResponseRecorder {
	e.t.Helper()

	r := httptest.NewRequest(method, target, nil)
	r.Header.Set("X-Forwarded-For", "203.0.113.9")

	if account != "" {
		tok, err := e.issuer.Token(audience, account, time.Now())
		if err != nil {
			e.t.Fatal(err)
		}

		r.Header.Set("Authorization", "Bearer "+tok)
	}

	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)

	return w
}

// fill gives Ada and Bob deck data.
func (e *dataEnv) fill() {
	e.t.Helper()

	ctx := context.Background()

	for _, p := range []tracking.Person{ada, bob} {
		mustDo(e.t, e.store.SetMine(ctx, p, deckA, true))
		mustDo(e.t, e.store.SetNote(ctx, p, deckA, p.Name+" note"))
		mustDo(e.t, e.store.AddTag(ctx, p, deckB, "combo"))
		mustDo(e.t, e.store.SetShare(ctx, p, true))
	}
}

func mustDo(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// TestAccountDataAuth checks that only the login service gets through.
func TestAccountDataAuth(t *testing.T) {
	e := newDataEnv(t, true)
	e.fill()

	targets := []struct{ method, path string }{
		{http.MethodGet, "/internal/users/" + ada.ID + "/export"},
		{http.MethodDelete, "/internal/users/" + ada.ID},
	}

	for _, tg := range targets {
		cases := []struct {
			name, account, audience string
			want                    int
		}{
			{"no token", "", "", http.StatusUnauthorized},
			{"other audience", loginRun, "https://gallery.keyforge.cards", http.StatusUnauthorized},
			{"other account", otherRun, web.Origin, http.StatusForbidden},
		}

		for _, c := range cases {
			w := e.call(tg.method, tg.path, c.account, c.audience)
			if w.Code != c.want {
				t.Errorf("%s %s, %s: %d, want %d", tg.method, tg.path, c.name, w.Code, c.want)
			}
		}
	}

	if p, ok, _ := e.store.Profile(context.Background(), ada.ID); !ok || p.Decks != 1 {
		t.Fatalf("a refused call changed the data: %+v %v", p, ok)
	}

	if w := e.call(http.MethodDelete, "/internal/users/not-an-id", loginRun, web.Origin); w.Code !=
		http.StatusBadRequest {
		t.Errorf("a bad ID: %d", w.Code)
	}
}

// TestAccountDataExport checks that the export has all the data of one
// person and nothing of another.
func TestAccountDataExport(t *testing.T) {
	e := newDataEnv(t, true)
	e.fill()

	w := e.call(http.MethodGet, "/internal/users/"+ada.ID+"/export", loginRun, web.Origin)
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("export: %d %v %s", w.Code, w.Header(), w.Body)
	}

	var got accountExport
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}

	if got.Site != accountDataSite || got.Account == nil || got.Account.Name != "Ada" ||
		!got.Account.Share {
		t.Errorf("account = %+v", got)
	}

	if len(got.Marks) != 1 || got.Marks[0].DeckID != deckA ||
		len(got.Notes) != 1 || got.Notes[0].Body != "Ada note" ||
		len(got.Tags) != 1 || got.Tags[0].DeckID != deckB || got.Tags[0].Tag != "combo" {
		t.Errorf("export = %+v", got)
	}

	nobody := "00000000-0000-4000-8000-0000000000c1"

	w = e.call(http.MethodGet, "/internal/users/"+nobody+"/export", loginRun, web.Origin)
	if w.Code != http.StatusOK {
		t.Fatalf("export of a person without data: %d", w.Code)
	}

	var empty map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &empty); err != nil {
		t.Fatal(err)
	}

	if string(empty["account"]) != "null" || string(empty["marks"]) != "[]" ||
		string(empty["notes"]) != "[]" || string(empty["tags"]) != "[]" {
		t.Errorf("empty export = %s", w.Body)
	}
}

// TestAccountDataDelete checks that the delete removes the data of one
// person only.
func TestAccountDataDelete(t *testing.T) {
	e := newDataEnv(t, true)
	e.fill()

	ctx := context.Background()

	w := e.call(http.MethodDelete, "/internal/users/"+ada.ID, loginRun, web.Origin)
	if w.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}

	if _, ok, _ := e.store.Profile(ctx, ada.ID); ok {
		t.Error("Ada still has deck data")
	}

	if p, ok, _ := e.store.Profile(ctx, bob.ID); !ok || p.Decks != 1 {
		t.Errorf("Bob lost deck data: %+v %v", p, ok)
	}

	if d, _ := e.store.Deck(ctx, bob.ID, deckA); d.Note != "Bob note" {
		t.Errorf("Bob's deck = %+v", d)
	}

	if w := e.call(http.MethodDelete, "/internal/users/"+ada.ID, loginRun, web.Origin); w.Code !=
		http.StatusNoContent {
		t.Errorf("a second delete: %d", w.Code)
	}
}

// TestAccountDataOff checks that the endpoints fail, and do not claim a
// delete, without the deck tracking store.
func TestAccountDataOff(t *testing.T) {
	e := newDataEnv(t, false)

	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		target := "/internal/users/" + ada.ID
		if method == http.MethodGet {
			target += "/export"
		}

		if w := e.call(
			method,
			target,
			loginRun,
			web.Origin,
		); w.Code != http.StatusServiceUnavailable {
			t.Errorf("%s without tracking: %d", method, w.Code)
		}
	}
}
