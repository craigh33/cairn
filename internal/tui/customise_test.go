package tui_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
)

func TestCustomiseSync(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".codex/config.toml", "")
	s.complete(s.model.Init())
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("Sync configured")
	s.press('g')
	s.press('j')
	s.complete(s.press('c'))
	s.show("Customise sync · codex")
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: "@personal"})
	s.press(tea.KeyEnter)
	s.show("Change delivery to codex?")
	s.complete(s.press('y'))
	s.show("Saved · codex")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	filter, err := cli.ProviderFilters(prefs, "codex")
	if err != nil || filter.Allows("cairn", "work", "decision") || !filter.Allows("cairn", "", "decision") {
		t.Fatal(filter, err)
	}
	if enabled, _ := cli.CommandSkillStatus(prefs, "codex"); enabled {
		t.Fatal("sync installed a command")
	}
	for range 7 {
		s.press('j')
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("Enable the Cairn command?")
	s.complete(s.press('y'))
	s.show("Command configured")
	if enabled, write := cli.CommandSkillStatus(prefs, "codex"); !enabled || write {
		t.Fatal("expected read-only command")
	}
}
