package tui_test

import (
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"

	tea "charm.land/bubbletea/v2"
)

func TestPersonalDefaults(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "garden/.git/HEAD", "fixture")
	t.Chdir(filepath.Join(home, "garden"))
	s.complete(s.model.Init())
	s.press('s')
	s.press('s')
	s.show("p Defaults")
	s.complete(s.press('p'))
	s.show("No personal defaults yet")
	s.press('a')
	for _, letter := range "Always run tests." {
		s.press(letter)
	}
	s.press(tea.KeyEnter)
	s.show("Choose a project and agents separately")
	s.complete(s.press('y'))
	s.show("Off here · Always run tests.")
	s.press('r')
	s.show("Enable startup")
	s.press(tea.KeyEsc)
	s.show("Import sources & storage")
	s.press(tea.KeyEsc)
	s.complete(s.press('w'))
	s.press('s')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	s.complete(s.press('v'))
	s.complete(s.press('p'))
	s.show("Personal defaults")
	s.press('r')
	s.show("[ ] Codex")
	s.press(' ')
	s.press(tea.KeyEnter)
	s.show("Send to codex at startup")
	s.press(tea.KeyEsc)
	s.show("[✓] Codex")
	s.press(tea.KeyEnter)
	s.complete(s.press('y'))
	s.show("Codex · Always run tests.")
	s.press('x')
	s.show("Wording for this project")
	s.press(tea.KeyBackspace)
	for _, letter := range " locally." {
		s.press(letter)
	}
	s.press(tea.KeyEnter)
	s.press(tea.KeyEnter)
	s.show("Always run tests locally.")
	s.complete(s.press('y'))
	s.show("Codex · Exception")
	s.press('f')
	s.show("Stop using this default here")
	s.complete(s.press('y'))
	s.show("Off here · Always run tests.")
	s.press('d')
	s.show("Remove from every project")
	s.complete(s.press('y'))
	s.show("No personal defaults yet")
	s.complete(s.press(tea.KeyEsc))
	s.show("Project preferences")
}

func TestDefaultSkippedAfterProjectApprovals(t *testing.T) {
	s, home := recipientSession(t)
	s.press('s')
	s.press('s')
	s.complete(s.press('p'))
	for i := range 2 {
		s.press('a')
		s.model.Update(tea.PasteMsg{Content: strings.Repeat("Include details. ", 14) + strconv.Itoa(i)})
		s.press(tea.KeyEnter)
		s.complete(s.press('y'))
		s.press('r')
		s.press(' ')
		s.press(tea.KeyEnter)
		s.complete(s.press('y'))
	}
	s.show("Codex · Include details.")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	for i := range 6 {
		capturePreference(
			t,
			home,
			"For this repo always include "+strconv.Itoa(i)+" "+strings.Repeat("more ", 53)+"checks.",
		)
	}
	s.complete(s.press('v'))
	// The first row is the short suggestion created by recipientSession.
	for i := range 6 {
		for range i + 1 {
			s.press('j')
		}
		s.press('2')
		s.complete(s.press('y'))
	}
	s.complete(s.press('p'))
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.show("Skipped for Codex")
	s.press(tea.KeyEnter)
	s.show("2 KiB limit")
	s.press(tea.KeyEsc)
	s.model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	s.press('x')
	s.model.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	s.model.Update(tea.PasteMsg{Content: "List the checks."})
	s.press(tea.KeyEnter)
	s.press(tea.KeyEnter)
	s.show("Other defaults still skipped for codex")
	s.complete(s.press('y'))
	s.show("Codex · Exception · List the checks.")
	s.show("Skipped for Codex")
}

func TestPausedDefaultCanBeRevoked(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "garden/.git/HEAD", "fixture")
	t.Chdir(filepath.Join(home, "garden"))
	s.complete(s.model.Init())
	s.complete(s.press('w'))
	s.press('s')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	s.press('s')
	s.press('s')
	s.complete(s.press('p'))
	s.press('a')
	for _, letter := range "Always run tests." {
		s.press(letter)
	}
	s.press(tea.KeyEnter)
	s.complete(s.press('y'))
	s.press('r')
	s.press(' ')
	s.press(tea.KeyEnter)
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	cmd := cli.Command("test", io.Discard, io.Discard, nil, nil)
	cmd.SetArgs([]string{"agent", "disconnect"})
	if err := cmd.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.complete(s.press('p'))
	s.show("Codex (paused)")
	s.press('f')
	s.complete(s.press('y'))
	s.show("Off here")
}
