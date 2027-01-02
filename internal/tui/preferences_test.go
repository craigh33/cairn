package tui_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestChangeSettingInvalidTheme(t *testing.T) {
	s, _ := fresh(t)
	s.complete(s.model.Init())
	s.press('s')
	s.press('s')
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: "invalid"})
	s.press(tea.KeyEnter)
	s.show("Failed · choose auto, light, dark, ocean, heather or plain")
	s.show("invalid")
}
