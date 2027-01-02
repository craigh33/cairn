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
	m, home := newProfile(t)
	return session{t, m}, home
}

func newProfile(t testing.TB) (*tui.Model, string) {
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
		if cfg.ReadOnly {
			return sqlite.Preview(ctx, cfg.Database)
		}
		return sqlite.Open(ctx, cfg.Database)
	})
	return m, home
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

func (s session) setup(home string) {
	s.t.Helper()
	s.complete(s.model.Init())
	s.show("Overview")
	s.press('c')
	s.complete(s.press(tea.KeyEnter))
	s.press(' ')
	s.press('\x13')
	s.show("Finish setup?")
	// Keep the usual width and allow enough rows for long temporary paths.
	s.model.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	screen := ansi.Strip(s.model.View().Content)
	s.model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	settings := filepath.Join(home, ".cairn", "settings.toml")
	profile := filepath.Join(home, ".local", "state", "cairn", "profile.toml")
	if !showsSetupPaths(screen, settings, profile) {
		s.t.Fatalf("expected %q and %q in %s", settings, profile, screen)
	}
}

// The two destinations form a paragraph. Remove only the screen margin
// from each wrapped line, preserving spaces that belong to the paths.
func showsSetupPaths(screen, settings, profile string) bool {
	var path strings.Builder
	var foundSettings bool
	for row := range strings.SplitSeq(screen, "\n") {
		line := strings.TrimPrefix(row, "  ")
		if line == "" {
			if foundSettings && path.String() == profile {
				return true
			}
			path.Reset()
			foundSettings = false
			continue
		}
		path.WriteString(line)
		if !foundSettings && path.String() == settings {
			foundSettings = true
			path.Reset()
		}
	}
	return foundSettings && path.String() == profile
}

func TestSetupPaths(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ home, sep string }{
		{"/tmp/a", "/"},
		{"/Users/Example User/Library/Application Support/Cairn test", "/"},
		{"C:\\Users\\Example User\\AppData\\Local\\Temp\\Cairn test", "\\"},
	} {
		settings := strings.Join([]string{tc.home, ".cairn", "settings.toml"}, tc.sep)
		profile := strings.Join([]string{tc.home, ".local", "state", "cairn", "profile.toml"}, tc.sep)
		for _, width := range []int{12, 32, 80} {
			rows := ansi.Hardwrap(settings+"\n"+profile, width, true)
			screen := "  \n  " + strings.ReplaceAll(rows, "\n", "\n  ") + "\n  "
			if !showsSetupPaths(screen, settings, profile) {
				t.Errorf("missing destinations at width %d in %q", width, screen)
			}
		}
	}
}

func TestSetupPathsRejectWrongDestinations(t *testing.T) {
	t.Parallel()
	const settings, profile = "/test home/.cairn/settings.toml", "/test home/.local/state/cairn/profile.toml"
	for _, screen := range []string{
		settings, profile,
		settings + ".bak\n" + profile,
		settings + "\n" + profile + ".bak",
		"/testhome/.cairn/settings.toml\n" + profile,
		settings + "\n/other home/.local/state/cairn/profile.toml",
	} {
		if showsSetupPaths(screen, settings, profile) {
			t.Errorf("accepted an incorrect or missing destination in %q", screen)
		}
	}
}

func TestSetupAndCancellation(t *testing.T) {
	s, home := fresh(t)
	s.setup(home)
	s.press('?')
	s.show("Keyboard shortcuts")
	s.press(tea.KeyEsc)
	s.show("Finish setup?")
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
	s.press('s')
	s.show("SOURCES · SETTINGS.TOML")
	s.press(tea.KeyEnter)
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.complete(s.model.Init())
	s.complete(s.press('i'))
	s.show("› [ ] Codex")
}

func TestSynced(t *testing.T) {
	s, home := fresh(t)
	s.setup(home)
	const saved = `{
		"binding":{"remote":"https://example.invalid/demo.git","base":"main","branch":"cairn","folder":".cairn"},
		"storage":"local","store":"test","pending":["settings","module"]
	}`
	fixture(t, home, ".local/state/cairn/git-sync.json", saved)
	s.complete(s.press('y'))
	s.show("Git · 2 need review")
}

