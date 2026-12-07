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

// packet is a rule model where Clock gives the packet. Gear alone does not:
// its weight is under the minimum score.
func packet(name, confidence string) card.Packet {
	return card.Packet{
		Name:       name,
		Confidence: confidence,
		MinScore:   1,
		Cards: []card.PacketCard{
			{Title: "Clock", Weight: 1},
			{Title: "Gear", Weight: 0.5},
			{Title: "Ticker", Token: true},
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
		packet("Leader", card.PacketLow),
	}})
	d.packets[0].Description = "Clocks appear."

	deck := func(titles ...string) card.PacketDeck {
		pd := card.PacketDeck{Token: "Ticker"}
		for _, t := range titles {
			pd.Add(t, nil)
		}

		return pd
	}

	got := d.DeckPackets("", deck("Clock", "Gear"))
	if len(got) != 2 || got[0] != (Packet{Name: "Clocks", Description: "Clocks appear."}) ||
		got[1] != (Packet{Name: "Leader"}) {
		t.Errorf("packets = %+v", got)
	}

	if got := d.DeckPackets("", card.PacketDeck{}); len(got) != 0 {
		t.Errorf("packets of a deck without the cards = %+v", got)
	}

	// A confirmed deck gets its confirmed packets, not the rules.
	d.confirmed = map[string][]string{"abc": {"Leader"}}
	if got := d.DeckPackets(
		"abc",
		deck("Clock", "Gear"),
	); len(got) != 1 ||
		got[0].Name != "Leader" {
		t.Errorf("packets of a confirmed deck = %+v", got)
	}

	var nilData *Data
	if nilData.DeckPackets("", deck("Clock")) != nil || nilData.Card("x") != nil {
		t.Error("a nil Data has data")
	}
}

// TestDeckPacketsTwice checks that a deck with a Leader in each of 2 houses
// shows the Leader packet twice.
func TestDeckPacketsTwice(t *testing.T) {
	t.Parallel()

	d := NewData(&card.Dataset{Packets: []card.Packet{{
		Name: "Leader", Confidence: "high", Titular: true, MinScore: 1, Fill: 0.75, Max: 2,
		Cards: []card.PacketCard{
			{Title: "Eldest Bear", Weight: 0.75},
			{Title: "Lord Invidius", Weight: 0.75},
		},
	}}})

	var deck card.PacketDeck
	deck.AddIn("Eldest Bear", "untamed", nil)
	deck.AddIn("Lord Invidius", "dis", nil)

	got := d.DeckPackets("", deck)
	if len(got) != 2 || got[0].Name != "Leader" || got[1].Name != "Leader" {
		t.Errorf("packets = %+v", got)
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

// TestCardPackets checks the packets of a card title, as the gallery shows
// them: each card of a rule model, the members too, but not a packet
// without a model.
func TestCardPackets(t *testing.T) {
	t.Parallel()

	d := NewData(&card.Dataset{
		Packets: []card.Packet{
			packet("Clocks", "high"),
			{
				Name:       "No model",
				Confidence: ConfidenceNone,
				Cards:      []card.PacketCard{{Title: "Clock"}},
			},
		},
		Labels: map[string]map[string]string{"keywords": {"splash-attack": "Splash-Attack"}},
	})

	if got := d.CardPackets("Gear"); len(got) != 1 || got[0].Name != "Clocks" {
		t.Errorf("Gear packets = %+v", got)
	}

	if got := d.CardPackets("Clock"); len(got) != 1 {
		t.Errorf("Clock packets = %+v, want only the packet with a model", got)
	}

	if d.Label("keywords", "splash-attack") != "Splash-Attack" || d.Label("keywords", "x") != "" {
		t.Error("labels")
	}

	var nilData *Data
	if nilData.CardPackets("Clock") != nil || nilData.Label("keywords", "splash-attack") != "" {
		t.Error("a nil Data has packets or labels")
	}
}
