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
	s.complete(s.press(tea.KeyEnter))
	s.show("Enable automatic")
	s.press(tea.KeyEsc)
	s.show("Choose providers")
	if s.press(tea.KeyEsc) == nil {
		t.Fatal("cannot quit setup")
	}
	for _, name := range []string{".cairn", ".local/state/cairn"} {
		if _, err := os.Stat(filepath.Join(home, name)); !os.IsNotExist(err) {
			t.Fatal("wrote before confirmation", name, err)
		}
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("Enable automatic")
	s.complete(s.press('p'))
	s.show("Overview")
	s.show("1 file")
	s.complete(s.press('a'))
	s.show("Adopt configuration")
	s.show("1 selected")
	s.show("codex")
	prefs, err := config.ReadSettings("")
	if err != nil || !slices.Equal(prefs.Enabled(), []string{"codex"}) {
		t.Fatal("provider choices", err)
	}
	s.press(tea.KeyEsc)
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("No notes")
	s.press(tea.KeyEsc)
	s.complete(s.model.Init())
	s.show("Overview")
	s.press('/')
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
	s.show("Enable automatic")
	s.complete(s.press('p'))
	s.show("1 new")
	s.show("2 files")
	s.complete(s.press('a'))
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
	s.show("Enter Review")
	s.complete(s.press(tea.KeyEnter))
	s.show("Enable automatic")
	s.complete(s.press('p'))
	s.show("1 file")
	s.complete(s.press('a'))
	s.show("s Skills only  r Review")
	s.press('s')
	s.show("No skills found")
	s.press(tea.KeyEsc)
	s.complete(s.press('i'))
	s.press('f')
	s.model.Update(tea.PasteMsg{Content: "~/review.md"})
	s.complete(s.press(tea.KeyEnter))
	s.show("Inactive [ ] review.md")
	s.show("Enter View  Space Pick  Esc")
	s.press(tea.KeyEnter)
	s.show("personal/notes/review.md")
	s.press(tea.KeyEsc)
	s.press(' ')
	s.complete(s.press('r'))
	s.show("Save private memories?")
	s.press(tea.KeyEsc)
	s.show("Inactive [✓] review.md")
}

func TestSearchAfterDiscovery(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".claude/projects/demo/memory/topic.md", "A private decision")
	fixture(t, home, ".claude/CLAUDE.md", "Separate guidance")
	fixture(t, home, ".claude/projects/demo/memory/other.md", "Other topic")
	fixture(t, home, ".claude/skills/demo/SKILL.md", "---\nname: demo\ndescription: Check docs\n---\nReview.")
	s.complete(s.model.Init())
	s.complete(s.press(tea.KeyEnter))
	s.show("Enable automatic")
	s.complete(s.press('p'))
	s.show("2 new")
	s.show("1 skill")
	if strings.Contains(s.model.View().Content, "private decision") {
		t.Fatal("private note visible on launch")
	}
	s.press('/')
	s.model.Update(tea.PasteMsg{Content: "decision"})
	s.complete(s.press(tea.KeyEnter))
	s.show("A private decision")
	if strings.Contains(s.model.View().Content, "Other topic") {
		t.Fatal("search ignored")
	}
	s.press('s')
	s.show("› .cairn")
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 16})
	s.show("Portable memory")
	s.show("g Sync  e Instructions")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.complete(s.press('a'))
	s.show("2 selected")
	s.press('s')
	s.show("1 skill selected")
	s.complete(s.press('r'))
	s.complete(s.press('y'))
	data, err := os.ReadFile(filepath.Join(home, ".cairn", "cairn.json"))
	if err != nil || !strings.Contains(string(data), "demo") || strings.Contains(string(data), "CLAUDE.md") ||
		strings.Contains(string(data), "auto-memory") {
		t.Fatal("skills only should leave guidance and memories out of the checkout", err)
	}
}

func TestConnectAfterStartingWithoutProviders(t *testing.T) {
	s, home := firstSession(t)
	s.complete(s.model.Init())
	s.complete(s.press(tea.KeyEnter))
	fixture(t, home, ".claude/projects/demo/memory/topic.md", "Connected note")
	s.complete(s.model.Init())
	s.show("Connect agents")
	s.press('i')
	s.show("[ ] claude")
	s.press(' ')
	s.press('\x13')
	s.complete(s.press('y'))
	s.show("1 new")
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("Connected note")
}
