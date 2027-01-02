package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/query"
	"github.com/dmikalova/login/client"
	"github.com/dmikalova/mklv-ui/layout"
	"github.com/starfederation/datastar-go/datastar"
	"golang.org/x/time/rate"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
	"github.com/dmikalova/keyforge-decks/internal/web"
)

// The bounds of the deck tracking.
const (
	// trackTimeout bounds one call to the tracking store.
	trackTimeout = 5 * time.Second
	// maxOwners is the number of owners that a deck page names.
	maxOwners = 5
	// writesPerMinute and writeBurst limit the changes of one person.
	writesPerMinute = 60
	writeBurst      = 30
	// readsPerMinute and readBurst limit the big reads of one person: a page of
	// the copies that the Amasser extension reads.
	readsPerMinute = 120
	readBurst      = 60
	// locatesPerMinute and locateBurst limit PUT /api/amasser/locations, which
	// the extension also polls until a deck is loaded (10 s to 5 min apart).
	locatesPerMinute = 600
	locateBurst      = 200
	// maxLimiters is the number of people that the write limits remember.
	// More people clear the memory.
	maxLimiters = 10000
	// maxAPIBody is the largest body of the sharing endpoint.
	maxAPIBody = 1 << 10
	// maxNoteBody is the largest body of a note save: MaxNote characters of
	// up to 4 bytes.
	maxNoteBody = tracking.MaxNote * 4
	// pageTrackWait bounds the reads of the deck data for a deck page, so a
	// slow database does not hold the page.
	pageTrackWait = 1500 * time.Millisecond
)

// accountOrigin is the origin of the account page of keyforge.cards. It
// reads the sharing setting from /api/sharing.
const accountOrigin = "https://keyforge.cards"

// errTracking is the error of a search with a user term when the store
// fails.
var errTracking = errors.New("your decks are not available now: try again later")

// errUnknownOp is the error of an account change with an unknown op.
var errUnknownOp = errors.New("unknown change")

// errWriteLimit is the error of a change over the write limit.
var errWriteLimit = errors.New("too many changes: wait a minute")

// userTerm finds the value of a tag:, a note: or a custom field term (my.)
// in a query, for the log lines. The values are private. A field name is
// any run of characters that is not a space, an operator, a quote or a
// parenthesis, so a name with a joiner (U+200D) or a flag is redacted too.
var userTerm = regexp.MustCompile(
	`(?i)\b(tags?|notes?|my\.[^\s=:!<>,"'()]+)\s*(!=|>=|<=|=|:|<|>)\s*((?:"[^"]*"?|[^\s()"])*)`,
)

// The value of a term is a run of words and quoted parts, as the lexer reads
// it, so a quote in the middle of a word does not end the value.

// redact returns a query without the values of its private terms.
func redact(q string) string { return userTerm.ReplaceAllString(q, "$1$2…") }

// quoted is a quoted part of a parser message. The parser builds the message
// from the value it lexed, with %q.
var quoted = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)

// redactMessage returns the error message of a query without the value of a
// private term. The messages of the query parser hold the lexed value, in
// quotes and escaped, so the value is not in the query as it stands. An
// error at a private term has its quoted parts replaced, and another error
// keeps its message, so a short value does not change the other messages.
func redactMessage(msg, q string, pos query.Span) string {
	for _, m := range userTerm.FindAllStringSubmatchIndex(q, -1) {
		if pos.Start <= m[1] && pos.End >= m[0] {
			return quoted.ReplaceAllString(msg, `"…"`)
		}
	}

	return msg
}

// tracker holds the deck tracking parts of the server.
type tracker struct {
	store tracking.Store
	auth  *client.Client
	// writes guards the changes: the same-origin check of login/client.
	writes func(http.Handler) http.Handler

	lmu      sync.Mutex
	limiters map[string]*rate.Limiter
	// readers are the limiters of the big reads.
	readers map[string]*rate.Limiter
	// locators are the limiters of the location writes.
	locators map[string]*rate.Limiter
}

func newTracker(store tracking.Store, auth *client.Client, dev bool) *tracker {
	if auth == nil {
		auth = client.New(client.Config{})
	}

	return &tracker{
		store:    store,
		auth:     auth,
		writes:   client.CrossOrigin(client.OriginPolicy{Origins: []string{web.Origin}, Dev: dev}),
		limiters: map[string]*rate.Limiter{},
		readers:  map[string]*rate.Limiter{},
		locators: map[string]*rate.Limiter{},
	}
}

