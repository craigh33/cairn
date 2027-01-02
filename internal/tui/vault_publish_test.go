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
	s.press('s')
	s.press('o')
	s.model.Update(tea.PasteMsg{Content: "Hill"})
	s.complete(s.press(tea.KeyEnter))
	s.press(' ')
	s.press('r')
	s.complete(s.press('y'))
	s.press('/')
	s.model.Update(tea.PasteMsg{Content: "original"})
	s.complete(s.press(tea.KeyEnter))
	s.press('e')
	s.model.Update(tea.PasteMsg{Content: " edited"})
	s.press('\x13')
	s.complete(s.press('y'))
	s.press('a')
	s.model.Update(tea.PasteMsg{Content: "Unrelated"})
	s.press('\x13')
	s.complete(s.press('y'))
	s.show("Saved outside this filter")
	s.press(tea.KeyUp)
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
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.press(tea.KeyEnd)
	s.show("Enter Add memory")
	s.press(tea.KeyEnter)
	s.show("Add memory")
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
	s.press('s')
	s.press('o')
	s.model.Update(tea.PasteMsg{Content: "Empty"})
	s.complete(s.press(tea.KeyEnter))
	s.show("Use for publishing only")
	s.press('?')
	s.show("Enter Review")
	s.show("  r Review")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEnter)
	s.show("No imports")
	s.complete(s.press('y'))
	s.show("Connected for publishing only")
}
