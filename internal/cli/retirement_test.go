package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestRetireCommand(t *testing.T) {
	privateHome(t)
	id := strings.Fields(execute(t, testStore, 0, "memory", "add", "Old decision"))[0]
	for _, args := range [][]string{{"memory", "retire", id}, {"memory", "retire", id, "--json"}} {
		var diag bytes.Buffer
		status := cli.Execute(t.Context(), args, "test", failingHookWriter{}, &diag, testStore)
		if status != 1 || diag.Len() == 0 || strings.Contains(diag.String(), "Invalid arguments") {
			t.Errorf("write failure returned %d, diagnostics %q", status, diag.String())
		}
	}
	raw := execute(t, testStore, 0, reviewedSource(t, "memory", "retire", id)...)
	var result cli.Retirement
	if json.Unmarshal([]byte(raw), &result) != nil || result.ID != id || !result.Retired {
		t.Fatal("missing retirement confirmation", raw)
	}
}

func TestRetirementProjectRecall(t *testing.T) {
	home, _ := switchHome(t)
	const text = "Plant cedar"
	id := strings.Fields(runProject(t, 0, "memory", "add", "--project", "garden", text))[0]
	other := strings.Fields(runProject(t, 0, "memory", "add", "--project", "orchard", "Grow fruit"))[0]
	setup := []string{"switch", "codex", "--project", "garden", "--with-memory", "--apply"}
	runProject(t, 0, setup...)
	if got := runProject(t, 0, "agent", "search", "cedar"); !strings.Contains(got, text) {
		t.Fatal("expected project-only recall", got)
	}
	preview := runProject(t, 0, "memory", "retire", id)
	if !strings.Contains(preview, "Project recall · garden") || !strings.Contains(preview, "codex") {
		t.Error("retirement omitted project recall", preview)
	}
	raw := runProject(t, 0, "memory", "retire", id, "--json")
	var result struct {
		ProjectRecall string   `json:"project_recall"`
		ProjectAgents []string `json:"project_agents"`
	}
	if json.Unmarshal([]byte(raw), &result) != nil || result.ProjectRecall != "garden" ||
		strings.Join(
			result.ProjectAgents,
			",",
		) != "codex" || strings.Contains(raw, home) || strings.Contains(raw, text) {
		t.Error("incorrect project review", raw)
	}
	if got := runProject(t, 0, "memory", "retire", other, "--json"); strings.Contains(got, "codex") {
		t.Error("included another project's reader", got)
	}
	stale := reviewedSource(t, "memory", "retire", id)
	runProject(t, 0, "agent", "disconnect")
	runProject(t, 1, stale...)
	runProject(t, 0, setup...)
	approvedSource(t, "memory", "retire", id)
	if got := runProject(t, 0, "agent", "search", "cedar"); strings.Contains(got, text) {
		t.Fatal("retired project decision still available", got)
	}
	runProject(t, 0, "memory", "show", other)
}

