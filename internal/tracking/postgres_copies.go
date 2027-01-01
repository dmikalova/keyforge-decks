package tracking

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// DeckOfHash returns the deck of the copy of a person that has a scan code hash.
// A clone does not answer: its code is not the code of the deck.
func (s *Postgres) DeckOfHash(ctx context.Context, userID, hash string) (string, bool, error) {
	if err := checkIDs(userID); err != nil {
		return "", false, err
	}

	if !ValidHash(hash) {
		return "", false, ErrBadHash
	}

	const q = `
		SELECT deck_id::text FROM keyforge_decks.deck_copies
		WHERE user_id = $1::uuid AND hash = $2 AND deck_id IS NOT NULL AND NOT clone
		ORDER BY copy_id LIMIT 1`

	var deck string

	err := s.pool.QueryRow(ctx, q, userID, hash).Scan(&deck)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}

	if err != nil {
		return "", false, wrap("read the deck of a hash", err)
	}

	return deck, true, nil
}

// Copies returns the copies of a person in copy ID order.
func (s *Postgres) Copies(ctx context.Context, userID, after string, limit int) ([]Copy, error) {
	if err := checkIDs(userID); err != nil {
		return nil, err
	}

	if limit < 1 || (after != "" && !ValidCopyID(after)) {
		return nil, ErrBadCopy
	}

	out := []Copy{}

	err := pgx.BeginTxFunc(
		ctx,
		s.pool,
		pgx.TxOptions{AccessMode: pgx.ReadOnly},
		func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `
				SELECT copy_id, COALESCE(hash, ''), COALESCE(deck_id::text, ''),
					COALESCE(slot, ''), status, clone, COALESCE(clone_n, 0)
				FROM keyforge_decks.deck_copies
				WHERE user_id = $1::uuid AND copy_id > $2 ORDER BY copy_id LIMIT $3`, userID, after, limit)
			if err != nil {
				return wrap("read the copies", err)
			}

			out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Copy, error) {
				c := Copy{History: []CopyRow{}}
				err := r.Scan(
					&c.ID,
					&c.Hash,
					&c.DeckID,
					&c.Slot,
					&c.Status,
					&c.Clone,
					&c.CloneN,
				)

				return c, err
			})
			if err != nil {
				return wrap("read the copies", err)
			}

			byID := make(map[string]int, len(out))
			ids := make([]string, 0, len(out))

			for i, c := range out {
				byID[c.ID] = i
				ids = append(ids, c.ID)
			}

			hist, err := tx.Query(ctx, `
				SELECT copy_id, round(extract(epoch FROM at) * 1000)::bigint,
					COALESCE(slot, ''), status
				FROM keyforge_decks.deck_copy_history
				WHERE user_id = $1::uuid AND copy_id = ANY($2::text[])
				ORDER BY copy_id, at, id`, userID, ids)
			if err != nil {
				return wrap("read the copy history", err)
			}

			defer hist.Close()

			for hist.Next() {
				var (
					id string
					r  CopyRow
				)
				if err := hist.Scan(&id, &r.At, &r.Slot, &r.Status); err != nil {
					return wrap("read the copy history", err)
				}

				if i, ok := byID[id]; ok {
					out[i].History = append(out[i].History, r)
				}
			}

			return wrap("read the copy history", hist.Err())
		},
	)
	if err != nil {
		return nil, err
	}

	return out, nil
}

