# Todo

The work plan for decks.keyforge.cards. The design is keyforge-data ADR 0009.
The done work is in the git history.

## Before the share-out

- Card name completions in the "Contains cards" box. The deck index has no
  exported list of card names. Add one in keyforge-data `deckindex` first.
- Completions in the query box, as in the card gallery. The completion
  script is in keyforge-gallery `search.js`. Move it to mklv-ui as a shared
  component, then use it here with the fields of the deck schema.

## Shared UI

- Make the deck link preview image with the shared preview generator.
- Add an `/admin` page for feedback, with the shared admin layout.

## Later

- Statistics per query (ADR 0009, statistics cache).
- A mage target that reads the search log lines into the benchmark list.
- User decks, after the login service is live (keyforge-data ADR 0009).
