package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/postgres"
	"github.com/craigh33/cairn/internal/repository/sqlite"
	"github.com/craigh33/cairn/pkg/models"
)

type summary struct {
	DryRun       bool     `json:"dry_run"`
	New          int      `json:"new"`
	Saved        int      `json:"saved"`
	Unchanged    int      `json:"unchanged"`
	Skipped      int      `json:"skipped"`
	IDs          []string `json:"ids"`
	DuplicateIDs []string `json:"duplicate_ids"`
}

func testStore(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
	if cfg.Driver == "postgres" {
		if cfg.ReadOnly {
			return postgres.Preview(ctx, cfg.Database)
		}
		return postgres.Open(ctx, cfg.Database)
	}
	if cfg.ReadOnly {
		return sqlite.Preview(ctx, cfg.Database)
	}
	return sqlite.Open(ctx, cfg.Database)
}

func privateHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, k := range []string{"CAIRN_DATABASE", "CAIRN_DRIVER", "CAIRN_ROOT", "CODEX_HOME", "CLAUDE_CONFIG_DIR"} {
		t.Setenv(k, "")
	}
	return home
}

func execute(t *testing.T, open cli.OpenStore, want int, args ...string) string {
	t.Helper()
	var out, diag bytes.Buffer
	cmd := cli.Command("test", &out, &diag, open, nil)
	cmd.SetArgs(args)
	got := cli.ExitCode(cmd.ExecuteContext(t.Context()), &diag)
	if got != want {
		t.Fatalf("exit %d, want %d: %s", got, want, diag.String())
	}
	if args[0] == "import" {
		for _, s := range []string{os.Getenv("HOME"), "SYNTHETIC_PRIVATE", "review.md"} {
			if strings.Contains(out.String()+diag.String(), s) {
				t.Fatal("leaked private input")
			}
		}
	}
	return out.String()
}

func save(t *testing.T, args ...string) summary {
	t.Helper()
	result := execute(t, testStore, 0, append([]string{"import", "--private", "--json"}, args...)...)
	var r summary
	if json.Unmarshal([]byte(result), &r) != nil || len(r.IDs) == 0 {
		t.Fatal("expected private JSON summary")
	}
	return r
}

func noteFile(t *testing.T, home, name, data string) string {
	t.Helper()
	path := filepath.Join(home, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPrivateImport(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			home := privateHome(t)
			if driver == "postgres" {
				dsn := os.Getenv("CAIRN_TEST_POSTGRES")
				if dsn == "" {
					t.Skip("requires disposable PostgreSQL")
				}
				t.Setenv("CAIRN_DATABASE", dsn)
				t.Setenv("CAIRN_DRIVER", driver)
			}
			checkPrivateImport(t, home)
		})
	}
}

func TestPrivateTopics(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "topics")
	noteFile(t, dir, "MEMORY.md", "[first](first.md)")
	noteFile(t, dir, "first.md", "SYNTHETIC_PRIVATE repeat")
	noteFile(t, dir, "second.md", "SYNTHETIC_PRIVATE repeat")
	noteFile(t, dir, "excluded.md", "Excluded")
	args := []string{"--from", "claude", "--memory-dir", dir, "--project", "demo"}
	scan := execute(t, testStore, 0, append([]string{"scan", "--json"}, args...)...)
	var items []models.Artifact
	if json.Unmarshal([]byte(scan), &items) != nil || len(items) != 3 {
		t.Fatal("expected three topics")
	}
	ids := []string{items[1].ID, items[2].ID}
	execute(t, testStore, 1, append([]string{"import", "--private"}, args...)...)
	preview := save(t, append(append([]string{"--dry-run"}, args...), ids...)...)
	if preview.New != 1 || preview.Skipped != 1 || len(preview.DuplicateIDs) != 1 || preview.DuplicateIDs[0] != ids[1] {
		t.Fatal(preview)
	}
	if first := save(t, append(args, ids...)...); first.Saved != 1 || first.Skipped != 1 {
		t.Fatal(first)
	}
	if retry := save(
		t,
		append(append([]string{"--keep-duplicates"}, args...), ids...)...); retry.Saved != 1 ||
		retry.Unchanged != 1 {
		t.Fatal(retry)
	}
	if list := execute(
		t,
		testStore,
		0,
		"memory",
		"list",
		"--project",
		"demo",
	); strings.Contains(list, "Excluded") ||
		strings.Count(list, "SYNTHETIC_PRIVATE") != 2 {
		t.Fatal("wrong selection")
	}
}

