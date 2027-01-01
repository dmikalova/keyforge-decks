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

	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/login/client"
	"github.com/dmikalova/mklv-ui/gate"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
	"github.com/dmikalova/keyforge-decks/internal/web"
)

// The people of the tracking tests.
var (
	ada = tracking.Person{ID: "00000000-0000-4000-8000-0000000000a1", Name: "Ada", Username: "ada"}
	bob = tracking.Person{ID: "00000000-0000-4000-8000-0000000000b1", Name: "Bob", Username: "bob"}
	// cy has no user name, so cy cannot share.
	cy = tracking.Person{ID: "00000000-0000-4000-8000-0000000000c1", Name: "Cy"}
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
		Username: p.Username,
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
	r.AddCookie(&http.Cookie{Name: gate.Cookie, Value: "1"})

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

func TestDeckPageColumn(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")

	out := e.as(nil, http.MethodGet, e.deckPath(id), "").Body.String()
	if strings.Contains(out, `id="deck-own"`) {
		t.Error("a signed-out deck page without owners has the deck data column")
	}

	expectContains(
		t,
		"signed-out header",
		out,
		`data-mk-reader="{&#34;v&#34;:1,&#34;in&#34;:false}"`,
	)

	w := e.as(&ada, http.MethodGet, e.deckPath(id), "")
	if cc := w.Header().Get("Cache-Control"); cc != "private, no-store" {
		t.Errorf("the deck page of a person: Cache-Control %q", cc)
	}

	expectContains(t, "signed-in deck page", w.Body.String(), `id="deck-own"`, `id="own-note"`,
		`data-note-url="/d/`+id+`/note"`, `<label for="own-note">Notes</label>`, `maxlength="5000"`,
		`&#34;in&#34;:true,&#34;name&#34;:&#34;Ada&#34;`)

	if bytes.Contains(w.Body.Bytes(), []byte("Sharing o")) {
		t.Error("the deck data column has the sharing link")
	}

	off := newEnv(t, Options{})
	if bytes.Contains(off.get(e.deckPath(id)).Body.Bytes(), []byte(`id="deck-own"`)) {
		t.Error("a deck page without the tracking has the deck data column")
	}

	if w := off.get("/d/" + id + "/note"); w.Code == http.StatusOK {
		t.Errorf("the note without the tracking: %d", w.Code)
	}
}

func TestOwnSignedOut(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")

	body := e.as(nil, http.MethodGet, e.deckPath(id), "").Body.String()
	if strings.Contains(body, `class="preview-mine"`) ||
		strings.Contains(body, `id="own-note"`) ||
		strings.Contains(body, "to mark this deck as yours") {
		t.Error("the signed-out deck page has the Mine chip, the note box or the sign-in line")
	}

	// A change without a session changes nothing.
	if w := e.as(
		nil,
		http.MethodPost,
		"/d/"+id+"/own?op=mark",
		`{}`,
	); w.Code != http.StatusUnauthorized {
		t.Errorf("a change without a session: %d", w.Code)
	}

	if d, _ := e.store.Deck(t.Context(), ada.ID, id); d.Mine {
		t.Error("a change without a session marked the deck")
	}

	if w := e.as(
		&ada,
		http.MethodPost,
		"/d/"+unknownID+"/own?op=mark",
		`{}`,
	); w.Code != http.StatusNotFound {
		t.Errorf("a change of a deck that the index does not have: %d", w.Code)
	}
}

func TestOwnChanges(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")
	other := e.firstDeck("sort:name")

	body := e.change(&ada, id, "op=mark", `{}`)
	expectContains(
		t,
		"mark",
		body,
		`aria-pressed="true"`,
		`title="Yours: click to remove this deck from your decks"`,
	)

	e.note(&ada, id, "Trade at the Store Champs")

	body = e.change(&ada, id, "op=tag", `{"ownTag":"Combo Deck"}`)
	expectContains(
		t,
		"tag",
		body,
		`aria-pressed="true" title="Remove the tag Combo-Deck from this deck"`,
	)

	e.change(&ada, other, "op=tag", `{"ownTag":"sealed"}`)

	body = e.change(&ada, id, "op=tag", `{"ownTag":"no, commas"}`)
	expectContains(t, "bad tag", body, "A tag has letters")

	// Each tag of the person is a chip, off for a tag of another deck.
	expectContains(t, "chips", body, `aria-pressed="false" title="Add the tag sealed to this deck"`)

	body = e.change(&ada, id, "op=tag&tag=sealed", `{}`)
	expectContains(
		t,
		"tag chip",
		body,
		`aria-pressed="true" title="Remove the tag sealed from this deck"`,
	)
	e.change(&ada, id, "op=untag&tag=sealed", `{}`)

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
	if strings.Contains(body, `aria-pressed="true" title="Remove the tag combo-deck`) {
		t.Error("the removed tag is still on the deck")
	}

	body = e.change(&ada, id, "op=unmark", `{}`)
	expectContains(t, "unmark", body, `aria-pressed="false"`)
}

func TestOwnPrivacy(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")

	e.change(&ada, id, "op=mark", `{}`)
	e.note(&ada, id, "secret note")
	e.change(&ada, id, "op=tag", `{"ownTag":"secret-tag"}`)

	w := e.as(&ada, http.MethodGet, "/?q=is:mine", "")
	if cc := w.Header().Get("Cache-Control"); cc != "private, no-store" {
		t.Errorf("the search page of a person: Cache-Control %q", cc)
	}

	// Without sharing, nobody else sees the owner or the profile.
	if bytes.Contains(
		e.as(&bob, http.MethodGet, e.deckPath(id), "").Body.Bytes(),
		[]byte("Owned by"),
	) {
		t.Error("the badge shows an owner who does not share")
	}

	if w := e.as(
		&bob,
		http.MethodGet,
		web.ProfileURL(ada.Username),
		"",
	); w.Code != http.StatusNotFound {
		t.Errorf("the profile by user name without sharing: %d", w.Code)
	}

	if w := e.as(&bob, http.MethodGet, web.ProfileURL(ada.ID), ""); w.Code != http.StatusNotFound {
		t.Errorf("the profile without sharing: %d", w.Code)
	}

	if w := e.as(&ada, http.MethodGet, web.ProfileURL(ada.ID), ""); w.Code != http.StatusOK ||
		!bytes.Contains(w.Body.Bytes(), []byte("Only you see this page")) {
		t.Errorf("the own profile without sharing: %d", w.Code)
	}

	w = e.acct(&ada, `{"op":"share"}`)
	expectContains(t, "share", w.Body.String(), "Sharing is on.")

	for label, body := range map[string]string{
		"badge of bob":      e.as(&bob, http.MethodGet, e.deckPath(id), "").Body.String(),
		"badge, signed out": e.as(nil, http.MethodGet, e.deckPath(id), "").Body.String(),
		"profile":           e.as(nil, http.MethodGet, web.ProfileURL(ada.Username), "").Body.String(),
	} {
		if strings.Contains(body, "secret") {
			t.Errorf("%s shows a note or a tag", label)
		}

		if !strings.Contains(body, `class="owner-chip" href="/u/ada"`) &&
			!strings.Contains(body, "<h1>ada&#39;s decks") {
			t.Errorf("%s does not name the owner by the user name", label)
		}
	}

	expectContains(
		t,
		"profile",
		e.as(nil, http.MethodGet, web.ProfileURL(ada.Username), "").Body.String(),
		"ada&#39;s decks",
		"1 deck, newest first.",
		">user:ada</textarea>",
		e.deckPath(id),
		"noindex",
	)

	w = e.as(nil, http.MethodGet, "/?q=user:ADA", "")
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/u/ada" {
		t.Errorf("the user: search: %d %q", w.Code, w.Header().Get("Location"))
	}

	// A sharer's user:me becomes user:<name>; is:mine stays, so the link works
	// for others.
	for q, want := range map[string]string{
		"user:me":           "/u/ada",
		"user:me house:dis": web.SearchURL("user:ada house:dis"),
		"-USER:ME user:me":  web.SearchURL("-user:ada user:ada"),
		"is:mine house:dis": "",
		"-is:mine":          "",
		"user:meadow":       "",
		"is:mineral":        "",
	} {
		w := e.as(&ada, http.MethodGet, web.SearchURL(q), "")
		got := w.Header().Get("Location")
		if w.Code == http.StatusSeeOther && got != "" && got != "/u/ada" && q == "user:me" {
			// user:me moves to user:ada, which then moves to the profile.
			got = e.as(&ada, http.MethodGet, got, "").Header().Get("Location")
		}
		if got != want {
			t.Errorf("%s moves to %q, want %q", q, got, want)
		}
	}

	if w := e.as(&bob, http.MethodGet, web.SearchURL("user:me"), ""); w.Code != http.StatusOK {
		t.Errorf("user:me of a person who does not share: %d", w.Code)
	}

	// The live search writes user:me as the name when the query is
	// committed. While the person types, the bar keeps the words and the
	// URL gets the name.
	live := func(op, q string) string {
		sig := url.QueryEscape(`{"q":` + quoteJSON(q) + `}`)

		return e.as(&ada, http.MethodGet, "/results?op="+op+"&datastar="+sig, "").Body.String()
	}
	if got := live(
		"commit",
		"user:me house:dis",
	); !strings.Contains(
		got,
		`"q":"user:ada house:dis"`,
	) {
		t.Errorf("a committed user:me keeps its words:\n%s", got)
	}

	if got := live("type", "user:me"); strings.Contains(got, `"q":`) ||
		!strings.Contains(got, `"url":"`+web.SearchURL("user:ada")+`"`) {
		t.Errorf("a typed user:me changed the bar or kept user:me in the URL:\n%s", got)
	}

	// The Mine chip is the term is:mine: it is on, and it removes it.
	if got := e.search(
		&ada,
		"is:mine sort:name",
	); !strings.Contains(
		got,
		"Remove the filter Mine",
	) {
		t.Error("the Mine chip is not on for is:mine")
	}

	if got := e.search(
		&ada,
		"is:mine",
	); !strings.Contains(
		got,
		`data-signals="{&#34;q&#34;:&#34;is:mine&#34;}"`,
	) {
		t.Error("is:mine did not stay in the search bar")
	}

	for path, want := range map[string]string{
		web.ProfileURL(ada.ID): "/u/ada",
		"/u/ADA":               "/u/ada",
	} {
		w := e.as(nil, http.MethodGet, path, "")
		if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != want {
			t.Errorf("%s: %d %q", path, w.Code, w.Header().Get("Location"))
		}
	}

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
	if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != web.AccountURL {
		t.Errorf("the old account page: %d %q", w.Code, w.Header().Get("Location"))
	}

	e.change(&ada, id, "op=mark", `{}`)
	e.change(&ada, id, "op=tag", `{"ownTag":"combo"}`)

	body := e.as(&ada, http.MethodGet, "/api/account", "").Body.String()
	expectContains(t, "account", body, `"share":false`, `"name":"combo"`, `"decks":1`)

	body = e.acct(&ada, `{"op":"delete"}`).Body.String()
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

	expectContains(
		t,
		"sidebar",
		e.search(&ada, ""),
		"My decks",
		"user:me",
		"<span class=\"mk-facet-label\"> combo</span>",
	)

	if strings.Contains(e.search(nil, ""), "My decks") {
		t.Error("the sidebar of a reader without a session has My decks")
	}
}

