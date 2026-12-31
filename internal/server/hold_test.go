package server

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

// TestHoldSendsThePage checks that a page is sent before its request waits
// for a batch of an apply, and that a request without an apply is not flushed.
func TestHoldSendsThePage(t *testing.T) {
	e := newEnv(t, Options{})

	const rows = 1000

	for i := range rows {
		row := deltaRow(e, fmt.Sprintf("00000000-0000-4000-8000-%012d", i), time.Now())
		row.Seq = int64(i + 1)
		e.delta.add(row)
	}

	if !e.cat.Kick(0) {
		t.Fatal("Kick did not start an apply")
	}

	// With no open request, the apply stops before its first batch.
	for deadline := time.Now().Add(10 * time.Second); !e.cat.Applying(); {
		if time.Now().After(deadline) {
			t.Fatal("the apply did not start")
		}

		time.Sleep(time.Millisecond)
	}

	if seq := e.x.DeltaSeq(); seq != 0 {
		t.Fatalf("seq = %d before a request, want 0", seq)
	}

	w := e.do(http.MethodGet, "/robots.txt", nil)
	if w.Code != http.StatusOK || !w.Flushed {
		t.Errorf("status %d, flushed %t, want 200 and flushed", w.Code, w.Flushed)
	}

	if e.x.DeltaSeq() == 0 {
		t.Error("the request did not run a batch")
	}

	if _, err := e.cat.Apply(t.Context()); err != nil {
		t.Fatal(err)
	}

	if seq := e.x.DeltaSeq(); seq != rows {
		t.Errorf("seq = %d after the apply, want %d", seq, rows)
	}

	if w := e.do(http.MethodGet, "/robots.txt", nil); w.Flushed {
		t.Error("a request without an apply was flushed")
	}
}
