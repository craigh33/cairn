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
