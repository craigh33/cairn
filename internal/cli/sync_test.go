package cli_test

import (
	"bytes"
	"context"
	"database/sql"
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

func runRefresh(t *testing.T) cli.SyncReport {
	t.Helper()
	var out, diag bytes.Buffer
	cmd := cli.Command("test", &out, &diag, func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
		return sqlite.Open(ctx, cfg.Database)
	}, nil)
	cmd.SetArgs([]string{"sync", "--json"})
	if err := cmd.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err, diag.String())
	}
	var summary cli.SyncReport
	if json.Unmarshal(out.Bytes(), &summary) != nil || strings.Contains(out.String(), "SYNTHETIC_PRIVATE") ||
		strings.Contains(out.String(), os.Getenv("HOME")) {
		t.Fatal("unexpected sync report")
	}
	return summary
}

func TestSyncEmptyTarget(t *testing.T) {
	home, _ := switchHome(t)
	write(t, home, ".claude/projects/one/memory/topic.md", "New topic")
	runProject(t, 1, "sync", "--to=")
	if result := runRefresh(t); result.New != 1 {
		t.Fatal(result)
	}
}

func TestAutoPortableAndNative(t *testing.T) {
	home := detectionHome(t)
	t.Setenv("CAIRN_DATABASE", "")
	t.Setenv("CAIRN_DRIVER", "")
	root := filepath.Join(home, ".cairn")
	write(t, home, ".claude/projects/one/memory/notes.md", "SYNTHETIC_PRIVATE Claude")
	write(t, home, ".codex/memories/MEMORY.md", "Never import generated memory")
	write(t, home, ".kiro/memories/private.md", "Never import generated memory")
	write(t, home, ".cairn/settings.toml", "version = 1\nproviders = ['codex']\n")
	a := machine(t)
	id := strings.Fields(a(0, "add", "--project", "one", "SYNTHETIC_PRIVATE first"))[0]
	a(0, "push", "--root", root, id)
	if result := runRefresh(t); result.New != 1 || result.Skipped != 0 {
		t.Fatal(result)
	}
	a(0, "update", "--revision", "1", id, "SYNTHETIC_PRIVATE second")
	a(0, "push", "--root", root, id)
	write(t, home, ".cairn/settings.toml", "version = 1\n")
	if result := runRefresh(t); result.New != 0 || result.Updated != 1 {
		t.Fatal(result)
	}
	write(t, home, ".cairn/settings.toml", "version = 1\nproviders = ['claude']\n")
	if result := runRefresh(t); result.New != 1 || result.Unchanged != 1 {
		t.Fatal(result)
	}
	if result := runRefresh(t); result.Unchanged != 2 || result.New != 0 {
		t.Fatal(result)
	}
	write(t, root, "cairn.json", "invalid")
	if result := runRefresh(t); result.Skipped != 1 || result.Unchanged != 1 {
		t.Fatal(result)
	}
	if data, err := os.ReadFile(filepath.Join(root, "cairn.json")); err != nil || string(data) != "invalid" {
		t.Fatal("replaced invalid library")
	}
}

func TestSyncClaudeFilters(t *testing.T) {
	home, _ := switchHome(t)
	projects := filepath.Join(home, ".claude", "projects")
	write(t, projects, "-garden/memory/topic.md", "Garden topic")
	dir := filepath.Join(projects, "-orchard", "memory")
	write(t, dir, "MEMORY.md", "Orchard index")
	runProject(t, 0, "sync", "--to", "codex", "--claude-topics", "--apply")
	prefs := checkSyncProviders(t, "codex")
	items, err := cli.FilterCandidates(t.Context(), prefs, switchStore, "codex")
	if err != nil || len(items) != 2 {
		t.Fatal(items, err)
	}
	var project, entry string
	before := startWithStore(t, "codex", switchStore)
	for _, item := range items {
		if !strings.Contains(before, item.Note.Content) {
			t.Fatal("missing Claude note")
		}
		switch item.Note.Content {
		case "Garden topic":
			project = item.Note.Scope.Project
		case "Orchard index":
			entry = item.Note.ID
		}
	}
	runProject(t, 0, "filters", "codex", "--project", project, "--entry", entry, "--apply")
	write(t, home, ".claude/settings.json", `{"autoMemoryDirectory":"~/.claude/projects/-garden/MEMORY"}`)
	index, alias := filepath.Join(dir, "MEMORY.md"), filepath.Join(dir, "memory.md")
	if err := os.Link(index, alias); os.IsExist(err) {
		if err = os.Rename(index, alias); err != nil {
			t.Fatal(err)
		}
	} else if err != nil {
		t.Skip("hard links unavailable")
	}
	result := runRefresh(t)
	for _, open := range []cli.OpenStore{switchStore, unavailable} {
		got := startWithStore(t, "codex", open)
		if strings.Contains(got, "Garden topic") || strings.Contains(got, "Orchard index") {
			t.Fatal("excluded Claude memory returned")
		}
	}
	if result.New != 0 || result.ClaudeTopics != 2 {
		t.Fatal(result)
	}
}

