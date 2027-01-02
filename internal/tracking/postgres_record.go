package tracking

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// querier is what a pool and a transaction both do.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// SyncSettings returns the conflict settings of a person, or the defaults.
func (s *Postgres) SyncSettings(ctx context.Context, userID string) (SyncSettings, error) {
	if err := checkIDs(userID); err != nil {
		return SyncSettings{}, err
	}

	return readSync(ctx, s.pool, userID)
}

// syncSQL reads the sync settings of a person ($1).
const syncSQL = `SELECT conflict_mode, sync_notes FROM keyforge_decks.sync_settings
	WHERE user_id = $1::uuid`

// scanSync reads the row of syncSQL: the defaults for a person without one.
func scanSync(row pgx.Row) (SyncSettings, error) {
	var v SyncSettings

	err := row.Scan(&v.ConflictMode, &v.SyncNotes)
	if errors.Is(err, pgx.ErrNoRows) {
		return DefaultSync(), nil
	}

	return v, wrap("read the sync settings", err)
}

func readSync(ctx context.Context, q querier, userID string) (SyncSettings, error) {
	return scanSync(q.QueryRow(ctx, syncSQL, userID))
}

// recordsSQL reads the records of a person ($1) on the decks $2.
const recordsSQL = `
	SELECT deck_id::text, wins, losses, source, updated_at FROM keyforge_decks.deck_records
	WHERE user_id = $1::uuid AND deck_id = ANY($2::uuid[])`

// scanRecords reads the rows of recordsSQL by deck. The map is never nil.
func scanRecords(rows pgx.Rows) (map[string]Record, error) {
	defer rows.Close()

	out := map[string]Record{}

	for rows.Next() {
		var v Record
		if err := rows.Scan(&v.DeckID, &v.Wins, &v.Losses, &v.Source, &v.Updated); err != nil {
			return nil, wrap("read the records", err)
		}

		out[v.DeckID] = v
	}

	return out, wrap("read the records", rows.Err())
}

// DecksRecords returns the casual records of a person on a list of decks, by
// deck. A deck without a record is not in the map.
func (s *Postgres) DecksRecords(
	ctx context.Context,
	userID string,
	deckIDs []string,
) (map[string]Record, error) {
	if err := checkIDs(append([]string{userID}, deckIDs...)...); err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx, recordsSQL, userID, deckIDs)
	if err != nil {
		return nil, wrap("read the records", err)
	}

	return scanRecords(rows)
}

// SetSyncSettings changes the conflict settings that the patch names.
func (s *Postgres) SetSyncSettings(ctx context.Context, p Person, patch SyncPatch) error {
	if err := checkIDs(p.ID); err != nil {
		return err
	}

	if err := patch.check(); err != nil {
		return err
	}

	return s.write(ctx, p, func(tx pgx.Tx) error {
		const q = `
			INSERT INTO keyforge_decks.sync_settings (user_id, conflict_mode, sync_notes)
			VALUES ($1::uuid, COALESCE($2::text, 'keep'), COALESCE($3::boolean, false))
			ON CONFLICT (user_id) DO UPDATE
			SET conflict_mode = COALESCE($2::text, sync_settings.conflict_mode),
				sync_notes = COALESCE($3::boolean, sync_settings.sync_notes), updated_at = now()`
		_, err := tx.Exec(ctx, q, p.ID, patch.ConflictMode, patch.SyncNotes)

		return wrap("keep the sync settings", err)
	})
}

// planPostgresRecords reads what planRecords needs, through q, and plans.
func planPostgresRecords(
	ctx context.Context,
	q querier,
	userID string,
	items []RecordItem,
) (recordPlan, error) {
	set, err := readSync(ctx, q, userID)
	if err != nil {
		return recordPlan{}, err
	}

	var decks []string

	for _, it := range items {
		if CheckRecordItem(it) {
			decks = append(decks, it.DeckID)
		}
	}

	claimed, cur := map[string]bool{}, map[string][2]int{}

	rows, err := q.Query(ctx, `SELECT deck_id::text FROM keyforge_decks.marks
		WHERE user_id = $1::uuid AND deck_id = ANY($2::uuid[])`, userID, decks)
	if err != nil {
		return recordPlan{}, wrap("read the marks", err)
	}

	marked, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return recordPlan{}, wrap("read the marks", err)
	}

	for _, d := range marked {
		claimed[d] = true
	}

	rows, err = q.Query(ctx, `SELECT deck_id::text, wins, losses FROM keyforge_decks.deck_records
		WHERE user_id = $1::uuid AND deck_id = ANY($2::uuid[])`, userID, decks)
	if err != nil {
		return recordPlan{}, wrap("read the records", err)
	}

	for rows.Next() {
		var (
			d    string
			w, l int
		)
		if err := rows.Scan(&d, &w, &l); err != nil {
			rows.Close()

			return recordPlan{}, wrap("read the records", err)
		}

		cur[d] = [2]int{w, l}
	}

	if err := rows.Err(); err != nil {
		return recordPlan{}, wrap("read the records", err)
	}

	return planRecords(set.ConflictMode, items, claimed, cur, func() (int, error) {
		var n int

		err := q.QueryRow(ctx, `SELECT count(*) FROM keyforge_decks.deck_records
			WHERE user_id = $1::uuid`, userID).Scan(&n)

		return n, wrap("count the records", err)
	})
}

