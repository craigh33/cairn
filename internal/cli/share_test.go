package cli_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/models"
)

func shareNote(project string) models.Memory {
	scope := models.Scope{Project: project}
	return models.Memory{Entry: models.Entry{
		ID: "reference", Kind: models.Note, Scope: scope, Path: scope.Prefix() + "/notes/reference.md",
		Source: models.Origin{Tool: "cairn", Format: "markdown"}, Revision: 1, Updated: time.Now().UTC(),
	}, Content: "Run unit tests before review."}
}

func TestShareGuidance(t *testing.T) {
	home := detectionHome(t)
	for _, tt := range []struct{ tool, client, project, personal string }{
		{"claude", "", ".claude/rules/cairn.md", ".claude/rules/cairn.md"},
		{"codex", "", "AGENTS.md", ".codex/AGENTS.md"},
		{"kiro", "v3", ".kiro/steering/cairn.md", ".kiro/steering/cairn-personal.md"},
		{"cursor", "", ".cursor/rules/cairn.mdc", ""},
		{"antigravity", "cli", ".agents/rules/cairn.md", ".gemini/config/rules/cairn.md"},
	} {
		t.Run(tt.tool, func(t *testing.T) {
			w := cli.Workspace{
				Tool:    tt.tool,
				Client:  tt.client,
				Root:    filepath.Join(home, ".cairn"),
				Project: "demo",
				Repo:    t.TempDir(),
			}
			checkShare(t, w, w.Repo, tt.project)
			w.Project, w.Repo = "", ""
			if tt.personal != "" {
				checkShare(t, w, home, tt.personal)
			} else if _, _, err := w.ShareMemory(t.Context(), shareNote("")); err == nil {
				t.Fatal("shared project guidance at home")
			}
		})
	}
}

func checkShare(t *testing.T, w cli.Workspace, base, name string) {
	t.Helper()
	note := shareNote(w.Project)
	path := filepath.Join(base, name)
	ctx, cancel := context.WithCancel(t.Context())
	review, warning, err := w.ShareMemory(ctx, note)
	cancel()
	if err != nil {
		t.Fatal(err)
	}
	if len(review.Files()) != 1 || review.Files()[0].Path != name || review.Destination != base {
		t.Fatal("wrong destination")
	}
	if name == "AGENTS.md" && !strings.Contains(warning, "shared") {
		t.Fatal("missing reader warning")
	}
	if _, err = os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("preview wrote guidance")
	}
	if err = review.Apply(); err != nil {
		t.Fatal(err)
	}
	again, _, err := w.ShareMemory(t.Context(), note)
	if err != nil || len(again.Files()) != 0 {
		t.Fatalf("repeat share changed the destination %v", err)
	}
	items, err := w.Discover(t.Context(), io.Discard)
	if err != nil || len(items) == 0 {
		t.Fatalf("discovery failed %v", err)
	}
	for _, item := range items {
		if item.Kind == models.Guidance && strings.Contains(string(item.Files[0].Data), note.Content) {
			return
		}
	}
	t.Fatal("missing active guidance")
}

func TestShareUpdate(t *testing.T) {
	home := detectionHome(t)
	w := cli.Workspace{Tool: "codex", Project: "demo", Repo: t.TempDir()}
	note := shareNote(w.Project)
	const name = "AGENTS.md"
	original := "Preserve custom instructions.\n"
	write(t, w.Repo, name, original)
	review, _, err := w.ShareMemory(t.Context(), note)
	if err != nil {
		t.Fatal(err)
	}
	if err = review.Apply(); err != nil {
		t.Fatal(err)
	}
	backups, err := os.ReadDir(filepath.Join(home, ".local", "state", "cairn", "backups"))
	if err != nil || len(backups) != 1 {
		t.Fatal("no backup")
	}
	note.Content = "Review all documentation."
	update, _, err := w.ShareMemory(t.Context(), note)
	if err != nil {
		t.Fatal(err)
	}
	data := string(update.Files()[0].Data)
	if !strings.HasPrefix(data, original) || !strings.Contains(data, note.Content) ||
		strings.Contains(data, "unit tests") {
		t.Fatal("unrelated text changed or duplicates")
	}
	write(t, w.Repo, name, strings.ReplaceAll(data, note.Content, "Native edits."))
	if update.Apply() == nil {
		t.Fatal("missed file drift")
	}
	if _, _, err = w.ShareMemory(t.Context(), note); err == nil {
		t.Fatal("overwrote edited block")
	}
}

