package web

import (
	"cmp"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/derive"
	"github.com/dmikalova/keyforge-data/sets"
	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/keyforge-ui/cardview"
	"github.com/dmikalova/mklv-ui/layout"
	"github.com/dmikalova/mklv-ui/lazylink"

	"github.com/dmikalova/keyforge-decks/internal/cards"
)

// FirstPageSize is the number of decks of a page: the search page, a browse
// page and a profile. Each deck shows its whole list, about 600 elements, so
// the first page is small: it must paint fast on a phone.
const FirstPageSize = 3

// BatchSize is the number of decks of each batch of the infinite scroll. The
// first batch starts at FirstPageSize.
const BatchSize = 12

// The links out of the site.
const (
	galleryBase      = "https://gallery.keyforge.cards/card/"
	masterVaultBase  = "https://www.keyforgegame.com/deck-details/"
	decksOfKFBase    = "https://decksofkeyforge.com/decks/"
	dateLayout       = time.DateOnly
	siteTitle        = "KeyForge decks"
	siteDescription  = "Search millions of KeyForge decks by set, house, card, accolade, and stats. Open a deck to see its cards and list image, and tag your own decks."
	houseOther       = "other"
	houseOtherLabel  = "Other cards"
	statCreatures    = "type:creature"
	statActions      = "type:action"
	statArtifacts    = "type:artifact"
	statUpgrades     = "type:upgrade"
	statMavericks    = "mavericks"
	statLegacies     = "legacies"
	statUniques      = "uniques"
	statAnomalies    = "anomalies"
	statEnhanced     = "enhanced"
	statAember       = "aember"
	statPower        = "power"
	statArmor        = "armor"
	accoladeImageURL = "https://www.keyforgegame.com/"
)

// Chrome is what every page shows around its content.
type Chrome struct {
	// Feedback shows the feedback button.
	Feedback bool
	// Complete is the completion data of the search bar and the card box.
	Complete Completions
	// Lang is the language of the page. The zero Lang is English without
	// the Language dialog.
	Lang Lang
	// Reader is the sign-in state of the reader for the header, or nil when
	// the route does not read the session.
	Reader *layout.Reader
	// UserID is the ID of the signed-in reader, or "". The page has it in
	// data-user for the script that sends the changes kept after a session ended.
	UserID string
}

// SearchView is the search page.
type SearchView struct {
	Chrome
	Query   string
	Results Results
	// OG is the link preview of the page, or nil for the Decks preview.
	OG *layout.OG
}

// Results is the part of the search page that a new query replaces.
type Results struct {
	Err      *ErrorView
	Total    int
	Decks    []DeckView
	Next     string
	Controls Controls
	// SignIn is the sign-in link of a reader who searches their own decks
	// (user:me, my.tag:, my.note:) and is not signed in.
	SignIn string
	// FieldHint is the field that a bare word of a query without results
	// names, such as "accolade:" for the word accolades.
	FieldHint string
}

// ErrorView is a parse error, with the query split at the error.
type ErrorView struct {
	Msg     string
	Suggest string
	Before  string
	At      string
	After   string
}

// SetView is a set with its icon.
type SetView struct {
	Slug string
	Code string
	Name string
	Icon Icon
}

// sortLabels name the sort keys. A key without a label shows the key.
var sortLabels = map[string]string{
	"registered": "Newest",
	"name":       "Name",
	"set":        "Set",
	"random":     "Random",
	"mavericks":  "Mavericks",
	"legacies":   "Legacies",
	"uniques":    "Uniques",
	"anomalies":  "Anomalies",
	"amber":      "Æmber",
	"enhanced":   "Enhanced cards",
	"accolades":  "Accolades",
	"aember":     "Æmber",
	"power":      "Power",
	"icons":      "Bonus icons",

	"amber:printed": "Printed Æmber",
	"armor":         "Armor",
}

// SortChip is one chip of the sort panel. A click cycles the key: the key
// in its default order, the key turned, then the newest decks again.
type SortChip struct {
	Key   string
	Label string
	// URL is the search page after the click, for a page without
	// JavaScript.
	URL string
	// Active marks the sort of the query.
	Active bool
	// Turned marks an active key in the turned order: a click goes back to
	// the newest decks.
	Turned bool
	// Mode names the order icon of the active chip, as in the card
	// gallery: "alpha", "ralpha", "count", "rcount" or "natural".
	Mode string
}

// sortDesc reports whether a sort key orders the decks from the most by
// default: the newest decks, and the numbers. Name and set go from A.
func sortDesc(key string) bool {
	return !slices.Contains([]string{"name", "set", "random"}, key)
}

// TurnedOrder returns the order that turns the default order of a key.
func TurnedOrder(key string) string {
	if sortDesc(key) {
		return "asc"
	}

	return "desc"
}

// NewSortChips makes the chips of the sort panel. key and order are the
// sort and the order of the query, or "". next gives the URL of a click on
// a key.
func NewSortChips(keys []string, key, order string, next func(key string) string) []SortChip {
	key = cmp.Or(key, "registered")
	out := make([]SortChip, 0, len(keys))

	for _, k := range keys {
		c := SortChip{Key: k, Label: sortLabel(k), Active: k == key}
		if next != nil {
			c.URL = next(k)
		}

		if c.Active {
			c.Label, c.Mode = activeSort(k, order)
			c.Turned = order != "" && k != "random"
		}

		out = append(out, c)
	}

	return out
}

