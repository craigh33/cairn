package service_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/craigh33/cairn/pkg/service"
)

func TestExplicitProjectPreference(t *testing.T) {
	t.Parallel()
	for prompt, want := range map[string]string{
		"For this repo, always include test results.":       "always include test results.",
		"In this project: never commit binaries":            "never commit binaries",
		"I prefer small PRs for this repository.":           "I prefer small PRs",
		"For this codebase please prefer SQLite":            "please prefer SQLite",
		"Always include tests":                              "",
		"For this repo, always include tests?":              "",
		"For this repo, always include tests for this PR.":  "",
		"For this repo, prefer JSON today":                  "",
		"For this repo, always run tests. Then publish.":    "",
		"For this project, always use a token=example":      "",
		"For this repo, always sign as me@example.org":      "",
		"For this repo, always use /home/name/example":      "",
		"For this project, always run tests\nthen deploy":   "",
		"For this repo, always " + strings.Repeat("a", 321): "",
		"He said for this repo, always push":                "",
	} {
		if got := service.SuggestedPreference(prompt); got != want {
			t.Errorf("prompt %q gave %q, want %q", prompt, got, want)
		}
	}
}

func TestPreferenceLimit(t *testing.T) {
	t.Parallel()
	var p service.Preferences
	for i := range 7 {
		if added, err := p.Suggest("claude", strings.Repeat("a", 310)+strconv.Itoa(i)); err != nil || !added {
			t.Fatal(err)
		}
		err := p.Review(p.Items[i].ID, "approve", "codex")
		if (err != nil) != (i == 6) {
			t.Fatal(i, err)
		}
	}
	if len(p.Context("codex")) > 2048 || len(p.Items[6].Targets) != 0 || p.Context("claude") != "" {
		t.Fatal("invalid recipients or budget")
	}
	if err := p.Review(p.Items[6].ID, "approve", "claude"); err != nil {
		t.Fatal(err)
	}
	if err := p.Review(p.Items[0].ID, "approve", "cursor"); err == nil {
		t.Fatal("unknown target accepted")
	}
	if err := p.Review(p.Items[0].ID, "edit", "invalid\ntext"); err == nil {
		t.Fatal("multi-line edit accepted")
	}
}
