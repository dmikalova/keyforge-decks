package tracking

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// loadLocations reads the copies and the manual texts of a person, and makes
// the location fields of the decks: the decks of deckIDs, or all the decks
// with a copy or a manual text when deckIDs is nil.
func loadLocations(
	ctx context.Context,
	q interface {
		Query(context.Context, string, ...any) (pgx.Rows, error)
	},
	userID string,
	deckIDs []string,
) (map[string][]LocationText, error) {
	all := deckIDs == nil

	crows, err := q.Query(ctx, locationCopiesSQL, userID, deckIDs, all)
	if err != nil {
		return nil, wrap("read the copies for the location", err)
	}

	copies, err := scanLocationCopies(crows)
	if err != nil {
		return nil, err
	}

	orows, err := q.Query(ctx, locationTextsSQL, userID, deckIDs, all)
	if err != nil {
		return nil, wrap("read the location texts", err)
	}

	overrides, err := scanLocationTexts(orows)
	if err != nil {
		return nil, err
	}

	return joinLocations(deckIDs, copies, overrides), nil
}

// locationCopiesSQL reads the copies with a slot of a person ($1) on decks
// ($2), or on all the decks if $3.
const locationCopiesSQL = `
		SELECT c.copy_id, c.deck_id::text, c.slot, c.clone,
			round(extract(epoch FROM c.created_at) * 1000000)::bigint
		FROM keyforge_decks.deck_copies c
		WHERE c.user_id = $1::uuid AND c.deck_id IS NOT NULL AND c.slot IS NOT NULL
			AND c.slot <> '' AND ($3 OR c.deck_id = ANY($2::uuid[]))`

// scanLocationCopies reads the rows of locationCopiesSQL, by deck.
func scanLocationCopies(crows pgx.Rows) (map[string][]Copy, error) {
	defer crows.Close()

	copies := map[string][]Copy{}

	for crows.Next() {
		var (
			c  Copy
			at int64
		)
		if err := crows.Scan(&c.ID, &c.DeckID, &c.Slot, &c.Clone, &at); err != nil {
			return nil, wrap("read the copies for the location", err)
		}

		c.Created = at
		copies[c.DeckID] = append(copies[c.DeckID], c)
	}

	if err := crows.Err(); err != nil {
		return nil, wrap("read the copies for the location", err)
	}

	return copies, nil
}

// locationTextsSQL reads the location texts of a person ($1) on decks ($2),
// or on all the decks if $3.
const locationTextsSQL = `
		SELECT deck_id::text, field, body, base FROM keyforge_decks.location_texts
		WHERE user_id = $1::uuid AND ($3 OR deck_id = ANY($2::uuid[]))`

// scanLocationTexts reads the rows of locationTextsSQL, by deck and field.
func scanLocationTexts(orows pgx.Rows) (map[string]map[string]LocOverride, error) {
	defer orows.Close()

	overrides := map[string]map[string]LocOverride{}

	for orows.Next() {
		var (
			deck, field string
			o           LocOverride
		)
		if err := orows.Scan(&deck, &field, &o.Body, &o.Base); err != nil {
			return nil, wrap("read the location texts", err)
		}

		if overrides[deck] == nil {
			overrides[deck] = map[string]LocOverride{}
		}

		overrides[deck][field] = o
	}

	if err := orows.Err(); err != nil {
		return nil, wrap("read the location texts", err)
	}

	return overrides, nil
}

// joinLocations makes the location fields of deckIDs and of each deck with a
// copy or a text.
func joinLocations(
	deckIDs []string,
	copies map[string][]Copy,
	overrides map[string]map[string]LocOverride,
) map[string][]LocationText {
	decks := map[string]bool{}

	for _, d := range deckIDs {
		decks[d] = true
	}

	for d := range copies {
		decks[d] = true
	}

	for d := range overrides {
		decks[d] = true
	}

	out := make(map[string][]LocationText, len(decks))
	for d := range decks {
		out[d] = DeckLocations(copies[d], overrides[d])
	}

	return out
}

