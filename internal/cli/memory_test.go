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
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/craigh33/cairn/db/migrations"
	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/internal/repository/sqlite"
	"github.com/craigh33/cairn/pkg/models"
)

func TestMemoryCommands(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "local.sqlite")
	open := func(ctx context.Context, _ config.Config) (*repository.Notes, error) { return sqlite.Open(ctx, path) }
	run := func(code int, args ...string) string {
		t.Helper()
		var out, diagnostics bytes.Buffer
		if got := cli.Execute(t.Context(), args, "dev", &out, &diagnostics, open); got != code {
			t.Fatalf("exit %d, expected %d: %s", got, code, diagnostics.String())
		}
		return out.String()
	}
	run(1, "memory", "add", "--project", "../bad", "example")
	run(1, "memory", "add", " ")
	result := run(0, "memory", "add", "--project", "demo", "--json", "first")
	var note models.Memory
	if err := json.Unmarshal([]byte(result), &note); err != nil || note.ID == "" {
		t.Fatal("bad result", result)
	}
	run(0, "memory", "update", "--revision", "1", note.ID, "second")
	run(1, "memory", "update", "--revision", "1", note.ID, "conflict")
	if got := run(0, "memory", "list", "--json"); got != "[]\n" {
		t.Fatal("project note in personal list")
	}
	if got := run(0, "memory", "show", note.ID); got != note.ID+"  r2  second\n" {
		t.Fatal(got)
	}
}

func TestMemorySaveSyncFailure(t *testing.T) {
	home := privateHome(t)
	execute(t, testStore, 0, "sync", "--to", "local", "--apply")
	write(t, home, ".cairn/cairn.json", "broken")
	var out, diagnostics bytes.Buffer
	args := []string{"memory", "add", "Keep the local decision"}
	code := cli.Execute(t.Context(), args, "test", &out, &diagnostics, testStore)
	if code != 1 || !strings.Contains(diagnostics.String(), "saved locally, retry cairn sync") {
		t.Fatal(code, diagnostics.String())
	}
	// A separate inspection store must not try to publish to the broken checkout.
	other := filepath.Join(home, "inspection.sqlite")
	execute(t, testStore, 0, "memory", "add", "--database", other, "Separate decision")
	write(t, home, ".cairn/cairn.json", `{"version":1,"entries":[]}`)
	execute(t, testStore, 0, "sync")
	var list []models.Memory
	data := execute(t, testStore, 0, "memory", "list", "--json")
	if err := json.Unmarshal([]byte(data), &list); err != nil || len(list) != 1 ||
		list[0].Revision != 1 || list[0].Content != args[2] {
		t.Fatal(data, err)
	}
	w := cli.Workspace{Root: filepath.Join(home, ".cairn")}
	if w.PortableCopies(t.Context(), list)[list[0].ID] != cli.CopyCurrent {
		t.Fatal("sync did not publish the saved revision")
	}
}

// Build the v0.1.0 schema directly. Opening through sqlite.Open would already
// have applied the newer migrations before the first CLI command.
func legacyMemoryStore(t *testing.T, path, root string) models.Memory {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	if _, err = db.ExecContext(ctx, "CREATE TABLE cairn_schema (version INTEGER PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"001.sql", "002.sql", "003.sql", "004.sql"} {
		script, e := migrations.Scripts.ReadFile(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, err = db.ExecContext(ctx, string(script)); err != nil {
			t.Fatal(err)
		}
		if _, err = db.ExecContext(ctx, "INSERT INTO cairn_schema (version) VALUES ($1)", i+1); err != nil {
			t.Fatal(err)
		}
	}
	store := &repository.Notes{DB: db}
	note := models.Memory{Entry: models.Entry{
		ID: "decision", Kind: models.Note, Path: "projects/garden/notes/decision.md",
		Scope: models.Scope{Project: "garden"}, Source: models.Origin{Tool: "cairn", Format: "markdown"},
		Revision: 1, Updated: time.Now().UTC(),
	}, Content: "original decision"}
	if err = dotfiles.Backup(root, []models.Memory{note}); err != nil {
		t.Fatal(err)
	}
	if err = store.RecordBaseline(ctx, root, note); err != nil {
		t.Fatal(err)
	}
	note.Content, note.Revision = "private decision", 2
	body, err := json.Marshal(note)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(
		ctx,
		"INSERT INTO cairn_notes(id,project,directory,revision,payload) VALUES($1,$2,'',2,$3)",
		note.ID,
		note.Scope.Project,
		string(body),
	); err != nil {
		t.Fatal(err)
	}
	return note
}

func TestMemoryReadsPreserveLegacyStore(t *testing.T) {
	home := privateHome(t)
	path, root := filepath.Join(home, "legacy.sqlite"), filepath.Join(home, ".cairn")
	t.Setenv("CAIRN_DATABASE", path)
	note := legacyMemoryStore(t, path, root)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"memory", "list", "--project", "garden"},
		{"memory", "search", "--project", "garden", "decision"},
		{"memory", "show", note.ID},
	} {
		if got := runProject(t, 0, args...); got != note.ID+"  r2  "+note.Content+"\n" {
			t.Fatalf("%s lost the private edit", args[1])
		}
	}
	if out := runProject(t, 0, "memory", "push", "--dry-run", note.ID); !strings.Contains(out, note.Content) {
		t.Fatal("missing push preview")
	}
	backup := filepath.Join(home, "backup")
	runProject(t, 0, "memory", "backup", "--project", "garden", backup)
	checkFile(t, filepath.Join(backup, note.Path), note.Content)
	checkFile(t, filepath.Join(root, note.Path), "original decision")
	checkFile(t, path, string(before))

	// The first intentional write must still upgrade and honour the old baseline.
	runProject(t, 0, "memory", "push", note.ID)
	checkFile(t, filepath.Join(root, note.Path), note.Content)
}

