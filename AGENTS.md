# keyforge-decks

Conventions for this repository. The vocabulary is in [CONTEXT.md](CONTEXT.md).
The design is keyforge-data ADR 0009. The open work is in Notion, on the
"Projects / KeyForge" page. Record new open work there, not in a file in this
repository.

## Validation

Run `mage ci:fix && mage ci:check` before you call work done. It must print
`ALL GREEN`. The build step also fails if a `.templ` file changed without
`mage templ`.

Run `mage ui:check` before you push a change to a page, the CSS, or
`decks.js`. It starts the site with the fixture index and a refresh queue in
memory, and checks the pages in headless Chrome at a desk width and a phone
width. It needs Chrome, so it is not part of `ci:check`. Look at the
screenshots in `tmp/ui`.

A local `mage ui:check` sends no request to a live site. Chrome sends each
request to a keyforge.cards host to the guard in `uicheck/liveguard.go`. The
guard answers a stub URL, such as `/api/view` of login, and blocks every
other live request. A blocked request fails the check. A signed-out page
sends no request to `/api/me` of login, and the check fails if it does. Add a
stub in `accountStubs` for a new live URL of a page.

## Package layout

| Path                 | Role                                                           |
| -------------------- | -------------------------------------------------------------- |
| `cmd/keyforge-decks` | The entrypoint: the site, or the render service (MODE=render)  |
| `internal/catalog`   | The index loader and the delta apply (single flight)           |
| `internal/cards`     | The card dataset: the Menagerie packets and the related cards  |
| `internal/config`    | Reading `/secrets/config.json` and the environment             |
| `internal/refresh`   | The refresh queue interface, and a queue in memory             |
| `internal/tracking`  | The deck data of each person: marks, notes, tags, sharing      |
| `internal/fixture`   | The 2,000-deck index for tests and local work                  |
| `internal/server`    | The routes, the search slots, the query edits                  |
| `internal/web`       | templ pages, view models, the site frame, the static files     |
| `uicheck`            | The browser checks of `mage ui:check` (its own Go module)      |

## Rules

- **Use a new browser feature as an enhancement.** A Baseline Newly available
  feature is allowed if the page still works without it. Do not add a
  polyfill. Do not use a feature that only one browser engine has.
- **The query is the state.** Every search page state is in `?q=`. The sidebar
  controls write terms and read them back. Do not add page state that the URL does
  not hold.
- **The query language is in keyforge-data.** Change the deck fields in
  `deckindex` and the grammar in `query`.
- **The site never calls Master Vault.** A missing deck or a refresh goes to
  the `deck_refresh` queue, and the crawler on den fetches it.