func TestRedact(t *testing.T) {
	for in, want := range map[string]string{
		`tag:combo note:"keep this" h:dis`:                     `tag:… note:… h:dis`,
		`-note:x (tag!=y)`:                                     `-note:… (tag!=…)`,
		`is:mine name:tagger`:                                  `is:mine name:tagger`,
		`my.location:"box 3" my.wins>=3`:                       `my.location:… my.wins>=…`,
		`my.notes:x my.tag:y`:                                  `my.notes:… my.tag:…`,
		`my.location.status=claimed my.location=B215`:          `my.location.status=… my.location=…`,
		`my.café:x my.📦=y`:                                     `my.café:… my.📦=…`,
		"my.\U0001F468\u200D\U0001F469\u200D\U0001F467=secret": "my.\U0001F468\u200D\U0001F469\u200D\U0001F467=…",
		"my.\U0001F3F3\uFE0F\u200D\U0001F308=secret":           "my.\U0001F3F3\uFE0F\u200D\U0001F308=…",
		`my.café=secret`:                                       `my.café=…`,
		`my.location.status=lost`:                              `my.location.status=…`,
		`my.shelf=a"b c" h:dis`:                                `my.shelf=… h:dis`,
		`note:"top"secret x`:                                   `note:… x`,
		`tag:a"b"c"d e`:                                        `tag:…`,
		`sas>=80 note:foo "my.x" name:"a b"`:                   `sas>=80 note:… "my.x" name:"a b"`,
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

	hint := false

	r := httptest.NewRequest(http.MethodGet, "/api/account", nil)
	for _, c := range w.Result().Cookies() {
		r.AddCookie(c)
		hint = hint || c.Name == kfui.SignedInCookie && c.Value == "1" && !c.HttpOnly
	}

	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, r)

	body, _ := io.ReadAll(rec.Body)
	if rec.Code != http.StatusOK || !bytes.Contains(body, []byte(`"share":false`)) {
		t.Errorf("the account API after the dev sign-in: %d", rec.Code)
	}

	if !hint {
		t.Error("the dev sign-in sets no readable sign-in hint cookie")
	}

	if w := newEnv(t, Options{}).get("/dev/sign-in"); w.Code == http.StatusSeeOther {
		t.Error("the dev sign-in is on without the option")
	}
}