func TestRetirementRestoreToEmptyLibrary(t *testing.T) {
	home := privateHome(t)
	file := noteFile(t, home, "guide.md", "Old instruction")
	id := save(t, "--file", file, "--from", "codex").IDs[0]
	approvedSource(t, "memory", "retire", id)
	backup := filepath.Join(home, "backup")
	execute(t, testStore, 0, "memory", "backup", backup)

	historyDrivers(t, func(t *testing.T, next string) {
		t.Chdir(next)
		execute(t, testStore, 0, "memory", "restore", backup)
		execute(t, testStore, 0, "sync")
		preview := execute(t, testStore, 0, "sync", "--to", "local")
		if !strings.Contains(preview, "retirement records") || strings.Contains(preview, "Old instruction") {
			t.Fatal("missing text-free retirement preview", preview)
		}
		root := filepath.Join(next, ".cairn")
		path := filepath.Join(root, "cairn.json")
		if raw, err := os.ReadFile(path); err != nil || strings.Contains(string(raw), id) {
			t.Fatal("published a retirement without approval", err)
		}
		execute(t, testStore, 0, "sync", "--to", "local", "--apply")
		var m models.Manifest
		raw, err := os.ReadFile(path)
		if err != nil || json.Unmarshal(raw, &m) != nil || len(m.Retired) != 1 || m.Retired[0].ID != id {
			t.Fatal("restored retirement missing from approved library", err)
		}
		execute(t, testStore, 0, "sync")
		checkFile(t, path, string(raw))
		t.Run("other library", func(t *testing.T) {
			other := t.TempDir()
			t.Setenv("CAIRN_ROOT", other)
			execute(t, testStore, 0, "sync")
			if data, err := os.ReadFile(
				filepath.Join(other, "cairn.json"),
			); err != nil ||
				strings.Contains(string(data), id) {
				t.Fatal("published a retirement to another library", err)
			}
		})
		t.Run("third machine", func(t *testing.T) {
			fresh := privateHome(t)
			if err := os.CopyFS(filepath.Join(fresh, ".cairn"), os.DirFS(root)); err != nil {
				t.Fatal(err)
			}
			execute(t, testStore, 0, "sync")
			if got := save(t, "--file", file, "--from", "codex"); got.Saved != 0 || got.Unchanged != 1 {
				t.Fatal("restored library revived a retired source", got)
			}
		})
	})
}

func TestRetirement(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			home := privateHome(t)
			t.Chdir(home)
			if driver == "postgres" {
				if os.Getenv("CAIRN_TEST_POSTGRES") == "" {
					t.Skip("requires disposable PostgreSQL")
				}
				modulePostgres(t)
			}
			checkRetirement(t, home)
		})
	}
}

func checkRetirement(t *testing.T, home string) {
	t.Helper()
	id := strings.Fields(execute(t, testStore, 0, "memory", "add", "Discontinued guidance"))[0]
	execute(t, testStore, 0, "memory", "add", "Unaffected guidance")
	execute(t, testStore, 0, "sync", "--to", "codex,claude", "--apply")
	file := filepath.Join(home, ".cairn", "personal", "notes", id+".md")
	checkFile(t, file, "Discontinued guidance")
	before := startWithStore(t, "codex", unavailable)
	if !strings.Contains(before, id) {
		t.Fatal("missing approved offline copy")
	}
	preview := execute(t, testStore, 0, "memory", "retire", id, "--revision", "1")
	for _, want := range []string{"Remove the managed portable copy", "codex", "claude", "Offline machines", "Git history", "--approve"} {
		if !strings.Contains(preview, want) {
			t.Fatal(preview)
		}
	}
	stale := reviewedSource(t, "memory", "retire", id)
	execute(t, testStore, 0, "filters", "claude", "--project", "garden", "--apply")
	execute(t, testStore, 1, stale...)
	checkFile(t, file, "Discontinued guidance")
	approvedSource(t, "memory", "retire", id)
	execute(t, testStore, 1, "memory", "show", id)
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("managed copy still exists", err)
	}
	for _, tool := range []string{"codex", "claude"} {
		for _, open := range []cli.OpenStore{testStore, unavailable} {
			got := startWithStore(t, tool, open)
			if strings.Contains(got, id) || !strings.Contains(got, "Unaffected guidance") {
				t.Fatal(got)
			}
		}
	}
	raw, err := os.ReadFile(filepath.Join(home, ".cairn", "cairn.json"))
	var m models.Manifest
	if err != nil || json.Unmarshal(raw, &m) != nil || len(m.Retired) != 1 || m.Retired[0].ID != id ||
		strings.Contains(string(raw), "Discontinued guidance") {
		t.Fatal("missing text-free marker", err)
	}
	approvedSource(t, "memory", "retire", id, "--clear-history")
	execute(t, testStore, 0, "sync")
	if got := execute(
		t,
		testStore,
		0,
		"memory",
		"search",
		"guidance",
	); strings.Contains(got, id) ||
		!strings.Contains(got, "Unaffected guidance") {
		t.Fatal(got)
	}
}

