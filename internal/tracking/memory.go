package tracking

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/query"
)

// Memory is a Store in memory, for the tests and local work.
type Memory struct {
	mu     sync.Mutex
	people map[string]*memPerson
	// aliases are the alias uses by day ("2006-01-02") and alias.
	aliases map[string]map[string]int
	// seq orders the marks, as the creation time does in Postgres.
	seq int
}

type memPerson struct {
	name     string
	username string
	avatar   string
	share    bool
	// updated orders the writes, as updated_at does in Postgres.
	updated int
	// mine maps a deck to the order of its mark.
	mine map[string]int
	// sources has the source of each mark that is not from the site.
	sources  map[string]string
	notes    map[string]string
	tags     map[string][]string
	settings []byte
	prefs    *ViewPrefs
	// copies maps a copy ID to the copy of the person.
	copies map[string]Copy
	// locTexts maps a deck and a location key to the text that the person typed.
	locTexts map[string]map[string]LocOverride
	// taken is the taken positions of each box, kept by the copy writes.
	taken Taken
	// fields maps the key of a custom field to the field, and values maps
	// a field key to the values by deck.
	fields map[string]Field
	values map[string]map[string]FieldValue
	// orders maps a list kind to the keys in the order of the person.
	orders map[string][]string
}

// NewMemory returns an empty Memory.
func NewMemory() *Memory { return &Memory{people: map[string]*memPerson{}} }

// person returns the data of a person, and makes it for a write.
func (m *Memory) person(p Person) *memPerson {
	mp := m.people[p.ID]
	if mp == nil {
		mp = &memPerson{
			mine:     map[string]int{},
			sources:  map[string]string{},
			notes:    map[string]string{},
			tags:     map[string][]string{},
			fields:   map[string]Field{},
			values:   map[string]map[string]FieldValue{},
			copies:   map[string]Copy{},
			locTexts: map[string]map[string]LocOverride{},
		}
		m.people[p.ID] = mp
	}

	mp.name = name(p.Name)
	mp.username = p.Username
	mp.avatar = p.Avatar
	m.seq++
	mp.updated = m.seq

	return mp
}

