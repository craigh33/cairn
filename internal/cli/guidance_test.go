package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/claude"
	"github.com/craigh33/cairn/pkg/provider/codex"
)

func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "cairn-home-*")
	if err != nil {
		panic(err)
	}
	if err := os.Setenv("HOME", home); err != nil {
		panic(err)
	}
	if err := os.Setenv("CODEX_HOME", filepath.Join(home, "custom")); err != nil {
		panic(err)
	}
	code := m.Run()
	if err := os.RemoveAll(home); err != nil {
		panic(err)
	}
	os.Exit(code)
}

func TestCodexProfile(t *testing.T) {
	t.Parallel()
	root, home := t.TempDir(), t.TempDir()
	write(t, home, "config.toml", `project_root_markers = ["root"]
project_doc_fallback_filenames = ["TEAM.md", "ALT.md"]
project_doc_max_bytes = 5`)
	write(t, home, "AGENTS.md", "global")
	write(t, home, "AGENTS.override.md", "   ")
	write(t, root, "AGENTS.md", "unrelated")
	write(t, root, "sub/root", "")
	write(t, root, "sub/TEAM.md", "abcd")
	write(t, root, "sub/ALT.md", "ignored")
	write(t, root, "sub/api/AGENTS.override.md", "é")
	write(t, root, "sub/api/AGENTS.md", "ignored")
	write(t, root, "sub/other/AGENTS.md", "ignored")
	reader := codex.New(root).WithHome(home)
	personal, err := reader.Instructions(t.Context(), models.Scope{})
	if err != nil || len(personal) != 1 || len(personal[0].Warnings) != 1 ||
		string(personal[0].Files[0].Data) != "global" {
		t.Fatal(personal, err)
	}
	scope := models.Scope{Project: "demo", Directory: "sub/api"}
	docs, err := reader.Instructions(t.Context(), scope)
	if err != nil || len(docs) != 2 || docs[0].Scope.Directory != "sub" || len(docs[1].Warnings) != 2 ||
		string(docs[1].Files[0].Data) != "é" {
		t.Fatal(docs, err)
	}
	if err := os.Remove(filepath.Join(root, "sub/root")); err != nil {
		t.Fatal(err)
	}
	docs, err = reader.Instructions(t.Context(), scope)
	if err != nil || len(docs) != 1 || docs[0].Scope != scope {
		t.Fatal(docs, err)
	}
}

func TestClaudeScopes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, dir, "CLAUDE.md", "@AGENTS.md")
	write(t, dir, "CLAUDE.local.md", "private")
	write(t, dir, "AGENTS.md", "fallback")
	write(t, dir, "sub/.claude/rules/tests/go.md", "---\npaths: ['**/*.go']\n---\nTest changes.")
	opts := []string{"scan", "--from", "claude", "--project", "demo", "--repo", dir, "--directory", "sub", "--json"}
	result := transfer(t, 0, opts...)
	var items []models.Artifact
	if json.Unmarshal([]byte(result), &items) != nil || len(items) != 2 || len(items[0].Warnings) != 3 ||
		items[1].Scope.Directory != "sub" ||
		items[1].Activation != `["**/*.go"]` {
		t.Fatal(result)
	}
	write(t, dir, "sub/.claude/rules/tests/go.md", "---\npaths: [false]\n---\nUnsafe")
	rejected := items[1].ID
	result = transfer(t, 0, opts...)
	if json.Unmarshal([]byte(result), &items) != nil || len(items) != 1 || items[0].Kind != models.Guidance {
		t.Fatal("expected only the valid instruction", result)
	}
	opts[0] = "import"
	transfer(t, 1, append(opts, rejected)...)
}

