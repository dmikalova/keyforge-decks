# keyforge-decks

Part of [keyforge.cards](https://github.com/dmikalova/keyforge.cards).

The KeyForge deck search at decks.keyforge.cards.

- Go, templ, and Datastar. The page frame (the header, the menu and the
  dialogs) comes from mklv-ui, and the house themes and texts from
  keyforge-ui.
- The deck index, the query language, and the refresh queue come from
  [keyforge-data](https://github.com/dmikalova/keyforge-data). The design is
  keyforge-data ADR 0009, "The deck catalog is an in-memory roaring index".
- Cloud Run, 2 GiB. The site loads the index from the private bucket
  `mklv-keyforge-data` before it listens.

Read [CONTEXT.md](CONTEXT.md) for the vocabulary. The open work is in Notion,
on the "Projects / KeyForge" page.

The card text, images, and icons are the detail of Ghost Galaxy. This project
is a fan project and is not affiliated with Ghost Galaxy.

## Routes

| Route                             | Purpose                                                     |
| --------------------------------- | ----------------------------------------------------------- |
| `GET /?q=`                        | The search page: the sidebar and the first deck previews    |
| `GET /results`                    | A search bar or sidebar operation, as events                |
| `GET /batch`                      | The next batch of deck previews, as events                  |
| `GET /syntax`                     | The search examples                                         |
| `GET /syntax/content`             | The search examples alone, for the Help dialog              |
| `GET /d/{id}/{slug}`              | A deck. Another form of the path moves to this one (301)    |
| `GET /d/{id}`                     | The request page of a deck that is not indexed, or a 301    |
| `POST /d/{id}/refresh`            | Ask the crawler for new accolades, as events                |
| `POST /d/{id}/own?op=`            | Mark, unmark, tag or untag a deck: the chips, as events     |
| `POST /d/{id}/note`               | Save the note of the reader (text/plain); 204 or a message  |
| `GET /account`                    | The sharing setting and the deck data of the reader         |
| `POST /account?op=`               | Share, rename or delete a tag, or delete all, as events     |
| `GET /u/{name}`                   | The public page of the claimed decks of a person who shares |
| `GET, PUT /api/sharing`           | The sharing setting as JSON, for keyforge.cards/account     |
| `GET, PUT /api/amasser/settings`  | The Amasser extension settings: `{"settings": {...}}`       |
| `POST /api/amasser/mine, unmine`  | Add or remove the marks: `{"ids": [...]}`, 500 max          |
| `GET, POST /api/amasser/notes`    | The notes and tags: `{"decks": [{id, note, tags}]}`         |
| `POST /api/amasser/accolades`     | Accolade hints: `{"decks": [{id, accolades}]}`, 100 max     |
| `GET /internal/users/{id}/export` | The deck data of a person as JSON, for the login service    |
| `DELETE /internal/users/{id}`     | Delete the deck data of a person, for the login service     |
| `GET /d/{id}/status`              | The poll of the hourglass, as events                        |
| `GET, POST /admin/apply-delta`    | Apply the `deck_delta` rows now                             |
| `GET /health`                     | The index version and deck count; starts a delta apply      |
| `POST /api/feedback`              | The feedback form, to Discord                               |
| `GET /static/*`                   | The embedded files, the mklv-ui files and the themes        |
| `GET /favicon.svg`                | The favicon of the default theme                            |
| `GET /robots.txt`                 | The crawler policy, with the `Sitemap:` line                |
| `GET /sitemap.xml`                | The sitemap: `/` and `/syntax`                              |
| Any other `GET`                   | The 404 page in the page frame                              |

The site has no JSON API (project-standards ADR 0009), except `/api/sharing`,
`/api/amasser/` and `/internal/users/`. The account page of keyforge.cards
reads the sharing setting at `/api/sharing`. The Amasser extension syncs the
deck data of the person at `/api/amasser/`, with a login access token in the
`Authorization` header. A note request has at most 200 decks. The site does
not trust an accolade hint: a count above the index on a deck that the person
marked only queues a refresh, at most 100 a day. The login service exports and deletes the deck data
of a person at `/internal/users/` (login ADR 0004). Each call has a Google ID
token of a service account in `ACCOUNT_DATA_CALLERS`. Other calls get a 401 or
a 403. A `GET` of a path
with a trailing slash moves to the path without it (301). The mklv-ui
`httpx` package sets the security headers, with HSTS on HTTPS.

## Configuration

| Source                 | Value                                                        |
| ---------------------- | ------------------------------------------------------------ |
| `DECK_INDEX_URL`       | The `gs://` URL of the index manifest                        |
| `DECK_INDEX_FILE`      | A local index file. It wins over `DECK_INDEX_URL`            |
| `DATASET_URL`          | The card dataset pointer: the packets and the card fields    |
| `ACCOUNT_DATA_CALLERS` | The service accounts that may call `/internal/users/`        |
| `ACCOUNT_DATA_CALLERS` | The service accounts that may call `/internal/users/`        |
| `/secrets/config.json` | `DATABASE_URL_TRANSACTION` and `DISCORD_WEBHOOK`             |
| `/secrets/config.json` | `DECKS_DATABASE_URL_TRANSACTION`: the deck tracking          |
| `-secrets`             | Another path of the secrets file                             |
| `-memory-queue`        | The refresh queue and the deck tracking in memory, for local |
| `-dev-sign-in`         | Only with `-tags devsignin`: `/dev/sign-in` for local work   |

Without the index variables, the site serves the fixture index (2,000 decks).
Without the secrets file, the live updates, the refresh queue, and the
feedback form are off. Without `DECKS_DATABASE_URL_TRANSACTION`, the deck
tracking is off. Without `DATASET_URL`, a deck page shows the
Menagerie packets of the index snapshot.

## Local work

```sh
mage dev
```

Open <http://localhost:8080>. `mage dev` runs the site with the fixture index
and `-memory-queue -dev-sign-in`. It builds the site again after each change
in `internal/` or `cmd/` and reloads the open pages. Set `DEV_PORT` to use
another port. To use a full snapshot, download it and set `DECK_INDEX_FILE`,
or set `DECK_INDEX_URL` with Application Default Credentials that can read
the bucket.

The text of the search examples page (`/syntax`) is in
`internal/web/syntax.toml`. Run `mage dev`, open
<http://localhost:8080/syntax>, and edit the file: the page reloads on each
save.

## Deck tracking

A signed-in person can mark a deck as theirs, and keep a private note,
private tags and details on a deck. A detail is a short text or a
numeric value (a whole number), up to 12 per person. The search finds them with `is:mine` (a search with `user:me` becomes `user:<user name>` for a person who shares),
`my.tag:<tag>`, `my.note:<text>` and `my.<field>` (`my.wins>=3`). `user:<user name>` finds the claimed decks of a person who
shares. Sharing needs a user name on the login service. The rows are in the `keyforge_decks` schema, and the
`keyforge_decks` role owns it. CI applies `db/schema.hcl` with Atlas before
the deploy. The `alias_uses` table counts the daily uses of the old query
spellings (keyforge-data ADR 0015).

The store tests run on a Postgres with the schema when
`DECKS_TEST_DATABASE_URL` names it:

```sh
atlas schema apply --url "$DECKS_TEST_DATABASE_URL" --to file://db/schema.hcl \
  --dev-url "docker://postgres/15/dev?search_path=public" --schema keyforge_decks
go test ./internal/tracking/
```
