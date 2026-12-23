package web

import (
	"regexp"
	"strings"
	"testing"

	"github.com/dmikalova/mklv-ui/layout"
)

// myDecksTag is the start tag of the My Decks menu item.
var myDecksTag = regexp.MustCompile(`<a[^>]*id="my-decks"[^>]*>`)

// TestMyDecksItem checks that the menu has a My Decks link that shows to a
// signed-in reader and stays hidden for any other reader.
func TestMyDecksItem(t *testing.T) {
	t.Parallel()

	in := myDecksTag.FindString(render(t,
		SyntaxPage(Chrome{Reader: &layout.Reader{SignedIn: true, Name: "Ann"}})))
	if !strings.Contains(in, `href="/?q=user%3Ame"`) || strings.Contains(in, " hidden") {
		t.Errorf("signed-in item = %q", in)
	}

	for _, r := range []*layout.Reader{nil, {}} {
		tag := myDecksTag.FindString(render(t, SyntaxPage(Chrome{Reader: r})))
		if !strings.Contains(tag, " hidden") || !strings.Contains(tag, "data-mk-signed-in") {
			t.Errorf("reader %v: item = %q, want hidden with data-mk-signed-in", r, tag)
		}
	}
}
