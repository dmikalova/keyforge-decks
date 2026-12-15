package tracking_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/query"
	"github.com/google/uuid"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

// parseTerm returns the user term of a query of one custom field term.
func parseTerm(t *testing.T, src string) deckindex.UserTerm {
	t.Helper()

	q, err := query.Parse(src, fieldSchema{})
	if err != nil {
		t.Fatalf("Parse(%q): %v", src, err)
	}

	terms := deckindex.UserTerms(q)
	if len(terms) != 1 {
		t.Fatalf("UserTerms(%q) = %v", src, terms)
	}

	return terms[0]
}

// fieldSchema reads any my. field, as the deck schema does.
type fieldSchema struct{}

func (fieldSchema) Field(name string) (query.FieldInfo, bool) {
	return query.FieldInfo{Name: name, Kind: query.KindText, Counted: true}, true
}

func (fieldSchema) Fields() []query.FieldInfo { return nil }

func TestFields(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada, bob := person("Ada"), person("Bob")
			d1, d2, d3 := uuid.NewString(), uuid.NewString(), uuid.NewString()

			must(t, s.AddField(ctx, ada, "Wins", tracking.KindNumber))
			must(t, s.AddField(ctx, ada, "my.location", tracking.KindText))

			if err := s.AddField(
				ctx,
				ada,
				"wins",
				tracking.KindText,
			); !errors.Is(
				err,
				tracking.ErrFieldExists,
			) {
				t.Errorf("AddField(wins) again = %v, want ErrFieldExists", err)
			}

			for _, bad := range []string{"tag", "notes", "wins2", "", "my."} {
				if err := s.AddField(
					ctx,
					ada,
					bad,
					tracking.KindText,
				); !errors.Is(
					err,
					tracking.ErrFieldName,
				) {
					t.Errorf("AddField(%q) = %v, want ErrFieldName", bad, err)
				}
			}

			if err := s.AddField(ctx, ada, "x", "date"); !errors.Is(err, tracking.ErrFieldKind) {
				t.Errorf("AddField(date) = %v, want ErrFieldKind", err)
			}

			must(t, s.SetFieldValue(ctx, ada, d1, "wins", "3"))
			must(t, s.SetFieldValue(ctx, ada, d2, "wins", " 0 "))
			must(t, s.SetFieldValue(ctx, ada, d1, "location", "Box 3"))
			must(t, s.SetFieldValue(ctx, ada, d3, "location", "shelf"))

			if err := s.SetFieldValue(
				ctx,
				ada,
				d1,
				"wins",
				"many",
			); !errors.Is(
				err,
				tracking.ErrFieldNumber,
			) {
				t.Errorf("SetFieldValue(many) = %v, want ErrFieldNumber", err)
			}

			long := "123456789012345678901234567890123"
			if err := s.SetFieldValue(
				ctx,
				ada,
				d1,
				"location",
				long,
			); !errors.Is(
				err,
				tracking.ErrFieldText,
			) {
				t.Errorf("SetFieldValue(long) = %v, want ErrFieldText", err)
			}

			if err := s.SetFieldValue(
				ctx,
				bob,
				d1,
				"wins",
				"1",
			); !errors.Is(
				err,
				tracking.ErrNoField,
			) {
				t.Errorf("SetFieldValue of Bob = %v, want ErrNoField", err)
			}

			got, err := s.DeckFields(ctx, ada.ID, d1)
			must(t, err)

			want := []tracking.FieldValue{
				{Name: "location", Kind: tracking.KindText, Set: true, Text: "Box 3"},
				{Name: "wins", Kind: tracking.KindNumber, Set: true, Num: 3},
			}
			if !slices.Equal(got, want) {
				t.Errorf("DeckFields(d1) = %v, want %v", got, want)
			}

			got, err = s.DeckFields(ctx, ada.ID, d3)
			must(t, err)

			want = []tracking.FieldValue{
				{Name: "location", Kind: tracking.KindText, Set: true, Text: "shelf"},
				{Name: "wins", Kind: tracking.KindNumber},
			}
			if !slices.Equal(got, want) {
				t.Errorf("DeckFields(d3) = %v, want %v", got, want)
			}

			matches := map[string][]string{
				"my.wins>=1":          {d1},
				"my.wins<3":           {d2},
				"my.wins:":            {d1, d2},
				"my.wins:0":           {d2},
				"my.wins=3":           {d1},
				"my.wins!=3":          {d2},
				"my.location:box":     {d1},
				"my.location=box":     nil,
				`my.location="BOX 3"`: {d1},
				"my.location:":        {d1, d3},
				"my.location!=shelf":  {d1},
				"my.location>=1":      nil,
				"my.nothing:":         nil,
			}
			for src, want := range matches {
				got, err := s.Match(ctx, ada.ID, parseTerm(t, src))
				must(t, err)
				slices.Sort(want)

				if !slices.Equal(got, want) {
					t.Errorf("Match(%s) = %v, want %v", src, got, want)
				}
			}

			must(t, s.RenameField(ctx, ada.ID, "location", "box"))

			got2, err := s.Match(ctx, ada.ID, parseTerm(t, "my.box:shelf"))
			must(t, err)

			if !slices.Equal(got2, []string{d3}) {
				t.Errorf("Match(my.box:shelf) after the rename = %v", got2)
			}

			if err := s.RenameField(
				ctx,
				ada.ID,
				"box",
				"wins",
			); !errors.Is(
				err,
				tracking.ErrFieldExists,
			) {
				t.Errorf("RenameField onto wins = %v, want ErrFieldExists", err)
			}

			must(t, s.SetFieldValue(ctx, ada, d1, "box", ""))

			fields, err := s.Fields(ctx, ada.ID)
			must(t, err)

			wantFields := []tracking.Field{
				{Name: "box", Kind: tracking.KindText, Decks: 1},
				{Name: "wins", Kind: tracking.KindNumber, Decks: 2},
			}
			if !slices.Equal(fields, wantFields) {
				t.Errorf("Fields = %v, want %v", fields, wantFields)
			}

			ex, err := s.Export(ctx, ada.ID)
			must(t, err)

			if len(ex.Fields) != 2 || len(ex.FieldValues) != 3 {
				t.Errorf("Export fields = %v, values = %v", ex.Fields, ex.FieldValues)
			}

			must(t, s.DeleteField(ctx, ada.ID, "wins"))

			got3, err := s.Match(ctx, ada.ID, parseTerm(t, "my.wins:"))
			must(t, err)

			if len(got3) != 0 {
				t.Errorf("Match(my.wins:) after the delete = %v", got3)
			}
		})
	}
}

func TestMaxFields(t *testing.T) {
	for kind, s := range stores(t) {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			ada := person("Ada")

			for i := range tracking.MaxFields {
				name := "f_" + string(rune('a'+i))
				must(t, s.AddField(ctx, ada, name, tracking.KindNumber))
			}

			err := s.AddField(ctx, ada, "one_more", tracking.KindNumber)
			if !errors.Is(err, tracking.ErrTooManyFld) {
				t.Errorf("AddField past the limit = %v, want ErrTooManyFld", err)
			}

		})
	}
}
