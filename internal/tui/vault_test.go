package tui_test

import (
	"os"
	"path/filepath"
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

func TestReviewFromOverview(t *testing.T) {
	s, home := vaultConflict(t)
	const topic = ".claude/projects/hill/memory/topic.md"
	fixture(t, home, topic, "Claude topic")
	s.complete(s.press('r'))
	s.show("x Review")
	s.complete(s.press('x'))
	s.show("both changed")
	s.press(tea.KeyEsc)
	s.show("Overview")
	if err := os.Remove(filepath.Join(home, topic)); err != nil {
		t.Fatal(err)
	}
	s.complete(s.press('r'))
	s.complete(s.press('x'))
	s.show("source unavailable")
	s.show("Obsidian")
	s.press('j')
	s.press(tea.KeyEnter)
	s.show("both changed")
	s.press(tea.KeyEsc)
	s.show("source unavailable")
}

func TestVaultOfflineDuringReview(t *testing.T) {
	s, home := vaultConflict(t)
	const topic = ".claude/projects/hill/memory/topic.md"
	fixture(t, home, topic, "Claude topic")
	s.complete(s.press('r'))
	if err := os.Remove(filepath.Join(home, topic)); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(home, "Hill"), filepath.Join(home, "offline")); err != nil {
		t.Fatal(err)
	}
	s.complete(s.press('x'))
	s.show("Obsidian unavailable")
	s.show("source unavailable")
}

func vaultConflict(t *testing.T) (session, string) {
	t.Helper()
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
	s.complete(s.press(tea.KeyEnter))
	s.press('e')
	s.model.Update(tea.PasteMsg{Content: " edited"})
	s.press('\x13')
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	fixture(t, home, "Hill/Plan.md", "changed in vault")
	return s, home
}

func TestVaultReviewFromSettings(t *testing.T) {
	s, _ := vaultConflict(t)
	s.press('s')
	s.press('o')
	s.press('j')
	s.press('j')
	s.press('j')
	s.complete(s.press(tea.KeyEnter))
	s.show("both changed")
	s.complete(s.press('b'))
	s.show("inactive copy")
	s.press(tea.KeyEsc)
	s.complete(s.press('v'))
	s.show("+changed in vault")
	s.complete(s.press('y'))
	s.show("Obsidian change reviewed")
}
