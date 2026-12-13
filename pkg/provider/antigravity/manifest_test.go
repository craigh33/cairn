package antigravity_test

import (
	"os"
	"path/filepath"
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
