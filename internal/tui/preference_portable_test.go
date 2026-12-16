package tui_test

import (
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestPortablePreferences(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "garden/.git/HEAD", "fixture")
	t.Chdir(filepath.Join(home, "garden"))
	s.complete(s.model.Init())
	s.complete(s.press('w'))
	s.press('c')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	capturePreference(t, home, "In this project always run tests")
	s.complete(s.press('v'))
	s.show("b Export")
	s.complete(s.press('o'))
	s.show("No portable copies")
	s.press(tea.KeyEnter)
	s.press(tea.KeyEsc)
	s.complete(s.press('b'))
	s.show("Save a copy in .cairn?")
	s.show("always run tests")
	s.show("Anyone with library access")
	s.press(tea.KeyEsc)
	s.complete(s.press('o'))
	s.show("No portable copies")
	s.press(tea.KeyEsc)
	s.complete(s.press('b'))
	s.complete(s.press('y'))
	s.show("Inactive copy saved")
	s.complete(s.press('o'))
	s.show("Portable preferences")
	s.press(tea.KeyEnter)
	s.show("already in Project preferences")
	s.press(tea.KeyEsc)
	s.press('d')
	s.complete(s.press('y'))
	s.show("No preferences yet")
	s.complete(s.press('o'))
	s.press(tea.KeyEnter)
	s.show("Restore for private review?")
	s.show("No agent receives")
	s.press(tea.KeyEsc)
	s.show("Portable preferences")
	s.press(tea.KeyEnter)
	s.complete(s.press('y'))
	s.show("Review · always run tests")
	s.press(tea.KeyEnter)
	s.show("codex · portable")
	s.press(tea.KeyEsc)
	s.complete(s.press('o'))
	s.press('d')
	s.show("Revoke portable copy?")
	s.show("Git history")
	s.complete(s.press('y'))
	s.show("Portable copy removed")
	s.show("Review · always run tests")
	s.complete(s.press('o'))
	s.show("No portable copies")
}

func TestPortableReviewRejectsChanges(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "garden/.git/HEAD", "fixture")
	t.Chdir(filepath.Join(home, "garden"))
	s.complete(s.model.Init())
	s.complete(s.press('w'))
	s.press('c')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	capturePreference(t, home, "In this project always run tests")
	s.complete(s.press('v'))
	s.complete(s.press('b'))
	capturePreference(t, home, "In this project always run lint")
	s.complete(s.press('y'))
	s.show("preferences changed")
	if matches, err := filepath.Glob(
		filepath.Join(home, ".cairn/projects/*/preferences.toml"),
	); err != nil ||
		len(matches) != 0 {
		t.Fatal("stale export created a file")
	}
}

func TestPortableOnlyPreferencesOnFreshMachine(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "new-garden/.git/HEAD", "fixture")
	fixture(
		t,
		home,
		".cairn/projects/garden-abcdef12/preferences.toml",
		"version=1\nproject='garden-abcdef12'\n[[rules]]\nsource='cursor'\ntext='Include test results'",
	)
	t.Chdir(filepath.Join(home, "new-garden"))
	s.complete(s.model.Init())
	s.complete(s.press('w'))
	s.press('p')
	s.show("Project · garden-abcdef12")
	s.press('m')
	s.complete(s.press(tea.KeyEnter))
	s.show("memories · 0")
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	s.complete(s.press('v'))
	s.show("No preferences yet")
	s.complete(s.press('o'))
	s.show("Include test results")
	s.press(tea.KeyEnter)
	s.show("Project · garden-abcdef12")
	s.complete(s.press('y'))
	s.show("Review · Include test results")
	s.press('r')
	s.show("Enable startup")
}
