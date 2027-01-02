//go:build mage

package main

import (
	"context"
	"os"

	"github.com/dmikalova/project-standards/dev"
	"github.com/magefile/mage/sh"
)

// Dev runs the site at http://localhost:8080 with the fixture index, and
// builds and reloads it after each change in internal/ or cmd/, such as an
// edit of internal/web/syntax.toml. DECK_INDEX_FILE or DECK_INDEX_URL picks
// another index, as for go run.
func Dev(ctx context.Context) error {
	// The test sign-in is in this build only, never in the production one.
	if err := os.Setenv("GOFLAGS", "-tags=devsignin"); err != nil {
		return err
	}

	return dev.Run(ctx, dev.Options{
		Main:     "./cmd/keyforge-decks",
		Args:     []string{"-memory-queue", "-dev-sign-in"},
		Generate: func() error { return sh.RunV("go", "tool", "templ", "generate", "-path", templDir) },
	})
}
