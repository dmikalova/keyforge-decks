# keyforge-decks

The vocabulary of the deck search site. The card and deck vocabulary (card,
printing, set, deck, slot, snapshot) is in the keyforge-data CONTEXT.md and
ADR 0009. This file is a glossary only.

**Index**:
The in-memory deck catalog (`deckindex.Index`). The site loads one snapshot at
boot and never loads another while it runs.

**Snapshot**:
The index file in the private bucket. `manifest.json` names the current one.

**Delta**:
The `deck_delta` rows after the snapshot's cursor. The site applies them to
the index, so a new deck or a refreshed deck shows without a new snapshot.

**Apply**:
One read of the delta rows into the index. Only one apply runs at a time. A
request starts one when the last one is older than 30 seconds. The warming
ping (`/health`) and `/admin/apply-delta` always start one.

**Query**:
The text that describes a search. The query is the page state, and the URL
holds it (`?q=`). The sidebar controls write terms to the query.

**Sidebar**:
The query controls left of the results: the deck name, the sort, the sets,
the houses, the cards, the flags, and the number ranges. Each control writes
terms to the query, and the server renders the controls from the query.

**Facet value**:
One set, house, or flag in the sidebar, with its deck count. A click adds its
term or removes it. An Alt-click or a long press excludes it (`-set:WoE`).

**Preview**:
One deck in the results: the name, the set, the accolades, the cards of each
house, and the stats, as Decks of KeyForge shows a deck.

**Batch**:
The group of 12 deck previews that the server sends at one time. The list asks for the
next batch when the sentinel comes near the screen.

**Refresh**:
A request to the crawler to fetch a deck again, for its new accolades. The
queue accepts one refresh for each deck in 24 hours.

**Missing deck**:
A deck ID that the index does not have. The page asks the crawler for it and
shows the hourglass until the delta brings it.

**Hourglass**:
The waiting mark of an open request. It polls `/d/{id}/status` every 3
seconds, and stops after 15 minutes.

**Peek**:
The card image that shows on a hover over a card row, or on a tap on a phone.