func TestSyncClaudeCustomDirectory(t *testing.T) {
	home, _ := switchHome(t)
	write(t, home, "ClaudeMemory/topic.md", "Private topic")
	write(t, home, ".claude/settings.json", `{"autoMemoryDirectory":"~/ClaudeMemory"}`)
	runProject(t, 0, "sync", "--to", "codex", "--claude-topics", "--apply")
	prefs := checkSyncProviders(t, "codex")
	items, err := cli.FilterCandidates(t.Context(), prefs, switchStore, "codex")
	if err != nil || len(items) != 1 {
		t.Fatal(items, err)
	}
	var note models.Memory
	for _, item := range items {
		note = item.Note
	}
	runProject(t, 0, "filters", "codex", "--project", note.Scope.Project, "--entry", note.ID, "--apply")
	write(t, home, ".claude/settings.json", `{"autoMemoryDirectory":"~/claudememory"}`)
	err = os.Mkdir(filepath.Join(home, "claudememory"), 0o700)
	if err == nil {
		write(t, home, "claudememory/topic.md", "Independent topic")
		if result := runRefresh(t); result.New != 1 {
			t.Fatal(result)
		}
		got := startWithStore(t, "codex", switchStore)
		if !strings.Contains(got, "Independent topic") || strings.Contains(got, "Private topic") {
			t.Fatal("distinct directories shared an identity")
		}
		return
	}
	if !os.IsExist(err) {
		t.Fatal(err)
	}
	if result := runRefresh(t); result.New != 0 || result.ClaudeTopics != 1 || len(result.Conflicts) != 0 {
		t.Fatal(result)
	}
	write(t, home, "claudememory/topic.md", "Edited private topic")
	if result := runRefresh(t); result.New != 0 || result.Updated != 1 || len(result.Conflicts) != 0 {
		t.Fatal(result)
	}
	if privateVersion(t, note.ID).Content != "Edited private topic" {
		t.Fatal("edit lost the original identity")
	}
	runProject(t, 0, "switch", "codex", "--on-start", "--project", note.Scope.Project, "--apply")
	write(t, home, "claudememory/topic.md", "Project topic")
	runProject(t, 0, "agent", "session-start", "codex")
	if privateVersion(t, note.ID).Content != "Project topic" {
		t.Fatal("project refresh did not use the original scope")
	}
	for _, open := range []cli.OpenStore{switchStore, unavailable} {
		if got := startWithStore(t, "codex", open); strings.Contains(got, "topic") {
			t.Fatal("excluded custom memory returned")
		}
	}
}

func TestSyncClaudeAliases(t *testing.T) {
	home, _ := switchHome(t)
	old, current := filepath.Join(home, "old"), filepath.Join(home, "current")
	write(t, old, "memory/topic.md", "Original")
	write(t, home, ".claude/settings.json", `{"autoMemoryDirectory":"~/old/memory"}`)
	if report := runRefresh(t); report.New != 1 {
		t.Fatal(report)
	}
	if err := os.Rename(old, current); err != nil {
		t.Fatal(err)
	}
	write(t, home, ".claude/settings.json", `{"autoMemoryDirectory":"~/current/memory"}`)
	if report := runRefresh(t); report.New != 1 {
		t.Fatal(report)
	}
	project := "claude-custom-" + models.StableID("claude", models.Scope{}, filepath.Join(current, "memory"))[:8]
	runProject(t, 0, "switch", "codex", "--on-start", "--project", project, "--apply")
	// Reproduce two legacy root spellings even on case-sensitive volumes.
	if err := os.Symlink(current, old); err != nil {
		t.Skip("directory links unavailable")
	}
	write(t, current, "memory/topic.md", "Changed")
	if report := runRefresh(t); report.ClaudeTopics != 0 || report.Updated != 0 {
		t.Fatal(report)
	}
	runProject(t, 0, "agent", "session-start", "codex")
	if got := runProject(t, 0, "memory", "list", "--project", project); !strings.Contains(got, "Original") {
		t.Fatal("startup refreshed an ambiguous source", got)
	}
	if err := os.Remove(old); err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "agent", "session-start", "codex")
	if got := runProject(t, 0, "memory", "list", "--project", project); !strings.Contains(got, "Changed") {
		t.Fatal("startup did not resume after resolving the ambiguity", got)
	}
}

func TestSyncAfterLibraryMove(t *testing.T) {
	home, _ := switchHome(t)
	root, moved := filepath.Join(home, ".cairn"), filepath.Join(home, "moved")
	id := strings.Fields(runProject(t, 0, "memory", "add", "--project", "garden", "original"))[0]
	runProject(t, 0, "memory", "push", id)
	runProject(t, 0, "memory", "update", "--revision", "1", id, "private edit")
	runProject(t, 0, "memory", "delete", "--revision", "2", id)
	if err := os.Rename(root, moved); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CAIRN_ROOT", moved)

	for range 2 {
		if r := runRefresh(t); r.New != 0 || r.Unchanged != 1 || len(r.Conflicts) != 0 {
			t.Fatal("unchanged copy did not stay deleted", r)
		}
	}
	runProject(t, 1, "memory", "show", id)
	runProject(t, 1, "memory", "pull", id)

	// The same portable copy is still a new note in a fresh database.
	t.Setenv("CAIRN_DATABASE", filepath.Join(home, "fresh.sqlite"))
	if r := runRefresh(t); r.New != 1 || privateVersion(t, id).Content != "original" {
		t.Fatal("fresh restore failed", r)
	}
}

func TestSyncPreservesLegacyDeletion(t *testing.T) {
	home := privateHome(t)
	path, root := filepath.Join(home, "legacy.sqlite"), filepath.Join(home, ".cairn")
	t.Setenv("CAIRN_DATABASE", path)
	n := legacyMemoryStore(t, path, root)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	// Version 0.1.0 kept only the checkout fingerprint after deletion.
	if _, err = db.ExecContext(t.Context(), "DELETE FROM cairn_notes WHERE id=$1", n.ID); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(home, "moved")
	if err = os.Rename(root, moved); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CAIRN_ROOT", moved)
	if r := runRefresh(t); r.New != 0 || r.Unchanged != 1 || len(r.Conflicts) != 0 {
		t.Fatal("upgrading a moved library restored a deletion", r)
	}
	runProject(t, 1, "memory", "show", n.ID)
}
