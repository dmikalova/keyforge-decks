# Location is plain text (T-294)

Design note. It replaces the first design of T-66 and T-68, which derived the
Location from the copies and kept the taken slots on the site. The extension and
its layout editor are not part of this repo.

## The model

The Location of a deck is an ordinary **text** that the person owns, like any
detail: one value, editable on the deck page, searchable. **Nothing on the site
knows the slot mechanism.** In the Amasser the slot mechanism is only a way to
generate the text automatically; the extension **writes** the text, and the text
is the only truth. Archivist data is imported as text the same way.

- Key `location`: the main text, labeled with the Location name of the person.
- Key `location_clone_N` (N from 1): the text of a clone, labeled
  `<label> (clone N)`. It shows on the deck page and the tile only while it has a
  text. The keys stay reserved (`ErrFieldLocation`).
- The value is one line of at most `MaxFieldText` characters. An empty text
  removes the value (there is no "empty value" row).
- Stored in `location_texts` (user, deck, field key, text), the table of the
  first design, with the field key now `location` or `location_clone_N` and the
  text the value. The column `base` is no longer used (written as ""). A detail
  that the person named `location` before keeps that key and its own values, as
  before.
- `my.location` and `my.location_clone_N` search the text as any text detail:
  `=` the text, `:` the start of the text, empty = any text, `!=` the complement
  of `=`. `my.location` also finds a deck by the text of a clone, as before.
  `my.location.status` still reads the status of a copy. There are no status
  chips.

**Clone key.** A clone is keyed by its **ordinal**, stored on the copy
(`deck_copies.clone_n`) and in the key of the text. The first write of a clone
copy takes the smallest ordinal of the deck that no other clone copy holds and
no text occupies. An ordinal never moves: deleting a clone leaves a gap and the
other fields keep their keys, so a text never attaches to another clone. (The
first design numbered clones by age and keyed texts by copy ID; the number
changes when a clone goes.) The import names a clone by its ordinal.

**What the copy routes do.** The site does not derive the text from copies; the
copy write passes on what the extension says:

- `PUT /api/amasser/copies/{copyId}` with a slot writes the slot as the text of
  the deck: a clone to its clone key (the last write wins). A main copy is one
  of the places of the deck, so `location` is the slots of **all** the main copies
  of the deck, in slot order, joined by ", " (over 32 characters only whole
  slots stay, and the slot being saved comes first, so a new copy is never the
  one left out): C1 and then C2 on two copies gives "C1, C2", and the extension
  still sees C1 as taken. When a main copy changes or clears its slot, is
  deleted, or moves to another deck, the text is rebuilt from the slots that
  remain **only while it is still what the slots gave** (a hand-typed text
  stays as it was). A clone text goes only if it still equals the slot of the
  copy. A copy past `MaxLocationTexts` saves without a text.
- `PUT /api/amasser/locations` (the import) sets texts of decks that the person
  has claimed (a mark) and that the index knows. It answers `{"results": [{"deckId",
  "result"}]}`:`ok`(written, or cleared by an empty text; the same text again is`ok`),
  `unknown` (the deck is not in the index yet, or the person has not claimed it:
  nothing is written and no write is made), or `invalid` (also a new text past
  `MaxLocationTexts`: the other items of the request still write). At most 200
  items. The extension polls this route until a deck is loaded, so it has its
  own limit per person (600 a minute, burst 200). A request that writes also
  takes one token of the write limit (`429` when there is none, nothing written);
  a request of unknown decks takes none.
  `POST /api/amasser/mine` queues the claimed decks that the index lacks (priority
  missing, 100 a person an hour, a queue error is only logged), so `unknown`
  turns to `ok` once the deck is loaded, with nothing else from the extension.
- `GET /api/amasser/locations?after=<deck ID>&limit=<n>` pages the texts (at most
  500 decks a page, `next` is the last deck ID or null), so the extension
  computes the taken slots from the text with its layout.

A manual edit and the extension write the same value: the later write wins.
There is no base or override rule.

## What happens to the deployed pieces

- `location_texts`: kept as the value store; rows migrated (below).
- `deck_copies.clone_n`: new nullable column. `accounts.locations_plain`: new
  boolean, default false, the migration marker.
- The derived `Locations` and `SetLocationText`, and the manual/base rules: gone.
  `Locations` and `SetLocationText` read and write the text.
- `deck_copies.box`, `deck_copies.pos` and `taken_ranges`: **deprecated**, no
  longer written or read. They are not dropped: the deploy guard refuses a
  destructive plan. Drop them in a later release.
- `GET /api/amasser/taken` and `POST /api/amasser/taken/rebuild`: **deprecated**.
  They answer `{"boxes": {}}` and write nothing. Remove them after one release.
- `box` and `pos` in the copy `PUT`: accepted and ignored (still both or none).
  The copy `GET` and the export no longer return them.

**Hazard.** An extension that still reads `GET /api/amasser/taken` sees no
taken slot now, and may hand out a slot that is in use. The extension release
must read `GET /api/amasser/locations` instead, before the routes are removed.

## Migration (keeps every value)

A schema change cannot move data, so the data moves lazily, once for each
person, in one transaction under the row lock of the person, the first time a
location read or write runs for them (`accounts.locations_plain` is false). It
computes what the person **sees today** and stores it as plain text:

1. for each deck with copies: the slots of the copies that are not clones, in
   slot order, joined by ", ", become `location`; each clone with a slot gets an
   ordinal (age, then copy ID: the number on the page today) stored in
   `clone_n`, and its slot becomes `location_clone_N`;
2. a typed text replaces the derived text where it wins today (its base still
   equals the **full** joined text of the slots, before any cut); a typed text
   for a deck without copies stays;
3. the old rows of the person are replaced and the flag is set.

Legacy data never fails a request. Three things are not kept, and the
migration logs their count: a typed text that a new slot already overrode (not
shown today); the slots of a joined text with no typed text over it that do not
fit 32 characters (only whole slots stay); and the clone copies past
`MaxClones` of a deck (no text, `clone_n` stays NULL; they still save and delete).
A new account starts with the flag true, and `Delete` clears the cache of the
process, so a person who comes back is not migrated again over their edits.
Rows that an instance of the first design writes during a rollout (keyed by a
copy ID) are not read and do not count toward `MaxLocationTexts`.

**Search.** `my.location=C2` matches a text "C1, C2": each ", " part of a text
matches by itself, and so does any run of consecutive parts (a slot can have a
", " in it, so `my.location="Box 1, row 2"` finds "Box 1, row 2, C3"; it also
finds the texts of two copies at "Box 1" and "row 2"). `:` is the start of a
place or of a run. A rollback to the release of the
first design would misread the new rows (it expects copy IDs in `field`), so do
not roll back past this release.

**Runbook: a destructive schema plan.** The deploy guard refuses a plan that
drops a table, a schema or a column, so it stops the whole deploy, also the
additive changes in the same plan. Run `mage db:diff`, apply the plan by hand
with `mage db:apply`, and start the workflow again. The plan of this release is
additive.