// on reports whether the deck tracking is on.
func (s *Server) trackOn() bool { return s.track.store != nil }

// person returns the signed-in person of a request, or nil.
func person(ctx context.Context) *client.User { return client.UserFrom(ctx) }

// personOf returns the store person of a signed-in user.
func personOf(u *client.User) tracking.Person {
	p := tracking.Person{ID: u.ID, Name: u.Name, Username: u.Username}
	if u.Avatar != nil {
		if b, err := json.Marshal(u.Avatar); err == nil {
			p.Avatar = string(b)
		}
	}

	return p
}

// ownerView is the chip of a person who claimed a deck: the user name and
// the avatar, if the person has one.
func ownerView(o tracking.Owner) web.OwnerView {
	v := web.OwnerView{Name: ownerName(o.Username), URL: web.ProfileURL(o.Username)}

	var a client.Avatar
	if o.Avatar != "" && json.Unmarshal([]byte(o.Avatar), &a) == nil {
		v.AvatarURL, v.AvatarStyle = a.ImageURL(), a.ImageStyle()
	}

	return v
}

// withUser adds the signed-in person to the request. A page with user data
// is private, so no cache keeps it.
func (s *Server) withUser(h http.HandlerFunc) http.Handler {
	return s.track.auth.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.WithContext(context.WithValue(r.Context(), sessionRead{}, true))

		if person(r.Context()) != nil {
			w.Header().Set("Cache-Control", "private, no-store")
		}

		h(w, r)
	}))
}

// trackRoutes adds the routes of the deck tracking.
func (s *Server) trackRoutes(mux *http.ServeMux) {
	writes := func(h http.HandlerFunc) http.Handler { return s.track.writes(s.withUser(h)) }

	mux.Handle("POST /d/{id}/own", writes(s.ownChange))
	mux.Handle("POST /d/{id}/note", writes(s.noteSave))
	mux.Handle("POST /d/{id}/star", writes(s.starChange))
	mux.Handle("GET /prefs", s.withUser(s.prefsView))
	mux.Handle("POST /prefs", writes(s.prefChange))
	mux.Handle("POST /d/{id}/field", writes(s.fieldChange))
	mux.Handle("POST /d/{id}/manage", writes(s.manageChange))
	mux.Handle(
		"GET "+web.AccountPath,
		http.RedirectHandler(web.AccountURL, http.StatusMovedPermanently),
	)
	mux.Handle("GET /u/{id}", s.withUser(s.profilePage))

	mux.Handle("GET /api/sharing", s.cors(s.withUser(s.apiSharing)))
	apiWrites := client.CrossOrigin(
		client.OriginPolicy{Origins: []string{web.Origin, accountOrigin}},
	)
	mux.Handle("PUT /api/sharing", s.cors(apiWrites(s.withUser(s.apiSetSharing))))
	mux.Handle("OPTIONS /api/sharing", s.cors(nil))
	mux.Handle("GET /api/account", s.cors(s.withUser(s.apiAccount)))
	mux.Handle("POST /api/account", s.cors(apiWrites(s.withUser(s.apiAccountChange))))
	mux.Handle("OPTIONS /api/account", s.cors(nil))
}

// userDecks returns the lookup of the user terms of a search for the person
// of the request. The user: term needs no person. Without a person, the
// other user terms match no deck. Without a store, no user term matches.
func (s *Server) userDecks(ctx context.Context) deckindex.UserDecks {
	if !s.trackOn() {
		return nil
	}

	u := person(ctx)

	return func(ctx context.Context, t deckindex.UserTerm) ([]string, error) {
		ctx, cancel := context.WithTimeout(ctx, trackTimeout)
		defer cancel()

		if t.Field == deckindex.FieldUser {
			return s.sharedDecks(ctx, t.Value)
		}

		if u == nil {
			return nil, nil
		}

		ids, err := s.track.store.Match(ctx, u.ID, t)
		if err != nil {
			s.log.Warn("match a user term", "error", err)

			return nil, errTracking
		}

		return ids, nil
	}
}

// signInHint returns the sign-in link of a search page when the query has
// a user term of the reader (not user:) and the reader is not signed in.
func (s *Server) signInHint(ctx context.Context, q string) string {
	if !s.trackOn() || person(ctx) != nil {
		return ""
	}

	pq, err := s.index().Parse(q)
	if err != nil || !slices.ContainsFunc(deckindex.UserTerms(pq), personal) {
		return ""
	}

	return s.track.auth.SignInURL(web.Origin + web.SearchURL(q))
}

