# Todo

The work plan for decks.keyforge.cards. The design is keyforge-data ADR 0009.

## v1

- [x] Load the snapshot before `ListenAndServe`. Apply the delta at boot, on
  requests (every 30 seconds at most), on the warming ping, and on
  `/admin/apply-delta`.
- [x] The search page: the query box, the parse errors, the sidebar of query
  controls, the deck previews, the infinite scroll, and the syntax panel.
- [x] The deck page: the cards by house, the markers, the bonus icons, the
  peek, the links to the gallery, Master Vault, and Decks of KeyForge, and the
  refresh button.
- [x] The missing deck page with the hourglass.
- [x] The banner of the running crawl.
- [x] The feedback form, the themes, the favicon, and the link preview tags.
- [x] The search slots, the timeout, and the log line of each search.

## Next

- Card name completions in the "Contains cards" box.
- Remove the crawl banner when the full crawl is done (`web.FeedDecks`).
- Completions in the query box, as in the card gallery.
- A link from the keyforge.cards landing page.
- Statistics per query (ADR 0009, statistics cache).
- A mage target that reads the search log lines into the benchmark list.
- A link preview image of a deck.
