package web

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/dmikalova/keyforge-data/card"
)

// EnhancedPath is the prefix of the URL of an enhanced card image:
// /enhanced/<spec>.png, with the spec as in the image ID. The service worker
// (sw.js) draws the image in the browser. A browser without it gets the
// enhanced page, which draws the image and installs the worker.
const EnhancedPath = "/enhanced/"

// URL is the enhanced image URL of the spec.
func (s EnhanceSpec) URL() string {
	return EnhancedPath + strings.TrimPrefix(s.ImageID(), enhanceIDPrefix) + ".png"
}

// parseEnhanced reads the spec of an enhanced image name: base64 JSON and
// .png. The card must be an image of the card bucket.
func parseEnhanced(name string) (EnhanceSpec, error) {
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimSuffix(name, ".png"))
	if err != nil {
		return EnhanceSpec{}, err
	}

	var s EnhanceSpec
	if err := json.Unmarshal(b, &s); err != nil {
		return EnhanceSpec{}, err
	}

	if !strings.HasPrefix(s.Card, card.ImageBase) {
		return EnhanceSpec{}, fmt.Errorf("enhanced: card %q is not a card image", s.Card)
	}

	return s, nil
}

// EnhancedHandler answers an enhanced image URL that no service worker
// took: a page that draws the image for a browser, else a redirect to the
// plain card image, for a link preview.
func EnhancedHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, err := parseEnhanced(strings.TrimPrefix(r.URL.Path, EnhancedPath))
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
		_ = enhancedPage(s).Render(r.Context(), w)
	})
}

// ServiceWorker serves /sw.js: it loads enhance.js and enhance-sw.js at
// their versioned URLs, so a new build of either changes the worker.
func ServiceWorker() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = fmt.Fprintf(
			w,
			"importScripts(%q, %q);\n",
			Asset("js/enhance.js"),
			Asset("js/enhance-sw.js"),
		)
	})
}
