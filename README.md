# keyforge-decks

The KeyForge deck search at decks.keyforge.cards.

- Go, templ, and Datastar. The themes come from mklv-ui.
- The deck index, the query language, and the refresh queue come from
  [keyforge-data](https://github.com/dmikalova/keyforge-data). The design is
  keyforge-data ADR 0009, "The deck catalog is an in-memory roaring index".
- Cloud Run, 2 GiB. The site loads the index from the private bucket
  `mklv-keyforge-data` before it listens.

Read [CONTEXT.md](CONTEXT.md) for the vocabulary and
[docs/todo.md](docs/todo.md) for the work plan.

The card text, images, and icons are the property of Ghost Galaxy. This project
is a fan project and is not affiliated with Ghost Galaxy.

## Routes

| Route                          | Purpose                                                       |
| ------------------------------ | ------------------------------------------------------------- |
| `GET /?q=`                     | The search page: the sidebar and the first deck previews      |
| `GET /results`                 | A search bar or sidebar operation, as events                  |
| `GET /batch`                   | The next batch of deck previews, as events                    |
| `GET /syntax`                  | The query syntax                                              |
| `GET /d/{id}`                  | A deck, or the request page of a deck that is not indexed     |
| `POST /d/{id}/refresh`         | Ask the crawler for new accolades, as events                  |
| `GET /d/{id}/status`           | The poll of the hourglass, as events                          |
| `GET, POST /admin/apply-delta` | Apply the `deck_delta` rows now                               |
| `GET /health`                  | The index version and deck count; starts a delta apply        |
| `POST /api/feedback`           | The feedback form, to Discord                                 |
| `GET /static/*`                | The embedded files                                            |

The site has no JSON API (project-standards ADR 0009).

## Configuration

| Source                           | Value                                                        |
| -------------------------------- | ------------------------------------------------------------ |
| `DECK_INDEX_URL`                 | The `gs://` URL of the index manifest                        |
| `DECK_INDEX_FILE`                | A local index file. It wins over `DECK_INDEX_URL`            |
| `/secrets/config.json`           | `DATABASE_URL_TRANSACTION` and `DISCORD_WEBHOOK`             |
| `-secrets`                       | Another path of the secrets file                             |
| `-memory-queue`                  | A refresh queue in memory, for local work without a database |

Without the index variables, the site serves the fixture index (2,000 decks).
Without the secrets file, the live updates, the refresh queue, and the
feedback form are off.

## Local work

```sh
go run ./cmd/keyforge-decks -memory-queue
```

Open <http://localhost:8080>. To use a full snapshot, download it and set
`DECK_INDEX_FILE`, or set `DECK_INDEX_URL` with Application Default
Credentials that can read the bucket.
