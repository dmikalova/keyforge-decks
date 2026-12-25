package server

import (
	"context"
	"net/http"

	"github.com/dmikalova/mklv-ui/robots"
	"github.com/dmikalova/mklv-ui/sitemap"

	"github.com/dmikalova/keyforge-decks/internal/web"
)

// sitemapURL is the absolute URL of the sitemap, for robots.txt.
const sitemapURL = web.Origin + sitemap.Path

// robotsHandler serves the shared public crawler policy of mklv-ui, with the
// sitemap line of this host. The lab pages are not for search engines.
func robotsHandler() http.Handler {
	return robots.Handler(
		robots.Extra("Disallow: /lab/", "Disallow: /cardart-overlay/", "Disallow: /enhanced/"),
		robots.Sitemap(sitemapURL),
	)
}

// sitemapHandler serves the sitemap: the home page, the search examples,
// and the browse pages. The deck pages are not in it. The pages have no
// date of content, so the sitemap has no lastmod.
func (s *Server) sitemapHandler() http.Handler {
	return sitemap.Handler(func(context.Context) ([]sitemap.URL, error) {
		return s.sitemapURLs(), nil
	})
}

// sitemapURLs lists the pages of the sitemap: the home page, the search
// examples, each house, each set, and each house of each set that is not
// thin.
func (s *Server) sitemapURLs() []sitemap.URL {
	b := s.browse()
	urls := []sitemap.URL{
		{Loc: web.Canonical("/", nil)},
		{Loc: web.Canonical("/syntax", nil)},
	}

	for _, h := range b.houses {
		urls = append(urls, sitemap.URL{Loc: web.Canonical(web.HouseURL(h.slug), nil)})
	}

	for _, st := range b.sets {
		urls = append(urls, sitemap.URL{Loc: web.Canonical(web.SetURL(st.set.Slug), nil)})
	}

	for _, st := range b.sets {
		for _, h := range st.houses {
			if h.thin() {
				continue
			}

			urls = append(urls, sitemap.URL{
				Loc: web.Canonical(web.SetHouseURL(st.set.Slug, h.slug), nil),
			})
		}
	}

	return urls
}
