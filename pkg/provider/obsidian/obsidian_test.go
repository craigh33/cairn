package obsidian_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/obsidian"
)

func fixture(t *testing.T, dir, name, data string) {
	t.Helper()
	full := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestScan(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	const body = "> [!info] Why\r\n[[Other note]] ![[Embed]] #history ^block"
	const raw = "\ufeff---\r\naliases: [north]\r\ntags: [trail]\r\n---\r\n" + body
	fixture(t, dir, "A hill/雪.md", raw)
	fixture(t, dir, "B/雪.md", raw)
	for _, name := range []string{".obsidian/x.md", ".other/x.md", ".git/x.md", ".trash/x.md", "Trash/x.md", "Attachments/copied.md", "x.canvas", "y.base", "z.png"} {
		fixture(t, dir, name, "hidden")
	}
	fixture(t, dir, "huge.md", strings.Repeat("a", 1+256<<10))
	fixture(t, dir, "unknown.md", "\x80")
	fixture(t, dir, "bad.md", "---\nkey: [\n---\nExample")
	fixture(t, dir, "cred.md", "---\npassword: example\n---\nExample")
	p, err := obsidian.Scan(t.Context(), dir, nil)
	if err != nil || len(p.Files) != 2 || !p.Duplicates["雪.md"] || len(p.Skipped) != 5 {
		t.Fatal(err, len(p.Files), p.Skipped)
	}
	first := obsidian.Memory("folder", models.Scope{}, p.Files[0])
	second := obsidian.Memory("folder", models.Scope{}, p.Files[1])
	if first.ID == second.ID || first.Content != raw || first.Extensions["native.path"] != "A hill/雪.md" {
		t.Fatal("lost raw content or relative identity")
	}
	if got, ok := obsidian.Body(first.Content); !ok || got != body {
		t.Fatal("unexpected body")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = obsidian.Scan(ctx, dir, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestSelectionRejectsLinksAndTraversal(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	outside := t.TempDir()
	fixture(t, outside, "other.md", "private")
	if err := os.Symlink(outside, filepath.Join(dir, "linked")); err != nil {
		t.Skip("symlinks unavailable")
	}
	fixture(t, dir, ".obsidian/hidden.md", "private")
	p, err := obsidian.Scan(
		t.Context(),
		dir,
		[]string{"linked/other.md", "../other.md", ".obsidian/hidden.md", "gone.md"},
	)
	if err != nil || len(p.Files) != 0 || p.Missing != 1 {
		t.Fatal(err, p)
	}
	if _, err = obsidian.Scan(t.Context(), filepath.Join(dir, ".obsidian"), nil); err == nil {
		t.Fatal("accepted hidden tree")
	}
}