func TestRetirementRestore(t *testing.T) {
	home := privateHome(t)
	t.Chdir(home)
	path := noteFile(t, home, "guide.md", "Old instruction")
	id := save(t, "--file", path, "--from", "codex").IDs[0]
	execute(t, testStore, 0, "memory", "add", "Other note")
	root := filepath.Join(home, ".cairn")
	execute(t, testStore, 0, "sync", "--to", "local", "--apply")
	old := filepath.Join(home, "old")
	execute(t, testStore, 0, "memory", "backup", old)
	approvedSource(t, "memory", "retire", id)
	current := filepath.Join(home, "current")
	execute(t, testStore, 0, "memory", "backup", current)
	checkFile(t, path, "Old instruction")
	for _, name := range []string{"sync", "backup", "old"} {
		t.Run(name, func(t *testing.T) {
			next := privateHome(t)
			t.Chdir(next)
			if name != "backup" {
				if err := os.CopyFS(filepath.Join(next, ".cairn"), os.DirFS(root)); err != nil {
					t.Fatal(err)
				}
			}
			switch name {
			case "sync":
				execute(t, testStore, 0, "sync")
			case "backup":
				execute(t, testStore, 0, "memory", "restore", current)
			case "old":
				execute(t, testStore, 0, "memory", "restore", old)
			}
			execute(t, testStore, 1, "memory", "show", id)
			execute(t, testStore, 1, "memory", "pull", "--root", old, id)
			if got := execute(t, testStore, 0, "memory", "list"); !strings.Contains(got, "Other note") {
				t.Fatal(got)
			}
			if got := save(t, "--file", path, "--from", "codex"); got.Saved != 0 || got.Unchanged != 1 {
				t.Fatal(got)
			}
			execute(t, testStore, 1, "memory", "show", id)
		})
	}
	write(t, home, "guide.md", "New guidance")
	execute(t, testStore, 1, "import", "--private", "--file", path, "--from", "codex")
	conflicts, err := cli.Conflicts(t.Context(), testStore, cli.ReviewedInput{Path: path, Tool: "codex"})
	if err != nil || len(conflicts) != 1 || !conflicts[0].Blocked {
		t.Fatal("missing independent edit", err)
	}
}

func TestRetirementMerge(t *testing.T) {
	historyDrivers(t, func(t *testing.T, home string) {
		root := filepath.Join(home, ".cairn")
		id := strings.Fields(execute(t, testStore, 0, "memory", "add", "First choice"))[0]
		execute(t, testStore, 0, "memory", "push", id)
		before := filepath.Join(home, "before")
		execute(t, testStore, 0, "memory", "backup", before)
		approvedSource(t, "memory", "retire", id)
		manifest := filepath.Join(root, "cairn.json")
		first, err := os.ReadFile(manifest)
		if err != nil {
			t.Fatal(err)
		}
		old := filepath.Join(home, "old")
		t.Run("edited", func(t *testing.T) {
			privateHome(t)
			execute(t, testStore, 0, "memory", "restore", before)
			execute(t, testStore, 0, "memory", "update", "--revision", "1", id, "Independent choice")
			execute(t, testStore, 0, "memory", "add", "Unaffected")
			execute(t, testStore, 0, "memory", "backup", old)
			t.Setenv("CAIRN_ROOT", root)
			if r := runRefresh(t); len(r.Conflicts) != 1 {
				t.Fatal(r)
			}
			approvedSource(t, "memory", "retire", id)
		})
		execute(t, testStore, 0, "sync")
		merged, err := os.ReadFile(manifest)
		if err != nil || strings.Contains(string(merged), "choice") {
			t.Fatal("invalid retirement", err)
		}
		t.Run("before sync", func(t *testing.T) {
			next := privateHome(t)
			write(t, next, ".cairn/cairn.json", string(first))
			execute(t, testStore, 0, "sync")
			write(t, next, ".cairn/cairn.json", string(merged))
			execute(t, testStore, 0, "memory", "restore", old)
			execute(t, testStore, 1, "memory", "show", id)
		})
		write(t, root, "cairn.json", string(first))
		execute(t, testStore, 0, "sync")
		checkFile(t, manifest, string(first))
		execute(t, testStore, 0, "sync", "--to", "local", "--apply")
		execute(t, testStore, 0, "sync")
		checkFile(t, manifest, string(merged))
		execute(t, testStore, 0, "memory", "restore", old)
		execute(t, testStore, 1, "memory", "show", id)
		if got := execute(t, testStore, 0, "memory", "list"); !strings.Contains(got, "Unaffected") {
			t.Fatal(got)
		}
	})
}