- **No JSON API.** Pages and Datastar event streams only (project-standards
  ADR 0009). `/health` and `/admin/apply-delta` answer in plain text. The note box of a deck
  page posts its text as text/plain to `/d/{id}/note`, and gets a 204 or a
  short text to show, never the note. There are four exceptions. The account page of keyforge.cards reads and sets the
  sharing setting at `/api/sharing`, with CORS for that origin only. The
  login service calls `/internal/users/{id}` to export and delete the deck
  data of a person (login ADR 0004). The Amasser extension syncs the deck
  data of the person at `/api/amasser/*` (`amasser.go`), with a login
  access token in the `Authorization` header and no CORS.
  The scan queue of the extension (keyforge-amasser ADR 0001 and 0002) uses
  two more groups there (`amasser_copies.go`). `GET /api/amasser/copies` and
  `PUT` and `DELETE /api/amasser/copies/{copyID}` keep the copies of a person
  (a slot in a box, a status, a clone flag, the hash of the scan code and the
  history) in `deck_copies` and `deck_copy_history`. `GET /api/amasser/copies?after=<copyID>&limit=<n>`
  answers a page of at most 500 copies and `next` (the copy ID for `after`, or
  null), with a read limit for each person. A write keeps the newest 50 history
  rows of a copy. Copy IDs and deck IDs are in lower case. `GET
  /api/amasser/hashes/{hash}` answers from the copies of the caller only: the
  deck of the copy with that hash, or 404. There is no hash table shared by
  all people. The site never gets a scan code, and the code cannot be made
  from the hash. Only the person reads the copies, they are in the data
  export and go with the account. The Location of a deck is a plain text
  (T-294, docs/plans/location-and-taken-slots.md): `location_texts` keeps one line
  for the key `location` and one for each clone, `location_clone_N` (N is the
  ordinal in `deck_copies.clone_n`, and it never moves). The site knows nothing of
  the slot mechanism: the extension writes the text. A copy `PUT` with a new slot
  writes it as the text of the deck (`tracking.moveCopyText`; a copy saved as it
  was writes nothing, so an edited text stays), and a cleared slot or a delete
  removes the text only if it still equals the slot. The main text is the slots of
  all the main copies of the deck joined by ", " (`deriveMain`): a copy that leaves
  takes only its slot out, and only while the text is made only of the slots that were
  there (`madeOf`); over 32 characters the slot being saved comes first. `PUT /api/amasser/locations`
  takes `{"items": [{"deckId", "location", "clone"?}]}` (at most 200) for the import,
  writes the decks that the person has claimed, and answers `{"results": [{"deckId",
  "result"}]}`with`ok` (written, or cleared by an empty text; the same text again is
  `ok`), `unknown` (not in the index yet, or not claimed by the person: nothing is
  written, and no write lock is taken, so the extension can poll) or `invalid`, with its
  own limit per person (`allowLocate`); a request that writes also takes a token of the
  write limit (the `gate` of `WriteLocations`, `429` without one), and a new text past
  `MaxLocationTexts` is `invalid` for that item while the rest write; `GET /api/amasser/locations?after=&limit=`
  pages the texts (`{"items": [{"deckId", "location", "clones": [{"clone", "location"}]}],
  "next"}`), so the extension computes the taken slots from the text. The data of the
  first design moves to plain text once for each person (`ensureLocations`, the flag
  `accounts.locations_plain`). The search reads `my.location=B215`, `my.location:B2` and
  `my.location_clone_1:D` (`tracking.MatchLocationTexts`: each ", " part of a text
  matches, and so does a run of parts (a slot can have ", " in it), `my.location=C2` finds "C1, C2"; `my.location` also matches the clones); a detail that the person named `location` first keeps that key. Deprecated,
  kept for one release: the `box` and `pos` of a copy `PUT` are ignored, and `GET
  /api/amasser/taken`and`POST .../taken/rebuild`answer`{"boxes": {}}` and write
  nothing (the columns `box`, `pos` and the table `taken_ranges` stay, unused).
  The KF Cards Discord bot reads `GET /api/search?q=&limit=` (at most 25
  decks, through `Server.searchWith` with no user) and `GET /api/complete`
  (the fields of the query language) in `api.go`. These are anonymous and
  read-only.
- **Only the login service calls `/internal/`.** Each call has a Google ID
  token of a service account in `ACCOUNT_DATA_CALLERS`, for the audience
  `https://decks.keyforge.cards` (`login/idtoken`). No token or a bad token
  gets a 401. Another account gets a 403. Put each new `/internal/` route
  behind `loginOnly`.
- **The database is optional.** A database error is logged and never stops
  the site. The snapshot still serves.
- **Every search goes through `Server.search`.** It holds a slot of the
  semaphore (GOMAXPROCS slots), applies the 30 second timeout, and writes the
  one log line. The index stops a query when its context ends, so the slot
  comes back soon after. Cloud Run does not end a request that the browser
  stops, so a search bar search sends the page ID signal (`web.PageSignal`).
  A newer search with the same page ID stops the older one (`replace.go`).
- **Every HTML page has a canonical link.** Make it with `web.Canonical`. The
  URL is `web.Origin`, the path as routed, and only the `q` param. The helper
  drops all other params (`utm_*`, `fbclid`, `theme`). Do not use the request
  host. A deck page is its own canonical. A search page keeps its noindex. A
  404 page has no canonical. `og:url` has the same value.
- **A query page needs the script cookie.** The `gate` package of mklv-ui
  answers `/?q=` and a deck page with `?q=` with a small page that sets the
  `mk_js` cookie and loads the URL again, because a crawler with thousands of
  IPs used all the CPU. `gateLevel` in `gate.go` picks the routes. A signed-in
  person, a link preview bot and every other route pass. Do not put a route
  that a server or a bot reads behind it. The Cloudflare rule in the
  infrastructure repository repeats `gateLevel` and the cookie name.