// Deck returns the data of a person on a deck.
func (m *Memory) Deck(_ context.Context, userID, deckID string) (Deck, error) {
	if err := checkIDs(userID, deckID); err != nil {
		return Deck{}, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.people[userID]
	if mp == nil {
		return Deck{}, nil
	}

	_, mine := mp.mine[deckID]

	return Deck{Mine: mine, Note: mp.notes[deckID], Tags: slices.Clone(mp.tags[deckID])}, nil
}

// SetMine marks a deck as the person's, or removes the mark.
func (m *Memory) SetMine(_ context.Context, p Person, deckID string, mine bool) error {
	if err := checkIDs(p.ID, deckID); err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.person(p)
	if !mine {
		delete(mp.mine, deckID)
		delete(mp.sources, deckID)

		return nil
	}

	if _, ok := mp.mine[deckID]; ok {
		return nil
	}

	if len(mp.mine) >= MaxMine {
		return ErrTooMany
	}

	m.seq++
	mp.mine[deckID] = m.seq

	return nil
}

// SetNote keeps the note of a person on a deck.
func (m *Memory) SetNote(_ context.Context, p Person, deckID, note string) error {
	if err := checkIDs(p.ID, deckID); err != nil {
		return err
	}

	n, err := CheckNote(note)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.person(p)
	if n == "" {
		delete(mp.notes, deckID)
	} else {
		mp.notes[deckID] = n
	}

	return nil
}

// AddTag adds a tag that a person typed to a deck. The label that they typed
// is the label of the tag on all its decks.
func (m *Memory) AddTag(_ context.Context, p Person, deckID, tag string) error {
	return m.addTag(p, deckID, tag, true)
}

// PickTag adds a tag that the person picked from their list to a deck. It
// keeps the label that the store has for the key.
func (m *Memory) PickTag(_ context.Context, p Person, deckID, tag string) error {
	return m.addTag(p, deckID, tag, false)
}

func (m *Memory) addTag(p Person, deckID, tag string, typed bool) error {
	if err := checkIDs(p.ID, deckID); err != nil {
		return err
	}

	label, err := TagLabel(tag)
	if err != nil {
		return err
	}

	t := TagKey(label)

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.person(p)
	have := mp.tags[deckID]

	if !typed {
		if stored, ok := tagLabels(mp)[t]; ok {
			label = stored
		}
	}

	if hasTag(have, t) {
		if typed {
			relabel(mp, t, label)
		}

		return nil
	}

	if len(have) >= MaxDeckTags {
		return ErrDeckTags
	}

	if names := tagCounts(mp); names[t] == 0 && len(names) >= MaxTags {
		return ErrTooManyTag
	}

	have = append(have, label)
	sortTags(have)
	mp.tags[deckID] = have

	if typed {
		relabel(mp, t, label)
	}

	return nil
}

// hasTag reports whether tag labels have the tag of a key.
func hasTag(labels []string, key string) bool {
	return slices.ContainsFunc(labels, func(l string) bool { return TagKey(l) == key })
}

// relabel gives the tag of a key one label on all the decks of a person.
func relabel(mp *memPerson, key, label string) {
	for _, ts := range mp.tags {
		for i, l := range ts {
			if TagKey(l) == key {
				ts[i] = label
			}
		}
	}
}

// RemoveTag removes a tag of a person from a deck. A tag that cannot exist
// is already gone.
func (m *Memory) RemoveTag(_ context.Context, userID, deckID, tag string) error {
	if err := checkIDs(userID, deckID); err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.people[userID]
	t, bad := NormalizeTag(tag)

	if mp == nil || bad != nil {
		return nil
	}

	mp.tags[deckID] = slices.DeleteFunc(
		mp.tags[deckID],
		func(s string) bool { return TagKey(s) == t },
	)
	if len(mp.tags[deckID]) == 0 {
		delete(mp.tags, deckID)
	}

	return nil
}

// tagCounts returns the number of decks with each tag of a person, by key.
func tagCounts(mp *memPerson) map[string]int {
	out := map[string]int{}

	for _, ts := range mp.tags {
		for _, t := range ts {
			out[TagKey(t)]++
		}
	}

	return out
}

// tagLabels returns the label of each tag of a person, by key.
func tagLabels(mp *memPerson) map[string]string {
	out := map[string]string{}

	for _, ts := range mp.tags {
		for _, t := range ts {
			out[TagKey(t)] = t
		}
	}

	return out
}

// Tags returns the tags of a person by name.
func (m *Memory) Tags(_ context.Context, userID string) ([]Tag, error) {
	if err := checkIDs(userID); err != nil {
		return nil, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.people[userID]
	if mp == nil {
		return nil, nil
	}

	labels := tagLabels(mp)

	var out []Tag
	for t, n := range tagCounts(mp) {
		out = append(out, Tag{Name: labels[t], Decks: n})
	}

	slices.SortFunc(out, func(a, b Tag) int {
		return cmp.Or(cmp.Compare(TagKey(a.Name), TagKey(b.Name)), cmp.Compare(a.Name, b.Name))
	})

	return out, nil
}

// Match returns the decks of a user term for a person. A tag that cannot
// exist matches no deck.
func (m *Memory) Match(_ context.Context, userID string, t deckindex.UserTerm) ([]string, error) {
	if err := checkIDs(userID); err != nil {
		return nil, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.people[userID]
	if mp == nil {
		return nil, nil
	}

	var out []string

	switch t.Field {
	case query.FlagField:
		for d := range mp.mine {
			out = append(out, d)
		}
	case deckindex.FieldTag:
		if want, bad := NormalizeTag(t.Value); bad == nil {
			for d, ts := range mp.tags {
				if hasTag(ts, want) {
					out = append(out, d)
				}
			}
		}
	case deckindex.FieldNote:
		for d, n := range mp.notes {
			if noteMatch(n, t.Value) {
				out = append(out, d)
			}
		}
	default:
		out = matchCustom(mp, t)
	}

	slices.Sort(out)

	return out, nil
}

// Owners returns the people who marked a deck and share their decks.
func (m *Memory) Owners(_ context.Context, deckID string, limit int) ([]Owner, int, error) {
	if err := checkIDs(deckID); err != nil {
		return nil, 0, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	type owner struct {
		Owner

		seq int
	}

	var all []owner

	for id, mp := range m.people {
		if seq, ok := mp.mine[deckID]; ok && mp.share && mp.username != "" {
			all = append(
				all,
				owner{Owner{ID: id, Name: mp.name, Username: mp.username, Avatar: mp.avatar}, seq},
			)
		}
	}

	slices.SortFunc(all, func(a, b owner) int { return cmp.Compare(a.seq, b.seq) })

	n := min(max(limit, 0), len(all))
	out := make([]Owner, 0, n)

	for _, o := range all[:n] {
		out = append(out, o.Owner)
	}

	return out, len(all), nil
}

// Profile returns the public part of a person.
func (m *Memory) Profile(_ context.Context, userID string) (Profile, bool, error) {
	if err := checkIDs(userID); err != nil {
		return Profile{}, false, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.people[userID]
	if mp == nil {
		return Profile{}, false, nil
	}

	return mp.profile(), true, nil
}

// SetShare turns the sharing of the person's decks on or off.
func (m *Memory) SetShare(_ context.Context, p Person, share bool) error {
	if err := checkIDs(p.ID); err != nil {
		return err
	}

	if share && p.Username == "" {
		return ErrNoUsername
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.person(p).share = share

	return nil
}

// Delete removes all the data of a person.
func (m *Memory) Delete(_ context.Context, userID string) error {
	if err := checkIDs(userID); err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	delete(m.people, userID)

	return nil
}

// Export returns all the data of a person. Memory keeps no times.
func (m *Memory) Export(_ context.Context, userID string) (Export, error) {
	if err := checkIDs(userID); err != nil {
		return Export{}, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	out := emptyExport()

	mp := m.people[userID]
	if mp == nil {
		return out, nil
	}

	out.Account = &ExportAccount{Name: mp.name, Share: mp.share}

	for _, d := range slices.Sorted(maps.Keys(mp.mine)) {
		out.Marks = append(
			out.Marks,
			ExportMark{DeckID: d, Source: cmp.Or(mp.sources[d], SourceSite)},
		)
	}

	for _, d := range slices.Sorted(maps.Keys(mp.notes)) {
		out.Notes = append(out.Notes, ExportNote{DeckID: d, Body: mp.notes[d]})
	}

	for _, d := range slices.Sorted(maps.Keys(mp.tags)) {
		for _, t := range mp.tags[d] {
			out.Tags = append(out.Tags, ExportTag{DeckID: d, Tag: t})
		}
	}

	for _, key := range slices.Sorted(maps.Keys(mp.fields)) {
		f := mp.fields[key]
		out.Fields = append(out.Fields, ExportField{Name: f.Label, Key: key, Kind: f.Kind})
	}

	out.FieldValues = append(out.FieldValues, memFieldValues(mp)...)
	out.AmasserSettings = slices.Clone(mp.settings)

	if mp.prefs != nil {
		out.Prefs = exportPrefs(*mp.prefs)
	}

	out.LocationTexts = memExportLocationTexts(mp)

	for _, id := range slices.Sorted(maps.Keys(mp.copies)) {
		c := mp.copies[id]
		ec := ExportCopy{
			CopyID: id, Hash: c.Hash, DeckID: c.DeckID, Slot: c.Slot, Status: c.Status,
			Clone: c.Clone, Box: c.Box, Pos: c.Pos, History: []ExportCopyRow{},
		}

		for _, r := range c.History {
			ec.History = append(
				ec.History,
				ExportCopyRow{At: time.UnixMilli(r.At).UTC(), Slot: r.Slot, Status: r.Status},
			)
		}

		out.Copies = append(out.Copies, ec)
	}

	return out, nil
}

// RenameTag gives a tag of a person a new name on all its decks.
func (m *Memory) RenameTag(_ context.Context, userID, tag, to string) error {
	if err := checkIDs(userID); err != nil {
		return err
	}

	from, err := NormalizeTag(tag)
	if err != nil {
		return err
	}

	label, err := TagLabel(to)
	if err != nil {
		return err
	}

	t := TagKey(label)

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.people[userID]
	if mp == nil {
		return nil
	}

	// A new case of the same tag changes the label only.
	if from == t {
		relabel(mp, t, label)

		return nil
	}

	mp.moveOrderKey(OrderTag, from, t)

	for deck, have := range mp.tags {
		if !hasTag(have, from) {
			continue
		}

		have = slices.DeleteFunc(have, func(s string) bool { return TagKey(s) == from })
		if !hasTag(have, t) {
			have = append(have, label)
		}

		sortTags(have)
		mp.tags[deck] = have
	}

	relabel(mp, t, label)

	return nil
}

// DeleteTag removes a tag of a person from all its decks.
func (m *Memory) DeleteTag(_ context.Context, userID, tag string) error {
	if err := checkIDs(userID); err != nil {
		return err
	}

	t, bad := NormalizeTag(tag)

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.people[userID]
	if mp == nil || bad != nil {
		return nil
	}

	for deck, have := range mp.tags {
		have = slices.DeleteFunc(have, func(s string) bool { return TagKey(s) == t })
		if len(have) == 0 {
			delete(mp.tags, deck)
		} else {
			mp.tags[deck] = have
		}
	}

	return nil
}

// Decks returns the notes and tags of a person on a list of decks.
func (m *Memory) Decks(
	_ context.Context,
	userID string,
	deckIDs []string,
) (map[string]Deck, error) {
	if err := checkIDs(append([]string{userID}, deckIDs...)...); err != nil {
		return nil, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.people[userID]
	if mp == nil {
		return nil, nil
	}

	out := map[string]Deck{}

	for _, id := range deckIDs {
		note, tags := mp.notes[id], mp.tags[id]
		_, mine := mp.mine[id]

		if mine || note != "" || len(tags) > 0 {
			out[id] = Deck{Mine: mine, Note: note, Tags: slices.Clone(tags)}
		}
	}

	return out, nil
}

func (mp *memPerson) profile() Profile {
	return Profile{Name: mp.name, Username: mp.username, Share: mp.share, Decks: len(mp.mine)}
}

// KeepPerson keeps the newest name and user name of a person who has data.
func (m *Memory) KeepPerson(_ context.Context, p Person) error {
	if err := checkIDs(p.ID); err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.people[p.ID] != nil {
		m.person(p)
	}

	return nil
}

// Shared returns the person with a user name who shares their decks. Two
// rows can have the same user name after a rename on the login service:
// the newest write wins.
func (m *Memory) Shared(_ context.Context, username string) (string, Profile, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	var (
		best   string
		latest = -1
	)

	for id, mp := range m.people {
		if mp.share && mp.username != "" && strings.EqualFold(mp.username, username) &&
			mp.updated > latest {
			best, latest = id, mp.updated
		}
	}

	if best == "" {
		return "", Profile{}, false, nil
	}

	return best, m.people[best].profile(), true, nil
}

// AddMarks marks decks as the person's, with a source that is not the site.
func (m *Memory) AddMarks(_ context.Context, p Person, deckIDs []string, source string) error {
	if err := checkIDs(p.ID); err != nil {
		return err
	}

	ids, err := checkMarks(deckIDs, source)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.person(p)

	added := 0

	for _, d := range ids {
		if _, ok := mp.mine[d]; !ok {
			added++
		}
	}

	if len(mp.mine)+added > MaxMine {
		return ErrTooMany
	}

	for _, d := range ids {
		if _, ok := mp.mine[d]; ok {
			continue
		}

		m.seq++
		mp.mine[d] = m.seq
		mp.sources[d] = source
	}

	return nil
}

// RemoveMarks removes the marks of a person on the decks, whatever their
// source.
func (m *Memory) RemoveMarks(_ context.Context, userID string, deckIDs []string) error {
	if err := checkIDs(userID); err != nil {
		return err
	}

	ids, err := checkDeckIDs(deckIDs)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.people[userID]
	if mp == nil {
		return nil
	}

	for _, d := range ids {
		delete(mp.mine, d)
		delete(mp.sources, d)
	}

	return nil
}

// SetDecks sets the note and all the tags of a person on each deck.
func (m *Memory) SetDecks(_ context.Context, p Person, edits []Edit) error {
	if err := checkIDs(p.ID); err != nil {
		return err
	}

	edits, err := checkEdits(edits)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.person(p)

	names := map[string]bool{}
	edited := map[string]bool{}

	for _, e := range edits {
		edited[e.DeckID] = true

		for _, t := range e.Tags {
			names[TagKey(t)] = true
		}
	}

	for d, tags := range mp.tags {
		if edited[d] {
			continue
		}

		for _, t := range tags {
			names[TagKey(t)] = true
		}
	}

	if len(names) > MaxTags {
		return ErrTooManyTag
	}

	// The sync is not typing: a tag that the person has keeps its label, and
	// only a new tag takes the text of the request.
	stored := tagLabels(mp)

	for _, e := range edits {
		for i, t := range e.Tags {
			if l, ok := stored[TagKey(t)]; ok {
				e.Tags[i] = l
			}
		}

		if e.Note == "" {
			delete(mp.notes, e.DeckID)
		} else {
			mp.notes[e.DeckID] = e.Note
		}

		if len(e.Tags) == 0 {
			delete(mp.tags, e.DeckID)
		} else {
			mp.tags[e.DeckID] = e.Tags
		}
	}

	return nil
}

// AmasserSettings returns the settings of the Amasser extension of a person.
func (m *Memory) AmasserSettings(_ context.Context, userID string) ([]byte, error) {
	if err := checkIDs(userID); err != nil {
		return nil, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if mp := m.people[userID]; mp != nil {
		return slices.Clone(mp.settings), nil
	}

	return nil, nil
}

// SetAmasserSettings keeps the settings of the Amasser extension of a person.
func (m *Memory) SetAmasserSettings(_ context.Context, p Person, data []byte) error {
	if err := checkIDs(p.ID); err != nil {
		return err
	}

	if err := checkSettings(data); err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.person(p).settings = slices.Clone(data)

	return nil
}

// AddAliasUses adds the alias uses of a day.
func (m *Memory) AddAliasUses(_ context.Context, day time.Time, uses map[string]int) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.aliases == nil {
		m.aliases = map[string]map[string]int{}
	}

	d := day.UTC().Format(time.DateOnly)
	if m.aliases[d] == nil {
		m.aliases[d] = map[string]int{}
	}

	for a, n := range uses {
		m.aliases[d][a] += n
	}

	return nil
}

// AliasUses returns the alias uses of a day, for the tests.
func (m *Memory) AliasUses(day time.Time) map[string]int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return maps.Clone(m.aliases[day.UTC().Format(time.DateOnly)])
}

// matchCustom returns the decks that a my. term matches: the status of a
// copy, the slot of a copy, or a detail of the person.
func matchCustom(mp *memPerson, t deckindex.UserTerm) []string {
	name, ok := customName(t)
	if !ok {
		return nil
	}

	switch {
	case name == LocationStatusKey:
		if t.Count {
			return nil
		}

		return MatchCopyStatus(mp.copies, string(t.Op), t.Value)
	case IsLocationKey(name) && !t.Count && !hasField(mp, name):
		return MatchLocationTexts(locationsOf(mp, nil), name, string(t.Op), t.Value)
	}

	var out []string

	for d, v := range mp.values[name] {
		if fieldMatch(v, t) {
			out = append(out, d)
		}
	}

	return out
}
