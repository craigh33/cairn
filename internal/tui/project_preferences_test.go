package tui_test

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/sqlite"
)

func capturePreference(t *testing.T, home, prompt string) {
	t.Helper()
	data, err := json.Marshal(
		map[string]string{
			"cwd":             filepath.Join(home, "garden"),
			"hook_event_name": "UserPromptSubmit",
			"prompt":          prompt,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	cmd := cli.Command("test", &out, &diag, func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
		return sqlite.Open(ctx, cfg.Database)
	}, nil)
	cmd.SetArgs([]string{"agent", "capture", "codex"})
	cmd.SetIn(bytes.NewReader(data))
	if err = cmd.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestReplaceProjectPreference(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "garden/.git/HEAD", "fixture")
	t.Chdir(filepath.Join(home, "garden"))
	s.complete(s.model.Init())
	s.complete(s.press('w'))
	s.press('c')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	capturePreference(t, home, "In this repo always include test commands")
	capturePreference(t, home, "In this repo always include results")
	s.complete(s.press('v'))
	s.press('x')
	s.show("No approved rule")
	s.press('j')
	s.press('2')
	s.complete(s.press('y'))
	s.press('x')
	s.show("Choose a rule to replace")
	s.press(tea.KeyEnter)
	s.show("Keep recipients · codex")
	s.show("always include results")
	s.show("always include test commands")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.show("Review · always include test commands")
	s.show("codex · always include results")
	s.press('x')
	s.press(tea.KeyEnter)
	s.complete(s.press('y'))
	s.show("codex · always include test commands")
	s.press(tea.KeyEnter)
	s.show("Corrected by codex")
}

func TestSwitchProjectPreferences(t *testing.T) {
	s, home := fresh(t)
	fixture(t, home, "garden/.git/HEAD", "fixture")
	t.Chdir(filepath.Join(home, "garden"))
	s.complete(s.model.Init())
	s.complete(s.press('w'))
	s.press('c')
	s.complete(s.press(tea.KeyEnter))
	s.show("cairn agent capture codex")
	s.complete(s.press('y'))
	s.show("Ready for Codex")
	s.press(tea.KeyEsc)
	s.complete(s.press('v'))
	s.show("No preferences yet")
	s.press(tea.KeyEsc)
	capturePreference(t, home, "In this repo always run tests")
	s.complete(s.press('v'))
	s.show("Review · always run tests")
	s.press('2')
	s.show("Send to codex")
	s.complete(s.press('y'))
	s.show("codex · always run tests")
	s.press(tea.KeyEsc)
	s.complete(s.press('w'))
	s.press('j')
	s.press('j')
	s.press('s')
	s.complete(s.press(tea.KeyEnter))
	s.show("Use with Antigravity?")
	s.complete(s.press('y'))
	s.show("Ready for Antigravity")
	s.show("/cairn resume")
	s.press(tea.KeyEsc)
	s.complete(s.press('v'))
	s.press('r')
	s.show("Choose receiving agents")
	s.show("[✓] Codex")
	s.show("[ ] Antigravity")
	s.press('j')
	s.press(' ')
	s.press(tea.KeyEnter)
	s.show("Send to codex,antigravity")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEnter)
	s.complete(s.press('y'))
	s.show("codex, antigravity · always run tests")
	s.press('e')
	s.press('.')
	s.press(tea.KeyEnter)
	s.show("Delivery pauses")
	s.complete(s.press('y'))
	s.show("Review · always run tests.")
	s.press('d')
	s.complete(s.press('y'))
	s.show("No preferences yet")
}