func TestRetirementLibrary(t *testing.T) {
	historyDrivers(t, func(t *testing.T, home string) {
		id := strings.Fields(execute(t, testStore, 0, "memory", "add", "Previous decision"))[0]
		execute(t, testStore, 0, "sync", "--to", "local", "--apply")
		other := filepath.Join(home, "other")
		if err := os.CopyFS(other, os.DirFS(filepath.Join(home, ".cairn"))); err != nil {
			t.Fatal(err)
		}
		manifest := filepath.Join(other, "cairn.json")
		before, err := os.ReadFile(manifest)
		if err != nil {
			t.Fatal(err)
		}
		approvedSource(t, "memory", "retire", id)
		t.Setenv("CAIRN_ROOT", other)
		execute(t, testStore, 0, "sync")
		execute(t, testStore, 1, "memory", "show", id)
		file := filepath.Join(other, "personal", "notes", id+".md")
		checkFile(t, file, "Previous decision")
		checkFile(t, manifest, string(before))
		execute(t, testStore, 0, "sync", "--to", "local", "--apply")
		execute(t, testStore, 0, "sync")
		if _, err = os.Stat(file); !os.IsNotExist(err) {
			t.Fatal("approved library kept the retired copy", err)
		}
	})
}

func TestRetirementReplay(t *testing.T) {
	historyDrivers(t, func(t *testing.T, home string) {
		root := filepath.Join(home, ".cairn")
		id := strings.Fields(execute(t, testStore, 0, "memory", "add", "Original"))[0]
		execute(t, testStore, 0, "memory", "add", "Unaffected")
		execute(t, testStore, 0, "sync", "--to", "local", "--apply")
		backup := filepath.Join(home, "backup")
		t.Run("retire", func(t *testing.T) {
			privateHome(t)
			execute(t, testStore, 0, "memory", "pull", "--root", root, id)
			approvedSource(t, "memory", "retire", id)
			execute(t, testStore, 0, "memory", "backup", backup)
		})
		original, err := os.ReadFile(filepath.Join(backup, "cairn.json"))
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join("personal", "notes", id+".md")
		checkFile(t, filepath.Join(root, path), "Original")
		write(t, root, path, "Independent edit")
		execute(t, testStore, 0, "memory", "restore", backup)
		checkFile(t, filepath.Join(root, path), "Independent edit")
		if got := execute(t, testStore, 0, "sync"); !strings.Contains(got, "1 conflicts") {
			t.Fatal(got)
		}
		checkFile(t, filepath.Join(root, path), "Independent edit")
		write(t, root, path, "Original")
		execute(t, testStore, 0, "sync")
		if _, err = os.Stat(filepath.Join(root, path)); !os.IsNotExist(err) {
			t.Fatal("stale managed copy remains", err)
		}
		manifest := filepath.Join(root, "cairn.json")
		before, err := os.Stat(manifest)
		if err != nil {
			t.Fatal(err)
		}
		execute(t, testStore, 0, "sync")
		if after, statErr := os.Stat(manifest); statErr != nil || !os.SameFile(before, after) {
			t.Fatal("rewrote an unchanged marker", statErr)
		}
		checkFile(t, filepath.Join(backup, "cairn.json"), string(original))
		t.Run("restore", func(t *testing.T) {
			next := privateHome(t)
			if err := os.CopyFS(filepath.Join(next, ".cairn"), os.DirFS(root)); err != nil {
				t.Fatal(err)
			}
			execute(t, testStore, 0, "sync")
			execute(t, testStore, 1, "memory", "show", id)
			if got := execute(t, testStore, 0, "memory", "list"); !strings.Contains(got, "Unaffected") {
				t.Fatal(got)
			}
		})
	})
}

