package tracking

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/query"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Postgres is the Store in the keyforge_decks schema. CI applies
// db/schema.hcl before the deploy.
type Postgres struct {
	pool *pgxpool.Pool
	// plain has the people whose location texts are plain texts already
	// (ensureLocations).
	plain sync.Map
}

// Open connects to the keyforge_decks schema through the transaction pooler
// of Supabase.
func Open(ctx context.Context, url string) (*Postgres, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("tracking: parse the database URL: %w", err)
	}

	// The transaction pooler gives each statement another backend, so a
	// prepared statement of one is not on the next.
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	cfg.ConnConfig.StatementCacheCapacity = 0
	cfg.ConnConfig.DescriptionCacheCapacity = 0
	cfg.MaxConns = 4
	cfg.MaxConnIdleTime = time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("tracking: connect: %w", err)
	}

	return &Postgres{pool: pool}, nil
}

// Close closes the pool.
func (s *Postgres) Close() { s.pool.Close() }

// Deck returns the data of a person on a deck.
func (s *Postgres) Deck(ctx context.Context, userID, deckID string) (Deck, error) {
	if err := checkIDs(userID, deckID); err != nil {
		return Deck{}, err
	}

	const q = `
		SELECT
			EXISTS (SELECT 1 FROM keyforge_decks.marks WHERE user_id = $1 AND deck_id = $2),
			COALESCE((SELECT body FROM keyforge_decks.notes WHERE user_id = $1 AND deck_id = $2), ''),
			COALESCE((SELECT array_agg(COALESCE(label, tag) ORDER BY tag, COALESCE(label, tag))
				FROM keyforge_decks.tags WHERE user_id = $1 AND deck_id = $2), '{}')`

	var d Deck
	if err := s.pool.QueryRow(ctx, q, userID, deckID).Scan(&d.Mine, &d.Note, &d.Tags); err != nil {
		return Deck{}, fmt.Errorf("tracking: read the deck: %w", err)
	}

	if len(d.Tags) == 0 {
		d.Tags = nil
	}

	return d, nil
}

// Decks returns the marks, notes and tags of a person on a list of decks.
func (s *Postgres) Decks(
	ctx context.Context,
	userID string,
	deckIDs []string,
) (map[string]Deck, error) {
	if err := checkIDs(append([]string{userID}, deckIDs...)...); err != nil {
		return nil, err
	}

	if len(deckIDs) == 0 {
		return nil, nil
	}

	rows, err := s.pool.Query(ctx, decksSQL, userID, deckIDs)
	if err != nil {
		return nil, fmt.Errorf("tracking: read the decks: %w", err)
	}

	return scanDecks(rows)
}

// decksSQL reads the marks, notes and tags of a person ($1) on decks ($2).
const decksSQL = `
		SELECT deck_id::text, max(body), COALESCE(array_agg(tag ORDER BY tkey, tag) FILTER (WHERE tag IS NOT NULL), '{}'),
			bool_or(mine)
		FROM (
			SELECT deck_id, body, NULL::text AS tag, NULL::text AS tkey, false AS mine FROM keyforge_decks.notes
			WHERE user_id = $1 AND deck_id = ANY($2::uuid[])
			UNION ALL
			SELECT deck_id, NULL, COALESCE(label, tag), tag, false FROM keyforge_decks.tags
			WHERE user_id = $1 AND deck_id = ANY($2::uuid[])
			UNION ALL
			SELECT deck_id, NULL, NULL, NULL, true FROM keyforge_decks.marks
			WHERE user_id = $1 AND deck_id = ANY($2::uuid[])
		) AS d
		GROUP BY deck_id`

// scanDecks reads the rows of decksSQL.
func scanDecks(rows pgx.Rows) (map[string]Deck, error) {
	defer rows.Close()

	out := map[string]Deck{}

	for rows.Next() {
		var (
			id   string
			note *string
			d    Deck
		)

		if err := rows.Scan(&id, &note, &d.Tags, &d.Mine); err != nil {
			return nil, fmt.Errorf("tracking: read the decks: %w", err)
		}

		if note != nil {
			d.Note = *note
		}

		if len(d.Tags) == 0 {
			d.Tags = nil
		}

		out[id] = d
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("tracking: read the decks: %w", err)
	}

	return out, nil
}