// note saves the note of a person as decks.js does.
func (e *trackEnv) note(p *tracking.Person, id, text string) {
	e.t.Helper()

	w := e.as(p, http.MethodPost, web.NoteURL(id), text)
	if w.Code != http.StatusNoContent {
		e.t.Fatalf("note %s: %d %s", id, w.Code, w.Body)
	}
}

func TestNoteSave(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")

	e.note(&ada, id, "  Trade at the Store Champs  ")

	if d, _ := e.store.Deck(t.Context(), ada.ID, id); d.Note != "Trade at the Store Champs" {
		t.Errorf("the note is %q", d.Note)
	}

	// The answer never has the note: it cannot write into the box.
	w := e.as(&ada, http.MethodPost, web.NoteURL(id), "the newest text")
	if w.Code != http.StatusNoContent || w.Body.Len() != 0 {
		t.Errorf("a save: %d %q", w.Code, w.Body)
	}

	long := strings.Repeat("é", tracking.MaxNote+1)
	w = e.as(&ada, http.MethodPost, web.NoteURL(id), long)
	if w.Code != http.StatusRequestEntityTooLarge ||
		!bytes.Contains(w.Body.Bytes(), []byte("5,000")) {
		t.Errorf("a long note: %d %q", w.Code, w.Body)
	}

	e.note(&ada, id, strings.Repeat("é", tracking.MaxNote))

	if w := e.as(nil, http.MethodPost, web.NoteURL(id), "x"); w.Code != http.StatusUnauthorized {
		t.Errorf("signed out: %d", w.Code)
	}

	w = e.as(&ada, http.MethodPost, web.NoteURL(id), "x", "Origin", "https://evil.example")
	if w.Code != http.StatusForbidden {
		t.Errorf("another origin: %d", w.Code)
	}

	e.note(&ada, id, "")

	if d, _ := e.store.Deck(t.Context(), ada.ID, id); d.Note != "" {
		t.Errorf("an empty save kept the note %q", d.Note)
	}

	if web.MaxNote != tracking.MaxNote || web.MaxTagLen != tracking.MaxTagLen {
		t.Error("the page limits are not the store limits")
	}
}

