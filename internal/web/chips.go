package web

import (
	"strconv"
	"strings"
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
