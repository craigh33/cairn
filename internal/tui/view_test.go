package tui_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestSyncReviewScrolling(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".claude/projects/example/memory/decision.md", "Use local fixtures")
	fixture(t, home, ".codex/config.toml", "")
	s.model.Update(tea.WindowSizeMsg{Width: 60, Height: 19})
	s.complete(s.model.Init())
	s.press('g')
	s.complete(s.press(tea.KeyEnter))
	s.show("Lines 1–10 of")
	s.show("PgUp/PgDn")
	s.press(tea.KeyPgDown)
	s.show("Lines 10–19 of")
	s.press(tea.KeyDown)
	s.show("Lines 11–20 of")
	s.press(tea.KeyPgUp)
	s.show("Lines 2–11 of")
	s.model.Update(tea.WindowSizeMsg{Width: 60, Height: 80})
	s.show("No skill required.")
	s.show("Clear the selection to stop sync.")
	if strings.Contains(s.model.View().Content, "PgUp/PgDn") {
		t.Fatal("scroll indicator remained after the review fit on one screen")
	}
}
