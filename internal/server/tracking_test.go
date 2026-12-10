package server

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/dmikalova/login/client"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
	"github.com/dmikalova/keyforge-decks/internal/web"
)

// The people of the tracking tests.
var (
	ada = tracking.Person{ID: "00000000-0000-4000-8000-0000000000a1", Name: "Ada"}
	bob = tracking.Person{ID: "00000000-0000-4000-8000-0000000000b1", Name: "Bob"}
)

// trackEnv is an env with the deck tracking in memory, and a login key of
// the test.
type trackEnv struct {
	*env

	store *tracking.Memory
	priv  ed25519.PrivateKey
}

func newTrackEnv(t *testing.T) *trackEnv {
	t.Helper()

	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	store := tracking.NewMemory()
	auth := client.New(client.Config{Keys: client.StaticKeys{"k1": pub}})

	return &trackEnv{env: newEnv(t, Options{Tracking: store, Auth: auth}), store: store, priv: priv}
}

// token returns the session cookie value of a person.
func (e *trackEnv) token(p tracking.Person) string {
	e.t.Helper()

	now := time.Now()

	tok, err := client.Sign(e.priv, "k1", &client.Claims{
		Issuer: client.DefaultLoginURL, Audience: client.DefaultAudience,
		Subject: p.ID, Session: "s", IssuedAt: now.Unix(),
		Expires: now.Add(time.Hour).Unix(), AuthTime: now.Unix(), Name: p.Name,
	})
	if err != nil {
		e.t.Fatal(err)
	}

	return tok
}

// as sends a request of a person: nil for a reader who is not signed in.
// A write comes from the same origin unless the header says otherwise.
func (e *trackEnv) as(
	p *tracking.Person,
	method, target, body string,
	header ...string,
) *httptest.ResponseRecorder {
	e.t.Helper()

	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.Header.Set("X-Forwarded-For", "203.0.113.9")

	if p != nil {
		r.AddCookie(&http.Cookie{Name: client.CookieName, Value: e.token(*p)})
	}

	if len(header) == 0 {
		r.Header.Set("Sec-Fetch-Site", "same-origin")
	}

	for i := 0; i+1 < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}

	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)

	return w
}

// change posts one change of the deck data and returns the panel.
func (e *trackEnv) change(p *tracking.Person, id, op, signals string) string {
	e.t.Helper()

	w := e.as(p, http.MethodPost, "/d/"+id+"/own?"+op, signals)
	if w.Code != http.StatusOK {
		e.t.Fatalf("%s %s: %d %s", id, op, w.Code, w.Body)
	}

	return w.Body.String()
}

// search returns the search page of a person.
func (e *trackEnv) search(p *tracking.Person, q string) string {
	e.t.Helper()

	return e.as(p, http.MethodGet, "/?q="+url.QueryEscape(q), "").Body.String()
}

func TestDeckPagePlace(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")
	body := e.get(e.deckPath(id)).Body.String()
	expectContains(t, "deck page", body, `id="deck-own"`, `@get(&#39;/d/`+id+`/own&#39;)`)

	off := newEnv(t, Options{})
	if bytes.Contains(off.get(e.deckPath(id)).Body.Bytes(), []byte(`id="deck-own"`)) {
		t.Error("a deck page without the tracking has the deck data part")
	}

	if w := off.get("/d/" + id + "/own"); w.Code != http.StatusNotFound {
		t.Errorf("the panel without the tracking: %d", w.Code)
	}
}

func TestOwnPanelSignedOut(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")

	w := e.as(nil, http.MethodGet, "/d/"+id+"/own", "")
	body := w.Body.String()

	expectContains(t, "signed-out panel", body, "Sign in", "login.keyforge.cards")

	if strings.Contains(body, "own-mine") || strings.Contains(body, "own-note") {
		t.Error("the signed-out panel has the Mine button or the note box")
	}

	// A change without a session changes nothing.
	e.change(nil, id, "op=mark", `{}`)

	if d, _ := e.store.Deck(t.Context(), ada.ID, id); d.Mine {
		t.Error("a change without a session marked the deck")
	}

	if w := e.as(nil, http.MethodGet, "/d/"+unknownID+"/own", ""); w.Code != http.StatusNotFound {
		t.Errorf("the panel of a deck that the index does not have: %d", w.Code)
	}
}

