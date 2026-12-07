package server

import (
	"strconv"
	"testing"
)

// TestKeywordShares checks that the share of a keyword count from its
// distribution is the share from the searches.
func TestKeywordShares(t *testing.T) {
	e := newEnv(t, Options{Icons: (&fakeIcons{}).get})
	all, err := e.srv.search(t.Context(), "", 0, 0)
	if err != nil || all.Total == 0 {
		t.Fatalf("search all: %v", err)
	}

	for _, kw := range []string{"elusive", "taunt", "deploy"} {
		field := "keyword:" + kw
		for n := 1; n <= 4; n++ {
			r, err := e.srv.search(t.Context(), field+"<"+strconv.Itoa(n), 0, 0)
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
