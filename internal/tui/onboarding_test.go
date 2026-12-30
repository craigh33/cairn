package tui_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/sqlite"
)

func TestFirstChoice(t *testing.T) {
	t.Run("reset", func(t *testing.T) {
		s, home := firstSession(t)
		fixture(t, home, ".local/state/cairn/recall/garden.txt", "previous approval")
		fixture(t, home, ".claude/projects/demo/memory/topic.md", "Private topic")
		s.complete(s.model.Init())
		s.show("[✓] claude")
		s.complete(s.press('p'))
		s.complete(s.model.Init())
		s.show("Overview")
		prefs, err := config.ReadSettings("")
		if err != nil || len(prefs.Enabled()) != 0 || !prefs.Portable.ImportsClaudeTopics() {
			t.Fatal("private import changed project access", err)
		}
		s.press('/')
		s.complete(s.press(tea.KeyEnter))
		s.show("Private topic")
	})
	s, home := firstSession(t)
	fixture(t, home, ".cairn/settings.toml", "version = 1\nclaude_topics = false\n")
	fixture(t, home, ".claude/projects/demo/memory/topic.md", "Excluded topic")
	s.complete(s.model.Init())
	s.show("[✓] claude")
	s.show("[ ] Import Claude topics")
	s.complete(s.press('p'))
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("No notes")
}

func TestInitialSync(t *testing.T) {
	s, home := firstSession(t)
	const topic = ".claude/projects/demo/memory/topic.md"
	fixture(t, home, topic, "Choose native plants")
	fixture(t, home, ".codex/config.toml", "")
	s.complete(s.model.Init())
	s.model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	s.show("All projects · Current and future notes")
	s.press(' ')
	s.show("Import off · Space on last row to keep importing Claude topics")
	s.show("Off · Space to import")
	for range 4 {
		s.press('j')
	}
	s.press(' ')
	s.press('j')
	s.show("› [ ] Import Claude topics")
	s.press(' ')
	s.press('c')
	s.show("[✓] Import Claude topics")
	s.show("[ ] claude")
	s.complete(s.press(tea.KeyEnter))
	s.show("Sync to codex, antigravity")
	s.show("1 eligible")
	s.press(tea.KeyEsc)
	s.show("[✓] Import Claude topics")
	s.complete(s.press(tea.KeyEnter))
	fixture(t, home, topic, "Choose native flowers")
	s.complete(s.press('y'))
	s.show("sources changed")
	for _, name := range []string{".cairn", ".codex/hooks.json", ".claude/settings.json"} {
		if _, err := os.Stat(filepath.Join(home, name)); !os.IsNotExist(err) {
			t.Fatal("wrote before fresh approval", name, err)
		}
	}
	s.press(tea.KeyEsc)
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("Sync configured")
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("Choose native flowers")
	s.show("Source claude")
	s.show("Ready for codex, antigravity")
	s.press(tea.KeyEsc)
	s.press('g')
	s.show("[✓] Import Claude topics")
	s.show("[ ] claude")
	s.press('x')
	s.complete(s.press(tea.KeyEnter))
	s.show("Stop delivery and new copies?")
	s.show("Import Claude Code project topics.")
	s.complete(s.press('y'))
	s.show("Startup delivery off · Claude topics import privately on refresh")
	prefs, err := config.ReadSettings("")
	if err != nil || slices.Contains(prefs.Enabled(), "claude") || !prefs.Portable.ImportsClaudeTopics() ||
		len(cli.SyncProviders(prefs)) != 0 {
		t.Fatal("lost private import when stopping delivery", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude/settings.json")); !os.IsNotExist(err) {
		t.Fatal("unexpected Claude hook", err)
	}
}

func TestInitialSyncReceiveOnly(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".claude/projects/demo/memory/topic.md", "Excluded topic")
	s.complete(s.model.Init())
	s.show("[✓] claude")
	for range 5 {
		s.press('j')
	}
	s.press(' ')
	s.show("[ ] Import Claude topics")
	s.complete(s.press(tea.KeyEnter))
	s.show("Claude topic import off")
	s.complete(s.press('y'))
	s.show("Sync configured")
	prefs, err := config.ReadSettings("")
	if err != nil || !slices.Contains(prefs.Enabled(), "claude") || prefs.Portable.ImportsClaudeTopics() ||
		!slices.Contains(cli.SyncProviders(prefs), "claude") {
		t.Fatal("topic selection changed the agent", err)
	}
	s.complete(s.model.Init())
	s.press('g')
	s.show("[✓] claude")
	s.show("[ ] Import Claude topics")
}

