package catalog

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/deckindex"

	"github.com/dmikalova/keyforge-decks/internal/fixture"
)

// fakeDelta serves rows after a sequence number, in batches.
type fakeDelta struct {
	mu    sync.Mutex
	rows  []deckindex.DeltaRow
	err   error
	calls int
}

func (f *fakeDelta) DeltaAfter(
	_ context.Context,
	seq int64,
	limit int,
) ([]deckindex.DeltaRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls++
	if f.err != nil {
		return nil, f.err
	}

	var out []deckindex.DeltaRow

	for _, r := range f.rows {
		if r.Seq > seq && len(out) < limit {
			out = append(out, r)
		}
	}

	return out, nil
}

// newDeckRow makes a delta row of a new deck with the cards of an existing
// deck of the index.
func newDeckRow(t *testing.T, x *deckindex.Index, seq int64, id string) deckindex.DeltaRow {
	t.Helper()

	res, err := x.Search(context.Background(), "", 0, 1)
	if err != nil {
		t.Fatal(err)
	}

	v, _ := x.Deck(res.Decks[0].ID)
	d := deckindex.Deck{
		ID: id, Name: "A Delta Deck", Expansion: v.Set.Expansion, Fetched: time.Now().UTC(),
	}

	for _, h := range v.Houses {
		d.Houses = append(d.Houses, x.HouseName(h))
	}

	for _, c := range v.Cards {
		d.Cards = append(d.Cards, c.Print.MVID)
	}

	return deckindex.DeltaRow{Seq: seq, Deck: d}
}

