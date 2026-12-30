package database_test

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/craigh33/cairn/internal/database"
)

func postgresSchema(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("CAIRN_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("requires a disposable PostgreSQL database")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid test connection")
	}
	admin, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := admin.Close(); err != nil {
			t.Error(err)
		}
	})
	schema := "cairn_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	ctx := t.Context()
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.ExecContext(context.WithoutCancel(ctx), "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	cfg.RuntimeParams["search_path"] = schema
	ref := stdlib.RegisterConnConfig(cfg)
	t.Cleanup(func() { stdlib.UnregisterConnConfig(ref) })
	return ref
}

func TestPostgresEmpty(t *testing.T) {
	t.Parallel()
	checkEmpty(t, "pgx", postgresSchema(t))
}

func TestPostgresMigrationFailureRollsBackVersion(t *testing.T) {
	t.Parallel()
	checkMigrationFailure(t, "pgx", postgresSchema(t))
}

func TestConcurrentPostgresMigration(t *testing.T) {
	t.Parallel()
	ctx, ref := t.Context(), postgresSchema(t)
	var workers sync.WaitGroup
	for range 6 {
		workers.Go(func() {
			db, err := database.Open(ctx, "pgx", ref)
			if err != nil {
				t.Error(err)
				return
			}
			defer db.Close()
			var count int
			if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM cairn_schema").
				Scan(&count); err != nil ||
				count != 12 {
				t.Errorf("incomplete schema %d, %v", count, err)
			}
		})
	}
	workers.Wait()
	checkThreadUpgrade(t, "pgx", ref)
	checkSupports(t, "pgx", ref)
}