// write runs fn in a transaction after it keeps the account row of the
// person, with the newest name.
func (s *Postgres) write(ctx context.Context, p Person, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		const q = `
			INSERT INTO keyforge_decks.accounts (user_id, name, username, avatar, locations_plain)
			VALUES ($1, $2, NULLIF($3, ''), NULLIF($4, ''), true)
			ON CONFLICT (user_id) DO UPDATE
			SET name = EXCLUDED.name, username = EXCLUDED.username, avatar = EXCLUDED.avatar,
				updated_at = now()`
		if _, err := tx.Exec(ctx, q, p.ID, name(p.Name), p.Username, p.Avatar); err != nil {
			return wrap("keep the account", err)
		}

		return fn(tx)
	})
}

// SetMine marks a deck as the person's, or removes the mark.
func (s *Postgres) SetMine(ctx context.Context, p Person, deckID string, mine bool) error {
	if err := checkIDs(p.ID, deckID); err != nil {
		return err
	}

	return s.write(ctx, p, func(tx pgx.Tx) error {
		if !mine {
			const q = `DELETE FROM keyforge_decks.marks WHERE user_id = $1 AND deck_id = $2`
			_, err := tx.Exec(ctx, q, p.ID, deckID)

			return wrap("remove the mark", err)
		}

		const count = `
			SELECT count(*), bool_or(deck_id = $2)
			FROM keyforge_decks.marks WHERE user_id = $1`

		var (
			n    int
			have *bool
		)

		if err := tx.QueryRow(ctx, count, p.ID, deckID).Scan(&n, &have); err != nil {
			return wrap("count the marks", err)
		}

		if have != nil && *have {
			return nil
		}

		if n >= MaxMine {
			return ErrTooMany
		}

		const q = `
			INSERT INTO keyforge_decks.marks (user_id, deck_id) VALUES ($1, $2)
			ON CONFLICT DO NOTHING`
		_, err := tx.Exec(ctx, q, p.ID, deckID)

		return wrap("mark the deck", err)
	})
}

// SetNote keeps the note of a person on a deck.
func (s *Postgres) SetNote(ctx context.Context, p Person, deckID, note string) error {
	if err := checkIDs(p.ID, deckID); err != nil {
		return err
	}

	n, err := CheckNote(note)
	if err != nil {
		return err
	}

	return s.write(ctx, p, func(tx pgx.Tx) error {
		if n == "" {
			const q = `DELETE FROM keyforge_decks.notes WHERE user_id = $1 AND deck_id = $2`
			_, err := tx.Exec(ctx, q, p.ID, deckID)

			return wrap("remove the note", err)
		}

		const q = `
			INSERT INTO keyforge_decks.notes (user_id, deck_id, body) VALUES ($1, $2, $3)
			ON CONFLICT (user_id, deck_id) DO UPDATE SET body = EXCLUDED.body, updated_at = now()`
		_, err := tx.Exec(ctx, q, p.ID, deckID, n)

		return wrap("keep the note", err)
	})
}

// AddTag adds a tag of a person to a deck.
func (s *Postgres) AddTag(ctx context.Context, p Person, deckID, tag string) error {
	return s.addTag(ctx, p, deckID, tag, true)
}

// PickTag adds a tag that the person picked from their list to a deck. It
// keeps the label that the store has for the key.
func (s *Postgres) PickTag(ctx context.Context, p Person, deckID, tag string) error {
	return s.addTag(ctx, p, deckID, tag, false)
}

