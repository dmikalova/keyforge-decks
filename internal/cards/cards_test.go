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

// TestPackets checks that Packets gives the packets and the confirmed
// names of the dataset, and nothing for a nil Data.
func TestPackets(t *testing.T) {
	t.Parallel()

	d := NewData(&card.Dataset{
		Packets:          []card.Packet{packet("Clocks", "high")},
		ConfirmedPackets: map[string][]string{"deck": {"Clocks"}},
	})

	ps, confirmed := d.Packets()
	if len(ps) != 1 || ps[0].Name != "Clocks" || confirmed["deck"][0] != "Clocks" {
		t.Errorf("Packets = %+v, %v", ps, confirmed)
	}

	var nilData *Data
	if ps, confirmed := nilData.Packets(); ps != nil || confirmed != nil {
		t.Errorf("nil Packets = %+v, %v", ps, confirmed)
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

	var loads atomic.Int32

	s.OnLoad(func(d *Data) {
		if ps, _ := d.Packets(); len(ps) == 1 {
			loads.Add(1)
		}
	})

	for range 2 {
		if err := s.Refresh(context.Background()); err != nil {
			t.Fatal(err)
		}
	}

	if gets.Load() != 1 {
		t.Errorf("the dataset was read %d times", gets.Load())
	}

	if loads.Load() != 1 {
		t.Errorf("OnLoad got %d datasets, want 1", loads.Load())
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

// TestLabels checks the names of the data values for people.
func TestLabels(t *testing.T) {
	t.Parallel()

	d := NewData(&card.Dataset{
		Labels: map[string]map[string]string{"keywords": {"splash-attack": "Splash-Attack"}},
	})

	if d.Label("keywords", "splash-attack") != "Splash-Attack" || d.Label("keywords", "x") != "" {
		t.Error("labels")
	}

	var nilData *Data
	if nilData.Label("keywords", "splash-attack") != "" {
		t.Error("a nil Data has labels")
	}
}

// TestCards checks that the data gives every card of its dataset, for the
// card refresh of the deck index.
func TestCards(t *testing.T) {
	d := NewData(&card.Dataset{Cards: []card.Card{{ID: "a"}, {ID: "b"}}})
	if got := d.Cards(); len(got) != 2 || got[1].ID != "b" {
		t.Errorf("Cards() = %v", got)
	}

	var none *Data
	if got := none.Cards(); got != nil {
		t.Errorf("nil Cards() = %v", got)
	}
}
