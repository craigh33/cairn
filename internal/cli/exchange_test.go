package cli_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/sqlite"
)

func machine(t *testing.T) func(int, ...string) string {
	t.Helper()
	dir := t.TempDir()
	open := func(ctx context.Context, _ config.Config) (*repository.Notes, error) {
		return sqlite.Open(ctx, filepath.Join(dir, "notes.sqlite"))
	}
	return func(expected int, args ...string) string {
		t.Helper()
		var out, diagnostics bytes.Buffer
		if got := cli.Execute(
			t.Context(),
			append([]string{"memory"}, args...),
			"dev",
			&out,
			&diagnostics,
			open,
		); got != expected {
			t.Fatalf("%s exit %d: %s", args[0], got, diagnostics.String())
		}
		return out.String()
	}
}

func TestNoteExchange(t *testing.T) {
	t.Parallel()
	a, b := machine(t), machine(t)
	root := t.TempDir()
	id := strings.Fields(a(0, "add", "--project", "demo", "first"))[0]
	a(0, "add", "private note")
	a(0, "push", "--root", root, "--dry-run", id)
	if files, err := os.ReadDir(root); err != nil || len(files) != 0 {
		t.Fatal("dry run persisted a note")
	}
	a(0, "push", "--root", root, id)
	if a(0, "push", "--root", root, id) != "" {
		t.Fatal("unexpected repeat")
	}
	b(0, "pull", "--root", root, id)
	b(0, "pull", "--root", root, id)
	if b(0, "list") != "" {
		t.Fatal("leaked personal note")
	}
	b(0, "update", "--revision", "1", id, "second")
	b(0, "update", "--revision", "2", id, "third")
	b(0, "push", "--root", root, id)
	a(0, "pull", "--root", root, id)
	if !strings.Contains(a(0, "show", id), "r3  third") {
		t.Fatal("missing remote update")
	}
	a(0, "update", "--revision", "3", id, "local")
	b(0, "update", "--revision", "3", id, "other")
	b(0, "push", "--root", root, id)
	a(1, "push", "--root", root, id)
	a(1, "pull", "--root", root, id)
	if !strings.Contains(a(0, "show", id), "local") {
		t.Fatal("lost local edit")
	}
	if !strings.Contains(b(0, "show", id), "other") {
		t.Fatal("lost other edit")
	}
}

func TestMixedCheckout(t *testing.T) {
	t.Parallel()
	root, repo := t.TempDir(), t.TempDir()
	write(t, repo, "CLAUDE.md", "Instruction")
	write(t, repo, "review.md", "Reviewed text")
	guide := importOne(t, repo, root, "claude", "")
	file := filepath.Join(repo, "review.md")
	args := []string{"--root", root, "--file", file, "--project", "demo", "--from", "codex"}
	id := scan(t, args)[0].ID
	transfer(t, 0, append(append([]string{"import"}, args...), id)...)
	a := machine(t)
	a(1, "pull", "--root", root, guide)
	a(0, "pull", "--root", root, id)
	if !strings.Contains(a(0, "show", "--json", id), `"tool":"codex"`) {
		t.Fatal("lost origin")
	}
	a(0, "update", "--revision", "1", id, "updated")
	write(t, root, "projects/demo/notes/review.md", "unrelated local edit")
	a(1, "push", "--root", root, id)
	if !strings.Contains(transfer(t, 0, "inventory", "--root", root), guide) {
		t.Fatal("lost guidance")
	}
	secret := strings.Fields(a(0, "add", "password=synthetic-private-value"))[0]
	if a(1, "push", "--root", root, "--dry-run", secret) != "" {
		t.Fatal("leaked note")
	}
}
