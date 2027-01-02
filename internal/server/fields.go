package server

import (
	"cmp"
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/starfederation/datastar-go/datastar"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
	"github.com/dmikalova/keyforge-decks/internal/web"
)

// deckFields returns the custom fields of a person with their values on a
// deck, and the location fields if the person shows them, in the order of the
// person (orderFields).
func deckFields(p tracking.Page, deckID string) []web.FieldView {
	values := make(map[string]string, len(p.Values[deckID]))
	for _, v := range p.Values[deckID] {
		values[v.Name] = v.String()
	}

	out := make([]web.FieldView, 0, len(p.Fields)+1)

	if p.Prefs.Location {
		out = append(out, locationFields(p, deckID)...)
	}

	if r := recordView(p, deckID); r != nil && p.Prefs.Record {
		out = append(out, web.FieldView{
			Name:   web.RecordKey,
			Label:  cmp.Or(p.Prefs.RecordLabel, "Win rate"),
			Value:  r.Text(),
			Record: true,
		})
	}

	for _, f := range p.Fields {
		out = append(out, web.FieldView{
			Name:   f.Name,
			Label:  f.Label,
			Number: f.Kind == tracking.KindNumber,
			Value:  values[f.Name],
		})
	}

	return orderFields(out, p.FieldOrder,
		func(f web.FieldView) (string, bool) { return f.Name, f.Location })
}

// locationFields returns the location fields of a deck: Location, and a field
// for each clone. A detail that the person made with the name of a location
// field (location, or location_clone_1 from before the names were taken) keeps
// that name, so the built-in field does not show then.
func locationFields(p tracking.Page, deckID string) []web.FieldView {
	own := fieldNames(p)

	var out []web.FieldView

	for _, l := range p.Locations[deckID] {
		if own[l.Key] {
			continue
		}

		out = append(out, web.FieldView{
			Name:     l.Key,
			Label:    locationLabel(p.Prefs.LocationLabel, l.Key),
			Value:    l.Text,
			Location: true,
		})
	}

	return out
}

// locationLabel is the name of a location field: the name that the person
// gave the Location field, and "<name> (clone 2)" for the field of a clone.
func locationLabel(label, key string) string {
	label = cmp.Or(label, "Location")

	if key == tracking.LocationKey {
		return label
	}

	n := strconv.Itoa(tracking.CloneNumber(key))

	return label + " (clone " + n + ")"
}

// fieldChange sets a custom field of the reader on a deck: value= sets the
// value ("" removes it), and add= adds to a number field. It sends the
// fields again after an add or an error. A saved value sends nothing, because
// the reader can still be typing in the box, and the page already shows it.
func (s *Server) fieldChange(w http.ResponseWriter, r *http.Request) {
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

	q := r.URL.Query()
	err := s.setField(ctx, u.ID, personOf(u), id, q.Get("name"), q.Get("value"), q.Get("add"))

	sse := datastar.NewSSE(w, r)

	if err == nil && q.Get("add") == "" {
		return
	}

	v := web.OwnView{DeckID: id, User: true}

	p, _ := s.page(ctx, u.ID, id)
	v.Prefs, v.Fields = viewPrefs(p.Prefs), deckFields(p, id)
	v.Sync = syncView(p)

	if err != nil {
		v.FieldErr = s.changeError(err)
		v.FieldErrName = q.Get("name")
	}

	s.send(sse.PatchElementTempl(web.OwnFields(v)), "the fields")
}

// setField keeps one value of a custom field. An add= reads the value
// first, so a deck without a value starts at 0.
func (s *Server) setField(
	ctx context.Context,
	userID string,
	p tracking.Person,
	deckID, name, value, add string,
) error {
	if !s.allow(userID) {
		return errWriteLimit
	}

	ctx, cancel := context.WithTimeout(ctx, trackTimeout)
	defer cancel()

	st := s.track.store

	if add != "" {
		n, err := strconv.Atoi(add)
		if err != nil {
			return tracking.ErrFieldNumber
		}

		fields, err := st.DeckFields(ctx, userID, deckID)
		if err != nil {
			return err
		}

		i := slices.IndexFunc(fields, func(f tracking.FieldValue) bool { return f.Name == name })

		switch {
		case i < 0:
			return tracking.ErrNoField
		case fields[i].Kind != tracking.KindNumber:
			return tracking.ErrFieldNumber
		}

		value = strconv.Itoa(fields[i].Num + n)
	}

	if tracking.IsLocationKey(name) {
		// A detail that the person made with the name location keeps it.
		fields, err := st.DeckFields(ctx, userID, deckID)
		if err != nil {
			return err
		}

		if !slices.ContainsFunc(
			fields,
			func(f tracking.FieldValue) bool { return f.Name == name },
		) {
			return st.SetLocationText(ctx, p, deckID, name, value)
		}
	}

	return st.SetFieldValue(ctx, p, deckID, name, value)
}

// manageSignals are the Datastar signals of the tags and fields dialog.
type manageSignals struct {
	Tag       string `json:"ownTag"`
	FieldName string `json:"fieldName"`
	FieldKind string `json:"fieldKind"`
}