// SyncRecords syncs the numbers of a source with the records of kf.c by the
// setting of the person (planRecords). A read plans the request first, so a
// request that writes nothing takes no lock; a request that writes plans
// again in the transaction of the person, and gate is asked before it.
func (s *Postgres) SyncRecords(
	ctx context.Context,
	p Person,
	items []RecordItem,
	gate func() bool,
) ([]RecordOutcome, error) {
	if err := checkIDs(p.ID); err != nil {
		return nil, err
	}

	plan, err := planPostgresRecords(ctx, s.pool, p.ID, items)
	if err != nil {
		return nil, err
	}

	if plan.writes == 0 {
		return plan.out, nil
	}

	if gate != nil && !gate() {
		return nil, ErrWriteLimit
	}

	err = s.write(ctx, p, func(tx pgx.Tx) error {
		var err error

		if plan, err = planPostgresRecords(ctx, tx, p.ID, items); err != nil {
			return err
		}

		return putRecords(ctx, tx, p.ID, items, plan)
	})
	if err != nil {
		return nil, err
	}

	return plan.out, nil
}

func putRecords(
	ctx context.Context,
	tx pgx.Tx,
	userID string,
	items []RecordItem,
	plan recordPlan,
) error {
	for i, it := range items {
		var err error

		switch plan.acts[i] {
		case actStore:
			_, err = tx.Exec(ctx, `
				INSERT INTO keyforge_decks.deck_records (user_id, deck_id, wins, losses, source)
				VALUES ($1::uuid, $2::uuid, $3, $4, $5)
				ON CONFLICT (user_id, deck_id) DO UPDATE
				SET wins = EXCLUDED.wins, losses = EXCLUDED.losses, source = EXCLUDED.source,
					updated_at = now()`, userID, it.DeckID, it.Wins, it.Losses, it.Source)
		case actClear:
			_, err = tx.Exec(ctx, `DELETE FROM keyforge_decks.deck_records
				WHERE user_id = $1::uuid AND deck_id = $2::uuid`, userID, it.DeckID)
		case actNone:
		}

		if err != nil {
			return wrap("keep the record", err)
		}
	}

	return nil
}

// Records returns a page of the records of a person: at most limit records
// with a deck ID after the given one ("" for the first page), in deck ID order.
func (s *Postgres) Records(ctx context.Context, userID, after string, limit int) ([]Record, error) {
	if err := checkIDs(userID); err != nil {
		return nil, err
	}

	if limit < 1 || (after != "" && !ValidID(after)) {
		return nil, ErrBadID
	}

	rows, err := s.pool.Query(ctx, `
		SELECT deck_id::text, wins, losses, source, updated_at FROM keyforge_decks.deck_records
		WHERE user_id = $1::uuid AND ($2::text = '' OR deck_id > NULLIF($2::text, '')::uuid)
		ORDER BY deck_id LIMIT $3`, userID, after, limit)
	if err != nil {
		return nil, wrap("read the records", err)
	}

	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Record, error) {
		var v Record
		err := r.Scan(&v.DeckID, &v.Wins, &v.Losses, &v.Source, &v.Updated)

		return v, err
	})
	if err != nil {
		return nil, wrap("read the records", err)
	}

	if out == nil {
		out = []Record{}
	}

	return out, nil
}