func TestRetirementRetry(t *testing.T) {
	t.Run("restore", func(t *testing.T) {
		home := privateHome(t)
		id := strings.Fields(execute(t, testStore, 0, "memory", "add", "Pending"))[0]
		execute(t, testStore, 0, "sync", "--to", "local", "--apply")
		prefs, err := config.ReadSettings("")
		if err != nil {
			t.Fatal(err)
		}
		backups := filepath.Join(prefs.PrivateDir, "backups")
		if err = os.Rename(backups, backups+"-old"); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		write(t, prefs.PrivateDir, "backups", "Blocked destination")
		execute(t, testStore, 1, reviewedSource(t, "memory", "retire", id)...)
		backup := filepath.Join(home, "backup")
		execute(t, testStore, 0, "memory", "backup", backup)
		path := filepath.Join(prefs.Config.Root, "personal", "notes", id+".md")
		checkFile(t, path, "Pending")
		if err = os.Remove(backups); err != nil {
			t.Fatal(err)
		}
		execute(t, testStore, 0, "memory", "restore", backup)
		if _, err = os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("restore did not resume cleanup", err)
		}
	})
	home := privateHome(t)
	t.Chdir(home)
	id := strings.Fields(execute(t, testStore, 0, "memory", "add", "Will retire"))[0]
	execute(t, testStore, 0, "memory", "push", id)
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(home, ".cairn", "personal", "notes", id+".md")
	stale := reviewedSource(t, "memory", "retire", id)
	write(t, filepath.Dir(file), filepath.Base(file), "External edit")
	execute(t, testStore, 1, stale...)
	checkFile(t, file, "External edit")
	execute(t, testStore, 0, "memory", "show", id)
	write(t, filepath.Dir(file), filepath.Base(file), "Will retire")
	plan, err := cli.PrepareRetirement(t.Context(), prefs, testStore, id, 1, false)
	if err != nil {
		t.Fatal(err)
	}
	backups := filepath.Join(prefs.PrivateDir, "backups")
	if err = os.Rename(backups, backups+"-old"); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	write(t, prefs.PrivateDir, "backups", "Blocked destination")
	if err = plan.Apply(t.Context(), testStore); err == nil {
		t.Fatal("expected failed publication")
	}
	execute(t, testStore, 1, "memory", "show", id)
	checkFile(t, file, "Will retire")
	if err = os.Remove(backups); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		execute(t, testStore, 0, "sync")
	}
	if _, err = os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("retry missed the managed copy", err)
	}
	execute(t, testStore, 1, "memory", "show", id)
}