// mineFacets returns the "My decks" list of the sidebar: user:me and the
// tags of the reader.
func (s *Server) mineFacets(ctx context.Context, src string) []web.Facet {
	u := person(ctx)
	if u == nil || !s.trackOn() {
		return nil
	}

	x := s.index()
	q, err := x.Parse(src)

	if err != nil {
		return nil
	}

	facet := func(term, label string) web.Facet {
		field, value, _ := strings.Cut(term, ":")
		state, _, _ := facetState(x, q, field, value)

		return web.Facet{
			Term: term, Label: label, N: -1,
			Active: state == stateActive, Excluded: state == stateExcluded,
			URL: web.SearchURL(toggleFacet(x, src, term)),
		}
	}

	mine := facet("is:mine", "Mine")

	// The canonical query of the search writes is:mine as user:me, so the
	// chip stands for that term too.
	if !mine.Active && !mine.Excluded {
		if alt := facet(deckindex.FieldUser+":me", "Mine"); alt.Active || alt.Excluded {
			mine = alt
		}

		// A committed user:me is user:<name> for a person who shares.
		if own := deckindex.FieldUser + ":" + u.Username; u.Username != "" &&
			!mine.Active && !mine.Excluded {
			if named := facet(own, "Mine"); named.Active || named.Excluded {
				mine = named
			}
		}
	}

	out := []web.Facet{mine}

	p, _ := s.page(ctx, u.ID)
	for _, t := range orderedTags(p) {
		out = append(out, facet(deckindex.FieldMyTag+":"+t.Name, t.Name))
	}

	return out
}

// allow reports whether a person can make one more change now.
func (s *Server) allow(userID string) bool {
	return s.limit(s.track.limiters, userID, writesPerMinute, writeBurst)
}

// allowLocate reports whether a person can make one more location write now.
func (s *Server) allowLocate(userID string) bool {
	return s.limit(s.track.locators, userID, locatesPerMinute, locateBurst)
}

// allowRead reports whether a person can make one more big read now.
func (s *Server) allowRead(userID string) bool {
	return s.limit(s.track.readers, userID, readsPerMinute, readBurst)
}

// limit takes one token of the limiter of a person in m.
func (s *Server) limit(m map[string]*rate.Limiter, userID string, perMinute, burst int) bool {
	t := s.track

	t.lmu.Lock()
	defer t.lmu.Unlock()

	l := m[userID]
	if l == nil {
		if len(m) >= maxLimiters {
			clear(m)
		}

		l = rate.NewLimiter(rate.Every(time.Minute/time.Duration(perMinute)), burst)
		m[userID] = l
	}

	return l.AllowN(s.now(), 1)
}

// ownSignals are the Datastar signals of the new tag box.
type ownSignals struct {
	Tag string `json:"ownTag"`
}

// ownChange makes one change of the chips of the reader on a deck: mark,
// unmark, tag or untag. It sends the chips again, and never the note box,
// so a change does not undo what the reader types in the note.
func (s *Server) ownChange(w http.ResponseWriter, r *http.Request) {
	id, ok := deckID(r)
	if !ok || !s.trackOn() || !s.index().Has(id) {
		http.NotFound(w, r)

		return
	}

	ctx := r.Context()
	u := person(ctx)

	if u == nil {
		http.Error(w, "sign in first", http.StatusUnauthorized)

		return
	}

	var sig ownSignals
	if err := datastar.ReadSignals(r, &sig); err != nil {
		http.Error(w, "bad signals", http.StatusBadRequest)

		return
	}

	tag := r.URL.Query().Get("tag")
	if tag == "" {
		tag = sig.Tag
	}

	err := s.applyOwn(ctx, u, id, r.URL.Query().Get("op"), tag)

	v := s.ownView(ctx, id, trackTimeout)
	if err != nil {
		v.Err = s.changeError(err)
	}

	sse := datastar.NewSSE(w, r)
	s.send(sse.PatchElementTempl(web.OwnChips(v)), "the chips")
	s.send(sse.PatchElementTempl(web.DeckMine(v)), "the Mine button of the title")

	if err == nil {
		s.send(sse.MarshalAndPatchSignals(map[string]any{"ownTag": "", "ownAdding": false}),
			"the chip signals")
	}
}

