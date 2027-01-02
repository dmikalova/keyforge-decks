//go:build devsignin

package server

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/login/client/clienttest"

	"github.com/dmikalova/keyforge-decks/internal/tracking"
)

// Run with: go test -tags devsignin ./internal/server
func TestDevSignIn(t *testing.T) {
	s, err := clienttest.New(clienttest.Config{})
	if err != nil {
		t.Fatal(err)
	}

	e := newEnv(
		t,
		Options{Tracking: tracking.NewMemory(), Auth: s.Client(), DevSignIn: s.Handler()},
	)

	w := e.get("http://localhost/dev/sign-in?next=//evil.example")
	if w.Header().Get("Location") != "/" {
		t.Errorf("next: %q", w.Header().Get("Location"))
	}

	r := httptest.NewRequest(http.MethodGet, "/api/account", nil)
	hint := false

	for _, c := range w.Result().Cookies() {
		r.AddCookie(c)
		hint = hint || c.Name == kfui.SignedInCookie && c.Value == "1" && !c.HttpOnly
	}

	if !hint {
		t.Error("the dev sign-in sets no readable sign-in hint cookie")
	}

	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, r)

	body, _ := io.ReadAll(rec.Body)
	if rec.Code != http.StatusOK || !bytes.Contains(body, []byte(`"share":false`)) {
		t.Errorf("the account API after the dev sign-in: %d", rec.Code)
	}
}
