package server

import (
	"strings"
	"testing"
	"time"
)

func TestPartialCard(t *testing.T) {
	e := newEnv(t, Options{})
	x := e.srv.index()

	for _, q := range []string{"card(c)", "card(cr)", "house:mars card(n:", "-card(n:ab)", "pod(x)>=2"} {
		if !partialCard(x, q) {
			t.Errorf("%q has no short card name", q)
		}
	}

	for _, q := range []string{"card(cro)", `card(n:"crogg" type:creature)`, "card(type:creature)>=12", "c", "house:mars"} {
		if partialCard(x, q) {
			t.Errorf("%q has a short card name", q)
		}
	}
}

// TestShortNameWaits checks that a typed short card name searches after
// the pause, that a newer keystroke stops the wait, and that Enter does not
// wait.
func TestShortNameWaits(t *testing.T) {
	old := shortNameWait
	t.Cleanup(func() { shortNameWait = old })

	e := newEnv(t, Options{})

	shortNameWait = 150 * time.Millisecond
	start := time.Now()

	body := e.live("/results?op=type", "card(c)")
	if took := time.Since(start); took < shortNameWait {
		t.Errorf("the short name searched after %s", took)
	}

	expectContains(t, "short name after the pause", body, `id="results"`)

	shortNameWait = time.Minute
	start = time.Now()

	body = e.live("/results?op=commit", "card(c)")
	expectContains(t, "Enter on a short name", body, `id="results"`, `"push":true`)

	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("Enter waited %s", took)
	}

	waiting := e.liveFrom("p1", "card(c)")
	e.waitRunning(1)

	newer := e.liveFrom("p1", "card(crogg)")

	select {
	case body := <-waiting:
		if strings.Contains(body, `id="results"`) {
			t.Errorf("the replaced short name searched: %s", body)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a newer keystroke did not stop the wait")
	}

	if body := <-newer; !strings.Contains(body, `id="results"`) {
		t.Errorf("the newer search sent no results: %q", body)
	}
}
