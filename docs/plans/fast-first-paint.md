# Fast first paint of the search page on mobile

Spec and plan. Source: Notion "Projects / KeyForge", decks.keyforge.cards →
Speed and memory → "Load the search page fast, then the decks progressively",
and the "Open:" part of the SEO item under All sites. The Notion page is not
edited by this work.

## Objective

PageSpeed on mobile fails on `/` and `?q=`: in CI the LCP is 2.7 to 2.9 s.
On a first visit the LCP is the intro dialog (`#intro`, the quick search
examples), and it opens only after the deferred scripts. Two changes:

1. **3 decks first, then 12 a batch.** The page renders 3 decks. Each scroll
   batch has 12. The batch offsets are 3, 15, 27, … When 3 decks do not fill
   the screen, the sentinel loads the next 12 right after the first paint.
2. **The intro dialog paints with the page.** The server HTML has the dialog
   open, so it paints in the first paint, without JavaScript too. A reader who
   has seen it does not see it.

The user runs PageSpeed on `/` and `?q=` after the merge.

### Baseline (local, 2026-12-19)

Chrome headless, fixture index, 412×823 mobile, 4× CPU, Slow 4G, `cee7dd9`.

| Page | Visit | FCP | LCP | LCP element |
| --- | --- | --- | --- | --- |
| `/` | first (no storage) | 772 ms | 1,564 ms | `#intro` td (opens after `load` at 1,414 ms) |
| `/` | first | | 1,064 ms | first deck tile (the candidate before the intro) |
| `/house/mars` | seen | 1,336 ms | 1,408 ms | first deck tile |

The `/` HTML is 502 KB (66 KB gzip). The 6 deck tiles are 273 KB of it
(about 45 KB, 600 elements each). The page has about 3,700 elements. One deck
tile is about 880 px tall on a phone and about 600 px at 1280 px (one
column), so 3 tiles fill the screen at both uicheck widths.

Why the intro is late (`keyforge-ui/script/searchdoc.js`): `decide()` waits
for the account settings or 1,500 ms, then calls `mklvUI.open("intro")`, or
waits for the `load` event if `ui.js` is not ready yet.

### Assumptions

1. **The sitemap criterion means "the sitemap is unchanged".** The task says
   "the sitemap still lists every deck page", but the sitemap has never listed
   deck pages: AGENTS.md says it has `/`, `/syntax` and the browse pages that
   are not thin, and "Do not add the deck pages". This work does not touch
   `robots.go`. The existing sitemap tests must still pass.
2. **The dialog markup changes in keyforge-ui, and the scroll lock in
   mklv-ui.** AGENTS.md forbids a local dialog or a local copy of a shared
   package. `searchdoc.IntroDialog` and `searchdoc.js` live in keyforge-ui
   v0.91.x; `ui.js` lives in mklv-ui v0.79.x. Part 2 needs a PR in each, a
   release tag from each (svu tags on the merge to main), and a bump here.
   Decks pins both modules, and Go picks the highest version, so the
   keyforge-ui PR does not need the new mklv-ui.
3. **The server HTML is the same for every reader.** The search page is
   cached publicly for a reader who is signed out. The server does not read a
   cookie to decide on the intro. A small inline script after the dialog
   closes it for a reader who has seen it, before the dialog paints.
4. **12 stays the batch size.** The user chose it. See Risks: 12 tiles are
   about 7,200 elements, about 1 s of style and layout on a phone
   (`cee7dd9`).
5. **No new page state.** The batch sizes are constants. `?q=` stays the only
   state.
6. **The gallery is out of scope.** keyforge-gallery also uses
   `searchdoc.IntroDialog`. It gets the same behavior when it bumps
   keyforge-ui. This work does not bump it.

## Design

### Part 1: first page and batch sizes (keyforge-decks only)

`internal/web/views.go`:

```go
// FirstPageSize is the number of decks of a page: the search page, a browse
// page and a profile. Each deck shows its whole list, about 600 elements, so
// the first page is small: it must paint fast on a phone.
const FirstPageSize = 3

// BatchSize is the number of decks of each batch of the infinite scroll. The
// first batch starts at FirstPageSize.
const BatchSize = 12
```

