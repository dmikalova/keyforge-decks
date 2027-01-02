# Master Vault casual record and notes sync (T-322)

Design note. The Amasser extension syncs the casual wins and losses and the note
of each deck between Master Vault (MV) and kf.c, two ways, with a conflict
setting. The extension talks to MV (it has the MV token); this repo keeps the
data and **decides**, so the extension only sends what MV has and does what the
answer says.

## What exists today

- **Notes:** `notes` (user, deck, body, `updated_at`), one note per deck, plain
  text up to `MaxNote` (5000). `GET /api/amasser/notes` and `POST
  /api/amasser/notes` ({decks: [{id, note, tags}]}, at most 200) read and set the
  note **and all the tags**, last write wins, no conflict rule, no time. The
  deck page edits the same note.
- **Win rate:** only a switch (`view_prefs.record`, hidden by default) and a name
  (`record_label`, default "Win rate"). **There is no stored data and no view
  yet**: the eye shows nothing, and the key `win_rate` is reserved. A person can
  make their own number details (wins, losses); they are not read.
- **Decks of KeyForge (DoK):** the repo only has a link (`DecksOfKeyForgeURL`).
  **There is no DoK code and no DoK credential on the site.** The note and tag
  sync between DoK and kf.c exists, **in the extension** (repo keyforge-amasser).
  See "DoK".

## Facts of MV that the design uses

- A deck of MV has `casual_wins` and `casual_losses` (absolute numbers) and
  `notes` (an array; one note per deck in practice: `{id, text,
  created_timestamp}`).`wins`and`losses` are organized play and are ignored.
  No total, no rate, and **no time for the scores**: the site cannot tell which
  side is newer, so the conflict setting does not use time.
- **The scores ride the list that the extension already reads.** The list
  normalizer of the MV site reads `casual_wins` and `casual_losses` of each item,
  so the scores cost no extra MV call. **The live list shape is still not
  confirmed by a capture**, so the extension must tolerate a missing field, and
  sends only the decks where it has both numbers.
- **The notes need one MV call for each deck.** The list normalizer does not pass
  the notes. They come only from the single-deck call `GET
  /api/decks/v2/<uuid>/?links=cards,notes,accolades`, as`_linked.notes`, elements
  `{id, text, created_timestamp}` (one note per deck). So the note sync is
  **opt-in** (`syncNotes`, off by default), and the site does not ask for notes
  that a person did not choose to sync.
- MV writes (extension only): `POST /api/users/v2/<user>/decks/<deck>/casual_scores/`
  {wins, losses}; notes `POST .../notes/` {text}, `PUT .../notes/<id>/`, `DELETE
  .../notes/<id>/`.

## The record on kf.c

`deck_records` (user, deck, wins, losses, source, updated_at), one row for each
deck with a record. Only casual wins and losses are stored. The total is
wins + losses and the rate is computed when shown; neither is stored. **0 wins
and 0 losses is no record** (no row), on both sides: MV says 0/0 for a deck
that was never played.

`source` tags where the numbers came from: `mv` now, `site` for numbers typed on
kf.c later. A KFO or TCO rate is a different kind of number and gets its own
source-tagged table then; it never goes into this row.

A record is for a deck that the person claimed (a mark), like the Location text.
A person has at most `MaxMine` records. Wins and losses are whole numbers from 0
to 1,000,000.

## The sync settings

`sync_settings` (user, conflict_mode, sync_notes) is written by the extension
(its settings on the Amasser sync page of keyforge.cards, next to the DoK ones) and **returned to the extension** by `GET
/api/amasser/sync` and in each answer of the scores route. The settings blob of
the extension stays its own and the site does not read it. The object is:

```json
{"conflictMode": "keep", "syncNotes": false}
```

**`conflictMode`** is one value for the scores and the notes:

- `mv`: MV is authoritative. What MV has replaces kf.c, also a 0/0 and an
  empty note.
- `kfc`: kf.c is authoritative. What kf.c has is written to MV (the extension
  does it). MV fills kf.c only where kf.c has nothing.