func TestOpenLibraryInvalidSettings(t *testing.T) {
	const settingsFile = ".cairn/settings.toml"
	const repaired = "version=1\nproviders=[]\n"
	t.Run("refresh", func(t *testing.T) {
		s, home := fresh(t)
		fixture(t, home, ".local/state/cairn/git-sync.json", "broken")
		s.complete(s.model.Init())
		s.show("Failed · Git sync unavailable")
		if err := os.Remove(filepath.Join(home, ".local/state/cairn/git-sync.json")); err != nil {
			t.Fatal(err)
		}
		fixture(t, home, settingsFile, "broken")
		s.press(tea.KeyDown)
		s.complete(s.press('r'))
		s.show("Failed · invalid or unsupported settings in settings.toml")
		s.press('/')
		s.press(tea.KeyEsc)
		s.show("› 1 issue · Enter to review")
		s.press(tea.KeyEnter)
		s.show("Failed · invalid or unsupported settings in settings.toml")
		s.show("Check settings.toml")
		s.show("press r on Overview")
		if strings.Contains(s.model.View().Content, "Git sync unavailable") {
			t.Fatal("old refresh issues survived the settings failure")
		}
		s.press(tea.KeyEsc)
		fixture(t, home, settingsFile, repaired)
		s.complete(s.press('r'))
		s.show("› Local")
	})
	t.Run("launch", func(t *testing.T) {
		s, home := fresh(t)
		fixture(t, home, settingsFile, "broken")
		s.complete(s.model.Init())
		s.show("Could not load settings")
		s.show("press Enter to retry")
		fixture(t, home, settingsFile, repaired)
		s.complete(s.press(tea.KeyEnter))
		s.show("› Local")
	})
}

func TestSyncResultPartialFailure(t *testing.T) {
	s, home := fresh(t)
	memoryCommand(t, home, "sync", "--to", "local", "--apply")
	fixture(t, home, ".local/state/cairn/git-sync.json", "broken")
	s.complete(s.model.Init())
	s.show("Failed · Git sync unavailable")
	if err := os.Remove(filepath.Join(home, ".local/state/cairn/git-sync.json")); err != nil {
		t.Fatal(err)
	}
	s.press(tea.KeyDown)
	fixture(t, home, ".cairn/cairn.json", "broken")
	s.complete(s.press('r'))
	s.show("Failed · invalid portable manifest")
	s.show("› 3 issues · Enter to review")
	s.press('/')
	s.press(tea.KeyEsc)
	s.press(tea.KeyEnter)
	s.show("Failed · invalid portable manifest")
	s.show(".cairn/cairn.json")
	s.show("press r on Overview")
	s.show("Failed · 2 module errors")
	s.show("Pending · 1 skipped")
	s.show("Check source files")
	if strings.Contains(s.model.View().Content, "Git sync unavailable") {
		t.Fatal("refresh retained a stale Git failure")
	}
	s.press(tea.KeyEsc)
	fixture(t, home, ".cairn/cairn.json", `{"version":1,"entries":[]}`)
	s.complete(s.press('r'))
	if strings.Contains(s.model.View().Content, "Enter to review") {
		t.Fatal("successful refresh retained old issues")
	}
}

func TestPrivateNotes(t *testing.T) {
	s, home := fresh(t)
	s.setup(home)
	s.complete(s.press('y'))
	s.press('/')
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
	s.press('/')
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
	s.show("Need 36 × 13\nCtrl+C quits")
}

func TestDefaultStart(t *testing.T) {
	s, home := firstSession(t)
	s.complete(s.model.Init())
	s.show("Welcome to Cairn")
	s.show("› Start empty")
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
	s.press('/')
	s.complete(s.press(tea.KeyEnter))
	s.show("No notes")
}

func TestSyncResultAtLaunch(t *testing.T) {
	s, home := fresh(t)
	memoryCommand(t, home, "sync", "--to", "local", "--apply")
	fixture(t, home, ".cairn/cairn.json", "broken")
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.complete(s.model.Init())
	s.show("› 3 issues · Enter to review")
	s.show("r Retry  Esc Quit  ?")
	s.press(tea.KeyEnter)
	s.show(".cairn/cairn.json")
	s.press(tea.KeyPgDown)
	s.show("Failed · 2 module errors")
	s.show("Pending · 1 skipped")
	s.press(tea.KeyEsc)
	fixture(t, home, ".cairn/cairn.json", `{"version":1,"entries":[]}`)
	s.complete(s.press('r'))
	s.show("Overview")
	s.show("› Local")
}
