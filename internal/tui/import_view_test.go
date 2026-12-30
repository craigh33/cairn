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
	s.show("Eligible notes will sync to .cairn and claude, subject to filters.")
	if strings.Contains(s.model.View().Content, "Notes stay inactive") {
		t.Fatal("connected provider shown as inactive")
	}
}
