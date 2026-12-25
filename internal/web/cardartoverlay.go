package web

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"path"
	"strings"

	"github.com/dmikalova/keyforge-data/card"
)

// OverlayPath is the prefix of the URL of an overlay image:
// /cardart-overlay/<spec>.png, with the spec as in the image ID. The service worker
// (sw.js) draws the image in the browser. A browser without it gets the
// overlay page, which draws the image and installs the worker.
const OverlayPath = "/cardart-overlay/"

// LegacyOverlayPath is the old prefix of OverlayPath. Keep it: bookmarks
// and shared links still use it.
const LegacyOverlayPath = "/enhanced/"

// URL is the overlay image URL of the spec.
func (s OverlaySpec) URL() string {
	return OverlayPath + strings.TrimPrefix(s.ImageID(), overlayIDPrefix) + ".png"
}

// parseOverlay reads the spec of an overlay image name: base64 JSON and
// .png. The card must be an image of the card bucket.
func parseOverlay(name string) (OverlaySpec, error) {
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimSuffix(name, ".png"))
	if err != nil {
		return OverlaySpec{}, err
	}

	var s OverlaySpec
	if err := json.Unmarshal(b, &s); err != nil {
		return OverlaySpec{}, err
	}

	if !strings.HasPrefix(s.Card, card.ImageBase) {
		return OverlaySpec{}, fmt.Errorf("cardart-overlay: card %q is not a card image", s.Card)
	}

	return s, nil
}

// OverlayHandler answers an overlay image URL that no service worker
// took: a page that draws the image for a browser, else a redirect to the
// plain card image, for a link preview.
func OverlayHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, err := parseOverlay(path.Base(r.URL.Path))
		if err != nil {
			http.NotFound(w, r)

			return
		}

		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.Header().Set("X-Robots-Tag", "noindex")
		if !strings.Contains(r.Header.Get("Accept"), "text/html") {
			http.Redirect(w, r, s.Card, http.StatusFound)

			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = overlayPage(s).Render(r.Context(), w)
	})
}

// ServiceWorker serves /sw.js: it loads cardart-overlay.js and cardart-overlay-sw.js at
// their versioned URLs, so a new build of either changes the worker.
func ServiceWorker() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = fmt.Fprintf(
			w,
			"importScripts(%q, %q);\n",
			Asset("js/cardart-overlay.js"),
			Asset("js/cardart-overlay-sw.js"),
		)
	})
}
