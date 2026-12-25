package database_test

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite" // Register the test driver.

	"github.com/craigh33/cairn/internal/database"
	"github.com/craigh33/cairn/internal/repository"
)

func TestMigrateThread(t *testing.T) {
	t.Parallel()
	checkThreadUpgrade(t, "sqlite", filepath.Join(t.TempDir(), "legacy.sqlite"))
}

func checkThreadUpgrade(t *testing.T, driver, dsn string) {
	t.Helper()
	ctx := t.Context()
	db, err := database.Open(ctx, driver, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, statement := range []string{
		"DROP TABLE cairn_threads",
		"DELETE FROM cairn_schema WHERE version=11",
		"INSERT INTO cairn_handoffs (binding,revision,summary) VALUES ('garden',1,'Keep this handoff')",
	} {
		if _, err = db.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	var id string
	if err = db.QueryRowContext(ctx, "SELECT id FROM cairn_identity").Scan(&id); err != nil {
		t.Fatal(err)
	}
	view, err := repository.Preview(ctx, driver, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer view.DB.Close()
	if list, readErr := view.Threads(ctx, "garden", ""); readErr != nil || len(list) != 0 {
		t.Fatal("expected empty preview", readErr)
	}
	var version int
	if err = db.QueryRowContext(ctx, "SELECT MAX(version) FROM cairn_schema").
		Scan(&version); err != nil ||
		version != 10 {
		t.Fatal("preview migrated the source", err)
	}
	upgraded, err := database.Open(ctx, driver, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer upgraded.Close()
	var after, summary string
	const state = "SELECT id,summary,(SELECT COUNT(*) FROM cairn_threads) FROM cairn_identity CROSS JOIN cairn_handoffs WHERE binding='garden'"
	var count int
	if err = upgraded.QueryRowContext(ctx, state).
		Scan(&after, &summary, &count); err != nil || id != after || summary != "Keep this handoff" ||
		count != 0 {
		t.Fatal("upgrade did not preserve private data", err)
	}
}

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
		count != 11 {
		t.Fatalf("version %d: %v", count, err)
	}
}
