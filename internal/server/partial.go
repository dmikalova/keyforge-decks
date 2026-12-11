package server

import (
	"context"
	"time"
	"unicode/utf8"

	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/query"
)

// minCardName is the shortest card name of a card() or pod() condition
// that a typed query searches for after the usual debounce. A shorter name
// matches most cards, and such a search takes about 2 s on the full index.
const minCardName = 3

// shortNameWait is the extra pause before a typed query with a short card
// name searches. With the 300 ms debounce of the bar it is about 3 s. Tests
// shorten it.
var shortNameWait = 2700 * time.Millisecond

// pause waits for d and reports whether ctx is still live after it.
func pause(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// partialCard reports whether a typed query has a card() or pod() term
// with no condition or with a card name shorter than minCardName, as in
// card(c) or card(n:).
func partialCard(x *deckindex.Index, src string) bool {
	q, err := x.Parse(src)
	if err != nil || q.Root == nil {
		return false
	}

	return shortName(q.Root, false)
}

func shortName(n query.Node, inSub bool) bool {
	switch n := n.(type) {
	case *query.And:
		return anyShort(n.Children, inSub)
	case *query.Or:
		return anyShort(n.Children, inSub)
	case *query.Not:
		return shortName(n.Child, inSub)
	case *query.Sub:
		return n.Child == nil || shortName(n.Child, true)
	case *query.Word:
		return inSub && utf8.RuneCountInString(n.Text) < minCardName
	case *query.Term:
		return inSub && n.Field == "name" && utf8.RuneCountInString(n.Value.Text) < minCardName
	}

	return false
}

func anyShort(nodes []query.Node, inSub bool) bool {
	for _, c := range nodes {
		if shortName(c, inSub) {
			return true
		}
	}

	return false
}
