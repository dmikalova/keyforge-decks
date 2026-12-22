package web

import (
	"testing"

	kfui "github.com/dmikalova/keyforge-ui"
)

// TestHouseIconOfElders checks that Elders shows the badge of Mars.
func TestHouseIconOfElders(t *testing.T) {
	i := HouseIcon("elders", "Elders")
	if i.URL != kfui.Icon("house-circle/mars.webp") || i.Label != "Elders" {
		t.Errorf("HouseIcon(elders) = %+v, want the Mars badge", i)
	}
}