// activeSort returns the label and the order icon of the sort of the
// query.
func activeSort(key, order string) (label, mode string) {
	desc := sortDesc(key)
	if order != "" {
		desc = order == "desc"
	}

	switch key {
	case "registered":
		if desc {
			return "Newest", "natural"
		}

		return "Oldest", "natural"
	case "random":
		return sortLabel(key), ""
	case "name", "set":
		if desc {
			return sortLabel(key), "ralpha"
		}

		return sortLabel(key), "alpha"
	}

	if desc {
		return sortLabel(key), "count"
	}

	return sortLabel(key), "rcount"
}

// houseIcon returns the icon of a house, or an icon without a URL that
// shows the house name.
func houseIcon(slug, name string) Icon {
	if i := HouseIcon(slug, name); i.URL != "" {
		return i
	}

	return Icon{Label: name}
}

// NewSet returns the view of a set.
func NewSet(s sets.Set) SetView {
	return SetView{Slug: s.Slug, Code: s.Code, Name: s.Name, Icon: SetIcon(s.Slug, s.Name)}
}

// DeckURL returns the path of a deck page: the deck ID, then the slug of
// the deck name. The ID is the key, and the slug is for people. A name
// without a slug (Slug) gives the path of the ID alone.
func DeckURL(id, name string) string {
	if s := Slug(name); s != "" {
		return "/d/" + id + "/" + s
	}

	return "/d/" + id
}

// TwinDeck is the other deck of a twin pair: the base deck of a Dark
// Tidings evil twin or a Winds of Exchange "Twin of" deck, or the twin of a
// base deck.
type TwinDeck struct {
	ID   string
	Name string
}

// URL returns the path of the deck page of the twin deck.
func (t TwinDeck) URL() string { return DeckURL(t.ID, t.Name) }

// TwinHeading returns the heading of the twin decks of a deck.
func (v DeckView) TwinHeading() string {
	if len(v.Twins) > 1 {
		return "Deck twins"
	}

	return "Deck twin"
}

// Origin is the production origin of the site. The canonical link and
// og:url use it. They never use the request host, so a Cloud Run host does
// not leak.
const Origin = "https://decks.keyforge.cards"

// contentParams are the query params that pick the content of a page. The
// canonical URL keeps them and drops all other params.
var contentParams = []string{"q"}

// Canonical returns the canonical URL of a page: Origin, the path as
// routed, and the params of q that pick the content, sorted by name.
func Canonical(path string, q url.Values) string {
	keep := url.Values{}

	for _, k := range contentParams {
		if v := q.Get(k); v != "" {
			keep.Set(k, v)
		}
	}

	if len(keep) == 0 {
		return Origin + path
	}

	return Origin + path + "?" + keep.Encode()
}

// SearchCanonical returns the canonical URL of the search page of a query.
func SearchCanonical(q string) string {
	return Canonical("/", url.Values{"q": {q}})
}

// PacketTerm is the search term of the decks with a Menagerie packet:
// packet:"Capture Chaos".
func PacketTerm(name string) string {
	return deckindex.FieldPacket + `:"` + name + `"`
}

// SearchURL returns the path of the search page of a query.
func SearchURL(q string) string {
	if q == "" {
		return "/"
	}

	return "/?q=" + url.QueryEscape(q)
}

// AccoladeURL returns the search for the decks with the accolade.
func AccoladeURL(name string) string {
	return SearchURL(`accolade:"` + name + `"`)
}

// BatchURL returns the URL of the batch at offset, or "" at the end.
func BatchURL(q string, offset, total int) string {
	if offset >= total {
		return ""
	}

	return "/batch?q=" + url.QueryEscape(q) + "&offset=" + strconv.Itoa(offset)
}

// PageTitle returns the title of the search page of a query.
func PageTitle(q string) string {
	if q == "" {
		return siteTitle
	}

	return q + " · " + siteTitle
}

// DeckView is the deck page.
type DeckView struct {
	// Linked is the ?card= value of the page: the link name of the card
	// view that the page opens and that the link preview shows.
	Linked string
	Chrome
	ID        string
	Name      string
	Set       SetView
	Houses    []HouseGroup
	Accolades []AccoladeView
	// UnnamedAccolades is the number of accolades whose names the index does
	// not know. A refresh of the deck fetches them.
	UnnamedAccolades int
	// AccoladeCount is the number of accolades, for the accolades row.
	AccoladeCount int
	// cardAccolades are the accolade badges that the card overlays draw.
	cardAccolades []string
	// BonusTotals count the bonus icons of the deck by kind.
	BonusTotals []BonusCount
	Stats       []Stat
	// Keywords count the cards of the deck with each keyword, the most
	// first. The token creature and the reference cards do not count.
	Keywords []Stat
	// Abilities count the cards of the deck with each ability trigger. An
	// action card does not count: its ability is a Play ability.
	Abilities []Stat
	// Bonuses are the bonus icon rows of the deck page with their shares.
	// SetShares sets them.
	Bonuses []Stat
	Fetched time.Time
	Seen    time.Time
	Refresh RefreshView
	// DecklistVersion is the version of the deck list image, which the
	// server sets on a deck page.
	DecklistVersion string
	// Own is the deck data of the reader (OwnColumn), or nil when the deck
	// tracking is off.
	Own *OwnView
	// CardViews are the card views of the card rows (AddCardViews).
	CardViews []CardTemplate
	// RulingCards are the cards of the deck by card ID, for the card names in
	// the rulings.
	RulingCards map[string]RulingCard
	// Rulings are the published rulings of the cards of the deck, in the
	// order of the rows (AddCardViews).
	Rulings []CardRulings
	// Packets are the Menagerie packets of the deck.
	Packets []cards.Packet
	// Twins are the other decks of the deck's twin pair.
	Twins []TwinDeck
	// Mine is true for a deck that the signed-in reader marked as theirs.
	Mine bool
	// CanMark is true when the reader can mark decks as theirs, so a preview
	// shows an empty star on a deck that is not marked.
	CanMark bool
	// MyTags and MyNote are the tags and the note of the signed-in reader,
	// which a deck preview shows.
	MyTags []string
	MyNote string
	// MyDetails are the set details of the signed-in reader on the deck, the
	// location fields first.
	MyDetails []Detail
	// Query is the search that marked the matching cards (MarkMatches).
	// The deck link carries it, so the deck page marks the same cards.
	Query string
}

