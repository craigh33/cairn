package repository_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/internal/repository/postgres"
	"github.com/craigh33/cairn/internal/repository/sqlite"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func open(t *testing.T, driver string) *repository.Notes {
	t.Helper()
	var store *repository.Notes
	var err error
	if driver == "postgres" {
		dsn := os.Getenv("CAIRN_TEST_POSTGRES")
		if dsn == "" {
			t.Skip("set CAIRN_TEST_POSTGRES to a disposable test database")
		}
		store, err = postgres.Open(t.Context(), dsn)
	} else {
		store, err = sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "test #1.sqlite"))
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.DB.Close() })
	return store
}

func TestGetEmptyPreview(t *testing.T) {
	t.Parallel()
	db, err := sqlite.Preview(t.Context(), filepath.Join(t.TempDir(), "missing.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	if _, err = db.Get(t.Context(), "unknown"); err == nil || err.Error() != "note not found" {
		t.Fatal("expected a missing note", err)
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = db.Get(cancelled, "unknown"); !errors.Is(err, context.Canceled) {
		t.Fatal("ignored cancellation")
	}
}

func TestRepository(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			checkRepository(t, open(t, driver))
		})
	}
}

func TestWriteGuard(t *testing.T) {
	t.Parallel()
	db := open(t, "sqlite")
	ctx := t.Context()
	note, err := service.NewMemories(db).Add(ctx, models.Scope{Project: uuid.NewString()}, "reviewed")
	if err != nil {
		t.Fatal(err)
	}
	var calls []string
	blocked := errors.New("cannot withdraw delivery")
	db.BeforeWrite = func(_ context.Context, ids ...string) (repository.WriteGuard, error) {
		if !slices.Equal(ids, []string{note.ID}) || db.DB.Stats().InUse != 0 {
			t.Fatal("expected a reservation for the note before opening the transaction")
		}
		calls = append(calls, "reserve")
		return repository.WriteGuard{
			BeforeCommit: func() error {
				if db.DB.Stats().InUse != 1 {
					t.Fatal("expected an open transaction")
				}
				calls = append(calls, "withdraw")
				return blocked
			},
			Release: func() {
				if db.DB.Stats().InUse != 0 {
					t.Fatal("released delivery while the transaction was open")
				}
				calls = append(calls, "release")
			},
		}, nil
	}
	if err = db.Save(ctx, nil); err != nil {
		t.Fatal("empty save", err)
	}
	if db.Delete(ctx, note.ID, note.Revision+1) == nil || !slices.Equal(calls, []string{"reserve", "release"}) {
		t.Fatal("stale deletion", calls)
	}
	calls = nil
	if err = db.Delete(ctx, note.ID, note.Revision); !errors.Is(err, blocked) {
		t.Fatal("expected withdrawal failure", err)
	}
	if !slices.Equal(calls, []string{"reserve", "withdraw", "release"}) {
		t.Fatal("failed withdrawal", calls)
	}
	if got, getErr := db.Get(ctx, note.ID); getErr != nil || got.Revision != note.Revision {
		t.Fatal("deletion was not rolled back", getErr)
	}
	calls, blocked = nil, nil
	err = db.Delete(ctx, note.ID, note.Revision)
	if err != nil || !slices.Equal(calls, []string{"reserve", "withdraw", "release"}) {
		t.Fatal("approved deletion", err, calls)
	}
}

func TestRestoreAcrossBackends(t *testing.T) {
	t.Parallel()
	for _, pair := range [][2]string{{"sqlite", "sqlite"}, {"sqlite", "postgres"}, {"postgres", "sqlite"}} {
		t.Run(pair[0]+"-"+pair[1], func(t *testing.T) {
			t.Parallel()
			checkRestore(t, open(t, pair[0]), open(t, pair[1]))
		})
	}
}