func TestOwnChanges(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")
	other := e.firstDeck("sort:name")

	body := e.change(&ada, id, "op=mark", `{}`)
	expectContains(t, "mark", body, `aria-pressed="true"`, "Marked as yours.")

	body = e.change(&ada, id, "op=note", `{"ownNote":"Trade at the Store Champs"}`)
	expectContains(t, "note", body, "Note saved.", "Trade at the Store Champs")

	body = e.change(&ada, id, "op=tag", `{"ownTag":"Combo Deck"}`)
	expectContains(t, "tag", body, "Tag added.", "combo-deck", `tag%3Acombo-deck`)

	e.change(&ada, other, "op=tag", `{"ownTag":"sealed"}`)

	body = e.change(&ada, id, "op=tag", `{"ownTag":"no, commas"}`)
	expectContains(t, "bad tag", body, "A tag has letters")

	// The tag box completes the other tags of the person.
	expectContains(t, "datalist", body, `<option value="sealed">`)

	for q, want := range map[string]string{
		"is:mine":                "<strong>1</strong> deck",
		"tag:combo-deck":         "<strong>1</strong> deck",
		"tag:Combo-Deck is:mine": "<strong>1</strong> deck",
		`note:"store champs"`:    "<strong>1</strong> deck",
		"note:nothing":           "<strong>0</strong> decks",
		"is:mine or tag:sealed":  "<strong>2</strong> decks",
		"-is:mine tag:sealed":    "<strong>1</strong> deck",
	} {
		expectContains(t, q, e.search(&ada, q), want)
	}

	// Another person and a reader without a session have no decks.
	expectContains(t, "bob", e.search(&bob, "is:mine"), "<strong>0</strong> decks")
	expectContains(t, "signed out", e.search(nil, "is:mine"), "<strong>0</strong> decks",
		"to search your decks")

	body = e.change(&ada, id, "op=untag&tag=combo-deck", `{}`)
	if strings.Contains(body, `tag%3Acombo-deck`) {
		t.Error("the removed tag is still on the deck")
	}

	body = e.change(&ada, id, "op=unmark", `{}`)
	expectContains(t, "unmark", body, `aria-pressed="false"`)
}

func TestOwnPrivacy(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")

	e.change(&ada, id, "op=mark", `{}`)
	e.change(&ada, id, "op=note", `{"ownNote":"secret note"}`)
	e.change(&ada, id, "op=tag", `{"ownTag":"secret-tag"}`)

	w := e.as(&ada, http.MethodGet, "/?q=is:mine", "")
	if cc := w.Header().Get("Cache-Control"); cc != "private, no-store" {
		t.Errorf("the search page of a person: Cache-Control %q", cc)
	}

	// Without sharing, nobody else sees the owner or the profile.
	if bytes.Contains(
		e.as(&bob, http.MethodGet, "/d/"+id+"/own", "").Body.Bytes(),
		[]byte("Owned by"),
	) {
		t.Error("the badge shows an owner who does not share")
	}

	if w := e.as(&bob, http.MethodGet, web.ProfileURL(ada.ID), ""); w.Code != http.StatusNotFound {
		t.Errorf("the profile without sharing: %d", w.Code)
	}

	if w := e.as(&ada, http.MethodGet, web.ProfileURL(ada.ID), ""); w.Code != http.StatusOK ||
		!bytes.Contains(w.Body.Bytes(), []byte("Only you see this page")) {
		t.Errorf("the own profile without sharing: %d", w.Code)
	}

	w = e.as(&ada, http.MethodPost, web.AccountPath+"?op=share", `{}`)
	expectContains(t, "share", w.Body.String(), "Sharing is on.")

	for label, body := range map[string]string{
		"badge of bob":      e.as(&bob, http.MethodGet, "/d/"+id+"/own", "").Body.String(),
		"badge, signed out": e.as(nil, http.MethodGet, "/d/"+id+"/own", "").Body.String(),
		"profile":           e.as(nil, http.MethodGet, web.ProfileURL(ada.ID), "").Body.String(),
	} {
		if strings.Contains(body, "secret") {
			t.Errorf("%s shows a note or a tag", label)
		}

		if !strings.Contains(body, "Ada") {
			t.Errorf("%s does not name the owner", label)
		}
	}

	expectContains(
		t,
		"profile",
		e.as(nil, http.MethodGet, web.ProfileURL(ada.ID), "").Body.String(),
		"Ada&#39;s decks",
		"<strong>1</strong> deck",
		e.deckPath(id),
		"noindex",
	)

	if w := e.as(nil, http.MethodGet, "/u/not-an-id", ""); w.Code != http.StatusNotFound {
		t.Errorf("a bad profile ID: %d", w.Code)
	}
}

func TestOwnWritesNeedTheSameOrigin(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")

	for label, header := range map[string][]string{
		"no origin":      {"X-Test", "1"},
		"another origin": {"Origin", "https://evil.example"},
		"another site":   {"Sec-Fetch-Site", "cross-site"},
	} {
		w := e.as(&ada, http.MethodPost, "/d/"+id+"/own?op=mark", `{}`, header...)
		if w.Code != http.StatusForbidden {
			t.Errorf("%s: %d", label, w.Code)
		}
	}

	if d, _ := e.store.Deck(t.Context(), ada.ID, id); d.Mine {
		t.Error("a cross-origin post marked the deck")
	}

	w := e.as(&ada, http.MethodPost, "/d/"+id+"/own?op=mark", `{}`, "Origin", web.Origin)
	if w.Code != http.StatusOK {
		t.Errorf("the site origin: %d", w.Code)
	}
}