// applyOwn makes one change of the chips.
func (s *Server) applyOwn(ctx context.Context, u *client.User, id, op, tag string) error {
	if !s.allow(u.ID) {
		return errWriteLimit
	}

	ctx, cancel := context.WithTimeout(ctx, trackTimeout)
	defer cancel()

	p := personOf(u)
	st := s.track.store

	switch op {
	case "mark":
		return st.SetMine(ctx, p, id, true)
	case "unmark":
		return st.SetMine(ctx, p, id, false)
	case "tag":
		return st.AddTag(ctx, p, id, tag)
	case "pick":
		// A chip: the tag exists, so its label stays as the store has it.
		return st.PickTag(ctx, p, id, tag)
	case "untag":
		return st.RemoveTag(ctx, u.ID, id, tag)
	}

	return nil
}

// noteSave keeps the note of the reader on a deck. decks.js posts the text
// of the box as text/plain while the reader types. The answer is 204, or a
// short text that says what went wrong. It never has the note, so it
// cannot undo what the reader typed after the post.
func (s *Server) noteSave(w http.ResponseWriter, r *http.Request) {
	id, ok := deckID(r)
	if !ok || !s.trackOn() || !s.index().Has(id) {
		http.NotFound(w, r)

		return
	}

	w.Header().Set("Cache-Control", "private, no-store")

	u := person(r.Context())
	if u == nil {
		plainError(w, http.StatusUnauthorized, "Sign in again to save the note.")

		return
	}

	raw, err := io.ReadAll(io.LimitReader(r.Body, maxNoteBody+1))
	if err != nil {
		plainError(w, http.StatusBadRequest, "The note did not arrive. Try again.")

		return
	}

	note, err := tracking.CheckNote(string(raw))
	if errors.Is(err, tracking.ErrBadNote) {
		plainError(w, http.StatusBadRequest, capitalize(tracking.ErrBadNote.Error())+".")

		return
	}

	if len(raw) > maxNoteBody || !utf8.Valid(raw) || err != nil {
		plainError(
			w,
			http.StatusRequestEntityTooLarge,
			capitalize(tracking.ErrLongNote.Error())+".",
		)

		return
	}

	if !s.allow(u.ID) {
		plainError(w, http.StatusTooManyRequests, capitalize(errWriteLimit.Error())+".")

		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), trackTimeout)
	defer cancel()

	if err := s.track.store.SetNote(
		ctx,
		personOf(u),
		id,
		note,
	); err != nil {
		s.log.Warn("save the note", "error", err)
		plainError(w, http.StatusServiceUnavailable, "The note did not save. Try again later.")

		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// plainError answers a short text for decks.js to show.
func plainError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, msg)
}

// changeError returns the text of a failed change. A limit of the store
// says what to do. Another error is logged.
func (s *Server) changeError(err error) string {
	for _, known := range []error{
		tracking.ErrBadTag, tracking.ErrLongNote, tracking.ErrBadNote, tracking.ErrDeckTags,
		tracking.ErrTooManyTag, tracking.ErrTooMany, errWriteLimit, tracking.ErrNoUsername,
		tracking.ErrFieldName, tracking.ErrFieldKind, tracking.ErrFieldExists,
		tracking.ErrNoField, tracking.ErrTooManyFld, tracking.ErrFieldNumber,
		tracking.ErrFieldText, tracking.ErrFieldConvert, tracking.ErrBadLabel, tracking.ErrNoPref, tracking.ErrFieldLocation,
		tracking.ErrFieldWinRate, tracking.ErrSyncMode,
	} {
		if errors.Is(err, known) {
			return capitalize(known.Error()) + "."
		}
	}

	s.log.Warn("change the deck data", "error", err)

	return "The change did not save. Try again later."
}

// ownView reads the deck data of the reader and the owners of a deck, in
// at most wait.
func (s *Server) ownView(ctx context.Context, id string, wait time.Duration) web.OwnView {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()

	st := s.track.store
	v := web.OwnView{DeckID: id}

	owners, total, err := st.Owners(ctx, id, maxOwners)
	if err != nil {
		s.log.Warn("read the owners", "error", err)
	}

	for _, o := range owners {
		v.Owners = append(v.Owners, ownerView(o))
	}

	v.MoreOwners = max(total-len(owners), 0)

	u := person(ctx)
	if u == nil {
		return v
	}

	v.User = true
	v.UserID = u.ID

	p, err := s.page(ctx, u.ID, id)
	if err != nil {
		v.Err = "Your deck data is not available now. Try again later."
	}

	d := p.Decks[id]
	v.Mine, v.Note = d.Mine, d.Note
	v.Tags = tracking.InOrder(d.Tags, p.TagOrder, tracking.TagKey)
	v.Prefs = viewPrefs(p.Prefs)
	v.Fields = deckFields(p, id)
	v.FieldOrder = p.FieldOrder
	v.Sync, v.Record = syncView(p), recordView(p, id)

	for _, t := range orderedTags(p) {
		v.AllTags = append(v.AllTags, t.Name)
	}

	return v
}

