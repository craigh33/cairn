package tui_test

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestSwitchReview(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, "garden/.git/HEAD", "fixture")
	fixture(
		t,
		home,
		"garden/.claude/skills/check/SKILL.md",
		"---\nname: check\ndescription: Check docs\n---\nVerify examples.",
	)
	fixture(t, home, ".claude/CLAUDE.md", "Personal")
	fixture(t, home, ".codex/config.toml", "")
	repo := filepath.Join(home, "garden")
	t.Chdir(repo)
	s.complete(s.model.Init())
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('w'))
	s.show("Switch agent")
	s.press('m')
	s.complete(s.press(tea.KeyEnter))
	s.show("Use with Codex?")
	s.show("/   garden-")
	s.show("future notes")
	s.press(tea.KeyEsc)
	if _, err := os.Stat(filepath.Join(repo, ".agents")); !os.IsNotExist(err) {
		t.Fatal("preview wrote files")
	}
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("Ready for Codex")
	s.show("$cairn Remember")
	s.show("codex --disable omit_skill_descriptions")
	s.press(tea.KeyEsc)
	s.show("Overview")
	for _, name := range []string{"check", "cairn"} {
		if _, err := os.Stat(filepath.Join(repo, ".agents/skills", name, "SKILL.md")); err != nil {
			t.Fatal(err)
		}
	}
	s.complete(s.press('w'))
	s.press('m')
	s.complete(s.press(tea.KeyEnter))
	s.show("Project status")
	s.show("$cairn Remember")
	s.press(tea.KeyEsc)
	s.press('j')
	s.press('s')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("Ready for Claude Code")
	s.show("/cairn Remember")
	s.show("/cairn wrap-up")
	if _, err := os.Stat(filepath.Join(repo, ".claude/settings.local.json")); err != nil {
		t.Fatal("startup hook missing", err)
	}
}
