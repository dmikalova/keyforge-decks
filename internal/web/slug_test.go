package web

import (
	"strings"
	"testing"
)

func TestSlug(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]string{
		"Master Teller Mackinnon":             "master-teller-mackinnon",
		"Bolt, the Ultra-Fast Zealot":         "bolt-the-ultra-fast-zealot",
		"Mackinnon’s Bold Quest":              "mackinnons-bold-quest",
		"Señora Jãrroyã of the Æmber Forge":   "senora-jarroya-of-the-aember-forge",
		"Großer Weiß Øster Łukasz":            "grosser-weiss-oster-lukasz",
		"Ça Été Très Élégant  -- 42!":         "ca-ete-tres-elegant-42",
		"Ｆｕｌｌ Width":                          "full-width",
		"Дмитрий the Bold":                    "the-bold",
		"Дмитрий":                             "",
		"東京":                                  "",
		"":                                    "",
		"  --  ":                              "",
		"The 3 Fierce Ships of Captain Krass": "the-3-fierce-ships-of-captain-krass",
	} {
		if got := Slug(name); got != want {
			t.Errorf("Slug(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestSlugLength(t *testing.T) {
	t.Parallel()

	got := Slug(strings.Repeat("Longword ", 20))
	if len(got) > maxSlug || strings.HasSuffix(got, "-") || !strings.HasSuffix(got, "longword") {
		t.Errorf("long slug = %q (%d bytes)", got, len(got))
	}
}

func TestDeckURL(t *testing.T) {
	t.Parallel()

	const id = "5524d687-cbb2-42a5-9e5d-ca3d8a6654cf"

	if got := DeckURL(id, "Master Teller Mackinnon"); got != "/d/"+id+"/master-teller-mackinnon" {
		t.Errorf("DeckURL = %q", got)
	}

	if got := DeckURL(id, "東京"); got != "/d/"+id {
		t.Errorf("DeckURL without a slug = %q", got)
	}
}
