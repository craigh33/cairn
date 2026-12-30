package tui_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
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
	s.show("Write active guidance for Claude Code?")
	s.show(repo + "\n")
	s.complete(s.press('y'))
	s.show("Saved to Claude Code instructions")

	const target = ".claude/rules/cairn.md"
	file := filepath.Join(repo, target)
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(data), "Use fixtures", "Hand edit", 1)
	fixture(t, repo, target, edited)
	s.press('s')
	s.press('e')
	s.press(tea.KeyEnter)
	s.complete(s.press(tea.KeyEnter))
	s.show("Edited guidance")
	s.show("Hand edit")
	s.press('y')
	if got, readErr := os.ReadFile(file); readErr != nil || string(got) != edited {
		t.Fatal("edited guidance changed", readErr)
	}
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
	s.show("Preview Codex instructions")
	s.show("Example · ~/Repos/my-project")
	s.press(tea.KeyEnter)
	s.show("Enter an absolute path or use ~/")
	s.model.Update(tea.PasteMsg{Content: "~/"})
	s.press(tea.KeyEnter)
	s.show("choose a repository separate")
	s.press(tea.KeyEsc)
	s.show("› Codex")
	s.press(tea.KeyEsc)
	s.show("› .cairn")
}
