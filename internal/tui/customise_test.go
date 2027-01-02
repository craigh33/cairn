package tui_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/service"
)

func TestCustomiseSync(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".codex/config.toml", "")
	s.complete(s.model.Init())
	s.press('g')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("Sync configured")
	s.press('g')
	s.press('j')
	s.complete(s.press('c'))
	s.show("Customise sync · Codex")
	s.show("Codex · Changes include future matches")
	s.press('e')
	s.model.Update(tea.PasteMsg{Content: "@personal"})
	s.complete(s.press(tea.KeyEnter))
	s.show("Change delivery to Codex?")
	s.complete(s.press('y'))
	s.show("Saved · Codex")
	s.complete(s.press(tea.KeyEnter))
	s.show("[✓] Personal notes")
	s.press(' ')
	s.press(tea.KeyEnter)
	s.show("Esc then e to clear this filter")
	s.press(tea.KeyEsc)
	s.show("@personal")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	filter, err := cli.ProviderFilters(prefs, "codex")
	if err != nil || filter.Allows("cairn", "work", "decision") || !filter.Allows("cairn", "", "decision") {
		t.Fatal(filter, err)
	}
	if enabled, _ := cli.CommandSkillStatus(prefs, "codex"); enabled {
		t.Fatal("sync installed a command")
	}
	for range 11 {
		s.press('j')
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("Enable the Cairn command?")
	s.complete(s.press('y'))
	s.show("Command configured")
	if enabled, write := cli.CommandSkillStatus(prefs, "codex"); !enabled || write {
		t.Fatal("expected read-only command")
	}
	s.press(tea.KeyPgDown)
	s.show("› Remove command files")
	s.complete(s.press(tea.KeyEnter))
	s.show("~/.codex/skills/cairn/agents/openai.yaml")
	s.press(tea.KeyEsc)
	if enabled, _ := cli.CommandSkillStatus(prefs, "codex"); !enabled {
		t.Fatal("cancelling removal revoked access")
	}
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("Command removed")
	if _, err = os.Stat(filepath.Join(home, ".codex/skills/cairn")); !os.IsNotExist(err) {
		t.Fatal("managed command remains", err)
	}
}

func TestCustomiseStaleFilters(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".codex/config.toml", "")
	s.complete(s.model.Init())
	s.press('g')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press('g')
	s.press('j')
	s.complete(s.press('c'))
	s.press('e')
	s.model.Update(tea.PasteMsg{Content: "@personal"})
	s.complete(s.press(tea.KeyEnter))
	s.show("Change delivery to Codex?")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	deny := service.DeliveryFilter{Sources: []string{"claude"}}
	current, err := cli.ProviderFilters(prefs, "codex")
	if err != nil {
		t.Fatal(err)
	}
	if err = current.Apply(t.Context(), prefs, nil, deny); err != nil {
		t.Fatal(err)
	}
	s.complete(s.press('y'))
	s.show("review filters again")
	filter, err := cli.ProviderFilters(prefs, "codex")
	if err != nil || filter.Allows("claude", "", "example") {
		t.Fatal(filter, err)
	}
}

func TestCustomiseShortcuts(t *testing.T) {
	s, _ := fresh(t)
	s.complete(s.model.Init())
	s.press('g')
	s.press(' ')
	s.complete(s.press('c'))
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.show("e Type IDs")
	for _, row := range []struct {
		down  int
		label string
	}{{6, "All synced notes"}, {3, "All approved module skills"}, {1, "Pause memory delivery"}} {
		for range row.down {
			s.press(tea.KeyDown)
		}
		s.show("› " + row.label)
		s.press('?')
		s.show("Keyboard shortcuts")
		if strings.Contains(s.model.View().Content, "e Type IDs") {
			t.Fatal("offered typing on", row.label)
		}
		s.press(tea.KeyEsc)
		before := s.model.View().Content
		if s.press('e') != nil || s.model.View().Content != before {
			t.Fatal("typing shortcut changed", row.label)
		}
	}
	s.press(tea.KeyEnter)
	s.show("› Resume memory delivery")
}

func TestCustomisePause(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".claude/projects/garden/memory/topic.md", "Use fixtures")
	fixture(t, home, ".codex/config.toml", "")
	s.complete(s.model.Init())
	s.press('g')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press('g')
	s.press('j')
	s.complete(s.press('c'))
	for range 10 {
		s.press('j')
	}
	s.show("› Pause memory delivery")
	s.complete(s.press(tea.KeyEnter))
	s.show("1 removed")
	s.complete(s.press('y'))
	s.show("Resume memory delivery")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	paused, err := cli.ProviderFilters(prefs, "codex")
	if err != nil || !paused.Paused || !slices.Contains(cli.SyncProviders(prefs), "codex") {
		t.Fatal(paused, err)
	}
	s.press(tea.KeyEsc)
	s.show("Memory delivery paused")
	if strings.Contains(s.model.View().Content, "On · Memory delivery paused") {
		t.Fatal("paused delivery marked on")
	}
	s.complete(s.press('c'))
	for range 10 {
		s.press('j')
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("1 added")
	s.complete(s.press('y'))
	active, err := cli.ProviderFilters(prefs, "codex")
	if err != nil || active.Paused {
		t.Fatal(active, err)
	}
}

