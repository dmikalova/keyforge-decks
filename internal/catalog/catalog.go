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
	"slices"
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
	// lockBatch is the number of rows that one hold of the index lock
	// applies. A search waits at most that long for the lock.
	lockBatch = 20
	// readTimeout bounds one read of the rows. An apply pauses while no
	// request is open, so a time limit on the whole apply would fail it.
	readTimeout = 2 * time.Minute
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

// LoadStore reads the current snapshot of a gs:// manifest URL. The stats
// split its time into the download wait and the decode.
func LoadStore(ctx context.Context, url string) (*deckindex.Index, deckstore.LoadStats, error) {
	st, err := deckstore.Open(ctx, url)
	if err != nil {
		return nil, deckstore.LoadStats{}, fmt.Errorf("open the deck index store: %w", err)
	}

	x, _, stats, err := st.LoadTimed(ctx)
	if errors.Is(err, os.ErrNotExist) {
		return nil, stats, fmt.Errorf("%w: %s (run kfdata build-index first)", ErrNoSnapshot, url)
	}

	if err != nil {
		return nil, stats, fmt.Errorf("load the deck index from %s: %w", url, err)
	}

	return x, stats, nil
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

	turns turns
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

	c := &Catalog{x: x, delta: delta, log: log, now: time.Now}
	c.turns.changed = sync.NewCond(&c.turns.mu)

	return c
}

// Open counts an open request until the caller calls done. The rows apply
// only while a request is open: Cloud Run takes the CPU away after the last
// response, and an apply that stops there keeps the index locked. done waits
// for the batch that holds the lock. Call it once, after the response.
func (c *Catalog) Open() (done func()) { return c.turns.open() }

// Applying reports whether an apply has rows that are not in the index yet.
func (c *Catalog) Applying() bool { return c.turns.waiting() }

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

	defer c.Open()()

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

// TrackUnique counts the copies of each variant, so that each later apply
// keeps the unique copies current (deckindex.Index.TrackUnique). It takes
// about 0.3 s on the full catalog. Call it before the server listens, when
// no apply runs.
func (c *Catalog) TrackUnique() {
	if c.delta == nil {
		return
	}

	start := c.now()
	if !c.x.TrackUnique() {
		c.log.Warn("the unique copies are not tracked: an apply ran during the count")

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
	start := c.now()
	from := c.x.DeltaSeq()
	applied := 0

	var readMS, applyMS int64

	for {
		t := c.now()
		rows, err := c.read()
		readMS += c.now().Sub(t).Milliseconds()

		if err != nil {
			c.log.Error("apply the deck delta", "error", err, "seq", c.x.DeltaSeq())

			return applied, fmt.Errorf("read the deck delta: %w", err)
		}

		n, took := c.applyRows(rows)
		applied += n
		applyMS += took.Milliseconds()

		if len(rows) < deltaBatch {
			break
		}
	}

	if seq := c.x.DeltaSeq(); seq != from {
		c.log.Info("deck delta applied",
			"rows", applied, "from", from, "seq", seq, "decks", c.x.Header().Decks,
			"ms", c.now().Sub(start).Milliseconds(), "read_ms", readMS, "apply_ms", applyMS)
	}

	return applied, nil
}

// read reads the next rows after the cursor of the index.
func (c *Catalog) read() ([]deckindex.DeltaRow, error) {
	ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
	defer cancel()

	return c.delta.DeltaAfter(ctx, c.x.DeltaSeq(), deltaBatch)
}

// applyRows applies the rows, lockBatch rows for each hold of the index
// lock, so the searches run between the batches. It returns the number of
// applied rows and the time in the batches, without the pauses.
func (c *Catalog) applyRows(rows []deckindex.DeltaRow) (int, time.Duration) {
	if len(rows) == 0 {
		return 0, 0
	}

	applied := 0

	var took time.Duration

	c.turns.begin()
	defer c.turns.end()

	for batch := range slices.Chunk(rows, lockBatch) {
		c.turns.run(func() {
			t := c.now()
			applied += c.x.Apply(batch)
			took += c.now().Sub(t)
		})
	}

	return applied, took
}
