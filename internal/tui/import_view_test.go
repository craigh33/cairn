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
