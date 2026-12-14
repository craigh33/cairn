package cli_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/models"
)

func TestClaudeWorkspace(t *testing.T) {
	profile := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", profile)
	t.Setenv("CLAUDE_CODE_PROJECT_DIR_NAME", "sample")
	w := cli.Workspace{Repo: t.TempDir(), Tool: "claude", Project: "demo"}
	root := filepath.Join(profile, "projects", "sample", "memory")
	write(t, root, "topic.md", "Example")
	write(t, root, "MEMORY.md", "Standalone\n[missing](missing.md)")
	write(t, profile, "projects/another/memory/leak.md", "Excluded")
	path, err := w.TopicRoot()
	if err != nil || path != root {
		t.Fatalf("%q %v", path, err)
	}
	var diag bytes.Buffer
	items, err := w.Topics(t.Context(), "", &diag)
	if err != nil || len(items) != 1 || !strings.Contains(diag.String(), "Missing") ||
		!strings.Contains(diag.String(), "excerpt") {
		t.Fatal(err, diag.String())
	}
	item := items[0]
	if item.Kind != models.Note || item.Scope.Project != w.Project || item.Source.Tool != w.Tool ||
		item.Extensions["native.path"] != "memory/topic.md" {
		t.Fatal("wrong note identity")
	}
	scan := []string{"scan", "--from", "claude", "--memory", "--repo", w.Repo, "--project", w.Project}
	output := transfer(t, 0, scan...)
	if !strings.Contains(output, item.ID) || strings.Contains(output, "leak.md") {
		t.Fatal(output)
	}
	explicit := transfer(t, 0, "scan", "--from", "claude", "--memory-dir", root, "--project", w.Project)
	if explicit != output {
		t.Fatal("CLI scans disagree")
	}
	transfer(t, 1, append(scan, "--memory-dir", root)...)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := w.Topics(ctx, path, io.Discard); !errors.Is(err, context.Canceled) {
		t.Fatal("ignored cancellation")
	}
	t.Setenv("CLAUDE_CODE_PROJECT_DIR_NAME", "unmapped")
	transfer(t, 1, scan...)
	if _, err := os.Stat(filepath.Join(profile, "projects", "unmapped")); !os.IsNotExist(err) {
		t.Fatal("created a store")
	}
}

func TestReviewedFileSelection(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "example.md")
	write(t, dir, "example.md", "Review this.")
	for _, tool := range []string{"claude", "codex", "cursor", "kiro", "antigravity"} {
		w := cli.Workspace{Tool: tool, Project: "demo"}
		items, err := w.ReviewedFile(file)
		if err != nil || len(items) != 1 || items[0].Kind != models.Note || items[0].Scope.Project != "demo" ||
			items[0].Source.Tool != tool {
			t.Fatalf("%s: %v", tool, err)
		}
		if output := transfer(
			t,
			0,
			"scan",
			"--from",
			tool,
			"--file",
			file,
			"--project",
			"demo",
		); !strings.Contains(
			output,
			items[0].ID,
		) {
			t.Fatalf("%s identity mismatch", tool)
		}
	}
	w := cli.Workspace{Tool: "cursor"}
	if _, err := w.ReviewedFile(file); err == nil {
		t.Fatal("personal Cursor note")
	}
	w.Tool = "kiro"
	for name, content := range map[string]string{"secret.md": "password=sample", "space.md": "  ", "binary.md": "\x00", ".kiro/identities/fixture/memories/test.md": "private", "other.jsonl": "{}"} {
		write(t, dir, name, content)
		if _, err := w.ReviewedFile(filepath.Join(dir, name)); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}