| Caller | Size |
| --- | --- |
| `search.go` page handler (`s.search(r.Context(), q, 0, …)`, line 208) | `FirstPageSize` |
| `search.go` live search event stream (line 448) | `FirstPageSize` |
| `search.go` `batch` (line 509) | `BatchSize` |
| `browse.go` browse page (line 329) | `FirstPageSize` |
| `tracking.go` profile page (line 721) | `FirstPageSize` |

The offsets need no other change. `results` sets
`Next: web.BatchURL(q, len(res.Decks), res.Total)`, so the first sentinel
asks for `offset=3`. `batch` sends `BatchURL(q, offset+len(res.Decks), …)`,
so the next sentinels ask for 15, 27, …

The sentinel needs no change. `data-on-intersect__once` is an
IntersectionObserver in Datastar, and it reports an element that is already
on the screen when it starts to observe it. If 3 tiles do not fill the
screen, the batch of 12 loads as soon as Datastar starts. uicheck proves it
with a tall window (Task 3).

`/api/search` (the Discord bot) keeps its own `limit`. It does not change.

### Part 2: the intro dialog in the first paint

**mklv-ui `assets/js/ui.js`.** Call `syncLock()` once at the start, next to
`syncTheme()`. Then a dialog beside the page that is open in the HTML gets
the scrim (`html.mk-beside`), the header layer and the scroll lock when the
script starts. Today only a DOM change runs the check. On decks one happens
about 120 ms after the start (account.js sets `hidden` on a menu item), but
nothing guarantees it. Esc and a click outside already find the open dialog
when they happen (`besideOpen()`).

**keyforge-ui `searchdoc/page.templ`, `IntroDialog`:**

- `<dialog id="intro" … data-mk-beside open>`.
- The close button goes in a `<form method="dialog">`, so it closes the
  dialog without JavaScript. `data-mk-close` stays for `ui.js`.
- Right after `</dialog>`, an inline script with constant text. A site with
  a strict CSP can then add one hash. It closes the dialog before it paints
  when the reader has seen it (the storage key of the `[data-intro-key]`
  button in the dialog is `"seen"`), or when the URL has a `dialog`
  parameter. With the parameter, `ui.js` opens the linked dialog. If the
  linked dialog is `intro`, `open()` finds it closed and opens it. Without
  this step, `open()` would see it open and close it, because a dialog
  beside the page toggles.

  ```html
  <script>
    (() => {
      const d = document.currentScript.previousElementSibling;
      const key = d.querySelector("[data-intro-key]")?.dataset.introKey;
      let v = null;
      try { v = key && localStorage.getItem(key); } catch {}
      if (v === "seen" || new URLSearchParams(location.search).has("dialog")) d.close();
    })();
  </script>
  ```

  The implementer checks the template output byte by byte. templ can change
  whitespace inside a `<script>`, and that would change the hash.

**keyforge-ui `script/searchdoc.js`, `decide()`:**

- Show (`!linked` and the value is `null` or `"always"`): if the dialog is
  already open, save `"seen"` for a first visit and do nothing more. Do not
  wait for `load`. If it is closed (linked case only), keep today's
  `mklvUI.open("intro")`.
- Do not show (the account says `"seen"`, after the inline script left it
  open): `intro.close()`.
- The 1,500 ms wait for the account settings stays. It now only decides on
  closing, and it does not hold back the paint.

**keyforge-decks `internal/web/search.templ`, `SearchPage`.** Put
`@IntroDialog()` before `<main>`. The dialog is `position: fixed`, so the
place in the DOM does not move it on the screen. The parser then reaches it
before the deck tiles: about 200 KB into the HTML, not 477 KB. Move it only
if the trace (Task 6) shows a gain over the dialog at the end.

### Behavior matrix

| Reader | JS | First paint | After the scripts |
| --- | --- | --- | --- |
| First visit | on | intro open | stays open; `"seen"` saved; scrim on |
| First visit | off | intro open; the close button works (form) | — |
| `"seen"` in storage | on | intro closed (inline script) | closed |
| `"always"` in storage | on | intro open | stays open |
| Account says `"seen"`, new browser | on | intro open | closes when the account answers (new short flash, accepted) |
| URL has `?dialog=mk-help` | on | intro closed | Help opens (`ui.js`) |
| URL has `?dialog=intro` | on | intro closed | intro opens (`ui.js`) |