func TestCustomiseSkills(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".codex/config.toml", "")
	s.complete(s.model.Init())
	s.press('g')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	current, err := cli.ProviderFilters(prefs, "codex")
	if err != nil {
		t.Fatal(err)
	}
	old := service.DeliveryFilter{OnlyProjects: []string{"garden"}, OnlySources: []string{"team/review-skills"}}
	old.Skills = old.LegacySkills()
	if err = current.Apply(t.Context(), prefs, nil, old); err != nil {
		t.Fatal(err)
	}
	s.press('g')
	s.press('j')
	s.complete(s.press('c'))
	for range 7 {
		s.press('j')
	}
	s.show("› Only skills")
	s.press('e')
	const id = "team/go-standards/check-migrations"
	s.model.Update(tea.PasteMsg{Content: id})
	s.complete(s.press(tea.KeyEnter))
	s.show("Only skills")
	s.complete(s.press('y'))
	after, err := cli.ProviderFilters(prefs, "codex")
	if err != nil || !after.Skills.Allows("team/go-standards", id) ||
		after.Skills.Allows(
			"team/review-skills",
			"team/review-skills/review-pr",
		) || !slices.Equal(old.OnlyProjects, after.OnlyProjects) {
		t.Fatal(after, err)
	}
}

func TestCustomiseFirstRun(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".claude/projects/garden/memory/topic.md", "Use local fixtures")
	fixture(t, home, ".codex/config.toml", "")
	s.complete(s.model.Init())
	s.press('g')
	s.show("c Customise")
	s.press('j')
	s.complete(s.press('c'))
	s.show("Only projects")
	s.complete(s.press(tea.KeyEnter))
	s.show("Personal notes")
	s.press(' ')
	s.press(tea.KeyEnter)
	s.show("Pending")
	s.press(tea.KeyEsc)
	s.show("Review sharing")
	s.press(tea.KeyEsc)
	s.show("Welcome to Cairn")
	s.press('g')
	s.press(tea.KeyDown)
	s.show("Only projects @personal")
	s.complete(s.press(tea.KeyEnter))
	s.show("Claude Code · All synced notes · 1 selected")
	s.show("Codex · Only projects @personal · 0 selected · 1 filtered out")
	s.show("1 eligible memory")
	s.press(tea.KeyEsc)
	s.complete(s.press('c'))
	s.show("@personal")
	s.press(tea.KeyEsc)
	for _, name := range []string{".cairn", ".local/state/cairn", ".codex/hooks.json", ".claude/settings.json"} {
		if _, err := os.Stat(filepath.Join(home, name)); !os.IsNotExist(err) {
			t.Fatal("changed before consent", name, err)
		}
	}
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("Sync configured")
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press(tea.KeyEnter))
	s.show("Ready for Claude Code")
	s.show("Codex · Withheld · Project excluded")
	s.show("Agents → Codex → Memory filters")
}

func TestCustomiseNewProvider(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".claude/projects/garden/memory/topic.md", "Use local fixtures")
	s.complete(s.model.Init())
	s.press('g')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press('g')
	s.press(' ')
	s.press('j')
	s.press(' ')
	s.complete(s.press('c'))
	s.complete(s.press(tea.KeyEnter))
	s.show("Personal notes")
	s.press(' ')
	s.press(tea.KeyEnter)
	s.press(tea.KeyEsc)
	s.show("[ ] To Claude Code")
	s.show("[✓] To Codex")
	s.complete(s.press(tea.KeyEnter))
	s.show("Change memory sync?")
	s.show("Stop delivery to Claude Code")
	s.show("Codex · Only projects @personal")
	s.complete(s.press('y'))
	s.show("Sync updated")
	prefs, err := config.ReadSettings("")
	if err != nil || !slices.Equal(cli.SyncProviders(prefs), []string{"codex"}) {
		t.Fatal("unexpected recipients", err)
	}
	filter, err := cli.ProviderFilters(prefs, "codex")
	if err != nil || !slices.Equal(filter.OnlyProjects, []string{"@personal"}) {
		t.Fatal(filter, err)
	}
}

func TestCustomiseEntries(t *testing.T) {
	s, home := firstSession(t)
	fixture(
		t,
		home,
		".claude/projects/garden/memory/topic.md",
		"---\ndescription: Review changes\n---\nUse local fixtures",
	)
	fixture(t, home, ".codex/config.toml", "")
	s.complete(s.model.Init())
	s.press('g')
	s.press('j')
	s.complete(s.press('c'))
	s.press('j')
	s.complete(s.press(tea.KeyEnter))
	s.show("[ ] Claude Code")
	s.press(' ')
	s.press(tea.KeyEnter)
	s.press('j')
	s.press('j')
	s.press('j')
	s.press('j')
	s.complete(s.press(tea.KeyEnter))
	s.show("[ ] Review changes")
	s.press(' ')
	s.press(tea.KeyEnter)
	s.press(tea.KeyEsc)
	s.complete(s.press(tea.KeyEnter))
	s.show("Codex · Exclude entries")
	s.complete(s.press('y'))
	s.show("Sync configured")
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press(tea.KeyEnter))
	s.show("Codex · Withheld · Memory excluded")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.press('g')
	s.show("On · Exclude entries")
	s.press('j')
	s.press(' ')
	s.show("Disconnect")
	s.complete(s.press(tea.KeyEnter))
	s.show("Stop delivery to Codex")
	s.complete(s.press('y'))
	s.press('g')
	s.press('j')
	s.press(' ')
	s.show("Connect · Exclude entries")
}
