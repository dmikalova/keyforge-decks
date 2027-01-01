package tracking

import (
	"context"
	"errors"
	"log/slog"
	"slices"

	"github.com/jackc/pgx/v5"
)

// lockPerson takes the row lock of the account of a person, so the writes of
// one person run one after the other. It reports false for a person without
// an account row.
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

// locationFieldSQL keeps the rows that are location texts of this design. An
// instance of an older revision can write rows keyed by a copy ID: they are not
// read and do not count toward MaxLocationTexts.
const locationFieldSQL = `(field = 'location' OR field LIKE 'location\_clone\_%')`

// locationTextsSQL reads the location texts of a person ($1) on decks ($2),
// or on all the decks if $3.
const locationTextsSQL = `
	SELECT deck_id::text, field, body FROM keyforge_decks.location_texts
	WHERE user_id = $1::uuid AND ($3 OR deck_id = ANY($2::uuid[])) AND ` + locationFieldSQL

// scanLocationTexts reads the rows of locationTextsSQL: deck, then key.
func scanLocationTexts(rows pgx.Rows) (map[string]map[string]string, error) {
	defer rows.Close()

	out := map[string]map[string]string{}

	for rows.Next() {
		var deck, key, body string
		if err := rows.Scan(&deck, &key, &body); err != nil {
			return nil, wrap("read the location texts", err)
		}

		if out[deck] == nil {
			out[deck] = map[string]string{}
		}

		out[deck][key] = body
	}

	return out, wrap("read the location texts", rows.Err())
}

// joinTexts makes the location texts of the decks of deckIDs, or of all the
// decks with a text when deckIDs is nil.
func joinTexts(deckIDs []string, texts map[string]map[string]string) map[string][]LocationText {
	out := map[string][]LocationText{}

	if deckIDs == nil {
		for d, t := range texts {
			out[d] = locationList(t)
		}

		return out
	}

	for _, d := range deckIDs {
		out[d] = locationList(texts[d])
	}

	return out
}

// loadLocations reads the location texts of a person on decks, or on all the
// decks with a text if deckIDs is nil.
func (s *Postgres) loadLocations(
	ctx context.Context,
	userID string,
	deckIDs []string,
) (map[string][]LocationText, error) {
	if err := s.ensureLocations(ctx, userID); err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx, locationTextsSQL, userID, deckIDs, deckIDs == nil)
	if err != nil {
		return nil, wrap("read the location texts", err)
	}

	texts, err := scanLocationTexts(rows)
	if err != nil {
		return nil, err
	}

	return joinTexts(deckIDs, texts), nil
}

// Locations returns the location texts of a person on a list of decks. Each
// deck is in the map, with the field location first.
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

	return s.loadLocations(ctx, userID, deckIDs)
}

// matchLocationTexts returns the decks that a my.location term matches.
func (s *Postgres) matchLocationTexts(
	ctx context.Context,
	userID, key, op, want string,
) ([]string, error) {
	byDeck, err := s.loadLocations(ctx, userID, nil)
	if err != nil {
		return nil, err
	}

	return MatchLocationTexts(byDeck, key, op, want), nil
}

// putText keeps the text of a key of a deck; an empty text removes it. It is
// ErrTooManyFld for a new text past MaxLocationTexts.
func putText(ctx context.Context, tx pgx.Tx, userID, deck, key, text string) error {
	if text == "" {
		_, err := tx.Exec(ctx, `DELETE FROM keyforge_decks.location_texts
			WHERE user_id = $1::uuid AND deck_id = $2::uuid AND field = $3`, userID, deck, key)

		return wrap("remove the location text", err)
	}

	const q = `
		INSERT INTO keyforge_decks.location_texts (user_id, deck_id, field, body, base)
		SELECT $1::uuid, $2::uuid, $3, $4, ''
		WHERE EXISTS (SELECT 1 FROM keyforge_decks.location_texts
				WHERE user_id = $1::uuid AND deck_id = $2::uuid AND field = $3)
			OR (SELECT count(*) FROM keyforge_decks.location_texts
				WHERE user_id = $1::uuid AND ` + locationFieldSQL + `) < $5
		ON CONFLICT (user_id, deck_id, field) DO UPDATE
		SET body = EXCLUDED.body, updated_at = now()`

	tag, err := tx.Exec(ctx, q, userID, deck, key, text, MaxLocationTexts)
	if err != nil {
		return wrap("keep the location text", err)
	}

	if tag.RowsAffected() == 0 {
		return ErrTooManyFld
	}

	return nil
}

