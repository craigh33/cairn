package database_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/craigh33/cairn/internal/database"
	"github.com/craigh33/cairn/internal/repository"
)

func TestSupports(t *testing.T) {
	t.Parallel()
	checkSupports(t, "sqlite", filepath.Join(t.TempDir(), "schema.sqlite"))
}

// Run only on an isolated test schema. A missing migration record must disable
// only the features that require that exact record, even on an open preview.
func checkSupports(t *testing.T, driver, dsn string) {
	t.Helper()
	ctx := t.Context()
	db, err := database.Open(ctx, driver, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	view, err := repository.Preview(ctx, driver, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer view.DB.Close()
	for _, feature := range []database.Feature{
		database.Handoffs, database.Preferences, database.History, database.Modules,
		database.Identity, database.Revisions, database.Retirements, database.Threads,
	} {
		if ok, err := database.Supports(ctx, view.DB, feature); err != nil || !ok {
			t.Fatal("missing feature", feature, err)
		}
	}
	if _, err = db.ExecContext(ctx, "DELETE FROM cairn_schema WHERE version IN (8,10)"); err != nil {
		t.Fatal(err)
	}
	for feature, want := range map[database.Feature]bool{
		database.Handoffs: true, database.Preferences: true, database.History: true, database.Modules: false,
		database.Identity: true, database.Revisions: true, database.Retirements: true, database.Threads: true,
	} {
		if ok, err := database.Supports(ctx, view.DB, feature); err != nil || ok != want {
			t.Fatal("unexpected support after gap", feature, ok, err)
		}
	}
	if _, err = db.ExecContext(ctx, "DELETE FROM cairn_schema WHERE version>=8"); err != nil {
		t.Fatal(err)
	}
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	for _, feature := range []database.Feature{database.Identity, database.Retirements, database.Threads} {
		if ok, err := database.Supports(ctx, view.DB, feature); err != nil || ok {
			t.Fatal("unexpected support on older schema", feature, ok, err)
		}
		if _, err := database.Supports(stopped, view.DB, feature); !errors.Is(err, context.Canceled) {
			t.Fatal("ignored cancellation", feature, err)
		}
	}
}

func TestEmpty(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "partial.sqlite")
	db, err := database.Connect("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if empty, err := database.Empty(ctx, db, "sqlite"); err != nil || !empty {
		t.Fatal("uninitialised store", empty, err)
	}
	for _, statement := range []string{
		"CREATE TABLE cairn_notes (id TEXT PRIMARY KEY)",
		"CREATE TABLE cairn_schema (version INTEGER PRIMARY KEY); INSERT INTO cairn_schema VALUES (999)",
	} {
		if _, err = db.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
		if view, err := repository.Preview(ctx, "sqlite", path); !errors.Is(err, database.ErrPreviewSchema) {
			if view != nil {
				_ = view.DB.Close()
			}
			t.Fatal("expected unsupported schema", err)
		}
	}
}
