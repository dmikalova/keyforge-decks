package server

import (
	"context"
	"strconv"
	"strings"
	"sync"

	"github.com/dmikalova/keyforge-data/deckindex"

	"github.com/dmikalova/keyforge-decks/internal/web"
)

// shareCache keeps the distribution of each field of the share bars, for
// one index. One pass over the index gives every count of a field, where a
// search reads the index once for each count: a new deck page needs about
// 20 counts. A field without a distribution falls back to a search per
// count, which the cache keeps too.
type shareCache struct {
	mu    sync.Mutex
	index *deckindex.Index
	total int
	m     map[string]int
	dist  map[string][]int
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
	q := web.StatQuery(field) + "<" + strconv.Itoa(n)
	c := &s.shares

	c.mu.Lock()

	if c.index != x {
		c.reset(x, s)
	}

	if p, ok := c.m[q]; ok {
		c.mu.Unlock()

		return p, true
	}

	total := c.total
	c.mu.Unlock()

	if d, ok := c.distribution(x, web.StatQuery(field)); ok {
		return shareOf(d, n), true
	}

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

// reset empties the cache for the index x. It gets the distributions that
// the cache had again in the background, so the first deck pages of the new
// index do not wait for them. Hold c.mu.
func (c *shareCache) reset(x *deckindex.Index, s *Server) {
	fields := make([]string, 0, len(c.dist))
	for f := range c.dist {
		fields = append(fields, f)
	}

	c.index, c.total, c.m, c.dist = x, 0, map[string]int{}, map[string][]int{}

	if len(fields) == 0 {
		return
	}

	go func() {
		for _, f := range fields {
			if s.index() != x {
				return
			}

			c.distribution(x, f)
		}
	}()
}

// distribution returns the distribution of a field from the cache, or gets
// it from x and keeps it. ok is false for a field without a count.
func (c *shareCache) distribution(x *deckindex.Index, field string) ([]int, bool) {
	c.mu.Lock()
	d, ok := c.dist[field]
	c.mu.Unlock()

	if ok {
		return d, true
	}

	d, ok = x.Distribution(field)
	if !ok {
		return nil, false
	}

	c.mu.Lock()
	if c.index == x {
		c.dist[field] = d
	}
	c.mu.Unlock()

	return d, true
}

// shareOf returns the percent of the decks in a distribution with fewer
// than n.
func shareOf(d []int, n int) int {
	below, total := 0, 0

	for v, decks := range d {
		total += decks
		if v < n {
			below += decks
		}
	}

	if total == 0 {
		return 0
	}

	return below * 100 / total
}

// WarmShares gets the distribution of each field of the share bars, so the
// first deck pages do not wait for them. Run it once at the start, in the
// background. It stops when the context ends or the index changes.
func (s *Server) WarmShares(ctx context.Context) {
	x := s.index()
	c := &s.shares

	c.mu.Lock()
	if c.index != x {
		c.reset(x, s)
	}
	c.mu.Unlock()

	fields := web.ShareFields()
	for _, k := range x.SortKeys() {
		if strings.HasPrefix(k, deckindex.FieldKeyword+":") {
			fields = append(fields, k)
		}
	}

	for _, f := range fields {
		if ctx.Err() != nil || s.index() != x {
			return
		}

		c.distribution(x, web.StatQuery(f))
	}
}
