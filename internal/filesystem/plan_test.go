package filesystem_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
)

func TestHasRegularFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	plan := filesystem.NewPlan(dir)
	if found, err := plan.HasRegularFile("review.md"); found || err != nil {
		t.Fatal(found, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "review.md"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if found, err := plan.HasRegularFile("review.md"); !found || err != nil {
		t.Fatal(found, err)
	}
	for _, name := range []string{"../review.md", ".git/review.md"} {
		if _, err := plan.HasRegularFile(name); err == nil {
			t.Error("accepted unsafe path", name)
		}
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink("review.md", filepath.Join(dir, "alias.md")); err != nil {
			t.Fatal(err)
		}
		if _, err := plan.HasRegularFile("alias.md"); err == nil {
			t.Error("accepted a linked workflow")
		}
	}
}

func TestRequireDistinctFiles(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, name := range []string{"first", "second"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("same"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Link(filepath.Join(root, "first"), filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	plan := filesystem.NewPlan(root)
	plan.RequireDistinctFiles()
	for _, name := range []string{"first", "second", "first"} {
		if data, _, err := plan.Read(name); err != nil || string(data) != "same" {
			t.Fatal(name, err)
		}
	}
	if _, _, err := plan.ReadLimit("alias", 10); !errors.Is(err, filesystem.ErrFileAlias) {
		t.Fatal("accepted another name for first", err)
	}
}

func TestReplaceAsset(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("executable file modes unavailable")
	}
	root := t.TempDir()
	before := models.File{Path: "example", Data: []byte("example"), Executable: true}
	after := before
	after.Executable = false
	name := filepath.Join(root, before.Path)
	if err := os.WriteFile(name, before.Data, 0o700); err != nil {
		t.Fatal(err)
	}
	p := filesystem.NewPlan(root)
	if err := p.ReplaceAsset(after, before); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(name, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := p.Apply(t.TempDir()); err == nil {
		t.Fatal("accepted a mode change after review")
	}
	if err := os.Chmod(name, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"collision", "collision/file"} {
		if err := p.Add(models.File{Path: path, Data: []byte("new")}, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.Apply(t.TempDir()); err == nil {
		t.Fatal("expected parent collision")
	}
	if info, err := os.Stat(name); err != nil || info.Mode()&0o111 == 0 {
		t.Fatal("rollback lost executable bit", err)
	}
}

func TestApplyWithReceipts(t *testing.T) {
	t.Parallel()
	dir, private, backup := t.TempDir(), t.TempDir(), t.TempDir()
	plan, receipts := filesystem.NewPlan(dir), filesystem.NewPlan(private)
	if err := plan.BindRoot(); err != nil {
		t.Fatal(err)
	}
	defer plan.Release()
	name := filepath.Join(dir, "guide")
	if err := os.WriteFile(name, []byte("before"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := plan.Add(models.File{Path: "guide", Data: []byte("after")}, []byte("before")); err != nil {
		t.Fatal(err)
	}
	if err := plan.Add(models.File{Path: "new", Data: []byte("rule")}, nil); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"receipt", "decision"} {
		if err := receipts.Add(models.File{Path: key, Data: []byte("saved")}, nil); err != nil {
			t.Fatal(err)
		}
	}
	decision := filepath.Join(private, "decision")
	if err := os.WriteFile(decision, []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := plan.ApplyWithReceipts(backup, receipts); err == nil {
		t.Fatal("ignored a changed decision")
	}
	if data, err := os.ReadFile(name); err != nil || string(data) != "before" {
		t.Fatal("lost prior guidance", err)
	}
	for _, file := range []string{filepath.Join(dir, "new"), filepath.Join(private, "receipt")} {
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Fatal("left a partial write", file, err)
		}
	}
	if err := os.Remove(decision); err != nil {
		t.Fatal(err)
	}
	if err := plan.ApplyWithReceipts(backup, receipts); err != nil {
		t.Fatal(err)
	}
}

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