// HouseGroup is the cards of one house of a deck.
type HouseGroup struct {
	Slug string
	Name string
	Icon Icon
	// Color is the seed color of the house theme (keyforge-ui), as
	// "#rrggbb", or "" for a house without a theme.
	Color string
	Cards []CardRow
	// Extra is true for a group of cards outside the deck's three houses:
	// the prophecies, the archon power, the tide, the token creature.
	Extra bool
}

// CardRow is one card copy in a deck list.
type CardRow struct {
	Title      string
	Number     string
	Rarity     string
	RarityIcon Icon
	Type       string
	Image      string
	GalleryURL string
	// Peek is the URL of the card view of the card, from the gallery, for
	// a deck preview.
	Peek string
	// PeekID is the element ID of the template of the card view on a deck
	// page (AddCardViews), or "".
	PeekID string
	// Link is the link name of the card view on a deck page: the ?card=
	// value of a URL that opens the view (CardLink).
	Link     string
	Maverick bool
	Legacy   bool
	// Unique marks the only copy of its card, house and bonus icons.
	Unique   bool
	Anomaly  bool
	Enhanced bool
	Token    bool
	// Reference is true for a reference card, such as a prophecy, an archon
	// power, or the tide.
	Reference bool
	// Match is true for a copy that a card condition of the search matches
	// (MarkMatches).
	Match bool
	Bonus []Bonus
	// bonus are the bonus icons as the index gives them, for the deck
	// list image.
	bonus []string
	// house is the house of the copy in the deck.
	house string
	// copy is the card copy, for the card view of the deck page.
	copy deckindex.Copy
}

// AccoladeView is one accolade of a deck.
type AccoladeView struct {
	Name  string
	Image string
}

// Stat is one count or total of a deck.
type Stat struct {
	// Key is the keyword of a keyword count.
	Key   string
	Label string
	Value int
	// Query is the search for the decks with at least this count, such as
	// "type:action>=16".
	Query string
	// Field is the search field of the count, such as "type:action" or
	// "keyword:elusive".
	Field string
	// Icon is the icon of the stat, or the zero Icon.
	Icon Icon
	// Share is the percent of the decks with a lower count (0 to 100).
	// HasShare is false when the page does not know it.
	Share    int
	HasShare bool
	// Pip is the bonus icon of a bonus row, in place of Icon. Sigma shows
	// the sum sign of the enhancement total.
	Pip   *Bonus
	Sigma bool
	// Split names the parts of the count, such as "3 printed, 1 enhanced",
	// or "".
	Split string
}

// MasterVaultURL is the deck's page on Master Vault.
func (v DeckView) MasterVaultURL() string { return masterVaultBase + v.ID }

// DecksOfKeyForgeURL is the deck's page on Decks of KeyForge.
func (v DeckView) DecksOfKeyForgeURL() string { return decksOfKFBase + v.ID }

// FetchedDate is the date of the deck's newest fetch.
func (v DeckView) FetchedDate() string { return v.Fetched.Format(dateLayout) }

// SeenDate is the date of the registration of the deck.
func (v DeckView) SeenDate() string { return v.Seen.Format(dateLayout) }

// RegisteredHour is the registration time of the deck in UTC, to the hour
// ("2019-06-15 08h UTC"). It is the text of the page without a script. The
// script of the page shows the hour with the display settings: the time zone
// of the person and the 12-hour clock.
func (v DeckView) RegisteredHour() string { return v.Seen.UTC().Format("2006-01-02 15h") + " UTC" }

// RegisteredFull is the registration time of the deck in UTC, with the
// minutes, for the hover text.
func (v DeckView) RegisteredFull() string { return v.Seen.UTC().Format("2006-01-02 15:00") + " UTC" }

// RegisteredStamp is the registration time for the datetime attribute.
func (v DeckView) RegisteredStamp() string { return v.Seen.UTC().Format("2006-01-02T15:00Z") }

