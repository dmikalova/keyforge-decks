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
ping (`/health`) and `/admin/apply-delta` always start one. The rows go
into the index in small batches, and only while a request is open. Searches run
between the batches. Cloud Run stops the CPU after the last response, and an
apply that stops in a batch keeps the index locked.

**Registration date**:
The time that a person registered the deck in Master Vault, from keyforge-data
ADR 0017 (`deckindex.View.Registered`, the `registered` field and
`sort:registered`). It is an estimate, and the site does not mark it as one.
The pages show the hour only, as `2026-12-31 14h` (24-hour clock, the default) or
`2026-12-31 2pm` (12-hour clock), in the time zone of the person. The Display menu
sets the clock (12h or 24h) and the zone (local or UTC, which adds `UTC`). In a zone
with a half-hour or 45-minute offset the stamp shows the local hour that the time
falls in (the floor). The page without a script shows the 24-hour UTC form. The hover
text has the full UTC time and "Updated <date>", the date of the newest data.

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
The card view next to a card row on a hover or a keyboard focus: the image,
the house, the type, the rarity, the stats, the traits, the notes and the
text.

**Card view**:
The view of one card copy in a dialog. A click or a tap on a card row of a
deck page opens it. It has the facts and the text of the card, and the
link to the gallery. The gallery shows the sets, the packets and the
related cards.

**Slug**:
The deck name in the deck path, after the ID (`/d/{id}/master-teller-mackinnon`).
It is for people. The ID is the key.

**Packet**:
A themed group of cards that the Menagerie set adds to a deck. The packet
model of the card dataset finds the packets of a deck. A packet of a model
with a low confidence, or of a model of one card, is "likely".

**Mine**:
A mark of a person on a deck: the person says that the deck is theirs. The
site does not check it. `is:mine` finds the decks with the mark of the
person who searches.

**Claimed deck**:
A deck with the mark of a person. A person who shares shows their claimed
decks to others.

**Tag**:
A private word of a person on a deck, shown in the case that the person typed
last (a space inside becomes a dash). Two tags that differ only by case are
one tag. `tag:<tag>` finds the decks with it, in any case. Only the person
sees it.

**Location**:
A text of the deck that the person owns, with the name that they gave it (Location
by default): one line, edited on the deck page, searched as `my.location`. The
extension writes it, as a label that its slot mechanism made, such as C123; the
site does not know the slots. Each clone has its own text, "Location (clone 1)",
keyed by an ordinal that does not change. See docs/plans/location-and-taken-slots.md.

**Taken slots** (deprecated):
The first design kept the taken positions of a box on the site. The extension now
computes them from the Location texts, and `GET /api/amasser/taken` answers an
empty list until it is removed.

**Casual record**:
The casual wins and losses of a person on a deck (`deck_records`), synced with Master
Vault by the extension. 0 and 0 is no record; the total and the rate are computed.
The source of the numbers (`mv`, later `site`) is stored with them. The **conflict
mode** (`mv`, `kfc` or `keep`) says what happens when the two sides differ; the default
`keep` fills blanks only. **Sync MV notes** is a separate switch, off by default. See
docs/plans/mv-record-sync.md.

**Note**:
A private text of a person on a deck. `note:<text>` finds the decks with the
text in it. Only the person sees it.

**Sharing**:
The setting of a person that shows their claimed decks to others: on the
profile page, in the owner badge and with `user:<user name>`. It is off by
default, and it never shows the notes or the tags. It needs a user name.

**User name**:
The unique name of a person on the login service. The site keeps the newest
user name of each person, for the profile URL and the `user:` term.

**Owner badge**:
The "Owned by" line of a deck page: the people who claimed the deck and
share.

**Profile page**:
The public page of the claimed decks of a person who shares
(`/u/<user name>`). An old `/u/<user ID>` link moves to it.