func TestAccountTags(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")

	e.change(&ada, id, "op=tag", `{"ownTag":"combo"}`)

	body := e.as(&ada, http.MethodGet, "/api/account", "").Body.String()
	expectContains(t, "tag list", body, `"tags":[{"name":"combo","decks":1}]`)

	body = e.acct(&ada, `{"op":"rename","tag":"combo","to":"Big Combo"}`).Body.String()
	expectContains(t, "rename", body, "Tag renamed.", `"name":"Big-Combo"`)

	body = e.acct(&ada, `{"op":"rename","tag":"big-combo","to":"#x"}`).Body.String()
	expectContains(t, "bad rename", body, "A tag has letters")

	body = e.acct(&ada, `{"op":"deltag","tag":"big-combo"}`).Body.String()
	expectContains(t, "delete", body, "Tag removed from all its decks.", `"tags":[]`)

	if d, _ := e.store.Deck(t.Context(), ada.ID, id); len(d.Tags) != 0 {
		t.Errorf("the deck keeps the tags %v", d.Tags)
	}
}

func TestPreviewRows(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")

	e.note(&ada, id, "Trade at the Store Champs")
	e.change(&ada, id, "op=tag", `{"ownTag":"sealed"}`)
	e.acct(&ada, `{"op":"addfield","field":"Wins","kind":"number"}`)
	e.as(&ada, http.MethodPost, "/d/"+id+"/field?name=wins&value=3", `{}`)

	body := e.search(&ada, "tag:sealed")
	expectContains(t, "tags", body, `<a class="tag-chip" href="/?q=my.tag%3Asealed"`, `>sealed</a>`)
	expectContains(t, "details", body, `<span class="preview-detail-name">Wins:</span> 3`)
	expectContains(t, "note", body, `Your note:</span> Trade at the Store Champs`)

	for who, p := range map[string]*tracking.Person{"bob": &bob, "signed out": nil} {
		if body := e.search(p, ""); strings.Contains(body, `class="preview-row preview-tags"`) ||
			strings.Contains(body, `class="preview-row preview-note"`) {
			t.Errorf("%s sees the tags or the note of another person", who)
		}
	}
}

