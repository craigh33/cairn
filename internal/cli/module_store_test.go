package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/models"
)

func TestLocalModuleCopies(t *testing.T) {
	home := privateHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Garden decision"))[0]
	runProject(t, 0, "sync", "--to", "local", "--apply")
	note := privateVersion(t, id)
	if err := os.Remove(filepath.Join(home, ".cairn", note.Path)); err != nil {
		t.Fatal(err)
	}
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	for _, open := range []cli.OpenStore{testStore, unavailable} {
		items, listErr := cli.Modules(t.Context(), prefs, open)
		if listErr != nil || len(items) != 1 || items[0].Portable != 0 {
			t.Fatal(items, listErr)
		}
	}
}

func TestModulesArchive(t *testing.T) {
	privateHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Old decision"))[0]
	runProject(t, 0, "memory", "add", "Current decision")
	approvedSource(t, "memory", "expiry", id, "--at", "2020-01-01T00:00:00Z")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	items, err := cli.Modules(t.Context(), prefs, testStore)
	if err != nil || len(items) != 1 || items[0].Memories != 2 || items[0].Archived != 1 ||
		items[0].ActiveMemories() != 1 {
		t.Fatal(items, err)
	}
}

func TestModules(t *testing.T) {
	src, err := filepath.Abs("../repository/modules/testdata/catalogue")
	if err != nil {
		t.Fatal(err)
	}
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	if err = os.CopyFS(dir, os.DirFS(src)); err != nil {
		t.Fatal(err)
	}
	execute(t, testStore, 0, "sync", "--to", "codex", "--apply")
	approvedSource(t, "source", "add", dir, "--module", "go-standards,onboarding", "--to", "codex")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	items, err := cli.Modules(ctx, prefs, unavailable)
	if err != nil || len(items) != 3 || !items[0].Writable || items[0].Status != "offline" || items[1].Memories != 1 {
		t.Fatal(items, err)
	}
	change := cli.ModuleChange{Action: "disable", Key: "team/go-standards"}
	plan, err := change.Review(ctx, prefs, unavailable)
	if err != nil {
		t.Fatal(err)
	}
	if err = plan.Apply(ctx, unavailable); err != nil {
		t.Fatal(err)
	}
	if err = plan.Apply(ctx, unavailable); err == nil {
		t.Fatal("replayed approval after disable")
	}
	items, err = cli.Modules(ctx, prefs, testStore)
	if err != nil || len(items) != 3 || items[0].Key != "local" || items[1].Status != "enabled" ||
		items[2].Status != "disabled" {
		t.Fatal(items, err)
	}
	write(t, dir, "modules/onboarding/memories/decision.md", "Conflicting change")
	runRefresh(t)
	items, err = cli.Modules(ctx, prefs, testStore)
	if err != nil || len(items) != 3 || items[1].PendingBase["decision"] != models.Note || items[1].CanRollback {
		t.Fatal(items, err)
	}
	approvedSource(t, "module", "exclude", "team/onboarding/decision")
	items, err = cli.Modules(ctx, prefs, testStore)
	if err != nil || len(items) != 3 || strings.Join(items[1].Excluded, ",") != "decision" ||
		len(items[1].Pending) != 0 || items[1].Memories != 0 || !strings.Contains(items[1].Summary(), "1 excluded") {
		t.Fatal(items, err)
	}
}

func interruptedRefresh(t *testing.T, postgres bool) config.Settings {
	t.Helper()
	home := privateHome(t)
	if postgres {
		if os.Getenv("CAIRN_TEST_POSTGRES") == "" {
			t.Skip("requires disposable PostgreSQL")
		}
		modulePostgres(t)
	}
	dir := filepath.Join(home, "team")
	file := noteFile(t, home, "build.md", "Build first")
	projectSkill(t, home, "examples", "check", "")
	publish := []string{
		"source", "init", dir, "--module", "tools",
		"--file", "build=" + file, "--bundle", filepath.Join(home, "examples/check"),
	}
	approvedSource(t, publish...)
	approvedSource(
		t,
		"source",
		"init",
		dir,
		"--module",
		"other",
		"--file",
		"guide="+noteFile(t, home, "other.md", "Keep this"),
	)
	execute(t, testStore, 0, "sync", "--to", "codex,claude", "--apply")
	approvedSource(t, "source", "add", dir, "--module", "tools,other", "--to", "codex,claude", "--skills")
	write(t, home, "build.md", "Build second")
	approvedSource(t, publish...)
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	// Fail only the post-commit grant backup in this disposable home.
	backup := filepath.Join(home, ".local", "state", "cairn", "backups")
	if err = os.Rename(backup, backup+".old"); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Dir(backup), "backups", "unavailable")
	report, err := cli.SyncMemories(t.Context(), prefs, testStore)
	if err != nil || report.ModuleErrors != 1 {
		t.Fatal(report, err)
	}
	if err = os.Remove(backup); err != nil {
		t.Fatal(err)
	}
	for _, open := range []cli.OpenStore{unavailable, testStore} {
		got := startWithStore(t, "codex", open)
		if strings.Contains(got, "Build") || !strings.Contains(got, "Keep this") {
			t.Fatal("partial publication", got)
		}
	}
	return prefs
}

