package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/models"
)

func transfer(t *testing.T, expected int, args ...string) string {
	t.Helper()
	var out, diagnostics bytes.Buffer
	code := cli.Execute(t.Context(), args, "dev", &out, &diagnostics, nil)
	if code != expected {
		t.Fatalf("exit %d: %s", code, diagnostics.String())
	}
	return out.String()
}

func TestPortableSkill(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ tool, dir, policy, extra string }{
		{"claude", ".claude", "disable-model-invocation: true", ""},
		{"codex", ".agents", "", "policy:\n  allow_implicit_invocation: false\n"},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			t.Parallel()
			repo, checkout := t.TempDir(), t.TempDir()
			source := filepath.Join(repo, tc.dir, "skills", "review")
			write(
				t,
				source,
				"SKILL.md",
				"---\nname: review\ndescription: Test review\n"+tc.policy+"\n---\nRead the checklist.",
			)
			write(t, source, "references/checklist.md", "Review the diff")
			write(t, source, "scripts/never.sh", "exit 1")
			if tc.extra != "" {
				write(t, source, "agents/openai.yaml", tc.extra)
			}
			opts := []string{"--from", tc.tool, "--project", "example", "--repo", repo, "--root", checkout, "--json"}
			data := transfer(t, 0, append([]string{"scan"}, opts...)...)
			var items []models.Artifact
			if json.Unmarshal([]byte(data), &items) != nil || len(items) != 1 || items[0].Activation != "manual" {
				t.Fatalf("inventory %s", data)
			}
			args := append([]string{"import"}, opts...)
			preview := transfer(t, 0, append(args, "--dry-run", items[0].ID)...)
			if entries, err := os.ReadDir(checkout); err != nil || len(entries) != 0 {
				t.Fatal("preview wrote files")
			}
			args = append(args, items[0].ID)
			if actual := transfer(t, 0, args...); actual != preview {
				t.Fatal("plan differed")
			}
			if repeat := transfer(t, 0, args...); repeat != "[]\n" {
				t.Fatal("non-empty repeat", repeat)
			}
			target := verifyAsset(t, checkout)
			write(t, target, "references/checklist.md", "manual edit")
			transfer(t, 1, args...)
		})
	}
}

func TestClaudeLinkedSkillScan(t *testing.T) {
	home := detectionHome(t)
	write(t, home, adoptionClaude, "Personal guidance.")
	write(t, home, ".claude/rules/tests.md", "---\npaths: ['**/*.go']\n---\nCheck the tests.")
	write(t, home, ".claude/skills/check/SKILL.md", adoptionSkill)
	write(t, home, ".agents/skills/example/SKILL.md", "SYNTHETIC_PRIVATE")
	if err := os.Symlink("../../.agents/skills/example", filepath.Join(home, ".claude/skills/example")); err != nil {
		t.Skip("symlinks unavailable")
	}
	var out, diagnostics bytes.Buffer
	args := []string{"scan", "--from", "claude", "--json"}
	if code := cli.Execute(t.Context(), args, "dev", &out, &diagnostics, nil); code != 0 {
		t.Fatalf("scan exit %d: %s", code, diagnostics.String())
	}
	var items []models.Artifact
	if err := json.Unmarshal(out.Bytes(), &items); err != nil || len(items) != 3 {
		t.Fatalf("expected guidance, rule and authored skill: %s", out.String())
	}
	if items[0].Kind != models.Guidance || items[1].Kind != models.Conditional || items[2].Kind != models.Bundle {
		t.Fatal("lost authored content")
	}
	if items[1].Activation != `["**/*.go"]` || items[2].Activation != "manual" {
		t.Fatal("lost path selector or invocation policy")
	}
	const warning = "Skipped Claude skill links (1). Review the original folders and scan their provider.\n" +
		"  .claude/skills/example · linked skill outside the scan or unavailable target\n"
	if diagnostics.String() != warning {
		t.Fatalf("expected a safe, actionable diagnostic: %q", diagnostics.String())
	}
	transfer(t, 0, "import", "--from", "claude", items[0].ID, items[1].ID, items[2].ID)
	if _, err := os.Stat(filepath.Join(home, ".cairn/personal/skills/check/SKILL.md")); err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, dir, name, data string) {
	t.Helper()
	file := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestReviewedNoteDoesNotExposePrivateContent(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, dir, "review.md", "password=synthetic-private-value")
	file := filepath.Join(dir, "review.md")
	data := transfer(t, 0, "scan", "--file", file)
	if strings.Contains(data, "synthetic-private-value") {
		t.Fatal("leaked note")
	}
	transfer(t, 1, "import", "--file", file, "--root", dir, strings.Fields(data)[0])
	if _, err := os.Stat(filepath.Join(dir, "cairn.json")); !os.IsNotExist(err) {
		t.Fatal("unexpected checkout")
	}
}

func verifyAsset(t *testing.T, checkout string) string {
	t.Helper()
	target := filepath.Join(checkout, "projects", "example", "skills", "review")
	if payload, err := os.ReadFile(
		filepath.Join(target, "references/checklist.md"),
	); err != nil ||
		string(payload) != "Review the diff" {
		t.Fatal("missing asset")
	}
	return target
}

func TestClaudePartialScan(t *testing.T) {
	home := detectionHome(t)
	write(t, home, adoptionClaude, "Personal guidance.")
	write(t, home, ".claude/rules/bad.md", "---\npaths: []\n---\nSkip me")
	write(t, home, ".claude/skills/check/SKILL.md", adoptionSkill)
	w := cli.Workspace{Tool: "claude", Root: filepath.Join(home, ".cairn")}
	var warnings bytes.Buffer
	items, err := w.Discover(t.Context(), &warnings)
	if err != nil || len(items) != 2 || !strings.Contains(warnings.String(), "Skipped Claude rules (1)") {
		t.Fatal(items, warnings.String(), err)
	}
	id := items[1].ID
	plan, err := w.Prepare(t.Context(), items, []string{id}, "", &warnings)
	if err != nil {
		t.Fatal(err)
	}
	defer plan.Release()
	write(t, home, ".claude/skills/check/SKILL.md", "No longer a skill")
	if err := plan.ApplyContext(t.Context()); err == nil {
		t.Fatal("saved a skill that became invalid after review")
	}
	transfer(t, 1, "import", "--from", "claude", id)
	transfer(t, 0, "import", "--from", "claude", items[0].ID)
}
