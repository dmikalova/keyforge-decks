// Package web renders the pages and serves the embedded static files.
package web

import (
	"embed"
	"io/fs"
	"net/http"

	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/mklv-ui/assets"
	"github.com/dmikalova/mklv-ui/complete"
	"github.com/dmikalova/mklv-ui/facets"
	"github.com/dmikalova/mklv-ui/layout"
)

//go:embed static
var embedded embed.FS

// Static is the static file tree of the site: CSS, JS, fonts, and images.
var Static = func() fs.FS {
	sub, err := fs.Sub(embedded, "static")
	if err != nil {
		panic(err) // The embed directive guarantees the directory.
	}

	return sub
}()

// Site is the frame of every page: the header, the dialogs, the themes, and
// the static files. kfui.Themes builds the themes. Its test fails on a theme
// below the contrast minimums, so a bad theme cannot get here.
var Site = func() *layout.Site {
	s, err := kfui.NewSite(kfui.Site{
		App:         kfui.Decks,
		Static:      Static,
		Title:       siteTitle,
		Description: siteDescription,
		Intro:       aboutText(),
		Gate:        true,
		Credits: []layout.Credit{
			{
				Text: "The deck data comes from Master Vault",
				URL:  "https://www.keyforgegame.com/",
			},
			{
				Text: "The deck index is built with keyforge-data",
				URL:  "https://github.com/dmikalova/keyforge-data",
			},
			kfui.CreditDatastar,
		},
		// WithFeedback turns the form off when the server has no webhook.
		Feedback: true,
		Help: layout.Help{
			Title:  "Search examples",
			Src:    "/syntax/content",
			Page:   "/syntax",
			Beside: true,
			// The Keys section of syntax.toml shows the keys.
			OwnKeys: true,
		},
		Search:    true,
		Shortcuts: shortcuts(),
		Styles: []string{
			complete.CSS,
			assets.PeekCSS,
			kfui.CardViewCSS,
			facets.CSS,
			kfui.SearchDocCSS,
			"css/app.css",
		},
		Scripts: []string{
			complete.JS,
			assets.Peek,
			facets.JS,
			kfui.SearchDocJS,
			"js/decks.js",
		},
		Datastar: true,
	})
	if err != nil {
		panic(err)
	}

	return s
}()

// WithFeedback returns a copy of Site with the feedback form on or off.
func WithFeedback(on bool) *layout.Site {
	s := *Site
	s.Feedback = on

	return &s
}

// Asset returns the versioned URL of a static file.
func Asset(name string) string { return Site.Files.Asset(name) }

// StaticHandler serves the static files under /static/, with the mklv-ui
// assets and the themes.
func StaticHandler() http.Handler { return Site.Files.Handler() }

// FaviconHandler serves the favicon of the default theme at /favicon.svg,
// for clients that ask for it there.
func FaviconHandler() http.Handler { return Site.Files.File(Site.Theme.DefaultFavicon()) }

// ogOf returns the link preview of a page of the og:type: o, or the Decks
// preview of keyforge-ui at its versioned URL.
func ogOf(o *layout.OG, typ string) layout.OG {
	if o != nil {
		out := *o
		out.Type = typ

		return out
	}

	a, _ := kfui.AppByID(kfui.Decks)
	out := a.OG()
	out.Type = typ

	return out
}

// decklistBlank is the URL of the deck list without a deck, which shows
// while a deck list image loads.
func decklistBlank() string { return Asset(kfui.DecklistBlankFile()) }
