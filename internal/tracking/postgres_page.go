package tracking

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// readPage reads the parts of a Page as one batch: one round trip to the
// database.
func (s *Postgres) readPage(ctx context.Context, userID string, deckIDs []string) (Page, error) {
	if err := checkIDs(append([]string{userID}, deckIDs...)...); err != nil {
		return Page{}, err
	}

	if err := s.ensureLocations(ctx, userID); err != nil {
		return Page{}, err
	}

	// A nil list means all the decks to the location queries.
	if deckIDs == nil {
		deckIDs = []string{}
	}

	var (
		p     Page
		texts map[string]map[string]string
		b     pgx.Batch
	)

	b.Queue(syncSQL, userID).QueryRow(func(row pgx.Row) error {
		var err error

		if p.Sync, err = scanSync(row); err != nil {
			return err
		}

		return nil
	})
	b.Queue(prefsSQL, userID).QueryRow(func(row pgx.Row) (err error) {
		p.Prefs, err = scanPrefs(row)

		return err
	})
	b.Queue(tagsSQL, userID).Query(func(rows pgx.Rows) (err error) {
		p.Tags, err = scanTags(rows)

		return err
	})
	b.Queue(fieldsSQL, userID).Query(func(rows pgx.Rows) (err error) {
		p.Fields, err = scanFields(rows)

		return err
	})
	b.Queue(ordersSQL, userID).Query(func(rows pgx.Rows) error {
		orders, err := scanOrders(rows)
		p.TagOrder, p.FieldOrder = orders[OrderTag], orders[OrderField]

		return err
	})

	if len(deckIDs) > 0 {
		b.Queue(decksSQL, userID, deckIDs).Query(func(rows pgx.Rows) (err error) {
			p.Decks, err = scanDecks(rows)

			return err
		})
		b.Queue(decksFieldsSQL, userID, deckIDs).Query(func(rows pgx.Rows) (err error) {
			p.Values, err = scanDecksFields(rows)

			return err
		})
		b.Queue(recordsSQL, userID, deckIDs).Query(func(rows pgx.Rows) (err error) {
			p.Records, err = scanRecords(rows)

			return err
		})
		b.Queue(locationTextsSQL, userID, deckIDs, false).Query(func(rows pgx.Rows) (err error) {
			texts, err = scanLocationTexts(rows)

			return err
		})
	}

	if err := s.pool.SendBatch(ctx, &b).Close(); err != nil {
		return Page{}, wrap("read the page", err)
	}

	p.Locations = joinTexts(deckIDs, texts)
	if p.Records == nil {
		p.Records = map[string]Record{}
	}

	return p, nil
}

// ordersSQL reads the list orders of a person ($1).
const ordersSQL = `SELECT kind, keys FROM keyforge_decks.list_orders WHERE user_id = $1::uuid`

// scanOrders reads the rows of ordersSQL, by kind.
func scanOrders(rows pgx.Rows) (map[string][]string, error) {
	defer rows.Close()

	out := map[string][]string{}

	for rows.Next() {
		var (
			kind string
			keys []string
		)

		if err := rows.Scan(&kind, &keys); err != nil {
			return nil, wrap("read the list orders", err)
		}

		out[kind] = keys
	}

	return out, wrap("read the list orders", rows.Err())
}
