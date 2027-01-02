//go:build devsignin

package main

import (
	"flag"
	"log/slog"

	"github.com/dmikalova/login/client/clienttest"

	"github.com/dmikalova/keyforge-decks/internal/server"
)

// This file is in the build of `mage dev` and `mage ui:check` only (the tag
// devsignin). The production binary has no flag and no code of the test
// sign-in.
func init() {
	on := flag.Bool(
		"dev-sign-in", false,
		"serve /dev/sign-in, which signs a test person in, for local work and the browser checks",
	)

	devSignIn = func(opts *server.Options, log *slog.Logger) error {
		if !*on {
			return nil
		}

		s, err := clienttest.New(clienttest.Config{})
		if err != nil {
			return err
		}

		log.Warn("/dev/sign-in is on: a test person can sign in")

		opts.Auth, opts.DevSignIn = s.Client(), s.Handler()

		return nil
	}
}
