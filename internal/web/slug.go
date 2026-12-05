package web

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// maxSlug is the most bytes of a deck slug. The slug ends at a word
// boundary before it.
const maxSlug = 80

// latin are the Latin letters that a decomposition does not split into a
// base letter and a mark.
var latin = map[rune]string{
	'ß': "ss", 'æ': "ae", 'œ': "oe", 'ø': "o", 'đ': "d", 'ð': "d",
	'ł': "l", 'þ': "th", 'ı': "i", 'ħ': "h", 'ŋ': "n",
}

// Slug returns the deck name as a URL slug: lowercase ASCII letters and
// digits, with a hyphen between the words. It removes the marks of the
// Latin letters (é is e) and drops the letters of other scripts. It returns
// "" for a name without a Latin letter or a digit.
func Slug(name string) string {
	var b strings.Builder

	gap := false

	for _, r := range norm.NFKD.String(strings.ToLower(name)) {
		switch {
		case unicode.Is(unicode.Mn, r):
			continue
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			gap = word(&b, gap, string(r))
		case latin[r] != "":
			gap = word(&b, gap, latin[r])
		case r == '\'' || r == '’':
			// "Mackinnon's" is "mackinnons".
			continue
		default:
			gap = true
		}
	}

	s := b.String()
	if len(s) <= maxSlug {
		return s
	}

	s = s[:maxSlug]
	if i := strings.LastIndexByte(s, '-'); i > 0 {
		s = s[:i]
	}

	return strings.TrimRight(s, "-")
}

// word writes s to the slug, after a hyphen if a gap comes before it. It
// returns false: the gap is closed.
func word(b *strings.Builder, gap bool, s string) bool {
	if gap && b.Len() > 0 {
		b.WriteByte('-')
	}

	b.WriteString(s)

	return false
}
