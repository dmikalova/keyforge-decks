package web

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-data/card"
)

func TestEnhancedHandler(t *testing.T) {
	s := EnhanceSpec{
		Card:  card.ImageBase + "cota/100.webp",
		House: "brobnar",
		Amber: 1,
		Icons: []string{"draw"},
	}
	get := func(path, accept string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Header.Set("Accept", accept)
		w := httptest.NewRecorder()
		EnhancedHandler().ServeHTTP(w, r)

		return w
	}

	// A browser gets the page that draws the image.
	w := get(s.URL(), "text/html,*/*")
	if w.Code != http.StatusOK || !bytes.Contains(w.Body.Bytes(), []byte(`id="`+s.ImageID()+`"`)) ||
		!bytes.Contains(w.Body.Bytes(), []byte("enhance-view.js")) {
		t.Fatalf("page %d:\n%s", w.Code, w.Body)
	}

	// A link preview gets the plain card image.
	w = get(s.URL(), "image/*")
	if w.Code != http.StatusFound || w.Header().Get("Location") != s.Card {
		t.Errorf("preview %d %q", w.Code, w.Header().Get("Location"))
	}

	// Only the card bucket is a card image: no open redirect.
	evil := EnhanceSpec{Card: "https://example.com/x.png"}
	for _, p := range []string{evil.URL(), EnhancedPath + "nonsense.png"} {
		if w := get(p, "image/*"); w.Code != http.StatusNotFound {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
}

func TestServiceWorker(t *testing.T) {
	w := httptest.NewRecorder()
	ServiceWorker().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/sw.js", nil))
	body := w.Body.String()
	if !strings.Contains(body, Asset("js/enhance.js")) ||
		!strings.Contains(body, Asset("js/enhance-sw.js")) ||
		w.Header().Get("Cache-Control") != "no-cache" {
		t.Errorf("sw.js %v:\n%s", w.Header(), body)
	}
}
