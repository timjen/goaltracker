package store

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func open(t *testing.T) (*Store, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "goaltracker.db")
	s, err := Open(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, p
}

func TestMigrationsRunOnce(t *testing.T) {
	ctx := context.Background()
	s, p := open(t)
	s.Close()
	s2, err := Open(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	var n int
	if err := s2.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&n); err != nil || n != len(migrations) {
		t.Fatalf("migrations applied %d times", n)
	}
	var mode string
	_ = s2.db.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&mode)
	if mode != "wal" {
		t.Fatalf("journal mode %q", mode)
	}
}

func TestNewerSchemaRefused(t *testing.T) {
	ctx := context.Background()
	s, p := open(t)
	_, _ = s.db.ExecContext(ctx, `INSERT INTO schema_migrations VALUES (99, 0)`)
	s.Close()
	if _, err := Open(ctx, p); err == nil {
		t.Fatal("a newer schema must stop the start")
	}
}

func TestFailedMigrationRollsBack(t *testing.T) {
	ctx := context.Background()
	p := filepath.Join(t.TempDir(), "x.db")
	old := migrations
	migrations = append(append([]string{}, old...), `CREATE TABLE ok (x)`, `THIS IS NOT SQL`)
	defer func() { migrations = old }()
	if _, err := Open(ctx, p); err == nil {
		t.Fatal("broken migration accepted")
	}
	db, _ := sql.Open("sqlite", p)
	defer db.Close()
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name IN ('ok', 'blobs')`).Scan(&n)
	if n != 0 {
		t.Fatal("partial migration left tables behind")
	}
}

// T9: two devices writing on the same revision; the second gets a conflict.
func TestPutRevisions(t *testing.T) {
	ctx := context.Background()
	s, _ := open(t)
	if _, _, found, _ := s.Get(ctx, "h"); found {
		t.Fatal("empty store returned data")
	}
	r1, err := s.Put(ctx, "h", 0, []byte("a"))
	if err != nil || r1 != 1 {
		t.Fatalf("first put: %d %v", r1, err)
	}
	if cur, err := s.Put(ctx, "h", 0, []byte("b")); !errors.Is(err, ErrConflict) || cur != 1 {
		t.Fatalf("create over existing: %d %v", cur, err)
	}
	r2, err := s.Put(ctx, "h", 1, []byte("c"))
	if err != nil || r2 != 2 {
		t.Fatalf("second put: %d %v", r2, err)
	}
	if _, err := s.Put(ctx, "h", 1, []byte("d")); !errors.Is(err, ErrConflict) {
		t.Fatal("stale revision accepted")
	}
	rev, data, found, _ := s.Get(ctx, "h")
	if !found || rev != 2 || !bytes.Equal(data, []byte("c")) {
		t.Fatalf("get: %d %q", rev, data)
	}
	if err := s.Delete(ctx, "h"); err != nil {
		t.Fatal(err)
	}
	if _, _, found, _ := s.Get(ctx, "h"); found {
		t.Fatal("deleted blob still there")
	}
}

// T8: a token removed by mistake keeps its data for the grace period.
func TestPurgeGrace(t *testing.T) {
	ctx := context.Background()
	s, _ := open(t)
	clock := time.Unix(1_800_000_000, 0)
	s.now = func() time.Time { return clock }
	_, _ = s.Put(ctx, "keep", 0, []byte("x"))
	_, _ = s.Put(ctx, "gone", 0, []byte("y"))
	grace := 30 * 24 * time.Hour

	r, _ := s.Purge(ctx, map[string]bool{"keep": true}, grace)
	if r.Marked != 1 || r.Deleted != 0 {
		t.Fatalf("day 0: %+v", r)
	}
	clock = clock.Add(29 * 24 * time.Hour)
	r, _ = s.Purge(ctx, map[string]bool{"keep": true, "gone": true}, grace)
	if r.Restored != 1 {
		t.Fatalf("token back: %+v", r)
	}
	if _, _, found, _ := s.Get(ctx, "gone"); !found {
		t.Fatal("data lost before grace ended")
	}
	r, _ = s.Purge(ctx, map[string]bool{"keep": true}, grace)
	clock = clock.Add(30 * 24 * time.Hour)
	r, _ = s.Purge(ctx, map[string]bool{"keep": true}, grace)
	if r.Deleted != 1 {
		t.Fatalf("after grace: %+v", r)
	}
	if _, _, found, _ := s.Get(ctx, "keep"); !found {
		t.Fatal("valid token lost data")
	}
}
