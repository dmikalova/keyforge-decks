package tracking

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"unicode"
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
		"a detail name has 1 to 32 characters with a letter, digit or emoji, and is not tag or note",
	)
	ErrFieldKind = errors.New("a detail is a text or numeric")
	// ErrFieldLocation is the name of the built-in Location field, for a new detail.
	ErrFieldLocation = errors.New(
		"location is the name of the built-in location field: pick another name",
	)
	// ErrFieldWinRate is the name of the built-in win rate, for a new detail.
	ErrFieldWinRate = errors.New(
		"win rate is the name of the built-in win rate: pick another name",
	)
	ErrFieldExists = errors.New("you have a detail with that name")
	ErrNoField     = errors.New("you have no detail with that name")
	ErrWriteLimit  = errors.New("too many writes: wait a minute")
	ErrTooManyFld  = errors.New("you have the most details: delete a detail first")
	ErrFieldNumber = errors.New("the value of a numeric detail is a whole number")
	ErrFieldText   = errors.New("the value of a text detail is one line of at most 32 characters")
)

// Field is a custom deck field of a person, with the number of decks that
// have a value of it. Name is the search key (my.<name>), and Label the
// name as the person wrote it.
type Field struct {
	Name  string
	Label string
	Kind  string
	Decks int
}

// FieldValue is a custom field of a person and its value on one deck.
type FieldValue struct {
	Name  string
	Label string
	Kind  string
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

// MaxFieldLabel is the most characters of the name of a custom field.
const MaxFieldLabel = 32

// FieldLabel returns the name of a field as the store keeps it, one line
// with single spaces, and its search key (deckindex.FieldKey). It returns
// ErrFieldName for a long name or a name that the search cannot read.
func FieldLabel(name string) (label, key string, err error) {
	label = strings.Join(strings.Fields(name), " ")
	if len(label) >= len(deckindex.MyPrefix) &&
		strings.EqualFold(label[:len(deckindex.MyPrefix)], deckindex.MyPrefix) {
		label = strings.TrimSpace(label[len(deckindex.MyPrefix):])
	}

	if label == "" || utf8.RuneCountInString(label) > MaxFieldLabel ||
		strings.IndexFunc(label, unicode.IsControl) >= 0 {
		return "", "", ErrFieldName
	}

	key = deckindex.FieldKey(label)
	if !deckindex.CustomFieldName(key) {
		return "", "", ErrFieldName
	}

	return label, key, nil
}

// CheckNewKey returns an error for the key of a built-in detail (a location
// field or the win rate), which a new or renamed detail cannot take.
// FieldLabel refuses the keys of the tags and the note.
func CheckNewKey(key string) error {
	switch {
	case IsLocationKey(key):
		return ErrFieldLocation
	case key == WinRateKey:
		return ErrFieldWinRate
	}

	return nil
}

// fieldKey returns the search key of a field that a request names, by its
// name or its key, with or without my.
func fieldKey(name string) string {
	n := strings.TrimSpace(name)
	if len(n) >= len(deckindex.MyPrefix) &&
		strings.EqualFold(n[:len(deckindex.MyPrefix)], deckindex.MyPrefix) {
		n = n[len(deckindex.MyPrefix):]
	}

	return deckindex.FieldKey(n)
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

	if utf8.RuneCountInString(v) > MaxFieldText || strings.IndexFunc(v, unicode.IsControl) >= 0 {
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
//   - my.x!=v matches as my.x=v does, and the index complements it, as for
//     tag:. So my.x!=v finds each deck without the value v, a deck without
//     a value too. An empty != is the same as an empty :.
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
		return true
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
