package web

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/query"
	kfui "github.com/dmikalova/keyforge-ui"

	"github.com/dmikalova/keyforge-decks/internal/fixture"
)

func TestCommas(t *testing.T) {
	for n, want := range map[int]string{0: "0", 999: "999", 1000: "1,000", 3623320: "3,623,320", -4500: "-4,500"} {
		if got := commas(n); got != want {
			t.Errorf("commas(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestSortRows(t *testing.T) {
	rows := []CardRow{
		{Number: "S01", Title: "s"},
		{Number: "120", Title: "c"},
		{Number: "12", Title: "b"},
		{Number: "012", Title: "a"},
	}
	sortRows(rows)

	var got []string
	for _, r := range rows {
		got = append(got, r.Title)
	}

	if strings.Join(got, "") != "abcs" {
		t.Errorf("order = %v", got)
	}
}

func TestURLs(t *testing.T) {
	if SearchURL("") != "/" || SearchURL("house:mars sort:name") != "/?q=house%3Amars+sort%3Aname" {
		t.Error(SearchURL("house:mars sort:name"))
	}

	if got := AccoladeURL(
		"Treasure Deck US 2026",
	); got != "/?q=accolade%3A%22Treasure+Deck+US+2026%22" {
		t.Error(got)
	}

	if BatchURL("a b", 50, 50) != "" || BatchURL("a b", 50, 51) != "/batch?q=a+b&offset=50" {
		t.Error(BatchURL("a b", 50, 51))
	}

	if PageTitle("") != siteTitle || PageTitle("x") != "x · "+siteTitle {
		t.Error(PageTitle("x"))
	}

	got := StatusURL("id", time.Time{}, time.Unix(20, 0))
	if got != "/d/id/status?since=0&start=20" {
		t.Error(got)
	}

	if got := StatusURL(
		"id",
		time.Unix(10, 0),
		time.Unix(20, 0),
	); got != "/d/id/status?since=10&start=20" {
		t.Error(got)
	}

	if got := action(
		"toggle",
		"term",
		"set:WoE",
	); got != "@get('/results?op=toggle&term=set%3AWoE')" {
		t.Error(got)
	}

	if SignalsJSON(`a "b"`) != `{"q":"a \"b\""}` {
		t.Error(SignalsJSON(`a "b"`))
	}
}

func TestAccoladeImage(t *testing.T) {
	for in, want := range map[string]string{
		"":                       "",
		"https://cdn.test/a.png": "https://cdn.test/a.png",
		"/media/a.png":           "https://www.keyforgegame.com/media/a.png",
		deckindex.AccoladeSource + "TDVN2026.png": kfui.PublicBucket + "images/accolades/TDVN2026.webp",
	} {
		if got := accoladeImage(in); got != want {
			t.Errorf("accoladeImage(%q) = %q", in, got)
		}
	}
}

func TestBonus(t *testing.T) {
	name := strings.ToUpper

	cases := map[string]string{
		"amber":   "aember",
		"draw":    "draw",
		"power":   "power",
		"brobnar": "house",
		"weird":   "other",
	}
	for in, kind := range cases {
		if b := NewBonus(in, name); b.Kind != kind {
			t.Errorf("NewBonus(%q) = %+v", in, b)
		}
	}

	if b := NewBonus("brobnar", name); b.Label != "BROBNAR" || b.Icon.URL == "" {
		t.Errorf("house bonus = %+v", b)
	}

	// The +1 power icon of Draconian Measures has its own bonus icon.
	if b := NewBonus("power", name); b.Icon.URL != iconBase+"bonus/power.svg" {
		t.Errorf("power bonus = %+v", b)
	}
}

// TestBonusIconsOrder checks that a copy shows its house icons first, then
// the other icons in the Master Vault order.
func TestBonusIconsOrder(t *testing.T) {
	got := BonusIcons([]string{"power", "capture", "dis", "power", "amber"}, strings.ToUpper)

	var kinds []string
	for _, b := range got {
		kinds = append(kinds, b.Kind)
	}

	want := []string{"house", "power", "capture", "power", "aember"}
	if !slices.Equal(kinds, want) {
		t.Errorf("BonusIcons = %v, want %v", kinds, want)
	}
}

func TestIcons(t *testing.T) {
	token := CardRow{Rarity: "Token Creature", Type: "Creature"}
	if fromCardview(token.iconRow().LeadIcon()).URL != iconBase+"type/tokencreature.svg" ||
		token.TypeIcon().URL != iconBase+"type/creature.svg" {
		t.Error("token row icons")
	}

	if SetIcon("windsofexchange", "WoE").URL == "" || SetIcon("x", "x").URL != "" {
		t.Error("set icons")
	}

	if houseIcon("archon", "Archon").URL != "" || houseIcon("archon", "Archon").Label != "Archon" {
		t.Error("a house without an icon keeps its name")
	}
}

func TestDeckView(t *testing.T) {
	x, err := fixture.Index()
	if err != nil {
		t.Fatal(err)
	}

	res, err := x.Search(context.Background(), "is:enhanced is:accoladed", 0, 1)
	if err != nil || len(res.Decks) == 0 {
		t.Fatalf("search: %v", err)
	}

	d, _ := x.Deck(res.Decks[0].ID)
	v := NewDeckView(Chrome{}, d, x.HouseName)

	if len(v.Houses) < 3 || v.Houses[0].Name == "" || len(v.Accolades) == 0 {
		t.Fatalf("view = %+v", v)
	}

	cards, enhanced := 0, 0

	for _, h := range v.Houses {
		cards += len(h.Cards)

		for _, c := range h.Cards {
			if c.Enhanced {
				enhanced++
			}

			if !strings.HasPrefix(c.GalleryURL, galleryBase) {
				t.Errorf("gallery URL %q", c.GalleryURL)
			}
		}
	}

	if cards != len(d.Cards) || enhanced == 0 {
		t.Errorf("cards %d of %d, enhanced %d", cards, len(d.Cards), enhanced)
	}

	if v.MasterVaultURL() != masterVaultBase+d.ID ||
		v.DecksOfKeyForgeURL() != decksOfKFBase+d.ID ||
		v.FetchedDate() == "" ||
		v.SeenDate() == "" {
		t.Errorf("links %q %q", v.MasterVaultURL(), v.DecksOfKeyForgeURL())
	}

	labels := make([]string, 0, len(v.Stats))
	for _, s := range v.Stats {
		labels = append(labels, s.Label)
	}

	if !slices.Contains(labels, "Creatures") || !slices.Contains(labels, "Enhanced") {
		t.Errorf("stats %v", labels)
	}
}

func TestCardRowMarks(t *testing.T) {
	name := func(s string) string { return s }
	c := deckindex.Copy{
		Card:   &cardFixture,
		Print:  deckindex.Print{Maverick: true, Anomaly: true, DeckHouse: "dis"},
		Legacy: true,
		Bonus:  []string{"draw"},
	}

	row := NewCardRow(c, name)
	if !row.Maverick || !row.Anomaly || !row.Legacy || !row.Enhanced || row.RarityIcon.URL == "" ||
		row.Image != "" || len(row.Bonus) != 1 {
		t.Errorf("row = %+v", row)
	}
}

// TestCardRowRarity checks that a skybeast shows the skybeast rarity, and
// that a special card without a group stays special.
func TestCardRowRarity(t *testing.T) {
	name := func(s string) string { return s }
	beast := card.Card{ID: "x-beast", Title: "Beast", Type: "creature", Group: "skybeast"}
	p := card.Printing{Rarity: "Special", Number: "S01"}

	row := NewCardRow(deckindex.Copy{Card: &beast, Printing: &p}, name)
	if row.Rarity != "Skybeast" || !strings.HasSuffix(row.RarityIcon.URL, "rarity/skybeast.svg") {
		t.Errorf("skybeast row = %q %+v", row.Rarity, row.RarityIcon)
	}

	row = NewCardRow(deckindex.Copy{Card: &cardFixture, Printing: &p}, name)
	if row.Rarity != "Special" {
		t.Errorf("special row = %q", row.Rarity)
	}
}

func TestSortChips(t *testing.T) {
	keys := []string{"seen", "name", "power", "keyword:elusive"}

	c := NewSortChips(keys, "", "", func(k string) string { return "/?q=sort:" + k })
	if !c[0].Active || c[0].Label != "Newest" || c[0].Mode != "natural" || c[1].Active {
		t.Errorf("default = %+v", c)
	}

	if c[3].Label != "Elusive cards" || c[3].URL != "/?q=sort:keyword:elusive" {
		t.Errorf("keyword chip = %+v", c[3])
	}

	for _, tc := range []struct {
		key, order  string
		i           int
		label, mode string
		turned      bool
	}{
		{"seen", "asc", 0, "Oldest", "natural", true},
		{"name", "", 1, "Name", "alpha", false},
		{"name", "desc", 1, "Name", "ralpha", true},
		{"power", "", 2, "Power", "count", false},
		{"power", "asc", 2, "Power", "rcount", true},
	} {
		got := NewSortChips(keys, tc.key, tc.order, nil)[tc.i]
		if !got.Active || got.Label != tc.label || got.Mode != tc.mode || got.Turned != tc.turned {
			t.Errorf("%s %s = %+v", tc.key, tc.order, got)
		}
	}
}

func TestKeywordStats(t *testing.T) {
	got := keywordStats(map[string]int{"taunt": 2, "elusive": 4, "assault": 2})
	want := []Stat{
		{
			Key:   "elusive",
			Label: "Elusive",
			Value: 4,
			Query: "keyword:elusive>=4",
			Field: "keyword:elusive",
			Icon:  Icon{URL: kfui.IconBase + "keyword/elusive.svg", Mask: true},
		},
		{
			Key:   "assault",
			Label: "Assault",
			Value: 2,
			Query: "keyword:assault>=2",
			Field: "keyword:assault",
			Icon:  Icon{URL: kfui.IconBase + "keyword/assault.svg", Mask: true},
		},
		{
			Key:   "taunt",
			Label: "Taunt",
			Value: 2,
			Query: "keyword:taunt>=2",
			Field: "keyword:taunt",
			Icon:  Icon{URL: kfui.IconBase + "keyword/taunt.svg", Mask: true},
		},
	}

	if !slices.Equal(got, want) {
		t.Errorf("keywordStats = %+v, want %+v", got, want)
	}
}

func TestSyntaxExamplesParse(t *testing.T) {
	x, err := fixture.Index()
	if err != nil {
		t.Fatal(err)
	}

	for _, q := range SyntaxQueries() {
		if _, err := x.Parse(q); err != nil {
			t.Errorf("syntax page query %q: %v", q, err)
		}
	}

	if bad := SyntaxIcons(); len(bad) > 0 {
		t.Errorf("syntax.toml names unknown icons %q", bad)
	}
}

// TestSyntaxCoversSchema checks that the search examples page has a row for
// each field, flag and directive that the deck schema shows, and no row for
// a field that it does not have.
func TestSyntaxCoversSchema(t *testing.T) {
	x, err := fixture.Index()
	if err != nil {
		t.Fatal(err)
	}

	rowed := func(table string) map[string]bool {
		out := map[string]bool{}
		for _, ex := range SyntaxRows(table) {
			for _, e := range ex {
				out[strings.TrimPrefix(e, "-")] = true
			}
		}

		return out
	}
	flags, directives := rowed("flag"), rowed("directive")
	fields := map[string]bool{}

	for _, name := range SyntaxFields() {
		fields[name] = true
	}

	known := map[string]bool{}

	for _, f := range x.Schema().Fields() {
		known[f.Name] = true

		switch {
		case f.Hidden:
		case f.Kind == query.KindFlag:
			for _, v := range f.Values {
				// An alias flag, such as is:mine for user:me, has the row
				// of its field.
				e, err := x.Parse(f.Name + ":" + v)
				if err != nil {
					t.Fatal(err)
				}

				if c := e.String(); strings.HasPrefix(c, f.Name+":") && !flags[c] {
					t.Errorf("no flag row for %s", c)
				}
			}
		case f.Kind == query.KindDirective:
			found := false

			for d := range directives {
				if strings.HasPrefix(d, f.Name+":") || strings.Contains(d, " "+f.Name+":") {
					found = true
				}
			}

			if !found {
				t.Errorf("no directive row for %s", f.Name)
			}
		case !fields[f.Name]:
			t.Errorf("no field row for %s", f.Name)
		}
	}

	// A field row for a field that the schema does not have is a typo.
	for name := range fields {
		if !known[name] {
			t.Errorf("syntax.toml has a row for %q, which is not a deck field", name)
		}
	}
}

var cardFixture = card.Card{ID: "x-dis", Title: "X", Type: "action"}

// TestSortByType checks the order of the cards of a house: action,
// artifact, creature, upgrade, then by title.
func TestSortByType(t *testing.T) {
	rows := []CardRow{
		{Type: "Upgrade", Title: "Armageddon Cloak"},
		{Type: "Creature", Title: "Zorg"},
		{Type: "Creature", Title: "Ancient Bear"},
		{Type: "Artifact", Title: "Gauntlet"},
		{Type: "Action", Title: "Punch", Number: "002"},
		{Type: "Action", Title: "Punch", Number: "001"},
		{Type: "Action", Title: "Anger"},
	}
	sortByType(rows)

	var got []string
	for _, r := range rows {
		got = append(got, r.Title+r.Number)
	}

	want := "Anger Punch001 Punch002 Gauntlet Ancient Bear Zorg Armageddon Cloak"
	if strings.Join(got, " ") != want {
		t.Errorf("order = %q, want %q", strings.Join(got, " "), want)
	}
}

func TestHouseColor(t *testing.T) {
	for _, slug := range []string{"brobnar", "staralliance", "unfathomable"} {
		if HouseColor(slug) == "" {
			t.Errorf("HouseColor(%q) is empty", slug)
		}
	}
}

// TestAccoladeOrder checks that the accolades go from no year to the
// newest year, and keep the Master Vault order in a year.
func TestAccoladeOrder(t *testing.T) {
	for name, want := range map[string]int{
		"Sealed Vault Tour Contender 2026":          2026,
		"Archon National Champion Italy 2024":       2024,
		"Alliance Champion Vault Tour Baltimore 25": 0,
		"Founder": 0,
	} {
		if got := accoladeYear(name); got != want {
			t.Errorf("accoladeYear(%q) = %d, want %d", name, got, want)
		}
	}

	as := []AccoladeView{
		{Name: "Champion 2026"}, {Name: "Founder"}, {Name: "Winner 2024"}, {Name: "Top 8 2024"},
	}
	sortAccolades(as)

	got := []string{}
	for _, a := range as {
		got = append(got, a.Name)
	}

	if want := []string{
		"Founder",
		"Winner 2024",
		"Top 8 2024",
		"Champion 2026",
	}; !slices.Equal(
		got,
		want,
	) {
		t.Errorf("order = %q, want %q", got, want)
	}
}

// TestExamplesParse checks that each hint of the search bar is a valid
// query.
func TestExamplesParse(t *testing.T) {
	x, err := fixture.Index()
	if err != nil {
		t.Fatal(err)
	}

	for i := range ExampleCount() {
		e := Example(uint64(i))
		if _, err := x.Parse(e); err != nil {
			t.Errorf("example %q: %v", e, err)
		}
	}
}

func TestCardRowTypeIcon(t *testing.T) {
	t.Parallel()

	prophecy := CardRow{Type: "Reference", house: "prophecy"}
	if got := prophecy.TypeIcon(); !strings.HasSuffix(got.URL, "type/prophecy.svg") {
		t.Errorf("prophecy row icon %q", got.URL)
	}

	creature := CardRow{Type: "Creature", house: "brobnar"}
	if got := creature.TypeIcon(); !strings.HasSuffix(got.URL, "type/creature.svg") {
		t.Errorf("creature row icon %q", got.URL)
	}
}

// TestPreviewBonusRows checks the bonus icon group of a preview: the æmber
// row first with the printed and the enhanced æmber, then the fixed kinds,
// then the house icons by name.
func TestPreviewBonusRows(t *testing.T) {
	house := func(slug string) string { return map[string]string{"mars": "Mars", "brobnar": "Brobnar"}[slug] }
	v := DeckView{
		Stats: deckStats(map[string]int{statCreatures: 18, statAember: 9, statEnhanced: 4}),
	}
	v.BonusTotals = addBonus(
		nil,
		BonusIcons(
			[]string{"mars", "draw", "amber", "capture", "brobnar", "draw", "amber", "amber"},
			house,
		),
	)

	var got []string
	for _, r := range v.BonusRows() {
		got = append(got, r.Label+"="+itoa(r.N))
	}

	want := []string{"Æmber=12", "Capture=1", "Draw=2", "Brobnar=1", "Mars=1"}
	if !slices.Equal(got, want) {
		t.Errorf("BonusRows = %v, want %v", got, want)
	}

	if s := v.BonusRows()[0].Split; s != "9 printed, 3 enhanced" {
		t.Errorf("æmber split = %q", s)
	}

	var queries []string
	for _, r := range v.BonusRows() {
		queries = append(queries, r.Query)
	}

	wantQ := []string{
		"amber>=9 and bonus:amber>=3", "bonus:capture>=1", "bonus:draw>=2",
		"bonus:brobnar>=1", "bonus:mars>=1",
	}
	if !slices.Equal(queries, wantQ) {
		t.Errorf("BonusRows queries = %v, want %v", queries, wantQ)
	}

	if v.EnhancementIcons() != 8 {
		t.Errorf("EnhancementIcons = %d, want 8", v.EnhancementIcons())
	}

	for _, s := range v.MainStats() {
		if s.Field == statEnhanced || s.Field == statAember {
			t.Errorf("MainStats has %s", s.Field)
		}
	}

	if rows := (DeckView{}).BonusRows(); len(rows) != 1 || rows[0].N != 0 {
		t.Errorf("a deck without bonus icons has the rows %+v", rows)
	}
}

// TestBonusStats checks the bonus rows of a deck page: stat rows with a
// pip, a field for the share of each row that one field counts, and the
// enhancement total last.
func TestBonusStats(t *testing.T) {
	house := func(string) string { return "Mars" }
	v := DeckView{Stats: deckStats(map[string]int{statAember: 9})}
	v.BonusTotals = addBonus(nil, BonusIcons([]string{"amber", "capture", "capture"}, house))

	var got []string
	for _, s := range v.BonusStats() {
		got = append(
			got,
			s.Label+"="+itoa(s.Value)+" field="+s.Field+" pip="+strconv.FormatBool(s.Pip != nil),
		)
	}

	want := []string{
		"Æmber=10 field= pip=true",
		"Capture=2 field=bonus:capture pip=true",
		"Enhanced=3 field=bonus pip=false",
	}
	if !slices.Equal(got, want) {
		t.Errorf("BonusStats = %v, want %v", got, want)
	}

	plain := DeckView{Stats: deckStats(map[string]int{statAember: 9})}

	var asked []string

	plain.SetShares(func(field string, n int) (int, bool) {
		asked = append(asked, field+"="+itoa(n))

		return 40, true
	})

	if b := plain.BonusList(); len(b) != 1 || b[0].Field != statAember || !b[0].HasShare ||
		b[0].Share != 40 {
		t.Errorf("the æmber row of a deck without enhancements = %+v", b)
	}

	if !slices.Contains(asked, statAember+"=9") {
		t.Errorf("SetShares asked %v, want the printed æmber", asked)
	}
}

func TestSortSectionKeywordIcon(t *testing.T) {
	sec := sortSection(
		[]SortChip{{Key: "keyword:taunt", Label: "Taunt cards"}, {Key: "power", Label: "Power"}},
	)

	if len(sec.More) != 1 || sec.More[0].Icon.URL != kfui.KeywordIcon("taunt") {
		t.Errorf("keyword chip: %+v", sec.More)
	}

	if len(sec.Values) != 1 || sec.Values[0].Icon.URL != "" {
		t.Errorf("power chip: %+v", sec.Values)
	}
}

func TestSortLabel(t *testing.T) {
	for key, want := range map[string]string{
		"bonus:damage":         "Damage icons",
		"pod().bonus:geistoid": "Geistoid icons in one pod",
		"type:creature":        "Creature cards",
		"keyword:elusive":      "Elusive cards",
	} {
		if got := sortLabel(key); got != want {
			t.Errorf("sortLabel(%q) = %q, want %q", key, got, want)
		}
	}
}