func TestPrivateSafety(t *testing.T) {
	home := privateHome(t)
	file := noteFile(t, home, "review.md", "SYNTHETIC_PRIVATE before")
	blocked := noteFile(t, home, ".codex/memories/secret.md", "SYNTHETIC_PRIVATE generated")
	secret := noteFile(t, home, "extra.md", "token=SYNTHETIC_PRIVATE")
	for _, args := range [][]string{
		{"--from", "claude"}, {"--file", blocked}, {"--file", secret}, {"--file", file, "--root", home}, {"--file", file, "--from", "cursor"}, {"--file", file, "wrong"},
	} {
		execute(t, func(context.Context, config.Config) (*repository.Notes, error) {
			t.Fatal("opened store for invalid selection")
			return nil, os.ErrInvalid
		}, 1, append([]string{"import", "--private"}, args...)...)
	}
	change := func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
		noteFile(t, home, "review.md", "SYNTHETIC_PRIVATE after")
		return testStore(ctx, cfg)
	}
	execute(t, change, 1, "import", "--private", "--file", file)
	if execute(t, testStore, 0, "memory", "list") != "" {
		t.Fatal("source drift accepted")
	}
}

func checkPrivateImport(t *testing.T, home string) {
	t.Helper()
	project := uuid.NewString()
	file := noteFile(t, home, "review.md", "SYNTHETIC_PRIVATE example")
	args := []string{"--file", file, "--from", "codex", "--project", project}
	preview := save(t, append(args, "--dry-run")...)
	privateReport(t, args, preview.IDs, "new")
	if !preview.DryRun || preview.New != 1 || preview.Saved != 0 {
		t.Fatal(preview)
	}
	if _, err := os.Stat(filepath.Join(home, ".local")); !os.IsNotExist(err) {
		t.Fatal("dry run created private storage")
	}
	actual := save(t, args...)
	if actual.DryRun || actual.Saved != 1 || actual.IDs[0] != preview.IDs[0] {
		t.Fatal(actual)
	}
	id := actual.IDs[0]
	if again := save(t, append(args, "--dry-run")...); again.Unchanged != 1 || again.New != 0 {
		t.Fatal(again)
	}
	if retry := save(t, args...); retry.Unchanged != 1 || retry.Saved != 0 {
		t.Fatal(retry)
	}
	if !strings.Contains(execute(t, testStore, 0, "memory", "search", "--project", project, "example"), id) {
		t.Fatal("not searchable")
	}
	var note models.Memory
	data := execute(t, testStore, 0, "memory", "show", "--json", id)
	if json.Unmarshal([]byte(data), &note) != nil || note.Activation != "" || note.Scope.Project != project ||
		note.Source.Tool != "codex" ||
		strings.Contains(data, home) {
		t.Fatal("wrong metadata")
	}
	execute(t, testStore, 0, "memory", "update", "--revision", "1", id, "local edit")
	execute(t, testStore, 1, append([]string{"import", "--private"}, args...)...)
	if !strings.Contains(execute(t, testStore, 0, "memory", "show", id), "local edit") {
		t.Fatal("lost local change")
	}
	if _, err := os.Stat(filepath.Join(home, ".cairn")); !os.IsNotExist(err) {
		t.Fatal("portable leak")
	}
	execute(t, testStore, 0, "memory", "delete", "--revision", "2", id)
}

func TestPrivateDatabaseIsolation(t *testing.T) {
	home := privateHome(t)
	file := noteFile(t, home, "review.md", "SYNTHETIC_PRIVATE")
	library := filepath.Join(home, ".cairn")
	t.Setenv("CAIRN_DATABASE", filepath.Join(library, "nested", "data.sqlite"))
	execute(t, testStore, 1, "import", "--private", "--file", file)
	if _, err := os.Stat(library); !os.IsNotExist(err) {
		t.Fatal("created portable checkout")
	}
	if err := os.Mkdir(library, 0700); err != nil {
		t.Fatal(err)
	}
	redirect := filepath.Join(home, "redirect")
	if err := os.Symlink(library, redirect); err != nil {
		t.Skip("no links")
	}
	t.Setenv("CAIRN_DATABASE", filepath.Join(redirect, "private.sqlite"))
	execute(t, testStore, 1, "import", "--private", "--file", file)
	if entries, err := os.ReadDir(library); err != nil || len(entries) > 0 {
		t.Fatal("wrote through linked parent")
	}
}

func TestPrivatePreviewExistingDatabase(t *testing.T) {
	home := privateHome(t)
	db := filepath.Join(home, "db #1", "private.sqlite")
	t.Setenv("CAIRN_DATABASE", db)
	args := []string{"--from", "codex", "--file", noteFile(t, home, "review.md", "SYNTHETIC_PRIVATE original")}
	save(t, args...)
	before, err := os.ReadFile(db)
	if err != nil {
		t.Fatal(err)
	}
	if r := save(t, append(args, "--dry-run")...); r.Unchanged != 1 {
		t.Fatal(r)
	}
	execute(t, testStore, 0, append([]string{"import", "--private", "--report"}, args...)...)
	after, err := os.ReadFile(db)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("preview mutated existing database")
	}
	other := noteFile(t, home, "broken.sqlite", "invalid database")
	t.Setenv("CAIRN_DATABASE", other)
	execute(t, testStore, 1, "import", "--private", "--dry-run", "--file", args[3])
	execute(t, testStore, 1, "import", "--private", "--report", "--file", args[3])
	if data, err := os.ReadFile(other); err != nil || string(data) != "invalid database" {
		t.Fatal("changed broken database")
	}
}
