package tracking

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/query"
)

// Memory is a Store in memory, for the tests and local work.
type Memory struct {
	mu     sync.Mutex
	people map[string]*memPerson
	// seq orders the marks, as the creation time does in Postgres.
	seq int
}

type memPerson struct {
	name     string
	username string
	share    bool
	// updated orders the writes, as updated_at does in Postgres.
	updated int
	// mine maps a deck to the order of its mark.
	mine  map[string]int
	notes map[string]string
	tags  map[string][]string
}

// NewMemory returns an empty Memory.
func NewMemory() *Memory { return &Memory{people: map[string]*memPerson{}} }

// person returns the data of a person, and makes it for a write.
func (m *Memory) person(p Person) *memPerson {
	mp := m.people[p.ID]
	if mp == nil {
		mp = &memPerson{
			mine:  map[string]int{},
			notes: map[string]string{},
			tags:  map[string][]string{},
		}
		m.people[p.ID] = mp
	}

	mp.name = name(p.Name)
	mp.username = p.Username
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

// AddTag adds a tag of a person to a deck.
func (m *Memory) AddTag(_ context.Context, p Person, deckID, tag string) error {
	if err := checkIDs(p.ID, deckID); err != nil {
		return err
	}

	t, err := NormalizeTag(tag)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.person(p)
	have := mp.tags[deckID]

	switch {
	case slices.Contains(have, t):
		return nil
	case len(have) >= MaxDeckTags:
		return ErrDeckTags
	}

	if names := tagCounts(mp); names[t] == 0 && len(names) >= MaxTags {
		return ErrTooManyTag
	}

	have = append(have, t)
	slices.Sort(have)
	mp.tags[deckID] = have

	return nil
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

	mp.tags[deckID] = slices.DeleteFunc(mp.tags[deckID], func(s string) bool { return s == t })
	if len(mp.tags[deckID]) == 0 {
		delete(mp.tags, deckID)
	}

	return nil
}

// tagCounts returns the number of decks with each tag of a person.
func tagCounts(mp *memPerson) map[string]int {
	out := map[string]int{}

	for _, ts := range mp.tags {
		for _, t := range ts {
			out[t]++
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

	var out []Tag
	for t, n := range tagCounts(mp) {
		out = append(out, Tag{Name: t, Decks: n})
	}

	slices.SortFunc(out, func(a, b Tag) int { return cmp.Compare(a.Name, b.Name) })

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
				if slices.Contains(ts, want) {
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
			all = append(all, owner{Owner{ID: id, Name: mp.name, Username: mp.username}, seq})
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
		out.Marks = append(out.Marks, ExportMark{DeckID: d, Source: SourceSite})
	}

	for _, d := range slices.Sorted(maps.Keys(mp.notes)) {
		out.Notes = append(out.Notes, ExportNote{DeckID: d, Body: mp.notes[d]})
	}

	for _, d := range slices.Sorted(maps.Keys(mp.tags)) {
		for _, t := range mp.tags[d] {
			out.Tags = append(out.Tags, ExportTag{DeckID: d, Tag: t})
		}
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

	t, err := NormalizeTag(to)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.people[userID]
	if mp == nil || from == t {
		return nil
	}

	for deck, have := range mp.tags {
		if !slices.Contains(have, from) {
			continue
		}

		have = slices.DeleteFunc(have, func(s string) bool { return s == from })
		if !slices.Contains(have, t) {
			have = append(have, t)
		}

		slices.Sort(have)
		mp.tags[deck] = have
	}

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
		have = slices.DeleteFunc(have, func(s string) bool { return s == t })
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
		if note != "" || len(tags) > 0 {
			out[id] = Deck{Note: note, Tags: slices.Clone(tags)}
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
