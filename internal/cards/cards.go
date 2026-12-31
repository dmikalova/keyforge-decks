// Package cards keeps the parts of the card dataset of keyforge-data that
// the deck index does not hold: the fields of the cards for the card views,
// and the labels. It also has the newest packet models for the index.
//
// The dataset is optional. A load error is logged, and the deck page then
// shows the packets of the index snapshot.
package cards

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dmikalova/keyforge-data/card"
)

// DefaultInterval is the time between two reads of the dataset pointer.
const DefaultInterval = time.Hour

// The largest files that the loader reads.
const (
	maxPointer = 64 << 10
	maxDataset = 256 << 20
)

// ConfidenceNone is the confidence of a packet without a model
// (card.Packet.Confidence).
const ConfidenceNone = "none"

// Data is one dataset version.
type Data struct {
	version string
	packets []card.Packet
	// confirmed are the confirmed packet names of decks, by deck ID.
	confirmed map[string][]string
	cards     []card.Card
	byID      map[string]*card.Card
	labels    map[string]map[string]string
}

// NewData indexes a dataset.
func NewData(ds *card.Dataset) *Data {
	d := &Data{
		version:   ds.Version,
		packets:   ds.Packets,
		confirmed: ds.ConfirmedPackets,
		cards:     ds.Cards,
		byID:      make(map[string]*card.Card, len(ds.Cards)),
		labels:    ds.Labels,
	}

	for i := range ds.Cards {
		d.byID[ds.Cards[i].ID] = &ds.Cards[i]
	}

	return d
}

// Cards returns every card of the dataset. A nil Data has no cards.
func (d *Data) Cards() []card.Card {
	if d == nil {
		return nil
	}

	return d.cards
}

// Card returns the card of a gallery card ID, or nil. A nil Data has no
// cards.
func (d *Data) Card(id string) *card.Card {
	if d == nil {
		return nil
	}

	return d.byID[id]
}

// Packet is one packet of a deck.
type Packet struct {
	Name        string
	Description string
}

// Packets returns the Menagerie packets and the confirmed packet names of
// the decks, by deck ID. A nil Data has none.
func (d *Data) Packets() ([]card.Packet, map[string][]string) {
	if d == nil {
		return nil, nil
	}

	return d.packets, d.confirmed
}

// Label returns the name for people of a data value of a kind, such as
// "keywords" and "splash-attack" (card.Dataset.Labels), or "" if the
// dataset has none. A nil Data has no labels.
func (d *Data) Label(kind, value string) string {
	if d == nil {
		return ""
	}

	return d.labels[kind][value]
}

// Source loads the dataset from the pointer file (card.LatestPath) at URL,
// and keeps the last good version.
type Source struct {
	url  string
	http *http.Client
	log  *slog.Logger

	mu      sync.Mutex
	data    atomic.Pointer[Data]
	locales atomic.Pointer[Locales]
	// onLoad gets each new dataset (OnLoad).
	onLoad func(*Data)
}

// OnLoad calls fn with each dataset that Refresh loads. Call it before Run.
func (s *Source) OnLoad(fn func(*Data)) { s.onLoad = fn }

// NewSource returns a source of the pointer URL. An empty URL gives a
// source without data.
func NewSource(url string, client *http.Client, log *slog.Logger) *Source {
	if client == nil {
		client = &http.Client{Timeout: time.Minute}
	}

	if log == nil {
		log = slog.Default()
	}

	return &Source{url: url, http: client, log: log}
}

// Data returns the last good dataset, or nil. A nil Source has no data.
func (s *Source) Data() *Data {
	if s == nil {
		return nil
	}

	return s.data.Load()
}

// Set makes d the current dataset, for tests and local work.
func (s *Source) Set(d *Data) { s.data.Store(d) }

// Refresh reads the pointer file, and the dataset when its version
// changed. On an error it keeps the last good dataset.
func (s *Source) Refresh(ctx context.Context) error {
	if s.url == "" {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	var latest card.Latest
	if err := s.getJSON(ctx, s.url, maxPointer, &latest); err != nil {
		return fmt.Errorf("the dataset pointer: %w", err)
	}

	if latest.Version == "" || latest.URL == "" {
		return errors.New("cards: the dataset pointer has no version")
	}

	// The translations are extra: an error keeps the last good ones.
	defer func() {
		if err := s.refreshLocales(ctx); err != nil && ctx.Err() == nil {
			s.log.Warn("refresh the translations", "error", err)
		}
	}()

	if d := s.data.Load(); d != nil && d.version == latest.Version {
		return nil
	}

	var ds card.Dataset
	if err := s.getJSON(ctx, latest.URL, maxDataset, &ds); err != nil {
		return fmt.Errorf("the dataset %s: %w", latest.Version, err)
	}

	if ds.Version == "" {
		ds.Version = latest.Version
	}

	d := NewData(&ds)
	s.data.Store(d)

	if s.onLoad != nil {
		s.onLoad(d)
	}
	s.log.Info("dataset loaded", "version", ds.Version, "cards", len(ds.Cards),
		"packets", len(ds.Packets))

	return nil
}

// Run reads the dataset now and then at each interval, until the context
// ends. It logs the errors.
func (s *Source) Run(ctx context.Context, interval time.Duration) {
	if s.url == "" {
		return
	}

	t := time.NewTicker(interval)
	defer t.Stop()

	for {
		if err := s.Refresh(ctx); err != nil && ctx.Err() == nil {
			s.log.Warn("refresh the dataset", "error", err)
		}

		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// getJSON reads a JSON file of at most limit bytes into v.
func (s *Source) getJSON(ctx context.Context, url string, limit int64, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}

	resp, err := s.http.Do(req)
	if err != nil {
		return err
	}

	defer func() {
		if err := resp.Body.Close(); err != nil {
			s.log.Warn("close the dataset response", "error", err)
		}
	}()

	if resp.StatusCode != http.StatusOK {
		return errors.New(resp.Status)
	}

	return json.NewDecoder(io.LimitReader(resp.Body, limit)).Decode(v)
}
