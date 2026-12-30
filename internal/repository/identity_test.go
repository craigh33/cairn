package repository_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/postgres"
	"github.com/craigh33/cairn/internal/repository/sqlite"
)

func TestStoreIdentity(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			db := open(t, driver)
			id, err := db.StoreID(t.Context())
			if err != nil || id == "" {
				t.Fatal("missing identity", err)
			}
			if again, readErr := db.StoreID(t.Context()); readErr != nil || again != id {
				t.Fatal("unstable identity", readErr)
			}
		})
	}
}

func TestSQLiteUnavailable(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "notes.sqlite")
	ctx := t.Context()
	db, err := sqlite.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	if _, err = db.DB.ExecContext(ctx, "BEGIN EXCLUSIVE"); err != nil {
		t.Fatal(err)
	}
	defer db.DB.ExecContext(ctx, "ROLLBACK")
	if _, err = sqlite.Preview(ctx, path); !errors.Is(err, repository.ErrDatabaseUnavailable) {
		t.Fatal("lock contention was not distinguished", err)
	}
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = sqlite.Preview(stopped, path); !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation treated as an outage", err)
	}
}

func TestPostgresUnavailable(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("Unix sockets only")
	}
	// Leave room for PostgreSQL's socket name even when macOS sets a long TMPDIR.
	dir, err := os.MkdirTemp("/tmp", "cairn-pg-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Remove(dir); err != nil {
			t.Error(err)
		}
	})
	dsn := "host=" + dir + " user=fixture dbname=fixture sslmode=disable"
	if _, err := postgres.Preview(t.Context(), dsn); !errors.Is(err, repository.ErrDatabaseUnavailable) {
		t.Fatal("no postgres socket", err)
	}
	if _, err := postgres.Preview(
		t.Context(),
		"invalid DSN",
	); err == nil ||
		errors.Is(err, repository.ErrDatabaseUnavailable) {
		t.Fatal("configuration error treated as an outage", err)
	}
}