// ownerName is the name of an owner in the badge.
func ownerName(n string) string {
	if n == "" {
		return "a player"
	}

	return n
}

// accountView reads the deck data settings of the reader.
func (s *Server) accountView(ctx context.Context) apiAccountState {
	u := person(ctx)
	v := apiAccountState{Tags: []web.TagCount{}}

	ctx, cancel := context.WithTimeout(ctx, trackTimeout)
	defer cancel()

	// A new user name on the login service reaches the profile and the
	// owner badges here, before the next write.
	if err := s.track.store.KeepPerson(ctx, personOf(u)); err != nil {
		s.log.Warn("keep the person", "error", err)
	}

	p, _, err := s.track.store.Profile(ctx, u.ID)
	if err != nil {
		s.log.Warn("read the profile", "error", err)

		v.Error = "Your deck data is not available now. Try again later."
	}

	v.Share, v.Decks = p.Share, p.Decks

	ctx = s.withPage(ctx, trackTimeout)
	page, _ := s.page(ctx, u.ID)

	for _, t := range page.Tags {
		v.Tags = append(v.Tags, web.TagCount{Name: t.Name, Decks: t.Decks})
	}

	v.Fields = s.myFields(ctx)

	return v
}

// myFields returns the custom fields of the signed-in reader, or nil.
func (s *Server) myFields(ctx context.Context) []web.FieldCount {
	u := person(ctx)
	if u == nil || !s.trackOn() {
		return nil
	}

	p, _ := s.page(ctx, u.ID)
	fields := tracking.InOrder(p.Fields, p.FieldOrder,
		func(f tracking.Field) string { return f.Name })

	out := make([]web.FieldCount, 0, len(fields))
	for _, f := range fields {
		out = append(out, web.FieldCount{
			Name: f.Name, Label: f.Label, Number: f.Kind == tracking.KindNumber, Decks: f.Decks,
		})
	}

	return out
}

// accountArgs are the arguments of a change of the account page: the op and
// the tag, the field and the new name or kind that it needs.
type accountArgs struct {
	Op    string `json:"op"`
	Tag   string `json:"tag,omitempty"`
	To    string `json:"to,omitempty"`
	Field string `json:"field,omitempty"`
	Kind  string `json:"kind,omitempty"`
}

// accountOp applies one change of the account page. It returns the text
// for the reader.
func (s *Server) accountOp(
	ctx context.Context,
	u *client.User,
	a accountArgs,
) (string, error) {
	if !s.allow(u.ID) {
		return "", errWriteLimit
	}

	wctx, cancel := context.WithTimeout(ctx, trackTimeout)
	defer cancel()

	p := personOf(u)
	st := s.track.store

	switch a.Op {
	case "share":
		return "Sharing is on.", st.SetShare(wctx, p, true)
	case "unshare":
		return "Sharing is off.", st.SetShare(wctx, p, false)
	case "rename":
		return "Tag renamed.", st.RenameTag(wctx, u.ID, a.Tag, a.To)
	case "deltag":
		return "Tag removed from all its decks.", st.DeleteTag(wctx, u.ID, a.Tag)
	case "addfield":
		return "Detail added.", st.AddField(wctx, p, a.Field, a.Kind)
	case "renamefield":
		return "Detail renamed.", st.RenameField(wctx, u.ID, a.Field, a.To)
	case "delfield":
		return "Detail deleted.", st.DeleteField(wctx, u.ID, a.Field)
	case "delete":
		return "Your deck data is deleted.", st.Delete(wctx, u.ID)
	}

	return "", errUnknownOp
}

