package tui_test

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
)

func TestOpenExpiryWhileRunning(t *testing.T) {
	s := openExpiry(t)
	s.press(tea.KeyEnter)
	end := time.Date(2100, time.January, 1, 0, 0, 0, 0, time.UTC)
	s.model.Update(tea.PasteMsg{Content: end.Format(time.RFC3339)})
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	s.show("1 memory · 0 in .cairn")
	s.show("0 expired or held")
	s.press(tea.KeyPgDown)
	s.press(tea.KeyUp)
	s.show("› Archive")
	synctest.Test(t, func(_ *testing.T) {
		time.Sleep(time.Until(end))
		s.complete(s.press(tea.KeyEnter))
	})
	s.show("Temporary workaround")
	s.press(tea.KeyEsc)
	s.show("0 memories · 0 in .cairn")
	s.show("1 expired or held")
	s.press(tea.KeyEsc)
	s.show("0 memories · 0 skills")
	s.show("0 memories · All projects")
}

func openExpiry(t *testing.T) session {
	t.Helper()
	s, _ := fresh(t)
	s.complete(s.model.Init())
	s.press(tea.KeyEnter)
	s.complete(s.press(tea.KeyEnter))
	s.press('a')
	s.model.Update(tea.PasteMsg{Content: "Temporary workaround"})
	s.press('\x13')
	s.complete(s.press('y'))
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyEnter)
	s.press(tea.KeyPgDown)
	s.press(tea.KeyUp)
	s.show("› Memory expiry")
	s.press(tea.KeyEnter)
	s.show("Permanent")
	s.press(tea.KeyDown)
	return s
}

func TestOpenExpiry(t *testing.T) {
	s := openExpiry(t)
	for _, confirm := range []bool{false, true} {
		s.press(tea.KeyEnter)
		s.model.Update(tea.PasteMsg{Content: "2020-01-02T12:00:00+01:00"})
		s.complete(s.press(tea.KeyEnter))
		s.show("Archive immediately")
		if confirm {
			s.complete(s.press('y'))
		} else {
			s.press(tea.KeyEsc)
			s.show("› Set end date")
		}
	}
	s.show("Memory expiry updated")
	if strings.Contains(s.model.View().Content, "workaround") {
		t.Fatal("archived memory visible in normal list")
	}
	s.press(tea.KeyEsc)
	s.show("0 memories · 0 in .cairn")
	s.show("1 expired or held")
	s.press(tea.KeyEsc)
	s.show("0 memories · 0 skills")
	s.show("0 memories · All projects")
	s.press(tea.KeyEnter)
	s.press(tea.KeyPgDown)
	s.press(tea.KeyUp)
	s.show("› Archive")
	s.complete(s.press(tea.KeyEnter))
	s.show("Temporary workaround")
	s.complete(s.press(tea.KeyEnter))
	s.show("2020-01-02")
	s.press(tea.KeyEnter)
	s.press(tea.KeyEnter)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.press(tea.KeyEnter)
	s.show("Enter an end time")
	s.press(tea.KeyDown)
	s.show("› Make permanent")
	s.complete(s.press(tea.KeyEnter))
	s.show("Reactivate permanently")
	s.show("Explicit command recall · none")
	s.complete(s.press('y'))
	s.show("No archived memories")
	s.press(tea.KeyEsc)
	s.show("1 memory · 0 in .cairn")
	s.show("0 expired or held")
	s.press(tea.KeyPgUp)
	s.complete(s.press(tea.KeyEnter))
	s.show("Temporary workaround")
}
