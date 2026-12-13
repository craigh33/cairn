package cli_test

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
)

func TestReviewedWorkspace(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	w := cli.Workspace{Tool: "codex", Root: t.TempDir(), Repo: t.TempDir(), Project: "demo"}
	write(t, w.Repo, "AGENTS.md", "Keep project notes scoped.\n")
	items, err := w.Discover(ctx, io.Discard)
	if err != nil || len(items) != 1 {
		t.Fatalf("scan: %v, %d entries", err, len(items))
	}
	ids := []string{items[0].ID}
	prepare := func(output string) cli.Review {
		t.Helper()
		review, err := w.Prepare(ctx, items, ids, output, io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		return review
	}
	plan := prepare("")
	path := filepath.Join(w.Root, "cairn.json")
	write(t, w.Root, "cairn.json", "changed")
	if plan.Apply() == nil {
		t.Fatal("missed conflict")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := prepare("").Apply(); err != nil {
		t.Fatal(err)
	}
	if len(prepare("").Files()) != 0 {
		t.Fatal("repeated import changed checkout")
	}
	items, err = w.Inventory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	w.Tool = "claude"
	stage := t.TempDir()
	plan = prepare(stage)
	if err := plan.Apply(); err != nil {
		t.Fatal(err)
	}
	if len(prepare(stage).Files()) != 0 {
		t.Fatal("repeated staging changed files")
	}
	if _, err := os.Stat(filepath.Join(stage, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
}