func TestUserTerm(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")

	e.change(&ada, id, "op=mark", `{}`)
	e.change(&cy, id, "op=mark", `{}`)

	w := e.acct(&cy, `{"op":"share"}`)
	expectContains(t, "share without a user name", w.Body.String(),
		"Set a user name on your account first")

	noSharer := "No one with the user name ada shares their decks"
	expectContains(t, "before the sharing", e.search(nil, "user:ada"), noSharer)

	e.acct(&ada, `{"op":"share"}`)

	// The user: term works without a session, and shows no sign-in hint.
	body := e.search(nil, "user:ADA sort:name")
	expectContains(t, "user:ADA", body, "<strong>1</strong> deck")

	if strings.Contains(body, "to search your decks") {
		t.Error("user: asks the reader to sign in")
	}

	expectContains(t, "user:bob", e.search(&ada, "user:bob"),
		"No one with the user name bob shares their decks")
	expectContains(t, "owner link", e.as(nil, http.MethodGet, e.deckPath(id), "").Body.String(),
		`href="/u/ada"`)

	if body := e.as(nil, http.MethodGet, e.deckPath(id), "").Body.String(); strings.Contains(
		body, "Cy") {
		t.Error("the badge names an owner without a user name")
	}
}

// TestTagCaseKept checks that a tag shows as typed on the deck page, in the
// sidebar and in the account list, and that the search ignores the case.
func TestTagCaseKept(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")

	body := e.change(&ada, id, "op=tag", `{"ownTag":"  Trade Box "}`)
	expectContains(
		t,
		"chip",
		body,
		"Remove the tag Trade-Box from this deck",
		">Trade-Box</button>",
	)
	notContains(t, "lower case", body, "trade-box")

	for _, q := range []string{"tag:trade-box", "tag:TRADE-BOX", "my.tag:Trade-Box"} {
		expectContains(t, q, e.search(&ada, q), "<strong>1</strong> deck")
	}

	expectContains(t, "sidebar", e.search(&ada, ""), "my.tag:Trade-Box")

	// Another case of the same tag is one tag, with the label typed last.
	body = e.change(&ada, id, "op=tag", `{"ownTag":"TRADE-box"}`)
	expectContains(t, "one chip", body, "Remove the tag TRADE-box from this deck")
	notContains(t, "two chips", body, "Trade-Box")

	got := e.as(&ada, http.MethodGet, "/api/account", "").Body.String()
	expectContains(t, "tag list", got, `"tags":[{"name":"TRADE-box","decks":1}]`)

	// Removing a tag ignores the case.
	body = e.change(&ada, id, "op=untag", `{"ownTag":"trade-BOX"}`)
	notContains(t, "removed", body, "TRADE-box")
}

