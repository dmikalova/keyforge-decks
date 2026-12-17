// Package catalog holds the deck index of the site. The index loads once at
// boot, from a snapshot in the private bucket. Then the catalog applies the
// deck_delta rows after the snapshot's cursor, so new decks and refreshed
// accolades show without a new snapshot (keyforge-data ADR 0009).
package catalog

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/deckstore"
)

// ApplyEvery is the shortest time between two delta applies that a request
// starts. The warming ping and /admin/apply-delta do not wait for it.
const ApplyEvery = 30 * time.Second

const (
	// deltaBatch is the number of deck_delta rows that one read takes.
	deltaBatch = 1000
	// applyTimeout bounds one delta apply.
	applyTimeout = 2 * time.Minute
)

// ErrNoSnapshot is the error of a bucket without a published snapshot.
var ErrNoSnapshot = errors.New("the bucket has no deck index snapshot")

// ErrNoDelta is the error of an apply without a database.
var ErrNoDelta = errors.New("no database: live deck updates are off")

// Delta reads the deck_delta rows. deckdb.DB is one.
type Delta interface {
	DeltaAfter(ctx context.Context, seq int64, limit int) ([]deckindex.DeltaRow, error)
}

// LoadFile reads a snapshot file.
func LoadFile(path string) (*deckindex.Index, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open the deck index %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()

	return Read(f)
}

// Read reads a snapshot.
func Read(r io.Reader) (*deckindex.Index, error) {
	x, err := deckindex.Load(r)
	if err != nil {
		return nil, fmt.Errorf("load the deck index: %w", err)
	}

	return x, nil
}

// LoadStore reads the current snapshot of a gs:// manifest URL.
func LoadStore(ctx context.Context, url string) (*deckindex.Index, deckstore.Manifest, error) {
	st, err := deckstore.Open(ctx, url)
	if err != nil {
		return nil, deckstore.Manifest{}, fmt.Errorf("open the deck index store: %w", err)
	}

	x, m, err := st.Load(ctx)
	if errors.Is(err, os.ErrNotExist) {
		return nil, m, fmt.Errorf("%w: %s (run kfdata build-index first)", ErrNoSnapshot, url)
	}

	if err != nil {
		return nil, m, fmt.Errorf("load the deck index from %s: %w", url, err)
	}

	return x, m, nil
}

// Catalog is the index and its live updates. It is safe for concurrent use.
type Catalog struct {
	x     *deckindex.Index
	delta Delta
	log   *slog.Logger
	now   func() time.Time

	mu   sync.Mutex
	cur  *run
	last time.Time
	// track asks the next apply to count the variants first (TrackUnique).
	track bool
}

// run is one delta apply. done closes when it ends.
type run struct {
	done chan struct{}
	n    int
	err  error
}

// New returns the catalog of an index. A nil delta turns the live updates
// off. A nil logger means slog.Default.
func New(x *deckindex.Index, delta Delta, log *slog.Logger) *Catalog {
	if log == nil {
		log = slog.Default()
	}

	return &Catalog{x: x, delta: delta, log: log, now: time.Now}
}

// Index returns the deck index.
func (c *Catalog) Index() *deckindex.Index { return c.x }

// Live reports whether the catalog applies the deck_delta rows.
func (c *Catalog) Live() bool { return c.delta != nil }

// Apply applies every deck_delta row that the database had when the call
// started, and returns the number of rows that the applies it waited for
// applied. Only one apply runs at a time. An apply that runs at the call
// may have read the rows before a row that the caller wrote, so the call
// waits for it, then starts or joins an apply that started after the call.
// The first apply can also apply the row of the caller, so the count
// includes its rows.
func (c *Catalog) Apply(ctx context.Context) (int, error) {
	if c.delta == nil {
		return 0, ErrNoDelta
	}

	c.mu.Lock()
	prev := c.cur
	c.mu.Unlock()

	before := 0

	if prev != nil {
		select {
		case <-prev.done:
			before = prev.n
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}

	c.mu.Lock()
	r := c.startLocked()
	c.mu.Unlock()

	select {
	case <-r.done:
		return before + r.n, r.err
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

// Kick starts an apply in the background when no apply runs and the last
// one started more than age ago. It reports whether it started one.
func (c *Catalog) Kick(age time.Duration) bool {
	if c.delta == nil {
		return false
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.cur != nil || c.now().Sub(c.last) < age {
		return false
	}

	c.startLocked()

	return true
}

// TrackUnique starts an apply that first counts the copies of each variant,
// so that this apply and each later one keep the unique copies current
// (deckindex.Index.TrackUnique). The count takes seconds, so call it after
// the server listens. If an apply runs, the next apply counts.
func (c *Catalog) TrackUnique() {
	if c.delta == nil {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	c.track = true
	c.startLocked()
}

// trackUnique counts the variants in the goroutine of an apply, so that no
// apply waits for the write lock of the index during the count.
func (c *Catalog) trackUnique() {
	c.mu.Lock()
	track := c.track
	c.track = false
	c.mu.Unlock()

	if !track {
		return
	}

	start := c.now()
	if !c.x.TrackUnique() {
		c.log.Warn("the unique copies are not tracked: the index changed during the count")

		return
	}

	c.log.Info("unique copies tracked", "ms", c.now().Sub(start).Milliseconds())
}

// startLocked returns the running apply, or starts one. c.mu must be held.
func (c *Catalog) startLocked() *run {
	if c.cur != nil {
		return c.cur
	}

	r := &run{done: make(chan struct{})}
	c.cur = r
	c.last = c.now()

	go func() {
		c.trackUnique()
		r.n, r.err = c.applyAll()

		c.mu.Lock()
		c.cur = nil
		c.mu.Unlock()
		close(r.done)
	}()

	return r
}

// applyAll reads and applies the rows in batches until it reads a short
// batch.
func (c *Catalog) applyAll() (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), applyTimeout)
	defer cancel()

	start := c.now()
	from := c.x.DeltaSeq()
	applied := 0

	for {
		rows, err := c.delta.DeltaAfter(ctx, c.x.DeltaSeq(), deltaBatch)
		if err != nil {
			c.log.Error("apply the deck delta", "error", err, "seq", c.x.DeltaSeq())

			return applied, fmt.Errorf("read the deck delta: %w", err)
		}

		applied += c.x.Apply(rows)

		if len(rows) < deltaBatch {
			break
		}
	}

	if seq := c.x.DeltaSeq(); seq != from {
		c.log.Info("deck delta applied",
			"rows", applied, "from", from, "seq", seq, "decks", c.x.Header().Decks,
			"ms", c.now().Sub(start).Milliseconds())
	}

	return applied, nil
}
