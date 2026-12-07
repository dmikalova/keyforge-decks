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

// ConfidenceNone is the confidence of a packet without a model
// (card.Packet.Confidence).
const ConfidenceNone = "none"

// Data is one dataset version.
type Data struct {
	version string
	packets []card.Packet
	// confirmed are the confirmed packet names of decks, by deck ID.
	confirmed map[string][]string
	byID      map[string]*card.Card
	// byTitle are the packets that each card title is a part of.
	byTitle map[string][]Packet
	labels  map[string]map[string]string
}

// NewData indexes a dataset.
func NewData(ds *card.Dataset) *Data {
	d := &Data{
		version:   ds.Version,
		packets:   ds.Packets,
		confirmed: ds.ConfirmedPackets,
		byID:      make(map[string]*card.Card, len(ds.Cards)),
		byTitle:   cardPackets(ds.Packets),
		labels:    ds.Labels,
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
}

// DeckPackets returns the packets of the deck with the ID, in the order of
// the dataset: the packets that a person confirmed for the deck, else the
// packets of the rules (card.PacketsOf). The rules skip the packets without
// a model, and the titular packets of a deck with 2 other packets. A nil
// Data has no packets.
func (d *Data) DeckPackets(id string, deck card.PacketDeck) []Packet {
	if d == nil {
		return nil
	}

	var out []Packet

	for _, i := range card.PacketsOf(d.packets, d.confirmed[id], deck) {
		p := d.packets[i]
		out = append(out, Packet{Name: p.Name, Description: p.Description})
	}

	return out
}

// CardPackets returns the Menagerie packets that a card title is a part
// of, as the card gallery shows them. A nil Data has no packets.
func (d *Data) CardPackets(title string) []Packet {
	if d == nil {
		return nil
	}

	return d.byTitle[title]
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

// cardPackets maps each card title to the packets that it is a part of.
// Each card feature of a packet rule model counts: the member cards too.
// A list feature names all its titles (AnyOf). It skips the packets
// without a model.
func cardPackets(ps []card.Packet) map[string][]Packet {
	out := map[string][]Packet{}

	for _, p := range ps {
		if p.Confidence == ConfidenceNone || p.MinScore == 0 {
			continue
		}

		seen := map[string]bool{}

		for _, c := range p.Cards {
			titles := c.AnyOf
			if len(titles) == 0 && c.Title != "" {
				titles = []string{c.Title}
			}

			for _, t := range titles {
				if !seen[t] {
					seen[t] = true
					out[t] = append(out[t], Packet{Name: p.Name, Description: p.Description})
				}
			}
		}
	}

	return out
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
