package cursor_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/cursor"
)

func TestNestedRulePreview(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	const name = "api/.cursor/rules/check.mdc"
	const data = "---\nalwaysApply: false\nglobs: ['*.go']\ncustom: keep\n---\nReview."
	writeRule(t, dir, name, data)
	p := cursor.New(dir)
	item := readRule(t, p)
	files, err := p.RenderRule(t.Context(), item)
	if err != nil || len(files) != 1 || files[0].Path != name || string(files[0].Data) != data {
		t.Fatal(files, err)
	}
	if readRule(t, p).ID != item.ID {
		t.Fatal("identity changed")
	}
	checkInvalid(t, p, item)
}
func writeRule(t *testing.T, dir, name, data string) {
	t.Helper()
	file := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}
func readRule(t *testing.T, p cursor.Provider) models.Artifact {
	t.Helper()
	scope := models.Scope{Project: "demo", Directory: "api"}
	items, err := p.Instructions(t.Context(), scope)
	if err != nil || len(items) != 1 || items[0].Activation != "glob" || items[0].Scope != scope {
		t.Fatal(items, err)
	}
	return items[0]
}
func checkInvalid(t *testing.T, p cursor.Provider, item models.Artifact) {
	t.Helper()
	for _, body := range []string{"alwaysApply: true\nglobs: '*.go'", "globs: '*.go'", "alwaysApply: false\nglobs: [1]"} {
		item.Files[0].Data = []byte("---\n" + body + "\n---\nReview.")
		if _, err := p.RenderRule(t.Context(), item); err == nil {
			t.Fatal("unsafe selector rendered")
		}
	}
}
