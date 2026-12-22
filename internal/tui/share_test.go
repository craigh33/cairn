package tui_test

import (
	"path/filepath"
	"regexp"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestRepositoryDirectory(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "garden/.git/HEAD", "fixture")
	fixture(t, home, "garden/src/main.go", "package main")
	repo, err := filepath.EvalSymlinks(filepath.Join(home, "garden"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Join(repo, "src"))
	key := regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(repo, "-")
	fixture(t, home, ".claude/projects/"+key+"/memory/topic.md", "Use fixtures")
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.press('s')
	s.press('e')
	s.press(tea.KeyEnter)
	s.model.Update(tea.WindowSizeMsg{Width: 200, Height: 24})
	s.show("› " + repo)
	s.complete(s.press(tea.KeyEnter))
	s.show("Write active guidance for claude?")
	s.show(repo + "\n")
}

func TestRepositoryDirectoryMismatch(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "garden/.git/HEAD", "fixture")
	t.Chdir(filepath.Join(home, "garden"))
	fixture(t, home, ".claude/projects/-other-garden/memory/topic.md", "Use fixtures")
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.press('s')
	s.press('e')
	s.press('j')
	s.press(tea.KeyEnter)
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.show("Preview codex instructions")
	s.show("Example · ~/Repos/my-project")
	s.press(tea.KeyEnter)
	s.show("Enter an absolute path or use ~/")
	s.model.Update(tea.PasteMsg{Content: "~/"})
	s.press(tea.KeyEnter)
	s.show("choose a repository separate")
	s.press(tea.KeyEsc)
	s.show("› codex")
	s.press(tea.KeyEsc)
	s.show("› .cairn")
}
