package server

import (
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"net/http"
	"strings"
	"time"

	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/login/client"
)

// The test people of /dev/sign-in.
const (
	DevUserID   = "00000000-0000-4000-8000-0000000000d1"
	DevOtherID  = "00000000-0000-4000-8000-0000000000d2"
	devKeyID    = "dev"
	devTokenAge = time.Hour
)

// DevSignIn returns a login client that trusts a new key, and the handler of
// /dev/sign-in that signs a test person in with that key. It is for local
// work and the browser checks: the production site never has the route.
//
// /dev/sign-in?other=1 signs the second test person in, and next= is the
// path to go to.
func DevSignIn() (*client.Client, http.Handler, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("make the dev sign-in key: %w", err)
	}

	auth := client.New(client.Config{Keys: client.StaticKeys{devKeyID: pub}})

	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, name, username := DevUserID, "Dev Tester", "dev-tester"
		if r.URL.Query().Get("other") != "" {
			id, name, username = DevOtherID, "Other Tester", "other-tester"
		}

		now := time.Now()

		token, err := client.Sign(priv, devKeyID, &client.Claims{
			Issuer:   client.DefaultLoginURL,
			Audience: client.DefaultAudience,
			Subject:  id,
			Session:  "dev",
			IssuedAt: now.Unix(),
			Expires:  now.Add(devTokenAge).Unix(),
			AuthTime: now.Unix(),
			Name:     name,
			Username: username,
			// A card image of the public bucket, so the check sees an
			// avatar in the header.
			Avatar: &client.Avatar{
				CardID: "dev", Image: "callofthearchons/002.webp", Crop: [3]int{60, 40, 180},
			},
		})
		if err != nil {
			http.Error(w, "sign the token", http.StatusInternalServerError)

			return
		}

		http.SetCookie(w, &http.Cookie{
			Name: client.CookieName, Value: token, Path: "/",
			HttpOnly: true, SameSite: http.SameSiteLaxMode,
		})
		// The header asks login about the reader only with the sign-in hint.
		http.SetCookie(w, &http.Cookie{
			Name: kfui.SignedInCookie, Value: "1", Path: "/", SameSite: http.SameSiteLaxMode,
		})

		next := r.URL.Query().Get("next")
		if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") {
			next = "/"
		}

		http.Redirect(w, r, next, http.StatusSeeOther)
	})

	return auth, h, nil
}