func TestMemoryRestore(t *testing.T) {
	t.Run("retirement", func(t *testing.T) {
		home, _ := switchHome(t)
		root := filepath.Join(home, ".cairn")
		id := strings.Fields(runProject(t, 0, "memory", "add", "Old decision"))[0]
		runProject(t, 0, "memory", "add", "--project", "garden", "Control")
		runProject(t, 0, "sync", "--to", "codex", "--apply")
		backup := filepath.Join(home, "backup")
		t.Run("retire elsewhere", func(t *testing.T) {
			t.Chdir(privateHome(t))
			runProject(t, 0, "memory", "pull", "--root", root, id)
			approvedSource(t, "memory", "retire", id)
			runProject(t, 0, "memory", "backup", backup)
		})
		path := filepath.Join(root, "personal", "notes", id+".md")
		runProject(t, 0, "memory", "restore", "--database", filepath.Join(home, "inspect.sqlite"), backup)
		checkFile(t, path, "Old decision")
		runProject(t, 0, "memory", "show", id)
		prefs := checkSyncProviders(t, "codex")
		t.Chdir(home)
		relative, err := filepath.Rel(home, prefs.Config.Database)
		if err != nil {
			t.Fatal(err)
		}
		runProject(t, 0, "memory", "restore", "--database", relative, backup)
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("managed copy remained after restore", err)
		}
		runProject(t, 0, "memory", "add", "Later decision")
		dest := filepath.Join(home, "export")
		runProject(t, 0, "config", "export", dest, "--all", "--apply")
		var m models.Manifest
		raw, err := os.ReadFile(filepath.Join(dest, "cairn.json"))
		if err != nil || json.Unmarshal(raw, &m) != nil || len(m.Retired) != 1 || m.Retired[0].ID != id ||
			len(m.Entries) != 2 {
			t.Fatal("export missed the retirement or unrelated notes", err)
		}
	})
	historyDrivers(t, func(t *testing.T, home string) {
		id := strings.Fields(execute(t, testStore, 0, "memory", "add", "Earlier choice"))[0]
		execute(t, testStore, 0, "sync", "--to", "codex", "--apply")
		backup := filepath.Join(home, "backup")
		execute(t, testStore, 0, "memory", "backup", backup)
		approvedSource(t, "memory", "expiry", id, "--at", "2020-06-01T00:00:00Z")
		if got := startWithStore(t, "codex", testStore); got != "{}" {
			t.Fatal("delivered an expired note", got)
		}
		execute(t, testStore, 0, "memory", "delete", "--revision", "2", id)
		execute(t, testStore, 1, "memory", "restore", backup)
		execute(t, testStore, 1, "memory", "pull", "--root", backup, id)
		execute(t, testStore, 0, "sync")
		if got := execute(t, testStore, 0, "memory", "search", "--json", "Earlier"); got != "[]\n" {
			t.Fatal("restored an expired note", got)
		}
		execute(t, testStore, 1, "memory", "update", "--revision", "1", id, "Replayed")
		for _, open := range []cli.OpenStore{testStore, unavailable} {
			if got := startWithStore(t, "codex", open); got != "{}" {
				t.Fatal("delivered a deleted note", got)
			}
		}
	})
}

