package catalog

import "sync"

// turns runs the batches of an apply only while a request is open.
type turns struct {
	mu sync.Mutex
	// changed wakes the waiters after each change of the fields below.
	changed *sync.Cond
	// requests is the number of open requests.
	requests int
	// pending is true while an apply has rows to apply.
	pending bool
	// busy is true while a batch runs.
	busy bool
	// ran is the number of batches that ran.
	ran int
}

// open counts a request until done.
func (t *turns) open() (done func()) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.requests++
	t.changed.Broadcast()

	seen := t.ran

	return func() { t.close(seen) }
}

// close ends a request that opened after seen batches. Pending rows get at
// least one batch in each request, so short requests also finish an apply.
func (t *turns) close(seen int) {
	t.mu.Lock()
	defer t.mu.Unlock()

	for t.pending && t.ran == seen {
		t.changed.Wait()
	}

	// The count drops before the wait, so no new batch starts.
	t.requests--

	for t.busy && t.requests == 0 {
		t.changed.Wait()
	}
}

// begin marks that an apply has rows, and end that it has none.
func (t *turns) begin() { t.setPending(true) }

func (t *turns) end() { t.setPending(false) }

// waiting reports whether an apply has rows to apply.
func (t *turns) waiting() bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	return t.pending
}

func (t *turns) setPending(on bool) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.pending = on
	t.changed.Broadcast()
}

// run waits for an open request, then runs one batch.
func (t *turns) run(batch func()) {
	t.mu.Lock()

	for t.requests == 0 {
		t.changed.Wait()
	}

	t.busy = true
	t.mu.Unlock()

	defer func() {
		t.mu.Lock()
		t.busy = false
		t.ran++
		t.changed.Broadcast()
		t.mu.Unlock()
	}()

	batch()
}