- **The deck path is the ID and the slug.** `web.DeckURL(id, name)` gives
  `/d/{id}/{slug}`, and every link to a deck uses it. The ID is the key, and
  `web.Slug` makes the slug from the name. A path without the slug, with
  another slug or with the ID in another form moves to the deck path with a
  1. A name without a Latin letter or a digit has no slug: its path is
  `/d/{id}`. A deck that the index does not have stays at `/d/{id}`. The
  poll `/d/{id}/status` always has `since`; without it, the path is the deck
  page of the slug `status`.
- **The card views of a deck page are the keyforge-ui card view.**
  `AddCardViews` makes a `cardview.Card` of each card copy, with the
  printing, the house and the marks of the deck, in a `peek.Template`, with
  `Options.HideSets`. The view has no set list, no Menagerie
  packets and no related cards: the gallery shows them. A deck preview
  of the search page loads the same view from `/d/{id}/card/{view}`
  (`AddCardViewURLs`), and a click on a row opens it in the dialog.
- **The card dataset is optional.** `cards.Source` reads `DATASET_URL` for
  the card fields that the index leaves out. The index snapshot has the
  Menagerie packets of the decks, and a newer dataset replaces them.
- **The browse pages are the pages for search engines.** `/house/{house}`,
  `/set/{set}` and `/set/{set}/house/{house}` show the results of their
  query (`house:brobnar`). Each one has its own title, a visible h1, a count
  line, and its own canonical, and no noindex. The slugs are the dataset
  slugs (`staralliance`, `windsofexchange`). Another form of a slug (`WoE`,
  `Star-Alliance`) moves to the slug with a 301. The search page of a
  browse query (`/?q=set:woe`) moves to the browse page with a 301. The
  server sends a 404 for a slug without decks. A sidebar value or a deck
  page links to a browse page when one matches its query.
- **A thin page is not for an index.** A page of a house in a set with
  `thinDecks` (100) decks or fewer serves with a noindex and keeps its
  canonical, as a search page does. The sitemap leaves it out, and the
  sidebar links to its search page with a lazy link.
- **No link in the HTML goes to a combination of filters.** Crawlers skip
  robots.txt and nofollow, and walk each combination. Use `lazylink` of
  mklv-ui for a link that adds a term to the query, and for a deck link with
  `?q=`. Its href shows when the reader points at it, so a middle click and a
  Cmd-click open a new tab. A link to a search of one term can have an href.
- **The sitemap has `/`, `/syntax` and the browse pages that are not thin
  only.** Do not add the deck pages. Do not add a `lastmod`, because the pages have no content
  date. robots.txt is the mklv-ui policy with the `Sitemap:` line.
- **The frame and the themes come from keyforge-ui and mklv-ui.** Do not
  add a header, a footer, a dialog, a theme file or a local copy of a
  shared package here. `web.Site` gets them from `kfui.NewSite`. Change the
  house themes and the texts in keyforge-ui, and the components and the
  middleware in mklv-ui.
- **Each page has one h1.** The search page has a hidden h1 with the page
  title. The deck name is the h1 of a deck page. A deck page has its own
  title: the deck name only. It has no description, so a link preview
  shows the name and the deck list image only. It has `og:type` `article`
  and the breadcrumbs. Every page has the WebSite JSON-LD.
- **A card link opens a card view.** Each card row has a link name
  (`CardRow.Link`, the slug of the title). The open view is in the URL as
  `?card=<name>` (`data-mk-peek-link` of mklv-ui). A deck page with
  `?card=` previews that card in a link preview, with the title
  "Card · Deck", and keeps the deck page as its canonical. The preview of
  an enhanced copy is its overlay image, which the site draws at
  `/d/{id}/card/{view}/cardart-overlay.webp` (`internal/cardartoverlay`, a Go port of
  `cardart-overlay.js`). Change both when the compositor changes.
- **A tap target is 24px tall or more.** `mage ui:check` measures the links
  and buttons on the first screen of the search, deck and syntax pages.
- **Commit the generated templ code.** Run `mage templ` after you edit a
  `.templ` file.
- **The render service draws the deck list images.** It is the private
  Cloud Run service `keyforge-decks-render`. It runs the same image with
  `MODE=render` and loads no index (infrastructure ADR 0011). The site posts
  the `decklist.Deck` as JSON to `/render`, with an ID token from
  `idtoken.NewClient`. `RENDER_URL` comes from the infrastructure stack.
  Without `RENDER_URL`, as in local work and the tests, the site draws the
  images itself. The render service holds the draw slots (`renderSlots`).
  The site keeps the cache of the deck list images (`imageCacheBytes`).
  `/render` is not an API: only the site can call it.
