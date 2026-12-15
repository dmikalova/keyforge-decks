package web

import "testing"

func TestAbilityStats(t *testing.T) {
	t.Parallel()

	got := abilityStats(map[string]int{"reap": 3, "play": 2, "beforefight": 1})

	want := []struct{ label, query string }{
		{"Play", "card(ability:play -type:action)>=2"},
		{"Reap", "card(ability:reap -type:action)>=3"},
		{"Before Fight", "card(ability:beforefight -type:action)>=1"},
	}
	if len(got) != len(want) {
		t.Fatalf("abilityStats = %+v", got)
	}

	for i, w := range want {
		if got[i].Label != w.label || got[i].Query != w.query || got[i].Icon.URL == "" {
			t.Errorf("row %d = %+v, want %s %s", i, got[i], w.label, w.query)
		}
	}
}
