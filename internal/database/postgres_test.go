package database_test

import (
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

func TestConcurrentPostgresMigration(t *testing.T) {
	t.Parallel()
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
	defer admin.Close()
	schema := "cairn_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	ctx := t.Context()
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer admin.ExecContext(ctx, "DROP SCHEMA "+schema+" CASCADE")
	cfg.RuntimeParams["search_path"] = schema
	ref := stdlib.RegisterConnConfig(cfg)
	defer stdlib.UnregisterConnConfig(ref)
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
