package tracking

import (
	"encoding/json"
	"errors"
	"slices"
)

// SourceAmasser is the source of a mark that the Amasser extension made from
// the Master Vault decks of the person.
const SourceAmasser = "amasser"

// MaxSettings is the most bytes of the Amasser settings of one person.
const MaxSettings = 16 << 10

// The errors of an Amasser write that the limits refuse.
var (
	ErrBadSettings = errors.New("the settings are not a JSON object of at most 16 KiB")
	ErrBadSource   = errors.New("not a valid mark source")
)

// Edit is the note and the full tag list of a person on one deck. An empty
// note removes the note, and no tags remove the tags.
type Edit struct {
	DeckID string
	Note   string
	Tags   []string
}

// checkEdits returns the stored form of edits: one edit per deck, the last
// one wins, with the stored note and the stored tags in order.
func checkEdits(edits []Edit) ([]Edit, error) {
	byDeck := map[string]int{}
	out := make([]Edit, 0, len(edits))

	for _, e := range edits {
		if err := checkIDs(e.DeckID); err != nil {
			return nil, err
		}

		n, err := CheckNote(e.Note)
		if err != nil {
			return nil, err
		}

		tags := make([]string, 0, len(e.Tags))

		for _, t := range e.Tags {
			nt, err := TagLabel(t)
			if err != nil {
				return nil, err
			}

			tags = append(tags, nt)
		}

		tags = dedupeTags(tags)

		if len(tags) > MaxDeckTags {
			return nil, ErrDeckTags
		}

		c := Edit{DeckID: e.DeckID, Note: n, Tags: tags}
		if i, ok := byDeck[e.DeckID]; ok {
			out[i] = c

			continue
		}

		byDeck[e.DeckID] = len(out)
		out = append(out, c)
	}

	// One label for a tag on all the decks of the request: the last typed.
	labels := map[string]string{}

	for _, e := range out {
		for _, t := range e.Tags {
			labels[TagKey(t)] = t
		}
	}

	for i := range out {
		for j, t := range out[i].Tags {
			out[i].Tags[j] = labels[TagKey(t)]
		}

		sortTags(out[i].Tags)
	}

	return out, nil
}

// checkMarks returns the deck IDs of a mark write without repeats, or an
// error for a bad ID or source. The site source belongs to the Mine button.
func checkMarks(deckIDs []string, source string) ([]string, error) {
	if source == "" || source == SourceSite {
		return nil, ErrBadSource
	}

	return checkDeckIDs(deckIDs)
}

// checkDeckIDs returns the deck IDs sorted without repeats, or ErrBadID.
func checkDeckIDs(deckIDs []string) ([]string, error) {
	if err := checkIDs(deckIDs...); err != nil {
		return nil, err
	}

	ids := slices.Clone(deckIDs)
	slices.Sort(ids)

	return slices.Compact(ids), nil
}

// checkSettings returns ErrBadSettings for data that is not a JSON object
// of at most MaxSettings bytes.
func checkSettings(data []byte) error {
	var obj map[string]json.RawMessage
	if len(data) > MaxSettings || json.Unmarshal(data, &obj) != nil || obj == nil {
		return ErrBadSettings
	}

	return nil
}

// dedupeTags returns tag labels with one label for each key, the last typed
// one, sorted.
func dedupeTags(tags []string) []string {
	last := map[string]string{}

	for _, t := range tags {
		last[TagKey(t)] = t
	}

	out := make([]string, 0, len(last))
	for _, t := range last {
		out = append(out, t)
	}

	sortTags(out)

	return out
}
