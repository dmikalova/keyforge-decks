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
  **There is no DoK note code and no DoK credential on the site.** See "DoK".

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

`sync_settings` (user, conflict_mode, sync_notes) is read and written on kf.c
(slice 3 adds the dialog) and **returned to the extension** by `GET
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

### Notes (slice 2)

The note route gets the same shape as the scores: items `{deckId, note}` with
`conflictMode` applied on the site, and the results `ok`, `same`, `push`, `kept`,
`unknown`, `invalid`. It answers 403 `notes_off` while `syncNotes` is false, so no
extension can fill the notes of a person who did not opt in. The existing `POST /api/amasser/notes` keeps working for
old extensions (it also carries the tags, which MV has no place for).

## DoK

The site has no DoK credentials and no code that writes to DoK, so a sync **to
DoK cannot run on the server**. Two ways, to decide before slice 2:

1. The extension writes to DoK with the DoK token of the person (as it does for
   MV). The site stays the hub: the note of kf.c is the source, and the
   extension pushes it. Nothing new on the server.
2. The server calls DoK. It needs the DoK token of each person stored on the
   site. Not recommended.

Slice 2 assumes (1) and stores nothing about DoK, unless told otherwise.

## Claimed by another user

A mark is for the person and the deck: two people can claim the same deck. The
claim route does not check that the deck is in the collection of the person; it
marks each valid deck ID. So a deck that MV shows in the collection of the user,
and that another person claimed too, is marked as mine for each of them, and the
Location text, the record and the note are of each person. Tests cover this.

## Slices

1. This note, the record store (memory and Postgres), `GET/PUT
   /api/amasser/sync`,`PUT/GET /api/amasser/scores`, the export, tests.
2. Notes with the setting, the DoK decision.
3. The settings dialog on kf.c, and the view of the record (the eye of the win
   rate shows nothing today, and nothing on kf.c can type a record yet, so `kfc`
   mode only has data that came from MV until then).

## Schema

Additive: two tables, `deck_records` and `sync_settings`. Nothing is dropped.
