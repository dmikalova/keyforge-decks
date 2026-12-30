package tracking

import (
	"slices"
	"testing"
)

func TestIsLocationKey(t *testing.T) {
	for k, want := range map[string]bool{
		"location": true, "location_clone_1": true, "location_clone_12": true,
		"location_clone_0": false, "location_clone_01": false, "location_clone_": false,
		"location_clone_x": false, "location.status": false, "locations": false, "wins": false,
	} {
		if got := IsLocationKey(k); got != want {
			t.Errorf("IsLocationKey(%q) = %v, want %v", k, got, want)
		}
	}
}

func TestDeckLocations(t *testing.T) {
	copies := []Copy{
		{ID: "b", Slot: "C200"},
		{ID: "a", Slot: "C123"},
		{ID: "c", Slot: "D1", Clone: true, History: []CopyRow{{At: 50}, {At: 20}}},
		{ID: "d", Slot: "E9", Clone: true, History: []CopyRow{{At: 10}}},
		{ID: "e", Clone: true},
		{ID: "f", Slot: ""},
	}

	got := DeckLocations(copies, nil)
	if len(got) != 3 || got[0].Key != "location" || got[0].Text != "C123, C200" ||
		got[1].Key != "location_clone_1" || got[1].Text != "E9" ||
		got[2].Key != "location_clone_2" || got[2].Text != "D1" {
		t.Fatalf("locations = %+v", got)
	}

	if !slices.Equal(got[0].Parts, []string{"C123", "C200"}) {
		t.Errorf("parts = %v", got[0].Parts)
	}

	// A deck without a copy has the main field with no text.
	if got := DeckLocations(nil, nil); len(got) != 1 || got[0].Text != "" {
		t.Errorf("no copies: %+v", got)
	}

	// A manual text wins while the copies give its base.
	ov := map[string]LocOverride{
		"location":         {Body: "garage", Base: "C123, C200"},
		"location_clone_2": {Body: "old", Base: "D0"},
	}

	got = DeckLocations(copies, ov)
	if got[0].Text != "garage" || !got[0].Manual ||
		!slices.Equal(got[0].Parts, []string{"garage"}) {
		t.Errorf("manual text: %+v", got[0])
	}

	// The base of the clone is not its slot any more: the copy changed.
	if got[2].Text != "D1" || got[2].Manual {
		t.Errorf("a stale manual text: %+v", got[2])
	}

	// A manual text on a deck without a copy stays until a copy comes.
	got = DeckLocations(nil, map[string]LocOverride{"location": {Body: "box 3"}})
	if got[0].Text != "box 3" || !got[0].Manual {
		t.Errorf("manual without a copy: %+v", got[0])
	}

	got = DeckLocations(
		[]Copy{{ID: "a", Slot: "A1"}},
		map[string]LocOverride{"location": {Body: "box 3"}},
	)
	if got[0].Text != "A1" || got[0].Manual {
		t.Errorf("a copy came: %+v", got[0])
	}
}

func TestMatchLocationTexts(t *testing.T) {
	by := map[string][]LocationText{
		"d1": DeckLocations(
			[]Copy{{ID: "a", Slot: "B215"}, {ID: "b", Slot: "D312", Clone: true}},
			nil,
		),
		"d2": DeckLocations([]Copy{{ID: "c", Slot: "B300"}}, nil),
		"d3": DeckLocations(nil, map[string]LocOverride{"location": {Body: "Shelf 2"}}),
		"d4": DeckLocations(nil, nil),
	}

	for _, c := range []struct {
		key, op, want string
		decks         []string
	}{
		{"location", "=", "b215", []string{"d1"}},
		{"location", ":", "B", []string{"d1", "d2"}},
		{"location", ":", "D", []string{"d1"}},
		{"location", ":", "shelf", []string{"d3"}},
		{"location", "=", "shelf", nil},
		{"location", "=", "Shelf 2", []string{"d3"}},
		{"location", ":", "", []string{"d1", "d2", "d3"}},
		{"location", "!=", "b215", []string{"d1"}},
		{"location_clone_1", "=", "D312", []string{"d1"}},
		{"location_clone_1", ":", "B", nil},
		{"location_clone_2", ":", "", nil},
	} {
		got := MatchLocationTexts(by, c.key, c.op, c.want)
		slices.Sort(got)

		if !slices.Equal(got, c.decks) {
			t.Errorf("%s %s %q = %v, want %v", c.key, c.op, c.want, got, c.decks)
		}
	}
}
