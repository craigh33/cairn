package repository_test

import (
	"testing"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestSaveSyncedProtectsBaseline(t *testing.T) {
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
	if err = db.SaveSynced(ctx, dir, service.Change{Memory: note, Expected: 1}); err != nil {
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
	if db.SaveSynced(ctx, dir, stale) == nil {
		t.Fatal("stale update succeeded")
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

func TestSaveSyncedRollsBackOnBaselineFailure(t *testing.T) {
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
	if db.SaveSynced(ctx, t.TempDir(), refresh) == nil {
		t.Fatal("expected baseline failure")
	}
	got, err := db.Get(ctx, note.ID)
	if err != nil || got.Content != note.Content || got.Revision != note.Revision {
		t.Fatal("private record changed without baseline", err)
	}
}
