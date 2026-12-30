package cli_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeRoundTrips(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ tool, client, path, body string }{
		{"kiro", "v3", ".kiro/steering/example.md", "Always."},
		{"kiro", "v3", ".kiro/steering/match.md", "---\ninclusion: fileMatch\nfileMatchPattern: '*.go'\n---\nOnly Go."},
		{"kiro", "v3", ".kiro/steering/manual.md", "---\ninclusion: manual\n---\nManual."},
		{"kiro", "v3", ".kiro/steering/auto.md", "---\ninclusion: auto\nname: code\ndescription: Test changes\n---\nScoped."},
		{"antigravity", "app", ".agents/rules/first.md", "---\ntrigger: always_on\n---\nText."},
		{"antigravity", "cli", ".agents/rules/glob.md", "---\ntrigger: glob\nglob: '*.go'\n---\nTest."},
		{"antigravity", "app", ".agents/rules/manual.md", "---\ntrigger: manual\n---\nTest."},
		{"antigravity", "cli", ".agents/rules/model.md", "---\ntrigger: model_decision\ndescription: Examples\n---\nTest."},
		{"antigravity", "cli", "AGENTS.md", strings.Repeat("x", 24000)},
	} {
		t.Run(tc.tool+tc.path, func(t *testing.T) {
			t.Parallel()
			repo, root, dest := t.TempDir(), t.TempDir(), t.TempDir()
			write(t, repo, tc.path, tc.body)
			id := importOne(t, repo, root, tc.tool, tc.client)
			args := []string{
				"apply",
				"--root",
				root,
				"--output",
				dest,
				"--to",
				tc.tool,
				"--client",
				tc.client,
				"--project",
				"demo",
				id,
			}
			transfer(t, 0, args...)
			if transfer(t, 0, args...) != "" {
				t.Fatal("non-empty repeat")
			}
			data, err := os.ReadFile(filepath.Join(dest, tc.path))
			if err != nil || string(data) != tc.body {
				t.Fatal("changed bytes or path")
			}
			items := scan(t, []string{"--from", tc.tool, "--client", tc.client, "--repo", dest, "--project", "demo"})
			if items[0].ID != id {
				t.Fatal("identity changed")
			}
			write(t, dest, tc.path, "my edit")
			transfer(t, 1, args...)
		})
	}
}

func importOne(t *testing.T, repo, root, tool, client string) string {
	t.Helper()
	opts := []string{"--from", tool, "--client", client, "--repo", repo, "--project", "demo", "--root", root}
	items := scan(t, opts)
	transfer(t, 0, append(append([]string{"import"}, opts...), items[0].ID)...)
	return items[0].ID
}

func TestUnsupportedNativeModes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ tool, client, path, body string }{
		{"kiro", "v2", ".kiro/steering/manual.md", "---\ninclusion: manual\n---\nTest."},
		{"kiro", "v3", ".kiro/steering/reference.md", "Read #[[file:style.md]]"},
		{"antigravity", "cli", ".agents/rules/manual.md", "---\ntrigger: manual\n---\nTest."},
		{"antigravity", "app", "GEMINI.md", "@[external](../private.md)"},
		{"antigravity", "app", "GEMINI.md", strings.Repeat("x", 24001)},
		{"cursor", "editor", ".cursor/rules/manual.mdc", "---\nalwaysApply: false\ncustom: keep\n---\nManual"},
	} {
		repo, root, dest := t.TempDir(), t.TempDir(), t.TempDir()
		write(t, repo, tc.path, tc.body)
		id := importOne(t, repo, root, tc.tool, tc.client)
		args := []string{
			"--to",
			tc.tool,
			"--client",
			tc.client,
			"--root",
			root,
			"--output",
			dest,
			"--project",
			"demo",
			id,
		}
		if tc.tool == "cursor" {
			if !strings.Contains(transfer(t, 0, append([]string{"diff"}, args...)...), "custom: keep") {
				t.Fatal("lost native metadata")
			}
		}
		transfer(t, 1, append([]string{"apply"}, args...)...)
		if files, err := os.ReadDir(dest); err != nil || len(files) > 0 {
			t.Fatal("unsupported write")
		}
	}
}

func TestAntigravitySkill(t *testing.T) {
	t.Parallel()
	repo, root, dest := t.TempDir(), t.TempDir(), t.TempDir()
	const file = ".agents/skills/review-map/SKILL.md"
	fixture(t, repo, "antigravity/review-map.md", file)
	fixture(t, repo, "antigravity/legend.md", ".agents/skills/review-map/legend.md")
	id := importOne(t, repo, root, "antigravity", "app")
	args := []string{
		"apply",
		"--root",
		root,
		"--to",
		"antigravity",
		"--client",
		"app",
		"--output",
		dest,
		"--project",
		"demo",
		id,
	}
	transfer(t, 0, args...)
	data, err := os.ReadFile(filepath.Join(dest, file))
	if err != nil || !strings.Contains(string(data), "name: review-map") {
		t.Fatal("missing portable skill name")
	}
	write(t, dest, ".agents/workflows/review-map.md", "existing")
	transfer(t, 1, args...)
}

