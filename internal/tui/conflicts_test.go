package tui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestConflictDiffNarrow(t *testing.T) {
	s, home := fresh(t)
	const topic = ".claude/projects/-Users-example-hill/memory/plan.md"
	fixture(t, home, topic, "same heading\nagreed")
	s.complete(s.model.Init())
	s.complete(s.press(tea.KeyEnter))
	s.press('e')
	s.model.Update(tea.PasteMsg{Content: " local"})
	s.press('\x13')
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	fixture(t, home, topic, "same heading\nincoming")
	s.complete(s.press('r'))
	s.complete(s.press('x'))
	const width = 36
	s.model.Update(tea.WindowSizeMsg{Width: width, Height: 16})
	s.show("claude · hill-")
	s.show("Enter Diff  f Full  Esc Defer")
	s.show("m Mine  i Incoming  e Merge")
	s.press(tea.KeyEnter)
	s.show("Line 2")
	s.show("Mine     │ agreed local")
	s.show("Incoming │ incoming")
	for line := range strings.SplitSeq(s.model.View().Content, "\n") {
		if ansi.StringWidth(line) > width {
			t.Fatal("comparison overflowed narrow terminal")
		}
	}
	s.press(tea.KeyEsc)
	s.press('f')
	s.show("same heading")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.complete(s.press('x'))
	s.press('i')
	s.show("Use incoming version")
	fixture(t, home, topic, "same heading\nlater edit")
	s.complete(s.press('y'))
	s.show("memory or source changed")
	s.complete(s.press('x'))
	s.press(tea.KeyEnter)
	s.show("Mine     │ agreed local")
	s.show("Incoming │ later edit")
	s.press(tea.KeyEsc)
	s.press('e')
	s.model.Update(tea.PasteMsg{Content: "\nmerged line"})
	s.press('\x13')
	s.show("Save private merge")
	s.press(tea.KeyEsc)
	s.show("merged line")
	s.press('\x13')
	s.complete(s.press('y'))
	s.show("Memory reviewed")
	if b, err := os.ReadFile(filepath.Join(home, topic)); err != nil || string(b) != "same heading\nlater edit" {
		t.Fatal("resolution modified the source")
	}
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyPgDown)
	s.show("agreed local")
	s.show("merged line")
}

func TestConflictInspectionAndRestore(t *testing.T) {
	s, home := fresh(t)
	const topic = ".claude/projects/-Users-example-hill/memory/plan.md"
	fixture(t, home, topic, "original")
	s.complete(s.model.Init())
	if err := os.Remove(filepath.Join(home, topic)); err != nil {
		t.Fatal(err)
	}
	s.complete(s.press('x'))
	s.show("Enter Inspect")
	s.press('i')
	s.show("Enter Inspect")
	s.press(tea.KeyEnter)
	s.show("Unavailable")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	fixture(t, home, topic, "original")
	s.complete(s.press(tea.KeyEnter))
	s.press('d')
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	fixture(t, home, topic, "later")
	s.complete(s.press('x'))
	s.show("claude · hill-")
	s.show("i Restore")
	s.press('m')
	s.show("Keep private deletion")
	s.press(tea.KeyEsc)
	s.press('i')
	s.show("Restore from incoming")
	s.complete(s.press('y'))
	s.complete(s.press(tea.KeyEnter))
	s.show("later")
}
