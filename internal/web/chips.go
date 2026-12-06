package web

import (
	"strconv"
	"strings"
	"sync"

	"github.com/a-h/templ"
	kfui "github.com/dmikalova/keyforge-ui"
)

// atLeast returns the search for the decks with at least n of field, such
// as "type:action>=16". For 0 it is the search for none: "type:upgrade=0".
func atLeast(field string, n int) string {
	if n <= 0 {
		return field + "=0"
	}

	return field + ">=" + strconv.Itoa(n)
}

// maskIcon returns a shared icon at path as a mask in the text color, or
// the zero Icon for an empty path.
func maskIcon(path, label string) Icon {
	if path == "" {
		return Icon{}
	}

	return Icon{URL: iconBase + path, Mask: true, Label: label}
}

// TypeIcon returns the type icon of a card row. A token creature shows the
// creature icon: its rarity place has the token creature icon.
func TypeIcon(t string) Icon {
	key := strings.ReplaceAll(strings.ToLower(t), " ", "")
	if key == "tokencreature" {
		key = "creature"
	}

	switch key {
	case "action", "artifact", "creature", "upgrade", "prophecy", "archonpower", "tide":
		return maskIcon("type/"+key+".svg", t)
	}

	return Icon{}
}

// SiteIconURL returns the URL of the icon of another site: "mastervault"
// or "decksofkeyforge".
func SiteIconURL(site string) string { return iconBase + "site/" + site + ".webp" }

// fullColor are the stat icons that keep their own colors: the æmber pip
// and the power and armor badges.
var fullColor = map[string]bool{
	"stat/aember.svg": true, "stat/power-badge.svg": true, "stat/armor-badge.svg": true,
}

// statIcon returns the icon of a stat: a full-color image for the æmber,
// power and armor icons, else a mask in the muted color.
func statIcon(path, label string) Icon {
	if fullColor[path] {
		return Icon{URL: iconBase + path, Label: label}
	}

	return maskIcon(path, label)
}

// houseColors are the seed colors of the house themes, by house slug. A
// house slug has no hyphen ("staralliance"), and a theme name can have one
// ("star-alliance").
var houseColors = sync.OnceValue(func() map[string]string {
	out := map[string]string{}

	cfg, err := kfui.ThemeConfig()
	if err != nil {
		return out
	}

	for _, t := range cfg.Themes {
		out[strings.ReplaceAll(t.Name, "-", "")] = t.Seed
	}

	return out
})

// HouseColor returns the seed color of the theme of a house, or "".
func HouseColor(slug string) string { return houseColors()[slug] }

// SetShares sets the share of each stat and keyword count: the percent of
// the decks with a lower count. share returns false when it does not know.
func (v *DeckView) SetShares(share func(field string, n int) (int, bool)) {
	for _, ss := range [][]Stat{v.Stats, v.Keywords} {
		for i := range ss {
			ss[i].Share, ss[i].HasShare = share(ss[i].Field, ss[i].Value)
		}
	}
}

// ShareStyle is the width of the share bar of a stat.
func (s Stat) ShareStyle() templ.SafeCSS {
	return templ.SafeCSS("width:" + strconv.Itoa(s.Share) + "%")
}

// HouseStyle sets the house color of a heading, for its underline.
func (h HouseGroup) HouseStyle() templ.SafeCSS {
	if h.Color == "" {
		return ""
	}

	return templ.SafeCSS("--house:" + h.Color)
}

// shareTitle explains the line of a count: its search, and its share.
func (s Stat) shareTitle() string {
	t := "Search: " + s.Query
	if s.HasShare {
		t += ". " + strconv.Itoa(s.Share) + "% of the decks have fewer."
	}

	return t
}