// Locations returns the location fields of a person on a list of decks.
// Each deck is in the map, with the location field first.
func (s *Postgres) Locations(
	ctx context.Context,
	userID string,
	deckIDs []string,
) (map[string][]LocationText, error) {
	if err := checkIDs(append([]string{userID}, deckIDs...)...); err != nil {
		return nil, err
	}

	if len(deckIDs) == 0 {
		return map[string][]LocationText{}, nil
	}

	return loadLocations(ctx, s.pool, userID, deckIDs)
}

// matchLocationTexts returns the decks that a my.location term matches.
func (s *Postgres) matchLocationTexts(
	ctx context.Context,
	userID, key, op, want string,
) ([]string, error) {
	byDeck, err := loadLocations(ctx, s.pool, userID, nil)
	if err != nil {
		return nil, err
	}

	return MatchLocationTexts(byDeck, key, op, want), nil
}

// SetLocationText keeps the text that a person typed in a location field of
// a deck. An empty text, or the text that the copies give, removes it.
func (s *Postgres) SetLocationText(ctx context.Context, p Person, deckID, key, text string) error {
	if err := checkIDs(p.ID, deckID); err != nil {
		return err
	}

	text, err := checkLocationText(text)
	if err != nil {
		return err
	}

	return s.write(ctx, p, func(tx pgx.Tx) error {
		by, err := loadLocations(ctx, tx, p.ID, []string{deckID})
		if err != nil {
			return err
		}

		// The base is what the copies give, without the manual texts.
		copies, err := deckCopiesOf(ctx, tx, p.ID, deckID)
		if err != nil {
			return err
		}

		_ = by

		base, owner, ok := derivedText(copies, key)
		if !ok {
			return ErrNoField
		}

		if text == "" || text == base {
			_, err := tx.Exec(ctx, `DELETE FROM keyforge_decks.location_texts
				WHERE user_id = $1::uuid AND deck_id = $2::uuid AND field = $3`, p.ID, deckID, owner)

			return wrap("remove the location text", err)
		}

		const q = `
			INSERT INTO keyforge_decks.location_texts (user_id, deck_id, field, body, base)
			SELECT $1::uuid, $2::uuid, $3, $4, $5
			WHERE EXISTS (SELECT 1 FROM keyforge_decks.location_texts
					WHERE user_id = $1::uuid AND deck_id = $2::uuid AND field = $3)
				OR (SELECT count(*) FROM keyforge_decks.location_texts WHERE user_id = $1::uuid) < $6
			ON CONFLICT (user_id, deck_id, field) DO UPDATE
			SET body = EXCLUDED.body, base = EXCLUDED.base, updated_at = now()`

		tag, err := tx.Exec(ctx, q, p.ID, deckID, owner, text, base, MaxLocationTexts)
		if err != nil {
			return wrap("keep the location text", err)
		}

		if tag.RowsAffected() == 0 {
			return ErrTooManyFld
		}

		return nil
	})
}

// deckCopiesOf reads the copies of a person on a deck, with the slot and the
// time of the oldest history row, as DeckLocations needs them.
func deckCopiesOf(ctx context.Context, tx pgx.Tx, userID, deckID string) ([]Copy, error) {
	rows, err := tx.Query(ctx, `
		SELECT c.copy_id, c.slot, c.clone,
			round(extract(epoch FROM c.created_at) * 1000000)::bigint
		FROM keyforge_decks.deck_copies c
		WHERE c.user_id = $1::uuid AND c.deck_id = $2::uuid AND c.slot IS NOT NULL AND c.slot <> ''`,
		userID, deckID)
	if err != nil {
		return nil, wrap("read the copies of a deck", err)
	}

	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Copy, error) {
		var (
			c  Copy
			at int64
		)

		err := r.Scan(&c.ID, &c.Slot, &c.Clone, &at)
		c.Created = at

		return c, err
	})
}
