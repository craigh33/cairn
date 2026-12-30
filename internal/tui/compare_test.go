package tui_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
)

func TestOpenAgentAccess(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".codex/config.toml", "")
	s.complete(s.model.Init())
	s.press('g')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	for range 3 {
		s.press(tea.KeyDown)
	}
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyEnter)
	for range 4 {
		s.press(tea.KeyDown)
	}
	s.show("› Change access")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	stop, err := cli.PrepareConnections(t.Context(), prefs, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = stop.Apply(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	s.press(tea.KeyEnter)
	s.show("› [ ] To Codex")
}

func TestCompareAgents(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".claude/projects/garden/memory/topic.md", "Use local fixtures")
	fixture(t, home, ".codex/config.toml", "")
	s.complete(s.model.Init())
	s.press('g')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	for range 3 {
		s.press(tea.KeyDown)
	}
	s.complete(s.press(tea.KeyEnter))
	for range config.Providers() {
		s.press(tea.KeyDown)
	}
	s.show("› Compare")
	s.complete(s.press(tea.KeyEnter))
	s.show("Claude Code → Codex")
	s.show("› Shared")
	s.show("1 memory · 0 skills")
	s.press(tea.KeyEnter)
	s.show("Use local fixtures")
	s.press(tea.KeyEnter)
	s.show("All projects")
	s.show("Project  garden")
	s.show("Module  local")
	s.show("Source  Claude Code · revision 1")
	s.show("Claude Code  Ready")
	s.show("Codex  Ready")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.show("Shared")
	s.show("Missing")
	s.show("Excluded")
	s.show("Incompatible")
	for range 4 {
		s.press(tea.KeyDown)
	}
	s.show("› Reverse direction")
	s.complete(s.press(tea.KeyEnter))
	s.show("Codex → Claude Code")
	for range 6 {
		s.press(tea.KeyDown)
	}
	s.show("› To")
	s.press(tea.KeyEnter)
	s.show("Choose second agent")
	if strings.Contains(s.model.View().Content, "Codex") {
		t.Fatal("allowed comparing an agent with itself")
	}
	s.press(tea.KeyDown)
	s.complete(s.press(tea.KeyEnter))
	s.show("Codex → Cursor")
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("Use local fixtures")
	s.press(tea.KeyEnter)
	s.show("Comparison details")
	s.press(tea.KeyEnter)
	s.show("› [✓] To Cursor")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.complete(s.press(tea.KeyEsc))
	s.show("› Compare")
	s.complete(s.press(tea.KeyEnter))
	s.show("Codex → Cursor")
	for range 6 {
		s.press(tea.KeyDown)
	}
	s.show("› From")
	s.press(tea.KeyEnter)
	s.show("Choose first agent")
	s.complete(s.press(tea.KeyEnter))
	s.show("Claude Code → Cursor")
	s.show("Cursor · Disconnected")
}

func TestReviewDifference(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".claude/projects/garden/memory/topic.md", "Local first")
	fixture(t, home, ".codex/config.toml", "")
	s.complete(s.model.Init())
	s.press('g')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	for range 3 {
		s.press(tea.KeyDown)
	}
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	for range 5 {
		s.press(tea.KeyDown)
	}
	s.complete(s.press(tea.KeyEnter))
	s.press('e')
	s.model.Update(tea.PasteMsg{Content: "@personal"})
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.complete(s.press(tea.KeyEsc))
	s.press(tea.KeyEsc)
	for range len(config.Providers()) - 1 {
		s.press(tea.KeyDown)
	}
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.show("› Excluded")
	s.press(tea.KeyEnter)
	s.show("Project excluded")
	s.press(tea.KeyEnter)
	s.show("Codex  Project excluded")
	if strings.Count(s.model.View().Content, "Project excluded") != 1 {
		t.Fatal("duplicate exclusion reason")
	}
	s.show("Enter Review filters")
	s.complete(s.press(tea.KeyEnter))
	s.show("Customise sync · Codex")
	s.show("@personal")
	for range 6 {
		s.press(tea.KeyDown)
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("Change delivery to Codex?")
	s.press(tea.KeyEsc)
	s.show("@personal")
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.complete(s.press(tea.KeyEsc))
	s.show("Claude Code → Codex")
	s.show("› Shared")
	s.press(tea.KeyEnter)
	s.show("Local first")
	s.press(tea.KeyEnter)
	s.show("Codex  Ready")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.complete(s.press(tea.KeyEsc))
	for range len(config.Providers()) - 1 {
		s.press(tea.KeyUp)
	}
	s.press(tea.KeyEnter)
	s.show("Codex · Connected")
	s.show("1 available")
}

func TestComparisonItems(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".claude/skills/build/SKILL.md", "---\nname: build\ndescription: Build docs\n---\nBuild.")
	fixture(t, home, ".claude/skills/check/SKILL.md", "---\nname: check\ndescription: Check docs\n---\nReview.")
	fixture(t, home, ".codex/config.toml", "")
	s.complete(s.model.Init())
	s.press('g')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.complete(s.press('a'))
	s.complete(s.press('r'))
	s.complete(s.press('y'))
	for range 3 {
		s.press(tea.KeyDown)
	}
	s.complete(s.press(tea.KeyEnter))
	for range config.Providers() {
		s.press(tea.KeyDown)
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("0 memories · 2 skills")
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("build")
	s.press(tea.KeyDown)
	s.show("› check")
	s.press(tea.KeyEnter)
	s.show("Skill · check")
	s.show("Claude Code  Installed")
	s.show("Codex  No verified installation")
	s.show("Enter Managed files")
	s.complete(s.press(tea.KeyEnter))
	s.show("Managed files")
	s.show("› Personal · .claude/skills/check")
}