func TestRetirementSync(t *testing.T) {
	home := privateHome(t)
	t.Chdir(home)
	id := strings.Fields(execute(t, testStore, 0, "memory", "add", "Original"))[0]
	execute(t, testStore, 0, "memory", "add", "Unaffected")
	execute(t, testStore, 0, "sync", "--to", "local", "--apply")
	root := filepath.Join(home, ".cairn")
	before := t.TempDir()
	if err := os.CopyFS(before, os.DirFS(root)); err != nil {
		t.Fatal(err)
	}
	approvedSource(t, "memory", "retire", id)
	current, err := os.ReadFile(filepath.Join(root, "cairn.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"unchanged", "edited"} {
		t.Run(name, func(t *testing.T) {
			checkRetirementSync(t, before, string(current), id, name == "edited")
		})
	}
}

func checkRetirementSync(t *testing.T, before, current, id string, edited bool) {
	t.Helper()
	next := privateHome(t)
	t.Chdir(next)
	if err := os.CopyFS(filepath.Join(next, ".cairn"), os.DirFS(before)); err != nil {
		t.Fatal(err)
	}
	if r := runRefresh(t); r.New != 2 {
		t.Fatal(r)
	}
	if edited {
		execute(t, testStore, 0, "memory", "update", "--revision", "1", id, "Independent edit")
	}
	write(t, next, ".cairn/cairn.json", current)
	result := runRefresh(t)
	if edited {
		if result.Retired != 0 || len(result.Conflicts) != 1 ||
			privateVersion(t, id).Content != "Independent edit" {
			t.Fatal(result)
		}
		if c := pendingMemory(t); !c.Blocked || c.ID != id {
			t.Fatal(c)
		}
		approvedSource(t, "memory", "retire", id)
	} else if result.Retired != 1 || len(result.Conflicts) != 0 {
		t.Fatal(result)
	}
	execute(t, testStore, 1, "memory", "show", id)
	if got := execute(t, testStore, 0, "memory", "list"); !strings.Contains(got, "Unaffected") {
		t.Fatal(got)
	}
}

func TestRetirementNative(t *testing.T) {
	home, _ := switchHome(t)
	write(t, home, topicFixture, "Guidance from Claude")
	if r := runRefresh(t); r.New != 1 {
		t.Fatal(r)
	}
	path := filepath.Join(home, topicFixture)
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	missing := pendingMemory(t)
	if !missing.Blocked || privateVersion(t, missing.ID).Content != "Guidance from Claude" {
		t.Fatal("a missing file withdrew an active note")
	}
	if err := os.Rename(path+".old", path); err != nil {
		t.Fatal(err)
	}
	approvedSource(t, "memory", "retire", missing.ID)
	for range 2 {
		if r := runRefresh(t); r.Unchanged != 1 || r.New != 0 || len(r.Conflicts) != 0 {
			t.Fatal(r)
		}
	}
	checkFile(t, path, "Guidance from Claude")
	write(t, home, topicFixture, "Edited at source")
	if c := pendingMemory(t); !c.Blocked || c.ID != missing.ID {
		t.Fatal(c)
	}
	execute(t, testStore, 1, "memory", "show", missing.ID)
}

func TestRetirementModules(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	if err := os.CopyFS(dir, os.DirFS("../repository/modules/testdata/catalogue")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(home)
	execute(t, testStore, 0, "sync", "--to", "codex", "--apply")
	approvedSource(t, "source", "add", dir, "--as", "team", "--module", "go-standards,onboarding", "--to", "codex")
	execute(t, testStore, 1, "memory", "retire", "team/go-standards/decision")
	execute(t, testStore, 1, "memory", "retire", "decision")
	got := startWithStore(t, "codex", testStore)
	if !strings.Contains(got, "team/go-standards/decision") || !strings.Contains(got, "team/onboarding/decision") {
		t.Fatal(got)
	}
}

func TestRetirementAlias(t *testing.T) {
	home := privateHome(t)
	first := noteFile(t, home, "Choice.md", "Old choice")
	id := save(t, "--from", "codex", "--file", first).IDs[0]
	old := privateVersion(t, id)
	runProject(t, 0, "sync", "--to", "local", "--apply")
	approvedSource(t, "memory", "retire", id)
	second := noteFile(t, home, "other/choice.md", "Survivor")
	kept := save(t, "--from", "claude", "--file", second).IDs[0]
	runProject(t, 0, "sync")
	survivor := privateVersion(t, kept)
	_, db := portableStore(t)
	t.Setenv("CAIRN_ROOT", filepath.Join(home, ".cairn"))
	if err := db.Save(t.Context(), []service.Change{{Memory: old}, {Memory: survivor}}); err != nil {
		t.Fatal(err)
	}
	if r := runRefresh(t); r.Retired != 1 || len(r.Conflicts) != 0 || r.Unchanged != 1 {
		t.Fatal(r)
	}
}
