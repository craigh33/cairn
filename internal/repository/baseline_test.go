package repository_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/craigh33/cairn/internal/repository/sqlite"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestBaselineEmptyPreview(t *testing.T) {
	t.Parallel()
	ctx, dir := t.Context(), t.TempDir()
	db, err := sqlite.Preview(ctx, filepath.Join(dir, "missing.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	if got, err := db.Baseline(ctx, dir, "note"); err != nil || got != "" {
		t.Fatal("expected no baseline before the first sync", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := db.Baseline(cancelled, dir, "note"); !errors.Is(err, context.Canceled) {
		t.Fatal("ignored cancellation")
	}
}

func TestSaveVaultAgreementProtectsBaselines(t *testing.T) {
	t.Parallel()
	ctx, dir := t.Context(), t.TempDir()
	db := open(t, "sqlite")
	svc := service.NewMemories(db)
	personal, err := svc.Add(ctx, models.Scope{}, "Personal")
	if err != nil {
		t.Fatal(err)
	}
	note, err := svc.Add(ctx, models.Scope{Project: "demo"}, "Initial")
	if err != nil {
		t.Fatal(err)
	}
	note.Revision++
	note.Content = "Accepted change"
	if err = db.SaveVaultAgreement(ctx, dir, service.Change{Memory: note, Expected: 1}, nil); err != nil {
		t.Fatal(err)
	}
	want, err := service.Fingerprint(note)
	if err != nil {
		t.Fatal(err)
	}
	local, err := svc.Update(ctx, note.ID, note.Revision, "Private revision")
	if err != nil {
		t.Fatal(err)
	}
	stale := service.Change{Memory: note, Expected: note.Revision}
	stale.Memory.Revision++
	stale.Memory.Content = "Competing refresh"
	if db.SaveVaultAgreement(ctx, dir, stale, nil) == nil {
		t.Fatal("stale update succeeded")
	}
	if db.ConfirmVaultAgreement(ctx, dir, stale.Memory) == nil {
		t.Fatal("confirmed a stale revision")
	}
	if raw, readErr := db.SourceDigest(
		ctx,
		dir,
		note.ID,
	); readErr != nil ||
		raw != fmt.Sprintf("%x", sha256.Sum256([]byte(note.Content))) {
		t.Fatal("stale review changed the source hash", readErr)
	}
	got, err := db.Baseline(ctx, dir, note.ID)
	if err != nil || got != want {
		t.Fatal("stale update changed baseline", err)
	}
	all, err := db.ListAll(ctx)
	if err != nil || len(all) != 2 || all[0].ID != personal.ID || all[1].Content != local.Content {
		t.Fatal("missing private scope or lost local edit", err)
	}
}

func TestSaveVaultAgreementRollsBackOnBaselineFailure(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := open(t, "sqlite")
	note, err := service.NewMemories(db).Add(ctx, models.Scope{}, "Initial")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.DB.ExecContext(ctx, "DROP TABLE cairn_note_baselines"); err != nil {
		t.Fatal(err)
	}
	refresh := service.Change{Memory: note, Expected: note.Revision}
	refresh.Memory.Revision++
	refresh.Memory.Content = "Failed refresh"
	if db.SaveVaultAgreement(ctx, t.TempDir(), refresh, nil) == nil {
		t.Fatal("expected baseline failure")
	}
	got, err := db.Get(ctx, note.ID)
	if err != nil || got.Content != note.Content || got.Revision != note.Revision {
		t.Fatal("private record changed without baseline", err)
	}
}

func TestSourceDigestIsIndependentOfNoteRevision(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			checkSourceDigest(t, driver)
		})
	}
}

func checkSourceDigest(t *testing.T, driver string) {
	t.Helper()
	ctx, dir := t.Context(), t.TempDir()
	db := open(t, driver)
	n, err := service.NewMemories(db).Add(ctx, models.Scope{}, "Source")
	if err != nil {
		t.Fatal(err)
	}
	if err = db.ConfirmVaultAgreement(ctx, dir, n); err != nil {
		t.Fatal(err)
	}
	got, err := db.SourceDigest(ctx, dir, n.ID)
	if err != nil || got != fmt.Sprintf("%x", sha256.Sum256([]byte(n.Content))) {
		t.Fatal("incorrect source hash", err)
	}
	record, err := db.Baseline(ctx, dir, n.ID)
	if err != nil || record == got || record == "" {
		t.Fatal("invalid private baseline", err)
	}
	next, err := service.NewMemories(db).Update(ctx, n.ID, n.Revision, n.Content)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.ConfirmVaultAgreement(ctx, dir, next); err != nil {
		t.Fatal(err)
	}
	if raw, readErr := db.SourceDigest(ctx, dir, n.ID); readErr != nil || raw != got {
		t.Fatal("new revision changed the source hash", readErr)
	}
	if updated, readErr := db.Baseline(ctx, dir, n.ID); readErr != nil || updated == record || updated == "" {
		t.Fatal("private baseline did not advance", readErr)
	}
	if other, readErr := db.SourceDigest(ctx, t.TempDir(), n.ID); readErr != nil || other != "" {
		t.Fatal("source hash escaped its folder")
	}
}

func TestVaultAgreementRollback(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			ctx, root := t.Context(), t.TempDir()
			db := open(t, driver)
			note, err := service.NewMemories(db).Add(ctx, models.Scope{}, "local")
			if err != nil {
				t.Fatal(err)
			}
			change := service.Change{Memory: note, Expected: note.Revision}
			change.Memory.Revision++
			change.Memory.Content = "vault"
			if db.SaveVaultAgreement(ctx, root, change, &note) == nil {
				t.Fatal("accepted duplicate snapshot ID")
			}
			got, err := db.Get(ctx, note.ID)
			if err != nil || got.Content != note.Content {
				t.Fatal("lost edit", err)
			}
			base, err := db.Baseline(ctx, root, note.ID)
			if err != nil || base != "" {
				t.Fatal("advanced baseline", err)
			}
			raw, err := db.SourceDigest(ctx, root, note.ID)
			if err != nil || raw != "" {
				t.Fatal("advanced external baseline", err)
			}
		})
	}
}
