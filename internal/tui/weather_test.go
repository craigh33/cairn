package tui_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func pendingWork(t *testing.T, cmd tea.Cmd) (tea.Cmd, tea.Cmd) {
	t.Helper()
	batch, ok := cmd().(tea.BatchMsg)
	if !ok || len(batch) != 2 {
		t.Fatal("expected work and delayed weather")
	}
	return batch[0], batch[1]
}

func TestHillWeather(t *testing.T) {
	s, _ := fresh(t)
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	s.complete(s.model.Init())
	work, delay := pendingWork(t, s.press('i'))
	if strings.Contains(s.model.View().Content, "Waiting on the hill") {
		t.Fatal("weather flashed before delay")
	}
	first := delay()
	_, next := s.model.Update(first)
	if next == nil {
		t.Fatal("no mist animation")
	}
	s.show("Finding providers")
	s.show("Esc Cancel")
	s.show("Waiting on the hill")
	before := ansi.Strip(s.model.View().Content)
	_, tick := s.model.Update(next())
	after := ansi.Strip(s.model.View().Content)
	if before == after || strings.Index(before, "Finding providers") != strings.Index(after, "Finding providers") {
		t.Fatal("mist should move without shifting the label")
	}
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.show("Finding providers")
	s.show("Esc Cancel")
	for line := range strings.SplitSeq(s.model.View().Content, "\n") {
		if ansi.StringWidth(line) > 36 {
			t.Fatal("narrow screen overflow")
		}
	}
	s.press(tea.KeyEsc)
	s.complete(work)
	s.show("Cancelled")
	s.model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	load, _ := pendingWork(t, s.press(tea.KeyEnter))
	if _, cmd := s.model.Update(tick()); cmd != nil {
		t.Fatal("old frame started a new timer")
	}
	if strings.Contains(s.model.View().Content, "Waiting on the hill") {
		t.Fatal("old frame revived weather")
	}
	s.complete(load)
	s.show("Memories")
}

func TestHillWeatherPlainWrite(t *testing.T) {
	s, _ := fresh(t)
	t.Setenv("NO_COLOR", "1")
	work, delay := pendingWork(t, s.model.Init())
	frame := delay()
	if _, cmd := s.model.Update(frame); cmd != nil {
		t.Fatal("plain mode scheduled animation")
	}
	s.show("Refreshing memories")
	if s.press(tea.KeyEsc) != nil {
		t.Fatal("interrupted write")
	}
	s.show("Finishing the write")
	s.complete(work)
	s.show("Ready")
	if _, cmd := s.model.Update(frame); cmd != nil {
		t.Fatal("continued after work finished")
	}
	if strings.Contains(s.model.View().Content, "Waiting on the hill") {
		t.Fatal("busy after finish")
	}
}

func TestHillWeatherFastRead(t *testing.T) {
	s, _ := fresh(t)
	s.complete(s.model.Init())
	work, delay := pendingWork(t, s.press('i'))
	s.complete(work)
	if _, cmd := s.model.Update(delay()); cmd != nil {
		t.Fatal("started animation for completed task")
	}
	s.show("Import files")
	if strings.Contains(s.model.View().Content, "Waiting on the hill") {
		t.Fatal("late frame visible")
	}
}