// NewDeckView makes the deck page of a deck.
func NewDeckView(c Chrome, d *deckindex.View, houseName func(string) string) DeckView {
	v := DeckView{
		Chrome:  c,
		ID:      d.ID,
		Name:    d.Name,
		Set:     NewSet(d.Set),
		Fetched: d.Fetched,
		Seen:    d.Registered,
		Stats:   deckStats(d.Stats),
	}

	groups := map[string]*HouseGroup{}

	for _, h := range d.Houses {
		name := houseName(h)
		v.Houses = append(v.Houses, HouseGroup{
			Slug: h, Name: name, Icon: houseIcon(h, name), Color: HouseColor(h),
		})
	}

	for i := range v.Houses {
		groups[v.Houses[i].Slug] = &v.Houses[i]
	}

	extras := map[string][]CardRow{}

	v.AccoladeCount = d.Summary.Accolades

	keywords := map[string]int{}
	abilities := map[string]int{}

	for _, cp := range d.Cards {
		row := NewCardRow(cp, houseName)
		row.localize(c.Lang)
		v.BonusTotals = addBonus(v.BonusTotals, row.Bonus)

		if g := groups[row.house]; g != nil && !row.Token && !row.Reference {
			g.Cards = append(g.Cards, row)

			for k := range cp.Card.Keywords {
				keywords[k]++
			}

			// Each action card has a Play ability, so Play leaves them out.
			for _, a := range slices.Compact(slices.Clone(cp.Card.Abilities)) {
				if a != "play" || cp.Card.Type != "action" {
					abilities[a]++
				}
			}
		} else {
			k := extraKey(row)
			extras[k] = append(extras[k], row)
		}
	}

	for i := range v.Houses {
		sortByType(v.Houses[i].Cards)
	}

	for _, g := range extraGroups {
		if rows := extras[g.key]; len(rows) > 0 {
			// The prophecies keep the order of the index, the Master Vault
			// order: it pairs them on their two cards.
			if g.key != "prophecy" {
				sortRows(rows)
			}
			v.Houses = append(v.Houses, HouseGroup{
				Slug: g.key, Name: g.label, Icon: g.icon, Cards: rows, Extra: true,
			})
		}
	}

	v.Keywords = keywordStats(keywords)
	v.Abilities = abilityStats(abilities)

	for _, a := range d.Accolades {
		if a.Name == deckindex.UnknownAccolade {
			v.UnnamedAccolades++
		}
		v.Accolades = append(v.Accolades, AccoladeView{Name: a.Name, Image: accoladeImage(a.Image)})
	}

	sortAccolades(v.Accolades)
	v.cardAccolades = cardAccolades(v.Accolades, maxCardAccolades)

	return v
}

// NewCardRow makes the row of one card copy.
func NewCardRow(cp deckindex.Copy, houseName func(string) string) CardRow {
	c := cp.Card
	row := CardRow{
		Title:      c.Title,
		Type:       c.Type,
		GalleryURL: galleryBase + url.PathEscape(c.ID),
		Peek:       kfui.PeekURL(c.ID),
		Maverick:   cp.Print.Maverick,
		Legacy:     cp.Legacy,
		Unique:     cp.Unique,
		Anomaly:    cp.Print.Anomaly,
		Enhanced:   cp.Print.Enhanced || len(cp.Bonus) > 0,
		Token:      c.HasFlag("tokencreature") || strings.EqualFold(c.Type, "token creature"),
		Reference:  c.HasFlag("reference"),
		house:      cp.Print.DeckHouse,
		copy:       cp,
	}

	if p := cp.Printing; p != nil {
		row.Number = p.Number
		row.Rarity = p.Rarity
		if g := c.Group; (g == "skybeast" || g == "revenant") &&
			strings.EqualFold(p.Rarity, "special") {
			// Master Vault shows a skybeast or a revenant as a rarity of its own.
			// The rarity filters keep these cards under special.
			row.Rarity = titleWords(g)
		}

		if p.Image != "" {
			row.Image = card.ImageBase + p.Image
		}
	}

	row.RarityIcon = fromCardview(row.iconRow().LeadIcon())

	row.bonus = cp.Bonus

	row.Bonus = BonusIcons(cp.Bonus, houseName)

	return row
}

// typeOrder is the order of the card types in a house: action, artifact,
// creature, upgrade, then any other type.
var typeOrder = map[string]int{"action": 0, "artifact": 1, "creature": 2, "upgrade": 3}

// sortByType sorts the card rows of a house by type (typeOrder), then by
// title, then the copy with the most bonus icons first, then by collector
// number. This order reads better than the collector number: the cards of
// one type are together.
func sortByType(rows []CardRow) {
	rank := func(t string) int {
		if r, ok := typeOrder[strings.ToLower(t)]; ok {
			return r
		}

		return len(typeOrder)
	}

	slices.SortStableFunc(rows, func(a, b CardRow) int {
		if c := cmp.Compare(rank(a.Type), rank(b.Type)); c != 0 {
			return c
		}

		if c := cmp.Compare(a.Title, b.Title); c != 0 {
			return c
		}

		// Copies of one card: the most bonus icons first.
		if c := cmp.Compare(len(b.Bonus), len(a.Bonus)); c != 0 {
			return c
		}

		return cmp.Compare(numberKey(a.Number), numberKey(b.Number))
	})
}

// sortRows sorts card rows by collector number, then by title, as Master
// Vault lists the cards outside the houses.
func sortRows(rows []CardRow) {
	slices.SortStableFunc(rows, func(a, b CardRow) int {
		if c := cmp.Compare(numberKey(a.Number), numberKey(b.Number)); c != 0 {
			return c
		}

		return cmp.Compare(a.Title, b.Title)
	})
}

// numberKey makes a collector number sortable: "7" before "12", and the
// numbers with a letter ("S01") after the plain numbers.
func numberKey(n string) string {
	digits := strings.TrimLeft(n, "0")
	if _, err := strconv.Atoi(n); err == nil {
		return "0" + strings.Repeat("0", max(0, 6-len(digits))) + digits
	}

	return "1" + n
}

// statQueries are the query fields of the stats that the canonical query
// form names in another way (keyforge-data ADR 0015).
var statQueries = map[string]string{
	statAember:    "amber:printed",
	statMavericks: "card(is:maverick)",
	statLegacies:  "card(is:legacy)",
	statUniques:   "card(is:unique)",
	statAnomalies: "card(is:anomaly)",
	statEnhanced:  "card(is:enhanced)",
}

