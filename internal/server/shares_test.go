package server

import (
	"strconv"
	"strings"
	"testing"

	"github.com/dmikalova/keyforge-decks/internal/web"
)

// TestKeywordShares checks that the share of a count from its distribution
// is the share from the searches, for keywords, stats, abilities and
// bonus icons.
func TestKeywordShares(t *testing.T) {
	e := newEnv(t, Options{Icons: (&fakeIcons{}).get})
	all, err := e.srv.search(t.Context(), "", 0, 0)
	if err != nil || all.Total == 0 {
		t.Fatalf("search all: %v", err)
	}

	for _, field := range []string{
		"keyword:elusive", "keyword:taunt", "keyword:deploy", "power", "type:creature",
		"mavericks", "card(ability:fight)", "card(ability:play -type:action)", "bonus",
	} {
		for n := 1; n <= 4; n++ {
			r, err := e.srv.search(t.Context(), web.StatQuery(field)+"<"+strconv.Itoa(n), 0, 0)
			if err != nil {
				t.Fatal(err)
			}

			got, ok := e.srv.share(t.Context(), field, n)
			if want := r.Total * 100 / all.Total; !ok || got != want {
				t.Errorf("share(%s, %d) = %d %v, want %d", field, n, got, ok, want)
			}
		}
	}

	if len(e.srv.shares.dist) == 0 {
		t.Error("the cache keeps no distribution")
	}
}

func TestShareOf(t *testing.T) {
	if got := shareOf([]int{50, 30, 20}, 2); got != 80 {
		t.Errorf("shareOf = %d, want 80", got)
	}

	if got := shareOf(nil, 1); got != 0 {
		t.Errorf("shareOf of nothing = %d", got)
	}
}

// TestWarmShares checks that the warm-up keeps the distribution of each
// keyword of the index and of each field of web.ShareFields.
func TestWarmShares(t *testing.T) {
	e := newEnv(t, Options{Icons: (&fakeIcons{}).get})
	e.srv.WarmShares(t.Context())

	// The fixture has no discard or power bonus icons, so these fields have
	// no distribution there.
	fields := map[string]bool{}
	for _, f := range web.ShareFields() {
		if _, ok := e.srv.index().Distribution(web.StatQuery(f)); ok {
			fields[web.StatQuery(f)] = true
		}
	}

	for _, k := range e.srv.index().SortKeys() {
		if strings.HasPrefix(k, "keyword:") {
			fields[k] = true
		}
	}

	want := len(fields)

	if want == 0 || len(e.srv.shares.dist) != want {
		t.Errorf("%d distributions, want %d", len(e.srv.shares.dist), want)
	}
}