// clearText removes the text of a key of a deck if it is still text.
func clearText(ctx context.Context, tx pgx.Tx, userID, deck, key, text string) error {
	_, err := tx.Exec(ctx, `DELETE FROM keyforge_decks.location_texts
		WHERE user_id = $1::uuid AND deck_id = $2::uuid AND field = $3 AND body = $4`,
		userID, deck, key, text)

	return wrap("remove the location text", err)
}

// SetLocationText keeps the text that a person typed in a location field of a
// deck; an empty text removes it. A clone field must have a text already.
func (s *Postgres) SetLocationText(ctx context.Context, p Person, deckID, key, text string) error {
	if err := checkIDs(p.ID, deckID); err != nil {
		return err
	}

	if !IsLocationKey(key) {
		return ErrNoField
	}

	text, err := checkLocationText(text)
	if err != nil {
		return err
	}

	if err := s.ensureLocations(ctx, p.ID); err != nil {
		return err
	}

	return s.write(ctx, p, func(tx pgx.Tx) error {
		if key != LocationKey {
			var has bool

			err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM keyforge_decks.location_texts
				WHERE user_id = $1::uuid AND deck_id = $2::uuid AND field = $3)`,
				p.ID, deckID, key).Scan(&has)
			if err != nil {
				return wrap("read the location text", err)
			}

			if !has {
				return ErrNoField
			}
		}

		return putText(ctx, tx, p.ID, deckID, key, text)
	})
}

// WriteLocations sets the location texts of decks that the person has claimed.
// The outcome of each item is in the answer, in the order of items. A new
// text past MaxLocationTexts is LocationInvalid and the other items still
// write. gate is asked once, before a write (see Store.WriteLocations).
func (s *Postgres) WriteLocations(
	ctx context.Context,
	p Person,
	items []LocationItem,
	gate func() bool,
) ([]LocationOutcome, error) {
	if err := checkIDs(p.ID); err != nil {
		return nil, err
	}

	if err := s.ensureLocations(ctx, p.ID); err != nil {
		return nil, err
	}

	out := make([]LocationOutcome, len(items))

	var decks []string

	for i, it := range items {
		if _, _, ok := CheckLocationItem(it); ok {
			decks = append(decks, it.DeckID)
		} else {
			out[i] = LocationInvalid
		}
	}

	// A read finds the decks that are not claimed, so a poll for a deck that is
	// not there yet writes nothing and takes no lock.
	rows, err := s.pool.Query(ctx, `SELECT deck_id::text FROM keyforge_decks.marks
		WHERE user_id = $1::uuid AND deck_id = ANY($2::uuid[])`, p.ID, decks)
	if err != nil {
		return nil, wrap("read the marks", err)
	}

	claimed, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, wrap("read the marks", err)
	}

	writes := 0

	for i, it := range items {
		if out[i] == "" && !slices.Contains(claimed, it.DeckID) {
			out[i] = LocationUnknown
		}

		if out[i] == "" {
			writes++
		}
	}

	if writes == 0 {
		return out, nil
	}

	if gate != nil && !gate() {
		return nil, ErrWriteLimit
	}

	err = s.write(ctx, p, func(tx pgx.Tx) error {
		return putTexts(ctx, tx, p.ID, items, out)
	})
	if err != nil {
		return nil, err
	}

	return out, nil
}

// putTexts writes the items that have no outcome yet and sets their outcomes.
// It reads the rows of the decks and counts the texts of the person once for the
// whole batch, not for each item. A new text past MaxLocationTexts is
// LocationInvalid.
func putTexts(
	ctx context.Context,
	tx pgx.Tx,
	userID string,
	items []LocationItem,
	out []LocationOutcome,
) error {
	have, err := readHave(ctx, tx, userID, items, out)
	if err != nil {
		return err
	}

	count := -1 // counted when the first new text needs it

	for i, it := range items {
		if out[i] != "" {
			continue
		}

		key, text, _ := CheckLocationItem(it)
		k := [2]string{it.DeckID, key}

		switch {
		case text == "":
			if err := putText(ctx, tx, userID, it.DeckID, key, ""); err != nil {
				return err
			}

			if have[k] && count > 0 {
				count--
			}

			delete(have, k)

			out[i] = LocationCleared
			continue
		case !have[k]:
			if count < 0 {
				err := tx.QueryRow(ctx, `SELECT count(*) FROM keyforge_decks.location_texts
					WHERE user_id = $1::uuid AND `+locationFieldSQL, userID).Scan(&count)
				if err != nil {
					return wrap("count the location texts", err)
				}
			}

			if count >= MaxLocationTexts {
				out[i] = LocationInvalid

				continue
			}

			count++
		}

		// The room is checked above, so this write has no count of its own.
		_, err := tx.Exec(ctx, `
			INSERT INTO keyforge_decks.location_texts (user_id, deck_id, field, body, base)
			VALUES ($1::uuid, $2::uuid, $3, $4, '')
			ON CONFLICT (user_id, deck_id, field) DO UPDATE
			SET body = EXCLUDED.body, updated_at = now()`, userID, it.DeckID, key, text)
		if err != nil {
			return wrap("keep the location text", err)
		}

		have[k] = true
		out[i] = LocationWritten
	}

	return nil
}

// LocationTexts returns a page of the location texts of a person, by deck ID:
// at most limit decks with a text, after the deck ID after.
func (s *Postgres) LocationTexts(
	ctx context.Context,
	userID, after string,
	limit int,
) ([]DeckTexts, error) {
	if err := checkIDs(userID); err != nil {
		return nil, err
	}

	if limit < 1 || (after != "" && !ValidID(after)) {
		return nil, ErrBadID
	}

	if err := s.ensureLocations(ctx, userID); err != nil {
		return nil, err
	}

	const q = `
		SELECT deck_id::text, field, body FROM keyforge_decks.location_texts
		WHERE user_id = $1::uuid AND deck_id IN (
			SELECT DISTINCT deck_id FROM keyforge_decks.location_texts
			WHERE user_id = $1::uuid AND ($2::text = '' OR deck_id > NULLIF($2::text, '')::uuid)
				AND ` + locationFieldSQL + `
			ORDER BY deck_id LIMIT $3)
			AND ` + locationFieldSQL + `
		ORDER BY deck_id`

	rows, err := s.pool.Query(ctx, q, userID, after, limit)
	if err != nil {
		return nil, wrap("read the location texts", err)
	}

	texts, err := scanLocationTexts(rows)
	if err != nil {
		return nil, err
	}

	out := make([]DeckTexts, 0, len(texts))

	for _, d := range slices.Sorted(mapKeys(texts)) {
		out = append(out, deckTexts(d, texts[d]))
	}

	return out, nil
}

func mapKeys[V any](m map[string]V) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// pgTexts is the textOps of a person in a transaction.
type pgTexts struct {
	ctx  context.Context
	tx   pgx.Tx
	user string
}

func (t pgTexts) clear(deck, key, text string) error {
	return clearText(t.ctx, t.tx, t.user, deck, key, text)
}

func (t pgTexts) set(deck, key, text string) error {
	err := putText(t.ctx, t.tx, t.user, deck, key, text)
	if errors.Is(err, ErrTooManyFld) {
		return nil
	}

	return err
}

func (t pgTexts) get(deck, key string) (string, error) {
	var body string

	err := t.tx.QueryRow(t.ctx, `SELECT body FROM keyforge_decks.location_texts
		WHERE user_id = $1::uuid AND deck_id = $2::uuid AND field = $3`,
		t.user, deck, key).Scan(&body)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}

	return body, wrap("read the location text", err)
}

func (t pgTexts) mainSlots(deck, exceptID string) ([]Copy, error) {
	rows, err := t.tx.Query(t.ctx, `SELECT copy_id, slot FROM keyforge_decks.deck_copies
		WHERE user_id = $1::uuid AND deck_id = $2::uuid AND NOT clone
			AND slot IS NOT NULL AND slot <> '' AND copy_id <> $3`, t.user, deck, exceptID)
	if err != nil {
		return nil, wrap("read the slots of the deck", err)
	}

	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Copy, error) {
		var c Copy

		return c, r.Scan(&c.ID, &c.Slot)
	})

	return out, wrap("read the slots of the deck", err)
}

func (t pgTexts) freeOrdinal(deck, copyID string) (int, error) {
	const q = `
		SELECT n FROM generate_series(1, $3::integer) AS n
		WHERE NOT EXISTS (SELECT 1 FROM keyforge_decks.deck_copies
				WHERE user_id = $1::uuid AND deck_id = $2::uuid AND clone_n = n AND copy_id <> $4)
			AND NOT EXISTS (SELECT 1 FROM keyforge_decks.location_texts
				WHERE user_id = $1::uuid AND deck_id = $2::uuid AND field = 'location_clone_' || n)
		ORDER BY n LIMIT 1`

	var n int

	err := t.tx.QueryRow(t.ctx, q, t.user, deck, MaxClones, copyID).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}

	return n, wrap("find a clone ordinal", err)
}

// copyText keeps the location text for a copy write (moveCopyText), from the
// copy that is stored now.
func copyText(ctx context.Context, tx pgx.Tx, userID string, c *Copy) error {
	var old Copy

	have := true

	err := tx.QueryRow(ctx, `SELECT COALESCE(deck_id::text, ''), COALESCE(slot, ''), clone,
			COALESCE(clone_n, 0)
		FROM keyforge_decks.deck_copies WHERE user_id = $1::uuid AND copy_id = $2`,
		userID, c.ID).Scan(&old.DeckID, &old.Slot, &old.Clone, &old.CloneN)
	if errors.Is(err, pgx.ErrNoRows) {
		have = false
	} else if err != nil {
		return wrap("read the copy", err)
	}

	return moveCopyText(pgTexts{ctx, tx, userID}, old, have, c)
}

// ensureLocations moves the data of a person from the first design (texts
// derived from the copies) to plain texts, once: it does nothing after. See
// docs/plans/location-and-taken-slots.md.
func (s *Postgres) ensureLocations(ctx context.Context, userID string) error {
	if _, ok := s.plain.Load(userID); ok {
		return nil
	}

	var done bool

	err := s.pool.QueryRow(ctx, `SELECT locations_plain FROM keyforge_decks.accounts
		WHERE user_id = $1::uuid`, userID).Scan(&done)
	if errors.Is(err, pgx.ErrNoRows) {
		// No account row, no data. The row can come later.
		return nil
	}

	if err != nil {
		return wrap("read the location state", err)
	}

	if !done {
		err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			return migrateLocations(ctx, tx, userID)
		})
		if err != nil {
			return err
		}
	}

	s.plain.Store(userID, struct{}{})

	return nil
}

// migrateLocations makes the plain texts of a person from what the first
// design showed them (legacyLocations), and sets the flag.
func migrateLocations(ctx context.Context, tx pgx.Tx, userID string) error {
	if have, err := lockPerson(ctx, tx, userID); err != nil || !have {
		return err
	}

	var done bool

	err := tx.QueryRow(ctx, `SELECT locations_plain FROM keyforge_decks.accounts
		WHERE user_id = $1::uuid`, userID).Scan(&done)
	if err != nil || done {
		return wrap("read the location state", err)
	}

	crows, err := tx.Query(ctx, `
		SELECT copy_id, deck_id::text, slot, clone,
			round(extract(epoch FROM created_at) * 1000000)::bigint
		FROM keyforge_decks.deck_copies
		WHERE user_id = $1::uuid AND deck_id IS NOT NULL AND slot IS NOT NULL AND slot <> ''`,
		userID)
	if err != nil {
		return wrap("read the copies for the migration", err)
	}

	copies := map[string][]Copy{}

	for crows.Next() {
		var c Copy
		if err := crows.Scan(&c.ID, &c.DeckID, &c.Slot, &c.Clone, &c.Created); err != nil {
			crows.Close()

			return wrap("read the copies for the migration", err)
		}

		copies[c.DeckID] = append(copies[c.DeckID], c)
	}

	if err := crows.Err(); err != nil {
		return wrap("read the copies for the migration", err)
	}

	orows, err := tx.Query(ctx, `SELECT deck_id::text, field, body, base
		FROM keyforge_decks.location_texts WHERE user_id = $1::uuid`, userID)
	if err != nil {
		return wrap("read the location texts for the migration", err)
	}

	overrides := map[string]map[string]LocOverride{}

	for orows.Next() {
		var (
			deck, owner string
			o           LocOverride
		)
		if err := orows.Scan(&deck, &owner, &o.Body, &o.Base); err != nil {
			orows.Close()

			return wrap("read the location texts for the migration", err)
		}

		if overrides[deck] == nil {
			overrides[deck] = map[string]LocOverride{}
		}

		overrides[deck][owner] = o
	}

	if err := orows.Err(); err != nil {
		return wrap("read the location texts for the migration", err)
	}

	return writePlain(ctx, tx, userID, copies, overrides)
}

// writePlain replaces the location texts of a person with the plain texts
// that legacyLocations gives, gives each clone copy its ordinal and sets the
// flag.
func writePlain(
	ctx context.Context,
	tx pgx.Tx,
	userID string,
	copies map[string][]Copy,
	overrides map[string]map[string]LocOverride,
) error {
	decks := map[string]bool{}
	for d := range copies {
		decks[d] = true
	}

	for d := range overrides {
		decks[d] = true
	}

	var decksCol, keys, bodies, cloneIDs []string

	var cloneNs []int

	var lost legacyDropped

	for _, d := range slices.Sorted(mapKeys(decks)) {
		texts, dropped := legacyLocations(copies[d], overrides[d])
		lost.Slots += dropped.Slots
		lost.Clones += dropped.Clones

		for _, l := range texts {
			if l.Text == "" {
				continue
			}

			decksCol = append(decksCol, d)
			keys = append(keys, l.Key)
			bodies = append(bodies, l.Text)

			if l.CopyID != "" {
				cloneIDs, cloneNs = append(cloneIDs, l.CopyID), append(cloneNs, CloneNumber(l.Key))
			}
		}
	}

	// Legacy data never fails a request: what does not fit is counted and left.
	if lost.Slots > 0 || lost.Clones > 0 {
		slog.WarnContext(ctx, "location migration left data out",
			"slots_cut", lost.Slots, "clones_past_limit", lost.Clones)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM keyforge_decks.location_texts
		WHERE user_id = $1::uuid`, userID); err != nil {
		return wrap("replace the location texts", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO keyforge_decks.location_texts (user_id, deck_id, field, body, base)
		SELECT $1::uuid, t.deck, t.field, t.body, ''
		FROM unnest($2::uuid[], $3::text[], $4::text[]) AS t(deck, field, body)`,
		userID, decksCol, keys, bodies); err != nil {
		return wrap("replace the location texts", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE keyforge_decks.deck_copies c SET clone_n = u.n
		FROM unnest($2::text[], $3::integer[]) AS u(id, n)
		WHERE c.user_id = $1::uuid AND c.copy_id = u.id`, userID, cloneIDs, cloneNs); err != nil {
		return wrap("number the clone copies", err)
	}

	_, err := tx.Exec(ctx, `UPDATE keyforge_decks.accounts SET locations_plain = true
		WHERE user_id = $1::uuid`, userID)

	return wrap("keep the location state", err)
}

// readHave reads which texts exist of the decks of the items that have no
// outcome yet: a set of (deck, key).
func readHave(
	ctx context.Context,
	tx pgx.Tx,
	userID string,
	items []LocationItem,
	out []LocationOutcome,
) (map[[2]string]bool, error) {
	var decks []string

	for i, it := range items {
		if out[i] == "" {
			decks = append(decks, it.DeckID)
		}
	}

	rows, err := tx.Query(ctx, `SELECT deck_id::text, field FROM keyforge_decks.location_texts
		WHERE user_id = $1::uuid AND deck_id = ANY($2::uuid[]) AND `+locationFieldSQL, userID, decks)
	if err != nil {
		return nil, wrap("read the location texts", err)
	}

	have := map[[2]string]bool{}

	for rows.Next() {
		var k [2]string
		if err := rows.Scan(&k[0], &k[1]); err != nil {
			rows.Close()

			return nil, wrap("read the location texts", err)
		}

		have[k] = true
	}

	return have, wrap("read the location texts", rows.Err())
}
