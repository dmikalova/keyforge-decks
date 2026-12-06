package server

import (
	"context"
	"strconv"
	"sync"

	"github.com/dmikalova/keyforge-data/deckindex"
)

// shareCache keeps the share of a count of the decks by query, for one
// index. A deck page needs about 20 counts, and each count is a search of
// about 10 ms, so the cache keeps them.
type shareCache struct {
	mu    sync.Mutex
	index *deckindex.Index
	total int
	m     map[string]int
}

// share returns the percent of the decks with fewer than n of field, such
// as "type:action" or "keyword:elusive". It searches through s.search for
// each field and count that the cache does not have, and keeps the result
// until the index changes. It reports false when a search fails.
func (s *Server) share(ctx context.Context, field string, n int) (int, bool) {
	if n <= 0 {
		return 0, true
	}

	x := s.index()
	q := field + "<" + strconv.Itoa(n)
	c := &s.shares

	c.mu.Lock()

	if c.index != x {
		c.index, c.total, c.m = x, 0, map[string]int{}
	}

	if p, ok := c.m[q]; ok {
		c.mu.Unlock()

		return p, true
	}

	total := c.total
	c.mu.Unlock()

	if total == 0 {
		r, err := s.search(ctx, "", 0, 0)
		if err != nil || r.Total == 0 {
			return 0, false
		}

		total = r.Total
	}

	r, err := s.search(ctx, q, 0, 0)
	if err != nil {
		return 0, false
	}

	p := r.Total * 100 / total

	c.mu.Lock()

	if c.index == x {
		c.total = total
		c.m[q] = p
	}

	c.mu.Unlock()

	return p, true
}
