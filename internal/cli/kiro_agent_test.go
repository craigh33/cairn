package cli_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
)

func TestKiroAgentResources(t *testing.T) {
	t.Parallel()
	repo, root, dest := t.TempDir(), t.TempDir(), t.TempDir()
	const file = ".kiro/agents/review.json"
	const config = `{"resources":["file://.kiro/steering/**/*.md"],"description":"private agent fields"}`
	write(t, repo, file, config)
	write(t, repo, ".kiro/steering/style.md", "Keep functions short.")
	fixture(t, repo, "kiro/native-skill.md.txt", ".kiro/skills/check-heading/SKILL.md")
	args := []string{"--from", "kiro", "--repo", repo, "--project", "demo", "--root", root}
	items := scan(t, args)
	var out, diagnostics bytes.Buffer
	if cli.Execute(
		t.Context(),
		append([]string{"scan", "--agent", "review", "--json"}, args...),
		"dev",
		&out,
		&diagnostics,
		nil,
	) != 0 {
		t.Fatal(diagnostics.String())
	}
	if !strings.Contains(diagnostics.String(), "skill://.kiro/skills/check-heading/SKILL.md") ||
		strings.Contains(diagnostics.String(), "style.md") ||
		strings.Contains(out.String()+diagnostics.String(), "private agent fields") {
		t.Fatal("unexpected diagnostics")
	}
	transfer(t, 0, append(append([]string{"import"}, args...), items[1].ID)...)
	write(t, dest, file, config)
	apply := []string{
		"apply",
		"--to",
		"kiro",
		"--client",
		"v3",
		"--root",
		root,
		"--project",
		"demo",
		"--output",
		dest,
		"--agent",
		"review",
		items[1].ID,
	}
	transfer(t, 0, apply...)
	if data, err := os.ReadFile(filepath.Join(dest, file)); err != nil || string(data) != config {
		t.Fatal("configuration changed")
	}
	if _, err := os.Stat(filepath.Join(root, file)); !os.IsNotExist(err) {
		t.Fatal("configuration copied")
	}
}

func TestRejectAgentPaths(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	write(t, repo, ".kiro/agents/bad.json", "invalid")
	if err := os.Symlink("bad.json", filepath.Join(repo, ".kiro/agents/link.json")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"bad", "link", "../outside", "missing"} {
		transfer(t, 1, "scan", "--from", "kiro", "--repo", repo, "--project", "demo", "--agent", name)
	}
	transfer(t, 1, "scan", "--from", "codex", "--agent", "review")
}