// SetCopy keeps a copy of a person and adds its new history rows. A new slot
// is also the location text of the deck (copyText). The check of MaxCopies is
// not atomic: two writes at once can pass it together.
func (s *Postgres) SetCopy(ctx context.Context, p Person, c Copy) error {
	if err := checkIDs(p.ID); err != nil {
		return err
	}

	c, err := checkCopy(c)
	if err != nil {
		return err
	}

	if err := s.ensureLocations(ctx, p.ID); err != nil {
		return err
	}

	return s.write(ctx, p, func(tx pgx.Tx) error {
		// The write took the row lock of the person: the text changes one
		// write at a time.
		if err := copyText(ctx, tx, p.ID, &c); err != nil {
			return err
		}

		const upsert = `
			INSERT INTO keyforge_decks.deck_copies
				(user_id, copy_id, hash, deck_id, slot, status, clone, clone_n)
			SELECT $1::uuid, $2, NULLIF($3, ''), NULLIF($4, '')::uuid, NULLIF($5, ''), $6, $7,
				NULLIF($9::integer, 0)
			WHERE EXISTS (SELECT 1 FROM keyforge_decks.deck_copies
					WHERE user_id = $1::uuid AND copy_id = $2)
				OR (SELECT count(*) FROM keyforge_decks.deck_copies WHERE user_id = $1::uuid) < $8
			ON CONFLICT (user_id, copy_id) DO UPDATE
			SET hash = EXCLUDED.hash, deck_id = EXCLUDED.deck_id, slot = EXCLUDED.slot,
				status = EXCLUDED.status, clone = EXCLUDED.clone, clone_n = EXCLUDED.clone_n,
				updated_at = now()`

		tag, err := tx.Exec(ctx, upsert, p.ID, c.ID, c.Hash, c.DeckID, c.Slot, c.Status, c.Clone,
			MaxCopies, c.CloneN)
		if err != nil {
			return wrap("keep the copy", err)
		}

		if tag.RowsAffected() == 0 {
			return ErrTooManyCopy
		}

		if len(c.History) > 0 {
			ats := make([]time.Time, 0, len(c.History))
			slots := make([]string, 0, len(c.History))
			statuses := make([]string, 0, len(c.History))

			for _, r := range c.History {
				ats = append(ats, time.UnixMilli(r.At).UTC())
				slots = append(slots, r.Slot)
				statuses = append(statuses, r.Status)
			}

			const rows = `
				INSERT INTO keyforge_decks.deck_copy_history (user_id, copy_id, at, slot, status)
				SELECT $1::uuid, $2, h.at, NULLIF(h.slot, ''), h.status
				FROM unnest($3::timestamptz[], $4::text[], $5::text[]) AS h(at, slot, status)
				ON CONFLICT DO NOTHING`
			if _, err := tx.Exec(ctx, rows, p.ID, c.ID, ats, slots, statuses); err != nil {
				return wrap("keep the copy history", err)
			}
		}

		const trim = `
			DELETE FROM keyforge_decks.deck_copy_history
			WHERE id IN (SELECT id FROM keyforge_decks.deck_copy_history
				WHERE user_id = $1::uuid AND copy_id = $2 ORDER BY at DESC, id DESC OFFSET $3)`
		_, err = tx.Exec(ctx, trim, p.ID, c.ID, MaxCopyHistory)

		return wrap("trim the copy history", err)
	})
}

// DeleteCopy removes a copy of a person. Its location text goes too, if it is
// still the slot of the copy.
func (s *Postgres) DeleteCopy(ctx context.Context, userID, copyID string) error {
	if err := checkIDs(userID); err != nil {
		return err
	}

	if !ValidCopyID(copyID) {
		return ErrBadCopy
	}

	if err := s.ensureLocations(ctx, userID); err != nil {
		return err
	}

	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		have, err := lockPerson(ctx, tx, userID)
		if err != nil || !have {
			return err
		}

		var (
			old  Copy
			deck *string
			slot *string
		)

		err = tx.QueryRow(ctx, `DELETE FROM keyforge_decks.deck_copies
			WHERE user_id = $1::uuid AND copy_id = $2
			RETURNING deck_id::text, slot, clone, COALESCE(clone_n, 0)`, userID, copyID).
			Scan(&deck, &slot, &old.Clone, &old.CloneN)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}

		if err != nil {
			return wrap("remove the copy", err)
		}

		if deck == nil || slot == nil || *slot == "" {
			return nil
		}

		old.DeckID, old.Slot = *deck, *slot

		if key := copyKey(old); key != "" {
			return clearText(ctx, tx, userID, old.DeckID, key, old.Slot)
		}

		return nil
	})
}

// exportCopies reads the copies of a person for the export.
func exportCopies(ctx context.Context, tx pgx.Tx, userID string) ([]ExportCopy, error) {
	out, err := exportRows(ctx, tx, `
		SELECT copy_id, COALESCE(hash, ''), COALESCE(deck_id::text, ''), COALESCE(slot, ''),
			status, clone, updated_at
		FROM keyforge_decks.deck_copies WHERE user_id = $1 ORDER BY copy_id`, userID,
		func(r pgx.CollectableRow) (ExportCopy, error) {
			c := ExportCopy{History: []ExportCopyRow{}}
			err := r.Scan(&c.CopyID, &c.Hash, &c.DeckID, &c.Slot, &c.Status, &c.Clone,
				&c.UpdatedAt)

			return c, err
		})
	if err != nil {
		return nil, err
	}

	byID := make(map[string]int, len(out))
	for i, c := range out {
		byID[c.CopyID] = i
	}

	rows, err := tx.Query(ctx, `
		SELECT copy_id, at, COALESCE(slot, ''), status
		FROM keyforge_decks.deck_copy_history
		WHERE user_id = $1 ORDER BY copy_id, at, id`, userID)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	for rows.Next() {
		var (
			id string
			r  ExportCopyRow
		)
		if err := rows.Scan(&id, &r.At, &r.Slot, &r.Status); err != nil {
			return nil, err
		}

		if i, ok := byID[id]; ok {
			out[i].History = append(out[i].History, r)
		}
	}

	return out, rows.Err()
}
