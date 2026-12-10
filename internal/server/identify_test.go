package server

import (
	"crypto/ed25519"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/dmikalova/login/client"
)

func TestIdentify(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	id := identify(client.New(client.Config{
		Keys: client.StaticKeys{"k1": pub},
		Now:  func() time.Time { return now },
	}))

	r := httptest.NewRequest(http.MethodPost, "/api/feedback", nil)
	if _, ok := id(r); ok {
		t.Error("a request without a token has a reader")
	}

	token, err := client.Sign(priv, "k1", &client.Claims{
		Issuer:   client.DefaultLoginURL,
		Audience: client.DefaultAudience,
		Subject:  "user-1",
		Session:  "sess-1",
		IssuedAt: now.Unix(),
		Expires:  now.Add(15 * time.Minute).Unix(),
		AuthTime: now.Unix(),
		Name:     "Ada",
	})
	if err != nil {
		t.Fatal(err)
	}

	r.AddCookie(&http.Cookie{Name: client.CookieName, Value: token})

	if p, ok := id(r); !ok || p.ID != "user-1" || p.Name != "Ada" {
		t.Errorf("reader = %+v, %v", p, ok)
	}

	bad := httptest.NewRequest(http.MethodPost, "/api/feedback", nil)
	bad.AddCookie(&http.Cookie{Name: client.CookieName, Value: token + "x"})

	if _, ok := id(bad); ok {
		t.Error("a bad token has a reader")
	}
}
