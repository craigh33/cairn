package dotfiles_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/service"
)

func TestNoteBatch(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeBackup(t, root, "complete")
	plan := filesystem.NewPlan(root)
	a, err := dotfiles.SelectedNote(plan, "a")
	if err != nil {
		t.Fatal(err)
	}
	base, err := service.Fingerprint(a)
	if err != nil {
		t.Fatal(err)
	}
	batch, err := dotfiles.NewNoteBatch(plan)
	if err != nil {
		t.Fatal(err)
	}
	a.Revision++
	a.Content = "next"
	if changed, err := batch.Add(a, base); err != nil || !changed {
		t.Fatal("expected an update", err)
	}
	next := a
	next.ID, next.Path = "c", "personal/notes/c.md"
	if changed, err := batch.Add(next, ""); err != nil || !changed {
		t.Fatal("expected a new note", err)
	}
	if err = batch.StageManifest(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(plan.Paths(), []string{a.Path, next.Path, "cairn.json"}) {
		t.Fatal("expected one manifest after both writes", plan.Paths())
	}
	if err = plan.Apply(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	for id, text := range map[string]string{"a": "next", "b": "second", "c": "next"} {
		if n, err := dotfiles.SelectedNote(plan, id); err != nil || n.Content != text {
			t.Fatal("incorrect copy", id, err)
		}
	}
}

func TestNoteBatchConflicts(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeBackup(t, root, "complete")
	plan := filesystem.NewPlan(root)
	a, err := dotfiles.SelectedNote(plan, "a")
	if err != nil {
		t.Fatal(err)
	}
	base, err := service.Fingerprint(a)
	if err != nil {
		t.Fatal(err)
	}
	batch, err := dotfiles.NewNoteBatch(plan)
	if err != nil {
		t.Fatal(err)
	}
	storeFixture(t, filepath.Join(root, a.Path), []byte("changed"), false)
	a.Revision++
	if _, err = batch.Add(a, base); err == nil {
		t.Fatal("accepted an independently changed copy")
	}
	if err = os.Remove(filepath.Join(root, a.Path)); err != nil {
		t.Fatal(err)
	}
	if _, err = batch.Add(a, base); err == nil {
		t.Fatal("recreated a missing file")
	}
	a.ID = "other"
	if _, err = batch.Add(a, ""); err == nil {
		t.Fatal("reused another entry's path")
	}
	a.Path = "personal/notes/other.md"
	if _, err = batch.Add(a, base); err == nil {
		t.Fatal("recreated a removed note")
	}
	storeFixture(t, filepath.Join(root, a.Path), []byte(a.Content), false)
	if _, err = batch.Add(a, ""); err == nil {
		t.Fatal("adopted an untracked file")
	}
	if err = batch.StageManifest(); err != nil || len(plan.Paths()) != 0 {
		t.Fatal("staged conflicting entries", err)
	}
	if err = dotfiles.Push(plan, a, ""); err != nil || !slices.Equal(plan.Paths(), []string{"cairn.json"}) {
		t.Fatal("explicit push could not adopt a matching file", err)
	}
}
