package server

import (
	"context"
	"net/http"
	"slices"
	"strconv"

	"github.com/starfederation/datastar-go/datastar"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
	"github.com/dmikalova/keyforge-decks/internal/web"
)

// deckFields reads the custom fields of a person with their values on a
// deck. A failed read shows no fields.
func (s *Server) deckFields(ctx context.Context, userID, deckID string) []web.FieldView {
	fields, err := s.track.store.DeckFields(ctx, userID, deckID)
	if err != nil {
		s.log.Warn("read the deck fields", "error", err)

		return nil
	}

	out := make([]web.FieldView, 0, len(fields))
	for _, f := range fields {
		out = append(out, web.FieldView{
			Name: f.Name, Number: f.Kind == tracking.KindNumber, Value: f.String(),
		})
	}

	return out
}

// fieldChange sets a custom field of the reader on a deck: value= sets the
// value ("" removes it), and add= adds to a number field. It sends the
// fields again.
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

	v := web.OwnView{DeckID: id, User: true}

	rctx, cancel := context.WithTimeout(ctx, trackTimeout)
	v.Fields = s.deckFields(rctx, u.ID, id)

	cancel()

	if err != nil {
		v.FieldErr = s.changeError(err)
	}

	sse := datastar.NewSSE(w, r)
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

	return st.SetFieldValue(ctx, p, deckID, name, value)
}
