package tui_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/config"
)

func syncedSwitch(t *testing.T) (session, string, string) {
	t.Helper()
	s, home := fresh(t)
	fixture(t, home, "garden/.git/HEAD", "fixture")
	repo, err := filepath.EvalSymlinks(filepath.Join(home, "garden"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(repo)
	key := regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(repo, "-")
	fixture(t, home, ".claude/projects/"+key+"/memory/topic.md", "Private migration decision")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	if err = prefs.Change(config.ProjectKey, "garden="+repo); err != nil {
		t.Fatal(err)
	}
	if err = prefs.Save(config.ProjectKey); err != nil {
		t.Fatal(err)
	}
	s.complete(s.model.Init())
	s.complete(s.press('w'))
	return s, home, repo
}

func TestSwitchSelectSyncedProject(t *testing.T) {
	s, _, repo := syncedSwitch(t)
	s.show("Project · garden")
	s.show("p  Cycle to synced Claude notes · garden-")
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.show("p 1/2 · garden")
	s.press('p')
	s.show("p 2/2 · garden-")
	s.press('p')
	s.model.Update(tea.WindowSizeMsg{Width: 92, Height: 26})
	s.press('m')
	s.complete(s.press(tea.KeyEnter))
	s.show("memories · 0")
	s.show("Esc then p until the project is garden-")
	s.press(tea.KeyEsc)
	s.press('p')
	s.show("Project · garden-")
	s.show("Synced Claude notes")
	s.press('i')
	s.show("Current checkout")
	s.show("Project · garden")
	if strings.Contains(s.model.View().Content, "garden-") {
		t.Fatal("status displayed the unapproved project label")
	}
	s.press(tea.KeyEsc)
	s.show("Project · garden-")
	s.complete(s.press(tea.KeyEnter))
	s.show("memories · 1")
	if strings.Contains(s.model.View().Content, "Private migration decision") {
		t.Fatal("preview exposed private topic")
	}
	before, err := config.ReadSettings("")
	if err != nil || before.Machine.Project != "garden" {
		t.Fatal("preview rebound the project", err)
	}
	s.complete(s.press('y'))
	s.show("Ready for Codex")
	s.show("memories · 1")
	after, err := config.ReadSettings("")
	if err != nil || !strings.HasPrefix(after.Machine.Project, "garden-") || after.Machine.Repository != repo {
		t.Fatal("approval lost checkout or label", err)
	}
}

func TestSwitchReview(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, "garden/.git/HEAD", "fixture")
	fixture(
		t,
		home,
		"garden/.claude/skills/check/SKILL.md",
		"---\nname: check\ndescription: Check docs\n---\nVerify examples.",
	)
	fixture(t, home, ".claude/CLAUDE.md", "Personal")
	fixture(t, home, ".codex/config.toml", "")
	repo := filepath.Join(home, "garden")
	t.Chdir(repo)
	s.complete(s.model.Init())
	s.press('g')
	s.complete(s.press(tea.KeyEnter))
	s.show("Enable automatic")
	s.press('p')
	s.show("Import privately?")
	s.complete(s.press('y'))
	s.complete(s.press('w'))
	s.show("Switch agent")
	s.press('m')
	s.complete(s.press(tea.KeyEnter))
	s.show("Use with Codex?")
	s.show("/   garden-")
	s.show("future notes")
	s.press(tea.KeyEsc)
	if _, err := os.Stat(filepath.Join(repo, ".agents")); !os.IsNotExist(err) {
		t.Fatal("preview wrote files")
	}
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("Ready for Codex")
	s.show("$cairn Remember")
	s.show("codex --disable omit_skill_descriptions")
	s.press(tea.KeyEsc)
	s.show("Overview")
	for _, name := range []string{"check", "cairn"} {
		if _, err := os.Stat(filepath.Join(repo, ".agents/skills", name, "SKILL.md")); err != nil {
			t.Fatal(err)
		}
	}
	s.complete(s.press('w'))
	s.press('m')
	s.complete(s.press(tea.KeyEnter))
	s.show("Project status")
	s.show("$cairn Remember")
	s.press(tea.KeyEsc)
	s.press('j')
	s.press('s')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("Ready for Claude Code")
	s.show("/cairn Remember")
	s.show("/cairn wrap-up")
	if _, err := os.Stat(filepath.Join(repo, ".claude/settings.local.json")); err != nil {
		t.Fatal("startup hook missing", err)
	}
}