// StatQuery returns the query field of a stat or a keyed field, such as
// "is:maverick" for the stat "mavericks". Other fields stay as they are.
func StatQuery(field string) string {
	if q, ok := statQueries[field]; ok {
		return q
	}

	return field
}

// deckStats lists the counts and totals of a deck that a deck page shows.
func deckStats(stats map[string]int) []Stat {
	keys := []struct{ key, label, icon string }{
		{statCreatures, "Creatures", "type/creature.svg"},
		{statActions, "Actions", "type/action.svg"},
		{statArtifacts, "Artifacts", "type/artifact.svg"},
		{statUpgrades, "Upgrades", "type/upgrade.svg"},
		{statAember, "Æmber", "stat/aember.svg"},
		{statPower, "Power", "stat/power-badge.svg"},
		{statArmor, "Armor", "stat/armor-badge.svg"},
		{statMavericks, "Mavericks", "mark/maverick.svg"},
		{statLegacies, "Legacies", "mark/legacy.svg"},
		{statUniques, "Unique", "mark/unique.svg"},
		{statAnomalies, "Anomalies", "rarity/anomaly.svg"},
		{statEnhanced, "Enhanced", ""},
	}

	var out []Stat

	for i, k := range keys {
		v := stats[k.key]
		// The card type counts and the totals show also at zero; the
		// special cards show only when the deck has them.
		if v == 0 && i >= 7 {
			continue
		}

		out = append(out, Stat{
			Label: k.label,
			Value: v,
			Query: atLeast(StatQuery(k.key), v),
			Icon:  statIcon(k.icon, k.label),
			Field: k.key,
		})
	}

	return out
}

// keywordStats lists the keyword counts, the most first, then by name.
func keywordStats(counts map[string]int) []Stat {
	out := make([]Stat, 0, len(counts))
	for k, n := range counts {
		out = append(out, Stat{
			Key: k, Label: titleWords(k), Value: n, Query: atLeast("keyword:"+k, n),
			Field: "keyword:" + k, Icon: Icon{URL: kfui.KeywordIcon(k), Mask: true},
		})
	}

	slices.SortFunc(out, func(a, b Stat) int {
		if c := cmp.Compare(b.Value, a.Value); c != 0 {
			return c
		}

		return cmp.Compare(a.Label, b.Label)
	})

	return out
}

// abilityLabels name the ability triggers that one title-cased word does
// not.
var abilityLabels = map[string]string{
	"beforefight": "Before Fight",
	"leavesplay":  "Leaves Play",
}

// abilityStats lists the ability counts in the order of the ability list of
// the dataset. Each row searches for decks with at least as many cards
// with that ability. Each action card has a Play ability, so the Play row
// leaves out the action cards.
func abilityStats(counts map[string]int) []Stat {
	var out []Stat

	for _, a := range derive.Abilities {
		n := counts[a]
		if n == 0 {
			continue
		}

		out = append(out, Stat{
			Key: a, Label: cmp.Or(abilityLabels[a], titleWords(a)), Value: n,
			Query: abilityQuery(a, n), Field: abilityField(a),
			Icon: Icon{URL: kfui.AbilityIcon(a), Mask: true},
		})
	}

	return out
}

// abilityField is the search field of the ability a, as abilityQuery
// counts it, without the count.
func abilityField(a string) string {
	if a == "play" {
		return "card(ability:play -type:action)"
	}

	return "card(ability:" + a + ")"
}

// abilityQuery is the search for the decks with at least n cards with the
// ability a.
func abilityQuery(a string, n int) string {
	return abilityField(a) + ">=" + strconv.Itoa(n)
}

// accoladeImage returns the absolute URL of an accolade image: the WebP copy
// in the public bucket of a Master Vault accolade image (keyforge-data ADR
// 0014), else the URL that Master Vault gives, or a path on its site.
func accoladeImage(img string) string {
	if p, ok := deckindex.AccoladeImagePath(img); ok {
		return kfui.PublicBucket + p
	}

	switch {
	case img == "":
		return ""
	case strings.HasPrefix(img, "https://"), strings.HasPrefix(img, "http://"):
		return img
	default:
		return accoladeImageURL + strings.TrimPrefix(img, "/")
	}
}

// MissingView is the page of a deck that the index does not have.
type MissingView struct {
	Chrome
	ID      string
	Refresh RefreshView
}

// Canonical returns the canonical URL of the page, or "" if the page is a
// 404 (Master Vault has no such deck).
func (v MissingView) Canonical() string {
	if v.Refresh.State == RefreshMissing {
		return ""
	}

	return Canonical(DeckURL(v.ID, ""), nil)
}

// MasterVaultURL is the deck's page on Master Vault.
func (v MissingView) MasterVaultURL() string { return masterVaultBase + v.ID }

// The states of a refresh or a missing deck request.
const (
	// RefreshIdle shows the refresh button.
	RefreshIdle = "idle"
	// RefreshOff says that the server takes no requests.
	RefreshOff = "off"
	// RefreshQueued shows the hourglass and polls Poll.
	RefreshQueued = "queued"
	// RefreshTooSoon says that the deck was refreshed in the last 24 hours.
	RefreshTooSoon = "toosoon"
	// RefreshFull says that the queue is full.
	RefreshFull = "full"
	// RefreshMissing says that Master Vault has no deck with the ID.
	RefreshMissing = "missing"
	// RefreshFailed says that the fetch failed.
	RefreshFailed = "failed"
	// RefreshRetry says that the request did not go through yet, and posts
	// Retry after RetryIn seconds.
	RefreshRetry = "retry"
	// RefreshError says that the request did not go through, and that the
	// retries gave up.
	RefreshError = "error"
	// RefreshSlow says that the request takes long, and stops the polling.
	RefreshSlow = "slow"
)

