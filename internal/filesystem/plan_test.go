package filesystem_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
)

func TestDriftPreventsAllWrites(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	plan := filesystem.NewPlan(root)
	for _, name := range []string{"first", "second"} {
		if err := plan.Add(models.File{Path: name, Data: []byte("new")}, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := plan.Add(models.File{Path: "first", Data: []byte("replacement")}, nil); err == nil {
		t.Fatal("accepted a duplicate destination")
	}
	if err := os.WriteFile(filepath.Join(root, "second"), []byte("manual"), 0o600); err != nil {
		t.Fatal(err)
	}
	if plan.Apply(t.TempDir()) == nil {
		t.Fatal("expected drift")
	}
	if _, err := os.Stat(filepath.Join(root, "first")); !os.IsNotExist(err) {
		t.Fatal("wrote before checking every file")
	}
}

func TestRollbackAfterParentCollision(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	original := filepath.Join(root, "guide")
	if err := os.WriteFile(original, []byte("before"), 0o600); err != nil {
		t.Fatal(err)
	}
	plan := filesystem.NewPlan(root)
	if err := plan.Add(models.File{Path: "guide", Data: []byte("after")}, []byte("before")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"collision", "collision/file"} {
		if err := plan.Add(models.File{Path: name, Data: []byte("new")}, nil); err != nil {
			t.Fatal(err)
		}
	}
	backup := t.TempDir()
	if plan.Apply(backup) == nil {
		t.Fatal("expected parent collision")
	}
	if data, err := os.ReadFile(original); err != nil || string(data) != "before" {
		t.Fatalf("lost original: %q %v", data, err)
	}
	if files, err := os.ReadDir(backup); err != nil || len(files) != 1 {
		t.Fatal("missing backup")
	}
	if _, err := os.Stat(filepath.Join(root, "collision")); !os.IsNotExist(err) {
		t.Fatal("rollback left new file")
	}
}

func TestRejectEscapingLink(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	if err := filesystem.NewPlan(root).Add(models.File{Path: "alias/new.md"}, nil); err == nil {
		t.Fatal("accepted escaping link")
	}
}

func TestApplyExistingRequiresOriginalRoot(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	before, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	p := filesystem.NewPlan(other)
	if err = p.Add(models.File{Path: "note.md", Data: []byte("reviewed")}, nil); err != nil {
		t.Fatal(err)
	}
	if p.ApplyExisting(t.TempDir(), before) == nil {
		t.Fatal("accepted another folder")
	}
	if err = os.Remove(other); err != nil {
		t.Fatal(err)
	}
	if p.ApplyExisting(t.TempDir(), before) == nil {
		t.Fatal("accepted missing folder")
	}
	if _, err = os.Stat(other); !os.IsNotExist(err) {
		t.Fatal("recreated missing folder")
	}
}

func TestFirstUseChecksParentBeforeWriting(t *testing.T) {
	t.Parallel()
	for _, changed := range []string{"checkout created", "parent replaced"} {
		t.Run(changed, func(t *testing.T) {
			t.Parallel()
			checkFirstUseDirectory(t, changed)
		})
	}
}

func checkFirstUseDirectory(t *testing.T, changed string) {
	t.Helper()
	parent := t.TempDir()
	root := filepath.Join(parent, "checkout")
	p := filesystem.NewPlan(root)
	if err := p.BindRoot(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Release)
	if err := p.Add(models.File{Path: "note.md", Data: []byte("first")}, nil); err != nil {
		t.Fatal(err)
	}
	if err := p.CheckRoot(); err != nil {
		t.Fatal(err)
	}
	dest := root
	if changed == "parent replaced" {
		if err := os.Rename(parent, filepath.Join(t.TempDir(), "moved")); err != nil {
			t.Fatal(err)
		}
		dest = parent
	}
	if err := os.Mkdir(dest, 0o700); err != nil {
		t.Fatal(err)
	}
	if p.Apply(t.TempDir()) == nil {
		t.Fatal("applied a stale review")
	}
	if entries, err := os.ReadDir(dest); err != nil || len(entries) != 0 {
		t.Fatal("wrote to a different checkout", err)
	}
}
