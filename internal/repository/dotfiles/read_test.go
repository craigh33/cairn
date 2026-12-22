package dotfiles_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
)

func TestReadEntry(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeBackup(t, dir, "complete")
	m, _, err := dotfiles.Load(filesystem.NewPlan(dir))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(dir, m.Entries[1].Path)); err != nil {
		t.Fatal(err)
	}
	first := m.Entries[0]
	item, err := dotfiles.ReadEntry(t.Context(), dir, first)
	if err != nil || len(item.Files) != 1 || string(item.Files[0].Data) != "first" {
		t.Fatal(err)
	}
	first.Scope.Project = "other"
	if _, err = dotfiles.ReadEntry(t.Context(), dir, first); err == nil {
		t.Fatal("accepted a path outside its scope")
	}
}
