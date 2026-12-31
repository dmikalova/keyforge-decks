package web

import (
	"strings"
	"testing"
)

// TestMyDecksLink checks that the count line of the sidebar has a My decks
// link to is:mine for a signed-in reader, and none for any other reader.
func TestMyDecksLink(t *testing.T) {
	t.Parallel()

	in := render(t, deckCount(Results{Controls: Controls{Mine: []Facet{{Term: "is:mine"}}}}))
	if !strings.Contains(in, `href="/?q=is%3Amine"`) || !strings.Contains(in, "My decks") {
		t.Errorf("signed-in count line = %q", in)
	}

	if out := render(t, deckCount(Results{})); strings.Contains(out, "My decks") {
		t.Errorf("signed-out count line = %q", out)
	}
}
