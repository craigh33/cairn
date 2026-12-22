package tui_test

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestVaultPublishFromShare(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "Hill/Plan.md", "original")
	s.complete(s.model.Init())
	s.press('s')
	s.press('o')
	s.model.Update(tea.PasteMsg{Content: "Hill"})
	s.complete(s.press(tea.KeyEnter))
	s.press(' ')
	s.press('r')
	s.complete(s.press('y'))
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.press('e')
	s.model.Update(tea.PasteMsg{Content: " edited"})
	s.press('\x13')
	s.complete(s.press('y'))
	s.press('s')
	s.show("Markdown note")
	s.press('j')
	s.complete(s.press(tea.KeyEnter))
	s.show("Publish to Obsidian?")
	s.show("Vault sync")
	s.show("+original edited")
	s.press(tea.KeyEsc)
	name := filepath.Join(home, "Hill/Plan.md")
	data, err := os.ReadFile(name)
	if err != nil || string(data) != "original" {
		t.Fatal("cancel changed note", err)
	}
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("Published to Obsidian")
	data, err = os.ReadFile(name)
	if err != nil || string(data) != "original edited" {
		t.Fatal("missing edit", err)
	}
}

func TestVaultPublishEmptyFolder(t *testing.T) {
	s, home := fresh(t)
	if err := os.Mkdir(filepath.Join(home, "Empty"), 0o700); err != nil {
		t.Fatal(err)
	}
	s.complete(s.model.Init())
	s.press('s')
	s.press('o')
	s.model.Update(tea.PasteMsg{Content: "Empty"})
	s.complete(s.press(tea.KeyEnter))
	s.show("Use for publishing only")
	s.press('r')
	s.show("No imports")
	s.complete(s.press('y'))
	s.show("Connected for publishing only")
}