// RefreshView is the refresh part of a deck page, or the request part of a
// missing deck page. The server replaces it as the request moves on.
type RefreshView struct {
	ID    string
	State string
	// Poll is the status URL that the hourglass polls.
	Poll string
	// Missing is true on the page of a deck that the index does not have.
	Missing bool
	// Retry is the URL that a RefreshRetry posts, after RetryIn seconds.
	Retry   string
	RetryIn int
}

// StatusURL returns the URL that the hourglass polls: since is the fetch
// time that the page shows (0 for a missing deck), and start is the time of
// the request.
func StatusURL(id string, since, start time.Time) string {
	s := int64(0)
	if !since.IsZero() {
		s = since.Unix()
	}

	return "/d/" + id + "/status?since=" + strconv.FormatInt(s, 10) +
		"&start=" + strconv.FormatInt(start.Unix(), 10)
}

// commas writes n with thousands separators.
func commas(n int) string {
	s := strconv.Itoa(n)
	if n < 0 {
		return "-" + commas(-n)
	}

	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}

	return s
}

// plural returns one or many by n.
func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}

	return many
}

func itoa(n int) string { return strconv.Itoa(n) }

// BonusCount is the number of bonus icons of one kind in a deck.
type BonusCount struct {
	Bonus
	N int
}

// addBonus adds the bonus icons of a card to the totals, in the order that
// they first appear.
func addBonus(totals []BonusCount, bonus []Bonus) []BonusCount {
	for _, b := range bonus {
		i := slices.IndexFunc(totals, func(t BonusCount) bool { return t.Label == b.Label })
		if i < 0 {
			totals = append(totals, BonusCount{Bonus: b})
			i = len(totals) - 1
		}

		totals[i].N++
	}

	return totals
}

// URL returns the path of the deck page.
func (v DeckView) URL() string {
	if v.Query == "" {
		return DeckURL(v.ID, v.Name)
	}

	return DeckURL(v.ID, v.Name) + "?q=" + url.QueryEscape(v.Query)
}

// queryLink puts the query in the deck link when the reader uses it. The
// href in the HTML has no query, so a crawler finds one URL for each deck.
func (v DeckView) queryLink() templ.Attributes {
	if v.Query == "" {
		return nil
	}

	return lazylink.Attrs(v.URL())
}

// MarkMatches marks the card rows of the slots (deckindex.CardMatches)
// that the query q matches.
func (v *DeckView) MarkMatches(q string, slots []int) {
	if len(slots) == 0 {
		return
	}

	v.Query = q

	for i := range v.Houses {
		for j := range v.Houses[i].Cards {
			r := &v.Houses[i].Cards[j]
			r.Match = slices.Contains(slots, r.copy.Slot)
		}
	}
}

// sortLabel names a sort key: a fixed label, or a label made from a keyed
// sort such as "bonus:damage" (Damage icons) or "pod().bonus:geistoid"
// (Geistoid icons in one pod).
func sortLabel(k string) string {
	if label := sortLabels[k]; label != "" {
		return label
	}

	if stat, ok := strings.CutPrefix(k, "pod()."); ok {
		return sortLabel(stat) + " in one pod"
	}

	field, value, ok := strings.Cut(k, ":")
	if !ok {
		return k
	}

	name := titleWords(value)

	switch field {
	case "type":
		return name + " cards"
	case "rarity":
		return name + " cards"
	case "bonus":
		return name + " icons"
	case "keyword":
		return name + " cards"
	}

	return k
}

// titleWords capitalizes each word: "star alliance" is "Star Alliance".
func titleWords(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}

	return strings.Join(words, " ")
}

// extraGroup is a group of cards outside the deck's houses, in the order
// that a deck shows them. A group of reference cards and the token creature
// has a heading without an icon.
type extraGroup struct {
	key   string
	label string
	icon  Icon
}

var extraGroups = []extraGroup{
	{"prophecy", "Prophecies", Icon{}},
	{"archonpower", "Archon Power", Icon{}},
	{"thetide", "The Tide", Icon{}},
	{"token", "Token creature", Icon{}},
	{houseOther, houseOtherLabel, Icon{URL: kfui.Icon("house/other.svg"), Label: houseOtherLabel}},
}

// extraKey returns the extra group of a card outside the deck's houses.
func extraKey(row CardRow) string {
	if row.Token {
		return "token"
	}

	for _, g := range extraGroups {
		if g.key == row.house {
			return g.key
		}
	}

	return houseOther
}

// HasExtras reports whether a deck preview has a part under its three
// houses: cards outside the houses, Menagerie packets, or twin decks.
func (v DeckView) HasExtras() bool {
	if len(v.Packets) > 0 || len(v.Twins) > 0 {
		return true
	}

	for _, h := range v.Houses {
		if h.Extra {
			return true
		}
	}

	return false
}

// RetryURL returns the URL that posts a request again after a failure: since
// is the fetch time that the page shows (0 for a missing deck), and attempt
// is the number of the try.
func RetryURL(id string, since time.Time, attempt int) string {
	s := int64(0)
	if !since.IsZero() {
		s = since.Unix()
	}

	return "/d/" + id + "/retry?since=" + strconv.FormatInt(s, 10) +
		"&attempt=" + strconv.Itoa(attempt)
}

