// Package store keeps one encrypted blob per token in SQLite.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	_ "modernc.org/sqlite" // pure Go driver, no cgo
)

// ErrConflict means the client's revision is not the current one.
var ErrConflict = errors.New("revision conflict")

// Store wraps the database.
type Store struct {
	db  *sql.DB
	now func() time.Time
}

// migrations run in order, each exactly once, all in one transaction at start.
// data is NULL after a DELETE: the row keeps its revision, so an old one never comes back.
var migrations = []string{
	`CREATE TABLE blobs (
		token_hash    TEXT PRIMARY KEY,
		rev           INTEGER NOT NULL,
		data          BLOB,
		updated_at    INTEGER NOT NULL,
		missing_since INTEGER
	)`,
}

// Open opens or creates the database and applies pending migrations.
// WAL mode lets the backup on puma copy the database while the app runs.
func Open(ctx context.Context, path string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // one writer; the data set is tiny
	s := &Store{db: db, now: time.Now}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("opening database: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY, applied_at INTEGER NOT NULL)`); err != nil {
		return err
	}
	var have int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&have); err != nil {
		return err
	}
	if have > len(migrations) {
		return fmt.Errorf("database schema %d is newer than this app (%d); restore a backup or use a newer version", have, len(migrations))
	}
	for v := have + 1; v <= len(migrations); v++ {
		if _, err := tx.ExecContext(ctx, migrations[v-1]); err != nil {
			return fmt.Errorf("migration %d: %w", v, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`, v, s.now().Unix()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SchemaVersion returns the applied migration count.
func (s *Store) SchemaVersion(ctx context.Context) (int, error) {
	var v int
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&v)
	return v, err
}

// Get returns the blob and its revision. found is false when nothing is stored.
func (s *Store) Get(ctx context.Context, hash string) (rev int64, data []byte, found bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT rev, data FROM blobs WHERE token_hash = ? AND data IS NOT NULL`, hash).Scan(&rev, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil, false, nil
	}
	return rev, data, err == nil, err
}

// Put stores data. want 0 means "create": allowed when nothing is stored, also after a
// DELETE. Otherwise want must equal the revision of the stored data. Revisions only grow,
// even across a DELETE. On a conflict Put returns ErrConflict and the revision of the stored
// data, or 0 when nothing is stored.
func (s *Store) Put(ctx context.Context, hash string, want int64, data []byte) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var cur int64
	var hasData bool
	err = tx.QueryRowContext(ctx, `SELECT rev, data IS NOT NULL FROM blobs WHERE token_hash = ?`, hash).Scan(&cur, &hasData)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	shown := int64(0)
	if hasData {
		shown = cur
	}
	if (want == 0 && hasData) || (want != 0 && (!hasData || want != cur)) {
		return shown, ErrConflict
	}
	next := cur + 1
	if _, err := tx.ExecContext(ctx, `INSERT INTO blobs (token_hash, rev, data, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT(token_hash) DO UPDATE SET rev = excluded.rev, data = excluded.data, updated_at = excluded.updated_at, missing_since = NULL`,
		hash, next, data, s.now().Unix()); err != nil {
		return 0, err
	}
	return next, tx.Commit()
}

// Delete removes the data of a token but keeps the row with a higher revision, so a client
// holding a revision from before the delete gets a conflict instead of overwriting.
func (s *Store) Delete(ctx context.Context, hash string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE blobs SET data = NULL, rev = rev + 1, updated_at = ? WHERE token_hash = ? AND data IS NOT NULL`, s.now().Unix(), hash)
	return err
}

// PurgeResult counts what a cleanup did.
type PurgeResult struct{ Marked, Restored, Deleted int }

// Purge compares the stored rows, deleted ones included, with the valid tokens. A row whose
// token vanished is marked; once marked longer than grace, it is removed for good.
// A token that reappears is unmarked.
func (s *Store) Purge(ctx context.Context, valid map[string]bool, grace time.Duration) (PurgeResult, error) {
	var r PurgeResult
	now := s.now().Unix()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return r, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT token_hash, missing_since FROM blobs`)
	if err != nil {
		return r, err
	}
	type row struct {
		hash    string
		missing sql.NullInt64
	}
	var all []row
	for rows.Next() {
		var x row
		if err := rows.Scan(&x.hash, &x.missing); err != nil {
			rows.Close()
			return r, err
		}
		all = append(all, x)
	}
	rows.Close()
	for _, x := range all {
		var q string
		var args []any
		switch {
		case valid[x.hash] && x.missing.Valid:
			q, args = `UPDATE blobs SET missing_since = NULL WHERE token_hash = ?`, []any{x.hash}
			r.Restored++
		case valid[x.hash]:
			continue
		case !x.missing.Valid:
			q, args = `UPDATE blobs SET missing_since = ? WHERE token_hash = ?`, []any{now, x.hash}
			r.Marked++
		case now-x.missing.Int64 >= int64(grace/time.Second):
			q, args = `DELETE FROM blobs WHERE token_hash = ?`, []any{x.hash}
			r.Deleted++
		default:
			continue
		}
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			return r, err
		}
	}
	return r, tx.Commit()
}
