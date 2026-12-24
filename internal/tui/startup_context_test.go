package tui_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestPreviewStartup(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".claude/projects/garden/memory/topic.md", "Plant two trees")
	fixture(t, home, ".codex/config.toml", "")
	s.complete(s.model.Init())
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	for range 3 {
		s.press(tea.KeyDown)
	}
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	for range 7 {
		s.press(tea.KeyDown)
	}
	s.show("› Startup context")
	s.complete(s.press(tea.KeyEnter))
	s.show("1 included")
	s.show("Plant two trees")
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.press('3')
	s.complete(s.press(tea.KeyEnter))
	s.show("Save startup settings for Codex?")
	s.press(tea.KeyEsc)
	s.show("Unlimited")
	s.press(tea.KeyEnter)
	s.press('3')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("0 included · 1 deferred")
	for range 3 {
		s.press(tea.KeyDown)
	}
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("1. Plant two trees")
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("1 included · 0 deferred")
	s.press(tea.KeyEsc)
	s.show("› Startup context")
}