## Commands

```sh
# keyforge-decks (this repo)
mage ci:fix && mage ci:check        # must print ALL GREEN
mage templ                          # after a .templ edit; commit the _templ.go
go test ./internal/web/ ./internal/server/ -run 'TestSearchPage|TestBatch|TestBrowse|TestSearchExamplesPage|TestSitemap'
mage ui:check                       # headless Chrome; screenshots in tmp/ui
mage dev                            # http://localhost:8080 with the fixture
docker build -t keyforge-decks:check .   # the image builds; run it and GET /health

# mklv-ui, keyforge-ui (each its own worktree and PR)
mage ci:fix && mage ci:check
```

## Project structure

| Path | Change |
| --- | --- |
| `internal/web/views.go` | `FirstPageSize`, `BatchSize` |
| `internal/server/{search,browse,tracking}.go` | the size of each call |
| `internal/server/{server,browse}_test.go` | offsets, 3 deck links |
| `internal/web/search.templ` (+ `_templ.go`) | intro before `<main>` |
| `uicheck/{main,frame}.go` | sizes, tall window, intro checks |
| `go.mod`, `go.sum` | bump mklv-ui and keyforge-ui |
| mklv-ui `assets/js/ui.js` | `syncLock()` at the start |
| keyforge-ui `searchdoc/page.templ`, `script/searchdoc.js`, `searchdoc/page_test.go` | the open dialog |

## Code style

Follow the repo: short doc comments in plain English, one fact a sentence;
templ for HTML; no new JS file; tests with `expectContains` and
`strings.Count` on the server HTML, as `TestSearchPage` does. Each commit has
a conventional-commit title, for example `perf(web): show 3 decks first and
12 a batch`.

## Testing strategy

- **Go tests (server HTML)**:
  - `/` has exactly `FirstPageSize` `class="preview"` and a sentinel with
    `offset=3`.
  - `/batch?offset=3` has 12 tiles and `offset=15`; `/batch?offset=15` has
    `offset=27`; the last batch has no next.
  - `/house/mars` (a browse page) has 3 deck links (`<h2
    class="preview-name"><a href="/d/`).
  - `/` and `/?q=house:mars set:woe sort:name` (the query of `TestSearchQuery`, which does not redirect) have `<dialog id="intro"` with `open`,
    the `method="dialog"` form, and the inline script. The dialog comes
    before `id="decks"`.
  - The sitemap tests in `seo_test.go` and `browse_test.go` pass unchanged.
- **keyforge-ui `searchdoc/page_test.go`**: the dialog markup has `open`, the
  form and the script, and the script text is the same for each `Page`.
- **uicheck (headless Chrome, both widths)**: 3 tiles, then 15 after the
  scroll; a browse page has 3 tiles. A 2,600 px tall window has 15 tiles
  without a scroll. With script execution off (CDP
  `Emulation.setScriptExecutionDisabled`), `#intro` has a box on the
  screen. A fresh profile has the intro open and `html.mk-beside`. With
  `"seen"` in storage the intro is closed. Esc closes the intro.
- **Trace (chrome-devtools MCP)**: the same conditions as the baseline.
  Record FCP and LCP of `/` and `?q=` for a first visit and for a reader who
  has seen the intro.

## Boundaries

- **Always:** run `mage ci:check` before each commit, `mage ui:check` before
  the push, and `mage templ` after a `.templ` edit. Work on a branch and open
  a PR in each repo. Do not push to main.
- **Ask first:** a batch size other than 3 and 12; an intro made smaller in
  place of the open one; a cookie or a server-side choice for the intro; any
  gallery change.
- **Never:** change Cloud Run, memory or instance settings; edit the Notion
  page; add deck pages to the sitemap; copy the dialog or `ui.js` into this
  repo; let a uicheck run send a request to a live keyforge.cards host.

## Success criteria

- [ ] `BatchSize` is split into `FirstPageSize = 3` and `BatchSize = 12`.
- [ ] Tests cover the offsets: the first page has 3 decks; the batch offsets
      are 3, 15 and 27.
