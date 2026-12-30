package tui_test

import (
	"bytes"
	"context"
	"encoding/json"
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

func capturePreference(t *testing.T, home, prompt string) {
	t.Helper()
	captureFrom(t, home, "codex", prompt)
}

func captureFrom(t *testing.T, home, provider, prompt string) {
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
	cmd.SetArgs([]string{"agent", "capture", provider})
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
	s.show("Keep recipients · Codex")
	s.show("always include results")
	s.show("always include test commands")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEsc)
	s.show("Review · always include test commands")
	s.show("Codex · always include results")
	s.press('x')
	s.press(tea.KeyEnter)
	s.complete(s.press('y'))
	s.show("Codex · always include test commands")
	s.press(tea.KeyEnter)
	s.show("Corrected by Codex")
}

func readPreferences(t *testing.T) cli.PreferenceReview {
	t.Helper()
	rules, err := cli.ProjectPreferences(
		t.Context(),
		func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
			return sqlite.Open(ctx, cfg.Database)
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	return rules
}

func TestReplaceFromApprovedRule(t *testing.T) {
	s, home := recipientSession(t)
	s.complete(s.press('w'))
	s.press('j')
	s.press('c')
	s.complete(s.press(tea.KeyEnter))
	s.complete(s.press('y'))
	s.press(tea.KeyEsc)
	capturePreference(t, home, "In this repo prefer short summaries")
	captureFrom(t, home, "claude", "In this repo never skip tests")
	s.complete(s.press('v'))
	s.press('j')
	s.press('3')
	s.complete(s.press('y'))
	before := readPreferences(t)
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 30})
	s.show("x Replace")
	s.press('?')
	s.show("Start with the rule or a")
	s.show("saved suggestion")
	s.press(tea.KeyEsc)
	s.model.Update(tea.WindowSizeMsg{Width: 36, Height: 13})
	s.press('j')
	s.show("x Replace")
	s.press('x')
	s.show("Choose a saved suggestion")
	s.show("Enter Compare")
	s.show("always include test results")
	if strings.Contains(s.model.View().Content, "prefer short summaries") {
		t.Fatal("approved rule listed as a suggestion")
	}
	s.press('j')
	s.press(tea.KeyEnter)
	s.show("Replace approved rule?")
	s.show("↑↓ Scroll")
	s.show("Suggested · Claude Code")
	s.show("never skip tests")
	s.press(tea.KeyEsc)
	s.show("› never skip tests")
	s.press(tea.KeyEsc)
	s.show("› Claude Code, Codex · prefer")
	if readPreferences(t).Revision != before.Revision {
		t.Fatal("cancelling a comparison changed the list")
	}
	s.model.Update(tea.WindowSizeMsg{Width: 92, Height: 26})
	s.press(tea.KeyEnter)
	s.show("x Replace this rule with a saved suggestion")
	s.press(tea.KeyEsc)
	s.press('x')
	s.press('j')
	s.press(tea.KeyEnter)
	s.show("Keep recipients · Claude Code, Codex")
	s.show("Current · Codex")
	s.show("prefer short summaries")
	s.show("Suggested · Claude Code")
	s.show("never skip tests")
	s.complete(s.press('y'))
	s.show("Claude Code, Codex · never skip tests")
	s.show("Review · always include test results")
	after := readPreferences(t)
	if after.Revision != before.Revision+1 || len(after.Items) != 2 ||
		after.Items[0].ID != before.Items[0].ID || after.Items[1].ID != before.Items[1].ID ||
		after.Items[1].Source != before.Items[1].Source || after.Items[1].CorrectedBy != before.Items[2].Source ||
		!slices.Equal(after.Items[1].Targets, before.Items[1].Targets) {
		t.Fatal("replacement changed the wrong rule or lost its origin or recipients")
	}
}

func TestReplaceFromApprovedRuleRejectsStaleReview(t *testing.T) {
	s, home := recipientSession(t)
	capturePreference(t, home, "For this repo always include test commands")
	s.complete(s.press('v'))
	s.press('2')
	s.complete(s.press('y'))
	s.press('x')
	s.press(tea.KeyEnter)
	s.show("Replace approved rule?")
	capturePreference(t, home, "For this repo never skip lint")
	before := readPreferences(t)
	s.complete(s.press('y'))
	s.show("preferences changed")
	if readPreferences(t).Revision != before.Revision {
		t.Fatal("stale confirmation changed the list")
	}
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
	s.show("Send to Codex")
	s.complete(s.press('y'))
	s.show("Codex · always run tests")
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
	s.show("Send to Codex, Antigravity")
	s.press(tea.KeyEsc)
	s.press(tea.KeyEnter)
	s.complete(s.press('y'))
	s.show("Codex, Antigravity · always run tests")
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