func TestMemoryRestoreInspection(t *testing.T) {
	home := privateHome(t)
	id := strings.Fields(execute(t, testStore, 0, "memory", "add", "For inspection"))[0]
	backup := filepath.Join(home, "backup")
	execute(t, testStore, 0, "memory", "backup", backup)
	for _, broken := range []string{"settings.toml", "memory-sync.json"} {
		t.Run(broken, func(t *testing.T) {
			next := privateHome(t)
			execute(t, testStore, 0, "sync", "--to", "codex", "--apply")
			prefs, err := config.ReadSettings("")
			if err != nil {
				t.Fatal(err)
			}
			dir := prefs.PrivateDir
			if broken == "settings.toml" {
				dir = prefs.Config.Root
			}
			write(t, dir, broken, "invalid")
			execute(t, testStore, 1, "memory", "restore", backup)
			t.Chdir(next)
			alias, err := filepath.Rel(next, prefs.Config.Database)
			if err != nil {
				t.Fatal(err)
			}
			execute(t, testStore, 1, "memory", "restore", "--database", alias, backup)
			execute(t, testStore, 0, "memory", "restore", "--database", "inspect.sqlite", backup)
			execute(t, testStore, 0, "memory", "show", "--database", "inspect.sqlite", id)
			execute(t, testStore, 1, "memory", "show", id)
		})
	}
}

func TestMemoryRestoreRetirements(t *testing.T) {
	home := privateHome(t)
	id := strings.Fields(execute(t, testStore, 0, "memory", "add", "Retired elsewhere"))[0]
	approvedSource(t, "memory", "retire", id)
	backup := filepath.Join(home, "backup")
	execute(t, testStore, 0, "memory", "backup", backup)
	historyDrivers(t, func(t *testing.T, next string) {
		execute(t, testStore, 0, "sync", "--to", "local", "--apply")
		args := []string{"memory", "restore"}
		if os.Getenv("CAIRN_DRIVER") == "postgres" {
			conn, err := sql.Open("pgx", os.Getenv("CAIRN_DATABASE"))
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			var schema string
			if err = conn.QueryRowContext(t.Context(), "SELECT current_schema()").Scan(&schema); err != nil {
				t.Fatal(err)
			}
			cfg, err := pgx.ParseConfig(os.Getenv("CAIRN_TEST_POSTGRES"))
			if err != nil {
				t.Fatal("invalid test connection")
			}
			cfg.RuntimeParams["search_path"] = schema
			alias := stdlib.RegisterConnConfig(cfg)
			defer stdlib.UnregisterConnConfig(alias)
			args = append(args, "--database", alias)
		}
		execute(t, testStore, 0, append(args, backup)...)
		var manifest models.Manifest
		raw, err := os.ReadFile(filepath.Join(next, ".cairn", "cairn.json"))
		if err != nil || json.Unmarshal(raw, &manifest) != nil || len(manifest.Retired) != 1 ||
			manifest.Retired[0].ID != id {
			t.Fatal("missing retirement in approved library", err)
		}
	})
}

func TestMemoryBackup(t *testing.T) {
	home := privateHome(t)
	n := models.Memory{Entry: models.Entry{
		ID:   "guide",
		Kind: models.Note,
		Path: "projects/garden/notes/guide.md",
		Scope: models.Scope{
			Project:   "garden",
			Directory: "docs",
		},
		Source:   models.Origin{Tool: "cairn", Format: "markdown"},
		Revision: 1,
		Updated:  time.Now().UTC(),
	}, Content: "Reference guide"}
	source := filepath.Join(home, "source")
	if err := dotfiles.Backup(source, []models.Memory{n}); err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "memory", "restore", source)
	project := runProject(t, 0, "memory", "backup", "--project", "garden", filepath.Join(home, "project"))
	if !strings.Contains(project, "notes 0") {
		t.Fatal("missing empty scope", project)
	}
	backup := filepath.Join(home, "backup")
	runProject(t, 1, "memory", "backup", "--directory", "docs", backup)
	runProject(t, 1, "memory", "backup", "--project", "garden", "--directory", "../docs", backup)
	runProject(t, 0, "memory", "add", "--project", "garden", "Project note")
	runProject(t, 0, "memory", "backup", "--project", "garden", "--directory", "docs", backup)
	t.Setenv("CAIRN_DATABASE", filepath.Join(home, "restored.sqlite"))
	runProject(t, 0, "memory", "restore", backup)
	if restored := privateVersion(t, n.ID); restored.Scope != n.Scope || restored.Content != n.Content {
		t.Fatal("lost directory scope")
	}
	if got := runProject(t, 0, "memory", "list", "--project", "garden", "--json"); got != "[]\n" {
		t.Fatal("widened directory scope", got)
	}
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	if got := startWithStore(t, "codex", testStore); got != "{}" {
		t.Fatal("shared a directory note", got)
	}
}

