package tui_test

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestMemorySuggestionReview(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "garden/.git/HEAD", "fixture")
	repo, err := filepath.EvalSymlinks(filepath.Join(home, "garden"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(repo)
	key := regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(repo, "-")
	const topic = "---\nname: tests\ndescription: Private metadata\ntype: feedback\n---\n\nAlways run tests.\n"
	for _, name := range []string{"one", "two"} {
		fixture(t, home, ".claude/projects/"+key+"/memory/"+name+".md", topic)
	}
	s.complete(s.model.Init())
	s.complete(s.press('w'))
	s.press('c')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	capturePreference(t, home, "In this project never skip review")
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("g Expand sources")
	s.press('v')
	s.show("Press g to expand")
	s.press('g')
	s.complete(s.press('v'))
	s.show("Suggest project preference?")
	s.show("Claude Code · memory")
	s.show("No agent receives")
	if strings.Contains(s.model.View().Content, "Private metadata") {
		t.Fatal("included the topic header in the rule")
	}
	s.press(tea.KeyEsc)
	s.show("Memories")
	s.complete(s.press('v'))
	s.complete(s.press('y'))
	s.show("Saved for review")
	s.show("Review · Always run tests.")
	s.press('r')
	s.show("Choose receiving agents")
	s.show("[ ] Codex")
	s.press(' ')
	s.press(tea.KeyEnter)
	s.show("Send to Codex on startup?")
	s.show("Claude Code · memory")
	s.complete(s.press('y'))
	s.show("Codex · Always run tests.")
	s.show("Review · never skip review")
	s.press(tea.KeyEsc)
	s.show("Memories")
	s.complete(s.press('v'))
	s.show("already in Project preferences")
}
