package tracking

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// lockPerson takes the row lock of the account of a person, so the writes of
// one person run one after the other. It reports false for a person without
// an account row (no copies).
func lockPerson(ctx context.Context, tx pgx.Tx, userID string) (bool, error) {
	var id string

	err := tx.QueryRow(ctx,
		`SELECT user_id::text FROM keyforge_decks.accounts WHERE user_id = $1::uuid FOR UPDATE`,
		userID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}

	return err == nil, wrap("lock the person", err)
}

// loadRanges reads the taken ranges of a box in position order.
func loadRanges(ctx context.Context, tx pgx.Tx, userID, box string) ([]Range, error) {
	rows, err := tx.Query(ctx, `
		SELECT lo, hi FROM keyforge_decks.taken_ranges
		WHERE user_id = $1::uuid AND box = $2 ORDER BY lo`, userID, box)
	if err != nil {
		return nil, wrap("read the taken ranges", err)
	}

	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Range, error) {
		var x Range
		err := r.Scan(&x[0], &x[1])

		return x, err
	})

	return out, wrap("read the taken ranges", err)
}

// saveRanges replaces the taken ranges of a box.
func saveRanges(ctx context.Context, tx pgx.Tx, userID, box string, rs []Range) error {
	if _, err := tx.Exec(ctx, `DELETE FROM keyforge_decks.taken_ranges
		WHERE user_id = $1::uuid AND box = $2`, userID, box); err != nil {
		return wrap("keep the taken ranges", err)
	}

	if len(rs) == 0 {
		return nil
	}

	los, his := make([]int, len(rs)), make([]int, len(rs))
	for i, r := range rs {
		los[i], his[i] = r[0], r[1]
	}

	_, err := tx.Exec(ctx, `
		INSERT INTO keyforge_decks.taken_ranges (user_id, box, lo, hi)
		SELECT $1::uuid, $2, x.lo, x.hi FROM unnest($3::int[], $4::int[]) AS x(lo, hi)`,
		userID, box, los, his)

	return wrap("keep the taken ranges", err)
}

// takePosition marks a position taken in the same transaction as the copy
// write. It reports false past a limit.
func takePosition(ctx context.Context, tx pgx.Tx, userID, box string, pos int) (bool, error) {
	rs, err := loadRanges(ctx, tx, userID, box)
	if err != nil {
		return false, err
	}

	if len(rs) == 0 {
		var boxes int

		err := tx.QueryRow(ctx, `SELECT count(DISTINCT box) FROM keyforge_decks.taken_ranges
			WHERE user_id = $1::uuid`, userID).Scan(&boxes)
		if err != nil {
			return false, wrap("count the taken boxes", err)
		}

		if boxes >= MaxTakenBoxes {
			return false, nil
		}
	}

	rs, ok := takeRange(rs, pos)
	if !ok {
		return false, nil
	}

	return true, saveRanges(ctx, tx, userID, box, rs)
}

// releasePosition frees the position of a copy, unless another tracked copy of
// the person is on it. copyID is the copy that is changed or removed.
func releasePosition(ctx context.Context, tx pgx.Tx, userID, copyID, box string, pos int) error {
	var other bool

	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM keyforge_decks.deck_copies
		WHERE user_id = $1::uuid AND box = $2 AND pos = $3 AND copy_id <> $4)`,
		userID, box, pos, copyID).Scan(&other)
	if err != nil {
		return wrap("read the copies on a position", err)
	}

	if other {
		return nil
	}

	rs, err := loadRanges(ctx, tx, userID, box)
	if err != nil {
		return err
	}

	return saveRanges(ctx, tx, userID, box, releaseRange(rs, pos))
}

// Taken returns the taken positions of a person.
func (s *Postgres) Taken(ctx context.Context, userID string) (Taken, error) {
	if err := checkIDs(userID); err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT box, lo, hi FROM keyforge_decks.taken_ranges
		WHERE user_id = $1::uuid ORDER BY box, lo`, userID)
	if err != nil {
		return nil, wrap("read the taken ranges", err)
	}

	defer rows.Close()

	out := Taken{}

	for rows.Next() {
		var (
			box string
			r   Range
		)
		if err := rows.Scan(&box, &r[0], &r[1]); err != nil {
			return nil, wrap("read the taken ranges", err)
		}

		out[box] = append(out[box], r)
	}

	return out, wrap("read the taken ranges", rows.Err())
}

// RebuildTaken makes the taken positions of a person again from their tracked
// copies.
func (s *Postgres) RebuildTaken(ctx context.Context, userID string) (Taken, error) {
	if err := checkIDs(userID); err != nil {
		return nil, err
	}

	out := Taken{}

	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		have, err := lockPerson(ctx, tx, userID)
		if err != nil || !have {
			return err
		}

		if _, err := tx.Exec(ctx, `DELETE FROM keyforge_decks.taken_ranges
			WHERE user_id = $1::uuid`, userID); err != nil {
			return wrap("clear the taken ranges", err)
		}

		rows, err := tx.Query(ctx, `SELECT DISTINCT box, pos FROM keyforge_decks.deck_copies
			WHERE user_id = $1::uuid AND box IS NOT NULL ORDER BY box, pos`, userID)
		if err != nil {
			return wrap("read the tracked copies", err)
		}

		pos := map[string][]int{}

		for rows.Next() {
			var (
				box string
				p   int
			)
			if err := rows.Scan(&box, &p); err != nil {
				rows.Close()

				return wrap("read the tracked copies", err)
			}

			pos[box] = append(pos[box], p)
		}

		if err := rows.Err(); err != nil {
			return wrap("read the tracked copies", err)
		}

		out = buildTaken(pos)

		for box, rs := range out {
			if err := saveRanges(ctx, tx, userID, box, rs); err != nil {
				return err
			}
		}

		return nil
	})

	return out, err
}
