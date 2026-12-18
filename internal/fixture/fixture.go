// Package fixture is a small deck index for tests and local work: 2,000 decks
// of the local raw store, built with
//
//	go run ./cmd/kfdata -root raw build-index -out decks.kfdi.zst \
//	  -dataset tmp/dataset.json -max 2000
//
// in keyforge-data. The site serves it when neither DECK_INDEX_FILE nor
// DECK_INDEX_URL is set.
//
// The package also has an edge index: real decks for the edge cases of the
// deck page and the deck list image, as testdata/edge-decks.tsv lists them.
// Build it in keyforge-data from a raw store that has only these decks:
//
//	go run ./cmd/kfdata -root edge import-dump -db keyforge.db \
//	  -crawl edge -ids edge-decks.tsv
//	go run ./cmd/kfdata -root edge build-index -out edge.kfdi.zst \
//	  -dataset tmp/dataset.json
//
// The edge root needs the linked objects of the main raw store. A deck that
// the dump does not have is not in the edge index.
package fixture

import (
	"bytes"
	_ "embed"
	"strings"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/deckindex"
)

// Packets are Menagerie packets for the packet: field of the fixture index.
// The fixture has no Menagerie decks, so no deck has them.
var Packets = []card.Packet{
	{Name: "Capture Chaos", Description: "All your opponent's Aember will captured."},
	{Name: "Leader: Saurus Rex", Description: "A fearless house leader makes an appearance!"},
}

//go:embed testdata/decks.kfdi.zst
var snapshot []byte

//go:embed testdata/edge.kfdi.zst
var edgeSnapshot []byte

//go:embed testdata/edge-decks.tsv
var edgeList string

// Index loads a new copy of the fixture index. Each call returns its own
// copy, so a test can apply delta rows to it.
func Index() (*deckindex.Index, error) {
	x, err := deckindex.Load(bytes.NewReader(snapshot))
	if err != nil {
		return nil, err
	}

	x.SetPackets(Packets, nil)

	return x, nil
}

// EdgeIndex loads a new copy of the edge index.
func EdgeIndex() (*deckindex.Index, error) {
	return deckindex.Load(bytes.NewReader(edgeSnapshot))
}

// EdgeCase is one edge case of the edge index, and the deck that shows it.
type EdgeCase struct {
	ID   string
	Case string
	Name string
}

// EdgeCases returns the edge cases of testdata/edge-decks.tsv.
func EdgeCases() []EdgeCase {
	var out []EdgeCase

	for line := range strings.Lines(edgeList) {
		line = strings.TrimRight(line, "\r\n")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		f := strings.SplitN(line, "\t", 3)
		for len(f) < 3 {
			f = append(f, "")
		}

		out = append(out, EdgeCase{ID: f[0], Case: f[1], Name: f[2]})
	}

	return out
}
