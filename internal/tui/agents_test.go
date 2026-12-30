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

func TestOpenAgents(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".claude/projects/garden/memory/topic.md", "Use a local fixture")
	fixture(t, home, ".codex/config.toml", "")
	fixture(t, home, ".codex/memories/MEMORY.md", "Generated note")
	s.complete(s.model.Init())
	s.press('g')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	for range 3 {
		s.press(tea.KeyDown)
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("Agents · All modules and projects")
	s.show("1 available · 0 sent")
	s.show("r Refresh delivery")
	s.show("Manage sharing")
	s.show("Stop sharing")
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("Codex · Connected")
	s.show("Memories for Codex")
	s.press(tea.KeyEnter)
	s.show("Use a local fixture")
	s.show("Ready · start a new session")
	s.press(tea.KeyEnter)
	s.show("Source Claude Code")
	s.show("Ready for")
	s.show("start a new session")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	for range 3 {
		s.press(tea.KeyDown)
	}
	s.press(tea.KeyEnter)
	s.show("No memories imported from Codex")
	s.show("Generated Codex memories are not imported automatically")
	s.press(tea.KeyEnter)
	s.show("$cairn remember")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.show("› Memories from Codex")
	s.press(tea.KeyEsc)
	s.show("› Codex")
	s.press(tea.KeyUp)
	s.press(tea.KeyEnter)
	s.show("Claude Code · Connected")
	s.show("File scan")
	for range 3 {
		s.press(tea.KeyDown)
	}
	s.press(tea.KeyEnter)
	s.show("Use a local fixture")
}

func TestAgentRows(t *testing.T) {
	s, home := firstSession(t)
	fixture(t, home, ".claude/projects/garden/memory/topic.md", "Use local fixtures")
	s.complete(s.model.Init())
	s.press('g')
	s.press('p')
	s.show("Import privately?")
	s.complete(s.press('y'))
	s.complete(s.model.Init())
	s.show("g Sharing")
	for range 3 {
		s.press(tea.KeyDown)
	}
	s.complete(s.press(tea.KeyEnter))
	for range len(config.Providers()) + 1 {
		s.press(tea.KeyDown)
	}
	s.show("› Manage sharing")
	s.press(tea.KeyEnter)
	s.show("[✓] Import Claude Code topics")
	s.press(tea.KeyDown)
	s.press(' ')
	s.complete(s.press(tea.KeyEnter))
	s.show("Sync to Codex")
	s.show("1 eligible")
	s.complete(s.press('y'))
	s.complete(s.model.Init())
	for range 3 {
		s.press(tea.KeyDown)
	}
	s.complete(s.press(tea.KeyEnter))
	for range len(config.Providers()) + 2 {
		s.press(tea.KeyDown)
	}
	s.show("› Stop sharing")
	s.complete(s.press(tea.KeyEnter))
	s.show("Stop delivery to Codex")
	s.show("Import Claude Code project topics.")
	s.press(tea.KeyEnter)
	s.show("› Stop sharing")
	prefs, err := config.ReadSettings("")
	if err != nil || len(cli.SyncProviders(prefs)) != 1 {
		t.Fatal("cancel changed sharing", err)
	}
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyRight)
	s.complete(s.press(tea.KeyEnter))
	s.show("Startup delivery off · Claude Code topics import privately")
	s.complete(s.model.Init())
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("Use local fixtures")
	s.show("Private + .cairn")
	prefs, err = config.ReadSettings("")
	if err != nil || len(cli.SyncProviders(prefs)) != 0 || !prefs.Portable.ImportsClaudeTopics() {
		t.Fatal("wrong access after stopping delivery", err)
	}
}

func TestAgentMenu(t *testing.T) {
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
	s.show("Codex · Connected")
	for range 4 {
		s.press(tea.KeyDown)
	}
	s.press(tea.KeyEnter)
	s.show("› [✓] To Codex")
	s.complete(s.press(tea.KeyEsc))
	s.show("› Change access")
	s.press(tea.KeyDown)
	s.complete(s.press(tea.KeyEnter))
	s.show("› Only projects")
	s.complete(s.press(tea.KeyEsc))
	s.press(tea.KeyDown)
	s.complete(s.press(tea.KeyEnter))
	s.show("› Optional Cairn command")
	s.complete(s.press(tea.KeyEnter))
	s.show("Enable the Cairn command?")
	s.press(tea.KeyEsc)
	s.complete(s.press(tea.KeyEsc))
	s.show("› Optional Cairn command")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	if enabled, write := cli.CommandSkillStatus(prefs, "codex"); enabled || write {
		t.Fatal("opening or cancelling review enabled a command")
	}
}

