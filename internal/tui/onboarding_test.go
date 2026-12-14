package tui_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/config"
)

func TestAutoChooseBeforeSync(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".claude/projects/demo/memory/topic.md", "Excluded topic")
	fixture(t, home, ".claude/CLAUDE.md", "Excluded guidance")
	fixture(t, home, ".codex/AGENTS.md", "Use fixtures")
	s.complete(s.model.Init())
	s.show("[✓] claude")
	s.show("[✓] codex")
	s.show("[ ] cursor")
	s.press(' ')
	s.press(tea.KeyRight)
	s.show("[ ] claude")
	if s.press(tea.KeyEsc) == nil {
		t.Fatal("cannot quit setup")
	}
	for _, name := range []string{".cairn", ".local/state/cairn"} {
		if _, err := os.Stat(filepath.Join(home, name)); !os.IsNotExist(err) {
			t.Fatal("wrote before confirmation", name, err)
		}
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("Adopt configuration")
	s.show("1 selected")
	s.show("codex")
	prefs, err := config.ReadSettings("")
	if err != nil || !slices.Equal(prefs.Enabled(), []string{"codex"}) {
		t.Fatal("provider choices", err)
	}
	s.press(tea.KeyEsc)
	s.complete(s.press(tea.KeyEnter))
	s.show("No notes")
	s.press(tea.KeyEsc)
	s.complete(s.model.Init())
	s.show("Overview")
	s.complete(s.press(tea.KeyEnter))
	s.show("No notes")
}

func TestAutoSetupReview(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".claude/projects/demo/memory/topic.md", "Private topic")
	fixture(t, home, ".claude/CLAUDE.md", "Personal guidance")
	fixture(t, home, "demo/.git", "gitdir: example")
	fixture(t, home, "demo/.codex/config.toml", "")
	fixture(t, home, "demo/AGENTS.md", "Shared guidance")
	t.Chdir(filepath.Join(home, "demo"))
	s.complete(s.model.Init())
	s.show("[✓] codex")
	s.show("[ ] cursor")
	s.complete(s.press(tea.KeyEnter))
	s.show("2 selected")
	s.press('n')
	s.show("1 topic")
	s.press(tea.KeyEsc)
	s.press(' ')
	s.show("1 selected")
	s.complete(s.press('r'))
	s.show("Adopt into .cairn?")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.complete(s.press('a'))
	s.show("2 selected")
	s.complete(s.press('r'))
	s.complete(s.press('y'))
	s.show("2 adopted")
	data, err := os.ReadFile(filepath.Join(home, ".cairn", "cairn.json"))
	if err != nil || strings.Count(string(data), "cairn.managed") != 2 || strings.Contains(string(data), home) {
		t.Fatal("unexpected library", err)
	}
	data, err = os.ReadFile(filepath.Join(home, "demo", "AGENTS.md"))
	if err != nil || string(data) != "Shared guidance" {
		t.Fatal("changed original", err)
	}
	s.complete(s.model.Init())
	s.show("1 unchanged")
	s.complete(s.press('a'))
	s.show("No new configuration")
}

func TestAutoCompactImport(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".codex/AGENTS.md", "Use fixtures")
	fixture(t, home, "review.md", "Personal excerpt")
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 16})
	s.complete(s.model.Init())
	s.show("Enter Sync  Esc Quit")
	s.complete(s.press(tea.KeyEnter))
	s.show("r Review  Esc Skip")
	s.press(tea.KeyEsc)
	s.complete(s.press('i'))
	s.press('f')
	s.model.Update(tea.PasteMsg{Content: "~/review.md"})
	s.complete(s.press(tea.KeyEnter))
	s.show("Inactive [ ] review.md")
	s.show("r Review  Esc Back")
	s.press(tea.KeyEnter)
	s.show("personal/notes/review.md")
	s.press(tea.KeyEsc)
	s.press(' ')
	s.complete(s.press('r'))
	s.show("Save private memories?")
	s.press(tea.KeyEsc)
	s.show("Inactive [✓] review.md")
}
