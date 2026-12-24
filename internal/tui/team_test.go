package tui_test

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestTeamRows(t *testing.T) {
	s, home, _ := syncedSwitch(t)
	s.model.Update(tea.WindowSizeMsg{Width: 96, Height: 34})
	s.press('m')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	s.show("Overview")
	fixture(
		t,
		home,
		".cairn/projects/garden/preferences.toml",
		"version=1\nproject='garden'\n[[rules]]\nsource='claude'\ntext='List the checks'\n",
	)
	for range 5 {
		s.press(tea.KeyDown)
	}
	s.show("› Settings")
	s.press(tea.KeyEnter)
	s.press(tea.KeyPgDown)
	s.show("› Team suggestions")
	s.press(tea.KeyEnter)
	s.show("› Review a folder")
	s.press(tea.KeyDown)
	s.complete(s.press(tea.KeyEnter))
	s.show("› [ ] List the checks")
	s.show("Preference · claude")
	s.press(' ')
	s.show("› [✓] List the checks")
	s.show("Space Pick  Enter Toggle")
	s.press(' ')
	s.show("› [ ] List the checks")
	s.press(tea.KeyEnter)
	s.show("› [✓] List the checks")
	s.press(tea.KeyDown)
	s.press(' ')
	s.show("› Review selected items")
	s.press(tea.KeyEnter)
	out := filepath.Join(home, "style")
	s.model.Update(tea.PasteMsg{Content: out})
	s.complete(s.press(tea.KeyEnter))
	s.show("Offer inactive copies")
	s.press(tea.KeyEsc)
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("cancelled offer wrote files")
	}
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: out})
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("Team decision saved")
	s.press(tea.KeyUp)
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: out})
	s.complete(s.press(tea.KeyEnter))
	s.show("› style · List the checks")
	s.press(' ')
	s.show("› style · List the checks")
	s.press(tea.KeyEnter)
	s.show("› Review private copy")
	s.complete(s.press(tea.KeyEnter))
	s.show("Choose recipients")
	s.press(tea.KeyEsc)
	s.show("› Review private copy")
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("Saved inactive")
	s.press(tea.KeyEsc)
	s.show("› Team suggestions")
}