- **The Decks tile of the landing page is a real deck list image.**
  `/random/decklist.webp?s=<seed>` redirects to the versioned deck list
  image of the deck of the seed. The site picks the deck, because the render
  service has no index. The redirect stays in the caches for an hour, and
  the image for a year. The site serves no tile picture and no mask.
- **The Discord webhook URL is a credential.** It never appears in a log or
  an error.
- **Keep the fixture small.** Rebuild it with the command in
  `internal/fixture/fixture.go` after a snapshot format change. Keep it under
  2 MB.
- **The deck data of a person stays out of memory and out of the caches.**
  The `keyforge_decks` schema holds the marks, the notes, the tags and the
  sharing setting (`internal/tracking`). The site reads them for each
  request. `is:mine` stays as typed (the My decks link and the Mine chip use it); only `user:me` becomes `user:<name>` for a sharer. A search with a user term (`is:mine`, `tag:`, `note:`) goes
  through `deckindex.SearchFor`, which keeps its results out of the shared
  caches. A page of a signed-in person has `Cache-Control: private,
  no-store`. The log lines and the query error reports drop the values of
  `tag:`, `note:` and the details (`my.<key>`, `redact`).
- **The pages call a custom field a detail.** "Field" is a term of the
  query language, so the pages and the messages say "detail", and its
  kinds are "Text" (the default) and "Numeric". The code, the routes and
  the store keep the name "field".
- **A detail has a name and a key.** The name is any one line of
  text. The key is `deckindex.FieldKey` of the name (lower case, `_` for
  each run of spaces and punctuation), and the search reads it as
  `my.<key>`. The store keeps the name in `label` and the key in `name`.
- **`!=` of a private term is the complement of `=`.** The index complements the
  answer of the store (`negate`), so the store answers a `!=` as it answers `=`
  (`fieldMatch`, `matchField`, `MatchLocationTexts`). A deck
  without a value or a copy matches `!=` too.
- **Notes, tags and details are private.** Only their owner sees them. The owner badge
  and the profile page (`/u/<user name>`) show the claimed decks of a person
  who turned the sharing on, never the notes or the tags. Sharing needs the
  user name of the login service. `user:<user name>` finds the claimed decks
  of a person who shares. The profile page is the search page of
  `user:<user name>`, and the search page of that query moves to it with a
  303 (the sharing can change). The owner badge and the page show the user
  name, which is the only name of a login account.
- **Each change of the deck data checks the session and the origin.** The
  routes are behind `client.CrossOrigin` and the session middleware of
  login/client, and the write limit of each person (`allow`). The store
  checks the sizes: `tracking.MaxNote` (and `CheckNote` strips a control character but a new line, a return and a tab, a NUL too, and never refuses a note for its characters), `MaxTagLen`, `MaxDeckTags`,
  `MaxTags`, `MaxMine`, `MaxFields`, `MaxFieldText`, `MaxCopies` and `MaxCopyHistory`.
- **A person puts their tags and details in their own order.** `list_orders`
  (`tracking.ListOrder`, `SetListOrder`) keeps the keys of each list, first to
  last, for the kinds `tag` and `field`. The grip of an item in the dialog
  moves it (a drag, or the arrow keys), and `decks.js` sends a `reorder`
  event that Datastar posts as `op=order&kind=&keys=` (keys one for each line)
  to `/d/{id}/manage`. Every place that shows the lists applies the order with
  `tracking.InOrder`; an item that is not in the list goes last. The order is
  a view setting, so it is not in the data export.
  The built-in Location field is in the list `field` under the key `location`
  (`orderFields`): the dialog has a row for it while the Location switch is on,
  the field of each clone follows it, and with no place in the order the
  location fields come first. A list saved while the field is hidden keeps its
  place (`setOrder`).
