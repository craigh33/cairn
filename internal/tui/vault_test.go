package tui_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestOptionalVault(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "Work Notes/Plan.md", "Hill plan")
	s.complete(s.model.Init())
	s.press('s')
	s.show("o Obsidian")
	s.press('o')
	s.show("Obsidian folder")
	for _, r := range "Work Notes" {
		s.press(r)
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("Plan.md")
	s.press(tea.KeyEnter)
	s.show("Hill plan")
	s.press(tea.KeyEsc)
	s.press(' ')
	s.press('r')
	s.show("Connect Obsidian?")
	s.show("Agent search off")
	s.press(tea.KeyEsc)
	s.press('r')
	s.complete(s.press('y'))
	s.show("1 new")
	fixture(t, home, "Work Notes/Plan.md", "Revised hill plan")
	s.complete(s.model.Init())
	s.show("1 updated")
	s.press('s')
	s.press('o')
	s.press('j')
	s.press('j')
	s.press(tea.KeyEnter)
	s.show("Disconnect Obsidian?")
	s.complete(s.press('y'))
	s.show("Disconnected")
}