func TestClaudeTopics(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	reader := claude.New(root)
	write(t, root, "first.md", "one")
	write(t, root, "second.md", "two")
	write(t, root, "transcript.jsonl", "unrelated")
	if _, _, err := reader.Topics(t.Context(), ""); err == nil {
		t.Fatal("ambiguous mapping")
	}
	first, issues, err := reader.Topics(t.Context(), "demo")
	if err != nil || len(first) != 2 || len(issues) != 1 {
		t.Fatal(first, issues, err)
	}
	write(t, root, "MEMORY.md", "Prose\n[topic](first.md)\n[missing](missing.md)")
	items, issues, err := reader.Topics(t.Context(), "demo")
	if err != nil || len(items) != 2 || len(issues) != 2 || items[0].ID != first[0].ID ||
		items[0].Extensions["claude.index"] != "linked" ||
		len(items[1].Warnings) == 0 {
		t.Fatal(items, issues, err)
	}
	for range 2 {
		checkout := t.TempDir()
		transfer(
			t,
			0,
			"import",
			"--memory-dir",
			root,
			"--from",
			"claude",
			"--project",
			"demo",
			"--root",
			checkout,
			items[0].ID,
		)
		data, err := os.ReadFile(filepath.Join(checkout, "cairn.json"))
		if err != nil || !strings.Contains(string(data), `"kind": "note"`) || strings.Contains(string(data), root) {
			t.Fatal(string(data), err)
		}
	}
	if err := os.Symlink(filepath.Join(t.TempDir(), "escape"), filepath.Join(root, "link.md")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := reader.Topics(t.Context(), "demo"); err == nil {
		t.Fatal("linked topic")
	}
}

func TestGeneratedMemory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	reader := codex.New(t.TempDir()).WithHome(home)
	stores, err := reader.MemoryStores()
	if err != nil || len(stores) > 0 {
		t.Fatal(stores, err)
	}
	for i, name := range []string{"memories", "memories_v2"} {
		write(t, home, name+"/private.md", "SYNTHETIC_PRIVATE_MARKER")
		stores, err = reader.MemoryStores()
		if err != nil || len(stores) != i+1 {
			t.Fatal(stores, err)
		}
		alias := filepath.Join(t.TempDir(), "alias")
		if err := os.Symlink(filepath.Join(home, name), alias); err != nil {
			t.Fatal(err)
		}
		transfer(t, 1, "scan", "--file", filepath.Join(alias, "private.md"))
	}
	if data := transfer(t, 0, "scan", "--from", "codex"); data != "" {
		t.Fatal("unexpected inventory")
	}
	write(t, home, "excerpt.md", "reviewed text")
	checkout := t.TempDir()
	opts := []string{
		"--from",
		"codex",
		"--file",
		filepath.Join(home, "excerpt.md"),
		"--project",
		"demo",
		"--root",
		checkout,
	}
	id := strings.Fields(transfer(t, 0, append([]string{"scan"}, opts...)...))[0]
	args := append(append([]string{"import"}, opts...), id)
	transfer(t, 0, args...)
	if transfer(t, 0, args...) != "" {
		t.Fatal("repeat changed files")
	}
	raw, err := os.ReadFile(filepath.Join(checkout, "cairn.json"))
	if err != nil || !strings.Contains(string(raw), `"tool": "codex"`) || strings.Contains(string(raw), "MARKER") {
		t.Fatal("unsafe manifest")
	}
	for _, name := range stores {
		data, err := os.ReadFile(filepath.Join(home, name, "private.md"))
		if err != nil || string(data) != "SYNTHETIC_PRIVATE_MARKER" {
			t.Fatal("generated data was changed")
		}
	}
}

func TestEmptyProjectOverride(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	write(t, repo, "AGENTS.md", "hidden")
	reader := codex.New(repo).WithHome(t.TempDir())
	for _, content := range []string{"", "   "} {
		write(t, repo, "AGENTS.override.md", content)
		items, err := reader.Instructions(t.Context(), models.Scope{Project: "demo"})
		if err == nil || len(items) != 0 || !strings.Contains(err.Error(), "empty project candidate") {
			t.Fatal(items, err)
		}
	}
}