// TestTagCaseExtensionRoundTrip checks that the extension, which lower-cases
// tags, does not change the label of a tag: the export has the key, and a
// push of the key keeps the label. A chip click of a stale page does not
// relabel either.
func TestTagCaseExtensionRoundTrip(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")

	e.change(&ada, id, "op=tag", `{"ownTag":"Combo"}`)

	code, body := e.ext(ada, http.MethodGet, "/api/amasser/notes", "")
	if code != http.StatusOK {
		t.Fatalf("get: %d %s", code, body)
	}

	expectContains(t, "export", body, `"tags":["combo"]`)
	notContains(t, "export", body, "Combo")

	push := `{"decks":[{"id":"` + id + `","note":"","tags":["combo"]}]}`
	if code, body := e.ext(
		ada,
		http.MethodPost,
		"/api/amasser/notes",
		push,
	); code != http.StatusNoContent {
		t.Fatalf("set: %d %s", code, body)
	}

	chips := e.as(&ada, http.MethodGet, e.deckPath(id), "").Body.String()
	expectContains(t, "page", chips, "Remove the tag Combo from this deck")
	notContains(t, "page", chips, "Remove the tag combo from")

	got := e.as(&ada, http.MethodGet, "/api/account", "").Body.String()
	expectContains(t, "account", got, `"tags":[{"name":"Combo","decks":1}]`)

	// A chip click of a page that shows the old text does not relabel. The
	// tag is on another deck too, so the store has its label.
	e.change(&ada, e.firstDeck("sort:name"), "op=tag", `{"ownTag":"Combo"}`)
	e.manage(&ada, id, "op=rename&tag=combo&to=COMBO")
	e.change(&ada, id, "op=untag&tag=Combo", `{}`)
	body = e.change(&ada, id, "op=pick&tag=Combo", `{}`)
	expectContains(t, "pick", body, "Remove the tag COMBO from this deck")
	notContains(t, "pick", body, "Remove the tag Combo from")
}

func TestEmojiTag(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")

	e.change(&ada, id, "op=tag", `{"ownTag":"🏠 Box"}`)

	body := e.search(&ada, "my.tag:🏠-box")
	expectContains(t, "emoji tag", body, `href="/?q=my.tag%3A%F0%9F%8F%A0-Box"`)
}

