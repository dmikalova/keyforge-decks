package server

import (
	"maps"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

// TestAliasCounts checks the daily alias counts: the uses wait in memory,
// a flush adds them to the store after aliasFlushEvery, and a new day
// flushes the old day first.
func TestAliasCounts(t *testing.T) {
	store := tracking.NewMemory()
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	s := New(Options{Tracking: store, Now: func() time.Time { return now }})

	s.noteAliases([]string{"has", "mavericks"})
	s.noteAliases([]string{"has"})

	if got := s.pendingAliases(); !maps.Equal(got, map[string]int{"has": 2, "mavericks": 1}) {
		t.Errorf("pending = %v", got)
	}

	now = now.Add(aliasFlushEvery)
	s.noteAliases([]string{"tag"})
	waitAliases(t, s)

	day := now.Truncate(24 * time.Hour)
	if got := store.AliasUses(
		day,
	); !maps.Equal(
		got,
		map[string]int{"has": 2, "mavericks": 1, "tag": 1},
	) {
		t.Errorf("stored = %v", got)
	}

	now = now.Add(24 * time.Hour)
	s.noteAliases([]string{"has"})
	now = now.Add(24 * time.Hour)
	s.noteAliases([]string{"icons"})
	waitAliases(t, s)

	if got := store.AliasUses(day.Add(24 * time.Hour)); !maps.Equal(got, map[string]int{"has": 1}) {
		t.Errorf("next day = %v", got)
	}

	if got := s.pendingAliases(); !maps.Equal(got, map[string]int{"icons": 1}) {
		t.Errorf("pending on the third day = %v", got)
	}
}

// TestAliasCountsOff checks that a server without tracking counts nothing.
func TestAliasCountsOff(t *testing.T) {
	s := New(Options{Now: time.Now})
	s.noteAliases([]string{"has"})

	if got := s.pendingAliases(); len(got) != 0 {
		t.Errorf("pending = %v", got)
	}
}

// waitAliases waits until no flush runs.
func waitAliases(t *testing.T, s *Server) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)

	for time.Now().Before(deadline) {
		s.aliases.mu.Lock()
		busy := s.aliases.flushing
		s.aliases.mu.Unlock()

		if !busy {
			return
		}

		time.Sleep(time.Millisecond)
	}

	t.Fatal("the alias flush did not end")
}
