package web

import (
	"net/url"
	"strings"

	"github.com/dmikalova/keyforge-data/card"
	"github.com/dmikalova/keyforge-data/deckindex"
	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/mklv-ui/lang"
	"github.com/dmikalova/mklv-ui/layout"
)

// Lang is the language of a page: the language setting of the site, with
// the languages that have card data, the language of the request, and its
// card translations.
type Lang struct {
	Setting *lang.Setting
	Code    string
	// Cards are the card translations of the language, or nil for English.
	Cards *card.Localized
}

// site returns the frame of a page: Site with the feedback form on or off,
// and the language setting of the request.
func (c Chrome) site() *layout.Site {
	s := WithFeedback(c.Feedback)
	if c.Lang.Setting == nil {
		return s
	}

	out := *s
	out.Language = c.Lang.Setting

	return &out
}

// localize sets the language of a page: the lang attribute, the canonical
// path in the language, and the hreflang links of an indexed page.
func (l Lang) localize(p *layout.Page) {
	if l.Setting == nil {
		return
	}

	p.Lang = l.Code

	u, err := url.Parse(p.Path)
	if p.Path == "" || err != nil {
		return
	}

	if !p.NoIndex && len(l.Setting.Languages) > 1 {
		for _, lg := range l.Setting.Languages {
			p.Alternates = append(p.Alternates, layout.Alternate{
				Lang: lg.Code, URL: Origin + l.Setting.URL(u, lg.Code),
			})
		}

		p.Alternates = append(p.Alternates, layout.Alternate{
			Lang: "x-default", URL: Origin + l.Setting.URL(u, l.Setting.DefaultCode()),
		})
	}

	p.Path = l.Setting.URL(u, l.Code)
}

// withLang adds the language parameter to a gallery URL, so the gallery
// shows the card in the language of the page. English adds nothing.
func withLang(u, code string) string {
	if code == "" || code == "en" {
		return u
	}

	sep := "?"
	if strings.Contains(u, "?") {
		sep = "&"
	}

	return u + sep + "lang=" + url.QueryEscape(code)
}

// localize puts the title and the image of the language in a card row,
// and the language in its gallery links.
func (r *CardRow) localize(l Lang) {
	if l.Cards == nil || r.copy.Card == nil {
		return
	}

	r.Title = l.Cards.Title(r.copy.Card)

	if t := l.Cards.Printing(r.copy.Card, r.copy.Printing); t.Image != "" {
		r.Image = card.ImageBase + t.Image
	}

	r.GalleryURL = withLang(r.GalleryURL, l.Code)
	r.Peek = withLang(r.Peek, l.Code)
}

// localizeCard puts the text of a language in the card view of a copy:
// the title, the traits, the card text and the flavor text. A field
// without a translation keeps the English value. The row gives the image.
func localizeCard(k *kfui.Card, cp deckindex.Copy, l *card.Localized) {
	if l == nil {
		return
	}

	t := l.Printing(cp.Card, cp.Printing)
	k.Title = l.Title(cp.Card)

	if len(t.Traits) > 0 {
		k.Traits = t.Traits
	}

	if t.Text != "" {
		k.Text = t.Text
	}

	if t.Flavor != "" {
		k.Flavor = t.Flavor
	}
}
