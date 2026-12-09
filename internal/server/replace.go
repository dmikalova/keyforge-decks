package server

import (
	"context"
	"sync"
)

// maxPageID bounds the page ID of the search bar (web.PageSignal).
const maxPageID = 32

// replacer lets a newer search bar search of a page stop the older one.
// The browser stops the request of an older search when the user types on,
// but Cloud Run does not end the request in the server. Without the
// replacer, the older searches keep the search slot, and the newest one
// waits for them.
type replacer struct {
	mu   sync.Mutex
	runs map[string]*pageRun
}

// pageRun is the search that runs now for a page.
type pageRun struct {
	cancel context.CancelCauseFunc
}

func newReplacer() *replacer { return &replacer{runs: map[string]*pageRun{}} }

// start stops the search that runs for the page, if any, and returns the
// context of the new search. Call done when the search ends. A request
// without a page ID, or with a long one, replaces nothing.
func (rp *replacer) start(ctx context.Context, page string) (context.Context, func()) {
	if page == "" || len(page) > maxPageID {
		return ctx, func() {}
	}

	ctx, cancel := context.WithCancelCause(ctx)
	run := &pageRun{cancel: cancel}

	rp.mu.Lock()
	if old := rp.runs[page]; old != nil {
		old.cancel(errReplaced)
	}

	rp.runs[page] = run
	rp.mu.Unlock()

	return ctx, func() {
		rp.mu.Lock()
		if rp.runs[page] == run {
			delete(rp.runs, page)
		}
		rp.mu.Unlock()

		cancel(nil)
	}
}

// running returns the number of pages with a search that runs now.
func (rp *replacer) running() int {
	rp.mu.Lock()
	defer rp.mu.Unlock()

	return len(rp.runs)
}
