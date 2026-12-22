package tui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/config"
)

func TestModuleMenu(t *testing.T) {
	catalogue, err := filepath.Abs("../repository/modules/testdata/catalogue")
	if err != nil {
		t.Fatal(err)
	}
	s, home := fresh(t)
	dir := filepath.Join(home, "team")
	if err = os.CopyFS(dir, os.DirFS(catalogue)); err != nil {
		t.Fatal(err)
	}
	s.complete(s.model.Init())
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: dir})
	s.complete(s.press(tea.KeyEnter))
	s.press(' ')
	s.press(tea.KeyDown)
	s.press(' ')
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("team/onboarding")
	s.complete(s.press(tea.KeyEnter))
	s.show("Use a local database for onboarding.")
	if strings.Contains(s.model.View().Content, "Add columns before removing old ones.") {
		t.Fatal("showed the other module's memories")
	}
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.show("› onboarding")
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("team/go-standards")
	s.press(tea.KeyDown)
	s.complete(s.press(tea.KeyEnter))
	s.show("Review skills from source")
	s.complete(s.press(tea.KeyEnter))
	s.show("Update module and skills?")
	s.show("check-migrations")
	s.complete(s.press('y'))
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.press(tea.KeyDown)
	s.complete(s.press(tea.KeyEnter))
	s.show("check-migrations")
	s.press(tea.KeyEnter)
	s.show("Verified installations")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.show("› Skills")
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("Sharing · team/go-standards")
	s.press(' ')
	for range config.Providers() {
		s.press(tea.KeyDown)
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("Skill installation is on")
	s.press(tea.KeyEsc)
	s.show("[✓] claude")
	s.press(tea.KeyEsc)
	s.show("› Sharing")
	s.press(tea.KeyEnter)
	s.show("[ ] claude")
	s.press(tea.KeyEsc)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("Current revision")
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.show("› Disable module")
	if cmd := s.press(' '); cmd != nil {
		t.Fatal("Space disabled module")
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("disable team/go-standards")
	s.complete(s.press('y'))
	s.show("disabled")
}

func TestLocalContents(t *testing.T) {
	s, _ := fresh(t)
	s.complete(s.model.Init())
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.press(tea.KeyEnter)
	s.show("› Memories")
	s.show("Rules & instructions")
	s.press(tea.KeyDown)
	s.complete(s.press(tea.KeyEnter))
	s.show("No saved skills")
	s.press(tea.KeyEsc)
	s.show("› Skills")
	s.press(tea.KeyDown)
	s.complete(s.press(tea.KeyEnter))
	s.show("No saved rules")
	s.press(tea.KeyEsc)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("Agent access · All modules")
	s.press(tea.KeyEsc)
	s.press(tea.KeyDown)
	s.show("› Import files")
	s.complete(s.press(tea.KeyEnter))
	s.show("claude")
	s.press(tea.KeyEsc)
	s.show("› Import files")
}
