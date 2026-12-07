package server

import (
	"net/http"
	"strings"

	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/mklv-ui/lang"

	"github.com/dmikalova/keyforge-decks/internal/web"
)

// langCookieAge is the lifetime of the language cookie, as the script of
// the Language dialog sets it: 1 year.
const langCookieAge = 365 * 24 * 60 * 60

// lang returns the language of a request: the query parameter, the cookie,
// Accept-Language, or English. It does not write to the response, so a
// Datastar fragment can call it after its headers.
func (s *Server) lang(r *http.Request) web.Lang {
	locs := s.cards.Locales()
	set := kfui.Language(locs.Languages())
	code := set.Pick(r)

	return web.Lang{Setting: set, Code: code, Cards: locs.Get(code)}
}

// pageLang returns the language of a page request. The page varies by the
// language. A link with the language parameter (an hreflang link) also
// keeps the language in the cookie, so the fragments of the page that
// follow get the same language.
func (s *Server) pageLang(w http.ResponseWriter, r *http.Request) web.Lang {
	lg := s.lang(r)

	lang.Vary(w)

	set := lg.Setting
	if !set.Explicit(r) {
		return lg
	}

	if c, err := r.Cookie(set.CookieName()); err == nil && c.Value == lg.Code {
		return lg
	}

	ck := &http.Cookie{
		Name:     set.CookieName(),
		Value:    lg.Code,
		Path:     "/",
		MaxAge:   langCookieAge,
		SameSite: http.SameSiteLaxMode,
		Secure:   r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
	}

	host, _, _ := strings.Cut(r.Host, ":")
	if host == set.Domain || strings.HasSuffix(host, "."+set.Domain) {
		ck.Domain = set.Domain
	}

	http.SetCookie(w, ck)

	return lg
}

// queryLang returns the language of the lang parameter, or English for no
// parameter or a language that the site does not have.
func (s *Server) queryLang(r *http.Request) web.Lang {
	locs := s.cards.Locales()
	set := kfui.Language(locs.Languages())
	code := r.URL.Query().Get("lang")

	cards := locs.Get(code)
	if code == "" || cards == nil {
		return web.Lang{Setting: set, Code: "en"}
	}

	return web.Lang{Setting: set, Code: code, Cards: cards}
}
