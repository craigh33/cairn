package antigravity_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/antigravity"
)

func put(t *testing.T, dir, name, body string) {
	t.Helper()
	file := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestManifestSkills(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	reader, err := antigravity.New(dir, "app")
	if err != nil {
		t.Fatal(err)
	}
	const skill = "---\ndescription: Example\n---\nRead the example."
	put(t, dir, ".agents/skills/local/SKILL.md", skill)
	put(t, dir, ".agents/skills/database/migrate/SKILL.md", skill)
	put(t, dir, "tools/skip/SKILL.md", skill)
	put(t, dir, "tools/review/SKILL.md", skill)
	put(
		t,
		dir,
		".agents/skills.json",
		`{"entries":[{"path":"tools","exclude":["skip"]},{"path":".agents/skills","include_only":["database/migrate","local"]}],"exclude":["review"]}`,
	)
	items, err := reader.Skills(t.Context(), models.Scope{Project: "demo"})
	if err != nil || len(items) != 2 || items[1].Extensions["native.path"] != ".agents/skills/database/migrate" {
		t.Fatal(items, err)
	}
	for _, item := range items {
		if strings.Count(strings.Join(item.Warnings, " "), "Codex, Cursor, Kiro and Antigravity may discover") != 1 {
			t.Fatal(item.Warnings)
		}
	}
	if _, err := reader.RenderSkill(t.Context(), items[1]); err == nil {
		t.Fatal("nested bundle flattened")
	}
}

func TestManifestRules(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	reader, err := antigravity.New(dir, "cli")
	if err != nil {
		t.Fatal(err)
	}
	scope := models.Scope{Project: "demo"}
	put(t, dir, ".agents/rules.json", `{"inherits":[{"path":"team/.agents/rules.json","include_only":["api"]}]}`)
	put(t, dir, "team/.agents/rules.json", `{"entries":[{"path":"docs"}]}`)
	for _, name := range []string{"api", "private"} {
		put(t, dir, "team/docs/"+name+".md", "---\ntrigger: manual\n---\nRule")
	}
	items, err := reader.Instructions(t.Context(), scope)
	if err != nil || len(items) != 1 || items[0].Extensions["native.path"] != "team/docs/api.md" {
		t.Fatal(items, err)
	}
	for _, invalid := range []string{
		`{"inherits":[{"path":".agents/rules.json"}]}`,
		`{"entries":[{"path":".codex/memories"}]}`,
		`{"entries":[{"path":"../external"}]}`,
		`{"inherits":[{"path":"/tmp/external/rules.json"}]}`,
	} {
		put(t, dir, ".agents/rules.json", invalid)
		if _, err := reader.Instructions(t.Context(), scope); err == nil {
			t.Fatal("unsafe manifest accepted")
		}
	}
}

func TestNestedRepositoryBoundary(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	reader, err := antigravity.New(dir, "app")
	if err != nil {
		t.Fatal(err)
	}
	scope := models.Scope{Project: "demo", Directory: "repo/api"}
	put(t, dir, "repo/.git", "worktree")
	put(t, dir, "repo/api/.agents/rules.json", `{"entries":[{"path":"docs"}]}`)
	put(t, dir, "docs/private.md", "unrelated")
	put(t, dir, "repo/docs/AGENTS.md", "---\ntrigger: manual\n---\nrestricted")
	items, err := reader.Instructions(t.Context(), scope)
	if err != nil || len(items) != 1 || items[0].Activation != "manual" ||
		items[0].Extensions["native.path"] != "repo/docs/AGENTS.md" {
		t.Fatal(items, err)
	}
	put(t, dir, "repo/.gemini/config.json", `{"personal_customization_dir":"people/{user}"}`)
	if _, err := reader.Instructions(t.Context(), scope); err == nil {
		t.Fatal("unreported priority override")
	}
}

func TestCLIOnlyLocations(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	put(t, dir, ".gemini/config/skills.json", `{"exclude":["review"]}`)
	for _, base := range []string{".gemini/config", ".gemini", ".gemini/antigravity-cli"} {
		put(t, dir, base+"/skills/review/SKILL.md", "---\ndescription: Review\n---\nSummary")
	}
	for _, test := range []struct {
		client string
		want   int
	}{{"app", 0}, {"cli", 2}} {
		p, err := antigravity.New(dir, test.client)
		if err != nil {
			t.Fatal(err)
		}
		items, err := p.Skills(t.Context(), models.Scope{})
		if err != nil || len(items) != test.want {
			t.Fatal(items, err)
		}
		if len(items) > 0 && len(items[1].Warnings) == 0 {
			t.Fatal("missing collision warning")
		}
	}
}

func TestNativeSkillDestination(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	p, err := antigravity.New(dir, "app")
	if err != nil {
		t.Fatal(err)
	}
	scope := models.Scope{Project: "demo"}
	const doc = "---\ndescription: Review\nmetadata:\n  name: example\n---\nRead."
	const target = ".agents/skills/review/SKILL.md"
	put(t, dir, target, doc)
	items, err := p.Skills(t.Context(), scope)
	if err != nil || len(items) != 1 {
		t.Fatal(items, err)
	}
	if _, err := p.RenderSkill(t.Context(), items[0]); err != nil {
		t.Fatal(err)
	}
	put(t, dir, ".agent/skills/review/SKILL.md", doc)
	if _, err := p.RenderSkill(t.Context(), items[0]); err == nil {
		t.Fatal("accepted competing legacy root")
	}
	put(t, dir, target, "---\nname: review\n---\nMissing description")
	if _, err := p.Skills(t.Context(), scope); err == nil {
		t.Fatal("accepted missing description")
	}
}

func TestDestinationExclusions(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	p, err := antigravity.New(dir, "app")
	if err != nil {
		t.Fatal(err)
	}
	put(t, dir, ".agents/skills/example/SKILL.md", "---\ndescription: Example\n---\nReview.")
	items, err := p.Skills(t.Context(), models.Scope{Project: "demo"})
	if err != nil || len(items) != 1 {
		t.Fatal(items, err)
	}
	put(t, dir, ".agents/skills.json", `{"exclude":["example"]}`)
	if _, err := p.RenderSkill(t.Context(), items[0]); err == nil {
		t.Fatal("ignored destination manifest")
	}
}

func TestWorkflowCollision(t *testing.T) {
	t.Parallel()
	for _, client := range []string{"app", "cli"} {
		dir := t.TempDir()
		p, err := antigravity.New(dir, client)
		if err != nil {
			t.Fatal(err)
		}
		scope := models.Scope{Project: "demo", Directory: "repo/api"}
		put(t, dir, "repo/.git", "worktree")
		put(t, dir, "repo/api/.agents/skills/review/SKILL.md", "---\ndescription: Review\n---\nCheck.")
		put(t, dir, ".agents/workflows/review.md", "outside this repository")
		put(t, dir, "repo/web/.agents/workflows/review.md", "another workspace")
		items, err := p.Skills(t.Context(), scope)
		if err != nil || len(items) != 1 {
			t.Fatal(items, err)
		}
		if _, err := p.RenderSkill(t.Context(), items[0]); err != nil {
			t.Fatal(err)
		}

		put(t, dir, "repo/.agents/workflows/review.md", "ancestor workflow")
		_, err = p.RenderSkill(t.Context(), items[0])
		if err == nil || !strings.Contains(err.Error(), "workflow") {
			t.Error(client, "a nested skill would mask the repository workflow", err)
		}
		put(t, dir, "repo/.agents/skills/summary/SKILL.md", "---\ndescription: Summary\n---\nSummarise.")
		put(t, dir, "repo/api/.agent/workflows/summary.md", "workspace workflow")
		items, err = p.Skills(t.Context(), scope)
		if err != nil || len(items) != 2 {
			t.Fatal(items, err)
		}
		for _, item := range items {
			if !strings.Contains(strings.Join(item.Warnings, " "), "workflow") {
				t.Errorf("%s %s has no warning about the overlapping workflow", client, item.Path)
			}
		}
	}
}

func TestNestedOutputWorkflow(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	put(t, dir, "services/api/.agents/skills/review/SKILL.md", "---\ndescription: Review\n---\nCheck.")
	p, err := antigravity.New(filepath.Join(dir, "services", "api"), "cli")
	if err != nil {
		t.Fatal(err)
	}
	items, err := p.Skills(t.Context(), models.Scope{Project: "demo"})
	if err != nil || len(items) != 1 {
		t.Fatal(items, err)
	}
	put(t, dir, "services/.agent/workflows/review.md", "parent")
	if _, err := p.RenderSkill(t.Context(), items[0]); err != nil {
		t.Fatal("outside a repository only the workspace applies", err)
	}
	put(t, dir, ".git", "worktree")
	if _, err := p.RenderSkill(t.Context(), items[0]); err == nil || !strings.Contains(err.Error(), "workflow") {
		t.Fatal("missed a workflow between the output and worktree root", err)
	}
}

func TestWorkflowInspectionErrors(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	p, err := antigravity.New(dir, "cli")
	if err != nil {
		t.Fatal(err)
	}
	scope := models.Scope{Project: "demo", Directory: "api"}
	put(t, dir, ".git", "worktree")
	put(t, dir, "api/.agents/skills/review/SKILL.md", "---\ndescription: Review\n---\nCheck.")
	items, err := p.Skills(t.Context(), scope)
	if err != nil || len(items) != 1 {
		t.Fatal(items, err)
	}

	// A directory at the workflow path blocks inspection without confirming a collision.
	put(t, dir, ".agents/workflows/review.md/other", "unrelated")
	if _, err := p.Skills(t.Context(), scope); err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Error("scan lost the read error", err)
	}
	_, err = p.RenderSkill(t.Context(), items[0])
	if err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Error("staging lost the read error", err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := p.Skills(ctx, scope); !errors.Is(err, context.Canceled) {
		t.Error("scan lost cancellation", err)
	}
	if _, err := p.RenderSkill(ctx, items[0]); !errors.Is(err, context.Canceled) {
		t.Error("staging lost cancellation", err)
	}
}
