package cli_test

import (
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/models"
)

func managedRecord(t *testing.T, w cli.Workspace, native string) models.Artifact {
	t.Helper()
	found, err := w.Discover(t.Context(), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range found {
		if item.Extensions["native.path"] == native {
			item.Revision, item.Updated = 1, time.Now().UTC()
			item.Extensions["cairn.managed"] = w.Tool
			return item
		}
	}
	t.Fatalf("did not discover %s", native)
	return models.Artifact{}
}

func rejectManaged(t *testing.T, w cli.Workspace, item models.Artifact) {
	t.Helper()
	if files, err := w.ManagedFiles(t.Context(), item); err == nil || len(files) != 0 {
		t.Fatalf("unexpected %s preview of %s", w.Tool, item.Extensions["native.path"])
	}
}

func TestManagedFilesProject(t *testing.T) {
	detectionHome(t)
	source, dest := t.TempDir(), t.TempDir()
	cases := []struct{ tool, client, name, data string }{
		{"claude", "", "CLAUDE.md", "Build before testing"},
		{"codex", "", "AGENTS.md", "Run tests"},
		{"claude", "", ".claude/rules/docs.md", "---\npaths: ['docs/*.md']\n---\nCheck spelling."},
		{"kiro", "v3", ".kiro/steering/start.md", "---\ninclusion: always\n---\nRead the guide."},
		{"antigravity", "cli", ".agents/rules/test.md", "---\ntrigger: always_on\n---\nRun tests."},
	}
	for _, tc := range cases {
		write(t, source, tc.name, tc.data)
	}
	for _, tc := range cases {
		w := cli.Workspace{Tool: tc.tool, Client: tc.client, Repo: source, Project: "demo"}
		item := managedRecord(t, w, tc.name)
		for _, dir := range []string{source, dest} {
			w.Repo, w.Client = dir, ""
			files, err := w.ManagedFiles(t.Context(), item)
			if err != nil || len(files) != 1 || files[0].Path != tc.name || string(files[0].Data) != tc.data {
				t.Fatalf("%s: incorrect proposal, err=%v", tc.name, err)
			}
		}
		if item.Kind == models.Conditional {
			item.Files[0].Data = []byte("---\npaths: ['*']\n---\nCheck spelling.")
			rejectManaged(t, w, item)
		}
	}
	if children, err := os.ReadDir(dest); err != nil || len(children) != 0 {
		t.Fatal("preview wrote to destination")
	}
}

func TestManagedFilesPersonal(t *testing.T) {
	home := detectionHome(t)
	write(t, home, ".claude/CLAUDE.md", "Test.")
	w := cli.Workspace{Tool: "claude"}
	item := managedRecord(t, w, ".claude/CLAUDE.md")
	item.Extensions["cairn.managed"] = "claude,codex"
	w.Tool = "codex"
	files, err := w.ManagedFiles(t.Context(), item)
	if err != nil || len(files) != 1 || files[0].Path != ".codex/AGENTS.md" {
		t.Fatalf("cross-provider proposal: %v", err)
	}
	write(t, home, files[0].Path, "Test.")
	codex := managedRecord(t, w, "AGENTS.md")
	files, err = w.ManagedFiles(t.Context(), codex)
	if err != nil || len(files) != 1 || files[0].Path != ".codex/AGENTS.md" {
		t.Fatalf("native proposal: %v", err)
	}
	w.Tool = "claude"
	files, err = w.ManagedFiles(t.Context(), codex)
	if err != nil || len(files) != 1 || files[0].Path != ".claude/CLAUDE.md" {
		t.Fatalf("cross-provider proposal: %v", err)
	}
	w.Tool = "codex"
	t.Setenv("CODEX_HOME", t.TempDir())
	rejectManaged(t, w, item)
}

func TestManagedFilesRejectsUnsafeChanges(t *testing.T) {
	home := detectionHome(t)
	w := cli.Workspace{Tool: "claude", Repo: t.TempDir(), Project: "demo", Root: t.TempDir()}
	write(t, w.Repo, "CLAUDE.md", "Test.")
	item := managedRecord(t, w, "CLAUDE.md")
	for _, change := range []func(*models.Artifact){
		func(a *models.Artifact) { a.Kind = models.Note },
		func(a *models.Artifact) { a.Revision = 0 },
		func(a *models.Artifact) { a.Files = nil },
		func(a *models.Artifact) { a.Files = []models.File{{Path: "test", Data: []byte("token=private")}} },
		func(a *models.Artifact) { a.Files = []models.File{{Path: "test", Data: []byte("@other.md")}} },
		func(a *models.Artifact) { a.Targets = []string{"codex"} },
	} {
		candidate := item
		change(&candidate)
		rejectManaged(t, w, candidate)
	}
	for _, dir := range []string{"", home, w.Root} {
		other := w
		other.Repo = dir
		rejectManaged(t, other, item)
	}
	cursor := w
	cursor.Tool = "cursor"
	rejectManaged(t, cursor, item)
	w.Tool = "codex"
	write(t, home, ".codex/config.toml", "project_doc_max_bytes = 3")
	rejectManaged(t, w, item)
	write(t, home, ".codex/config.toml", "project_doc_max_bytes = 42")
	write(t, w.Repo, "AGENTS.override.md", "Override")
	rejectManaged(t, w, item)
	override := managedRecord(t, w, "AGENTS.override.md")
	w.Repo = t.TempDir()
	rejectManaged(t, w, override)
	w.Tool = "claude"
	rejectManaged(t, w, override)
	write(t, w.Repo, "AGENTS.md", "Fallback")
	rejectManaged(t, w, item)
}

func TestManagedFilesSkill(t *testing.T) {
	home := detectionHome(t)
	w := cli.Workspace{Tool: "claude"}
	const dir = ".claude/skills/check"
	write(
		t,
		home,
		dir+"/SKILL.md",
		"---\nname: check\ndescription: Check docs\ndisable-model-invocation: true\n---\nReview.",
	)
	write(t, home, dir+"/references/guide.md", "Guide")
	item := managedRecord(t, w, dir)
	files, err := w.ManagedFiles(t.Context(), item)
	if err != nil || len(files) != 2 || files[1].Path != dir+"/references/guide.md" {
		t.Fatalf("skill bundle: %v", err)
	}
	w.Tool = "codex"
	files, err = w.ManagedFiles(t.Context(), item)
	if err != nil || len(files) != 3 || files[2].Path != ".agents/skills/check/agents/openai.yaml" {
		t.Fatalf("missing manual policy: %v", err)
	}
	write(t, home, ".codex/config.toml", "[[skills.config]]\nname='check'\nenabled=false\n")
	rejectManaged(t, w, item)
	write(t, home, ".codex/config.toml", "[[skills.config]]\nname='check'\nenabled=true\n")
	if err = os.Symlink(t.TempDir(), filepath.Join(home, ".agents")); err != nil {
		t.Skip(err)
	}
	rejectManaged(t, w, item)
	w.Tool = "claude"
	item.Activation = "disabled"
	rejectManaged(t, w, item)
}

func TestManagedFilesClaudeProjectLocation(t *testing.T) {
	detectionHome(t)
	w := cli.Workspace{Tool: "claude", Project: "demo", Repo: t.TempDir()}
	const name = ".claude/CLAUDE.md"
	write(t, w.Repo, name, "Build before testing")
	item := managedRecord(t, w, name)
	for _, dir := range []string{w.Repo, t.TempDir()} {
		w.Repo = dir
		files, err := w.ManagedFiles(t.Context(), item)
		if err != nil || len(files) != 1 || files[0].Path != name {
			t.Fatalf("Claude project location changed, err=%v", err)
		}
	}
	write(t, w.Repo, "CLAUDE.md", "Competing instructions")
	rejectManaged(t, w, item)
	w.Tool = "codex"
	rejectManaged(t, w, item)
}
