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
holds it (`?q=`). The chips and the sort select write terms to the query.

**Chip**:
One facet value (a set or a house) with its deck count. A click adds its term
to the query, or removes the term.

**Batch**:
The group of 50 decks that the server sends at one time. The list asks for the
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
