package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/sqlite"
	"github.com/craigh33/cairn/pkg/models"
)

func TestPortableRestore(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ from, to, doc, target, skills, policy string }{
		{"claude", "codex", "CLAUDE.md", "AGENTS.md", ".claude", "disable-model-invocation: true"},
		{"codex", "claude", "AGENTS.md", "CLAUDE.md", ".agents", ""},
	} {
		t.Run(tc.from, func(t *testing.T) {
			t.Parallel()
			repo, root, dest := t.TempDir(), t.TempDir(), t.TempDir()
			write(t, repo, tc.doc, "Keep a changelog.")
			skill := filepath.Join(repo, tc.skills, "skills/check")
			write(t, skill, "SKILL.md", "---\nname: check\ndescription: Check docs\n"+tc.policy+"\n---\nReview.")
			write(t, skill, "assets/a.txt", "test asset")
			if tc.from == "codex" {
				write(t, skill, "agents/openai.yaml", "policy:\n  allow_implicit_invocation: false\n")
			}
			source := []string{"--from", tc.from, "--root", root, "--repo", repo, "--project", "demo"}
			records := scan(t, source)
			ids := []string{records[0].ID, records[1].ID}
			transfer(t, 0, append(append([]string{"import"}, source...), ids...)...)
			rebuild(t, root, 2)
			if got := transfer(t, 0, "inventory", "--root", root); !strings.Contains(got, ids[1]) {
				t.Fatal(got)
			}
			verifyStage(t, tc.to, root, dest, ids)
			other := t.TempDir()
			write(t, other, tc.target, "user edit")
			transfer(
				t,
				1,
				"apply",
				"--to",
				tc.to,
				"--output",
				other,
				"--root",
				root,
				"--project",
				"demo",
				ids[1],
				ids[0],
			)
			if files, err := os.ReadDir(other); err != nil || len(files) != 1 {
				t.Fatal("partial write")
			}
			transfer(t, 1, "diff", "--to", tc.to, "--output", other, "--root", root, ids[0])
		})
	}
}

func scan(t *testing.T, args []string) []models.Artifact {
	t.Helper()
	data := transfer(t, 0, append([]string{"scan", "--json"}, args...)...)
	var records []models.Artifact
	if err := json.Unmarshal([]byte(data), &records); err != nil || len(records) < 1 {
		t.Fatal(err, data)
	}
	return records
}

func rebuild(t *testing.T, root string, want int) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "local.sqlite")
	open := func(ctx context.Context, _ config.Config) (*repository.Notes, error) { return sqlite.Open(ctx, file) }
	var out bytes.Buffer
	for range 2 {
		if cli.Execute(t.Context(), []string{"init", "--root", root}, "dev", &out, &out, open) != 0 {
			t.Fatal(out.String())
		}
	}
	db, err := sqlite.Open(t.Context(), file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	var count int
	if err := db.DB.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM cairn_index WHERE checkout=$1", root).
		Scan(&count); err != nil ||
		count != want {
		t.Fatal(count, err)
	}
}

func TestScopeAndFallback(t *testing.T) {
	t.Parallel()
	repo, root, dest := t.TempDir(), t.TempDir(), t.TempDir()
	rebuild(t, root, 0)
	write(t, repo, "CLAUDE.md", "Guidance")
	const rule = "sub/.claude/rules/go.md"
	const data = "---\npaths: ['**/*.go']\n---\nRun tests."
	write(t, repo, rule, data)
	opts := []string{"--from", "claude", "--repo", repo, "--root", root, "--project", "demo", "--directory", "sub"}
	items := scan(t, opts)
	transfer(t, 0, append(append([]string{"import"}, opts...), items[0].ID, items[1].ID)...)
	write(t, dest, "AGENTS.md", "Fallback")
	transfer(t, 1, "apply", "--root", root, "--to", "claude", "--project", "demo", "--output", dest, items[0].ID)
	transfer(t, 1, "apply", "--root", root, "--to", "codex", "--project", "demo", "--output", dest, items[1].ID)
	transfer(t, 0, "apply", "--root", root, "--to", "claude", "--project", "demo", "--output", dest, items[1].ID)
	if body, err := os.ReadFile(filepath.Join(dest, rule)); err != nil || string(body) != data {
		t.Fatal("changed scope or selector")
	}
}

func verifyStage(t *testing.T, to, root, dest string, ids []string) {
	t.Helper()
	options := []string{"--to", to, "--root", root, "--output", dest, "--json", "--project", "demo"}
	options = append(options, ids...)
	preview := transfer(t, 0, append([]string{"diff"}, options...)...)
	if entries, err := os.ReadDir(dest); err != nil || len(entries) > 0 {
		t.Fatal("preview changed staging")
	}
	if applied := transfer(t, 0, append([]string{"apply"}, options...)...); applied != preview {
		t.Fatal(applied, preview)
	}
	if repeat := transfer(t, 0, append([]string{"apply"}, options...)...); repeat != "[]\n" {
		t.Fatal(repeat)
	}
	result := scan(t, []string{"--from", to, "--repo", dest, "--project", "demo"})
	if len(result) != 2 || result[1].Activation != "manual" || len(result[1].Files) != 3 {
		t.Fatal(result)
	}
}

func TestPersonalRestore(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ tool, doc string }{{"claude", ".claude/CLAUDE.md"}, {"codex", ".codex/AGENTS.md"}} {
		root, dest := t.TempDir(), t.TempDir()
		write(t, root, "personal/instructions/test.md", "Under review")
		write(
			t,
			root,
			"cairn.json",
			`{"version":1,"entries":[{"id":"test","kind":"instruction","source":{"tool":"codex","format":"markdown"},"scope":{},"path":"personal/instructions/test.md","revision":1,"updated":"2026-12-12T00:00:00Z"}]}`,
		)
		args := []string{"apply", "--root", root, "--output", dest, "--to", tc.tool, "test"}
		transfer(t, 0, args...)
		if repeat := transfer(t, 0, args...); repeat != "" {
			t.Fatal(repeat)
		}
		if data, err := os.ReadFile(filepath.Join(dest, tc.doc)); err != nil || string(data) != "Under review" {
			t.Fatal(err)
		}
	}
}
