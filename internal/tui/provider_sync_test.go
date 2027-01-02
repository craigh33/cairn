package tui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
)

func TestOpenSyncInvalidSettings(t *testing.T) {
	s, home := fresh(t)
	s.complete(s.model.Init())
	fixture(t, home, ".cairn/settings.toml", "broken")
	s.press('g')
	s.show("Failed · invalid or unsupported settings in settings.toml")
	s.show("Overview")
}

func TestProviderSync(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".claude/projects/example/memory/decision.md", "Use local fixtures")
	fixture(t, home, ".codex/config.toml", "")
	s.complete(s.model.Init())
	s.press('g')
	s.show("[✓] To Codex")
	s.complete(s.press(tea.KeyEnter))
	s.show("Enable automatic memory sync?")
	s.show("Sync to Claude Code, Codex")
	s.show("1 eligible")
	for _, name := range []string{".codex/hooks.json", ".claude/settings.json"} {
		if _, err := os.Stat(filepath.Join(home, name)); !os.IsNotExist(err) {
			t.Fatal("hook installed during preview", name)
		}
	}
	s.complete(s.press('y'))
	s.show("Sync configured")
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("Source Claude Code")
	s.show("Private + .cairn")
	s.show("Ready for Claude Code, Codex")
	s.press(tea.KeyEsc)
	s.complete(s.model.Init())
	s.show("Overview")
	s.press('g')
	s.show("[✓] To Codex")
	s.press('x')
	s.show("Claude Code topic import off")
	s.press('a')
	s.show("[✓] Import Claude Code topics")
	s.show("Claude Code topics every refresh")
	s.press('x')
	s.complete(s.press(tea.KeyEnter))
	s.show("Stop delivery and new copies?")
	s.complete(s.press('y'))
	s.show("Startup delivery off · Automatic copies off")
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("Private + .cairn")
	if strings.Contains(s.model.View().Content, "Ready for") {
		t.Fatal("disabled sync still offered")
	}
}

func TestSyncProviders(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, ".claude/projects/example/memory/note.md", "Use local fixtures")
	s.complete(s.model.Init())
	s.complete(s.press('i'))
	s.press('g')
	s.show("Sync memories")
	s.press('x')
	s.press('j')
	s.press(' ')
	s.complete(s.press(tea.KeyEnter))
	s.show("Sync to Codex")
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.show("Claude Code topics every refresh")
	s.show("Sync to Codex")
	s.model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	s.complete(s.press('y'))
	s.show("Sync configured")
	for _, name := range []string{"AGENTS.md", "CLAUDE.md", ".claude/settings.json", ".agents/hooks.json"} {
		if _, err := os.Stat(filepath.Join(home, name)); !os.IsNotExist(err) {
			t.Fatal("unexpected provider write", name)
		}
	}
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("Ready for Codex")
}

func TestProviderSyncRestore(t *testing.T) {
	s, home := fresh(t)
	s.complete(s.model.Init())
	s.press('g')
	s.press('x')
	s.press('j')
	s.press(' ')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	fixture(t, home, ".cairn/settings.toml", "version = 1\n")
	s.complete(s.model.Init())
	s.show("Overview")
	s.press('g')
	s.show("[✓] To Codex")
	s.show("[ ] To Claude Code")
}

func TestReviewSync(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".codex/config.toml", "")
	s.complete(s.model.Init())
	s.press('g')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press('g')
	s.show("[✓] To Codex")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	stop, err := cli.PrepareConnections(t.Context(), prefs, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = stop.Apply(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("connections changed")
	s.press(tea.KeyEsc)
	s.press('g')
	s.show("[ ] To Codex")
}
