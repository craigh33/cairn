package tui_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/sqlite"
	"github.com/craigh33/cairn/internal/tui"
)

func TestModuleMenu(t *testing.T) {
	catalogue, err := filepath.Abs("../repository/modules/testdata/catalogue")
	if err != nil {
		t.Fatal(err)
	}
	s, home := fresh(t)
	dir := filepath.Join(home, "team")
	if err = os.CopyFS(dir, os.DirFS(catalogue)); err != nil {
		t.Fatal(err)
	}
	s.complete(s.model.Init())
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: dir})
	s.complete(s.press(tea.KeyEnter))
	s.press(' ')
	s.press(tea.KeyDown)
	s.press(' ')
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("team/onboarding")
	s.complete(s.press(tea.KeyEnter))
	s.show("Use a local database for onboarding.")
	if strings.Contains(s.model.View().Content, "Add columns before removing old ones.") {
		t.Fatal("showed the other module's memories")
	}
	s.complete(s.press('d'))
	s.show("exclude team/onboarding/decision")
	s.complete(s.press('y'))
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.show("› Excluded entries")
	s.press(tea.KeyEnter)
	s.show("Excluded entries · team/onboarding")
	s.show("› Include · decision")
	s.complete(s.press(tea.KeyEnter))
	s.show("include team/onboarding/decision")
	s.show("Use a local database for onboarding.")
	s.press(tea.KeyEsc)
	s.show("› Include · decision")
	s.press(tea.KeyEsc)
	s.show("› Excluded entries")
	s.press(tea.KeyEnter)
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	if strings.Contains(s.model.View().Content, "Excluded entries") {
		t.Fatal("still listed the restored memory as excluded")
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("Use a local database for onboarding.")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.show("› onboarding")
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("team/go-standards")
	s.press(tea.KeyDown)
	s.complete(s.press(tea.KeyEnter))
	s.show("Review skills from source")
	s.complete(s.press(tea.KeyEnter))
	s.show("Update module and skills?")
	s.show("check-migrations")
	s.complete(s.press('y'))
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.press(tea.KeyDown)
	s.complete(s.press(tea.KeyEnter))
	s.show("check-migrations")
	s.press(tea.KeyEnter)
	s.show("Verified installations")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.show("› Skills")
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("Sharing · team/go-standards")
	s.press(' ')
	for range config.Providers() {
		s.press(tea.KeyDown)
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("Skill installation is on")
	s.press(tea.KeyEsc)
	s.show("[✓] Claude Code")
	s.press(tea.KeyEsc)
	s.show("› Sharing")
	s.press(tea.KeyEnter)
	s.show("[ ] Claude Code")
	s.press(tea.KeyEsc)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("Current revision")
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.show("› Review each memory revision")
	s.complete(s.press(tea.KeyEnter))
	s.show("Review each new memory revision")
	s.press(tea.KeyEsc)
	s.press(tea.KeyDown)
	s.show("› Disable module")
	if cmd := s.press(' '); cmd != nil {
		t.Fatal("Space disabled module")
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("disable team/go-standards")
	s.complete(s.press('y'))
	s.show("disabled")
}

func TestSharingRows(t *testing.T) {
	catalogue, err := filepath.Abs("../repository/modules/testdata/catalogue")
	if err != nil {
		t.Fatal(err)
	}
	s, home := firstSession(t)
	if err = os.CopyFS(filepath.Join(home, "team"), os.DirFS(catalogue)); err != nil {
		t.Fatal(err)
	}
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
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: "~/team"})
	s.complete(s.press(tea.KeyEnter))
	s.press(' ')
	s.press('t')
	s.show("Private")
	s.show("Memory delivery paused")
	s.press(tea.KeyPgDown)
	s.press(tea.KeyUp)
	s.show("› Use connected agents")
	s.press(tea.KeyEnter)
	s.show("[✓] Claude Code")
	s.show("[ ] Codex")
	s.show("[ ] Cursor")
	s.press(tea.KeyEsc)
	s.show("Private · skills off")
	s.press('t')
	s.press(tea.KeyPgDown)
	s.press(tea.KeyUp)
	s.press(tea.KeyEnter)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("Claude Code · skills off")
	s.press(tea.KeyDown)
	s.press(' ')
	s.show("Private · skills off")
}

