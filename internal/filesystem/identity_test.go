package filesystem_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/craigh33/cairn/internal/filesystem"
)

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
