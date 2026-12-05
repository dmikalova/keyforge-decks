package cards

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/mklv-ui/lang"
)

// maxLocalized is the largest language file that the loader reads.
const maxLocalized = 64 << 20

// Locales are the card translations of the languages that keyforge-data
// publishes (card.LocalesPath), by BCP 47 tag (card.LocaleTag).
type Locales struct {
	byTag map[string]*card.Localized
	langs []lang.Language
}

// NewLocales indexes the language files.
func NewLocales(files []*card.Localized) *Locales {
	l := &Locales{byTag: map[string]*card.Localized{}}

	for _, f := range files {
		if f != nil && f.Locale != "" {
			l.byTag[card.LocaleTag(f.Locale)] = f
		}
	}

	l.langs = []lang.Language{{Code: "en"}}
	for _, tag := range slices.Sorted(maps.Keys(l.byTag)) {
		f := l.byTag[tag]

		note := ""
		if f.Cards > 0 {
			note = strconv.Itoa(f.Translated*100/f.Cards) + "%"
		}

		l.langs = append(l.langs, lang.Language{Code: tag, Note: note})
	}

	return l
}

// Languages returns the languages of the Language dialog: English first.
// A nil Locales has English only.
func (l *Locales) Languages() []lang.Language {
	if l == nil {
		return []lang.Language{{Code: "en"}}
	}

	return l.langs
}

// Get returns the translations of a language, or nil for English and an
// unknown language. A nil *card.Localized gives the English text.
func (l *Locales) Get(tag string) *card.Localized {
	if l == nil {
		return nil
	}

	return l.byTag[tag]
}

// Locales returns the last good translations, or nil.
func (s *Source) Locales() *Locales {
	if s == nil {
		return nil
	}

	return s.locales.Load()
}

// SetLocales makes l the current translations, for tests and local work.
func (s *Source) SetLocales(l *Locales) { s.locales.Store(l) }

// refreshLocales reads the list of the languages next to the dataset
// pointer, and each language file whose version changed.
func (s *Source) refreshLocales(ctx context.Context) error {
	base, ok := strings.CutSuffix(s.url, card.LatestPath)
	if !ok {
		return nil
	}

	var entries map[string]card.LocaleEntry
	if err := s.getJSON(ctx, base+card.LocalesPath, maxPointer, &entries); err != nil {
		return fmt.Errorf("the languages: %w", err)
	}

	old := map[string]*card.Localized{}
	if cur := s.locales.Load(); cur != nil {
		for _, f := range cur.byTag {
			old[f.Locale] = f
		}
	}

	files := make([]*card.Localized, 0, len(entries))
	changed := len(entries) != len(old)

	for code, e := range entries {
		if f := old[code]; f != nil && f.Version == e.Version {
			files = append(files, f)

			continue
		}

		var f card.Localized
		if err := s.getJSON(ctx, e.URL, maxLocalized, &f); err != nil {
			s.log.Warn("read a language", "locale", code, "error", err)

			if o := old[code]; o != nil {
				files = append(files, o)
			}

			continue
		}

		if f.Locale == "" {
			f.Locale = code
		}

		// The entry names the version that the next refresh compares.
		if f.Version == "" {
			f.Version = e.Version
		}

		files = append(files, &f)
		changed = true

		s.log.Info("language loaded", "locale", code, "version", f.Version,
			"translated", f.Translated, "cards", f.Cards)
	}

	if changed {
		s.locales.Store(NewLocales(files))
	}

	return nil
}
