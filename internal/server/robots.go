package server

import (
	"net/http"

	"github.com/dmikalova/mklv-ui/robots"
	"github.com/dmikalova/mklv-ui/sitemap"

	"github.com/dmikalova/keyforge-decks/internal/web"
)

// sitemapURL is the absolute URL of the sitemap, for robots.txt.
const sitemapURL = web.Origin + sitemap.Path

// robotsHandler serves the shared public crawler policy of mklv-ui, with the
// sitemap line of this host.
func robotsHandler() http.Handler {
	return robots.Handler(robots.Sitemap(sitemapURL))
}

// sitemapHandler serves the sitemap. It holds the home page and the search
// examples only. The deck pages are not in it. The pages have no date of
// content, so the sitemap has no lastmod.
func sitemapHandler() http.Handler {
	return sitemap.Handler(sitemap.Static(
		sitemap.URL{Loc: web.Canonical("/", nil)},
		sitemap.URL{Loc: web.Canonical("/syntax", nil)},
	))
}