- [ ] A browse page renders 3 deck links in the server HTML.
- [ ] The sitemap is unchanged, and its tests pass.
- [ ] A tall window loads the next 12 right after the first paint (uicheck).
- [ ] `/` and `?q=` have the intro dialog open in the server HTML, and it is
      visible with JavaScript off (Go test and uicheck).
- [ ] A reader who has seen the intro does not see it (uicheck); in a trace
      their LCP is a deck tile, not `#intro`.
- [ ] A first-visit trace has the LCP at the first paint that has the intro
      (target: under 1,000 ms locally, against 1,564 ms now).
- [ ] `mage ci:check` prints `ALL GREEN`, `mage ui:check` passes, and the
      image builds and answers `/health`.
- [ ] No Cloud Run, memory or instance config changed.

## Risks

| Risk | Impact | Mitigation |
| --- | --- | --- |
| A batch of 12 is about 7,200 elements, about 1 s of style and layout on a phone, while the reader scrolls (INP, jank). | Med | It is outside the PageSpeed load window, because 3 tiles fill a phone screen. Record a scroll trace in Task 6, and report the number. The user decides whether to keep 12. |
| The parser yields between `</dialog>` and the inline script, so a reader who has seen the intro gets a one-frame flash. | Low | The script follows the dialog right away. Task 6 checks a `"seen"` trace for a paint of `#intro`. Fallback: a class on `<html>` from the head (`Page.Head`). |
| Three repos and two release tags before the decks part 2 PR. The tags come only after the user merges. | Med | Task 1 (part 1) does not depend on them. The mklv-ui and keyforge-ui PRs run in parallel. The decks bump waits for the tags. Do not use a pseudo-version in `go.mod`. |
| A signed-in reader whose account says `"seen"` sees the intro in a new browser until the account answers. | Low | Accepted (behavior matrix). Today they see nothing. |
| uicheck at both widths sees 3 tiles fill the screen, so the "fires at once" case has no test. | Low | The tall-window check of Task 3. |
| Crawlers see 3 deck links a browse page, not 6. | Low | The user accepted this in the Notion item. The sentinel link stays `rel="nofollow"`. |

## Plan

Vertical slices. Task 1 ships alone. Tasks 4 and 5 run in parallel in other
repos. Task 6 needs their tags.

### Task 1: 3 decks first, 12 a batch (keyforge-decks)

**Acceptance:**

- [ ] `FirstPageSize = 3` and `BatchSize = 12` in `views.go`, with doc
      comments. Every caller uses the size of the table above.
- [ ] `TestSearchPage` counts `FirstPageSize` tiles. `TestBatch` checks the
      sentinel `offset=3`, then `/batch?offset=3` → 12 tiles and `offset=15`,
      then `/batch?offset=15` → `offset=27`. The last batch has no next.
- [ ] The browse test checks 3 deck links in the server HTML of
      `/house/mars`.

**Verify:** `go test ./internal/...`; `mage ci:fix && mage ci:check`.

**Files:** `internal/web/views.go`, `internal/server/search.go`,
`internal/server/browse.go`, `internal/server/tracking.go`,
`internal/server/server_test.go`, `internal/server/browse_test.go`. (S/M)

### Task 2: uicheck for the new sizes (keyforge-decks)

**Acceptance:**

- [ ] `uicheck/main.go` has `firstPage = 3` and `batchSize = 12`, with the
      comment that they mirror `internal/web`. The search check expects 3
      tiles, then 15 after the scroll. The browse check in `frame.go`
      expects 3.

**Verify:** `mage ui:check` passes; look at `tmp/ui/*-search.jpg`.

**Files:** `uicheck/main.go`, `uicheck/frame.go`. (S)

**Depends on:** Task 1.

### Task 3: the sentinel loads at once on a tall screen (keyforge-decks)

**Acceptance:**

- [ ] A uicheck step sets a 1280×2600 window, opens `/`, waits about 2 s
      without a scroll, and expects 15 tiles. Then it puts the window back.

**Verify:** `mage ui:check`. Also check by hand in the chrome-devtools MCP
at 1280×2600: the network panel shows `/batch?…&offset=3` right after the
first paint.

**Files:** `uicheck/main.go`. (S)

**Depends on:** Task 2.

### Checkpoint A: after Tasks 1 to 3

