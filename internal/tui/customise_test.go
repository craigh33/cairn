package tui_test

import (
	"os"
	"path/filepath"
	"slices"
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
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("Sync configured")
	s.press('g')
	s.press('j')
	s.complete(s.press('c'))
	s.show("Customise sync · codex")
	s.press('e')
	s.model.Update(tea.PasteMsg{Content: "@personal"})
	s.complete(s.press(tea.KeyEnter))
	s.show("Change delivery to codex?")
	s.complete(s.press('y'))
	s.show("Saved · codex")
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
	for range 7 {
		s.press('j')
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("Enable the Cairn command?")
	s.complete(s.press('y'))
	s.show("Command configured")
	if enabled, write := cli.CommandSkillStatus(prefs, "codex"); !enabled || write {
		t.Fatal("expected read-only command")
	}
}

func TestCustomiseStaleFilters(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".codex/config.toml", "")
	s.complete(s.model.Init())
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press('g')
	s.press('j')
	s.complete(s.press('c'))
	s.press('e')
	s.model.Update(tea.PasteMsg{Content: "@personal"})
	s.complete(s.press(tea.KeyEnter))
	s.show("Change delivery to codex?")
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

func TestCustomiseFirstRun(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".claude/projects/garden/memory/topic.md", "Use local fixtures")
	fixture(t, home, ".codex/config.toml", "")
	s.complete(s.model.Init())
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
	s.show("Choose providers")
	s.complete(s.press(tea.KeyEnter))
	s.show("claude · All synced notes · 1 selected")
	s.show("codex · Only projects @personal · 0 selected · 1 filtered out")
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
	s.show("Ready for claude")
	s.show("codex · Withheld")
}

func TestCustomiseNewProvider(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".claude/projects/garden/memory/topic.md", "Use local fixtures")
	s.complete(s.model.Init())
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
	s.show("[ ] claude")
	s.show("[✓] codex")
	s.complete(s.press(tea.KeyEnter))
	s.show("Change memory sync?")
	s.show("Stop delivery to claude")
	s.show("codex · Only projects @personal")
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
	s.press('j')
	s.complete(s.press('c'))
	s.press('j')
	s.complete(s.press(tea.KeyEnter))
	s.show("[ ] claude")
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
	s.show("codex · Exclude entries")
	s.complete(s.press('y'))
	s.show("Sync configured")
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press(tea.KeyEnter))
	s.show("codex · Withheld")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.press('g')
	s.show("On · Exclude entries")
	s.press('j')
	s.press(' ')
	s.show("Disconnect")
	s.complete(s.press(tea.KeyEnter))
	s.show("Stop delivery to codex")
	s.complete(s.press('y'))
	s.press('g')
	s.press('j')
	s.press(' ')
	s.show("Connect · Exclude entries")
}
