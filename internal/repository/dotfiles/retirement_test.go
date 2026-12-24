package dotfiles_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
)

func TestPublishRetirement(t *testing.T) {
	t.Parallel()
	root, backup := t.TempDir(), t.TempDir()
	path := "personal/notes/old.md"
	file := filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	m := models.Retirement{
		ID:           "old",
		ScopeID:      models.StableID("retired", models.Scope{}, ""),
		Revision:     1,
		Fingerprints: []string{strings.Repeat("a", 64)},
	}
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte("Original")))
	if err := dotfiles.PublishRetirement(root, backup, m, "", ""); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("External edit"), 0o600); err != nil {
		t.Fatal(err)
	}
	if dotfiles.PublishRetirement(root, backup, m, path, digest) == nil {
		t.Fatal("removed an edited file after a retry")
	}
	if err := os.WriteFile(file, []byte("Original"), 0o600); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(root, "cairn.json")
	before, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	entry := models.Entry{
		ID:       "other",
		Kind:     models.Note,
		Source:   models.Origin{Tool: "cairn", Format: "markdown"},
		Revision: 1,
		Updated:  time.Now().UTC(),
		Path:     path,
	}
	other, err := json.Marshal(
		models.Manifest{Version: 1, Retired: []models.Retirement{m}, Entries: []models.Entry{entry}},
	)
	if err != nil || os.WriteFile(manifest, other, 0o600) != nil {
		t.Fatal("failed to declare the replacement", err)
	}
	if dotfiles.PublishRetirement(root, backup, m, path, digest) == nil {
		t.Fatal("removed another entry's file")
	}
	if raw, err := os.ReadFile(file); err != nil || string(raw) != "Original" {
		t.Fatal("replacement was modified", err)
	}
	if err = os.WriteFile(manifest, before, 0o600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = dotfiles.PublishRetirement(root, backup, m, path, digest); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("the managed copy still exists", err)
	}
}
