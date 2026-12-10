package web

import (
	"strings"
	"testing"
)

// TestHouseIconOfElders checks that Elders shows the badge of Mars.
func TestHouseIconOfElders(t *testing.T) {
	i := HouseIcon("elders", "Elders")
	if !strings.HasSuffix(i.URL, "/house-circle/mars.webp") || i.Label != "Elders" {
		t.Errorf("HouseIcon(elders) = %+v, want the Mars badge", i)
	}
}
