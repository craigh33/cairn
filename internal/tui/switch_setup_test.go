package tui_test

import (
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestSwitchShowsExistingSetupSeparately(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "garden/.git/HEAD", "fixture")
	t.Chdir(filepath.Join(home, "garden"))
	s.complete(s.model.Init())
	s.complete(s.press('w'))
	s.show("memory access off")
	s.show("Startup off")
	s.press('c')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	s.complete(s.press('w'))
	s.show("Startup + capture approved")
	s.show("memory access approved")
	s.show("[ ] Refresh at session start")
	s.press('s')
	s.show("Startup alone replaces the capture hook")
	s.press('i')
	s.show("Current checkout")
	s.show(".codex/hooks.json · current")
	s.show("Check trust")
	s.press(tea.KeyEsc)
	s.show("[✓] Refresh at session start")
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.show("i Status")
	s.show("Preview · memory+startup")
	s.press('c')
	s.show("Preview · memory+startup+capture")
	s.press('m')
	s.show("Preview · skills only")
	s.press('m')
	s.show("Preview · skills and memory")
	s.press('i')
	s.show("Current checkout")
}
