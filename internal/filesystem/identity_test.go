package filesystem_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
)

func TestPortablePathKey(t *testing.T) {
	t.Parallel()
	first := filesystem.PortablePathKey("personal/notes/Café.md")
	if first != filesystem.PortablePathKey("personal/NOTES/cafe\u0301.md") ||
		first == filesystem.PortablePathKey("personal/notes/cafe.md") {
		t.Fatal("incorrect portable path comparison")
	}
}

func TestPortablePaths(t *testing.T) {
	t.Parallel()
	paths := make(filesystem.PortablePaths)
	first := models.Entry{ID: "first", Path: "personal/notes/Café.md"}
	other := models.Entry{ID: "other", Path: "personal/notes/cafe\u0301.md"}
	paths.Reserve(first)
	paths.Reserve(first)
	if paths.Conflicts(first) || !paths.Conflicts(other) {
		t.Fatal("expected only the original owner")
	}
	paths.Release(first)
	if paths.Conflicts(other) {
		t.Fatal("path still reserved after retirement")
	}
	paths.Reserve(first)
	paths.Reserve(other)
	paths.Release(other)
	paths.Reserve(first)
	if !paths.Conflicts(first) || !paths.Conflicts(other) {
		t.Fatal("ambiguous owner")
	}
}

func TestDirectoryID(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	path := filepath.Join(home, "garden")
	if _, err := filesystem.DirectoryID(path); err == nil {
		t.Fatal("accepted missing folder")
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	id, err := filesystem.DirectoryID(path)
	if err != nil || id == "" {
		t.Fatal("missing identity", err)
	}
	file := filepath.Join(path, "note.md")
	if err = os.WriteFile(file, []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, e := filesystem.DirectoryID(file); e == nil {
		t.Fatal("accepted regular file")
	}
	if again, e := filesystem.DirectoryID(path); e != nil || again != id {
		t.Fatal("file changed directory identity", e)
	}
	if err = os.Rename(path, filepath.Join(home, "old")); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if other, e := filesystem.DirectoryID(path); e != nil || other == id {
		t.Fatal("missed checkout replacement", e)
	}
}

func TestDirectoryInfo(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	path, moved := filepath.Join(home, "exports"), filepath.Join(home, "moved")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	info, id, err := filesystem.DirectoryInfo(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(path, moved); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	original, oldID, err := filesystem.DirectoryInfo(moved)
	if err != nil || oldID != id || !os.SameFile(info, original) {
		t.Fatal("lost the reviewed folder", err)
	}
	replacement, newID, err := filesystem.DirectoryInfo(path)
	if err != nil || newID == id || os.SameFile(info, replacement) {
		t.Fatal("matched the replacement folder", err)
	}
}