func checkRepository(t *testing.T, db *repository.Notes) {
	t.Helper()
	ctx := t.Context()
	svc := service.NewMemories(db)
	scope := models.Scope{Project: uuid.NewString()}
	note, err := svc.Add(ctx, scope, "Seed DATABASE")
	if err != nil {
		t.Fatal(err)
	}
	notes, err := svc.Search(ctx, scope, "database")
	if err != nil || len(notes) != 1 || notes[0].ID != note.ID {
		t.Fatalf("search %v, %v", notes, err)
	}
	other, err := svc.Search(ctx, models.Scope{Project: uuid.NewString()}, "")
	if err != nil || len(other) != 0 {
		t.Fatalf("scope leaked %v, %v", other, err)
	}
	updated, err := svc.Update(ctx, note.ID, 1, "updated")
	if err != nil || updated.Revision != 2 {
		t.Fatalf("update %v, %v", updated, err)
	}
	if _, err := svc.Update(ctx, note.ID, 1, "stale"); err == nil {
		t.Fatal("stale update succeeded")
	}
	duplicate := updated
	duplicate.ID = uuid.NewString()
	if err := db.Save(ctx, []service.Change{{Memory: duplicate}, {Memory: updated}}); err == nil {
		t.Fatal("expected conflict")
	}
	if _, err := db.Get(ctx, duplicate.ID); err == nil {
		t.Fatal("partially applied batch")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := svc.Get(cancelled, note.ID); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation lost: %v", err)
	}
	if db.Delete(ctx, note.ID, 1) == nil {
		t.Fatal("stale deletion succeeded")
	}
	if err := db.Delete(ctx, note.ID, 2); err != nil {
		t.Fatal(err)
	}
	var retained int
	err = db.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM cairn_revisions WHERE stream='' AND id=$1", note.ID).
		Scan(&retained)
	if err != nil || retained != 0 {
		t.Fatal("deletion retained history", err)
	}
	if _, err := svc.Get(ctx, note.ID); err == nil {
		t.Fatal("deleted note still exists")
	}
	if err = db.PullPortable(ctx, t.TempDir(), note, ""); err == nil {
		t.Fatal("pulled a deleted private note without review")
	}
}

func checkRestore(t *testing.T, from, to *repository.Notes) {
	t.Helper()
	ctx := t.Context()
	note, err := service.NewMemories(from).Add(ctx, models.Scope{Project: uuid.NewString()}, "test note")
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(t.TempDir(), "backup")
	if err := dotfiles.Backup(folder, []models.Memory{note}); err != nil {
		t.Fatal(err)
	}
	if _, err := dotfiles.RestoreWithRetirements(ctx, folder, to, nil); err != nil {
		t.Fatal(err)
	}
	got, err := to.Get(ctx, note.ID)
	if err != nil || !reflect.DeepEqual(got, note) {
		t.Fatalf("roundtrip: %#v, %v", got, err)
	}
	for _, db := range []*repository.Notes{from, to} {
		if err := db.Delete(ctx, note.ID, note.Revision); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPortableBaselines(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			checkBaselines(t, open(t, driver))
		})
	}
}

func checkBaselines(t *testing.T, db *repository.Notes) {
	t.Helper()
	ctx := t.Context()
	dir := t.TempDir()
	svc := service.NewMemories(db)
	note, err := svc.Add(ctx, models.Scope{Project: uuid.NewString()}, "reviewed")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.RecordBaseline(ctx, dir, note); err != nil {
		t.Fatal(err)
	}
	baseline, err := db.Baseline(ctx, dir, note.ID)
	if err != nil || baseline == "" {
		t.Fatal("missing private baseline")
	}
	note.Revision += 2
	note.Content = "updated"
	if err := svc.Pull(ctx, note, baseline); err != nil {
		t.Fatal(err)
	}
	if err := db.RecordBaseline(ctx, dir, note); err != nil {
		t.Fatal(err)
	}
	next, err := db.Baseline(ctx, dir, note.ID)
	if err != nil || next == baseline {
		t.Fatal("stale baseline")
	}
	if other, err := db.Baseline(ctx, t.TempDir(), note.ID); err != nil || other != "" {
		t.Fatal("checkout identity leaked")
	}
}
