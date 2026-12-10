package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/dmikalova/login/idtoken"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
	"github.com/dmikalova/keyforge-decks/internal/web"
)

// accountDataTimeout bounds one export or delete of the deck data of a
// person.
const accountDataTimeout = 20 * time.Second

// accountDataSite names this site in the data export of the login service.
const accountDataSite = "decks.keyforge.cards"

// AccountDataVerifier returns the check of the calls of the login service
// to the account data endpoints. The token must be for this site and name
// a service account of callers. No callers turns every call away.
func AccountDataVerifier(callers []string) *idtoken.Verifier {
	return &idtoken.Verifier{Audience: web.Origin, Allowed: callers}
}

// accountDataRoutes adds the endpoints that the login service calls when a
// person exports or deletes their account (login ADR 0004). Only the login
// service can call them: they answer JSON, not pages.
func (s *Server) accountDataRoutes(mux *http.ServeMux) {
	mux.Handle("GET /internal/users/{id}/export", s.loginOnly(s.exportUser))
	mux.Handle("DELETE /internal/users/{id}", s.loginOnly(s.deleteUser))
}

// loginOnly lets a request through only with a good ID token of an allowed
// service account.
func (s *Server) loginOnly(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")

		caller, err := s.accountData.Check(r.Context(), r)

		switch {
		case errors.Is(err, idtoken.ErrNotAllowed):
			s.log.Warn("account data: the caller is not allowed", "caller", caller)
			http.Error(w, "the caller is not allowed", http.StatusForbidden)

			return
		case err != nil:
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "a Google ID token is needed", http.StatusUnauthorized)

			return
		}

		if !tracking.ValidID(r.PathValue("id")) {
			http.Error(w, "not a valid user ID", http.StatusBadRequest)

			return
		}

		if !s.trackOn() {
			http.Error(w, "the deck tracking is off", http.StatusServiceUnavailable)

			return
		}

		h(w, r)
	})
}

// accountExport is the answer of the export endpoint.
type accountExport struct {
	Site string `json:"site"`
	tracking.Export
}

func (s *Server) exportUser(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), accountDataTimeout)
	defer cancel()

	ex, err := s.track.store.Export(ctx, r.PathValue("id"))
	if err != nil {
		s.log.Error("account data: export", "error", err)
		http.Error(w, "the export failed", http.StatusInternalServerError)

		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(accountExport{Site: accountDataSite, Export: ex})
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), accountDataTimeout)
	defer cancel()

	id := r.PathValue("id")
	if err := s.track.store.Delete(ctx, id); err != nil {
		s.log.Error("account data: delete", "error", err)
		http.Error(w, "the delete failed", http.StatusInternalServerError)

		return
	}

	s.changed(id)
	s.log.Info("account data: deleted the deck data of a person")
	w.WriteHeader(http.StatusNoContent)
}
