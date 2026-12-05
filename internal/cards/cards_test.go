package cards

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/dmikalova/keyforge-data/card"
)

// packet is a model whose signature card Clock gives the packet. Gear alone
// does not: it is no signature card.
func packet(name, confidence string) card.Packet {
	return card.Packet{
		Name:       name,
		Confidence: confidence,
		Prior:      -2,
		Cards: []card.PacketCard{
			{Title: "Clock", Signature: true, In: 0.99, Out: 0.0001},
			{Title: "Gear", In: 0.5, Out: 0.4},
			{Title: "Ticker", Token: true, In: 0.9, Out: 0.01},
		},
	}
}

func TestDeckPackets(t *testing.T) {
	t.Parallel()

	none := packet("Unknown", ConfidenceNone)
	d := NewData(&card.Dataset{Packets: []card.Packet{
		packet("Clocks", "high"),
		{Name: "No model", Confidence: ConfidenceNone},
		none,
		packet("Leader", ConfidenceLow),
	}})
	d.packets[0].Description = "Clocks appear."

	deck := func(titles ...string) card.PacketDeck {
		pd := card.PacketDeck{Token: "Ticker"}
		for _, t := range titles {
			pd.Add(t, nil)
		}

		return pd
	}

	got := d.DeckPackets(deck("Clock", "Gear"))
	if len(got) != 2 || got[0] != (Packet{Name: "Clocks", Description: "Clocks appear."}) ||
		got[1] != (Packet{Name: "Leader", Likely: true}) {
		t.Errorf("packets = %+v", got)
	}

	if got := d.DeckPackets(card.PacketDeck{}); len(got) != 0 {
		t.Errorf("packets of a deck without the cards = %+v", got)
	}

	var nilData *Data
	if nilData.DeckPackets(deck("Clock")) != nil || nilData.Card("x") != nil {
		t.Error("a nil Data has data")
	}
}

func TestSourceRefresh(t *testing.T) {
	t.Parallel()

	var gets atomic.Int32

	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	mux.HandleFunc("/"+card.LatestPath, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(card.Latest{Version: "v1", URL: srv.URL + "/v1.json"})
	})
	mux.HandleFunc("/v1.json", func(w http.ResponseWriter, _ *http.Request) {
		gets.Add(1)
		_ = json.NewEncoder(w).Encode(card.Dataset{
			Version: "v1",
			Cards:   []card.Card{{ID: "troll-brobnar", Title: "Troll"}},
			Packets: []card.Packet{packet("Clocks", "high")},
		})
	})

	s := NewSource(srv.URL+"/"+card.LatestPath, nil, nil)
	if s.Data() != nil {
		t.Fatal("data before the load")
	}

	for range 2 {
		if err := s.Refresh(context.Background()); err != nil {
			t.Fatal(err)
		}
	}

	if gets.Load() != 1 {
		t.Errorf("the dataset was read %d times", gets.Load())
	}

	if c := s.Data().Card("troll-brobnar"); c == nil || c.Title != "Troll" {
		t.Errorf("card = %+v", c)
	}

	bad := NewSource(srv.URL+"/nothing", nil, nil)
	if err := bad.Refresh(context.Background()); err == nil {
		t.Error("no error for a missing pointer")
	}

	if err := NewSource("", nil, nil).Refresh(context.Background()); err != nil {
		t.Errorf("a source without a URL: %v", err)
	}

	var nilSource *Source
	if nilSource.Data() != nil {
		t.Error("a nil Source has data")
	}
}

func TestLikely(t *testing.T) {
	t.Parallel()

	one := card.Packet{Confidence: "high", Cards: []card.PacketCard{
		{Title: "Niffle Kong", Signature: true, In: 1},
		{Title: "Niffle Ape", In: 0.4},
	}}
	trait := card.Packet{Confidence: "high", Cards: []card.PacketCard{
		{Trait: "niffle", Min: 3, Signature: true, In: 1},
	}}
	pulled := card.Packet{Confidence: "high", Cards: []card.PacketCard{
		{Title: "Niffle Kong", Signature: true, In: 1},
		{Title: "Niffle Queen", In: 0.6},
	}}
	two := card.Packet{Confidence: "high", Cards: []card.PacketCard{
		{Title: "Clock", Signature: true, In: 0.6},
		{Title: "Chronometer", Signature: true, In: 0.6},
	}}

	for name, c := range map[string]struct {
		p    card.Packet
		want bool
	}{
		"one card":       {one, true},
		"low confidence": {packet("Leader", ConfidenceLow), true},
		"a trait":        {trait, false},
		"a common card":  {pulled, false},
		"two signatures": {two, false},
		"high":           {packet("Clocks", "high"), false},
	} {
		if got := Likely(c.p); got != c.want {
			t.Errorf("%s: Likely = %v, want %v", name, got, c.want)
		}
	}
}