func TestApply(t *testing.T) {
	x, err := fixture.Index()
	if err != nil {
		t.Fatal(err)
	}

	id := "11111111-2222-4333-8444-555555555555"
	delta := &fakeDelta{}

	for i := range deltaBatch + 5 {
		delta.rows = append(delta.rows, deckindex.DeltaRow{Seq: int64(i + 1)})
	}

	delta.rows = append(delta.rows, newDeckRow(t, x, int64(deltaBatch+6), id))

	c := New(x, delta, nil)
	if !c.Live() {
		t.Fatal("not live")
	}

	n, err := c.Apply(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if n != 1 || !x.Has(id) || x.DeltaSeq() != int64(deltaBatch+6) {
		t.Errorf("applied %d, has %t, seq %d", n, x.Has(id), x.DeltaSeq())
	}

	if delta.calls != 2 {
		t.Errorf("reads = %d, want 2 batches", delta.calls)
	}
}

func TestApplyErrors(t *testing.T) {
	x, err := fixture.Index()
	if err != nil {
		t.Fatal(err)
	}

	if _, err := New(x, nil, nil).Apply(context.Background()); !errors.Is(err, ErrNoDelta) {
		t.Errorf("no delta: %v", err)
	}

	if New(x, nil, nil).Kick(0) {
		t.Error("a kick without a delta started an apply")
	}

	c := New(x, &fakeDelta{err: errors.New("no table")}, nil)
	if _, err := c.Apply(context.Background()); err == nil {
		t.Error("a delta error is not returned")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	slow := &blockingDelta{release: make(chan struct{})}
	c = New(x, slow, nil)

	if _, err := c.Apply(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled apply: %v", err)
	}

	close(slow.release)
}

// blockingDelta waits until release closes.
type blockingDelta struct {
	release chan struct{}
}

func (b *blockingDelta) DeltaAfter(context.Context, int64, int) ([]deckindex.DeltaRow, error) {
	<-b.release

	return nil, nil
}

func TestKick(t *testing.T) {
	x, err := fixture.Index()
	if err != nil {
		t.Fatal(err)
	}

	b := &blockingDelta{release: make(chan struct{})}
	c := New(x, b, nil)
	now := time.Unix(1000, 0)
	c.now = func() time.Time { return now }

	if !c.Kick(time.Minute) {
		t.Fatal("the first kick did not start an apply")
	}

	if c.Kick(0) {
		t.Error("a kick during an apply started another")
	}

	close(b.release)

	if _, err := c.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}

	if c.Kick(time.Minute) {
		t.Error("a kick within the age started an apply")
	}

	now = now.Add(2 * time.Minute)
	if !c.Kick(time.Minute) {
		t.Error("a kick after the age did not start an apply")
	}

	if _, err := c.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestLoadFile(t *testing.T) {
	x, err := fixture.Index()
	if err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := x.Write(&buf); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "decks.kfdi.zst")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	y, err := LoadFile(path)
	if err != nil || y.Header().Decks != x.Header().Decks {
		t.Fatalf("load: %v", err)
	}

	if _, err := LoadFile(filepath.Join(t.TempDir(), "none")); err == nil {
		t.Error("a missing file loads")
	}

	if _, err := Read(strings.NewReader("not an index")); err == nil {
		t.Error("a bad file loads")
	}
}

func TestLoadStoreBadURL(t *testing.T) {
	if _, _, err := LoadStore(context.Background(), "https://example.com/x"); err == nil {
		t.Error("a non-gs URL opens")
	}
}

// gatedDelta holds the first DeltaAfter call until release closes. It
// reports the call on started.
type gatedDelta struct {
	*fakeDelta
	once    sync.Once
	started chan struct{}
	release chan struct{}
}

func (g *gatedDelta) DeltaAfter(
	ctx context.Context,
	seq int64,
	limit int,
) ([]deckindex.DeltaRow, error) {
	first := false
	g.once.Do(func() { first = true })

	if first {
		// Read before the new row, as a background apply that started
		// earlier, then wait.
		rows, err := g.fakeDelta.DeltaAfter(ctx, seq, limit)
		close(g.started)
		<-g.release

		return rows, err
	}

	return g.fakeDelta.DeltaAfter(ctx, seq, limit)
}

// TestApplyAfterRunningApply checks the interleaving of a background apply
// that read the rows before a new row, and an Apply call after the row: the
// call must not return the old apply's result without the new row.
func TestApplyAfterRunningApply(t *testing.T) {
	x, err := fixture.Index()
	if err != nil {
		t.Fatal(err)
	}

	id := "11111111-2222-4333-8444-666666666666"
	g := &gatedDelta{
		fakeDelta: &fakeDelta{}, started: make(chan struct{}), release: make(chan struct{}),
	}
	c := New(x, g, nil)

	if !c.Kick(0) {
		t.Fatal("Kick did not start an apply")
	}

	<-g.started

	g.mu.Lock()
	g.rows = append(g.rows, newDeckRow(t, x, x.DeltaSeq()+1, id))
	g.mu.Unlock()

	done := make(chan error, 1)

	go func() {
		_, err := c.Apply(context.Background())
		done <- err
	}()

	close(g.release)

	if err := <-done; err != nil {
		t.Fatal(err)
	}

	if _, ok := c.Index().Deck(id); !ok {
		t.Error("Apply returned without the row that was written before the call")
	}
}

// TestApplyCountsTheRunningApply checks that an Apply call counts the rows
// of the running apply that it waited for: that apply can apply the row of
// the caller, and the next apply then finds no row.
func TestApplyCountsTheRunningApply(t *testing.T) {
	x, err := fixture.Index()
	if err != nil {
		t.Fatal(err)
	}

	g := &gatedDelta{
		fakeDelta: &fakeDelta{}, started: make(chan struct{}), release: make(chan struct{}),
	}
	g.rows = append(
		g.rows,
		newDeckRow(t, x, x.DeltaSeq()+1, "11111111-2222-4333-8444-777777777777"),
	)
	c := New(x, g, nil)

	if !c.Kick(0) {
		t.Fatal("Kick did not start an apply")
	}

	<-g.started

	type result struct {
		n   int
		err error
	}

	done := make(chan result, 1)

	go func() {
		n, err := c.Apply(context.Background())
		done <- result{n, err}
	}()

	close(g.release)

	r := <-done
	if r.err != nil {
		t.Fatal(r.err)
	}

	if r.n != 1 {
		t.Errorf("Apply = %d rows, want 1", r.n)
	}
}

// TestTrackUnique checks that TrackUnique counts the variants in an apply,
// and that the apply then keeps the unique copies current: a second count
// from the start changes no mark.
func TestTrackUnique(t *testing.T) {
	x, err := fixture.Index()
	if err != nil {
		t.Fatal(err)
	}

	id := "11111111-2222-4333-8444-555555555555"
	delta := &fakeDelta{rows: []deckindex.DeltaRow{newDeckRow(t, x, 1, id)}}
	c := New(x, delta, nil)

	c.TrackUnique()

	if _, err := c.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}

	if !x.Has(id) {
		t.Fatal("the apply did not add the new deck")
	}

	uniques := func() (int, int) {
		res, err := x.Search(context.Background(), "is:unique", 0, 1)
		if err != nil {
			t.Fatal(err)
		}

		v, _ := x.Deck(id)
		n := 0

		for _, cp := range v.Cards {
			if cp.Unique {
				n++
			}
		}

		return res.Total, n
	}

	decks, copies := uniques()
	if decks == 0 {
		t.Fatal("no deck has a unique copy after the count")
	}

	if !x.TrackUnique() {
		t.Fatal("the second count did not track")
	}

	if d, n := uniques(); d != decks || n != copies {
		t.Errorf(
			"a new count gives %d decks and %d copies, the apply gave %d and %d",
			d,
			n,
			decks,
			copies,
		)
	}
}