func TestShareBoundaries(t *testing.T) {
	home := detectionHome(t)
	w := cli.Workspace{Tool: "codex", Project: "demo", Repo: t.TempDir()}
	note := shareNote(w.Project)
	reject := func(candidate models.Memory) {
		t.Helper()
		if _, _, err := w.ShareMemory(t.Context(), candidate); err == nil {
			t.Fatal("unsafe destination accepted")
		}
	}
	reject(shareNote("other"))
	reject(shareNote(""))
	sub := note
	sub.Scope.Directory = "docs"
	reject(sub)
	restricted := note
	restricted.Targets = []string{"claude"}
	reject(restricted)
	for _, body := range []string{"secret=example", "@include.md", "<!-- cairn:reference -->", "#[[file:settings]]"} {
		other := note
		other.Content = body
		reject(other)
	}
	preview, _, err := w.ShareMemory(t.Context(), note)
	if err != nil {
		t.Fatal(err)
	}
	write(t, w.Repo, "AGENTS.override.md", "Do something else.")
	if preview.Apply() == nil {
		t.Fatal("ignored new override")
	}
	reject(note)
	w.Repo = home
	reject(note)
	w.Repo, w.Project = "", ""
	t.Setenv("CODEX_HOME", t.TempDir())
	reject(shareNote(""))
}

func TestShareLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires directory links")
	}
	detectionHome(t)
	w := cli.Workspace{Tool: "claude", Project: "demo", Repo: t.TempDir()}
	note := shareNote(w.Project)
	preview, _, err := w.ShareMemory(t.Context(), note)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(t.TempDir(), filepath.Join(w.Repo, ".claude")); err != nil {
		t.Fatal(err)
	}
	if preview.Apply() == nil {
		t.Fatal("missed late symlink")
	}
	if _, _, err = w.ShareMemory(t.Context(), note); err == nil {
		t.Fatal("accepted linked provider path")
	}
}

func TestShareProjectDoesNotWriteToPersonalProfile(t *testing.T) {
	home := detectionHome(t)
	repo := filepath.Join(home, ".codex")
	if err := os.Mkdir(repo, 0700); err != nil {
		t.Fatal(err)
	}
	w := cli.Workspace{Tool: "codex", Project: "demo", Repo: repo}
	if _, _, err := w.ShareMemory(t.Context(), shareNote(w.Project)); err == nil {
		t.Fatal("project guidance would leak to all projects")
	}
}

func TestShareRespectsProviderControls(t *testing.T) {
	detectionHome(t)
	for _, tt := range []struct{ tool, client, name, existing string }{
		{"claude", "", ".claude/rules/cairn.md", "---\npaths: ['src/*.go']\n---\nGo only."},
		{"cursor", "", ".cursor/rules/cairn.mdc", "---\nalwaysApply: false\n---\nManual note."},
		{"kiro", "v3", ".kiro/steering/cairn.md", "---\ninclusion: manual\n---\nRead on request."},
		{"antigravity", "cli", ".agents/rules.json", `{"exclude":["cairn.md"]}`},
	} {
		t.Run(tt.tool, func(t *testing.T) {
			w := cli.Workspace{Tool: tt.tool, Client: tt.client, Project: "demo", Repo: t.TempDir()}
			write(t, w.Repo, tt.name, tt.existing)
			if _, _, err := w.ShareMemory(t.Context(), shareNote(w.Project)); err == nil {
				t.Fatal("ignored provider controls")
			}
		})
	}
}