// TestAccountAPI checks the deck data settings API of the account page of
// keyforge.cards: read, one change, a bad change, and a change from another
// origin.
func TestAccountAPI(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")
	e.change(&ada, id, "op=tag", `{"ownTag":"combo"}`)

	if w := e.as(nil, http.MethodGet, "/api/account", ""); w.Code != http.StatusUnauthorized {
		t.Errorf("signed out: %d", w.Code)
	}

	w := e.as(&ada, http.MethodGet, "/api/account", "", "Origin", accountOrigin)
	expectContains(t, "GET", w.Body.String(), `"name":"combo"`, `"decks":1`, `"fields":[]`)

	w = e.as(&ada, http.MethodPost, "/api/account",
		`{"op":"rename","tag":"combo","to":"engine"}`, "Origin", accountOrigin)
	if w.Code != http.StatusOK {
		t.Errorf("rename: %d %s", w.Code, w.Body)
	}

	expectContains(t, "rename", w.Body.String(), `"name":"engine"`, "Tag renamed.")

	add := `{"op":"addfield","field":"wins","kind":"number"}`
	e.as(&ada, http.MethodPost, "/api/account", add, "Origin", accountOrigin)

	w = e.as(&ada, http.MethodPost, "/api/account", add, "Origin", accountOrigin)
	if w.Code != http.StatusBadRequest || !bytes.Contains(w.Body.Bytes(), []byte(`"error"`)) {
		t.Errorf("bad field: %d %s", w.Code, w.Body)
	}

	w = e.as(&ada, http.MethodPost, "/api/account", `{"op":"nosuch"}`, "Origin", accountOrigin)
	if w.Code != http.StatusBadRequest {
		t.Errorf("unknown op: %d", w.Code)
	}

	w = e.as(&ada, http.MethodPost, "/api/account", `{"op":"delete"}`,
		"Origin", "https://evil.example")
	if w.Code != http.StatusForbidden {
		t.Errorf("POST from another origin: %d", w.Code)
	}

	w = e.as(&ada, http.MethodPost, "/api/account", `{"op":"delete"}`, "Origin", accountOrigin)
	if w.Code != http.StatusOK {
		t.Errorf("delete: %d %s", w.Code, w.Body)
	}

	if _, ok, _ := e.store.Profile(t.Context(), ada.ID); ok {
		t.Error("the delete kept the data")
	}
}

// acct posts one change of the account page to /api/account, as the
// account page of keyforge.cards does.
func (e *trackEnv) acct(p *tracking.Person, args string) *httptest.ResponseRecorder {
	e.t.Helper()

	return e.as(p, http.MethodPost, "/api/account", args, "Origin", accountOrigin)
}

func TestStarChange(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")

	post := func(p *tracking.Person, op string) *httptest.ResponseRecorder {
		return e.as(p, http.MethodPost, "/d/"+id+"/star?op="+op, "")
	}

	if w := post(&ada, "mark"); w.Code != http.StatusNoContent {
		t.Fatalf("mark: %d %s", w.Code, w.Body)
	}

	expectContains(t, "marked", e.search(&ada, "is:mine"), "<strong>1</strong> deck")

	if w := post(&ada, "unmark"); w.Code != http.StatusNoContent {
		t.Fatalf("unmark: %d %s", w.Code, w.Body)
	}

	expectContains(t, "unmarked", e.search(&ada, "is:mine"), "<strong>0</strong> decks")

	if w := post(&ada, "bogus"); w.Code != http.StatusBadRequest {
		t.Errorf("an unknown change: %d", w.Code)
	}

	if w := post(nil, "mark"); w.Code != http.StatusUnauthorized {
		t.Errorf("signed out: %d", w.Code)
	}
}

// TestTitleMine checks that the Mine button in the title bar of a deck page
// follows each change of the Mine chip, and that only a signed-in reader has it.
func TestTitleMine(t *testing.T) {
	e := newTrackEnv(t)
	id := e.firstDeck("")
	pressed := `class="preview-mine" aria-pressed="true"`

	expectContains(t, "marked", e.change(&ada, id, "op=mark", `{}`), pressed, "op=unmark")
	expectContains(t, "page", e.as(&ada, http.MethodGet, e.deckPath(id), "").Body.String(), pressed)
	notContains(t, "unmarked", e.change(&ada, id, "op=unmark", `{}`), pressed)
	notContains(
		t,
		"signed out",
		e.as(nil, http.MethodGet, e.deckPath(id), "").Body.String(),
		`id="deck-mine"`,
	)
}
