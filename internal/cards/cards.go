// Package cards keeps the parts of the card dataset of keyforge-data that
// the deck index does not hold: the Menagerie packets, and the cards that
// the related cards of a card view name.
//
// The dataset is optional. A load error is logged, and the deck page then
// shows no packets and no related cards.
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

// The confidences of a packet model (card.Packet.Confidence).
const (
	ConfidenceNone = "none"
	ConfidenceLow  = "low"
)

// Data is one dataset version.
type Data struct {
	version string
	packets []card.Packet
	byID    map[string]*card.Card
}

// NewData indexes a dataset.
func NewData(ds *card.Dataset) *Data {
	d := &Data{
		version: ds.Version,
		packets: ds.Packets,
		byID:    make(map[string]*card.Card, len(ds.Cards)),
	}

	for i := range ds.Cards {
		d.byID[ds.Cards[i].ID] = &ds.Cards[i]
	}

	return d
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
	// Likely is true for a packet that the model is not sure of (Likely).
	Likely bool
}

// Likely reports whether a packet model is not sure: a model with a low
// confidence, or a model of one card. A model of one card has one
// signature feature, a card title, and no other feature that half of the
// packet decks have. Such a card can be a random pick of the deck, with
// the cards that its deck rules pull in (Niffle Kong).
func Likely(p card.Packet) bool {
	if p.Confidence == ConfidenceLow {
		return true
	}

	signatures, common := 0, 0
	plain := false

	for _, c := range p.Cards {
		switch {
		case c.Signature:
			signatures++
			plain = c.Title != "" && c.Trait == "" && !c.Token
		case c.In >= oneCardShare:
			common++
		}
	}

	return signatures == 1 && plain && common == 0
}

// oneCardShare is the share of the packet decks of a feature that makes a
// model of more than one card.
const oneCardShare = 0.5

// DeckPackets returns the packets that a deck has, in the order of the
// dataset. It skips the packets without a model (confidence "none"). A nil
// Data has no packets.
func (d *Data) DeckPackets(deck card.PacketDeck) []Packet {
	if d == nil {
		return nil
	}

	var out []Packet

	for _, p := range d.packets {
		if p.Confidence == ConfidenceNone || len(p.Cards) == 0 || !p.Has(deck) {
			continue
		}

		out = append(out, Packet{Name: p.Name, Description: p.Description, Likely: Likely(p)})
	}

	return out
}

// Source loads the dataset from the pointer file (card.LatestPath) at URL,
// and keeps the last good version.
type Source struct {
	url  string
	http *http.Client
	log  *slog.Logger

	mu   sync.Mutex
	data atomic.Pointer[Data]
}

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

	s.data.Store(NewData(&ds))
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
