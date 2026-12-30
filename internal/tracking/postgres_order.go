package tracking

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ListOrder returns the keys of a list in the order of the person, or nil.
func (s *Postgres) ListOrder(ctx context.Context, userID, kind string) ([]string, error) {
	if err := checkIDs(userID); err != nil {
		return nil, err
	}

	if _, err := checkOrder(kind, nil); err != nil {
		return nil, err
	}

	const q = `SELECT keys FROM keyforge_decks.list_orders WHERE user_id = $1::uuid AND kind = $2`

	var keys []string

	err := s.pool.QueryRow(ctx, q, userID, kind).Scan(&keys)
	if err == pgx.ErrNoRows {
		return nil, nil
	}

	return keys, wrap("read the list order", err)
}

// SetListOrder keeps the order of a list of a person.
func (s *Postgres) SetListOrder(ctx context.Context, p Person, kind string, keys []string) error {
	if err := checkIDs(p.ID); err != nil {
		return err
	}

	keys, err := checkOrder(kind, keys)
	if err != nil {
		return err
	}

	return s.write(ctx, p, func(tx pgx.Tx) error {
		const q = `
			INSERT INTO keyforge_decks.list_orders (user_id, kind, keys)
			VALUES ($1::uuid, $2, $3)
			ON CONFLICT (user_id, kind) DO UPDATE SET keys = EXCLUDED.keys, updated_at = now()`
		_, err := tx.Exec(ctx, q, p.ID, kind, keys)

		return wrap("keep the list order", err)
	})
}

// moveOrderKey keeps the place of a renamed item in the order of its list.
func moveOrderKey(ctx context.Context, db interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}, userID, kind, from, to string,
) error {
	const q = `
		UPDATE keyforge_decks.list_orders SET keys = array_replace(keys, $3, $4)
		WHERE user_id = $1::uuid AND kind = $2 AND $3 = ANY (keys)`
	_, err := db.Exec(ctx, q, userID, kind, from, to)

	return wrap("keep the place of the renamed item", err)
}
