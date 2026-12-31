package tracking

import (
	"context"
	"errors"
	"maps"
	"regexp"
	"strconv"

	"github.com/jackc/pgx/v5"
)

// ErrFieldConvert is a change of the kind of a detail to numeric while a
// value is not a whole number. The change keeps all the values.
var ErrFieldConvert = errors.New(
	"a value of the detail is not a whole number: change or remove it first",
)

// wholeNumber is a value that a number keeps as it is: no sign but -, no
// leading zero, at most 9 digits. The Postgres store checks the same rule.
var wholeNumber = regexp.MustCompile(`^(0|-?[1-9][0-9]{0,8})$`)

// SetFieldKind gives a custom field of a person a new kind. A numeric detail
// becomes text with the numbers as text. A text detail becomes numeric if all
// its values are whole numbers, else it returns ErrFieldConvert and changes
// nothing: no value is dropped.
func (m *Memory) SetFieldKind(_ context.Context, userID, name, kind string) error {
	if err := checkIDs(userID); err != nil {
		return err
	}

	if err := checkKind(kind); err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	mp := m.people[userID]
	key := fieldKey(name)

	var f Field

	if mp != nil {
		f = mp.fields[key]
	}

	if f.Name == "" {
		return ErrNoField
	}

	if f.Kind == kind {
		return nil
	}

	converted := map[string]FieldValue{}

	for deck, v := range mp.values[key] {
		if kind == KindNumber {
			n, _, ok, err := parseValue(KindNumber, v.Text)
			if err != nil || !ok || !wholeNumber.MatchString(v.Text) {
				return ErrFieldConvert
			}

			v.Num, v.Text = n, ""
		} else {
			v.Text, v.Num = strconv.Itoa(v.Num), 0
		}

		v.Kind = kind
		converted[deck] = v
	}

	maps.Copy(mp.values[key], converted)

	f.Kind = kind
	mp.fields[key] = f

	return nil
}

// SetFieldKind gives a custom field of a person a new kind, as the Memory
// store does.
func (s *Postgres) SetFieldKind(ctx context.Context, userID, name, kind string) error {
	if err := checkIDs(userID); err != nil {
		return err
	}

	if err := checkKind(kind); err != nil {
		return err
	}

	key := fieldKey(name)

	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var have string

		const k = `SELECT kind FROM keyforge_decks.fields WHERE user_id = $1 AND name = $2 FOR UPDATE`

		err := tx.QueryRow(ctx, k, userID, key).Scan(&have)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoField
		}

		if err != nil {
			return wrap("read the field", err)
		}

		if have == kind {
			return nil
		}

		if kind == KindNumber {
			const bad = `SELECT count(*) FROM keyforge_decks.field_values
				WHERE user_id = $1 AND name = $2 AND body !~ '^(0|-?[1-9][0-9]{0,8})$'`

			var n int
			if err := tx.QueryRow(ctx, bad, userID, key).Scan(&n); err != nil {
				return wrap("check the values", err)
			}

			if n > 0 {
				return ErrFieldConvert
			}

			const up = `UPDATE keyforge_decks.field_values SET num = body::integer, body = NULL
				WHERE user_id = $1 AND name = $2 AND body IS NOT NULL`
			if _, err := tx.Exec(ctx, up, userID, key); err != nil {
				return wrap("convert the values", err)
			}
		} else {
			const up = `UPDATE keyforge_decks.field_values SET body = num::text, num = NULL
				WHERE user_id = $1 AND name = $2 AND num IS NOT NULL`
			if _, err := tx.Exec(ctx, up, userID, key); err != nil {
				return wrap("convert the values", err)
			}
		}

		const set = `UPDATE keyforge_decks.fields SET kind = $3 WHERE user_id = $1 AND name = $2`
		_, err = tx.Exec(ctx, set, userID, key, kind)

		return wrap("keep the kind", err)
	})
}
