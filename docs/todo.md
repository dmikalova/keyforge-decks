# Todo

The work plan for decks.keyforge.cards. The design is keyforge-data ADR 0009.
The done work is in the git history.

## Before the share-out

- Move to the shared header from keyforge-ui, after the gallery pilot. Remove
  the footer. Keep the header in place when the page scrolls.
- Review the search page, the deck page, and the missing deck page. Check the
  phone and desk layouts, in dark and light mode.
- Card name completions in the "Contains cards" box.
- Completions in the query box, as in the card gallery.
- Remove the crawl banner when the full crawl is done (`web.FeedDecks`).

## Shared UI

- Use the mklv-ui packages in place of the local copies: `static`, `robots`,
  `ratelimit`, `feedback`, and `icons`. The mklv-ui v0.7.0 migration notes
  give the steps for decks.
- Replace the hard-coded colors with theme roles, so light mode looks right.
- Make the deck link preview image with the shared preview generator.
- Add an `/admin` page for feedback, with the shared admin layout.

## Later

- Statistics per query (ADR 0009, statistics cache).
- A mage target that reads the search log lines into the benchmark list.
- User decks, after the login service is live (keyforge-data ADR 0009).
