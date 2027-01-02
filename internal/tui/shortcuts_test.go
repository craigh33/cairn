package tui_test

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestVisibleFooter(t *testing.T) {
	s, _ := fresh(t)
	s.complete(s.model.Init())
	s.press('g')
	for _, size := range []tea.WindowSizeMsg{
		{Width: 34, Height: 11}, {Width: 35, Height: 13}, {Width: 36, Height: 12},
	} {
		s.model.Update(size)
		if got := s.model.View().Content; got != "Need 36 × 13\nCtrl+C quits" {
			t.Fatalf("%+v lost resize or exit instructions %q", size, got)
		}
		if s.press('?') != nil {
			t.Fatal("opened help below the minimum size")
		}
	}
	actions := []string{
		"Space Pick",
		"Enter Review",
		"c Customise",
		"l Dotfiles only",
		"x Clear",
		"a All",
		"Esc Back",
		"Esc",
		"?",
		"? Help",
	}
	for width := 36; width <= 125; width++ {
		s.model.Update(tea.WindowSizeMsg{Width: width, Height: 13})
		lines := strings.Split(ansi.Strip(s.model.View().Content), "\n")
		footer := strings.TrimSpace(lines[len(lines)-1])
		if !strings.HasPrefix(footer, "Space Pick") || !strings.Contains(footer, "Esc") ||
			!strings.Contains(footer, "?") ||
			ansi.StringWidth(footer) > width-4 {
			t.Fatalf("width %d lost an anchor or overflowed %q", width, footer)
		}
		keys := map[string]bool{}
		for action := range strings.SplitSeq(footer, "  ") {
			key, _, _ := strings.Cut(action, " ")
			if !slices.Contains(actions, action) || keys[key] {
				t.Fatalf("width %d split or repeated an action in %q", width, footer)
			}
			keys[key] = true
		}
	}
}

func TestHelpLines(t *testing.T) {
	s, _ := fresh(t)
	s.complete(s.model.Init())
	s.press('g')
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.press('?')
	s.show("Space Pick")
	s.show("c Customise")
	s.press('/')
	for _, key := range "DOTFILES" {
		s.press(key)
	}
	s.show("l Dotfiles only")
	s.press('z')
	s.show("No matches")
	s.press(tea.KeyBackspace)
	s.press(tea.KeyEnter)
	s.show("l Dotfiles only")
	s.press(tea.KeyEsc)
	s.show("Space Pick")
	s.press(tea.KeyEsc)
	s.show("Sync memories")
	s.press(tea.KeyPgDown)
	s.press(tea.KeyPgDown)
	s.press('?')
	s.press('/')
	for _, key := range "customise" {
		s.press(key)
	}
	s.show("No matches")
}

func TestHelpPage(t *testing.T) {
	s, home := fresh(t)
	fixture(
		t,
		home,
		".claude/projects/demo/memory/topic.md",
		"Release procedure\n"+strings.Repeat("Check the tests\n", 25),
	)
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press(tea.KeyEnter))
	s.show("Memory details")
	s.press(tea.KeyPgDown)
	before := s.model.View().Content
	s.press('?')
	s.show("Keyboard shortcuts")
	s.show("Enter Actions")
	s.press(tea.KeyEnd)
	s.press(tea.KeyEsc)
	if before != s.model.View().Content {
		t.Fatal("help changed the reader or its position")
	}
	s.press(tea.KeyEnter)
	s.show("Memory actions")
}

func TestHelpOnWelcome(t *testing.T) {
	s, _ := firstSession(t)
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.complete(s.model.Init())
	s.press(tea.KeyDown)
	s.press('?')
	s.show("p Import privately")
	s.show("g Review sharing")
	s.show("Esc Quit")
	s.press('p')
	s.press(tea.KeyEsc)
	s.show("› Import privately")
	s.press('g')
	s.press('?')
	s.show("c Customise")
	s.show("Enter Review")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.show("› Review sharing")
}

func TestHelpOnMemories(t *testing.T) {
	s, _ := fresh(t)
	seedMemories(t, 2)
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.complete(s.model.Init())
	s.press('/')
	s.model.Update(tea.PasteMsg{Content: "orchard"})
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyDown)
	s.show("2 of 2")
	s.press('?')
	s.show("c Clear filter")
	s.press('/')
	for _, key := range "edit" {
		s.press(key)
	}
	s.show("e Edit")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.show("2 of 2")
	s.press('e')
	s.model.Update(tea.PasteMsg{Content: " draft"})
	s.press(tea.KeyEsc)
	s.show("› Keep editing")
	s.press(tea.KeyRight)
	s.press('?')
	s.press('/')
	for _, key := range "discard" {
		s.press(key)
	}
	s.show("No matches")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.show("› Discard")
	s.press(tea.KeyEsc)
	s.show("Edit memory")
	s.show("draft")
}

func TestHelpKey(t *testing.T) {
	s, _ := fresh(t)
	s.complete(s.model.Init())
	s.press('/')
	s.press('?')
	s.press(tea.KeyF1)
	s.show("Enter Continue")
	s.model.Update(tea.PasteMsg{Content: "hidden"})
	if s.press(tea.KeyF1) == nil {
		t.Fatal("closing help did not restart the field cursor")
	}
	s.show("› ?")
	s.press(tea.KeyBackspace)
	s.complete(s.press(tea.KeyEnter))
	s.press('a')
	for _, key := range "Ready?" {
		s.press(key)
	}
	s.press(tea.KeyF1)
	s.show("Ctrl+S Review")
	s.model.Update(tea.PasteMsg{Content: "hidden"})
	if s.press(tea.KeyEsc) == nil {
		t.Fatal("closing help did not restart the editor cursor")
	}
	s.press('\x13')
	s.show("Ready?")
	if strings.Contains(s.model.View().Content, "hidden") {
		t.Fatal("editor received paste under help")
	}
	s.press(tea.KeyRight)
	s.show("› Apply")
	before := s.model.View().Content
	s.press('?')
	for _, key := range []rune{tea.KeyLeft, tea.KeyEnter, 'y', 'q'} {
		if s.press(key) != nil {
			t.Fatalf("%q reached the confirmation under help", key)
		}
	}
	s.press(tea.KeyEsc)
	if before != s.model.View().Content {
		t.Fatal("help changed the confirmation or its selection")
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("Ready?")
}
