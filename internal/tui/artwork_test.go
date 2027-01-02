package tui_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/craigh33/cairn/internal/brand"
)

func TestArtworkResizes(t *testing.T) {
	s, _ := fresh(t)
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	s.complete(s.model.Init())
	v := s.model.View()
	if len(v.Images) != 1 || v.Images[0].Image == nil {
		t.Fatal("missing illustration")
	}
	art := v.Images[0]
	if art.Image.Bounds().Dx() != art.Image.Bounds().Dy() {
		t.Fatal("expected square logo")
	}
	s.show("Overview")
	for _, size := range []tea.WindowSizeMsg{
		{Width: 79, Height: 24}, {Width: 80, Height: 16}, {Width: 80, Height: 17},
		{Width: 80, Height: 24}, {Width: 40, Height: 15}, {Width: 144, Height: 32},
	} {
		s.model.Update(size)
		view := s.model.View()
		if size.Width < 80 || size.Height < 17 {
			if len(view.Images) != 0 {
				t.Fatal("narrow screen lost space to artwork")
			}
			continue
		}
		if len(view.Images) != 1 || view.Images[0].Image != art.Image {
			t.Fatal("expected cached image")
		}
		lines := strings.Split(view.Content, "\n")
		for _, line := range lines[art.Y : art.Y+art.Height] {
			if ansi.StringWidth(line) > view.Images[0].X {
				t.Fatal("image overlaps Overview", line)
			}
		}
		s.show("Duplicates, conflicts and stale memories")
		if strings.Contains(ansi.Strip(view.Content), "Library health     ") {
			t.Fatal("value too far from its label")
		}
	}
}

func TestArtworkLeavesContentScreens(t *testing.T) {
	s, _ := fresh(t)
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	s.complete(s.model.Init())
	s.press('?')
	s.show("Keyboard shortcuts")
	if len(s.model.View().Images) != 0 {
		t.Fatal("artwork took space in help")
	}
	s.press(tea.KeyEsc)
	if len(s.model.View().Images) != 1 {
		t.Fatal("missing Overview artwork")
	}
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	if len(s.model.View().Images) != 0 {
		t.Fatal("image carried over to notes")
	}
}

func TestArtworkPlain(t *testing.T) {
	s, _ := firstSession(t)
	t.Setenv("NO_COLOR", "1")
	s.complete(s.model.Init())
	v := s.model.View()
	if len(v.Images) != 0 || strings.Contains(v.Content, "\x1b") {
		t.Fatal("colour in plain mode")
	}
	for row := range strings.SplitSeq(brand.Stones, "\n") {
		s.show(row)
	}
}