// profilePage is the public page of the decks of a person: /u/<user name>.
// A person who shares their decks and has a user name has a page. A person
// without one sees their own page at /u/<user ID>. An old /u/<user ID> link
// moves to the user name, and is not found for a person who does not share.
func (s *Server) profilePage(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("id")
	if !s.trackOn() || key == "" {
		s.notFoundWith(w, r, "")

		return
	}

	ctx := r.Context()
	u := person(ctx)

	pctx, cancel := context.WithTimeout(ctx, trackTimeout)
	defer cancel()

	id, p, ok, err := s.profileOf(pctx, key)
	if err != nil {
		s.log.Warn("read the profile", "error", err)
	}

	self := u != nil && ((ok && u.ID == id) || u.ID == key ||
		(u.Username != "" && strings.EqualFold(u.Username, key)))
	public := ok && p.Share && p.Username != ""

	switch {
	case public && key != p.Username:
		http.Redirect(w, r, web.ProfileURL(p.Username), http.StatusMovedPermanently)

		return
	// A hidden profile gets the 404 page without its name as the query.
	case !public && !self:
		s.notFoundWith(w, r, "")

		return
	case self:
		if p.Username == "" {
			p.Username = u.Username
		}
	}

	v := web.ProfileView{Key: key, Username: p.Username, Self: self, Share: public}

	// The page is the search of the user's decks. Only the person sees
	// their own decks without sharing, so their query is user:me.
	v.Query = "user:me"
	if public {
		v.Query = "user:" + p.Username
	}

	res, err := s.search(pctx, v.Query, 0, web.FirstPageSize)
	if err != nil {
		s.log.Warn("list the decks of a profile", "error", err)
	} else {
		v.Total = res.Total
	}

	ctx = s.withPage(ctx, trackTimeout, resultIDs(res)...)
	v.Chrome = s.chrome(w, r.WithContext(ctx))
	v.Results = s.results(ctx, v.Query, res, err, v.Lang)
	s.render(w, r, http.StatusOK, web.ProfilePage(v))
}

// profileOf reads the profile of a /u/ path part: a user ID, or the user
// name of a person who shares their decks.
func (s *Server) profileOf(
	ctx context.Context,
	key string,
) (string, tracking.Profile, bool, error) {
	if tracking.ValidID(key) {
		p, ok, err := s.track.store.Profile(ctx, key)

		return key, p, ok, err
	}

	return s.track.store.Shared(ctx, key)
}

// errNoSharer is the error of a user: term for a person who does not share
// their decks, or who does not exist. The two look the same.
type errNoSharer string

func (e errNoSharer) Error() string {
	return "no one with the user name " + string(e) + " shares their decks"
}

// sharedDecks returns the decks of a user: term.
func (s *Server) sharedDecks(ctx context.Context, name string) ([]string, error) {
	id, _, ok, err := s.track.store.Shared(ctx, name)
	if err != nil {
		s.log.Warn("read the shared person", "error", err)

		return nil, errTracking
	}

	if !ok {
		return nil, errNoSharer(name)
	}

	ids, err := s.track.store.Match(
		ctx,
		id,
		deckindex.UserTerm{Field: query.FlagField, Value: deckindex.FlagMine},
	)
	if err != nil {
		s.log.Warn("match a user term", "error", err)

		return nil, errTracking
	}

	return ids, nil
}

// cors answers CORS for the account page of keyforge.cards, with
// credentials. A nil handler answers a preflight.
func (s *Server) cors(next http.Handler) http.Handler {
	policy := client.OriginPolicy{Origins: []string{accountOrigin}}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Add("Vary", "Origin")

		if o := r.Header.Get("Origin"); policy.Allows(o) {
			h.Set("Access-Control-Allow-Origin", o)
			h.Set("Access-Control-Allow-Credentials", "true")
		}

		if next == nil {
			if h.Get("Access-Control-Allow-Origin") != "" {
				h.Set("Access-Control-Allow-Methods", "GET, PUT, POST")
				h.Set("Access-Control-Allow-Headers", "Content-Type")
				h.Set("Access-Control-Max-Age", "600")
			}

			w.WriteHeader(http.StatusNoContent)

			return
		}

		next.ServeHTTP(w, r)
	})
}

// sharing is the body of the sharing endpoint.
type sharing struct {
	Share bool `json:"share"`
}

// apiSharing answers the sharing setting of the reader as JSON, for the
// account page of keyforge.cards: {"share": false}.
func (s *Server) apiSharing(w http.ResponseWriter, r *http.Request) {
	u, ok := s.apiPerson(w, r)
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), trackTimeout)
	defer cancel()

	p, _, err := s.track.store.Profile(ctx, u.ID)
	if err != nil {
		s.log.Warn("read the sharing", "error", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "unavailable"})

		return
	}

	writeJSON(w, http.StatusOK, sharing{Share: p.Share})
}

