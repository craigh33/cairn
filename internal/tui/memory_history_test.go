package tui_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestOpenMemoryHistory(t *testing.T) {
	s, _ := fresh(t)
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.press('a')
	for i, text := range []string{"Use a local store", " for tests", " and demos"} {
		if i > 0 {
			s.press('e')
		}
		s.model.Update(tea.PasteMsg{Content: text})
		s.press('\x13')
		s.complete(s.press('y'))
	}
	s.show("revision 3")
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyEnter)
	for range 3 {
		s.press(tea.KeyDown)
	}
	s.show("› History")
	s.complete(s.press(tea.KeyEnter))
	s.show("Current · v3")
	s.show("v1 · Added")
	if strings.Contains(s.model.View().Content, "Use a local store") {
		t.Fatal("history list leaked note contents")
	}
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("Compare with v3")
	s.press(tea.KeyDown)
	s.complete(s.press(tea.KeyEnter))
	s.show("Changes · v1 to v2")
	s.show("Use a local store for tests")
	s.press(tea.KeyEsc)
	s.press(tea.KeyDown)
	s.show("Restore v2")
	s.complete(s.press(tea.KeyEnter))
	s.show("Restore memory?")
	s.show("Explicit command recall · none")
	s.press(tea.KeyEsc)
	s.show("Restore v2")
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("Memory restored")
	s.show("revision 4")
	s.show("Use a local store for tests")
	if strings.Contains(s.model.View().Content, "and demos") {
		t.Fatal("latest note was not restored")
	}
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyEnter)
	for range 3 {
		s.press(tea.KeyDown)
	}
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyPgDown)
	s.show("› Clear previous versions")
	s.complete(s.press(tea.KeyEnter))
	s.show("Clear previous versions?")
	s.complete(s.press('y'))
	s.show("Previous versions cleared")
	s.show("revision 4")
}
