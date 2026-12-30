package tui_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/sqlite"
	"github.com/craigh33/cairn/internal/tui"
)

func TestOpenProviderNotes(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "one.md", "Personal example from Claude")
	fixture(t, home, "two.md", "Mentions claude but belongs to Codex")
	fixture(t, home, ".claude/projects/elsewhere/memory/a.md", "Different scope")
	s.startDiscovery()
	s.show("Configuration")
	s.reviewFile(filepath.Join(home, "one.md"))
	s.complete(s.press('y'))
	s.complete(s.press('i'))
	s.press('j')
	s.reviewFile(filepath.Join(home, "two.md"))
	s.complete(s.press('y'))
	s.complete(s.press('i'))
	s.show("1 private note in this scope")
	s.press('j')
	s.show("1 private note in this scope")
	s.press('k')
	s.show("Not scanned")
	if strings.Contains(s.model.View().Content, "Personal example") {
		t.Fatal("provider detection exposed note text")
	}
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.show("Claude Code · Not scanned")
	s.show("n Notes")
	s.complete(s.press('n'))
	s.model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	s.show("Memories · Claude Code")
	s.show("Personal example")
	for _, other := range []string{"Mentions claude", "Different scope"} {
		if strings.Contains(s.model.View().Content, other) {
			t.Fatalf("unrelated note visible: %s", other)
		}
	}
	s.press(tea.KeyEsc)
	s.show("Import files")
	s.press(tea.KeyEsc)
	s.show("All projects and personal")
	s.show("Different scope")
	s.show("Mentions claude")
}

func TestProviderCountsChangeScope(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "one.md", "Personal decision")
	s.startDiscovery()
	s.addFile("one.md")
	s.press('n')
	s.show("b Review imports")
	s.press('b')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	s.show("1 private note in this scope")
	s.complete(s.press('n'))
	s.show("Personal decision")
	s.press(tea.KeyEsc)
	s.show("Import files")
	s.press(tea.KeyEsc)
	s.complete(s.press('i'))
	s.press('p')
	s.model.Update(tea.PasteMsg{Content: "demo"})
	s.press(tea.KeyEnter)
	s.press(tea.KeyEnter)
	s.complete(s.press('y'))
	s.show("Configuration")
	s.press('n')
	s.show("No saved notes here")
}

func TestProviderCountsUnavailable(t *testing.T) {
	s, _ := fresh(t)
	offline := false
	s.model = tui.New(t.Context(), "test", func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
		if offline {
			if !cfg.ReadOnly {
				t.Error("expected a read-only connection")
			}
			return nil, errors.New("sensitive store detail")
		}
		return sqlite.Open(ctx, cfg.Database)
	})
	s.complete(s.model.Init())
	offline = true
	s.complete(s.press('i'))
	s.show("Private store unavailable")
	if strings.Contains(s.model.View().Content, "sensitive") {
		t.Fatal("database details exposed")
	}
	s.press('s')
	s.show("Scan configuration files?")
	s.press(tea.KeyEsc)
	offline = false
	s.complete(s.press('r'))
	s.show("Configuration")
}

func TestProviderNotesKeepScopeAfterChanges(t *testing.T) {
	catalogue, err := filepath.Abs("../repository/modules/testdata/catalogue")
	if err != nil {
		t.Fatal(err)
	}
	s, home := fresh(t)
	if err = os.CopyFS(filepath.Join(home, "team"), os.DirFS(catalogue)); err != nil {
		t.Fatal(err)
	}
	s.complete(s.model.Init())
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: "~/team"})
	s.complete(s.press(tea.KeyEnter))
	s.press(' ')
	s.press(tea.KeyPgDown)
	s.press(tea.KeyUp)
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("Module team/onboarding")
	s.press(tea.KeyEsc)

	fixture(t, home, "one.md", "Personal example")
	fixture(t, home, ".claude/projects/elsewhere/memory/a.md", "Different scope")
	s.startDiscovery()
	s.reviewFile(filepath.Join(home, "one.md"))
	s.complete(s.press('y'))
	s.complete(s.press('i'))
	s.complete(s.press('n'))
	checkScope := func() {
		t.Helper()
		s.show("Memories · Claude Code")
		for _, other := range []string{"Different scope", "Module team/onboarding"} {
			if strings.Contains(s.model.View().Content, other) {
				t.Errorf("provider filter included %q", other)
			}
		}
	}
	checkScope()
	s.press('a')
	s.show("Open Local → Memories")
	s.press('e')
	s.model.Update(tea.PasteMsg{Content: "changed"})
	s.press('\x13')
	s.complete(s.press('y'))
	s.show("changed")
	checkScope()
	s.press('s')
	s.complete(s.press(tea.KeyEnter))
	s.show("Copy private memory")
	s.complete(s.press('y'))
	s.show("Saved to")
	checkScope()
	s.press('d')
	s.complete(s.press('y'))
	s.show("No saved notes here")
	checkScope()
}
