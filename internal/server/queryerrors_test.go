package server

import (
	"context"
	"encoding/json"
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