func (s *Postgres) addTag(ctx context.Context, p Person, deckID, tag string, typed bool) error {
	if err := checkIDs(p.ID, deckID); err != nil {
		return err
	}

	label, err := TagLabel(tag)
	if err != nil {
		return err
	}

	t := TagKey(label)

	return s.write(ctx, p, func(tx pgx.Tx) error {
		// The label is the form that the person typed last, on all the decks.
		// A tag that they picked from their list does not change it.
		if typed {
			const relabel = `UPDATE keyforge_decks.tags SET label = $3
				WHERE user_id = $1 AND tag = $2 AND label IS DISTINCT FROM $3`
			if _, err := tx.Exec(ctx, relabel, p.ID, t, label); err != nil {
				return wrap("relabel the tag", err)
			}
		}

		const count = `
			SELECT
				count(*) FILTER (WHERE deck_id = $2),
				bool_or(deck_id = $2 AND tag = $3),
				count(DISTINCT tag),
				bool_or(tag = $3)
			FROM keyforge_decks.tags WHERE user_id = $1`

		var (
			onDeck, names int
			have, used    *bool
		)

		if err := tx.QueryRow(ctx, count, p.ID, deckID, t).
			Scan(&onDeck, &have, &names, &used); err != nil {
			return wrap("count the tags", err)
		}

		switch {
		case have != nil && *have:
			return nil
		case onDeck >= MaxDeckTags:
			return ErrDeckTags
		case (used == nil || !*used) && names >= MaxTags:
			return ErrTooManyTag
		}

		const q = `
			INSERT INTO keyforge_decks.tags (user_id, deck_id, tag, label)
			VALUES ($1, $2, $3, COALESCE(
				(SELECT COALESCE(label, tag) FROM keyforge_decks.tags
					WHERE user_id = $1 AND tag = $3 LIMIT 1), $4))
			ON CONFLICT DO NOTHING`
		_, err := tx.Exec(ctx, q, p.ID, deckID, t, label)

		return wrap("add the tag", err)
	})
}

// RemoveTag removes a tag of a person from a deck. A tag that cannot exist
// is already gone.
func (s *Postgres) RemoveTag(ctx context.Context, userID, deckID, tag string) error {
	if err := checkIDs(userID, deckID); err != nil {
		return err
	}

	t, bad := NormalizeTag(tag)
	if bad != nil {
		return nil
	}

	const q = `DELETE FROM keyforge_decks.tags WHERE user_id = $1 AND deck_id = $2 AND tag = $3`
	_, err := s.pool.Exec(ctx, q, userID, deckID, t)

	return wrap("remove the tag", err)
}

// Tags returns the tags of a person by name.
func (s *Postgres) Tags(ctx context.Context, userID string) ([]Tag, error) {
	if err := checkIDs(userID); err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx, tagsSQL, userID)
	if err != nil {
		return nil, wrap("read the tags", err)
	}

	return scanTags(rows)
}

// tagsSQL reads the tags of a person ($1) by name.
const tagsSQL = `
		SELECT max(COALESCE(label, tag)), count(*) FROM keyforge_decks.tags WHERE user_id = $1
		GROUP BY tag ORDER BY tag`

// scanTags reads the rows of tagsSQL.
func scanTags(rows pgx.Rows) ([]Tag, error) {
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Tag, error) {
		var t Tag
		err := r.Scan(&t.Name, &t.Decks)

		return t, err
	})

	return out, wrap("read the tags", err)
}

