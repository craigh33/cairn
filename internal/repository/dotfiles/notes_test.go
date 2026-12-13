package dotfiles_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/service"
)

type noWrites struct{ service.Store }

func (noWrites) Save(context.Context, []service.Change) error {
	panic("invalid input reached storage")
}

func TestRestoreRejectsIncompleteAndFutureCheckouts(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, data := range []string{
		`{"version":2,"entries":[]}`,
		`{"version":1,"entries":[],"unexpected":true}`,
		`{"version":1,"entries":[]}{}`,
		`{"version":1,"entries":[{"id":"test","path":"absent.md","kind":"note","source":{"tool":"cairn","format":"markdown"},"revision":1,"scope":{},"updated":"2026-12-12T00:00:00Z"}]}`,
	} {
		if err := os.WriteFile(filepath.Join(root, "cairn.json"), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := dotfiles.Restore(t.Context(), root, noWrites{}); err == nil {
			t.Fatal("accepted invalid checkout")
		}
	}
}

func TestRejectMismatchedAndLinkedNotes(t *testing.T) {
	t.Parallel()
	for _, test := range []string{"scope", "link", "manifest", "encoding"} {
		t.Run(test, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeBackup(t, root, test)
			if err := dotfiles.Restore(t.Context(), root, noWrites{}); err == nil {
				t.Fatal("invalid backup accepted")
			}
		})
	}
}

func writeBackup(t *testing.T, root, test string) {
	t.Helper()
	dir := filepath.Join(root, "personal", "notes")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	scope := "{}"
	if test == "scope" {
		scope = `{"project":"demo"}`
	}
	entry := `{"id":"b","path":"personal/notes/b.md","kind":"note","source":{"tool":"cairn","format":"markdown"},"revision":1,"scope":` + scope + `,"updated":"2026-12-12T00:00:00Z"}`
	first := `{"id":"a","path":"personal/notes/a.md","kind":"note","source":{"tool":"cairn","format":"markdown"},"revision":1,"scope":{},"updated":"2026-12-12T00:00:00Z"}`
	manifest := `{"version":1,"entries":[` + first + "," + entry + "]}"
	storeFixture(t, filepath.Join(root, "cairn.json"), []byte(manifest), test == "manifest")
	storeFixture(t, filepath.Join(dir, "a.md"), []byte("first"), false)
	body := []byte("second")
	if test == "encoding" {
		body = []byte{0xff}
	}
	storeFixture(t, filepath.Join(dir, "b.md"), body, test == "link")
}

func storeFixture(t *testing.T, name string, data []byte, link bool) {
	t.Helper()
	if link {
		if err := os.Symlink(filepath.Base(name)+".original", name); err != nil {
			t.Fatal(err)
		}
		name += ".original"
	}
	if err := os.WriteFile(name, data, 0o600); err != nil {
		t.Fatal(err)
	}
}
