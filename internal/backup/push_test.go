package backup_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/craigh33/cairn/internal/backup"
	"github.com/craigh33/cairn/pkg/models"
)

func TestPublish(t *testing.T) {
	t.Parallel()
	b := remote(t, true)
	dir := filepath.Dir(b.Remote)
	for _, name := range []string{".tmux.conf", ".zshrc"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("pending"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git(t, dir, "add", ".tmux.conf")
	before := git(t, dir, "status", "--porcelain")
	ctx := t.Context()
	files := backup.Inventory{Files: []models.File{{Path: "cairn.json", Data: []byte(`{"version":1,"entries":[]}`)}}}
	base := git(t, b.Remote, "rev-parse", "main")
	p, err := backup.Preview(ctx, b, files)
	if err != nil || !slices.Equal(p.Added, []string{"cairn.json"}) {
		t.Fatal("preview", p, err)
	}
	first, err := backup.Publish(ctx, b, files, p.Approval, false)
	if err != nil {
		t.Fatal(err)
	}
	if git(t, b.Remote, "rev-parse", "main") != base || git(t, b.Remote, "show", "working:.tmux.conf") != "keep" {
		t.Fatal("changed base or unrelated content")
	}
	if git(t, dir, "status", "--porcelain") != before {
		t.Fatal("changed staged or untracked files")
	}
	if _, err = backup.Publish(ctx, b, files, p.Approval, false); err == nil {
		t.Fatal("accepted stale branch preview")
	}
	again, err := backup.Preview(ctx, b, files)
	if err != nil || !again.Empty() {
		t.Fatal("not a no-op", again, err)
	}
	same, err := backup.Publish(ctx, b, files, again.Approval, false)
	if err != nil || first != same {
		t.Fatal("duplicated commit", err)
	}
}

func TestPublishRemovals(t *testing.T) {
	t.Parallel()
	b := remote(t, false)
	ctx := t.Context()
	const manifest = `{"version":1,"entries":[{"id":"a","kind":"note","scope":{},"source":{"tool":"cairn","format":"markdown"},"path":"personal/notes/a.md","revision":1,"updated":"2026-12-12T00:00:00Z"}]}`
	files := backup.Inventory{
		Files: []models.File{
			{Path: "cairn.json", Data: []byte(manifest)},
			{Path: "personal/notes/a.md", Data: []byte("keep")},
		},
	}
	p, err := backup.Preview(ctx, b, files)
	if err != nil {
		t.Fatal(err)
	}
	b.Published, err = backup.Publish(ctx, b, files, p.Approval, false)
	if err != nil {
		t.Fatal(err)
	}
	files.Files = []models.File{{Path: "cairn.json", Data: []byte(`{"version":1,"entries":[]}`)}}
	p, err = backup.Preview(ctx, b, files)
	if err != nil || !slices.Equal(p.Removed, []string{"personal/notes/a.md"}) {
		t.Fatal(p, err)
	}
	if _, err = backup.Publish(ctx, b, files, p.Approval, false); err == nil {
		t.Fatal("removed without review")
	}
	if _, err = backup.Publish(ctx, b, files, p.Approval, true); err != nil {
		t.Fatal(err)
	}
	if _, err = backup.Preview(ctx, b, files); err == nil {
		t.Fatal("overwrote competing branch update")
	}
}