func TestOwnWriteLimit(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")

	var body string
	for range writeBurst + 1 {
		body = e.change(&ada, id, "op=mark", `{}`)
	}

	expectContains(t, "over the limit", body, "Too many changes")
}

func TestAccountPage(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")

	w := e.as(nil, http.MethodGet, web.AccountPath, "", "Sec-Fetch-Mode", "navigate")
	if w.Code != http.StatusSeeOther && w.Code != http.StatusFound {
		t.Errorf("the account page without a session: %d", w.Code)
	}

	e.change(&ada, id, "op=mark", `{}`)
	e.change(&ada, id, "op=tag", `{"ownTag":"combo"}`)

	body := e.as(&ada, http.MethodGet, web.AccountPath, "").Body.String()
	expectContains(t, "account", body, web.ShareLine, "Sharing off", "combo", "1 deck</a> marked")

	body = e.as(&ada, http.MethodPost, web.AccountPath+"?op=delete", `{}`).Body.String()
	expectContains(t, "delete", body, "is deleted")

	if _, ok, _ := e.store.Profile(t.Context(), ada.ID); ok {
		t.Error("the delete kept the data")
	}
}

func TestSharingAPI(t *testing.T) {
	e := newTrackEnv(t)

	w := e.as(nil, http.MethodGet, "/api/sharing", "")
	if w.Code != http.StatusUnauthorized {
		t.Errorf("signed out: %d", w.Code)
	}

	w = e.as(&ada, http.MethodGet, "/api/sharing", "", "Origin", accountOrigin)
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"share":false}` ||
		w.Header().Get("Access-Control-Allow-Origin") != accountOrigin {
		t.Errorf("GET: %d %s %v", w.Code, w.Body, w.Header())
	}

	w = e.as(
		&ada,
		http.MethodPut,
		"/api/sharing",
		`{"share":true}`,
		"Origin",
		"https://evil.example",
	)
	if w.Code != http.StatusForbidden {
		t.Errorf("PUT from another origin: %d", w.Code)
	}

	w = e.as(&ada, http.MethodPut, "/api/sharing", `{"share":true}`, "Origin", accountOrigin)
	if w.Code != http.StatusOK {
		t.Errorf("PUT: %d %s", w.Code, w.Body)
	}

	if p, _, _ := e.store.Profile(t.Context(), ada.ID); !p.Share {
		t.Error("PUT did not turn the sharing on")
	}

	w = e.as(nil, http.MethodOptions, "/api/sharing", "", "Origin", accountOrigin)
	if w.Code != http.StatusNoContent || w.Header().Get("Access-Control-Allow-Methods") == "" {
		t.Errorf("preflight: %d %v", w.Code, w.Header())
	}
}

func TestMineSidebar(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")

	e.change(&ada, id, "op=tag", `{"ownTag":"combo"}`)

	expectContains(t, "sidebar", e.search(&ada, ""), "My decks", "is:mine", "#combo")

	if strings.Contains(e.search(nil, ""), "My decks") {
		t.Error("the sidebar of a reader without a session has My decks")
	}
}

func TestRedact(t *testing.T) {
	for in, want := range map[string]string{
		`tag:combo note:"keep this" h:dis`: `tag:… note:… h:dis`,
		`-note:x (tag!=y)`:                 `-note:… (tag!=…)`,
		`is:mine name:tagger`:              `is:mine name:tagger`,
	} {
		if got := redact(in); got != want {
			t.Errorf("redact(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDevSignIn(t *testing.T) {
	auth, h, err := DevSignIn()
	if err != nil {
		t.Fatal(err)
	}

	e := newEnv(t, Options{Tracking: tracking.NewMemory(), Auth: auth, DevSignIn: h})

	w := e.get("/dev/sign-in?next=//evil.example")
	if w.Header().Get("Location") != "/" {
		t.Errorf("next: %q", w.Header().Get("Location"))
	}

	r := httptest.NewRequest(http.MethodGet, web.AccountPath, nil)
	for _, c := range w.Result().Cookies() {
		r.AddCookie(c)
	}

	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, r)

	body, _ := io.ReadAll(rec.Body)
	if rec.Code != http.StatusOK || !bytes.Contains(body, []byte(web.ShareLine)) {
		t.Errorf("the account page after the dev sign-in: %d", rec.Code)
	}

	if w := newEnv(t, Options{}).get("/dev/sign-in"); w.Code == http.StatusSeeOther {
		t.Error("the dev sign-in is on without the option")
	}
}
