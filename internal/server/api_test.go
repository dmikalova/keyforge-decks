package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/dmikalova/mklv-ui/complete"
)

func apiGet(t *testing.T, e *env, q, limit string) (int, APISearch) {
	t.Helper()

	w := e.get("/api/search?q=" + url.QueryEscape(q) + "&limit=" + limit)

	var out APISearch
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("%q: %v %s", q, err, w.Body)
	}

	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("content type %q", ct)
	}

	return w.Code, out
}

func TestAPISearch(t *testing.T) {
	e := newEnv(t, Options{})

	code, res := apiGet(t, e, "house:mars", "2")
	if code != http.StatusOK || res.Total < 2 || len(res.Decks) != 2 || res.Query == "" {
		t.Fatalf("house:mars: %d %+v", code, res)
	}

	d := res.Decks[0]
	if d.ID == "" || d.Name == "" || d.Set == "" || len(d.Houses) == 0 ||
		!strings.HasPrefix(d.URL, "https://decks.keyforge.cards/d/"+d.ID) ||
		d.Decklist != "https://decks.keyforge.cards/d/"+d.ID+"/decklist.webp" {
		t.Errorf("deck = %+v", d)
	}

	if _, res := apiGet(t, e, "house:mars", "1000"); len(res.Decks) > apiMaxLimit {
		t.Errorf("limit: %d decks", len(res.Decks))
	}

	if code, res := apiGet(
		t,
		e,
		"nosuchfield:1",
		"",
	); code != http.StatusBadRequest ||
		res.Error == "" ||
		res.Decks == nil {
		t.Errorf("bad query: %d %+v", code, res)
	}

	if code, _ := apiGet(t, e, "", ""); code != http.StatusBadRequest {
		t.Errorf("empty query: %d", code)
	}
}

func TestAPIComplete(t *testing.T) {
	e := newEnv(t, Options{})

	w := e.get("/api/complete")
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}

	var d complete.Data
	if err := json.Unmarshal(w.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}

	names := map[string]bool{}
	for _, f := range d.Fields {
		names[f.Name] = true
	}

	for _, want := range []string{"name", "house", "set", "card"} {
		if !names[want] {
			t.Errorf("no field %q in %v", want, names)
		}
	}
}
