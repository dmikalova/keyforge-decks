package tracking

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/dmikalova/keyforge-data/deckindex"
	"github.com/dmikalova/keyforge-data/query"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// uniqueViolation is the Postgres error code of a duplicate key.
const uniqueViolation = "23505"

// Fields returns the custom fields of a person by name.
func (s *Postgres) Fields(ctx context.Context, userID string) ([]Field, error) {
	if err := checkIDs(userID); err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx, fieldsSQL, userID)
	if err != nil {
		return nil, wrap("read the fields", err)
	}

	return scanFields(rows)
}

// fieldsSQL reads the custom fields of a person ($1) by name.
const fieldsSQL = `
		SELECT f.name, COALESCE(NULLIF(f.label, ''), f.name), f.kind, count(v.deck_id)
		FROM keyforge_decks.fields f
		LEFT JOIN keyforge_decks.field_values v ON v.user_id = f.user_id AND v.name = f.name
		WHERE f.user_id = $1
		GROUP BY f.name, f.label, f.kind ORDER BY f.name COLLATE "C"`

// scanFields reads the rows of fieldsSQL.
func scanFields(rows pgx.Rows) ([]Field, error) {
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Field, error) {
		var f Field
		err := r.Scan(&f.Name, &f.Label, &f.Kind, &f.Decks)

		return f, err
	})

	return out, wrap("read the fields", err)
}

// AddField adds a custom field of a person.
func (s *Postgres) AddField(ctx context.Context, p Person, name, kind string) error {
	if err := checkIDs(p.ID); err != nil {
		return err
	}

	label, n, err := FieldLabel(name)
	if err != nil {
		return err
	}

	if err := checkKind(kind); err != nil {
		return err
	}

	return s.write(ctx, p, func(tx pgx.Tx) error {
		var count int

		// A new detail cannot take my.location from the built-in field. A person
		// who has that detail keeps it.
		if IsLocationKey(n) {
			var has bool

			const h = `SELECT EXISTS (SELECT 1 FROM keyforge_decks.fields
				WHERE user_id = $1 AND name = $2)`
			if err := tx.QueryRow(ctx, h, p.ID, n).Scan(&has); err != nil {
				return wrap("read the fields", err)
			}

			if has {
				return ErrFieldExists
			}

			return ErrFieldLocation
		}

		const c = `SELECT count(*) FROM keyforge_decks.fields WHERE user_id = $1`
		if err := tx.QueryRow(ctx, c, p.ID).Scan(&count); err != nil {
			return wrap("count the fields", err)
		}

		if count >= MaxFields {
			return ErrTooManyFld
		}

		const q = `INSERT INTO keyforge_decks.fields (user_id, name, label, kind)
			VALUES ($1, $2, $3, $4)`
		if _, err := tx.Exec(ctx, q, p.ID, n, label, kind); err != nil {
			if isUnique(err) {
				return ErrFieldExists
			}

			return wrap("add the field", err)
		}

		return nil
	})
}

// RenameField gives a custom field of a person a new name. Its values
// keep their decks.
func (s *Postgres) RenameField(ctx context.Context, userID, name, to string) error {
	if err := checkIDs(userID); err != nil {
		return err
	}

	label, n, err := FieldLabel(to)
	if err != nil {
		return err
	}

	from := fieldKey(name)

	if IsLocationKey(n) && from != n {
		return ErrFieldLocation
	}

	const q = `UPDATE keyforge_decks.fields SET name = $3, label = $4
		WHERE user_id = $1 AND name = $2`

	tag, err := s.pool.Exec(ctx, q, userID, from, n, label)
	if err != nil {
		if isUnique(err) {
			return ErrFieldExists
		}

		return wrap("rename the field", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrNoField
	}

	if from != n {
		if err := moveOrderKey(ctx, s.pool, userID, OrderField, from, n); err != nil {
			return err
		}
	}

	return nil
}

// DeleteField removes a custom field of a person and all its values.
func (s *Postgres) DeleteField(ctx context.Context, userID, name string) error {
	if err := checkIDs(userID); err != nil {
		return err
	}

	const q = `DELETE FROM keyforge_decks.fields WHERE user_id = $1 AND name = $2`
	_, err := s.pool.Exec(ctx, q, userID, fieldKey(name))

	return wrap("delete the field", err)
}

// DeckFields returns each custom field of a person with its value on a
// deck, by name.
func (s *Postgres) DeckFields(ctx context.Context, userID, deckID string) ([]FieldValue, error) {
	if err := checkIDs(userID, deckID); err != nil {
		return nil, err
	}

	const q = `
		SELECT f.name, COALESCE(NULLIF(f.label, ''), f.name), f.kind, v.name IS NOT NULL,
			COALESCE(v.num, 0), COALESCE(v.body, '')
		FROM keyforge_decks.fields f
		LEFT JOIN keyforge_decks.field_values v
			ON v.user_id = f.user_id AND v.name = f.name AND v.deck_id = $2
		WHERE f.user_id = $1
		ORDER BY f.name COLLATE "C"`

	rows, err := s.pool.Query(ctx, q, userID, deckID)
	if err != nil {
		return nil, wrap("read the deck fields", err)
	}

	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (FieldValue, error) {
		var v FieldValue
		err := r.Scan(&v.Name, &v.Label, &v.Kind, &v.Set, &v.Num, &v.Text)

		return v, err
	})

	return out, wrap("read the deck fields", err)
}

