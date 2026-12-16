package tui_test

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestPreferenceDiscovery(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "garden/.git/HEAD", "fixture")
	repo, err := filepath.EvalSymlinks(filepath.Join(home, "garden"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(repo)
	key := regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(repo, "-")
	const topic = "---\nname: tests\ndescription: Private metadata\ntype: feedback\n---\n\nAlways run tests.\n"
	for _, name := range []string{"first", "second"} {
		for _, kind := range []string{"run", "write"} {
			path := ".claude/projects/" + key + "/memory/" + name + "-" + kind + ".md"
			fixture(t, home, path, strings.Replace(topic, "run", kind, 1))
		}
	}
	s.complete(s.model.Init())
	s.complete(s.press('w'))
	s.press('c')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	s.show("Find rules in memories")
	s.complete(s.press('v'))
	s.show("Found · Always run tests.")
	s.show("Found · Always write tests.")
	s.show("Unsaved")
	s.show("g Source")
	s.press('r')
	s.press('2')
	s.press('x')
	s.show("Source 1/2")
	s.press('g')
	s.show("Source 2/2")
	s.press(tea.KeyEnter)
	s.show("Suggest project preference?")
	s.show("claude · memory")
	s.show("No agent receives")
	if strings.Contains(s.model.View().Content, "Private metadata") {
		t.Fatal("included private topic metadata")
	}
	s.press(tea.KeyEsc)
	s.press('d')
	s.show("Hide from discovery?")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEnter)
	s.complete(s.press('y'))
	s.show("Saved for review")
	s.show("Review · Always")
	s.press('j')
	s.show("Unsaved")
	s.press('d')
	s.show("Hide from discovery?")
	s.complete(s.press('y'))
	s.show("Review · Always")
	if strings.Contains(s.model.View().Content, "Found ·") {
		t.Fatal("hidden entry reappeared")
	}
	s.press('d')
	s.complete(s.press('y'))
	s.show("No preferences yet")
}
