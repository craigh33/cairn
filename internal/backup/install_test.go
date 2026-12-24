package backup_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/craigh33/cairn/internal/backup"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/models"
)

func TestPrepareInstall(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	root := t.TempDir()
	prefs := config.Settings{Config: config.Config{Root: root}, PrivateDir: t.TempDir()}
	if err := os.WriteFile(filepath.Join(root, "cairn.json"), []byte(`{"version":1,"entries":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	old, err := backup.Build(ctx, prefs, backup.Selection{All: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	const manifest = `{"version":1,"entries":[{"id":"cedar","kind":"skill","scope":{},"source":{"tool":"kiro","format":"skill"},"path":"personal/skills/cedar","revision":1,"updated":"2026-12-12T00:00:00Z"}]}`
	proposed := backup.Inventory{
		Files: []models.File{
			{Path: "personal/skills/cedar/SKILL.md", Data: []byte("instructions")},
			{Path: "cairn.json", Data: []byte(manifest)},
		},
	}
	dir := filepath.Join(root, "personal", "skills", "cedar")
	if err = os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"extra", "SKILL.md"} {
		if err = os.WriteFile(filepath.Join(dir, file), []byte("keep"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err = backup.PrepareInstall(prefs, old, proposed, nil); err == nil {
			t.Fatal("claimed an existing asset", file)
		}
	}
	if err = os.Rename(dir, dir+".save"); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(dir+".save", dir); err != nil {
		t.Skip("requires symlinks")
	}
	if _, err = backup.PrepareInstall(prefs, old, proposed, nil); err == nil {
		t.Fatal("followed a linked bundle")
	}
}