// apiSetSharing sets the sharing setting of the reader: {"share": true}.
func (s *Server) apiSetSharing(w http.ResponseWriter, r *http.Request) {
	u, ok := s.apiPerson(w, r)
	if !ok {
		return
	}

	var body sharing

	raw, err := io.ReadAll(io.LimitReader(r.Body, maxAPIBody))
	if err != nil || json.Unmarshal(raw, &body) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_body"})

		return
	}

	if !s.allow(u.ID) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too_many"})

		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), trackTimeout)
	defer cancel()

	if err := s.track.store.SetShare(
		ctx,
		personOf(u),
		body.Share,
	); err != nil {
		if errors.Is(err, tracking.ErrNoUsername) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "no_username"})

			return
		}

		s.log.Warn("set the sharing", "error", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "unavailable"})

		return
	}

	writeJSON(w, http.StatusOK, body)
}

// apiPerson returns the signed-in person of an API request, or answers 401
// as the login API does.
func (s *Server) apiPerson(w http.ResponseWriter, r *http.Request) (*client.User, bool) {
	if !s.trackOn() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "off"})

		return nil, false
	}

	u := person(r.Context())
	if u != nil {
		return u, true
	}

	if client.StateFrom(r.Context()) == client.Expired {
		writeJSON(w, http.StatusUnauthorized,
			map[string]string{"error": "expired", "refresh": s.track.auth.RefreshFetchURL()})
	} else {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "signed_out"})
	}

	return nil, false
}

// writeJSON writes a JSON answer that no cache keeps.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// reader returns the sign-in state of the reader for the header. A route
// behind withUser knows it: the session cookie lives as long as the
// session, so a request without a valid cookie is signed out. Another route
// does not read the session, and the browser shows the state that it
// knows.
func (s *Server) reader(r *http.Request) *layout.Reader {
	ctx := r.Context()
	if !s.trackOn() || ctx.Value(sessionRead{}) == nil {
		return nil
	}

	u := person(ctx)
	if u == nil {
		if client.StateFrom(ctx) == client.Expired {
			return nil
		}

		return &layout.Reader{}
	}

	return &layout.Reader{
		SignedIn:   true,
		Name:       u.Name,
		Image:      u.Avatar.ImageURL(),
		Style:      u.Avatar.ImageStyle(),
		Admin:      u.Admin,
		AccountURL: s.track.auth.AccountURL(),
	}
}

// sessionRead marks a request whose session withUser read.
type sessionRead struct{}

// addMarks adds the Mine mark, the tags, the details and the note of the signed-in reader
// to the deck previews. A store error leaves the previews without them.
func (s *Server) addMarks(ctx context.Context, views []web.DeckView) {
	u := person(ctx)
	if u == nil || !s.trackOn() || len(views) == 0 {
		return
	}

	ids := make([]string, len(views))
	for i := range views {
		ids[i] = views[i].ID
	}

	p, err := s.page(ctx, u.ID, ids...)
	if err != nil {
		return
	}

	prefs, own := p.Prefs, fieldNames(p)

	var places map[string][]tracking.LocationText
	if prefs.Location {
		places = p.Locations
	}

	for i := range views {
		views[i].CanMark = prefs.Mine

		if m, ok := p.Decks[views[i].ID]; ok {
			// A field that the reader hides is not on the tile either.
			views[i].Mine = m.Mine && prefs.Mine

			// A field that the reader hides is not on the tile either.
			if prefs.Tags {
				views[i].MyTags = tracking.InOrder(m.Tags, p.TagOrder, tracking.TagKey)
			}

			if prefs.Notes {
				views[i].MyNote = m.Note
			}
		}

		views[i].MyDetails = tileLocations(
			places[views[i].ID],
			own,
			prefs.LocationLabel,
		)

		for _, f := range p.Values[views[i].ID] {
			if !prefs.Details {
				break
			}

			views[i].MyDetails = append(views[i].MyDetails,
				web.Detail{Key: f.Name, Label: f.Label, Value: f.String()})
		}

		views[i].MyDetails = orderFields(views[i].MyDetails, p.FieldOrder,
			func(d web.Detail) (string, bool) { return d.Key, d.Location })
	}
}

// personal reports whether a user term reads the data of the reader. The
// user: term reads the shared decks of another person.
func personal(t deckindex.UserTerm) bool { return t.Field != deckindex.FieldUser }

// apiAccountState is the deck data settings of the reader, for the account
// page of keyforge.cards.
type apiAccountState struct {
	Share  bool             `json:"share"`
	Decks  int              `json:"decks"`
	Tags   []web.TagCount   `json:"tags"`
	Fields []web.FieldCount `json:"fields"`
	Saved  string           `json:"saved,omitempty"`
	Error  string           `json:"error,omitempty"`
}

// apiAccount is GET /api/account: the tags, the details and the sharing
// setting of the reader.
func (s *Server) apiAccount(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.apiPerson(w, r); !ok {
		return
	}

	writeJSON(w, http.StatusOK, s.accountView(r.Context()))
}