func TestMemoryReadsInspection(t *testing.T) {
	backup := filepath.Join(privateHome(t), "backup")
	future := strings.Fields(execute(t, testStore, 0, "memory", "add", "Current decision"))[0]
	expired := strings.Fields(execute(t, testStore, 0, "memory", "add", "Old decision"))[0]
	approvedSource(t, "memory", "expiry", future, "--at", "2099-06-01T00:00:00Z")
	approvedSource(t, "memory", "expiry", expired, "--at", "2020-06-01T00:00:00Z")
	execute(t, testStore, 0, "memory", "backup", backup)

	home := privateHome(t)
	dir := filepath.Join(home, "team")
	if err := os.CopyFS(dir, os.DirFS("../repository/modules/testdata/catalogue")); err != nil {
		t.Fatal(err)
	}
	approvedSource(t, "source", "add", dir, "--module", "onboarding")
	const key = "team/onboarding/decision"
	execute(t, testStore, 0, "memory", "show", key)
	t.Chdir(home)
	execute(t, testStore, 0, "memory", "restore", "--database", "inspect.sqlite", backup)
	execute(t, testStore, 0, "memory", "show", "--database", "inspect.sqlite", expired)
	execute(t, testStore, 1, "memory", "show", "--database", "inspect.sqlite", key)
	if got := execute(t, testStore, 0, "memory", "list", "--database", "missing.sqlite", "--json"); got != "[]\n" {
		t.Fatal(got)
	}

	write(t, home, ".cairn/settings.toml", "invalid")
	alias := filepath.Join(".local", "state", "cairn", "cairn.sqlite")
	execute(t, testStore, 1, "memory", "list", "--database", alias)
	execute(t, testStore, 1, "memory", "search", "--database", alias, "decision")
	for _, args := range [][]string{
		{"memory", "list", "--database", "inspect.sqlite"},
		{"memory", "search", "--database", "inspect.sqlite", "decision"},
	} {
		t.Run(args[1], func(t *testing.T) {
			if got := execute(t, testStore, 0, args...); got != future+"  r2  Current decision\n" {
				t.Fatal(got)
			}
		})
	}
	files, err := filepath.Glob(filepath.Join(filepath.Dir(alias), "expiry", "*.ended"))
	if err != nil || len(files) > 0 {
		t.Fatal("inspection changed active expiry state", files, err)
	}
}

func TestMemoryReadsMissingStore(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "missing")
	t.Setenv("CAIRN_DATABASE", filepath.Join(dir, "private.sqlite"))
	for _, args := range [][]string{{"memory", "list", "--json"}, {"memory", "search", "--json", "decision"}} {
		if got := runProject(t, 0, args...); got != "[]\n" {
			t.Fatal("expected an empty result")
		}
	}
	for _, args := range [][]string{{"memory", "show", "unknown"}, {"memory", "push", "--dry-run", "unknown"}} {
		var out, diag bytes.Buffer
		code := cli.Execute(t.Context(), args, "test", &out, &diag, switchStore)
		if code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), "note not found") {
			t.Fatalf("expected a missing note for %s, got %d %s", args[1], code, diag.String())
		}
	}
	backup := filepath.Join(home, "backup")
	runProject(t, 0, "memory", "backup", backup)
	raw, err := os.ReadFile(filepath.Join(backup, "cairn.json"))
	var m models.Manifest
	if err != nil || json.Unmarshal(raw, &m) != nil || m.Validate() != nil || len(m.Entries) != 0 {
		t.Fatal("expected an empty backup")
	}
	if _, err = os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("read created the database directory")
	}
}

func TestMemoryReadsRejectNewerSchema(t *testing.T) {
	home := privateHome(t)
	path := filepath.Join(home, "future.sqlite")
	t.Setenv("CAIRN_DATABASE", path)
	note := legacyMemoryStore(t, path, filepath.Join(home, ".cairn"))
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.ExecContext(t.Context(), "INSERT INTO cairn_schema (version) VALUES (999)"); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(home, "backup")
	runProject(t, 1, "memory", "list", "--project", "garden")
	runProject(t, 1, "memory", "search", "--project", "garden", "decision")
	runProject(t, 1, "memory", "show", note.ID)
	runProject(t, 1, "memory", "push", "--dry-run", note.ID)
	runProject(t, 1, "memory", "backup", "--project", "garden", backup)
	if _, err = os.Stat(backup); !os.IsNotExist(err) {
		t.Fatal("backup was written for an unsupported schema")
	}
}