// manageChange makes one change in the tags and fields dialog of a deck
// page: add a tag to the deck, rename or delete a tag, or add, rename or
// delete a field. It sends the dialog, the chips and the fields again.
func (s *Server) manageChange(w http.ResponseWriter, r *http.Request) {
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

	var sig manageSignals
	if err := datastar.ReadSignals(r, &sig); err != nil {
		http.Error(w, "bad signals", http.StatusBadRequest)

		return
	}

	saved, err := s.applyManage(ctx, u.ID, personOf(u), id, r.URL.Query(), sig)

	v := s.ownView(ctx, id, trackTimeout)
	if err != nil {
		v.ManageErr = s.changeError(err)
	} else {
		v.ManageSaved = saved
	}

	sse := datastar.NewSSE(w, r)
	s.send(sse.PatchElementTempl(web.OwnChips(v)), "the chips")
	s.send(sse.PatchElementTempl(web.DeckMine(v)), "the Mine button of the title")
	s.send(sse.PatchElementTempl(web.OwnFields(v)), "the fields")
	s.send(sse.PatchElementTempl(web.OwnManage(v)), "the dialog")

	// The note box binds in decks.js when the page loads, so the note is never
	// patched while it shows: only hiding removes it, and showing it again
	// loads the page again.
	if q := r.URL.Query(); err == nil && q.Get("op") == "pref" &&
		q.Get("name") == tracking.PrefNotes {
		if v.Prefs.Notes {
			s.send(sse.ExecuteScript("location.reload()"), "the reload")
		} else {
			s.send(sse.PatchElementTempl(web.OwnNote(v)), "the note")
		}
	}

	if err == nil {
		s.send(sse.MarshalAndPatchSignals(map[string]any{"ownTag": "", "fieldName": ""}),
			"the dialog signals")
	}
}

// setPref shows or hides a built-in field of the deck page.
func (s *Server) setPref(
	ctx context.Context,
	p tracking.Person,
	name string,
	show bool,
) (string, error) {
	return "Saved.", s.track.store.SetPref(ctx, p, name, show)
}

// setLocationLabel gives the Location field a new name. An empty name goes
// back to "Location".
func (s *Server) setLocationLabel(
	ctx context.Context,
	p tracking.Person,
	label string,
) (string, error) {
	return "Saved.", s.track.store.SetLocationLabel(ctx, p, label)
}

// applyManage makes one change of the dialog and returns its result.
func (s *Server) applyManage(
	ctx context.Context,
	userID string,
	p tracking.Person,
	deckID string,
	q url.Values,
	sig manageSignals,
) (string, error) {
	if !s.allow(userID) {
		return "", errWriteLimit
	}

	ctx, cancel := context.WithTimeout(ctx, trackTimeout)
	defer cancel()

	st := s.track.store

	switch q.Get("op") {
	case "tag":
		return "Tag added.", st.AddTag(ctx, p, deckID, sig.Tag)
	case "rename":
		return "Tag renamed.", st.RenameTag(ctx, userID, q.Get("tag"), q.Get("to"))
	case "deltag":
		return "Tag removed from all its decks.", st.DeleteTag(ctx, userID, q.Get("tag"))
	case "addfield":
		return "Detail added.", st.AddField(ctx, p, cmp.Or(q.Get("field"), sig.FieldName),
			cmp.Or(q.Get("kind"), sig.FieldKind))
	case "editfield":
		return s.editField(ctx, userID, q.Get("field"), q.Get("to"), q.Get("kind"))
	case "renamefield":
		return "Detail renamed.", st.RenameField(ctx, userID, q.Get("field"), q.Get("to"))
	case "delfield":
		return "Detail deleted.", st.DeleteField(ctx, userID, q.Get("field"))
	case "pref":
		return s.setPref(ctx, p, q.Get("name"), q.Get("show") == "1")
	case "locationlabel":
		return s.setLocationLabel(ctx, p, q.Get("to"))
	case "recordlabel":
		return "Saved.", st.SetRecordLabel(ctx, p, q.Get("to"))
	case "syncmode":
		mode := q.Get("to")

		return "Saved.", st.SetSyncSettings(ctx, p, tracking.SyncPatch{ConflictMode: &mode})
	case "syncnotes":
		on := q.Get("show") == "1"

		return "Saved.", st.SetSyncSettings(ctx, p, tracking.SyncPatch{SyncNotes: &on})
	case "order":
		return s.setOrder(ctx, p, q.Get("kind"), strings.Split(q.Get("keys"), "\n"))
	}

	return "", nil
}

// syncView returns the sync settings of a person for the templates.
func syncView(p tracking.Page) web.SyncView {
	return web.SyncView{ConflictMode: p.Sync.ConflictMode, SyncNotes: p.Sync.SyncNotes}
}

// recordView returns the casual record of a person on a deck, or nil.
func recordView(p tracking.Page, deckID string) *web.RecordView {
	r, ok := p.Records[deckID]
	if !ok {
		return nil
	}

	return &web.RecordView{Wins: r.Wins, Losses: r.Losses, Total: r.Total(), Source: r.Source}
}

// viewPrefs returns the deck page settings of a person for the templates.
func viewPrefs(p tracking.ViewPrefs) web.Prefs {
	return web.Prefs{
		Mine: p.Mine, Notes: p.Notes, Tags: p.Tags, Details: p.Details, Record: p.Record,
		Location: p.Location, LocationLabel: p.LocationLabel, RecordLabel: p.RecordLabel,
	}
}
