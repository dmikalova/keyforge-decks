package server

import (
	"net/http"

	"github.com/dmikalova/login/client"
	"github.com/dmikalova/mklv-ui/feedback"
)

// signedIn is the reader check of the feedback form. A signed-in reader can
// ask for a follow-up, and the message names the account.
func signedIn() func(*http.Request) (feedback.Person, bool) {
	return identify(client.New(client.Config{}))
}

// identify returns the reader of a request with a valid access token of the
// login service. auth checks the token offline.
func identify(auth *client.Client) func(*http.Request) (feedback.Person, bool) {
	return func(r *http.Request) (feedback.Person, bool) {
		u, _ := auth.Authenticate(r)
		if u == nil {
			return feedback.Person{}, false
		}

		return feedback.Person{ID: u.ID, Name: u.Name}, true
	}
}
