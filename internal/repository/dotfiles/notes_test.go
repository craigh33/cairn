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