- [ ] `mage ci:check` is ALL GREEN, and `mage ui:check` passes.
- [ ] Commit. Part 1 can go in its own PR if the upstream tags are late.

### Task 4: mklv-ui syncs the scroll lock at the start (mklv-ui, own PR)

**Acceptance:**

- [ ] `ui.js` calls `syncLock()` once at the start. The header comment says
      that a dialog beside the page that is open in the HTML gets the scrim
      and the lock.
- [ ] A test or check of mklv-ui shows `html.mk-beside` on a page whose HTML
      has an open `data-mk-beside` dialog, if the repo has a browser check.
      If not, check it by hand with the chrome-devtools MCP and say so in the
      PR.

**Verify:** `mage ci:fix && mage ci:check` in mklv-ui. PR title:
`fix(ui): sync the scroll lock at the start`.

**Files:** `assets/js/ui.js`. (XS)

**Depends on:** none.

### Task 5: the intro dialog is open in the HTML (keyforge-ui, own PR)

**Acceptance:**

- [ ] `IntroDialog` renders `open`, the close button in a
      `<form method="dialog">`, and the constant inline script after the
      dialog (design above).
- [ ] `searchdoc.js` `decide()` follows the behavior matrix. It does not
      wait for `load` to show the intro.
- [ ] `page_test.go` checks the markup, and that the script text is the same
      for two `Page` values.
- [ ] The doc comments of `IntroDialog` and `searchdoc.js` describe the new
      flow.

**Verify:** `mage ci:fix && mage ci:check` in keyforge-ui. PR title:
`perf(searchdoc): render the first-visit dialog open`.

**Files:** `searchdoc/page.templ`, `searchdoc/page_templ.go`,
`script/searchdoc.js`, `searchdoc/page_test.go`. (M)

**Depends on:** none (runs in parallel with Task 4).

### Checkpoint B: the upstream tags

- [ ] The user merges the PRs of Tasks 4 and 5, and svu tags mklv-ui
      v0.79.3 (or later) and keyforge-ui v0.91.3 (or later).

### Task 6: the intro paints with the page (keyforge-decks)

**Acceptance:**

- [ ] `go.mod` has the new mklv-ui and keyforge-ui tags, from `go get` and
      `go mod tidy`.
- [ ] `SearchPage` puts `@IntroDialog()` before `<main>` if the trace shows a
      gain. Otherwise it stays where it is, and the reason goes in the
      commit message. Run `mage templ`.
- [ ] Go test: `/` and `/?q=house:mars set:woe sort:name` (the query of `TestSearchQuery`, which does not redirect) have the open dialog, the
      form and the script. If the dialog moved, a test checks that it comes
      before `id="decks"`. The current test in `TestSearchExamplesPage` is
      updated.
- [ ] uicheck: intro visible with script execution off; open and
      `html.mk-beside` in a fresh profile; closed with `"seen"`; Esc closes
      it. Add a stub to `accountStubs` only if a new live URL shows up.
- [ ] Trace at the baseline conditions: record FCP and LCP for a first visit
      and a `"seen"` visit on `/` and `?q=`, and a scroll trace of one batch
      of 12. Put the numbers in the PR body as a before and after table.

**Verify:** `mage ci:fix && mage ci:check`; `mage ui:check` (look at the
screenshots in `tmp/ui`); `docker build -t keyforge-decks:check .`, then run
it and GET `/health`.

**Files:** `go.mod`, `go.sum`, `internal/web/search.templ`,
`internal/web/search_templ.go`, `internal/server/server_test.go`,
`uicheck/main.go`. (M)

**Depends on:** Checkpoint B, Task 2.

### Checkpoint C: done

- [ ] Every success criterion is checked.
- [ ] The PR on `feat/fast-first-paint` has a conventional-commit title (for
      example `perf(web): show 3 decks first and paint the intro with the
      page`) and the measurements.
- [ ] The user runs PageSpeed on `/` and `?q=` after the merge.

## Open questions

None block the work. For the user at review:

1. Keep 12 a batch if the scroll trace (Task 6) shows a long task of about
   1 s on a phone?
2. Part 1 and part 2 in one PR (it waits for the upstream tags), or part 1
   first?
