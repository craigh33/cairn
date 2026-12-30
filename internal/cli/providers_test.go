package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/codex"
)

func fixture(t *testing.T, repo, source, dest string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("../../docs/providers/testdata", source))
	if err != nil {
		t.Fatal(err)
	}
	write(t, repo, dest, string(data))
}

func TestCursorRules(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	fixture(t, repo, "cursor/rules/go-files.mdc", ".cursor/rules/go.mdc")
	fixture(t, repo, "cursor/rules/manual.mdc", ".cursor/rules/manual.mdc")
	fixture(t, repo, "cursor/skills/review-summary/SKILL.md", ".cursor/skills/review-summary/SKILL.md")
	fixture(
		t,
		repo,
		"cursor/skills/review-summary/references/checklist.md",
		".cursor/skills/review-summary/references/checklist.md",
	)
	write(t, repo, ".cursor/rules/always.mdc", "---\nalwaysApply: true\n---\nText")
	write(t, repo, ".cursor/rules/agent.mdc", "---\nalwaysApply: false\ndescription: Testing\n---\nText")
	write(t, repo, ".cursor/rules/broken.mdc", "---\nalwaysApply: [\n---\nText")
	write(t, repo, ".cursorrules", "legacy")
	write(t, repo, "AGENTS.md", "shared")
	args := []string{"--from", "cursor", "--project", "demo", "--repo", repo}
	items := scan(t, args)
	checkModes(t, items, []string{"agent", "", "unresolved", "glob", "manual", "unresolved", "unresolved", "manual"})
	if len(items[7].Files) != 2 {
		t.Fatal("lost asset")
	}
}

func checkModes(t *testing.T, items []models.Artifact, modes []string) {
	t.Helper()
	if len(items) != len(modes) {
		t.Fatal(items)
	}
	for i, mode := range modes {
		if items[i].Activation != mode || len(items[i].Targets) == 0 {
			t.Fatal(items[i])
		}
	}
}

func TestKiroModes(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	for _, name := range []string{"auto", "manual", "match", "workspace"} {
		fixture(t, repo, "kiro/"+name+".md.txt", ".kiro/steering/"+name+".md")
	}
	write(t, repo, ".kiro/steering/bad.md", "Text\n---\ninclusion: manual\n---")
	write(t, repo, ".kiro/steering/empty.md", "---\ninclusion: auto\n---\nNo name")
	fixture(t, repo, "kiro/nested.md.txt", "nested/AGENTS.md")
	fixture(t, repo, "kiro/native-skill.md.txt", ".kiro/skills/check-heading/SKILL.md")
	fixture(t, repo, "kiro/shared-skill.md.txt", ".agents/skills/check-heading/SKILL.md")
	args := []string{"--from", "kiro", "--project", "demo", "--repo", repo, "--directory", "nested"}
	items := scan(t, args)
	checkModes(t, items, []string{"auto", "unresolved", "unresolved", "manual", "fileMatch", "", "", ""})
	if items[6].Scope.Directory != "nested" {
		t.Fatal(items)
	}
	shared := scan(t, append(args, "--client", "cli-3.7.1+"))
	if len(shared) != 9 ||
		!strings.Contains(strings.Join(shared[8].Warnings, " "), "Shadowed by .kiro/skills/check-heading") {
		t.Fatal(shared)
	}
	transfer(
		t,
		1,
		append(
			append([]string{"import", "--root", t.TempDir()}, args...),
			"--client",
			"cli-3.7.1+",
			shared[7].ID,
			shared[8].ID,
		)...)
}

func TestAntigravity(t *testing.T) {
	t.Parallel()
	repo, root := t.TempDir(), t.TempDir()
	write(t, repo, ".git/HEAD", "fixture")
	for name, dest := range map[string]string{
		"root.md": "AGENTS.md", "api.md": "api/GEMINI.md", "rules.json": ".agents/rules.json", "manual.md": ".agents/rules/examples/manual.md", "glob.md": ".agents/rules/glob.md", "invalid.md": ".agents/rules/invalid.md", "review-map.md": ".agents/skills/review-map/SKILL.md", "legend.md": ".agents/skills/review-map/legend.md",
	} {
		fixture(t, repo, "antigravity/"+name, dest)
	}
	write(t, repo, ".agents/workflows/review-map.md", "legacy")
	args := []string{
		"--from",
		"antigravity",
		"--client",
		"cli",
		"--project",
		"demo",
		"--repo",
		repo,
		"--directory",
		"api",
		"--root",
		root,
	}
	items := scan(t, args)
	checkModes(t, items, []string{"", "glob", "unresolved", "manual", "", ""})
	if len(items[3].Warnings) == 0 || len(items[5].Warnings) < 2 {
		t.Fatal(items)
	}
	transfer(t, 0, append(append([]string{"import"}, args...), items[5].ID)...)
	transfer(t, 0, "inventory", "--root", root)
	write(t, repo, ".agents/rules.json", `{"entries":[{"path":"../escape"}]}`)
	transfer(t, 1, append([]string{"scan"}, args...)...)
}

func TestCodexAliasesAndOverrides(t *testing.T) {
	t.Parallel()
	repo, home := t.TempDir(), t.TempDir()
	const doc = "---\nname: review\ndescription: Review carefully\n---\nRead a file."
	write(t, repo, ".agents/skills/review/SKILL.md", doc)
	write(t, repo, "sub/.agents/skills/review/SKILL.md", doc)
	write(t, home, "config.toml", `[[skills.config]]
name = "review"
enabled = true
[[skills.config]]
name = "review"
enabled = false
`)
	base := filepath.Join(repo, ".agents/skills")
	if err := os.Symlink("review", filepath.Join(base, "other")); err != nil {
		t.Fatal(err)
	}
	reader := codex.New(repo).WithHome(home)
	scope := models.Scope{Project: "demo", Directory: "sub"}
	items, err := reader.Skills(t.Context(), scope)
	if err != nil || len(items) != 2 || items[1].Activation != "disabled" || len(items[1].Warnings) != 3 {
		t.Fatal(items, err)
	}
	for _, item := range items {
		if !strings.Contains(strings.Join(item.Warnings, " "), "Codex, Cursor, Kiro and Antigravity may discover") {
			t.Fatal(item.Warnings)
		}
	}
	if _, err := reader.RenderSkill(t.Context(), items[0]); err == nil {
		t.Fatal("disabled bundle rendered")
	}
	if err := os.Symlink("cycle", filepath.Join(base, "cycle")); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.Skills(t.Context(), scope); err == nil {
		t.Fatal("cycle accepted")
	}
}

func TestChangedPolicyRequiresReview(t *testing.T) {
	home, repo, root := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("CODEX_HOME", home)
	write(t, repo, ".agents/skills/check/SKILL.md", "---\nname: check\ndescription: Test\n---\nReview.")
	args := []string{"--from", "codex", "--repo", repo, "--project", "demo", "--root", root}
	id := scan(t, args)[0].ID
	command := append(append([]string{"import"}, args...), id)
	transfer(t, 0, command...)
	write(t, home, "config.toml", "[[skills.config]]\nname='check'\nenabled=false\n")
	transfer(t, 1, command...)
}