- `keep`: **no overwrites, fill blanks only.** A side that has nothing gets the
  value of the other; two different values stay as they are and the answer says
  so (`kept`).

**The default is `keep`** (decided): no sync can destroy a value, and a conflict
shows up as a count to resolve. The cost is that a change after the first fill
does not flow by itself: the person moves to `mv` or `kfc` to force one side. A
three-way merge (keep the value of the last sync to tell which side changed) would
flow changes without a setting, but it needs a base per deck and has the same
blind spot where both sides changed. It is not in this design; the setting is
stored as text, so a fourth value (`newest`) can come later.

**`syncNotes`** is **off by default**. Off: the extension makes no note call to MV
and sends no note (the notes route refuses one, slice 2). On: it reads the note
of each deck with the single-deck call and syncs it by `conflictMode`. It is a
separate switch because it costs one MV call for each deck.

## Routes for the extension

All use the extension token, no CORS, and the limits below. A batch is at most
200 items and 64 KiB for the scores.

### `GET /api/amasser/sync` and `PUT /api/amasser/sync`

`{"conflictMode": "keep", "syncNotes": false}`. `PUT` takes the same object; a key
that is missing stays as it is; a `conflictMode` that is not `mv`, `kfc` or `keep`,
or a `syncNotes` that is not true or false, is a 400. `204`. The extension reads it
at the start of each sync and before it reads any note.

### `PUT /api/amasser/scores`

Request: `{"items": [{"deckId", "source": "mv", "wins", "losses"}]}`. `source`
is `mv` (the only one for now); wins and losses are what MV says
(`casual_wins`, `casual_losses`). An item that the extension cannot read (a
missing field) is **not sent**.

Answer: `{"mode": "keep", "results": [{"deckId", "result", "wins", "losses"}]}` in
the order of the request. `wins` and `losses` are the numbers of kf.c after the
request, and are only there for `push` and `kept`.

- `ok`: kf.c took the numbers of MV (new, or `mv` mode). Nothing to do.
- `same`: Both sides have the same numbers. Nothing to do.
- `push`: kf.c wins (`kfc` mode, or `keep` with a blank MV): **write `wins` and `losses` to MV** (`casual_scores`).
- `kept`: `keep` mode and two different numbers: nothing changed. Show a conflict, or change the setting.
- `unknown`: The deck is not claimed by this person: nothing is written. Claim it with `POST /api/amasser/mine` first (it also queues the deck for loading).
- `invalid`: A bad deck ID, source or number: nothing is written.

Decision for one item, with `kf` the numbers of kf.c (0/0 without a row) and `mv`
the numbers sent:

1. `kf == mv`: `same`.
2. `kf` is 0/0: kf.c takes `mv`: `ok`.
3. `mv` is 0/0: mode `mv` clears the row (`ok`); `kfc` and `keep` answer `push`.
4. both have numbers and differ: `mv` overwrites (`ok`); `kfc` answers `push`;
   `keep` answers `kept`.

A request where nothing is written takes no write lock and costs no token of the
write limit; a request that writes takes one. The route has its own limit per
person (600 a minute, burst 200) like `PUT /api/amasser/locations`, because the
extension sends all its decks on each sync. It answers 429 with `Retry-After`.

### `GET /api/amasser/scores?after=<deck ID>&limit=<n>`

`{"items": [{"deckId", "wins", "losses", "total", "source"}], "next": "<deck ID>" | null}`,
in deck ID order, at most 500 decks. The extension reads it to find the records
that MV lacks (it did not list them, or MV has 0/0) and writes those to MV in the
modes `kfc` and `keep`.

### `PUT /api/amasser/notes/mv` (slice 2)

