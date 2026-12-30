package database_test

import (
	"database/sql"
	"path/filepath"
	"strings"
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
		"DROP INDEX cairn_memory_history_deleted_id",
		"DROP INDEX cairn_note_baselines_id",
		"DELETE FROM cairn_schema WHERE version>=11",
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
	indexes := "SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name IN ('cairn_memory_history_deleted_id','cairn_note_baselines_id')"
	if driver == "pgx" {
		indexes = "SELECT COUNT(*) FROM pg_indexes WHERE schemaname=current_schema() AND indexname IN ('cairn_memory_history_deleted_id','cairn_note_baselines_id')"
	}
	var found int
	if err = upgraded.QueryRowContext(ctx, indexes).Scan(&found); err != nil || found != 2 {
		t.Fatal("missing deletion indexes", found, err)
	}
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
	checkMigrationFailure(t, "sqlite", filepath.Join(t.TempDir(), "legacy.sqlite"))
}

func checkMigrationFailure(t *testing.T, driver, dsn string) {
	t.Helper()
	db, err := sql.Open(driver, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	// A pre-existing table with missing columns makes the second migration fail.
	if _, err := db.ExecContext(ctx, "CREATE TABLE cairn_notes (id TEXT PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	if opened, err := database.Open(ctx, driver, dsn); err == nil {
		_ = opened.Close()
		t.Fatal("migration unexpectedly succeeded")
	}
	checkTables(t, db, driver, "cairn_notes")
	if _, err := db.ExecContext(ctx, "DROP TABLE cairn_notes"); err != nil {
		t.Fatal(err)
	}
	recovered, err := database.Open(ctx, driver, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer recovered.Close()
	var count int
	if err := recovered.QueryRowContext(ctx, "SELECT MAX(version) FROM cairn_schema").
		Scan(&count); err != nil ||
		count != 12 {
		t.Fatalf("version %d: %v", count, err)
	}
}

// Compare the whole isolated schema to catch accidental migration writes.
func checkTables(t *testing.T, db *sql.DB, driver, want string) {
	t.Helper()
	query := "SELECT name FROM sqlite_schema WHERE type='table' ORDER BY name"
	if driver == "pgx" {
		query = "SELECT tablename FROM pg_tables WHERE schemaname=current_schema() ORDER BY tablename"
	}
	rows, err := db.QueryContext(t.Context(), query)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, name)
	}
	if err := rows.Err(); err != nil || strings.Join(tables, ",") != want {
		t.Fatalf("schema tables %v, want %q: %v", tables, want, err)
	}
}