// DecksFields returns the set custom field values of a person on a list of
// decks, by deck.
func (s *Postgres) DecksFields(
	ctx context.Context,
	userID string,
	deckIDs []string,
) (map[string][]FieldValue, error) {
	if err := checkIDs(append([]string{userID}, deckIDs...)...); err != nil {
		return nil, err
	}

	if len(deckIDs) == 0 {
		return nil, nil
	}

	rows, err := s.pool.Query(ctx, decksFieldsSQL, userID, deckIDs)
	if err != nil {
		return nil, wrap("read the decks fields", err)
	}

	return scanDecksFields(rows)
}

// decksFieldsSQL reads the set field values of a person ($1) on decks ($2).
const decksFieldsSQL = `
		SELECT v.deck_id::text, f.name, COALESCE(NULLIF(f.label, ''), f.name), f.kind,
			COALESCE(v.num, 0), COALESCE(v.body, '')
		FROM keyforge_decks.field_values v
		JOIN keyforge_decks.fields f ON f.user_id = v.user_id AND f.name = v.name
		WHERE v.user_id = $1 AND v.deck_id = ANY($2::uuid[])
		ORDER BY f.name COLLATE "C"`

// scanDecksFields reads the rows of decksFieldsSQL.
func scanDecksFields(rows pgx.Rows) (map[string][]FieldValue, error) {
	defer rows.Close()

	out := map[string][]FieldValue{}

	for rows.Next() {
		var (
			id string
			v  = FieldValue{Set: true}
		)

		if err := rows.Scan(&id, &v.Name, &v.Label, &v.Kind, &v.Num, &v.Text); err != nil {
			return nil, wrap("read the decks fields", err)
		}

		out[id] = append(out[id], v)
	}

	return out, wrap("read the decks fields", rows.Err())
}

// SetFieldValue keeps the value of a custom field of a person on a deck.
// An empty value removes it.
func (s *Postgres) SetFieldValue(ctx context.Context, p Person, deckID, name, value string) error {
	if err := checkIDs(p.ID, deckID); err != nil {
		return err
	}

	n := fieldKey(name)

	return s.write(ctx, p, func(tx pgx.Tx) error {
		var kind string

		const k = `SELECT kind FROM keyforge_decks.fields WHERE user_id = $1 AND name = $2 FOR SHARE`

		err := tx.QueryRow(ctx, k, p.ID, n).Scan(&kind)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoField
		}

		if err != nil {
			return wrap("read the field", err)
		}

		num, text, ok, err := parseValue(kind, value)
		if err != nil {
			return err
		}

		if !ok {
			const q = `DELETE FROM keyforge_decks.field_values
				WHERE user_id = $1 AND deck_id = $2 AND name = $3`
			_, err := tx.Exec(ctx, q, p.ID, deckID, n)

			return wrap("remove the field value", err)
		}

		var numArg, textArg any
		if kind == KindNumber {
			numArg = num
		} else {
			textArg = text
		}

		const q = `
			INSERT INTO keyforge_decks.field_values (user_id, deck_id, name, num, body)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (user_id, deck_id, name) DO UPDATE
			SET num = EXCLUDED.num, body = EXCLUDED.body, updated_at = now()`
		_, err = tx.Exec(ctx, q, p.ID, deckID, n, numArg, textArg)

		return wrap("keep the field value", err)
	})
}

// matchField returns the query and the arguments of a custom field term,
// or "" for a term that matches no deck. The match is the one of
// fieldMatch. A != term is the same as =: the index complements it.
func matchField(userID string, t deckindex.UserTerm) (string, []any) {
	name, _ := customName(t)
	if !deckindex.CustomFieldName(name) {
		return "", nil
	}

	const base = `SELECT v.deck_id::text FROM keyforge_decks.field_values v
		JOIN keyforge_decks.fields f ON f.user_id = v.user_id AND f.name = v.name
		WHERE v.user_id = $1 AND v.name = $2`

	args := []any{userID, name}

	if t.Count {
		op := map[query.Op]string{
			query.OpLt: "<", query.OpLe: "<=", query.OpGt: ">", query.OpGe: ">=",
		}[t.Op]
		if op == "" {
			return "", nil
		}

		return base + ` AND f.kind = 'number' AND v.num ` + op + ` $3`, append(args, t.Num)
	}

	want := strings.TrimSpace(t.Value)
	if want == "" {
		return base, args
	}

	// A number field compares the number. A value that is not a number
	// matches no number field, so the number is NULL then.
	var num any
	if n, err := strconv.Atoi(want); err == nil {
		num = n
	}

	args = append(args, want, num)

	switch t.Op {
	case query.OpHas:
		// strpos has no wildcards, so a % or a _ in the text matches itself.
		return base + ` AND (strpos(lower(v.body), lower($3)) > 0 OR v.num = $4::integer)`, args
	default:
		return base + ` AND (lower(v.body) = lower($3) OR v.num = $4::integer)`, args
	}
}

// isUnique reports whether an error is a duplicate key.
func isUnique(err error) bool {
	var pe *pgconn.PgError

	return errors.As(err, &pe) && pe.Code == uniqueViolation
}
