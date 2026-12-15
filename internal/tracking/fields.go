package tracking

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/query"
)

// The kinds of a custom deck field.
const (
	// KindNumber is a whole number, with - and + buttons on the deck page.
	KindNumber = "number"
	// KindText is a short text.
	KindText = "text"
)

// The limits of the custom deck fields of one person.
const (
	// MaxFields is the most custom fields of one person.
	MaxFields = 12
	// MaxFieldText is the most characters of the value of a text field.
	MaxFieldText = 32
)

// The errors of a custom field write that the limits refuse.
var (
	ErrFieldName = errors.New(
		"a field name has 1 to 24 lowercase letters and _ only, and is not tag, tags, note or notes",
	)
	ErrFieldKind   = errors.New("a field is a number or a text")
	ErrFieldExists = errors.New("you have a field with that name")
	ErrNoField     = errors.New("you have no field with that name")
	ErrTooManyFld  = errors.New("you have the most fields: delete a field first")
	ErrFieldNumber = errors.New("the value of a number field is a whole number")
	ErrFieldText   = errors.New("the value of a text field has at most 32 characters")
)

// Field is a custom deck field of a person, with the number of decks that
// have a value of it.
type Field struct {
	Name  string
	Kind  string
	Decks int
}

// FieldValue is a custom field of a person and its value on one deck.
type FieldValue struct {
	Name string
	Kind string
	// Set is false for a deck without a value of the field.
	Set  bool
	Num  int
	Text string
}

// String returns the value as the search and the form write it.
func (v FieldValue) String() string {
	switch {
	case !v.Set:
		return ""
	case v.Kind == KindNumber:
		return strconv.Itoa(v.Num)
	default:
		return v.Text
	}
}

// NormalizeFieldName returns the stored form of a field name: lower case,
// with _ for each run of spaces. It returns ErrFieldName for a name that the
// search cannot read.
func NormalizeFieldName(name string) (string, error) {
	n := strings.Join(strings.Fields(strings.ToLower(name)), "_")
	n = strings.TrimPrefix(n, deckindex.MyPrefix)

	if !deckindex.CustomFieldName(n) {
		return "", ErrFieldName
	}

	return n, nil
}

// checkKind returns ErrFieldKind for a kind that is not a field kind.
func checkKind(kind string) error {
	if kind != KindNumber && kind != KindText {
		return ErrFieldKind
	}

	return nil
}

// parseValue returns the stored value of a field: a number for a number
// field, or the text without the spaces at the ends. ok is false for an
// empty value, which removes the value.
func parseValue(kind, value string) (num int, text string, ok bool, err error) {
	v := strings.TrimSpace(value)
	if v == "" {
		return 0, "", false, nil
	}

	if kind == KindNumber {
		n, err := strconv.Atoi(v)
		if err != nil || n < math.MinInt32 || n > math.MaxInt32 {
			return 0, "", false, ErrFieldNumber
		}

		return n, "", true, nil
	}

	if utf8.RuneCountInString(v) > MaxFieldText {
		return 0, "", false, ErrFieldText
	}

	return 0, v, true, nil
}

// fieldMatch reports whether a value of a field matches a custom field term
// of a query:
//
//   - my.x: (an empty value) matches each deck with a value.
//   - my.x:text and my.x=text match a text field as "contains" and
//     "equals", in any case, and a number field as "equals".
//   - my.x!=v matches a value that is not v.
//   - my.x>=n compares a number field. A text field never matches it.
func fieldMatch(v FieldValue, t deckindex.UserTerm) bool {
	if !v.Set {
		return false
	}

	if t.Count {
		return v.Kind == KindNumber && compare(v.Num, t.Op, t.Num)
	}

	want := strings.TrimSpace(t.Value)
	if want == "" {
		return t.Op != query.OpNe
	}

	var eq bool

	if v.Kind == KindNumber {
		n, err := strconv.Atoi(want)
		eq = err == nil && n == v.Num
	} else {
		have := strings.ToLower(v.Text)
		w := strings.ToLower(want)

		if t.Op == query.OpHas {
			return strings.Contains(have, w)
		}

		eq = have == w
	}

	if t.Op == query.OpNe {
		return !eq
	}

	return eq
}

// compare compares a number with the number of a term.
func compare(n int, op query.Op, want int) bool {
	switch op {
	case query.OpLt:
		return n < want
	case query.OpLe:
		return n <= want
	case query.OpGt:
		return n > want
	case query.OpGe:
		return n >= want
	}

	return false
}

// customName returns the stored field name of a custom field term, and
// false for another user term.
func customName(t deckindex.UserTerm) (string, bool) {
	return strings.CutPrefix(t.Field, deckindex.MyPrefix)
}
