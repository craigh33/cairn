package database_test

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite" // Register the test driver.

	"github.com/craigh33/cairn/internal/database"
)

func TestMigrationFailureRollsBackVersion(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "legacy.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	// A pre-existing table with missing columns makes the second migration fail.
	if _, err := db.ExecContext(ctx, "CREATE TABLE cairn_notes (id TEXT PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	if opened, err := database.Open(ctx, "sqlite", path); err == nil {
		_ = opened.Close()
		t.Fatal("migration unexpectedly succeeded")
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE name='cairn_schema'").
		Scan(&count); err != nil ||
		count != 0 {
		t.Fatalf("partial schema upgrade: %d, %v", count, err)
	}
	if _, err := db.ExecContext(ctx, "DROP TABLE cairn_notes"); err != nil {
		t.Fatal(err)
	}
	recovered, err := database.Open(ctx, "sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer recovered.Close()
	if err := recovered.QueryRowContext(ctx, "SELECT MAX(version) FROM cairn_schema").
		Scan(&count); err != nil ||
		count != 10 {
		t.Fatalf("version %d: %v", count, err)
	}
}
