package tui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func recipientSession(t *testing.T) (session, string) {
	t.Helper()
	s, home := fresh(t)
	fixture(t, home, "garden/.git/HEAD", "fixture")
	t.Chdir(filepath.Join(home, "garden"))
	s.complete(s.model.Init())
	s.complete(s.press('w'))
	s.press('c')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	capturePreference(t, home, "For this repo always include test results")
	return s, home
}

func TestRecipientStartupGuidance(t *testing.T) {
	s, home := recipientSession(t)
	fixture(t, home, ".cairn/settings.toml", "version=1\nproviders=['claude','codex']\n")
	s.complete(s.press('v'))
	s.press('r')
	s.show("[ ] Codex")
	s.show("Startup approved")
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.show("Claude Code · Startup off")
	s.show("Antigravity · Disabled")
	s.press('j')
	s.show("Enable startup · Overview w → s")
	s.press(' ')
	s.press('j')
	s.show("Overview s → s → Providers")
	s.press(' ')
	s.press('k')
	s.press('k')
	s.press(' ')
	s.press(tea.KeyEnter)
	s.show("Send to Codex on startup?")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.complete(s.press('w'))
	s.press('j')
	s.press('s')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	s.complete(s.press('v'))
	s.press('r')
	s.show("[ ] Claude Code")
	s.press('j')
	s.press(' ')
	s.press(tea.KeyEnter)
	s.show("Send to Claude Code on startup?")
}

func TestProjectRecipientStatus(t *testing.T) {
	s, home := recipientSession(t)
	const file = "garden/.codex/hooks.json"
	if err := os.Remove(filepath.Join(home, file)); err != nil {
		t.Fatal(err)
	}
	s.complete(s.press('v'))
	s.press('r')
	s.show("Hook missing")
	s.show("Overview w → i")
	s.press(' ')
	s.press(tea.KeyEnter)
	s.show("Codex (hook missing)")
	s.complete(s.press('y'))
	s.show("Codex (hook missing)")
	s.press(tea.KeyEsc)
	fixture(t, home, file, "Private content")
	s.complete(s.press('v'))
	s.press(tea.KeyEnter)
	s.show("Codex (hook changed)")
	s.press(tea.KeyEsc)
	s.press('r')
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.show("[✓] Codex · Hook changed")
	if strings.Contains(s.model.View().Content, "Private content") {
		t.Fatal("showed raw hook contents")
	}
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	fixture(t, home, ".cairn/settings.toml", "version=1\nproviders=['claude']\n")
	s.complete(s.press('v'))
	s.show("Codex (paused)")
	s.model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	s.press(tea.KeyEnter)
	s.show("Codex (paused)")
	s.press(tea.KeyEsc)
	s.press('2')
	s.show("Overview s → s → Providers")
	s.press('r')
	s.show("Disabled")
	s.show("Overview s → s → Providers")
	s.press('j')
	s.press(' ')
	s.press(tea.KeyEnter)
	s.show("Enable startup · Overview w → s")
}

func TestDefaultRecipientStatus(t *testing.T) {
	s, home := recipientSession(t)
	fixture(t, home, "garden/.codex/hooks.json", "{}")
	s.press('s')
	s.press('s')
	s.complete(s.press('p'))
	s.press('a')
	for _, letter := range "Show a summary." {
		s.press(letter)
	}
	s.press(tea.KeyEnter)
	s.complete(s.press('y'))
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.press('r')
	s.show("[ ] Codex · Hook changed")
	s.show("Claude Code · Startup off")
	s.press(' ')
	s.press('j')
	s.show("Enable startup · Overview w → s")
	s.press(' ')
	s.press('k')
	s.press(tea.KeyEnter)
	s.show("Codex (hook changed)")
	s.model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	s.show("Send to codex at startup")
	if err := os.Remove(filepath.Join(home, "garden/.codex/hooks.json")); err != nil {
		t.Fatal(err)
	}
	s.complete(s.press('y'))
	s.show("Codex (hook missing)")
}