// hasSync reports whether a person has set the conflict settings.
func hasSync(ctx context.Context, q querier, userID string) (bool, error) {
	var has bool

	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM keyforge_decks.sync_settings
		WHERE user_id = $1::uuid)`, userID).Scan(&has)

	return has, wrap("read the sync settings", err)
}

// exportRecords reads the records and the sync settings for the export.
func exportRecords(ctx context.Context, tx pgx.Tx, userID string, out *Export) error {
	var err error

	out.Records, err = exportRows(ctx, tx, `
		SELECT deck_id::text, wins, losses, source, updated_at
		FROM keyforge_decks.deck_records
		WHERE user_id = $1 ORDER BY deck_id`, userID,
		func(r pgx.CollectableRow) (ExportRecord, error) {
			var v ExportRecord
			err := r.Scan(&v.DeckID, &v.Wins, &v.Losses, &v.Source, &v.UpdatedAt)

			return v, err
		})
	if err != nil {
		return wrap("export the records", err)
	}

	has, err := hasSync(ctx, tx, userID)
	if err != nil || !has {
		return err
	}

	v, err := readSync(ctx, tx, userID)
	out.Sync = &v

	return err
}

// planPostgresNotes reads what planNotes needs, through q, and plans. It
// returns ErrNotesOff when the person has not turned on the note sync.
func planPostgresNotes(
	ctx context.Context,
	q querier,
	userID string,
	items []NoteItem,
) (notePlan, error) {
	set, err := readSync(ctx, q, userID)
	if err != nil {
		return notePlan{}, err
	}

	if !set.SyncNotes {
		return notePlan{}, ErrNotesOff
	}

	var decks []string

	for _, it := range items {
		if ValidID(it.DeckID) {
			decks = append(decks, it.DeckID)
		}
	}

	rows, err := q.Query(ctx, `SELECT deck_id::text FROM keyforge_decks.marks
		WHERE user_id = $1::uuid AND deck_id = ANY($2::uuid[])`, userID, decks)
	if err != nil {
		return notePlan{}, wrap("read the marks", err)
	}

	marked, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return notePlan{}, wrap("read the marks", err)
	}

	claimed, cur := map[string]bool{}, map[string]string{}
	for _, d := range marked {
		claimed[d] = true
	}

	rows, err = q.Query(ctx, `SELECT deck_id::text, body FROM keyforge_decks.notes
		WHERE user_id = $1::uuid AND deck_id = ANY($2::uuid[])`, userID, decks)
	if err != nil {
		return notePlan{}, wrap("read the notes", err)
	}

	for rows.Next() {
		var d, body string
		if err := rows.Scan(&d, &body); err != nil {
			rows.Close()

			return notePlan{}, wrap("read the notes", err)
		}

		cur[d] = body
	}

	if err := rows.Err(); err != nil {
		return notePlan{}, wrap("read the notes", err)
	}

	return planNotes(set.ConflictMode, items, claimed, cur), nil
}

// SyncNotes syncs the notes that a source has with the notes of kf.c by the
// setting of the person (planNotes). It returns ErrNotesOff while the person
// has not turned on the sync of the MV notes. A request that writes nothing takes
// no lock; one that writes plans again in the transaction of the person.
func (s *Postgres) SyncNotes(
	ctx context.Context,
	p Person,
	items []NoteItem,
	gate func() bool,
) ([]NoteOutcome, error) {
	if err := checkIDs(p.ID); err != nil {
		return nil, err
	}

	plan, err := planPostgresNotes(ctx, s.pool, p.ID, items)
	if err != nil {
		return nil, err
	}

	if plan.writes == 0 {
		return plan.out, nil
	}

	if gate != nil && !gate() {
		return nil, ErrWriteLimit
	}

	err = s.write(ctx, p, func(tx pgx.Tx) error {
		var err error

		if plan, err = planPostgresNotes(ctx, tx, p.ID, items); err != nil {
			return err
		}

		for i, it := range items {
			switch plan.acts[i] {
			case actStore:
				_, err = tx.Exec(ctx, `
					INSERT INTO keyforge_decks.notes (user_id, deck_id, body)
					VALUES ($1::uuid, $2::uuid, $3)
					ON CONFLICT (user_id, deck_id) DO UPDATE
					SET body = EXCLUDED.body, updated_at = now()`, p.ID, it.DeckID, plan.notes[i])
			case actClear:
				_, err = tx.Exec(ctx, `DELETE FROM keyforge_decks.notes
					WHERE user_id = $1::uuid AND deck_id = $2::uuid`, p.ID, it.DeckID)
			case actNone:
			}

			if err != nil {
				return wrap("keep the note", err)
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return plan.out, nil
}
