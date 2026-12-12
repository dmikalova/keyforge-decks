package web

import (
	"cmp"
	"slices"
	"strings"

	"github.com/a-h/templ"
)

// iconBase is where keyforge-data publishes the shared icons (its ADR 0010).
// The page draws an SVG icon as a CSS mask straight from the bucket: a mask
// image from another origin needs CORS, and the public bucket allows GET from
// any origin. The card gallery does the same.
const iconBase = "https://storage.googleapis.com/mklv-keyforge-cards-public/images/icons/"

// Icon is one icon image. An SVG icon draws with currentColor, so the page
// shows it as a CSS mask in the text color. A webp icon has its own colors.
type Icon struct {
	URL   string
	Mask  bool
	Label string
}

// MaskStyle is the style that sets the mask image of a mask icon. The URL
// has no quotes: templ escapes quotes in a style attribute, and icon URLs
// have no spaces, quotes or parentheses.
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
	rarityIcons = setOf(
		"common", "uncommon", "rare", "special", "anomaly", "skybeast", "revenant",
	)
	setIcons = setOf(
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

// HouseIcon returns the round house badge of a house slug, as on the Master
// Vault deck page, or the zero Icon (keyforge-data ADR 0013). Elders has no
// badge of its own, so it shows the badge of Mars.
func HouseIcon(slug, label string) Icon {
	if slug == "elders" {
		slug = "mars"
	}

	if !houseIcons[slug] {
		return Icon{}
	}

	return Icon{URL: iconBase + "house-circle/" + slug + ".webp", Label: label}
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

// Bonus is one bonus icon of a card copy, with the icon that keyforge-data
// publishes for it: a full-color image, not a mask.
type Bonus struct {
	Kind  string
	Label string
	Icon  Icon
	// Key is the key of the icon in the bonus: search field.
	Key string
}

// bonusLabels name the bonus icon kinds that have a published bonus icon.
// "power" is the +1 power icon of Draconian Measures.
var bonusLabels = map[string]string{
	"aember":  "Æmber",
	"capture": "Capture",
	"damage":  "Damage",
	"draw":    "Draw",
	"discard": "Discard",
	"power":   "+1 Power",
}

// NewBonus returns the bonus icon of a kind. Master Vault names the æmber
// icon "amber". A house name is the house enhancement of the newer sets, and
// houseName names the house slug.
func NewBonus(kind string, houseName func(string) string) Bonus {
	k := strings.ToLower(kind)
	if k == "amber" {
		k = "aember"
	}

	if label, ok := bonusLabels[k]; ok {
		return Bonus{
			Kind: k, Label: label, Key: bonusKey(k),
			Icon: Icon{URL: iconBase + "bonus/" + k + ".svg", Label: label},
		}
	}

	// Master Vault writes a house with spaces: "star alliance".
	if slug := strings.NewReplacer(" ", "", "-", "").Replace(k); houseIcons[slug] {
		name := houseName(slug)

		return Bonus{Kind: "house", Label: name, Icon: HouseIcon(slug, name), Key: slug}
	}

	return Bonus{Kind: "other", Label: kind, Key: k}
}

// bonusKey returns the key of a bonus icon kind in the bonus: search field.
// The deck index keeps the Master Vault name "amber" for Æmber.
func bonusKey(kind string) string {
	if kind == "aember" {
		return "amber"
	}

	return kind
}

// BonusIcons returns the bonus icons of a copy in the order that the card
// shows them: the house icons first, then the other icons in the Master
// Vault order.
func BonusIcons(kinds []string, houseName func(string) string) []Bonus {
	out := make([]Bonus, 0, len(kinds))
	for _, k := range kinds {
		out = append(out, NewBonus(k, houseName))
	}

	slices.SortStableFunc(out, func(a, b Bonus) int {
		return cmp.Compare(boolRank(a.Kind != "house"), boolRank(b.Kind != "house"))
	})

	return out
}

func boolRank(b bool) int {
	if b {
		return 1
	}

	return 0
}

// MarkIcon returns the mark icon of a special copy, "maverick" or "legacy",
// as a mask in the text color.
func MarkIcon(kind, label string) Icon {
	return Icon{URL: iconBase + "mark/" + kind + ".svg", Mask: true, Label: label}
}
