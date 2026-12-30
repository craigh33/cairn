package dotfiles_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

type noWrites struct{}

func (noWrites) RestoreMemories(context.Context, []service.Change, []models.Retirement) error {
	panic("invalid input reached storage")
}

func TestBackup(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ name, first, second string }{
		{"case", "Note.md", "note.md"},
		{"unicode", "Caf\u00e9.md", "Cafe\u0301.md"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			a := models.Memory{Entry: models.Entry{
				ID: "a", Kind: models.Note, Path: "personal/notes/" + test.first,
				Source: models.Origin{Tool: "codex", Format: "markdown"}, Revision: 1, Updated: time.Now().UTC(),
			}, Content: "first"}
			b := a
			b.ID, b.Path, b.Content = "b", "personal/notes/"+test.second, "second"
			storeFixture(t, filepath.Join(root, test.first), []byte("probe"), false)
			_, probe := os.Stat(filepath.Join(root, test.second))
			folder := filepath.Join(root, "backup")
			err := dotfiles.Backup(folder, []models.Memory{a, b})
			if probe == nil {
				_, manifest := os.Stat(filepath.Join(folder, "cairn.json"))
				if err == nil || !errors.Is(manifest, os.ErrNotExist) {
					t.Fatal("published an ambiguous backup", err, manifest)
				}
				return
			}
			if !errors.Is(probe, os.ErrNotExist) || err != nil {
				t.Fatal("expected distinct files", probe, err)
			}
			plan := filesystem.NewPlan(folder)
			first, firstErr := dotfiles.SelectedNote(plan, a.ID)
			second, secondErr := dotfiles.SelectedNote(plan, b.ID)
			if firstErr != nil || secondErr != nil || first.Content != a.Content || second.Content != b.Content {
				t.Fatal("lost distinct notes", firstErr, secondErr)
			}
		})
	}
}

func TestRestoreRejectsIncompleteAndFutureCheckouts(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, data := range []string{
		`{"version":3,"entries":[]}`,
		`{"version":1,"entries":[],"unexpected":true}`,
		`{"version":1,"entries":[]}{}`,
		`{"version":1,"entries":[{"id":"test","path":"absent.md","kind":"note","source":{"tool":"cairn","format":"markdown"},"revision":1,"scope":{},"updated":"2026-12-12T00:00:00Z"}]}`,
	} {
		if err := os.WriteFile(filepath.Join(root, "cairn.json"), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := dotfiles.RestoreWithRetirements(t.Context(), root, noWrites{}, nil); err == nil {
			t.Fatal("accepted invalid checkout")
		}
	}
}

func TestRestoreWithRetirements(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeBackup(t, root, "case")
	note, err := dotfiles.SelectedNote(filesystem.NewPlan(root), "a")
	if err != nil {
		t.Fatal(err)
	}
	hashes, err := service.RetirementFingerprints(note)
	if err != nil {
		t.Fatal(err)
	}
	known := map[string]models.Retirement{
		note.ID: {
			ID: note.ID, ScopeID: models.StableID("retired", note.Scope, ""),
			Revision: note.Revision, Fingerprints: hashes,
		},
	}
	_, err = dotfiles.RestoreWithRetirements(t.Context(), root, noWrites{}, known)
	if !errors.Is(err, filesystem.ErrFileAlias) {
		t.Fatal("restored a retired file under another ID", err)
	}
}

func TestRejectMismatchedAndLinkedNotes(t *testing.T) {
	t.Parallel()
	for _, test := range []string{"scope", "link", "manifest", "encoding", "case", "unicode"} {
		t.Run(test, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeBackup(t, root, test)
			if _, err := dotfiles.RestoreWithRetirements(t.Context(), root, noWrites{}, nil); err == nil {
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
	a, b := "a.md", "b.md"
	switch test {
	case "case":
		b = "A.md"
	case "unicode":
		a, b = "Caf\u00e9.md", "Cafe\u0301.md"
	}
	entry := `{"id":"b","path":"personal/notes/` + b + `","kind":"note","source":{"tool":"cairn","format":"markdown"},"revision":1,"scope":` + scope + `,"updated":"2026-12-12T00:00:00Z"}`
	first := `{"id":"a","path":"personal/notes/` + a + `","kind":"note","source":{"tool":"cairn","format":"markdown"},"revision":1,"scope":{},"updated":"2026-12-12T00:00:00Z"}`
	manifest := `{"version":1,"entries":[` + first + "," + entry + "]}"
	storeFixture(t, filepath.Join(root, "cairn.json"), []byte(manifest), test == "manifest")
	storeFixture(t, filepath.Join(dir, a), []byte("first"), false)
	if test == "case" || test == "unicode" {
		if err := os.Link(filepath.Join(dir, a), filepath.Join(dir, b)); err != nil && !errors.Is(err, os.ErrExist) {
			t.Fatal(err)
		}
		return
	}
	body := []byte("second")
	if test == "encoding" {
		body = []byte{0xff}
	}
	storeFixture(t, filepath.Join(dir, b), body, test == "link")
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
