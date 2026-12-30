package server

import (
	"context"
	"io"
	"net/http"
	"strings"

	"github.com/dmikalova/keyforge-decks/internal/web"
)

// maxViewBody is the most bytes of the display settings that a save reads.
const maxViewBody = 512

// viewCookieAge is the lifetime of the display settings cookie: 1 year.
const viewCookieAge = 365 * 24 * 60 * 60

// viewCookie returns the cookie of the display settings. The page script
// (view.js) reads and writes it, so it is not HttpOnly.
func viewCookie(r *http.Request, value string) *http.Cookie {
	return &http.Cookie{
		Name:     web.ViewCookie,
		Value:    value,
		Path:     "/",
		MaxAge:   viewCookieAge,
		SameSite: http.SameSiteLaxMode,
		Secure:   r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
	}
}

// syncView makes the cookie of a signed-in reader the display settings of
// the account, so a page on a new device has them from its first paint. It
// reads the account for a page request only, not for a search patch.
func (s *Server) syncView(w http.ResponseWriter, r *http.Request) {
	u := person(r.Context())
	if u == nil || !s.trackOn() || r.Method != http.MethodGet ||
		!strings.Contains(r.Header.Get("Accept"), "text/html") {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), trackTimeout)
	defer cancel()

	saved, err := s.track.store.ViewSettings(ctx, u.ID)
	if err != nil {
		s.log.Warn("read the display settings", "error", err)

		return
	}

	have := ""
	if c, err := r.Cookie(web.ViewCookie); err == nil {
		have = c.Value
	}

	if saved != "" && saved != have {
		http.SetCookie(w, viewCookie(r, saved))
	}
}

// viewSave keeps the display settings of the reader: a list of tokens as
// text. The cookie is the reader's own, and the script sets it. A signed-in
// reader also gets the account, so the settings follow to each device.
func (s *Server) viewSave(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")

	raw, err := io.ReadAll(io.LimitReader(r.Body, maxViewBody+1))
	if err != nil || len(raw) > maxViewBody {
		plainError(w, http.StatusRequestEntityTooLarge, "The settings are too long.")

		return
	}

	value := strings.Join(web.ViewTokens(string(raw)), ",")

	http.SetCookie(w, viewCookie(r, value))

	if u := person(r.Context()); u != nil && s.trackOn() {
		if !s.allow(u.ID) {
			plainError(w, http.StatusTooManyRequests, capitalize(errWriteLimit.Error())+".")

			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), trackTimeout)
		defer cancel()

		if err := s.track.store.SetViewSettings(ctx, personOf(u), value); err != nil {
			s.log.Warn("save the display settings", "error", err)
			plainError(
				w,
				http.StatusServiceUnavailable,
				"The settings are saved on this device only.",
			)

			return
		}
	}

	w.WriteHeader(http.StatusNoContent)
}
