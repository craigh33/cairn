package tui_test

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestModules(t *testing.T) {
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
	s.complete(s.press('u'))
	s.show("Add repository")
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: dir})
	s.complete(s.press(tea.KeyEnter))
	s.show("Choose modules")
	s.press(' ')
	s.press('j')
	s.press(' ')
	s.complete(s.press(tea.KeyEnter))
	s.show("Connect these modules?")
	s.press(tea.KeyEsc)
	s.show("[✓] go-standards")
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("Modules updated")
	s.complete(s.press('u'))
	s.show("team/onboarding")
	s.show("team/go-standards")
	s.press('j')
	s.press('j')
	s.complete(s.press(' '))
	s.show("disable team/onboarding")
	s.complete(s.press('y'))
	s.complete(s.press('u'))
	s.show("disabled")
}
