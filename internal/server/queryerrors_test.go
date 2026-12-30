package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/dmikalova/mklv-ui/feedback"
)

// TestSearchPageCountsTheParseError checks that a loaded search page counts
// its parse error, as a commit does, and that the typing does not.
func TestSearchPageCountsTheParseError(t *testing.T) {
	var body []byte

	qe := &feedback.QueryErrors{
		Site: "decks.keyforge.cards",
		Post: func(_ context.Context, b []byte) error {
			body = b

			return nil
		},
	}
	e := newEnv(t, Options{QueryErrors: qe})

	e.live("/results?op=type", "hosue:dis")
	e.live("/results?op=commit", "hosue:x")
	e.get("/?q=hosue%3Adis")
	e.get("/?q=troll")

	if err := qe.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}

	var got struct {
		Errors []struct {
			Message string `json:"message"`
			Count   int    `json:"count"`
			Example string `json:"example"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("no post: %v", err)
	}

	if len(got.Errors) != 1 || got.Errors[0].Count != 2 || got.Errors[0].Example != "hosue:dis" {
		t.Fatalf("the page and the commit count, the typing does not: %+v", got.Errors)
	}
}

// TestParseErrorKeepsPrivateValues checks that the message and the example
// of a counted error hold no value of a private term, also when the parser
// message has the value lexed and escaped, and that the message of an error
// elsewhere in the query stays as it is.
func TestParseErrorKeepsPrivateValues(t *testing.T) {
	report := func(q string) (message, example string) {
		t.Helper()

		var body []byte

		qe := &feedback.QueryErrors{
			Site: "decks.keyforge.cards",
			Post: func(_ context.Context, b []byte) error {
				body = b

				return nil
			},
		}
		e := newEnv(t, Options{QueryErrors: qe})

		e.live("/results?op=commit", q)

		if err := qe.Flush(context.Background()); err != nil {
			t.Fatal(err)
		}

		var got struct {
			Errors []struct {
				Message string `json:"message"`
				Example string `json:"example"`
			} `json:"errors"`
		}
		if err := json.Unmarshal(body, &got); err != nil || len(got.Errors) != 1 {
			t.Fatalf("%q: no report: %v %s", q, err, body)
		}

		return got.Errors[0].Message, got.Errors[0].Example
	}

	for _, c := range []struct {
		q       string
		private []string
	}{
		{"my.wins>secretword", []string{"secretword"}},
		{`my.wins>"sec ret"`, []string{"sec ret"}},
		{`my.wins>se"cr"et`, []string{"secret", "cr"}},
		{`my.wins>x"y z"`, []string{"xy z", "y z"}},
		{`my.wins<"a"b`, []string{"ab"}},
		{`my.wins>a\b`, []string{"a\\b", "a\\\\b"}},
		{"my.wins>sec\u200dret", []string{"sec", "ret"}},
		{"my.wins>3x tag:a", []string{"3x"}},
	} {
		msg, ex := report(c.q)

		for _, v := range c.private {
			if strings.Contains(msg, v) || strings.Contains(ex, v) {
				t.Errorf("%q: the report has the private value %q: %q %q", c.q, v, msg, ex)
			}
		}
	}

	// An error outside the private term keeps its message, also when the
	// value of the term is short.
	msg, ex := report("tag:a house:dis")
	if !strings.HasPrefix(msg, "\"dis\" is not") {
		t.Errorf("the message of another term changed: %q", msg)
	}

	if strings.Contains(msg, "…") || ex != "tag:… house:dis" {
		t.Errorf("message %q example %q", msg, ex)
	}
}