func TestStartSyncPrivate(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".codex/config.toml", "")
	s.complete(s.model.Init())
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyRight)
	s.press(tea.KeyRight)
	s.show("› Private")
	setup := s.press(tea.KeyEnter)
	s.show("› Private")
	s.complete(setup)
	s.show("Private only")
	prefs, err := config.ReadSettings("")
	if err != nil || cli.ProviderSyncEnabled(prefs) {
		t.Fatal("private setup enabled sync", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".codex/hooks.json")); !os.IsNotExist(err) {
		t.Fatal("unexpected Codex hook", err)
	}
}

func TestStartSync(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".cairn/cairn.json", `{"version":1,"entries":[]}`)
	fixture(t, home, ".claude/projects/demo/memory/topic.md", "Private decision")
	s.complete(s.model.Init())
	s.show("[✓] Import Claude topics")
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyRight)
	s.press(tea.KeyRight)
	s.show("› Private")
	var diagnostics strings.Builder
	cmd := cli.Command(
		"test",
		io.Discard,
		&diagnostics,
		func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
			if cfg.ReadOnly {
				return sqlite.Preview(ctx, cfg.Database)
			}
			return sqlite.Open(ctx, cfg.Database)
		},
		nil,
	)
	cmd.SetArgs([]string{"sync", "--to", "local", "--apply"})
	if err := cmd.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err, diagnostics.String())
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("sync settings changed")
	s.show("› Private")
	s.press(tea.KeyLeft)
	s.show("› Apply")
	if _, err := os.Stat(filepath.Join(home, ".cairn", "projects")); !os.IsNotExist(err) {
		t.Fatal("published private import", err)
	}
	s.complete(s.model.Init())
	s.show("All memories")
	s.press('g')
	s.complete(s.press(tea.KeyEnter))
	s.show("Stop delivery and new copies?")
	s.complete(s.press('y'))
	s.show("Automatic copies off")
	s.complete(s.model.Init())
	s.show("All memories")
}

func TestAutoChooseBeforeSync(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".claude/projects/demo/memory/topic.md", "Excluded topic")
	fixture(t, home, ".claude/CLAUDE.md", "Excluded guidance")
	fixture(t, home, ".codex/AGENTS.md", "Use fixtures")
	s.complete(s.model.Init())
	s.show("[✓] claude")
	s.show("[✓] codex")
	s.show("[ ] cursor")
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.press(' ')
	s.show("Import off · Space on last row")
	s.press(tea.KeyRight)
	s.show("[ ] claude")
	s.complete(s.press(tea.KeyEnter))
	s.show("Enable automatic")
	s.show("Claude topic import off")
	s.model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	s.press(tea.KeyEsc)
	s.show("Choose providers")
	if s.press(tea.KeyEsc) == nil {
		t.Fatal("cannot quit setup")
	}
	for _, name := range []string{".cairn", ".local/state/cairn"} {
		if _, err := os.Stat(filepath.Join(home, name)); !os.IsNotExist(err) {
			t.Fatal("wrote before confirmation", name, err)
		}
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("Enable automatic")
	s.complete(s.press('p'))
	s.show("Overview")
	s.show("1 file")
	s.complete(s.press('a'))
	s.show("Adopt configuration")
	s.show("1 selected")
	s.show("codex")
	prefs, err := config.ReadSettings("")
	if err != nil || !slices.Equal(prefs.Enabled(), []string{"codex"}) {
		t.Fatal("provider choices", err)
	}
	s.press(tea.KeyEsc)
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("No notes")
	s.press(tea.KeyEsc)
	s.complete(s.model.Init())
	s.show("Overview")
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("No notes")
}

