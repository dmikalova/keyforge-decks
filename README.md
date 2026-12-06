# keyforge-decks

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

The card text, images, and icons are the property of Ghost Galaxy. This project
is a fan project and is not affiliated with Ghost Galaxy.

## Routes

| Route                          | Purpose                                                       |
| ------------------------------ | ------------------------------------------------------------- |
| `GET /?q=`                     | The search page: the sidebar and the first deck previews      |
| `GET /results`                 | A search bar or sidebar operation, as events                  |
| `GET /batch`                   | The next batch of deck previews, as events                    |
| `GET /syntax`                  | The search examples                                           |
| `GET /syntax/content`          | The search examples alone, for the Help dialog                |
| `GET /d/{id}/{slug}`           | A deck. Another form of the path moves to this one (301)      |
| `GET /d/{id}`                  | The request page of a deck that is not indexed, or a 301      |
| `POST /d/{id}/refresh`         | Ask the crawler for new accolades, as events                  |
| `GET /d/{id}/status`           | The poll of the hourglass, as events                          |
| `GET, POST /admin/apply-delta` | Apply the `deck_delta` rows now                               |
| `GET /health`                  | The index version and deck count; starts a delta apply        |
| `POST /api/feedback`           | The feedback form, to Discord                                 |
| `GET /static/*`                | The embedded files, the mklv-ui files and the themes          |
| `GET /favicon.svg`             | The favicon of the default theme                              |
| `GET /robots.txt`              | The crawler policy, with the `Sitemap:` line                  |
| `GET /sitemap.xml`             | The sitemap: `/` and `/syntax`                                |
| Any other `GET`                | The 404 page in the page frame                                |

The site has no JSON API (project-standards ADR 0009). A `GET` of a path
with a trailing slash moves to the path without it (301). The mklv-ui
`httpx` package sets the security headers, with HSTS on HTTPS.

## Configuration

| Source                           | Value                                                        |
| -------------------------------- | ------------------------------------------------------------ |
| `DECK_INDEX_URL`                 | The `gs://` URL of the index manifest                        |
| `DECK_INDEX_FILE`                | A local index file. It wins over `DECK_INDEX_URL`            |
| `DATASET_URL`                    | The card dataset pointer: the packets and the related cards  |
| `/secrets/config.json`           | `DATABASE_URL_TRANSACTION` and `DISCORD_WEBHOOK`             |
| `-secrets`                       | Another path of the secrets file                             |
| `-memory-queue`                  | A refresh queue in memory, for local work without a database |

Without the index variables, the site serves the fixture index (2,000 decks).
Without the secrets file, the live updates, the refresh queue, and the
feedback form are off. Without `DATASET_URL`, a deck page shows no
Menagerie packets and no related cards.

## Local work

```sh
go run ./cmd/keyforge-decks -memory-queue
```

Open <http://localhost:8080>. To use a full snapshot, download it and set
`DECK_INDEX_FILE`, or set `DECK_INDEX_URL` with Application Default
Credentials that can read the bucket.
