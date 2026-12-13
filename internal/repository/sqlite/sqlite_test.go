package sqlite_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/craigh33/cairn/internal/repository/sqlite"
)

func TestDatabaseUsesExactLocalPath(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "user #1", "notes 100%.sqlite")
	store, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.DB.Close(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() == 0 {
		t.Fatalf("expected migrated database at selected path: %v", err)
	}
}
