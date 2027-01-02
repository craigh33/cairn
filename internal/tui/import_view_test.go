package tui_test

import (
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestNoteReviewDetail(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".claude/settings.json", "{}")
	fixture(t, home, "excerpt.md", "Reviewed excerpt")
	s.complete(s.model.Init())
	s.press('g')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.complete(s.press('i'))
	s.reviewFile(filepath.Join(home, "excerpt.md"))
	const notice = "Eligible notes will sync to .cairn and Claude Code, subject to filters."
	s.show(notice)
	if strings.Contains(s.model.View().Content, "Notes stay inactive") {
		t.Fatal("connected provider shown as inactive")
	}
	s.press(tea.KeyEsc)
	s.press('b')
	s.press('b')
	s.complete(s.press(tea.KeyEnter))
	s.show("Approve one import")
	s.show(notice)
}

func TestNoteReviewDetailNarrow(t *testing.T) {
	s, home := firstSession(t)
	const line = "    keep  this   spacing"
	token := strings.Repeat("x", 32)
	fixture(t, home, "excerpt.md", line+"\n"+token+"tail")
	s.complete(s.model.Init())
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('i'))
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.reviewFile("~/excerpt.md")
	s.show("Markdown file · Personal ·\n  Private Memories")
	s.show("› Cancel   Apply")
	s.press(tea.KeyPgDown)
	s.show("Notes stay inactive. The\n  Portable Library stays\n  unchanged.")
	s.press(tea.KeyPgDown)
	s.show("── personal/notes/excerpt.md ·\n  new ──")
	s.press(tea.KeyPgDown)
	s.show("\n  " + line + "\n  " + token + "\n  tail")
	s.model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	s.show("Markdown file · Personal · Private Memories")
	s.show(line + "\n  " + token + "tail")
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	s.complete(s.press('i'))
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: "~/excerpt.md"})
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyEnter)
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 24})
	s.show("Inactive note · Personal ·\n  Unchanged · Private Memories")
	s.show("\n  " + line + "\n  " + token + "\n  tail")
}