// retryAttrs are the attributes that post the retry once after its wait. The
// answer has the next try. An interval would cancel a slow request with the
// next one, so the page would repeat one try and never see an answer.
func (r RefreshView) retryAttrs() templ.Attributes {
	return templ.Attributes{
		"data-init__delay." + strconv.Itoa(r.RetryIn) + "s": "@post('" + r.Retry + "')",
	}
}

// accoladeYear returns the last year (2018 to 2099) in an accolade name, or
// 0 if the name has none.
func accoladeYear(name string) int {
	year := 0

	for w := range strings.FieldsFuncSeq(name, func(r rune) bool { return r < '0' || r > '9' }) {
		if n, err := strconv.Atoi(w); err == nil && len(w) == 4 && n >= 2018 && n <= 2099 {
			year = n
		}
	}

	return year
}

// accoladeTiers rank the accolade kinds by a word of the name, the most
// competitive first. The first match wins: "World Top Cut" is a World one.
// A name with none of them, such as a Treasure Deck, ranks last.
var accoladeTiers = []string{"world", "open", "national", "vault", "regional", "store"}

// maxCardAccolades is the most accolade badges on a card overlay.
const maxCardAccolades = 3

// accoladeTier is the rank of the kind of an accolade name: lower is more
// competitive.
func accoladeTier(name string) int {
	n := strings.ToLower(name)
	for i, w := range accoladeTiers {
		if strings.Contains(n, w) {
			return i
		}
	}

	return len(accoladeTiers)
}

// cardAccolades are the file names of up to n accolade badges for the card
// overlays: the most competitive kind first, then the newest year. Only
// a badge in the public bucket can draw on a canvas.
func cardAccolades(as []AccoladeView, n int) []string {
	ranked := slices.Clone(as)
	slices.SortStableFunc(ranked, func(a, b AccoladeView) int {
		return cmp.Or(
			cmp.Compare(accoladeTier(a.Name), accoladeTier(b.Name)),
			cmp.Compare(accoladeYear(b.Name), accoladeYear(a.Name)),
		)
	})

	var out []string
	for _, a := range ranked {
		name, ok := strings.CutPrefix(a.Image, kfui.PublicBucket+deckindex.AccoladeFolder)
		if !ok || a.Name == deckindex.UnknownAccolade || len(out) == n {
			continue
		}

		out = append(out, strings.TrimSuffix(name, ".webp"))
	}

	return out
}

// sortAccolades orders the accolades by the year in the name: no year
// first, then from the oldest year. Master Vault has no date for an
// accolade. In a year the Master Vault order stays.
func sortAccolades(as []AccoladeView) {
	slices.SortStableFunc(as, func(a, b AccoladeView) int {
		return cmp.Compare(accoladeYear(a.Name), accoladeYear(b.Name))
	})
}

// TypeIcon returns the type icon of a row on a deck page or in a deck
// preview, by the shared deck row rule (cardview.Row).
func (r CardRow) TypeIcon() Icon {
	return fromCardview(r.iconRow().TypeIcon())
}

// iconRow returns the input of the shared deck row icon rule. The group of
// a reference card is its deck house when the card has no group.
func (r CardRow) iconRow() cardview.Row {
	g := r.house
	if c := r.copy.Card; c != nil && c.Group != "" {
		g = c.Group
	}

	return cardview.Row{Rarity: r.Rarity, Type: r.Type, Group: g, Anomaly: r.Anomaly}
}

// fromCardview returns a cardview icon as an Icon of the page.
func fromCardview(i cardview.Icon) Icon {
	return Icon{URL: i.URL, Mask: i.Mask, Label: i.Label}
}

// previewNote is the most of a note that a deck preview shows.
const previewNote = 160

// NoteLine returns the note of the reader, cut for a deck preview. It keeps
// the line breaks and drops the empty lines.
func (v DeckView) NoteLine() string {
	var lines []string

	for l := range strings.Lines(v.MyNote) {
		if l = strings.Join(strings.Fields(l), " "); l != "" {
			lines = append(lines, l)
		}
	}

	r := []rune(strings.Join(lines, "\n"))
	if len(r) <= previewNote {
		return string(r)
	}

	return strings.TrimSpace(string(r[:previewNote-1])) + "…"
}

// MainStats returns the stats of a deck preview without the æmber and the
// enhanced counts: the bonus icon group shows them.
func (v DeckView) MainStats() []Stat {
	return slices.DeleteFunc(slices.Clone(v.Stats), func(s Stat) bool {
		return s.Field == statEnhanced || s.Field == statAember
	})
}

// BonusRow is one bonus icon kind of a deck preview: the total of the
// printed and the enhanced icons. Split names the two parts of the æmber
// row, such as "9 printed, 3 enhanced".
type BonusRow struct {
	Bonus
	N     int
	Split string
	// Query is the search for the decks with at least this many icons.
	Query string
	// Field is the search field of the count, for its share.
	Field string
}

// previewBonusOrder is the order of the bonus icon rows before the house
// icons.
var previewBonusOrder = []string{"aember", "capture", "damage", "draw", "discard", "power"}

