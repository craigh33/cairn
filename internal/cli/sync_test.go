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
