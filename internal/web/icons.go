package web

import (
	"strings"

	"github.com/a-h/templ"
)

// iconBase is the icon proxy of the site (server.IconOrigin). The page draws
// an SVG icon as a CSS mask, and a mask image must come from the same
// origin. The card gallery does the same.
const iconBase = "/icons/"

// Icon is one icon image. An SVG icon draws with currentColor, so the page
// shows it as a CSS mask in the text color. A webp icon has its own colors.
type Icon struct {
	URL   string
	Mask  bool
	Label string
}

// MaskStyle is the style that sets the mask image of a mask icon. The URL
// has no quotes: templ escapes quotes in a style attribute, and icon paths
// have only letters, digits, and slashes.
func (i Icon) MaskStyle() templ.SafeCSS {
	return templ.SafeCSS("--ico:url(" + i.URL + ")")
}

// The icons that keyforge-data publishes. A value without an icon shows its
// text only.
var (
	houseIcons = setOf(
		"brobnar", "dis", "ekwidon", "geistoid", "ironyxrebels", "keyraken", "logos", "mars",
		"ouboros", "redemption", "sanctum", "saurian", "shadows", "skyborn", "staralliance",
		"unfathomable", "untamed",
	)
	rarityIcons = setOf("common", "uncommon", "rare", "special", "anomaly")
	setIcons    = setOf(
		"aemberskies", "ageofascension", "anomalyexpansion", "callofthearchons", "crucibleclash",
		"darktidings", "discovery", "draconianmeasures", "grimreminders", "martiancivilwar",
		"massmutation", "menagerie", "moremutation", "propheticvisions", "tokensofchange",
		"unchained2022", "vaultmasters2023", "vaultmasters2024", "vaultmasters2025",
		"vaultmasters2026", "windsofexchange", "worldscollide",
	)
)

func setOf(names ...string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}

	return m
}

// HouseIcon returns the icon of a house slug, or the zero Icon.
func HouseIcon(slug, label string) Icon {
	if !houseIcons[slug] {
		return Icon{}
	}

	return Icon{URL: iconBase + "house/" + slug + ".webp", Label: label}
}

// RarityIcon returns the icon of a rarity, or the zero Icon. The rarity Token
// Creature uses the token creature type icon.
func RarityIcon(rarity string) Icon {
	r := strings.ToLower(rarity)
	if r == "token creature" {
		return Icon{URL: iconBase + "type/tokencreature.svg", Mask: true, Label: rarity}
	}

	if !rarityIcons[r] {
		return Icon{}
	}

	return Icon{URL: iconBase + "rarity/" + r + ".svg", Mask: true, Label: rarity}
}

// SetIcon returns the icon of a set slug, or the zero Icon.
func SetIcon(slug, label string) Icon {
	if !setIcons[slug] {
		return Icon{}
	}

	return Icon{URL: iconBase + "set/" + slug + ".svg", Mask: true, Label: label}
}

// Bonus is one bonus icon of a card copy. The aember and house icons are
// published images. The other kinds (capture, damage, draw, discard) have no
// published icon, so the page draws its own glyph by Kind.
type Bonus struct {
	Kind  string
	Label string
	Icon  Icon
}

// bonusLabels name the bonus icon kinds for people.
var bonusLabels = map[string]string{
	"aember":  "Æmber",
	"amber":   "Æmber",
	"capture": "Capture",
	"damage":  "Damage",
	"draw":    "Draw",
	"discard": "Discard",
}

// NewBonus returns the bonus icon of a kind. houseName names a house slug.
func NewBonus(kind string, houseName func(string) string) Bonus {
	k := strings.ToLower(kind)

	switch k {
	case "aember", "amber":
		return Bonus{
			Kind: "aember", Label: "Æmber",
			Icon: Icon{URL: iconBase + "stat/aember.webp", Label: "Æmber"},
		}
	case "capture", "damage", "draw", "discard":
		return Bonus{Kind: k, Label: bonusLabels[k]}
	}

	if houseIcons[k] {
		name := houseName(k)

		return Bonus{Kind: "house", Label: name, Icon: HouseIcon(k, name)}
	}

	return Bonus{Kind: "other", Label: kind}
}