func TestRetryRefresh(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			prefs := interruptedRefresh(t, driver == "postgres")
			const id = "team/tools/build"
			execute(t, testStore, 1, "memory", "history", id)
			execute(t, testStore, 0, "sync", "--json")
			got := startWithStore(t, "codex", unavailable)
			if !strings.Contains(got, "Build second") || strings.Contains(got, "Build first") {
				t.Fatal("unexpected recovery", got)
			}
			history, err := cli.ReadMemoryHistory(t.Context(), prefs, testStore, id)
			if err != nil || len(history.Revisions) != 2 || history.Revisions[0].Note.Content != "Build second" ||
				history.Revisions[1].Note.Content != "Build first" {
				t.Fatal("recovery lost or duplicated a revision", err)
			}
			if files, err := filepath.Glob(
				filepath.Join(prefs.PrivateDir, "refresh-*"),
			); err != nil ||
				len(files) != 0 {
				t.Fatal("retained publication receipt", files, err)
			}
		})
	}
}

func TestRetryRefreshAccess(t *testing.T) {
	t.Run("disabled", func(t *testing.T) {
		interruptedRefresh(t, false)
		approvedSource(t, "module", "disable", "team/tools")
		execute(t, testStore, 0, "sync", "--json")
		if got := startWithStore(t, "codex", unavailable); strings.Contains(got, "Build") {
			t.Fatal("disabled module", got)
		}
		enable := reviewedSource(t, "module", "enable", "team/tools")
		execute(t, unavailable, 1, enable...)
		if got := startWithStore(t, "codex", unavailable); strings.Contains(got, "Build") {
			t.Fatal("offline enable restored delivery", got)
		}
		execute(t, testStore, 0, enable...)
		if got := startWithStore(t, "codex", unavailable); !strings.Contains(got, "Build second") {
			t.Fatal("could not re-enable interrupted module", got)
		}
	})
	t.Run("revoked", func(t *testing.T) {
		interruptedRefresh(t, false)
		execute(t, testStore, 0, "sync", "--to", "claude", "--apply")
		execute(t, testStore, 0, "sync", "--json")
		if startWithStore(t, "codex", unavailable) != "{}" ||
			!strings.Contains(startWithStore(t, "claude", unavailable), "Build second") {
			t.Fatal("wrong recipients after retry")
		}
	})
}

func TestRetryRefreshOfflineSharing(t *testing.T) {
	prefs := interruptedRefresh(t, false)
	change := cli.ModuleChange{Action: "share", Key: "team/tools", Providers: []string{"claude"}}
	plan, err := change.Review(t.Context(), prefs, unavailable)
	if err != nil {
		t.Fatal(err)
	}
	if err = plan.Apply(t.Context(), unavailable); err != nil {
		t.Fatal(err)
	}
	if report := runRefresh(t); report.ModuleErrors != 0 {
		t.Fatal("could not recover narrowed module", report)
	}
	for _, open := range []cli.OpenStore{testStore, unavailable} {
		if strings.Contains(startWithStore(t, "codex", open), "Build") ||
			!strings.Contains(startWithStore(t, "claude", open), "Build second") {
			t.Fatal("wrong module recipients after retry")
		}
	}
}

func TestRetryRefreshOfflineSkills(t *testing.T) {
	prefs := interruptedRefresh(t, false)
	plan, err := cli.PrepareModuleSkills(t.Context(), prefs, unavailable, "team/tools", false)
	if err != nil {
		t.Fatal(err)
	}
	if err = plan.Apply(t.Context(), unavailable); err != nil {
		t.Fatal(err)
	}
	if report := runRefresh(t); report.ModuleErrors != 0 || report.ModuleReview != 0 {
		t.Fatal("could not recover notes without skills", report)
	}
	if !strings.Contains(startWithStore(t, "codex", unavailable), "Build second") {
		t.Fatal("missing recovered module")
	}
}

func TestStageRefresh(t *testing.T) {
	t.Run("changed", func(t *testing.T) {
		prefs := interruptedRefresh(t, false)
		name := filepath.Join(prefs.Config.Root, "cairn.json")
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		write(t, prefs.Config.Root, "cairn.json", strings.ReplaceAll(string(data), `"codex"`, `"cursor"`))
		execute(t, testStore, 0, "sync", "--json")
		if got := startWithStore(t, "claude", unavailable); strings.Contains(got, "Build") {
			t.Fatal("changed declaration", got)
		}
	})
	t.Run("damaged", func(t *testing.T) {
		prefs := interruptedRefresh(t, false)
		files, err := filepath.Glob(filepath.Join(prefs.PrivateDir, "refresh-*"))
		if err != nil || len(files) != 1 {
			t.Fatal(files, err)
		}
		write(t, prefs.PrivateDir, filepath.Base(files[0]), "invalid")
		execute(t, testStore, 0, "sync", "--json")
		if got := startWithStore(t, "codex", unavailable); strings.Contains(got, "Build") {
			t.Fatal("invalid receipt", got)
		}
		approvedSource(t, "module", "disable", "team/tools")
		execute(t, testStore, 1, "module", "enable", "team/tools")
		if got := startWithStore(t, "codex", unavailable); strings.Contains(got, "Build") {
			t.Fatal("re-enabled unverified module", got)
		}
	})
}