Same shape as the scores, for the note of each deck that the extension read with
the single-deck call. Request: `{"items": [{"deckId", "note"}]}`, at most 200;
`note` is the text of the MV note, and **an empty text is a deck that the
extension read and that has no note** (send nothing for a deck that it did not
read). Answer: `{"mode", "results": [{"deckId", "result", "note"?}]}` in the
order of the request, with the results of the scores (`ok`, `same`, `push`, `kept`,
`unknown`, `invalid`). For `push` and `kept`, `note` is the note of kf.c: on `push`
the extension writes it to MV (`POST .../notes/` {text} if MV has no note, `PUT
.../notes/<id>/`if it has one), and a`push` of an empty note cannot happen.
A mode `mv` with an empty MV note clears the note of kf.c (`ok`).

- **`403 notes_off`** while `syncNotes` is false: nothing is read or written, so
  a buggy or old extension cannot fill the notes of a person who did not opt in.
- A note is trimmed and has at most 5,000 characters (`MaxNote`); a longer note
  is `invalid` (never cut). MV has one note a deck; if it has more, the extension
  sends the newest and does not delete the others.
- The same rules and limits as the scores: the decision table, `unknown` for an
  unclaimed deck, the limit of the poll (600 a minute) and one token of the
  write limit for a request that writes (429 without one).
- **The tags are not touched.** `POST /api/amasser/notes` (note and all the
  tags) stays for the DoK sync and for old extensions.

## DoK

**Finding.** kf.c does not push anything to DoK, and the site has no DoK token.
The DoK sync of the notes and the tags is **extension-side** (keyforge-amasser,
`notesSync` in `src/sync.ts`). It uses the DoK sign-in token that the extension
takes from the DoK page (`content-dok.ts`) and the kf.c token of the extension.
Each run it reads the notes of DoK, reads the notes of kf.c with `GET
/api/amasser/notes`, merges them for the decks that are on both sites (a base of
the last sync, and the setting `notes.winner`: `none`, `dok` or `kfc`, for a
conflict), writes the change to DoK with the DoK token and the change to kf.c
with `POST /api/amasser/notes` (200 decks at most). Its own setting for it is
`notes.sync` (and `notes.tags`), off by default.

**So MV notes go to DoK through the note of kf.c, with no new credential flow.**
The route above stores the MV note as the note of kf.c; the existing sync
sees it as a change on the kf.c side and copies it to DoK. The server stores and
does nothing else. What the extension needs:

1. Run the MV note sync (this route) **before** the DoK notes sync of the same
   run, so an MV note reaches DoK in that run. Otherwise it waits for the next
   notes period (one hour).
2. The two switches are separate and both needed: `syncNotes` (here, MV and
   kf.c) and `notes.sync` (the extension, DoK and kf.c). With only the first on,
   MV notes stay on kf.c; with only the second, DoK and kf.c sync as today.
3. A note that MV gave kf.c is an edit of kf.c for the DoK base. If the same note
   also changed on DoK since the last sync, that is a conflict of DoK and
   kf.c, and the extension's `notes.winner` decides it, not `conflictMode`.
   `conflictMode` only decides between MV and kf.c.
4. The extension never gets a DoK token from the site, and the site never gets
   one from the extension.

## Claimed by another user

A mark is for the person and the deck: two people can claim the same deck. The
claim route does not check that the deck is in the collection of the person; it
marks each valid deck ID. So a deck that MV shows in the collection of the user,
and that another person claimed too, is marked as mine for each of them, and the
Location text, the record and the note are of each person. Tests cover this.

## Slices

1. This note, the record store (memory and Postgres), `GET/PUT
   /api/amasser/sync`,`PUT/GET /api/amasser/scores`, the export, tests.
2. Notes: `PUT /api/amasser/notes/mv` with the opt-in, and the DoK finding
   (the existing extension sync carries the note on).
3. A read-only line of the record under the eye of the win rate. The settings
   (`conflictMode` and the notes switch) are not in the dialog of the deck page: the
   extension writes them from the Amasser sync page of keyforge.cards. Typing a record by
   hand is a later item, so `kfc` mode only has data that came from MV until then.

## Schema

Additive: two tables, `deck_records` and `sync_settings`. Nothing is dropped. Slice 2
changes no table: the MV note is the row of `notes`.
