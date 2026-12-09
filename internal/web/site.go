// Package web renders the pages and serves the embedded static files.
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"slices"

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
		Storage: []layout.Entry{
			{Name: facetStore, Purpose: "the order of the values in each list of the sidebar"},
		},
		Server: []string{
			"A refresh or a deck that is not indexed yet puts the deck ID in the crawl queue.",
		},
		// The server sets the languages of each request (Lang).
		Languages: true,
		// WithFeedback turns the form off when the server has no webhook.
		Feedback: true,
		Help: layout.Help{
			Title:  "Search examples",
			Src:    "/syntax/content",
			Page:   "/syntax",
			Beside: true,
		},
		Search: true,
		Styles: []string{complete.CSS, assets.PeekCSS, kfui.CardViewCSS, facets.CSS, "css/app.css"},
		Scripts: []string{
			complete.JS,
			assets.Peek,
			facets.JS,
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

	if !on {
		s.About.Privacy.Server = slices.DeleteFunc(
			slices.Clone(s.About.Privacy.Server),
			func(l string) bool { return l == kfui.ServerFeedback },
		)
	}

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

// NotFoundHandler serves the 404 page in the page shell, with the search
// bar of the other pages. cd is the completion data of the bar.
func NotFoundHandler(feedback bool, cd complete.Data) http.Handler {
	s := WithFeedback(feedback)
	s.NotFoundPage = func(*http.Request) layout.Page {
		return layout.Page{Middle: searchBar("", false, cd), Wide: true}
	}

	return layout.NotFoundHandler(s)
}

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
