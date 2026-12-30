package tui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestManagedProviderReview(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".claude/CLAUDE.md", "Original")
	fixture(t, home, ".codex/config.toml", "")
	s.complete(s.model.Init())
	s.press('g')
	s.complete(s.press(tea.KeyEnter))
	s.show("Enable automatic")
	s.press('p')
	s.show("Import privately?")
	s.complete(s.press('y'))
	s.complete(s.press('a'))
	s.complete(s.press('r'))
	s.complete(s.press('y'))
	s.complete(s.press('m'))
	s.show("Managed files")
	s.press('d')
	s.show("[✓] Claude Code")
	s.press('j')
	s.press(' ')
	s.complete(s.press('\x13'))
	s.complete(s.press('y'))
	s.press('e')
	s.model.Update(tea.PasteMsg{Content: " Updated"})
	s.complete(s.press('\x13'))
	s.show("Save portable configuration?")
	s.complete(s.press('y'))
	s.complete(s.press('r'))
	s.show("Apply 2 active files?")
	s.press(tea.KeyEsc)
	if _, err := os.Stat(filepath.Join(home, ".codex/AGENTS.md")); !os.IsNotExist(err) {
		t.Fatal("preview wrote files")
	}
	s.complete(s.press('r'))
	s.complete(s.press('y'))
	s.show("2 files written")
	s.complete(s.press('r'))
	s.show("No eligible updates")
	for _, name := range []string{".claude/CLAUDE.md", ".codex/AGENTS.md"} {
		data, err := os.ReadFile(filepath.Join(home, name))
		if err != nil || !strings.Contains(string(data), "Updated") {
			t.Fatal("missing guidance", name, err)
		}
	}
}

func TestManagedRestoreProject(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".claude/projects/test/memory/private.md", "Private test")
	fixture(t, home, "demo/.git", "gitdir: example")
	fixture(t, home, "demo/CLAUDE.md", "Build first.")
	fixture(t, home, "demo/.claude/skills/check/SKILL.md", "---\nname: check\ndescription: Check docs\n---\nReview.")
	fixture(t, home, "demo/.claude/skills/check/assets/test.txt", "Example.")
	t.Chdir(filepath.Join(home, "demo"))
	s.complete(s.model.Init())
	s.press('g')
	s.complete(s.press(tea.KeyEnter))
	s.show("Enable automatic")
	s.press('p')
	s.show("Import privately?")
	s.complete(s.press('y'))
	s.show("1 skill")
	s.complete(s.press('a'))
	s.show("2 selected")
	s.complete(s.press('r'))
	s.complete(s.press('y'))
	s.show("2 adopted")
	other, next := firstSession(t)
	if err := os.CopyFS(filepath.Join(next, ".cairn"), os.DirFS(filepath.Join(home, ".cairn"))); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(next, "renamed")
	fixture(t, repo, ".git", "gitdir: example")
	t.Chdir(repo)
	other.complete(other.model.Init())
	other.show("Overview")
	other.press('/')
	other.complete(other.press(tea.KeyEnter))
	other.show("No notes")
	other.press(tea.KeyEsc)
	other.complete(other.press('m'))
	other.press('r')
	other.show("Repository directory")
	other.show("Review provider file updates")
	other.press(tea.KeyEnter)
	other.show("Enter an absolute path or use ~/")
	other.model.Update(tea.PasteMsg{Content: "~/renamed"})
	other.press(tea.KeyEnter)
	other.show("Remember this project locally?")
	other.complete(other.press('y'))
	other.show("Apply 3 active files?")
	if _, err := os.Stat(filepath.Join(repo, "CLAUDE.md")); !os.IsNotExist(err) {
		t.Fatal("approval skipped")
	}
	other.complete(other.press('y'))
	other.show("3 files written")
	other.complete(other.press('r'))
	other.show("No eligible updates")
	if data, err := os.ReadFile(
		filepath.Join(repo, ".claude/skills/check/assets/test.txt"),
	); err != nil ||
		string(data) != "Example." {
		t.Fatal("skill missing", err)
	}
}
