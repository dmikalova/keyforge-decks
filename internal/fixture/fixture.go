// Package fixture is a small deck index for tests and local work: 2,000 decks
// of the local raw store, built with
//
//	go run ./cmd/kfdata -root raw build-index -out decks.kfdi.zst \
//	  -dataset tmp/dataset.json -max 2000
//
// in keyforge-data. The site serves it when neither DECK_INDEX_FILE nor
// DECK_INDEX_URL is set.
package fixture

import (
	"bytes"
	_ "embed"

	"github.com/dmikalova/keyforge-data/deckindex"
)

//go:embed testdata/decks.kfdi.zst
var snapshot []byte

// Index loads a new copy of the fixture index. Each call returns its own
// copy, so a test can apply delta rows to it.
func Index() (*deckindex.Index, error) {
	return deckindex.Load(bytes.NewReader(snapshot))
}
