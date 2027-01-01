package web

import (
	"context"
	"regexp"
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
	if b := NewBonus("power", name); b.Icon.URL != kfui.Icon("bonus/power.svg") {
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
	if fromCardview(token.iconRow().LeadIcon()).URL != kfui.Icon("type/tokencreature.svg") ||
		token.TypeIcon().URL != kfui.Icon("type/creature.svg") {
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
		Unique: true,
		Bonus:  []string{"draw"},
	}

	row := NewCardRow(c, name)
	if !row.Maverick || !row.Anomaly || !row.Legacy || !row.Unique || !row.Enhanced ||
		row.RarityIcon.URL == "" ||
		row.Image != "" ||
		len(row.Bonus) != 1 {
		t.Errorf("row = %+v", row)
	}

	var b strings.Builder
	if err := cardMarks(row).Render(t.Context(), &b); err != nil {
		t.Fatal(err)
	}

	html := b.String()
	if !strings.Contains(html, `mark-icon unique`) ||
		strings.Index(html, `mark-icon legacy`) > strings.Index(html, `mark-icon unique`) {
		t.Errorf("marks = %s", html)
	}

	var terms []string
	for _, m := range copyMarks(c) {
		terms = append(terms, m.Term)
	}

	if !slices.Equal(terms, []string{"is:maverick", "is:legacy", "is:unique"}) {
		t.Errorf("copy marks = %v", terms)
	}
}

// TestCardRowRarity checks that a skybeast shows the skybeast rarity, and
// that a special card without a group stays special.
func TestCardRowRarity(t *testing.T) {
	name := func(s string) string { return s }
	beast := card.Card{ID: "x-beast", Title: "Beast", Type: "creature", Group: "skybeast"}
	p := card.Printing{Rarity: "Special", Number: "S01"}

	row := NewCardRow(deckindex.Copy{Card: &beast, Printing: &p}, name)
	if row.Rarity != "Skybeast" || row.RarityIcon.URL != kfui.Icon("rarity/skybeast.svg") {
		t.Errorf("skybeast row = %q %+v", row.Rarity, row.RarityIcon)
	}

	row = NewCardRow(deckindex.Copy{Card: &cardFixture, Printing: &p}, name)
	if row.Rarity != "Special" {
		t.Errorf("special row = %q", row.Rarity)
	}
}

func TestSortChips(t *testing.T) {
	keys := []string{"registered", "name", "power", "keyword:elusive"}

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
		{"registered", "asc", 0, "Oldest", "natural", true},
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
			Icon:  Icon{URL: kfui.Icon("keyword/elusive.svg"), Mask: true},
		},
		{
			Key:   "assault",
			Label: "Assault",
			Value: 2,
			Query: "keyword:assault>=2",
			Field: "keyword:assault",
			Icon:  Icon{URL: kfui.Icon("keyword/assault.svg"), Mask: true},
		},
		{
			Key:   "taunt",
			Label: "Taunt",
			Value: 2,
			Query: "keyword:taunt>=2",
			Field: "keyword:taunt",
			Icon:  Icon{URL: kfui.Icon("keyword/taunt.svg"), Mask: true},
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

// syntaxUse is one field that an example of the syntax page uses: the
// card query or pod that holds it ("" for the deck), and its value.
type syntaxUse struct{ in, field, value string }

// syntaxUses walks node n, and returns the fields it uses.
func syntaxUses(n query.Node, in string) []syntaxUse {
	var out []syntaxUse

	switch n := n.(type) {
	case *query.And:
		for _, c := range n.Children {
			out = append(out, syntaxUses(c, in)...)
		}
	case *query.Or:
		for _, c := range n.Children {
			out = append(out, syntaxUses(c, in)...)
		}
	case *query.Not:
		out = syntaxUses(n.Child, in)
	case *query.Term:
		out = []syntaxUse{{in, n.Field, n.Value.Text}}
	case *query.Sub:
		out = append([]syntaxUse{{in, n.Field, ""}}, syntaxUses(n.Child, n.Field)...)
	}

	return out
}

// TestSyntaxCoversSchema checks that the search examples page covers the
// syntax: a row for each field, flag and directive of the deck schema, an
// example of each field inside card() and pod(), each card flag, and each
// sort key. A field that the parser writes as another field is an alias,
// so it needs no example of its own.
func TestSyntaxCoversSchema(t *testing.T) {
	x, err := fixture.Index()
	if err != nil {
		t.Fatal(err)
	}

	used := map[syntaxUse]bool{}
	usedIn := map[[2]string]bool{}

	for _, q := range SyntaxQueries() {
		p, err := x.Parse(q)
		if err != nil {
			continue
		}

		for _, u := range syntaxUses(p.Root, "") {
			used[u] = true
			usedIn[[2]string{u.in, u.field}] = true
		}
	}

	fields := map[string]bool{}
	for _, name := range SyntaxFields() {
		fields[name] = true
	}

	schema := x.Schema()
	known := map[string]bool{}

	for _, f := range schema.Fields() {
		known[f.Name] = true

		switch {
		case f.Hidden:
		case f.Kind == query.KindFlag:
			checkFlags(t, x, f, "", used)
		case f.Kind == query.KindDirective:
			if !syntaxTableHas("directive", f.Name+":") {
				t.Errorf("no directive row for %s", f.Name)
			}
		case !fields[f.Name]:
			t.Errorf("no field row for %s", f.Name)
		}
	}

	for name := range fields {
		if !known[name] {
			t.Errorf("syntax.toml has a row for %q, which is not a deck field", name)
		}
	}

	card, _ := schema.Field("card")
	pod, _ := schema.Field("pod")

	for _, f := range card.Sub.Fields() {
		switch {
		case f.Hidden || isAlias(x, "card(", f):
		case f.Kind == query.KindFlag:
			checkFlags(t, x, f, "card", used)
		case !usedIn[[2]string{"card", f.Name}]:
			t.Errorf("no example of %s inside card()", f.Name)
		}
	}

	// In pod(), a number field is the total of the pod and a count field
	// counts its cards. The other fields mean what they mean in card().
	for _, f := range pod.Sub.Fields() {
		deck, ok := schema.Field(f.Name)
		total := ok && (deck.Kind == query.KindNumber || deck.Kind == query.KindKeyed)

		if (total || f.Name == "card") && !f.Hidden && !usedIn[[2]string{"pod", f.Name}] {
			t.Errorf("no example of %s inside pod()", f.Name)
		}
	}

	checkSortKeys(t, x)
}

// isAlias reports whether the parser writes field f, inside the sub query
// that open starts, as another field.
func isAlias(x *deckindex.Index, open string, f query.FieldInfo) bool {
	v := "x"
	if len(f.Values) > 0 {
		v = strconv.Quote(f.Values[0])
	}

	if f.Kind == query.KindNumber {
		v = "1"
	}

	q := open + f.Name + ":" + v + ")"
	if f.Kind == query.KindName {
		q = open + f.Name + ":x)"
	}

	p, err := x.Parse(q)
	if err != nil {
		return false
	}

	for _, u := range syntaxUses(p.Root, "") {
		if u.field == f.Name {
			return false
		}
	}

	return true
}

// checkFlags checks that each value of flag field f that stays a flag has
// an example, at the deck or inside card().
func checkFlags(
	t *testing.T,
	x *deckindex.Index,
	f query.FieldInfo,
	in string,
	used map[syntaxUse]bool,
) {
	t.Helper()

	for _, v := range f.Values {
		q := f.Name + ":" + v
		if in != "" {
			q = in + "(" + q + ")"
		}

		p, err := x.Parse(q)
		if err != nil {
			t.Fatal(err)
		}

		if !slices.Contains(syntaxUses(p.Root, ""), syntaxUse{in, f.Name, v}) {
			continue
		}

		if !used[syntaxUse{"", f.Name, v}] && !used[syntaxUse{"card", f.Name, v}] {
			t.Errorf("no example of %s", q)
		}
	}
}

// syntaxTableHas reports whether an example of a table of the syntax file
// starts with prefix, or has it after a space.
func syntaxTableHas(table, prefix string) bool {
	for _, ex := range SyntaxRows(table) {
		for _, e := range ex {
			if strings.HasPrefix(e, prefix) || strings.Contains(e, " "+prefix) {
				return true
			}
		}
	}

	return false
}

// checkSortKeys checks that the directive rows name each sort key, as an
// example or in the notes.
func checkSortKeys(t *testing.T, x *deckindex.Index) {
	t.Helper()

	f, _ := x.Schema().Field("sort")

	var text strings.Builder
	for _, r := range syntaxDoc.Rows("directive") {
		text.WriteString(strings.Join(r.Examples, " ") + " " + r.Notes + " ")
	}

	seen := map[string]bool{}

	for _, v := range f.Values {
		key, _, keyed := strings.Cut(v, ":")
		if seen[key] {
			continue
		}

		seen[key] = true

		// A field that the parser writes as another field, such as aember,
		// is another spelling of a key.
		if p, err := x.Parse(key + ">=1"); err == nil && p.Root != nil {
			if u := syntaxUses(p.Root, ""); len(u) == 1 && u[0].field != key {
				continue
			}
		}

		if !keyed && key != "pod" {
			p, err := x.Parse("sort:" + key)
			if err == nil && len(p.Directives) > 0 && p.Directives[0].Value != key {
				continue
			}
		}

		if !regexp.MustCompile(`\b` + regexp.QuoteMeta(key) + `\b`).MatchString(text.String()) {
			t.Errorf("no directive row names the sort key %s", key)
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
	if got := prophecy.TypeIcon(); got.URL != kfui.Icon("type/prophecy.svg") {
		t.Errorf("prophecy row icon %q", got.URL)
	}

	creature := CardRow{Type: "Creature", house: "brobnar"}
	if got := creature.TypeIcon(); got.URL != kfui.Icon("type/creature.svg") {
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
		"amber>=12", "bonus:capture>=1", "bonus:draw>=2",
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
		"Æmber=10 field=amber pip=true",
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

	if b := plain.BonusList(); len(b) != 1 || b[0].Field != deckindex.FieldAmber ||
		!b[0].HasShare ||
		b[0].Share != 40 {
		t.Errorf("the æmber row of a deck without enhancements = %+v", b)
	}

	if !slices.Contains(asked, deckindex.FieldAmber+"=9") {
		t.Errorf("SetShares asked %v, want the total æmber", asked)
	}
}

func TestSortSectionKeywordIcon(t *testing.T) {
	sec := sortSection(
		[]SortChip{
			{Key: "keyword:taunt", Label: "Taunt cards", Active: true},
			{Key: "keyword:poison", Label: "Poison cards"},
			{Key: "aember", Label: "Æmber"},
			{Key: "power", Label: "Power"},
		},
	)

	// A plain key shows. A keyword sort shows only while it is active. aember
	// is the old name of amber, which shows.
	if len(sec.Values) != 2 || sec.Values[0].Icon.URL != kfui.KeywordIcon("taunt") ||
		sec.Values[1].Label != "Power" || sec.Values[1].Icon.URL != "" {
		t.Errorf("sort chips: %+v", sec.Values)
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

func TestCardAccolades(t *testing.T) {
	bucket := kfui.PublicBucket + deckindex.AccoladeFolder
	as := []AccoladeView{
		{Name: "Archon Store Champion 2026", Image: bucket + "store26.webp"},
		{Name: "Alliance World Contender 2025", Image: bucket + "world25.webp"},
		{Name: "Treasure Deck US 2026", Image: bucket + "treasure26.webp"},
		{Name: "Sealed Open Champion 2026", Image: bucket + "open26.webp"},
		{Name: "Archon World Top Cut 2026", Image: bucket + "world26.webp"},
		{Name: "Archon World Champion 2027", Image: "https://example.com/mv-only.png"},
		{Name: deckindex.UnknownAccolade, Image: bucket + "unknown.webp"},
	}

	got := cardAccolades(as, 3)
	if want := []string{"world26", "world25", "open26"}; !slices.Equal(got, want) {
		t.Errorf("top 3 = %v, want %v", got, want)
	}

	got = cardAccolades(as, 10)
	if want := []string{
		"world26",
		"world25",
		"open26",
		"store26",
		"treasure26",
	}; !slices.Equal(
		got,
		want,
	) {
		t.Errorf("all = %v, want %v", got, want)
	}
}

func TestRegisteredHour(t *testing.T) {
	v := DeckView{Seen: time.Date(2019, 6, 15, 8, 42, 7, 0, time.UTC)}
	if got := v.RegisteredHour(); got != "2019-06-15 08h UTC" {
		t.Errorf("RegisteredHour = %q", got)
	}
	if got := v.RegisteredFull(); got != "2019-06-15 08:00 UTC" {
		t.Errorf("RegisteredFull = %q", got)
	}
	if got := v.RegisteredStamp(); got != "2019-06-15T08:00Z" {
		t.Errorf("RegisteredStamp = %q", got)
	}
}
