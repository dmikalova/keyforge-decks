package server

import (
	"slices"
	"testing"
)

func TestKeepLocation(t *testing.T) {
	for name, c := range map[string]struct{ old, keys, want []string }{
		"no place saved": {nil, []string{"a", "b"}, []string{"a", "b"}},
		// Location followed a: it follows a where a went.
		"case A: a dragged last": {
			[]string{"a", "location", "b", "c"}, []string{"b", "c", "a"},
			[]string{"b", "c", "a", "location"},
		},
		// x was deleted: the nearest earlier key that is left is a.
		"case B: a deleted detail": {
			[]string{"x", "a", "location", "b"}, []string{"b", "a"},
			[]string{"b", "a", "location"},
		},
		"location was first": {
			[]string{"location", "a", "b"}, []string{"b", "a"}, []string{"location", "b", "a"},
		},
		"only a deleted key before it": {
			[]string{"x", "location", "a"}, []string{"a"}, []string{"location", "a"},
		},
		"location was last": {
			[]string{"a", "b", "location"}, []string{"b", "a"}, []string{"b", "location", "a"},
		},
	} {
		if got := keepLocation(c.old, c.keys); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
