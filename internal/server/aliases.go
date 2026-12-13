package server

import (
	"context"
	"maps"
	"sync"
	"time"
)

// aliasFlushEvery is the most time that the alias uses wait in memory.
// An instance that stops loses at most this much of the counts.
const aliasFlushEvery = time.Minute

// aliasFlushTimeout bounds one write of the alias uses.
const aliasFlushTimeout = 10 * time.Second

// aliasCounter keeps the uses of the old query spellings (keyforge-data
// ADR 0015) of the searches of one day, and adds them to the store in
// batches. The counts tell when an alias can go.
type aliasCounter struct {
	mu       sync.Mutex
	day      time.Time
	uses     map[string]int
	last     time.Time
	flushing bool
}

// noteAliases counts the aliases of a search. It writes the counts in the
// background when the day changes or aliasFlushEvery has passed.
func (s *Server) noteAliases(aliases []string) {
	if len(aliases) == 0 || !s.trackOn() {
		return
	}

	c := &s.aliases
	now := s.now().UTC()
	day := now.Truncate(24 * time.Hour)

	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.day.Equal(day) && len(c.uses) > 0 {
		s.flushAliases(c.day, c.uses)
		c.uses = nil
		c.last = now
	}

	if c.last.IsZero() {
		c.last = now
	}

	c.day = day
	if c.uses == nil {
		c.uses = map[string]int{}
	}

	for _, a := range aliases {
		c.uses[a]++
	}

	if now.Sub(c.last) >= aliasFlushEvery && !c.flushing {
		s.flushAliases(c.day, c.uses)
		c.uses = nil
		c.last = now
	}
}

// flushAliases writes the uses of a day in the background. A failed write
// puts the uses back, so the next flush retries them. c.mu is held.
func (s *Server) flushAliases(day time.Time, uses map[string]int) {
	c := &s.aliases
	c.flushing = true

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), aliasFlushTimeout)
		defer cancel()

		err := s.track.store.AddAliasUses(ctx, day, uses)

		c.mu.Lock()
		defer c.mu.Unlock()

		c.flushing = false

		if err == nil {
			return
		}

		s.log.Warn("add the alias uses", "error", err)

		if c.day.Equal(day) {
			if c.uses == nil {
				c.uses = map[string]int{}
			}

			for a, n := range uses {
				c.uses[a] += n
			}
		}
	}()
}

// pendingAliases returns the uses that wait in memory, for the tests.
func (s *Server) pendingAliases() map[string]int {
	s.aliases.mu.Lock()
	defer s.aliases.mu.Unlock()

	return maps.Clone(s.aliases.uses)
}
