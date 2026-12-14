package tui_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/sqlite"
	"github.com/craigh33/cairn/internal/tui"
)

type session struct {
	t     *testing.T
	model *tui.Model
}

func fresh(t *testing.T) (session, string) {
	t.Helper()
	s, home := firstSession(t)
	fixture(t, home, ".cairn/settings.toml", "version=1\nproviders=['claude','codex','cursor','kiro','antigravity']\n")
	return s, home
}

func firstSession(t *testing.T) (session, string) {
	t.Helper()
	home := t.TempDir()
	t.Chdir(home)
	t.Setenv("HOME", home)
	t.Setenv("PATH", "")
	t.Setenv("USERPROFILE", home)
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	for _, key := range []string{"CAIRN_ROOT", "CAIRN_DRIVER", "CAIRN_DATABASE", "CLAUDE_CONFIG_DIR", "CLAUDE_CODE_PROJECT_DIR_NAME"} {
		t.Setenv(key, "")
	}
	m := tui.New(t.Context(), "test", func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
		return sqlite.Open(ctx, cfg.Database)
	})
	return session{t, m}, home
}

func (s session) show(want string) {
	s.t.Helper()
	screen := ansi.Strip(s.model.View().Content)
	if !strings.Contains(screen, want) {
		s.t.Fatalf("missing %q in %s", want, screen)
	}
}

func (s session) press(key rune) tea.Cmd {
	event := tea.KeyPressMsg{Code: key}
	if key == '\x13' {
		event = tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}
	} else if key >= ' ' && key <= '~' {
		event.Text = string(key)
	}
	_, cmd := s.model.Update(event)
	return cmd
}

func (s session) complete(cmd tea.Cmd) {
	s.t.Helper()
	if cmd == nil {
		s.t.Fatal("expected a pending operation")
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		// Complete the work immediately. Weather timing has its own tests.
		msg = batch[0]()
	}
	s.model.Update(msg)
}

func (s session) setup() {
	s.t.Helper()
	s.complete(s.model.Init())
	s.show("Overview")
	s.press('c')
	s.complete(s.press(tea.KeyEnter))
	s.press(' ')
	s.press('\x13')
	s.show("Finish setup?")
	s.show("settings.toml")
	s.show("profile.toml")
}

func TestSetupAndCancellation(t *testing.T) {
	s, home := fresh(t)
	s.setup()
	s.press('?')
	s.press(tea.KeyEsc)
	s.show("Choose providers")
	prefs, err := config.ReadSettings("")
	if err != nil || len(prefs.Enabled()) != len(config.Providers()) {
		t.Fatal("cancel changed preferences")
	}
	if _, err = os.Stat(
		filepath.Join(home, ".local", "state", "cairn", "profile.toml"),
	); !errors.Is(
		err,
		os.ErrNotExist,
	) {
		t.Fatal("cancel pinned library")
	}
	s.press('\x13')
	s.complete(s.press('y'))
	s.show("Ready")
	s.press('s')
	s.show("portable")
	s.press(tea.KeyEnter)
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.complete(s.model.Init())
	s.press('j')
	s.press('j')
	s.complete(s.press(tea.KeyEnter))
	s.show("› [ ] codex")
}

func TestPrivateNotes(t *testing.T) {
	s, _ := fresh(t)
	s.setup()
	s.complete(s.press('y'))
	s.complete(s.press(tea.KeyEnter))
	s.show("No notes")
	s.press('a')
	s.model.Update(tea.PasteMsg{Content: "private example"})
	s.press('\x13')
	s.show("private example")
	s.press(tea.KeyEsc)
	s.show("private example")
	s.press('\x13')
	s.complete(s.press('y'))
	s.show("Memory saved")
	s.press('e')
	s.model.Update(tea.PasteMsg{Content: " updated"})
	s.press('\x13')
	s.complete(s.press('y'))
	s.show("revision 2")
	s.press('/')
	s.model.Update(tea.PasteMsg{Content: "unmatched"})
	s.press(tea.KeyEnter)
	s.show("No matches")
	s.press(tea.KeyEsc)
	s.complete(s.press(tea.KeyEnter))
	s.press('d')
	s.press(tea.KeyEsc)
	s.show("updated")
	s.press('d')
	s.complete(s.press('y'))
	s.show("Memory deleted")
}

func TestCancelledReadAndResize(t *testing.T) {
	s, _ := fresh(t)
	s.complete(s.model.Init())
	cmd := s.press('i')
	s.press(tea.KeyEsc)
	s.complete(cmd)
	s.show("Cancelled")
	s.show("Overview")
	for _, width := range []int{36, 48, 72, 105} {
		s.model.Update(tea.WindowSizeMsg{Width: width, Height: 16})
		for line := range strings.SplitSeq(s.model.View().Content, "\n") {
			if ansi.StringWidth(line) > width {
				t.Errorf("overflow: %q", line)
			}
		}
	}
	s.model.Update(tea.WindowSizeMsg{Width: 25, Height: 10})
	s.show("Enlarge")
}

func TestDefaultStart(t *testing.T) {
	s, home := firstSession(t)
	s.complete(s.model.Init())
	s.show("Choose providers to sync")
	s.show("No providers")
	s.complete(s.press(tea.KeyEnter))
	s.show("Ready")
	if _, err := os.Stat(filepath.Join(home, ".cairn", "settings.toml")); err != nil {
		t.Fatal(err)
	}
	s.show("Overview")
	if _, err := os.Stat(filepath.Join(home, ".cairn", "cairn.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(
		filepath.Join(home, ".local", "state", "cairn", "profile.toml"),
	); !errors.Is(
		err,
		os.ErrNotExist,
	) {
		t.Fatal("default start pinned this machine's paths")
	}
	fixture(t, home, ".claude/projects/demo/memory/test.md", "Unselected memory")
	s.complete(s.model.Init())
	s.show("Overview")
	s.complete(s.press(tea.KeyEnter))
	s.show("No notes")
}
