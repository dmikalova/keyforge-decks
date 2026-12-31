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

	return readPrefs(ctx, s.pool, userID)
}

// prefsSQL reads the deck page settings of a person ($1).
const prefsSQL = `SELECT mine, notes, tags, details, record, location, location_label
	FROM keyforge_decks.view_prefs WHERE user_id = $1::uuid`

// readPrefs reads the deck page settings of a person with db.
func readPrefs(ctx context.Context, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, userID string,
) (ViewPrefs, error) {
	return scanPrefs(db.QueryRow(ctx, prefsSQL, userID))
}

// scanPrefs reads the row of prefsSQL, or gives the default without a row.
func scanPrefs(row pgx.Row) (ViewPrefs, error) {
	var v ViewPrefs

	err := row.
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