func TestAntigravityNestedOutput(t *testing.T) {
	t.Parallel()
	for _, client := range []string{"app", "cli"} {
		t.Run(client, func(t *testing.T) {
			t.Parallel()
			repo, root, dest := t.TempDir(), t.TempDir(), t.TempDir()
			const file = ".agents/skills/review-map/SKILL.md"
			fixture(t, repo, "antigravity/review-map.md", file)
			fixture(t, repo, "antigravity/legend.md", ".agents/skills/review-map/legend.md")
			id := importOne(t, repo, root, "antigravity", client)
			write(t, dest, ".git/HEAD", "ref: refs/heads/main")
			write(t, dest, ".agents/workflows/review-map.md", "existing")
			output := filepath.Join(dest, "services", "api")
			if err := os.MkdirAll(output, 0o700); err != nil {
				t.Fatal(err)
			}
			args := []string{"--root", root, "--to", "antigravity", "--client", client,
				"--output", output, "--project", "demo", id}
			transfer(t, 1, append([]string{"diff"}, args...)...)
			transfer(t, 1, append([]string{"apply"}, args...)...)
			if files, err := os.ReadDir(output); err != nil || len(files) != 0 {
				t.Fatal("wrote a skill over a parent workflow", files, err)
			}

			// A nested checkout starts its own workflow search.
			write(t, output, ".git", "gitdir: ../worktree")
			transfer(t, 0, append([]string{"apply"}, args...)...)
			if _, err := os.Stat(filepath.Join(output, file)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAntigravityNewOutput(t *testing.T) {
	t.Parallel()
	repo, root, dest := t.TempDir(), t.TempDir(), t.TempDir()
	const skill = ".agents/skills/review/SKILL.md"
	write(t, repo, skill, "---\nname: review\ndescription: Review\n---\nCheck.")
	id := importOne(t, repo, root, "antigravity", "app")
	write(t, dest, ".git", "worktree")
	output := filepath.Join(dest, "new")
	stage := func(want int, action, dir string) {
		t.Helper()
		transfer(t, want, action, "--root", root, "--to", "antigravity", "--client", "app",
			"--output", dir, "--project", "demo", id)
	}
	stage(0, "diff", output)
	if _, err := os.Stat(output); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("preview created output", err)
	}
	write(t, dest, ".agents/workflows/review.md", "existing")
	stage(1, "diff", output)
	stage(1, "apply", output)
	if _, err := os.Stat(output); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("collision created output", err)
	}
	write(t, dest, "nested/.git/HEAD", "ref: refs/heads/main")
	nested := filepath.Join(dest, "nested", "new")
	stage(0, "apply", nested)
	if _, err := os.Stat(filepath.Join(nested, skill)); err != nil {
		t.Fatal(err)
	}
}

func TestUnexpectedBundleChanges(t *testing.T) {
	t.Parallel()
	repo, root, dest := t.TempDir(), t.TempDir(), t.TempDir()
	const source = ".claude/skills/sample/"
	const skill = "---\nname: sample\ndescription: Check a document\n---\nReview."
	write(t, repo, source+"SKILL.md", skill)
	write(t, repo, source+"run.sh", "exit 1")
	id := importOne(t, repo, root, "claude", "")
	args := []string{"apply", "--root", root, "--to", "codex", "--output", dest, "--project", "demo", id}
	transfer(t, 0, args...)
	const folder = ".agents/skills/sample/"
	write(t, dest, folder+"unreviewed.md", "Unexpected")
	transfer(t, 1, args...)
	if err := os.Remove(filepath.Join(dest, folder, "unreviewed.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dest, folder, "run.sh"), 0o700); err != nil {
		t.Fatal(err)
	}
	transfer(t, 1, args...)
	if err := os.Remove(filepath.Join(repo, source, "run.sh")); err != nil {
		t.Fatal(err)
	}
	transfer(t, 1, "import", "--root", root, "--from", "claude", "--repo", repo, "--project", "demo", id)
	write(
		t,
		root,
		"projects/demo/skills/sample/SKILL.md",
		strings.Replace(skill, "description:", "disable-model-invocation: true\ndescription:", 1),
	)
	transfer(t, 1, "diff", "--root", root, "--to", "codex", "--output", t.TempDir(), "--project", "demo", id)
}