func TestAutoSetupReview(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".claude/projects/demo/memory/topic.md", "Private topic")
	fixture(t, home, ".claude/CLAUDE.md", "Personal guidance")
	fixture(t, home, "demo/.git", "gitdir: example")
	fixture(t, home, "demo/.codex/config.toml", "")
	fixture(t, home, "demo/AGENTS.md", "Shared guidance")
	t.Chdir(filepath.Join(home, "demo"))
	s.complete(s.model.Init())
	s.show("[✓] codex")
	s.show("[ ] cursor")
	s.complete(s.press(tea.KeyEnter))
	s.show("Enable automatic")
	s.complete(s.press('p'))
	s.show("1 new")
	s.show("2 files")
	s.complete(s.press('a'))
	s.show("2 selected")
	s.press('n')
	s.show("1 topic")
	s.press(tea.KeyEsc)
	s.press(' ')
	s.show("1 selected")
	s.complete(s.press('r'))
	s.show("Adopt into .cairn?")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.complete(s.press('a'))
	s.show("2 selected")
	s.complete(s.press('r'))
	s.complete(s.press('y'))
	s.show("2 adopted")
	data, err := os.ReadFile(filepath.Join(home, ".cairn", "cairn.json"))
	if err != nil || strings.Count(string(data), "cairn.managed") != 2 || strings.Contains(string(data), home) {
		t.Fatal("unexpected library", err)
	}
	data, err = os.ReadFile(filepath.Join(home, "demo", "AGENTS.md"))
	if err != nil || string(data) != "Shared guidance" {
		t.Fatal("changed original", err)
	}
	s.complete(s.model.Init())
	s.show("1 unchanged")
	s.complete(s.press('a'))
	s.show("No new configuration")
}

func TestAutoCompactImport(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".codex/AGENTS.md", "Use fixtures")
	fixture(t, home, "review.md", "Personal excerpt")
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 16})
	s.complete(s.model.Init())
	s.show("Enter Review")
	s.complete(s.press(tea.KeyEnter))
	s.show("Enable automatic")
	s.complete(s.press('p'))
	s.show("1 file")
	s.complete(s.press('a'))
	s.show("s Skills only  r Review")
	s.press('s')
	s.show("No skills found")
	s.press(tea.KeyEsc)
	s.complete(s.press('i'))
	s.press('f')
	s.model.Update(tea.PasteMsg{Content: "~/review.md"})
	s.complete(s.press(tea.KeyEnter))
	s.show("Inactive [ ] review.md")
	s.show("Enter View  Space Pick  Esc")
	s.press(tea.KeyEnter)
	s.show("personal/notes/review.md")
	s.press(tea.KeyEsc)
	s.press(' ')
	s.complete(s.press('r'))
	s.show("Save private memories?")
	s.press(tea.KeyEsc)
	s.show("Inactive [✓] review.md")
}

func TestSearchAfterDiscovery(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".claude/projects/demo/memory/topic.md", "A private decision")
	fixture(t, home, ".claude/CLAUDE.md", "Separate guidance")
	fixture(t, home, ".claude/projects/demo/memory/other.md", "Other topic")
	fixture(t, home, ".claude/skills/demo/SKILL.md", "---\nname: demo\ndescription: Check docs\n---\nReview.")
	s.complete(s.model.Init())
	s.complete(s.press(tea.KeyEnter))
	s.show("Enable automatic")
	s.complete(s.press('p'))
	s.show("2 new")
	s.show("1 skill")
	if strings.Contains(s.model.View().Content, "private decision") {
		t.Fatal("private note visible on launch")
	}
	s.press('/')
	s.model.Update(tea.PasteMsg{Content: "decision"})
	s.complete(s.press(tea.KeyEnter))
	s.show("A private decision")
	if strings.Contains(s.model.View().Content, "Other topic") {
		t.Fatal("search ignored")
	}
	s.press('s')
	s.show("› .cairn")
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 16})
	s.show("Portable memory")
	s.show("g Sync  e Instructions")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.complete(s.press('a'))
	s.show("2 selected")
	s.press('s')
	s.show("1 skill selected")
	s.complete(s.press('r'))
	s.complete(s.press('y'))
	data, err := os.ReadFile(filepath.Join(home, ".cairn", "cairn.json"))
	if err != nil || !strings.Contains(string(data), "demo") || strings.Contains(string(data), "CLAUDE.md") ||
		strings.Contains(string(data), "auto-memory") {
		t.Fatal("skills only should leave guidance and memories out of the checkout", err)
	}
}

func TestConnectAfterStartingWithoutProviders(t *testing.T) {
	s, home := firstSession(t)
	s.complete(s.model.Init())
	s.complete(s.press(tea.KeyEnter))
	fixture(t, home, ".claude/projects/demo/memory/topic.md", "Connected note")
	s.complete(s.model.Init())
	s.show("Connect agents")
	s.press('i')
	s.show("Markdown file")
	s.press(tea.KeyEsc)
	s.press('a')
	s.show("[ ] claude")
	s.press(' ')
	s.press('\x13')
	s.complete(s.press('y'))
	s.show("1 new")
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("Connected note")
}
