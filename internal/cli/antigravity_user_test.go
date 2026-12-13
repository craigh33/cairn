package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAntigravityPersonalPriority(t *testing.T) {
	t.Parallel()
	repo, root := t.TempDir(), t.TempDir()
	const config = "repo/.gemini/config.json"
	write(t, repo, "repo/.git", "worktree")
	write(t, repo, config, `{"personal_customization_dir":"people/{user}"}`)
	write(t, repo, "repo/people/alex/.agents/rules.json", `{"entries":[{"path":"docs"}]}`)
	write(t, repo, "repo/docs/check.md", "---\ntrigger: manual\n---\nCheck")
	write(t, repo, "repo/people/alex/.agents/AGENTS.md", "Personal")
	write(t, repo, "repo/people/other/.agents/AGENTS.md", "Unrelated")
	write(t, repo, "repo/AGENTS.md", "Shared")
	for _, dir := range []string{"repo", "repo/people/alex"} {
		write(t, repo, dir+"/.agents/skills/review/SKILL.md", "---\ndescription: Example\n---\n"+dir)
	}
	opts := []string{
		"--from",
		"antigravity",
		"--client",
		"cli",
		"--project",
		"demo",
		"--repo",
		repo,
		"--directory",
		"repo/api",
		"--root",
		root,
		"--antigravity-user",
		"alex",
	}
	items := scan(t, opts)
	if len(items) != 5 || items[1].Activation != "manual" || items[0].Scope.Directory != "repo" {
		t.Fatal(items)
	}
	if !strings.Contains(strings.Join(items[4].Warnings, " "), "people/alex/.agents/skills/review") {
		t.Fatal("no priority warning")
	}
	args := append([]string{"import"}, opts...)
	for _, index := range []int{0, 1, 3} {
		transfer(t, 1, append(args, items[index].ID)...)
	}
	transfer(t, 0, append(args, items[4].ID)...)
	manifest, err := os.ReadFile(filepath.Join(root, "cairn.json"))
	if err != nil || strings.Contains(string(manifest), "alex") {
		t.Fatal("personal path leaked")
	}
}

func TestAntigravityPersonalBoundary(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	for _, dir := range []string{"../outside", "/absolute", ".codex/memories", "people/{other}"} {
		write(t, repo, ".gemini/config.json", `{"personal_customization_dir":"`+dir+`"}`)
		transfer(
			t,
			1,
			"scan",
			"--from",
			"antigravity",
			"--client",
			"app",
			"--project",
			"demo",
			"--repo",
			repo,
			"--antigravity-user",
			"alex",
		)
	}
}
