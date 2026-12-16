package service_test

import (
	"strings"
	"testing"
	"time"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func projectRule() models.Memory {
	return models.Memory{Entry: models.Entry{
		ID: "first", Scope: models.Scope{Project: "garden"},
		Kind: models.Note, Path: "projects/garden/notes/checks.md",
		Source:  models.Origin{Tool: "cursor", Format: "markdown"},
		Updated: time.Unix(1, 0), Revision: 3,
	}, Content: "For this repo, always include test results.\r\n"}
}

func TestPreferenceFromMemory(t *testing.T) {
	t.Parallel()
	var p service.Preferences
	n := projectRule()
	if added, err := p.SuggestMemory("garden", n); !added || err != nil {
		t.Fatal(err)
	}
	r := p.Items[0]
	if r.Source != "cursor" || r.Memory.ID != n.ID || r.Memory.Revision != 3 ||
		r.Text != "always include test results." || len(r.Targets) != 0 || p.Context("codex") != "" {
		t.Fatal(r)
	}
	if err := p.Review(r.ID, "approve", "cursor"); err == nil {
		t.Fatal("accepted a source-only provider as recipient")
	}
	if err := p.Review(r.ID, "approve", "codex"); err != nil {
		t.Fatal(err)
	}
	if err := p.Review(r.ID, "edit", "Always list the test suite"); err != nil || p.Context("codex") != "" {
		t.Fatal("edits must pause delivery", err)
	}
	if added, err := p.SuggestMemory("garden", n); added || err != nil {
		t.Fatal("repeated an edited suggestion from the same note revision")
	}
	n.Revision++
	n.Content = "Prefer short commands."
	if added, err := p.SuggestMemory("garden", n); !added || err != nil {
		t.Fatal(err)
	}
	if err := p.Review(r.ID, "approve", "codex"); err != nil {
		t.Fatal(err)
	}
	if err := p.Review(r.ID, "replace", p.Items[1].ID); err != nil {
		t.Fatal(err)
	}
	if p.Items[0].Memory.Revision != 3 || p.Items[0].Correction.Revision != 4 ||
		!strings.Contains(p.Context("codex"), n.Content) {
		t.Fatal("lost revision provenance")
	}
}

func TestPreferencePromptCorrectionDoesNotInheritMemory(t *testing.T) {
	t.Parallel()
	var p service.Preferences
	if _, err := p.SuggestMemory("garden", projectRule()); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Suggest("codex", "Always show test commands"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Suggest("claude", "Always report failures"); err != nil {
		t.Fatal(err)
	}
	memory, prompt, original := p.Items[0].ID, p.Items[1].ID, p.Items[2].ID
	for _, step := range [][3]string{
		{memory, "approve", "claude"}, {memory, "replace", prompt},
		{memory, "edit", "Always list commands"}, {original, "approve", "codex"},
		{original, "replace", memory},
	} {
		if err := p.Review(step[0], step[1], step[2]); err != nil {
			t.Fatal(err)
		}
	}
	if len(p.Items) != 1 || p.Items[0].CorrectedBy != "codex" || p.Items[0].Correction != nil {
		t.Fatal("prompt inherited unrelated memory evidence")
	}
}

func TestPreferenceRejectsUnsafeMemories(t *testing.T) {
	t.Parallel()
	for _, change := range []func(*models.Memory){
		func(n *models.Memory) { n.Scope = models.Scope{}; n.Path = "personal/notes/checks.md" },
		func(n *models.Memory) { n.Scope.Directory = "cmd" },
		func(n *models.Memory) { n.Scope.Project = "other"; n.Path = "projects/other/notes/checks.md" },
		func(n *models.Memory) { n.Targets = []string{"codex"} },
		func(n *models.Memory) { n.Source.Tool = "obsidian" },
		func(n *models.Memory) { n.Content = "Always use password=synthetic" },
		func(n *models.Memory) { n.Content = "Prefer an API key" },
		func(n *models.Memory) { n.Content = "Always run tests\nThen deploy" },
		func(n *models.Memory) { n.Content = "Never run checks today" },
		func(n *models.Memory) { n.Content = "An ordinary decision" },
		func(n *models.Memory) { n.Content = "Always " + strings.Repeat("x", 321) },
	} {
		n := projectRule()
		change(&n)
		var p service.Preferences
		if added, err := p.SuggestMemory("garden", n); added || err == nil || p.Revision != 0 {
			t.Fatal("accepted ineligible memory")
		}
	}
}
