package tui_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/craigh33/cairn/internal/config"
)

func TestSwitchMultipleAgentsSmallScreens(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "garden/.git/HEAD", "fixture")
	t.Chdir(filepath.Join(home, "garden"))
	s.complete(s.model.Init())
	s.complete(s.press('w'))
	s.show("a Multiple agents")
	s.press('?')
	s.show("Set up multiple agents")
	s.press(tea.KeyEsc)
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.show("a Agents")
	s.press('a')
	s.press('?')
	s.show("Space Cycle through levels")
	s.show("Enter Review")
	s.press(tea.KeyDown)
	s.show("m Memory and Cairn skill")
	s.show("s Memory + startup refresh")
	s.show("c Startup + prompt checks")
	s.press(tea.KeyEsc)
	if s.press(tea.KeyEnter) != nil {
		t.Fatal("preview started with no agents")
	}
	s.show("Select a level with Space")
	for _, level := range []string{"Memory", "Startup", "Capture", "Skip"} {
		s.press(' ')
		s.show("Codex · " + level)
	}
	s.press('m')
	s.press('j')
	s.press('s')
	s.press('j')
	s.press('c')
	for _, size := range []tea.WindowSizeMsg{
		{Width: 80, Height: 24}, {Width: 72, Height: 13},
		{Width: 36, Height: 17}, {Width: 36, Height: 13},
	} {
		s.model.Update(size)
		s.show("Set up agents · Project memory")
		s.show("Codex · Memory")
		s.show("Claude Code · Startup")
		s.show("Antigravity · Capture")
		s.show("m Memory   s Startup   c Capture")
		s.show("Startup + check prompts locally")
		s.show("Space Cycle")
		s.show("Enter Review")
		for row := range strings.SplitSeq(s.model.View().Content, "\n") {
			if ansi.StringWidth(row) > size.Width {
				t.Fatal("project setup overflowed narrow terminal")
			}
		}
	}
	s.press('c')
	s.show("Antigravity · Skip")
	s.press('i')
	s.show("Current checkout")
	s.press(tea.KeyEsc)
	s.show("Claude Code · Startup")
	s.complete(s.press(tea.KeyEnter))
	s.show("Set up project memory?")
	s.show("Any process in this checkout")
	s.show("can read and edit project notes.")
	s.show("Hosted agents may share results.")
	s.show("Check hook trust in each client.")
	s.show("2 agents · 0 searchable notes")
	s.show("› Cancel")
	s.show("Apply")
	s.press(tea.KeyEsc)
	s.show("Claude Code · Startup")
	s.press(tea.KeyEsc)
	s.show("↑↓ 1/3  Codex")
	s.show("Preview · skills only")
	s.press('a')
	s.show("Codex · Skip")
	s.show("Claude Code · Skip")
}

