# Todo

The work plan for decks.keyforge.cards. The design is keyforge-data ADR 0009.
The done work is in the git history.

## Languages

The plan for all the sites is in keyforge-gallery `docs/todo.md`, section
"Languages". The deck page and the deck previews show the card titles, the
images and the card views in the language of the reader. Left:

- Translate the page text (the deck stats, the house names, the search
  page) with the official KeyForge terms.
- Show the deck list image in the language. It is English now.
- Show the titles of the related cards in the language.
- `internal/cards` repeats the language loader of the gallery
  `catalog.Loader`. Move both to the shared loader (see below).

## Shared UI

- Make the deck link preview image with the shared preview generator.
- Add an `/admin` page for feedback, with the shared admin layout.
- Move the dataset loader to a shared package. `internal/cards.Source`
  repeats the pointer and version logic of the gallery `catalog.Loader`.
  keyforge-data is the place for it.
- Share more of the gallery card view. The deck page card view is
  `kfui.Card` (the line, the stats, the traits, the notes, the text, the
  flavor text, the sets, the related cards and the gallery link). The
  gallery `zoomView` also has the keywords, the abilities, the artist, the
  card text icons, the links in the card text and the printing switch. They
  are gallery components with filter buttons, so they are not in
  keyforge-ui yet.
- Move `cards.Likely` to keyforge-data (a `card.Packet` method). The
  gallery has a copy of the rule.
- Put the packets of a deck in the deck index, if a request-time model
  gets slow. Now the page runs `card.Packet.Has` for each packet.

## Later

- Statistics per query (ADR 0009, statistics cache).
- A mage target that reads the search log lines into the benchmark list.
- User decks, after the login service is live (keyforge-data ADR 0009).