// Match returns the decks of a user term for a person. A tag that cannot
// exist matches no deck.
func (s *Postgres) Match(
	ctx context.Context,
	userID string,
	t deckindex.UserTerm,
) ([]string, error) {
	if err := checkIDs(userID); err != nil {
		return nil, err
	}

	var (
		q    string
		args = []any{userID}
	)

	switch t.Field {
	case query.FlagField:
		q = `SELECT deck_id::text FROM keyforge_decks.marks WHERE user_id = $1`
	case deckindex.FieldTag:
		tag, bad := NormalizeTag(t.Value)
		if bad != nil {
			return nil, nil
		}

		q = `SELECT deck_id::text FROM keyforge_decks.tags WHERE user_id = $1 AND tag = $2`
		args = append(args, tag)
	case deckindex.FieldNote:
		// strpos has no wildcards, so a % or a _ in the text matches itself.
		q = `SELECT deck_id::text FROM keyforge_decks.notes
			WHERE user_id = $1 AND strpos(lower(body), lower($2)) > 0`
		args = append(args, t.Value)
	default:
		name, ok := customName(t)
		if !ok {
			return nil, nil
		}

		// my.location is the built-in Location field, unless the person made
		// a detail of that name before: then the detail keeps it.
		if IsLocationKey(name) {
			var custom bool

			err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM keyforge_decks.fields
				WHERE user_id = $1::uuid AND name = $2)`, userID, name).Scan(&custom)
			if err != nil {
				return nil, wrap("match the decks", err)
			}

			if !custom {
				// A number compare has no meaning for a slot.
				if t.Count {
					return nil, nil
				}

				return s.matchLocationTexts(ctx, userID, name, string(t.Op), t.Value)
			}
		}

		if q, args = matchField(userID, t); q == "" {
			return nil, nil
		}
	}

	rows, err := s.pool.Query(ctx, q+` ORDER BY deck_id`, args...)
	if err != nil {
		return nil, wrap("match the decks", err)
	}

	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(out) == 0 {
		return nil, wrap("match the decks", err)
	}

	return out, nil
}

// Owners returns the people who marked a deck and share their decks.
func (s *Postgres) Owners(ctx context.Context, deckID string, limit int) ([]Owner, int, error) {
	if err := checkIDs(deckID); err != nil {
		return nil, 0, err
	}

	const q = `
		SELECT a.user_id::text, a.name, a.username, COALESCE(a.avatar, ''), count(*) OVER ()
		FROM keyforge_decks.marks m
		JOIN keyforge_decks.accounts a ON a.user_id = m.user_id
		WHERE m.deck_id = $1 AND a.share AND a.username IS NOT NULL
		ORDER BY m.created_at, a.user_id
		LIMIT $2`

	rows, err := s.pool.Query(ctx, q, deckID, max(limit, 1))
	if err != nil {
		return nil, 0, wrap("read the owners", err)
	}
	defer rows.Close()

	var (
		out   []Owner
		total int
	)

	for rows.Next() {
		var o Owner
		if err := rows.Scan(&o.ID, &o.Name, &o.Username, &o.Avatar, &total); err != nil {
			return nil, 0, wrap("read the owners", err)
		}

		out = append(out, o)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, wrap("read the owners", err)
	}

	return out[:min(max(limit, 0), len(out))], total, nil
}

// Profile returns the public part of a person.
func (s *Postgres) Profile(ctx context.Context, userID string) (Profile, bool, error) {
	if err := checkIDs(userID); err != nil {
		return Profile{}, false, err
	}

	const q = `
		SELECT name, COALESCE(username, ''), share,
			(SELECT count(*) FROM keyforge_decks.marks WHERE user_id = $1)
		FROM keyforge_decks.accounts WHERE user_id = $1`

	var p Profile

	err := s.pool.QueryRow(ctx, q, userID).Scan(&p.Name, &p.Username, &p.Share, &p.Decks)
	if errors.Is(err, pgx.ErrNoRows) {
		return Profile{}, false, nil
	}

	if err != nil {
		return Profile{}, false, wrap("read the profile", err)
	}

	return p, true, nil
}

// SetShare turns the sharing of the person's decks on or off.
func (s *Postgres) SetShare(ctx context.Context, p Person, share bool) error {
	if err := checkIDs(p.ID); err != nil {
		return err
	}

	if share && p.Username == "" {
		return ErrNoUsername
	}

	return s.write(ctx, p, func(tx pgx.Tx) error {
		const q = `UPDATE keyforge_decks.accounts SET share = $2 WHERE user_id = $1`
		_, err := tx.Exec(ctx, q, p.ID, share)

		return wrap("keep the sharing", err)
	})
}

// KeepPerson keeps the newest name and user name of a person who has data.
func (s *Postgres) KeepPerson(ctx context.Context, p Person) error {
	if err := checkIDs(p.ID); err != nil {
		return err
	}

	const q = `
		UPDATE keyforge_decks.accounts
		SET name = $2, username = NULLIF($3, ''), avatar = NULLIF($4, ''), updated_at = now()
		WHERE user_id = $1 AND (name, COALESCE(username, ''), COALESCE(avatar, ''))
			IS DISTINCT FROM ($2, $3, $4)`
	_, err := s.pool.Exec(ctx, q, p.ID, name(p.Name), p.Username, p.Avatar)

	return wrap("keep the person", err)
}

// Shared returns the person with a user name who shares their decks. Two
// rows can have the same user name after a rename on the login service:
// the newest write wins.
func (s *Postgres) Shared(ctx context.Context, username string) (string, Profile, bool, error) {
	const q = `
		SELECT a.user_id::text, a.name, a.username, a.share,
			(SELECT count(*) FROM keyforge_decks.marks m WHERE m.user_id = a.user_id)
		FROM keyforge_decks.accounts a
		WHERE lower(a.username) = lower($1) AND a.share
		ORDER BY a.updated_at DESC
		LIMIT 1`

	var (
		id string
		p  Profile
	)

	err := s.pool.QueryRow(ctx, q, username).Scan(&id, &p.Name, &p.Username, &p.Share, &p.Decks)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", Profile{}, false, nil
	}

	if err != nil {
		return "", Profile{}, false, wrap("read the shared person", err)
	}

	return id, p, true, nil
}

// Delete removes all the data of a person. The marks, the notes and the
// tags go with the account row (ON DELETE CASCADE).
func (s *Postgres) Delete(ctx context.Context, userID string) error {
	if err := checkIDs(userID); err != nil {
		return err
	}

	const q = `DELETE FROM keyforge_decks.accounts WHERE user_id = $1`
	_, err := s.pool.Exec(ctx, q, userID)

	// A new account of this person starts plain (write), and the cache of this
	// instance must not outlive the account.
	s.plain.Delete(userID)

	return wrap("delete the account", err)
}

// wrap adds the step to a database error.
func wrap(step string, err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("tracking: %s: %w", step, err)
}

// Export returns all the data of a person. One read-only transaction keeps
// the lists consistent with each other.
func (s *Postgres) Export(ctx context.Context, userID string) (Export, error) {
	if err := checkIDs(userID); err != nil {
		return Export{}, err
	}

	if err := s.ensureLocations(ctx, userID); err != nil {
		return Export{}, err
	}

	out := emptyExport()

	err := pgx.BeginTxFunc(
		ctx,
		s.pool,
		pgx.TxOptions{AccessMode: pgx.ReadOnly},
		func(tx pgx.Tx) error {
			const account = `
			SELECT name, share, created_at, updated_at
			FROM keyforge_decks.accounts WHERE user_id = $1`

			var a ExportAccount

			err := tx.QueryRow(ctx, account, userID).
				Scan(&a.Name, &a.Share, &a.CreatedAt, &a.UpdatedAt)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}

			if err != nil {
				return wrap("export the account", err)
			}

			out.Account = &a

			if out.Marks, err = exportRows(ctx, tx, `
			SELECT deck_id::text, source, created_at FROM keyforge_decks.marks
			WHERE user_id = $1 ORDER BY deck_id`, userID,
				func(r pgx.CollectableRow) (ExportMark, error) {
					var m ExportMark
					err := r.Scan(&m.DeckID, &m.Source, &m.CreatedAt)

					return m, err
				}); err != nil {
				return wrap("export the marks", err)
			}

			if out.Notes, err = exportRows(ctx, tx, `
			SELECT deck_id::text, body, updated_at FROM keyforge_decks.notes
			WHERE user_id = $1 ORDER BY deck_id`, userID,
				func(r pgx.CollectableRow) (ExportNote, error) {
					var n ExportNote
					err := r.Scan(&n.DeckID, &n.Body, &n.UpdatedAt)

					return n, err
				}); err != nil {
				return wrap("export the notes", err)
			}

			if out.Tags, err = exportRows(ctx, tx, `
			SELECT deck_id::text, COALESCE(label, tag), created_at FROM keyforge_decks.tags
			WHERE user_id = $1 ORDER BY deck_id, tag`, userID,
				func(r pgx.CollectableRow) (ExportTag, error) {
					var t ExportTag
					err := r.Scan(&t.DeckID, &t.Tag, &t.CreatedAt)

					return t, err
				}); err != nil {
				return wrap("export the tags", err)
			}

			if out.Fields, err = exportRows(ctx, tx, `
			SELECT COALESCE(NULLIF(label, ''), name), name, kind, created_at FROM keyforge_decks.fields
			WHERE user_id = $1 ORDER BY name`, userID,
				func(r pgx.CollectableRow) (ExportField, error) {
					var f ExportField
					err := r.Scan(&f.Name, &f.Key, &f.Kind, &f.CreatedAt)

					return f, err
				}); err != nil {
				return wrap("export the fields", err)
			}

			if out.FieldValues, err = exportRows(ctx, tx, `
			SELECT deck_id::text, name, num, body, updated_at FROM keyforge_decks.field_values
			WHERE user_id = $1 ORDER BY deck_id, name`, userID,
				func(r pgx.CollectableRow) (ExportFieldValue, error) {
					var v ExportFieldValue
					err := r.Scan(&v.DeckID, &v.Field, &v.Number, &v.Text, &v.UpdatedAt)

					return v, err
				}); err != nil {
				return wrap("export the field values", err)
			}

			if out.AmasserSettings, err = amasserSettings(ctx, tx, userID); err != nil {
				return err
			}

			if out.LocationTexts, err = exportRows(ctx, tx, `
			SELECT deck_id::text, field, body, updated_at
			FROM keyforge_decks.location_texts
			WHERE user_id = $1 ORDER BY deck_id, field`, userID,
				func(r pgx.CollectableRow) (ExportLocationText, error) {
					var v ExportLocationText
					err := r.Scan(&v.DeckID, &v.Field, &v.Body, &v.UpdatedAt)

					return v, err
				}); err != nil {
				return wrap("export the location texts", err)
			}

			if err := exportRecords(ctx, tx, userID, &out); err != nil {
				return err
			}

			if out.Copies, err = exportCopies(ctx, tx, userID); err != nil {
				return wrap("export the copies", err)
			}

			if p, err := readPrefs(ctx, tx, userID); err != nil {
				return err
			} else if has, err := hasPrefs(ctx, tx, userID); err != nil {
				return err
			} else if has {
				out.Prefs = exportPrefs(p)
			}

			return nil
		},
	)
	if err != nil {
		return Export{}, err
	}

	return out, nil
}

// exportRows reads the rows of one list of an export. No rows give an
// empty list, not nil.
func exportRows[T any](
	ctx context.Context,
	tx pgx.Tx,
	q, userID string,
	scan pgx.RowToFunc[T],
) ([]T, error) {
	rows, err := tx.Query(ctx, q, userID)
	if err != nil {
		return nil, err
	}

	out, err := pgx.CollectRows(rows, scan)
	if out == nil {
		out = []T{}
	}

	return out, err
}

// RenameTag gives a tag of a person a new name on all its decks. A deck
// that has both names keeps one.
func (s *Postgres) RenameTag(ctx context.Context, userID, tag, to string) error {
	if err := checkIDs(userID); err != nil {
		return err
	}

	from, err := NormalizeTag(tag)
	if err != nil {
		return err
	}

	label, err := TagLabel(to)
	if err != nil {
		return err
	}

	t := TagKey(label)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return wrap("start the rename", err)
	}

	defer func() { _ = tx.Rollback(ctx) }()

	// A new case of the same tag changes the label only.
	if from != t {
		const add = `
			INSERT INTO keyforge_decks.tags (user_id, deck_id, tag, label)
			SELECT user_id, deck_id, $3, $4 FROM keyforge_decks.tags WHERE user_id = $1 AND tag = $2
			ON CONFLICT DO NOTHING`
		if _, err := tx.Exec(ctx, add, userID, from, t, label); err != nil {
			return wrap("add the new tag", err)
		}

		const drop = `DELETE FROM keyforge_decks.tags WHERE user_id = $1 AND tag = $2`
		if _, err := tx.Exec(ctx, drop, userID, from); err != nil {
			return wrap("remove the old tag", err)
		}

		if err := moveOrderKey(ctx, tx, userID, OrderTag, from, t); err != nil {
			return err
		}
	}

	const relabel = `UPDATE keyforge_decks.tags SET label = $3
		WHERE user_id = $1 AND tag = $2 AND label IS DISTINCT FROM $3`
	if _, err := tx.Exec(ctx, relabel, userID, t, label); err != nil {
		return wrap("relabel the tag", err)
	}

	return wrap("commit the rename", tx.Commit(ctx))
}

// DeleteTag removes a tag of a person from all its decks.
func (s *Postgres) DeleteTag(ctx context.Context, userID, tag string) error {
	if err := checkIDs(userID); err != nil {
		return err
	}

	t, bad := NormalizeTag(tag)
	if bad != nil {
		return nil
	}

	const q = `DELETE FROM keyforge_decks.tags WHERE user_id = $1 AND tag = $2`
	_, err := s.pool.Exec(ctx, q, userID, t)

	return wrap("delete the tag", err)
}

// AddMarks marks decks as the person's, with a source that is not the site.
func (s *Postgres) AddMarks(ctx context.Context, p Person, deckIDs []string, source string) error {
	if err := checkIDs(p.ID); err != nil {
		return err
	}

	ids, err := checkMarks(deckIDs, source)
	if err != nil {
		return err
	}

	if len(ids) == 0 {
		return nil
	}

	return s.write(ctx, p, func(tx pgx.Tx) error {
		const count = `
			SELECT
				(SELECT count(*) FROM keyforge_decks.marks WHERE user_id = $1),
				(SELECT count(*) FROM unnest($2::uuid[]) AS d(id) WHERE NOT EXISTS (
					SELECT 1 FROM keyforge_decks.marks m WHERE m.user_id = $1 AND m.deck_id = d.id))`

		var have, added int
		if err := tx.QueryRow(ctx, count, p.ID, ids).Scan(&have, &added); err != nil {
			return wrap("count the marks", err)
		}

		if have+added > MaxMine {
			return ErrTooMany
		}

		const q = `
			INSERT INTO keyforge_decks.marks (user_id, deck_id, source)
			SELECT $1, d, $3 FROM unnest($2::uuid[]) AS d
			ON CONFLICT DO NOTHING`
		_, err := tx.Exec(ctx, q, p.ID, ids, source)

		return wrap("add the marks", err)
	})
}

// RemoveMarks removes the marks of a person on the decks, whatever their
// source.
func (s *Postgres) RemoveMarks(ctx context.Context, userID string, deckIDs []string) error {
	if err := checkIDs(userID); err != nil {
		return err
	}

	ids, err := checkDeckIDs(deckIDs)
	if err != nil || len(ids) == 0 {
		return err
	}

	const q = `
		DELETE FROM keyforge_decks.marks
		WHERE user_id = $1 AND deck_id = ANY($2::uuid[])`
	_, err = s.pool.Exec(ctx, q, userID, ids)

	return wrap("remove the marks", err)
}

// SetDecks sets the note and all the tags of a person on each deck, in one
// transaction with a few statements for all the decks.
func (s *Postgres) SetDecks(ctx context.Context, p Person, edits []Edit) error {
	if err := checkIDs(p.ID); err != nil {
		return err
	}

	edits, err := checkEdits(edits)
	if err != nil || len(edits) == 0 {
		return err
	}

	var all, empty, noteIDs, notes, tagIDs, tagKeys, tags []string

	for _, e := range edits {
		all = append(all, e.DeckID)

		if e.Note == "" {
			empty = append(empty, e.DeckID)
		} else {
			noteIDs, notes = append(noteIDs, e.DeckID), append(notes, e.Note)
		}

		for _, t := range e.Tags {
			tagIDs, tagKeys, tags = append(tagIDs, e.DeckID), append(tagKeys, TagKey(t)),
				append(tags, t)
		}
	}

	return s.write(ctx, p, func(tx pgx.Tx) error {
		steps := []struct {
			step string
			q    string
			args []any
		}{
			{"remove the notes", `
				DELETE FROM keyforge_decks.notes WHERE user_id = $1 AND deck_id = ANY($2::uuid[])`,
				[]any{p.ID, empty}},
			// A note with the same text keeps its time.
			{"keep the notes", `
				INSERT INTO keyforge_decks.notes (user_id, deck_id, body)
				SELECT $1, d, b FROM unnest($2::uuid[], $3::text[]) AS x(d, b)
				ON CONFLICT (user_id, deck_id) DO UPDATE SET body = EXCLUDED.body, updated_at = now()
				WHERE notes.body <> EXCLUDED.body`,
				[]any{p.ID, noteIDs, notes}},
			// The sync is not typing: a tag that the person has keeps its label,
			// and only a new tag takes the text of the request. The add comes
			// before the remove, so a tag that moves to another deck keeps it.
			{"add the tags", `
				INSERT INTO keyforge_decks.tags (user_id, deck_id, tag, label)
				SELECT $1, d, tag, COALESCE(
					(SELECT COALESCE(t.label, t.tag) FROM keyforge_decks.tags t
						WHERE t.user_id = $1 AND t.tag = x.tag LIMIT 1), x.label)
				FROM unnest($2::uuid[], $3::text[], $4::text[]) AS x(d, tag, label)
				ON CONFLICT DO NOTHING`,
				[]any{p.ID, tagIDs, tagKeys, tags}},
			{"remove the tags", `
				DELETE FROM keyforge_decks.tags t
				WHERE t.user_id = $1 AND t.deck_id = ANY($2::uuid[]) AND NOT EXISTS (
					SELECT 1 FROM unnest($3::uuid[], $4::text[]) AS x(d, tag)
					WHERE x.d = t.deck_id AND x.tag = t.tag)`,
				[]any{p.ID, all, tagIDs, tagKeys}},
		}

		for _, st := range steps {
			if _, err := tx.Exec(ctx, st.q, st.args...); err != nil {
				return wrap(st.step, err)
			}
		}

		const count = `SELECT count(DISTINCT tag) FROM keyforge_decks.tags WHERE user_id = $1`

		var names int
		if err := tx.QueryRow(ctx, count, p.ID).Scan(&names); err != nil {
			return wrap("count the tags", err)
		}

		if names > MaxTags {
			return ErrTooManyTag
		}

		return nil
	})
}

// AmasserSettings returns the settings of the Amasser extension of a person.
func (s *Postgres) AmasserSettings(ctx context.Context, userID string) ([]byte, error) {
	if err := checkIDs(userID); err != nil {
		return nil, err
	}

	var out []byte

	err := pgx.BeginTxFunc(
		ctx,
		s.pool,
		pgx.TxOptions{AccessMode: pgx.ReadOnly},
		func(tx pgx.Tx) error {
			var err error
			out, err = amasserSettings(ctx, tx, userID)

			return err
		},
	)

	return out, err
}

// SetAmasserSettings keeps the settings of the Amasser extension of a person.
func (s *Postgres) SetAmasserSettings(ctx context.Context, p Person, data []byte) error {
	if err := checkIDs(p.ID); err != nil {
		return err
	}

	if err := checkSettings(data); err != nil {
		return err
	}

	return s.write(ctx, p, func(tx pgx.Tx) error {
		const q = `
			INSERT INTO keyforge_decks.amasser_settings (user_id, data) VALUES ($1, $2::jsonb)
			ON CONFLICT (user_id) DO UPDATE SET data = EXCLUDED.data, updated_at = now()`
		_, err := tx.Exec(ctx, q, p.ID, string(data))

		return wrap("keep the Amasser settings", err)
	})
}

// amasserSettings reads the Amasser settings of a person in tx, or nil.
func amasserSettings(ctx context.Context, tx pgx.Tx, userID string) ([]byte, error) {
	const q = `SELECT data::text FROM keyforge_decks.amasser_settings WHERE user_id = $1`

	var data string

	err := tx.QueryRow(ctx, q, userID).Scan(&data)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}

	if err != nil {
		return nil, wrap("read the Amasser settings", err)
	}

	return []byte(data), nil
}

// AddAliasUses adds the alias uses of a day in one statement.
func (s *Postgres) AddAliasUses(ctx context.Context, day time.Time, uses map[string]int) error {
	if len(uses) == 0 {
		return nil
	}

	aliases := make([]string, 0, len(uses))
	counts := make([]int64, 0, len(uses))

	for _, a := range slices.Sorted(maps.Keys(uses)) {
		aliases = append(aliases, a)
		counts = append(counts, int64(uses[a]))
	}

	const q = `
		INSERT INTO keyforge_decks.alias_uses (day, alias, uses)
		SELECT $1::date, a, n FROM unnest($2::text[], $3::bigint[]) AS u(a, n)
		ON CONFLICT (day, alias) DO UPDATE SET uses = alias_uses.uses + EXCLUDED.uses`
	_, err := s.pool.Exec(ctx, q, day.UTC().Format(time.DateOnly), aliases, counts)

	return wrap("add the alias uses", err)
}