- **The deck page has built-in fields that the person can hide.** `view_prefs`
  (`tracking.ViewPrefs`) holds a switch for the Mine button and its icon, the
  notes, the tags and the details (shown by default), the wins, losses and
  rate, and the Location fields (hidden by default: a text box for the main
  copy and one for each clone, in the details), and the name of the Location
  field. The switches for Mine, tags, details and notes are in the Display dialog (the
  eye): view.js loads them from `GET /prefs` and posts `POST /prefs`, then
  reloads. The Notes settings dialog (the gear) has the sections Tags and
  Details (`op=locationlabel` of `/d/{id}/manage`). The list of details
  also has the built-in Location and Win rate as rows (`DetailRow`): the edit
  of Location sets its name, and an eye shows or hides a built-in row instead of
  a delete. The edit of a detail sets its name and kind (`op=editfield`,
  `SetFieldKind`: a text detail becomes numeric only if all its values are
  whole numbers). The win rate shows the casual record that Master Vault gave (`deck_records`) as a
  read-only line in the details (`ShowRecord`, `RecordView`): its eye shows it, and a
  deck without a record shows nothing. Nothing on the site types a record yet. The
  dialog has a section "Master Vault sync" (`op=syncmode`, `op=syncnotes`): an
  `mk-select` for the conflict setting with the words for each choice, and the
  switch of the MV notes. `Page` has `Records` and `Sync`, read in the batch of the page. A
  hidden field is not in the HTML of the deck page or of a tile. The note box
  binds in `decks.js` at load, so showing it again reloads the page.
- **The casual record syncs with Master Vault (T-322,
  docs/plans/mv-record-sync.md).** `deck_records` keeps the casual wins and losses of a
  deck that the person claimed (0/0 is no row, the total is computed, `source` is `mv`),
  `sync_settings` the sync settings that the extension reads (`conflictMode`: `mv`, `kfc` or
  `keep`, default `keep`, for the scores and the notes; `syncNotes`, default off: the MV
  notes cost one MV call for each deck). The site decides and the extension does what the answer says:
  `PUT /api/amasser/scores` (`planRecords`, `decideRecord`) answers `ok`, `same`, `push`
  (write the numbers to MV), `kept`, `unknown` or `invalid` for each item, with its own
  limit (`allowLocate`) and a token of the write limit only for a request that writes;
  `GET /api/amasser/scores` pages the records, `GET` and `PUT /api/amasser/sync` the
  setting. `PUT /api/amasser/notes/mv` (`planNotes`) syncs the MV note with the note of the
  site the same way (403 `notes_off` while `syncNotes` is off, tags untouched). The site has
  no DoK code or token: the extension syncs the note of the site with DoK (its `notesSync`,
  through `GET` and `POST /api/amasser/notes`), so an MV note reaches DoK through it.
- **A mark keeps its source.** The Mine button writes `site`. A sync from
  Master Vault (the Amasser extension) adds marks with the source `amasser`.
  It removes only marks with the source `amasser`, never a mark of the Mine
  button. One request of the extension is one write for the write limit.
  `POST /api/amasser/mine` also queues every deck that the index does not know
  (priority `PriorityMissing`, `load.go`): at most 100 a person in a UTC hour,
  past it the claim stands and the deck loads when someone opens it. A queue
  error is logged and never changes the claim.
- **The deck tracking is optional.** Without `DECKS_DATABASE_URL_TRANSACTION`
  it is off, and a deck page has no deck data part. `-memory-queue` keeps it
  in memory, and `-dev-sign-in` serves `/dev/sign-in`, for local work and
  `mage ui:check`. It is in a build with the tag `devsignin` only (`mage dev`,
  `mage ui:check`), from `login/client/clienttest`: the production binary has
  no flag and no route. `?as=user|other|admin|roles` picks the person.
- **The deck page has the deck data in the first paint.** The deck page
  reads the session (`withUser`), so the header shows the reader at once
  (`layout.Page.Reader`), and the third column under the deck list has the
  chips, the details and the note. A change of a chip sends
  `#own-chips` only, and a change of a detail `#own-fields` only. A detail saves 800 ms
  after the last key (`decks.js`), and a saved value sends nothing back, so the box
  keeps the text that the reader is typing; a `+` or `-` or an error sends `#own-fields`. The gear
  opens the tags and details dialog (`#own-manage`, an `mk-dialog` of
  mklv-ui), and a change there sends the chips, the details and the dialog
  body. No answer
  of the server writes into the note box: `decks.js` saves the note one
  post at a time, 800 ms after the last key and on blur and page exit.
