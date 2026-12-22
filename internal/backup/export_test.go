package backup_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/craigh33/cairn/internal/backup"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/models"
)

func TestExportFailure(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CODEX_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	prefs := config.Settings{Config: config.Config{Root: filepath.Join(home, "library")}}
	t.Setenv("KIRO_HOME", filepath.Join(home, "custom-kiro"))
	if _, err := backup.NewDestination(prefs, filepath.Join(home, "custom-kiro", ".cairn")); err == nil {
		t.Fatal("accepted the active Kiro profile")
	}
	parent := t.TempDir()
	destination := filepath.Join(parent, "copy")
	d, err := backup.NewDestination(prefs, destination)
	if err != nil {
		t.Fatal(err)
	}
	files := backup.Inventory{Files: []models.File{
		{Path: "personal/notes/one.md", Data: []byte("first")},
		{Path: "cairn.json", Data: []byte("invalid manifest")},
	}}
	if d.Write(t.Context(), files) == nil {
		t.Fatal("published an incomplete staged export")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if d.Write(ctx, files) == nil {
		t.Fatal("continued after cancellation")
	}
	if found, e := os.ReadDir(parent); e != nil || len(found) != 0 {
		t.Fatal("left partial files", found, e)
	}
	if err = os.Mkdir(destination, 0o700); err != nil {
		t.Fatal(err)
	}
	if d.Write(t.Context(), files) == nil {
		t.Fatal("reused a changed destination")
	}
	if err = os.Symlink(destination, filepath.Join(parent, "link")); err != nil {
		t.Skip(err)
	}
	if _, err = backup.NewDestination(prefs, filepath.Join(parent, "link")); err == nil {
		t.Fatal("accepted a linked destination")
	}
}
