package tracking

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// Prefs returns the deck page settings of a person, or the default.
func (s *Postgres) Prefs(ctx context.Context, userID string) (ViewPrefs, error) {
	if err := checkIDs(userID); err != nil {
		return ViewPrefs{}, err
	}

	out := DefaultPrefs()

	err := pgx.BeginTxFunc(
		ctx,
		s.pool,
		pgx.TxOptions{AccessMode: pgx.ReadOnly},
		func(tx pgx.Tx) error {
			var err error
			out, err = readPrefs(ctx, tx, userID)

			return err
		},
	)

	return out, err
}

// readPrefs reads the deck page settings of a person in tx.
func readPrefs(ctx context.Context, tx pgx.Tx, userID string) (ViewPrefs, error) {
	const q = `SELECT mine, notes, tags, details, record, location, location_label
		FROM keyforge_decks.view_prefs WHERE user_id = $1::uuid`

	var v ViewPrefs

	err := tx.QueryRow(ctx, q, userID).
		Scan(&v.Mine, &v.Notes, &v.Tags, &v.Details, &v.Record, &v.Location, &v.LocationLabel)
	if errors.Is(err, pgx.ErrNoRows) {
		return DefaultPrefs(), nil
	}

	if err != nil {
		return ViewPrefs{}, wrap("read the deck page settings", err)
	}

	return v, nil
}

// SetPref shows or hides one built-in field of the deck page. It writes
// that column only, so a label change and an eye click at once both stay.
func (s *Postgres) SetPref(ctx context.Context, p Person, name string, show bool) error {
	if err := checkIDs(p.ID); err != nil {
		return err
	}

	col, ok := prefColumn(name)
	if !ok {
		return ErrNoPref
	}

	return s.write(ctx, p, func(tx pgx.Tx) error {
		// col is from the fixed list of prefColumn, never from the request.
		q := `INSERT INTO keyforge_decks.view_prefs (user_id, ` + col + `) VALUES ($1::uuid, $2)
			ON CONFLICT (user_id) DO UPDATE SET ` + col + ` = EXCLUDED.` + col + `, updated_at = now()`
		_, err := tx.Exec(ctx, q, p.ID, show)

		return wrap("keep the deck page setting", err)
	})
}

// SetLocationLabel gives the Location field a name. It writes that column only.
func (s *Postgres) SetLocationLabel(ctx context.Context, p Person, label string) error {
	if err := checkIDs(p.ID); err != nil {
		return err
	}

	label, err := CheckLabel(label)
	if err != nil {
		return err
	}

	return s.write(ctx, p, func(tx pgx.Tx) error {
		const q = `INSERT INTO keyforge_decks.view_prefs (user_id, location_label)
			VALUES ($1::uuid, $2)
			ON CONFLICT (user_id) DO UPDATE SET location_label = EXCLUDED.location_label,
				updated_at = now()`
		_, err := tx.Exec(ctx, q, p.ID, label)

		return wrap("keep the deck page setting", err)
	})
}

// DeckCopies returns the copies of a person on a deck that have a slot,
// the originals first, then the clones, each by slot.
func (s *Postgres) DeckCopies(ctx context.Context, userID, deckID string) ([]Copy, error) {
	if err := checkIDs(userID); err != nil {
		return nil, err
	}

	if !ValidID(deckID) {
		return nil, ErrBadCopy
	}

	const q = `
		SELECT copy_id, COALESCE(hash, ''), deck_id::text, slot, status, clone
		FROM keyforge_decks.deck_copies
		WHERE user_id = $1::uuid AND deck_id = $2::uuid AND slot IS NOT NULL AND slot <> ''
		ORDER BY clone, slot, copy_id`

	rows, err := s.pool.Query(ctx, q, userID, deckID)
	if err != nil {
		return nil, wrap("read the copies of a deck", err)
	}

	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Copy, error) {
		var c Copy
		err := r.Scan(&c.ID, &c.Hash, &c.DeckID, &c.Slot, &c.Status, &c.Clone)

		return c, err
	})

	return out, wrap("read the copies of a deck", err)
}

// matchLocation returns the decks where the person has a copy that a
// location term matches (MatchLocation).
func (s *Postgres) matchLocation(
	ctx context.Context,
	userID, op, want string,
) ([]string, error) {
	const q = `SELECT copy_id, deck_id::text, slot FROM keyforge_decks.deck_copies
		WHERE user_id = $1::uuid AND deck_id IS NOT NULL AND slot IS NOT NULL AND slot <> ''`

	rows, err := s.pool.Query(ctx, q, userID)
	if err != nil {
		return nil, wrap("match a location", err)
	}

	copies := map[string]Copy{}

	for rows.Next() {
		var c Copy
		if err := rows.Scan(&c.ID, &c.DeckID, &c.Slot); err != nil {
			rows.Close()

			return nil, wrap("match a location", err)
		}

		copies[c.ID] = c
	}

	if err := rows.Err(); err != nil {
		return nil, wrap("match a location", err)
	}

	return MatchLocation(copies, op, want), nil
}

// matchCopyStatus returns the decks where the copies of the person have a
// status that a my.location.status term matches (MatchCopyStatus).
func (s *Postgres) matchCopyStatus(
	ctx context.Context,
	userID, op, want string,
) ([]string, error) {
	const q = `SELECT copy_id, deck_id::text, status FROM keyforge_decks.deck_copies
		WHERE user_id = $1::uuid AND deck_id IS NOT NULL`

	rows, err := s.pool.Query(ctx, q, userID)
	if err != nil {
		return nil, wrap("match a copy status", err)
	}

	defer rows.Close()

	copies := map[string]Copy{}

	for rows.Next() {
		var c Copy
		if err := rows.Scan(&c.ID, &c.DeckID, &c.Status); err != nil {
			return nil, wrap("match a copy status", err)
		}

		copies[c.ID] = c
	}

	if err := rows.Err(); err != nil {
		return nil, wrap("match a copy status", err)
	}

	return MatchCopyStatus(copies, op, want), nil
}

// hasPrefs reports whether the person has a row of deck page settings.
func hasPrefs(ctx context.Context, tx pgx.Tx, userID string) (bool, error) {
	var has bool

	err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM keyforge_decks.view_prefs WHERE user_id = $1::uuid)`,
		userID).Scan(&has)

	return has, wrap("read the deck page settings", err)
}

// DecksCopies returns the copies of a person with a slot on a list of decks,
// by deck, the originals first.
func (s *Postgres) DecksCopies(
	ctx context.Context,
	userID string,
	deckIDs []string,
) (map[string][]Copy, error) {
	if err := checkIDs(userID); err != nil {
		return nil, err
	}

	out := map[string][]Copy{}
	if len(deckIDs) == 0 {
		return out, nil
	}

	const q = `
		SELECT copy_id, COALESCE(hash, ''), deck_id::text, slot, status, clone
		FROM keyforge_decks.deck_copies
		WHERE user_id = $1::uuid AND deck_id = ANY($2::uuid[]) AND slot IS NOT NULL AND slot <> ''
		ORDER BY clone, slot, copy_id`

	rows, err := s.pool.Query(ctx, q, userID, deckIDs)
	if err != nil {
		return nil, wrap("read the copies of the decks", err)
	}
	defer rows.Close()

	for rows.Next() {
		var c Copy
		if err := rows.Scan(&c.ID, &c.Hash, &c.DeckID, &c.Slot, &c.Status, &c.Clone); err != nil {
			return nil, wrap("read the copies of the decks", err)
		}

		out[c.DeckID] = append(out[c.DeckID], c)
	}

	return out, wrap("read the copies of the decks", rows.Err())
}
