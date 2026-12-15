package cli_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestRefreshOnStart(t *testing.T) {
	home, repo := switchHome(t)
	runRefresh(t)
	preview := runProject(t, 0, "switch", "codex", "--on-start")
	if !strings.Contains(preview, "cairn agent session-start codex") {
		t.Fatal(preview)
	}
	if _, err := os.Stat(filepath.Join(repo, ".codex/hooks.json")); !os.IsNotExist(err) {
		t.Fatal("preview created hook")
	}
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	if out := runProject(t, 0, "switch", "codex", "--on-start"); !strings.Contains(out, "No eligible changes") {
		t.Fatal(out)
	}
	runProject(t, 0, "agent", "wrap-up", "0", "Untrusted progress")
	key := regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(repo, "-")
	base := ".claude/projects/" + key + "/memory/"
	write(t, home, base+"current.md", "Migration uses cedar")
	write(t, home, ".claude/projects/other/memory/unrelated.md", "Migration uses oak")
	if out := runProject(t, 0, "agent", "session-start", "claude"); out != "" {
		t.Fatal("startup approval crossed agents")
	}
	if out := runProject(t, 0, "agent", "search", "migration"); strings.Contains(out, "cedar") {
		t.Fatal("unapproved refresh")
	}
	out := runProject(t, 0, "agent", "session-start", "codex")
	if strings.Contains(out, "cedar") || strings.Contains(out, "Untrusted") ||
		!strings.Contains(out, "handoff is available") || strings.Count(out, "cairn agent search") != 1 {
		t.Fatal(out)
	}
	if out = runProject(t, 0, "agent", "search", "migration"); !strings.Contains(out, "cedar") {
		t.Fatal(out)
	}
	if r := runRefresh(t); r.New != 1 || r.Unchanged != 1 {
		t.Fatal("refreshed outside the project", r)
	}
	write(t, home, base+"current.md", "Migration uses pine")
	runProject(t, 0, "agent", "session-start", "codex")
	if out = runProject(t, 0, "agent", "search", "migration"); !strings.Contains(out, "pine") {
		t.Fatal(out)
	}
	write(t, home, base+"sensitive.md", "token=excluded")
	if out = runProject(
		t,
		0,
		"agent",
		"session-start",
		"codex",
	); !strings.Contains(out, "incomplete") ||
		strings.Contains(out, "excluded") {
		t.Fatal(out)
	}
	write(t, repo, "sub/.git/HEAD", "fixture")
	t.Chdir(filepath.Join(repo, "sub"))
	if out = runProject(t, 0, "agent", "session-start", "codex"); out != "" {
		t.Fatal("nested repo received a notice")
	}
	runProject(t, 1, "agent", "handoff")
	t.Chdir(repo)
	runProject(t, 0, "agent", "disconnect")
	runProject(t, 0, "switch", "codex", "--with-memory", "--apply")
	if out = runProject(t, 0, "agent", "session-start", "codex"); out != "" {
		t.Fatal("startup re-enabled silently")
	}
}

func TestExistingProjectHook(t *testing.T) {
	_, repo := switchHome(t)
	runRefresh(t)
	const name = ".claude/settings.local.json"
	const original = `{"permissions": {"allow": []}}`
	write(t, repo, name, original)
	runProject(t, 1, "switch", "claude", "--on-start", "--apply")
	if raw, err := os.ReadFile(filepath.Join(repo, name)); err != nil || string(raw) != original {
		t.Fatal("overwrote settings", err)
	}
	runProject(t, 1, "agent", "handoff")
}