// apiAccountChange is POST /api/account: one change of the account page,
// as accountArgs. The answer is the new state, with the error text of a
// change that did not save.
func (s *Server) apiAccountChange(w http.ResponseWriter, r *http.Request) {
	u, ok := s.apiPerson(w, r)
	if !ok {
		return
	}

	var a accountArgs

	raw, err := io.ReadAll(io.LimitReader(r.Body, maxAPIBody))
	if err != nil || json.Unmarshal(raw, &a) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_body"})

		return
	}

	saved, err := s.accountOp(r.Context(), u, a)
	out := s.accountView(r.Context())
	out.Saved = saved

	status := http.StatusOK

	switch {
	case errors.Is(err, errUnknownOp):
		status, out.Saved, out.Error = http.StatusBadRequest, "", "Unknown change."
	case errors.Is(err, errWriteLimit):
		status, out.Saved, out.Error = http.StatusTooManyRequests, "", s.changeError(err)
	case err != nil:
		status, out.Saved, out.Error = http.StatusBadRequest, "", s.changeError(err)
	}

	writeJSON(w, status, out)
}

// tileLocations returns the rows of the location fields of a deck for its tile:
// the fields that have a text. A detail that the person made with the name of
// a location field keeps that name, so the built-in field is not on the tile
// then (own has the names of the details of the person).
func tileLocations(
	places []tracking.LocationText,
	own map[string]bool,
	label string,
) []web.Detail {
	var out []web.Detail

	for _, l := range places {
		if l.Text == "" || own[l.Key] {
			continue
		}

		out = append(out, web.Detail{
			Key: l.Key, Label: locationLabel(label, l.Key), Value: l.Text, Location: true,
		})
	}

	return out
}

// starChange marks or unmarks a deck from the star of a deck preview. It
// answers 204, or a short text with an error status for decks.js to show.
func (s *Server) starChange(w http.ResponseWriter, r *http.Request) {
	id, ok := deckID(r)
	if !ok || !s.trackOn() || !s.index().Has(id) {
		http.NotFound(w, r)

		return
	}

	w.Header().Set("Cache-Control", "private, no-store")

	u := person(r.Context())
	if u == nil {
		plainError(w, http.StatusUnauthorized, "Sign in again to mark the deck.")

		return
	}

	op := r.URL.Query().Get("op")
	if op != "mark" && op != "unmark" {
		plainError(w, http.StatusBadRequest, "Unknown change.")

		return
	}

	switch err := s.applyOwn(r.Context(), u, id, op, ""); {
	case errors.Is(err, errWriteLimit):
		plainError(w, http.StatusTooManyRequests, s.changeError(err))
	case err != nil:
		plainError(w, http.StatusConflict, s.changeError(err))
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// prefChange shows or hides a part of the deck pages from the Display
// dialog: name is a pref of tracking (mine, tags, details, notes), show is 1
// or 0. It answers 204, or a short text with an error status.
func (s *Server) prefChange(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")

	u := person(r.Context())
	if u == nil || !s.trackOn() {
		plainError(w, http.StatusUnauthorized, "Sign in again to save the setting.")

		return
	}

	name := r.URL.Query().Get("name")
	if name != tracking.PrefMine && name != tracking.PrefTags &&
		name != tracking.PrefDetails && name != tracking.PrefNotes {
		plainError(w, http.StatusBadRequest, "Unknown setting.")

		return
	}

	if !s.allow(u.ID) {
		plainError(w, http.StatusTooManyRequests, capitalize(errWriteLimit.Error())+".")

		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), trackTimeout)
	defer cancel()

	if err := s.track.store.SetPref(
		ctx,
		personOf(u),
		name,
		r.URL.Query().Get("show") == "1",
	); err != nil {
		plainError(w, http.StatusConflict, s.changeError(err))

		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// prefsView answers the switches of the account for the Display dialog, as
// an HTML part, or 204 for a reader without a session.
func (s *Server) prefsView(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")

	u := person(r.Context())
	if u == nil || !s.trackOn() {
		w.WriteHeader(http.StatusNoContent)

		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), trackTimeout)
	defer cancel()

	p, err := s.track.store.Prefs(ctx, u.ID)
	if err != nil {
		s.log.Warn("read the settings", "error", err)
		w.WriteHeader(http.StatusServiceUnavailable)

		return
	}

	s.render(w, r, http.StatusOK, web.ViewPrefs(viewPrefs(p)))
}