func TestAgentMenuConnect(t *testing.T) {
	s, _ := fresh(t)
	s.complete(s.model.Init())
	for range 3 {
		s.press(tea.KeyDown)
	}
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("Codex · Disconnected")
	for range 4 {
		s.press(tea.KeyDown)
	}
	s.show("› Connect Codex")
	s.press(tea.KeyEnter)
	s.show("[ ] To Claude Code")
	s.show("› [✓] To Codex")
	s.show("[ ] To Antigravity")
	s.complete(s.press(tea.KeyEsc))
	s.show("› Connect Codex")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	if cli.ProviderSyncEnabled(prefs) {
		t.Fatal("preview changed startup access")
	}
}

func TestRefreshAgent(t *testing.T) {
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
	s.show("1 available")
	for range 5 {
		s.press(tea.KeyDown)
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("› Only projects")
	s.press('e')
	s.model.Update(tea.PasteMsg{Content: "@personal"})
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.complete(s.press(tea.KeyEsc))
	s.show("› Memory filters")
	s.show("0 available")
	for range 4 {
		s.press(tea.KeyUp)
	}
	s.press(tea.KeyEnter)
	s.show("Local first")
	s.show("Project excluded")
	s.press(tea.KeyEnter)
	s.show("Codex · Project excluded")
	s.show("Agents → Codex → Memory filters")
}

func TestRefreshAgentSharing(t *testing.T) {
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
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	topics := false
	plan, err := cli.PrepareConnections(t.Context(), prefs, nil, []string{"claude"}, &topics)
	if err != nil {
		t.Fatal(err)
	}
	if err = plan.Apply(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	current, err := cli.ProviderFilters(prefs, "claude")
	if err != nil {
		t.Fatal(err)
	}
	filter := service.DeliveryFilter{OnlyProjects: []string{"garden"}}
	if err = current.Apply(t.Context(), prefs, nil, filter); err != nil {
		t.Fatal(err)
	}
	s.complete(s.press('r'))
	s.press(tea.KeyEnter)
	s.show("Only projects garden")
	s.press(tea.KeyEsc)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("Codex · Disconnected")
	s.press(tea.KeyEsc)
	for range len(config.Providers()) {
		s.press(tea.KeyDown)
	}
	s.show("› Manage sharing")
	s.press(tea.KeyEnter)
	s.show("[ ] To Codex")
	s.show("[ ] Import Claude Code topics")
	s.show("Only projects garden")
	for range slices.Index(config.Providers(), "cursor") {
		s.press(tea.KeyDown)
	}
	s.press(' ')
	s.complete(s.press(tea.KeyEnter))
	s.show("Sync to Claude Code, Cursor")
	s.complete(s.press('y'))
	if got := cli.SyncProviders(prefs); !slices.Equal(got, []string{"claude", "cursor"}) {
		t.Fatal(got)
	}
}

func TestAgentMenuOfflineCommand(t *testing.T) {
	t.Run("verified", func(t *testing.T) { checkOfflineCommand(t, false) })
	t.Run("edited", func(t *testing.T) { checkOfflineCommand(t, true) })
}

func checkOfflineCommand(t *testing.T, edited bool) {
	t.Helper()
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
	for range 6 {
		s.press(tea.KeyDown)
	}
	s.show("› Optional Cairn command")
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.show("Command configured")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	db := prefs.Config.Database
	if err = os.Rename(db, db+".away"); err != nil {
		t.Fatal(err)
	}
	s.complete(s.press(tea.KeyEsc))
	s.show("Codex · Disconnected")
	s.press(tea.KeyPgDown)
	if edited {
		fixture(t, home, ".codex/skills/cairn/SKILL.md", "Local edit")
		s.show("› Remove command files")
		s.complete(s.press(tea.KeyEnter))
		s.show("Keep these files and review manually")
		s.complete(s.press('y'))
		s.show("command access revoked")
		s.press(tea.KeyPgDown)
		view := s.model.View().Content
		if strings.Contains(view, "Disable saved command") || strings.Contains(view, "Remove command files") {
			t.Fatal("revoked command actions still visible", view)
		}
		return
	}
	s.press(tea.KeyUp)
	s.show("› Disable saved command")
	s.press(tea.KeyEnter)
	s.show("Disable the Cairn command?")
	s.complete(s.press('y'))
	s.press(tea.KeyPgDown)
	s.show("› Remove command files")
	s.complete(s.press(tea.KeyEnter))
	s.show("Remove these verified files")
	s.complete(s.press('y'))
	s.show("Command removed")
	if _, err = os.Stat(filepath.Join(home, ".codex/skills/cairn")); !os.IsNotExist(err) {
		t.Fatal("managed command remains", err)
	}
}