func TestModuleSharingOffline(t *testing.T) {
	catalogue, err := filepath.Abs("../repository/modules/testdata/catalogue")
	if err != nil {
		t.Fatal(err)
	}
	s, home := fresh(t)
	dir := filepath.Join(home, "team")
	if err = os.CopyFS(dir, os.DirFS(catalogue)); err != nil {
		t.Fatal(err)
	}
	s.complete(s.model.Init())
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	open := func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
		if cfg.ReadOnly {
			return sqlite.Preview(ctx, cfg.Database)
		}
		return sqlite.Open(ctx, cfg.Database)
	}
	recipients := []string{"claude", "codex", "cursor"}
	sync, err := cli.PrepareProviderSync(t.Context(), prefs, open, recipients)
	if err != nil {
		t.Fatal(err)
	}
	if err = sync.Apply(t.Context(), open); err != nil {
		t.Fatal(err)
	}
	plan, err := cli.PrepareSource(t.Context(), prefs, open, cli.SourceOptions{
		Repo: dir, Modules: []string{"go-standards"}, Providers: recipients, Skills: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = plan.Apply(t.Context(), open); err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(dir, dir+"-offline"); err != nil {
		t.Fatal(err)
	}
	fixture(t, home, ".claude/skills/check-migrations/local.md", "My edit")
	s.model = tui.New(t.Context(), "test", func(context.Context, config.Config) (*repository.Notes, error) {
		return nil, repository.ErrDatabaseUnavailable
	})
	s.complete(s.model.Init())
	s.show("Database offline")
	s.show("1 issue · Enter to review")
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("[✓] Claude Code")
	s.press(' ')
	for range config.Providers() {
		s.press(tea.KeyDown)
	}
	s.complete(s.press(tea.KeyEnter))
	s.show("Keep sharing only with codex")
	s.complete(s.press('y'))
	s.show("Modules updated")
	s.show("Manual cleanup needed")
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.press(tea.KeyDown)
	s.complete(s.press(tea.KeyEnter))
	s.show("Stop including skills")
	s.complete(s.press(tea.KeyEnter))
	s.show("Keep approved memories")
	s.complete(s.press('y'))
	s.show("Modules updated")
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.press(tea.KeyDown)
	s.complete(s.press(tea.KeyEnter))
	s.show("Review skills from source")
	s.press(tea.KeyEsc)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("[ ] Claude Code")
	s.show("[✓] Codex")
}

func TestLocalContents(t *testing.T) {
	s, _ := fresh(t)
	s.complete(s.model.Init())
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.press(tea.KeyEnter)
	s.show("› Memories")
	s.show("Rules & instructions")
	s.press(tea.KeyDown)
	s.complete(s.press(tea.KeyEnter))
	s.show("No saved skills")
	s.press(tea.KeyEsc)
	s.show("› Skills")
	s.press(tea.KeyDown)
	s.complete(s.press(tea.KeyEnter))
	s.show("No saved rules")
	s.press(tea.KeyEsc)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("Agent access · All modules")
	s.press(tea.KeyEsc)
	s.press(tea.KeyDown)
	s.show("› Import files")
	s.complete(s.press(tea.KeyEnter))
	s.show("Claude Code")
	s.press(tea.KeyEsc)
	s.show("› Import files")
}

func TestModuleSkills(t *testing.T) {
	catalogue, err := filepath.Abs("../repository/modules/testdata/catalogue")
	if err != nil {
		t.Fatal(err)
	}
	s, home := firstSession(t)
	fixture(t, home, ".cursor/skills/check-migrations/notes.md", "Local copy")
	dir := filepath.Join(home, "team")
	if err = os.CopyFS(dir, os.DirFS(catalogue)); err != nil {
		t.Fatal(err)
	}
	s.complete(s.model.Init())
	s.press('g')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: dir})
	s.complete(s.press(tea.KeyEnter))
	s.press(tea.KeyDown)
	s.press(' ')
	s.press('s')
	s.press('t')
	for _, tool := range config.Providers() {
		if tool == "cursor" {
			s.press(' ')
			break
		}
		s.press(tea.KeyDown)
	}
	s.press(tea.KeyPgDown)
	s.show("› Done")
	s.press(tea.KeyEnter)
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.complete(s.press(tea.KeyEnter))
	s.show("Name already in use")
	s.complete(s.press('y'))
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.press(tea.KeyDown)
	s.complete(s.press(tea.KeyEnter))
	s.show("Blocked Cursor")
	s.press(tea.KeyEnter)
	s.show("Check for a name collision")
}
