package web

import (
	"slices"
	"testing"

	"github.com/dmikalova/keyforge-data/query"
)

func TestCanonKeysDropOldSpellings(t *testing.T) {
	f := query.FieldInfo{
		Values: []string{"amber", "capture", "aember"},
		Canon:  map[string]string{"aember": "amber"},
	}

	if got, want := canonKeys(f), []string{"amber", "capture"}; !slices.Equal(got, want) {
		t.Errorf("canonKeys = %v, want %v", got, want)
	}
}