// BonusRows returns the bonus icon rows of a deck preview. The æmber row
// is always there and counts the printed æmber too. The dataset has no
// other printed bonus icons, so the other rows count the enhancements.
// The house icons come after the fixed kinds, by name.
func (v DeckView) BonusRows() []BonusRow {
	printed := 0

	for _, s := range v.Stats {
		if s.Field == statAember {
			printed = s.Value
		}
	}

	enhanced := map[string]BonusCount{}
	for _, b := range v.BonusTotals {
		enhanced[b.Kind+"/"+b.Label] = b
	}

	out := make([]BonusRow, 0, len(v.BonusTotals)+1)

	for _, k := range previewBonusOrder {
		b, ok := enhanced[k+"/"+bonusLabels[k]]
		delete(enhanced, k+"/"+bonusLabels[k])

		if k == "aember" {
			n := printed + b.N
			out = append(out, BonusRow{
				Bonus: NewBonus(k, nil), N: n,
				Split: itoa(printed) + " printed, " + itoa(b.N) + " enhanced",
				Query: atLeast(deckindex.FieldAmber, n), Field: deckindex.FieldAmber,
			})
		} else if ok {
			out = append(out, enhancedRow(b))
		}
	}

	rest := make([]BonusRow, 0, len(enhanced))
	for _, b := range enhanced {
		rest = append(rest, enhancedRow(b))
	}

	// The house icons come first, then any kind without an icon.
	slices.SortFunc(rest, func(a, b BonusRow) int {
		if c := cmp.Compare(boolRank(a.Kind != "house"), boolRank(b.Kind != "house")); c != 0 {
			return c
		}

		return cmp.Compare(a.Label, b.Label)
	})

	return append(out, rest...)
}

// enhancedRow is the row of a bonus icon kind that only enhancements add.
func enhancedRow(b BonusCount) BonusRow {
	f := "bonus:" + b.Key

	return BonusRow{Bonus: b.Bonus, N: b.N, Query: atLeast(f, b.N), Field: f}
}

// BonusStats returns the bonus icon rows of a deck page as stat rows, the
// number of enhancement icons last, so they look and link as the stats.
func (v DeckView) BonusStats() []Stat {
	rows := v.BonusRows()
	out := make([]Stat, 0, len(rows)+1)

	for _, b := range rows {
		pip := b.Bonus
		out = append(
			out,
			Stat{
				Label: b.Label, Value: b.N, Query: b.Query, Field: b.Field, Pip: &pip,
				Split: b.Split,
			},
		)
	}

	if n := v.EnhancementIcons(); n > 0 {
		out = append(out, Stat{
			Label: "Enhanced", Value: n, Query: atLeast("bonus", n), Field: "bonus", Sigma: true,
		})
	}

	return out
}

// BonusList returns the bonus rows with their shares when SetShares set
// them, else without.
func (v DeckView) BonusList() []Stat {
	if v.Bonuses != nil {
		return v.Bonuses
	}

	return v.BonusStats()
}

// EnhancementIcons returns the number of enhancement bonus icons of the
// deck.
func (v DeckView) EnhancementIcons() int {
	n := 0
	for _, b := range v.BonusTotals {
		n += b.N
	}

	return n
}

// The heights of the parts of a deck preview, in card rows. A row of the
// stats is as tall as a card row.
const (
	previewHeadRows  = 2.3 // The set and the house names.
	previewExtraRows = 1.3 // The heading of the cards outside the houses.
	previewLineRows  = 1.5 // A row of accolades, tags, details or a note.
	previewGroupRows = 0.3 // The line between two groups of stats.
)

// SplitStats reports whether the stats of a deck preview are longer than its
// cards in one column. The server picks the layout, so a tile does not move
// after it shows.
func (v DeckView) SplitStats() bool {
	stats := float64(len(v.MainStats())+len(v.BonusRows())+len(v.Abilities)+len(v.Keywords)) +
		3*previewGroupRows
	if v.EnhancementIcons() > 0 {
		stats++
	}

	return stats > v.previewCardRows()
}

// previewCardRows is the height of a deck preview without its stats.
func (v DeckView) previewCardRows() float64 {
	cards, extra := 0, max(len(v.Packets), len(v.Twins))

	for _, h := range v.Houses {
		if h.Extra {
			extra = max(extra, len(h.Cards))
		} else {
			cards = max(cards, len(h.Cards))
		}
	}

	rows := previewHeadRows + float64(cards)
	if extra > 0 {
		rows += previewExtraRows + float64(extra)
	}

	for _, on := range []bool{
		v.AccoladeCount > 0 || len(v.Accolades) > 0, len(v.MyTags) > 0,
		len(v.MyDetails) > 0, v.MyNote != "",
	} {
		if on {
			rows += previewLineRows
		}
	}

	return rows
}

// Detail is the value of a detail (a custom field) of the reader on a deck.
// Key is the search key, Label the name that the reader gave.
type Detail struct {
	Key, Label, Value string
	// Location is true for a location field (Location, or one of a clone).
	Location bool
}

// HasRows reports whether a deck preview has a row of accolades, tags,
// details or a note.
func (v DeckView) HasRows() bool {
	return len(v.Accolades) > 0 || len(v.MyTags) > 0 ||
		len(v.MyDetails) > 0 ||
		v.MyNote != ""
}

// ShareFields returns the fields of the share bars of a deck page that do
// not depend on the deck: the stats, the abilities and the bonus icons. The
// server warms their distributions at the start. The keyword fields come
// from the index.
func ShareFields() []string {
	out := []string{
		statCreatures,
		statActions,
		statArtifacts,
		statUpgrades,
		statAember,
		deckindex.FieldAmber,
		statPower,
		statArmor,
		statMavericks,
		statLegacies,
		statUniques,
		statAnomalies,
		statEnhanced,
		"bonus",
	}

	for _, a := range derive.Abilities {
		out = append(out, abilityField(a))
	}

	for _, k := range previewBonusOrder {
		out = append(out, "bonus:"+bonusKey(k))
	}

	return out
}
