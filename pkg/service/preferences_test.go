package service_test

import (
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/craigh33/cairn/pkg/service"
)

func TestReplacePreference(t *testing.T) {
	t.Parallel()
	p := service.Preferences{Revision: 4, Items: []service.Preference{
		{ID: "first", Source: "claude", Text: "include results", Targets: []string{"codex"}},
		{ID: "other", Source: "codex", Text: "use gofmt", Targets: []string{"claude"}},
		{ID: "new", Source: "codex", Text: "include commands and results"},
	}}
	before := p
	before.Items = slices.Clone(p.Items)
	for _, pair := range [][2]string{
		{"new", "first"}, {"first", "first"}, {"first", "other"}, {"first", "missing"}, {"missing", "new"},
	} {
		if err := p.Review(pair[0], "replace", pair[1]); err == nil || !reflect.DeepEqual(before, p) {
			t.Fatal("invalid replacement changed the review", pair, err)
		}
	}
	if err := p.Review("first", "replace", "new"); err != nil {
		t.Fatal(err)
	}
	if p.Revision != 5 || len(p.Items) != 2 || p.Items[0].Text != before.Items[2].Text ||
		p.Items[0].ID != "first" || p.Items[0].Source != "claude" || p.Items[0].CorrectedBy != "codex" ||
		!slices.Equal(p.Items[0].Targets, []string{"codex"}) || !reflect.DeepEqual(p.Items[1], before.Items[1]) {
		t.Fatal(p)
	}
	if added, err := p.Suggest("claude", "include commands and results"); added || err != nil || p.Revision != 5 {
		t.Fatal("duplicate correction", err)
	}
	p.Items[0].CorrectedBy = "unrecognised"
	if p.Check() == nil {
		t.Fatal("accepted unknown correction source")
	}
}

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
	if _, err := p.Suggest("claude", "short rule"); err != nil {
		t.Fatal(err)
	}
	if err := p.Review(p.Items[7].ID, "approve", "codex"); err != nil {
		t.Fatal(err)
	}
	rev := p.Revision
	if err := p.Review(p.Items[7].ID, "replace", p.Items[6].ID); err == nil ||
		p.Revision != rev || len(p.Items) != 8 || p.Items[7].Text != "short rule" {
		t.Fatal("replacement exceeded the budget or consumed its suggestion")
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
