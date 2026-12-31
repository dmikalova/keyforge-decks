package catalog

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/dmikalova/keyforge-decks/internal/fixture"
)

// newRowsCatalog returns a catalog with n new decks in its delta.
func newRowsCatalog(t *testing.T, n int) *Catalog {
	t.Helper()

	x, err := fixture.Index()
	if err != nil {
		t.Fatal(err)
	}

	delta := &fakeDelta{}
	for i := range n {
		id := fmt.Sprintf("11111111-2222-4333-8444-%012d", i)
		delta.rows = append(delta.rows, newDeckRow(t, x, int64(i+1), id))
	}

	return New(x, delta, nil)
}

// TestApplyWaitsForARequest checks that a background apply changes the index
// only while a request is open, and that each short request moves it on.
func TestApplyWaitsForARequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newRowsCatalog(t, 3*lockBatch)

		if !c.Kick(0) {
			t.Fatal("Kick did not start an apply")
		}

		synctest.Wait()

		if seq := c.x.DeltaSeq(); seq != 0 {
			t.Fatalf("seq = %d with no open request, want 0", seq)
		}

		for range 3 {
			before := c.x.DeltaSeq()

			c.Open()()

			after := c.x.DeltaSeq()
			if after == before && after != 3*lockBatch {
				t.Errorf("seq = %d after a request, want progress", after)
			}

			synctest.Wait()

			if seq := c.x.DeltaSeq(); seq != after {
				t.Errorf("seq moved from %d to %d with no open request", after, seq)
			}
		}

		if seq := c.x.DeltaSeq(); seq != 3*lockBatch {
			t.Errorf("seq = %d after 3 requests, want %d", seq, 3*lockBatch)
		}
	})
}

// TestApplyFinishesInOneCall checks that an Apply call needs no other request.
func TestApplyFinishesInOneCall(t *testing.T) {
	c := newRowsCatalog(t, 2*lockBatch+5)

	n, err := c.Apply(context.Background())
	if err != nil || n != 2*lockBatch+5 {
		t.Errorf("Apply = %d, %v, want %d rows", n, err, 2*lockBatch+5)
	}
}

// TestCloseWaitsForTheBatch checks that the last request stays open while a
// batch holds the lock, and that no batch starts after it.
func TestCloseWaitsForTheBatch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newRowsCatalog(t, 0)
		ts := &c.turns
		done := ts.open()
		release := make(chan struct{})

		var second, closed atomic.Bool

		ts.begin()

		go func() {
			ts.run(func() { <-release })
			ts.run(func() { second.Store(true) })
			ts.end()
		}()

		synctest.Wait()

		go func() {
			done()
			closed.Store(true)
		}()

		synctest.Wait()

		if closed.Load() {
			t.Error("the request closed during a batch")
		}

		close(release)
		synctest.Wait()

		if !closed.Load() {
			t.Error("the request did not close after the batch")
		}

		ts.open()()
		synctest.Wait()

		if !second.Load() {
			t.Error("the next request did not run the second batch")
		}
	})
}