func TestSwitchMultipleAgentsReview(t *testing.T) {
	s, _, repo := syncedSwitch(t)
	fixture(
		t,
		repo,
		".claude/skills/check/SKILL.md",
		"---\nname: check\ndescription: Check docs\n---\nVerify examples.",
	)
	s.model.Update(tea.WindowSizeMsg{Width: 115, Height: 65})
	s.press('a')
	s.press('m')
	s.press('j')
	s.press('c')
	s.complete(s.press(tea.KeyEnter))
	s.show("memories · 0")
	s.show("Esc then p until the project is garden-")
	s.press(tea.KeyEsc)
	s.press('p')
	s.show("Synced Claude notes")
	s.complete(s.press(tea.KeyEnter))
	s.show("memories · 1")
	s.show("2 agents · 1 searchable note")
	s.show("codex · memory")
	s.show("claude · capture")
	s.show("Write · .agents/skills/cairn/SKILL.md")
	s.show("Write · .claude/settings.local.json")
	s.show("Review trust in /hooks")
	if strings.Contains(s.model.View().Content, "Private migration decision") {
		t.Fatal("preview exposed private topic")
	}
	s.press(tea.KeyEsc)
	checkNoSetupWrites(t, repo)
	prefs, err := config.ReadSettings("")
	if err != nil || prefs.Machine.Project != "garden" {
		t.Fatal("preview rebound the project", err)
	}
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("Project memory ready")
	s.show("Searchable project memories · 1")
	s.show("$cairn")
	s.show("/cairn")
	s.show("cairn agent disconnect")
	prefs, err = config.ReadSettings("")
	if err != nil || !strings.HasPrefix(prefs.Machine.Project, "garden-") {
		t.Fatal("setup lost the synced scope", err)
	}
	for _, name := range []string{".agents/skills/cairn/SKILL.md", ".claude/skills/cairn/SKILL.md", ".claude/settings.local.json"} {
		if _, err := os.Stat(filepath.Join(repo, name)); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{".codex/hooks.json", ".agents/hooks.json", ".agents/skills/check/SKILL.md"} {
		if _, err := os.Stat(filepath.Join(repo, name)); !os.IsNotExist(err) {
			t.Fatalf("unexpected file %s", name)
		}
	}
	s.press(tea.KeyEsc)
	s.show("Overview")
	s.complete(s.press('w'))
	s.press('a')
	s.press('m')
	s.press('j')
	s.press('s')
	s.show("Startup replaces capture")
	s.press('c')
	s.complete(s.press(tea.KeyEnter))
	s.show("Project status")
	s.show("No changes needed")
	if s.press('y') != nil {
		t.Fatal("asked to apply unchanged setup")
	}
}

func checkNoSetupWrites(t *testing.T, repo string) {
	t.Helper()
	for _, name := range []string{".agents", ".claude/skills/cairn", ".claude/settings.local.json"} {
		if _, err := os.Stat(filepath.Join(repo, name)); !os.IsNotExist(err) {
			t.Fatalf("unexpected write to %s", name)
		}
	}
}

func TestSwitchMultipleAgentsRechecksSyncedScope(t *testing.T) {
	s, home, repo := syncedSwitch(t)
	s.press('p')
	s.press('a')
	s.press('m')
	s.press('j')
	s.press('m')
	s.complete(s.press(tea.KeyEnter))
	s.show("memories · 1")
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.show("Any process in this checkout")
	s.show("can read and edit project notes.")
	s.show("Includes future project notes.")
	fixture(t, home, ".claude/settings.json", `{"autoMemoryDirectory":"~/other"}`)
	s.complete(s.press('y'))
	s.show("Review setup again")
	s.show("project, access or files changed")
	checkNoSetupWrites(t, repo)
	if s.press('y') != nil {
		t.Fatal("stale approval stayed active")
	}
	s.press(tea.KeyEsc)
	s.show("Claude Code · Memory")
	s.press(tea.KeyEsc)
	s.show("p 2/2")
}

func TestSwitchSetupUsesEnabledAgents(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, ".cairn/settings.toml", "version=1\nproviders=['claude','antigravity','kiro']\n")
	fixture(t, home, "garden/.git/HEAD", "fixture")
	fixture(t, home, "garden/.claude/settings.local.json", "My custom hook")
	repo := filepath.Join(home, "garden")
	t.Chdir(repo)
	s.complete(s.model.Init())
	s.complete(s.press('w'))
	s.press('m')
	s.press('a')
	s.show("Claude Code · Skip")
	s.show("Antigravity · Skip")
	if strings.Contains(s.model.View().Content, "Codex") {
		t.Fatal("disabled agent offered for setup")
	}
	s.press('s')
	s.press('j')
	s.press('m')
	s.complete(s.press(tea.KeyEnter))
	s.show("Check project setup")
	s.show(".claude/settings.local.json")
	s.press(tea.KeyEsc)
	s.show("Claude Code · Startup")
	s.show("Antigravity · Memory")
	s.press(tea.KeyEsc)
	s.show("Preview · skills and memory")
	if _, err := os.Stat(filepath.Join(repo, ".agents")); !os.IsNotExist(err) {
		t.Fatal("blocked setup wrote the shared skill")
	}
}
