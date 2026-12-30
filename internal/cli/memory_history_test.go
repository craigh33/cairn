package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
)

func historyDrivers(t *testing.T, test func(*testing.T, string)) {
	t.Helper()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			home := privateHome(t)
			if driver == "postgres" {
				if os.Getenv("CAIRN_TEST_POSTGRES") == "" {
					t.Skip("requires disposable PostgreSQL")
				}
				modulePostgres(t)
			}
			test(t, home)
		})
	}
}

func TestMemoryHistory(t *testing.T) {
	historyDrivers(t, func(t *testing.T, home string) {
		file := noteFile(t, home, "note.md", "Earlier choice")
		id := save(t, "--file", file, "--from", "codex").IDs[0]
		execute(t, testStore, 0, "memory", "update", "--revision", "1", id, "New choice")
		execute(t, testStore, 0, "sync", "--to", "codex", "--apply")
		raw := execute(t, testStore, 0, "memory", "history", id, "--json")
		var h cli.MemoryHistory
		if json.Unmarshal([]byte(raw), &h) != nil || h.Gap || len(h.Revisions) != 2 ||
			h.Revisions[0].Version != 2 || h.Revisions[1].Origin != "codex" || strings.Contains(raw, "choice") {
			t.Fatal(raw)
		}
		diff := execute(t, testStore, 0, "memory", "history", id, "--diff", "1,2")
		if !strings.Contains(diff, "-Earlier choice") || !strings.Contains(diff, "+New choice") {
			t.Fatal(diff)
		}
		restore := []string{"memory", "history", id, "--restore", "1"}
		preview := execute(t, testStore, 0, restore...)
		if !strings.Contains(preview, "Startup delivery after sync · codex") {
			t.Fatal(preview)
		}
		if got := startWithStore(
			t,
			"codex",
			testStore,
		); !strings.Contains(got, "New choice") ||
			strings.Contains(got, "Earlier choice") {
			t.Fatal(got)
		}
		apply := reviewedSource(t, restore...)
		execute(t, testStore, 0, apply...)
		execute(t, testStore, 1, apply...)
		if got := startWithStore(
			t,
			"codex",
			unavailable,
		); !strings.Contains(got, "Earlier choice") ||
			strings.Contains(got, "New choice") {
			t.Fatal(got)
		}
		approvedSource(t, restore...)
		if got := execute(t, testStore, 0, "memory", "show", id); !strings.Contains(got, "r4  Earlier choice") {
			t.Fatal(got)
		}
		approvedSource(t, "memory", "history", id, "--clear")
		execute(t, testStore, 1, "memory", "history", id, "--diff", "1,4")
		execute(t, testStore, 0, "memory", "delete", "--revision", "4", id)
		execute(t, testStore, 1, "memory", "history", id)
	})
}

func TestRevisionPlanProjectRecall(t *testing.T) {
	switchHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "--project", "garden", "Previous decision"))[0]
	runProject(t, 0, "memory", "update", "--revision", "1", id, "Current decision")
	restore := []string{"memory", "history", id, "--restore", "1"}
	before := reviewedSource(t, restore...)
	runProject(t, 0, "switch", "codex", "--project", "garden", "--with-memory", "--apply")
	runProject(t, 1, before...)
	if preview := runProject(t, 0, restore...); !strings.Contains(preview, "Project recall · garden") {
		t.Fatal(preview)
	}
	after := reviewedSource(t, restore...)
	runProject(t, 0, "agent", "disconnect")
	runProject(t, 1, after...)
	if got := runProject(t, 0, "memory", "show", id); !strings.Contains(got, "Current decision") {
		t.Fatal("stale approval restored the earlier text")
	}
}

func TestMemoryHistoryRetirement(t *testing.T) {
	historyDrivers(t, func(t *testing.T, home string) {
		id := strings.Fields(execute(t, testStore, 0, "memory", "add", "Earlier choice"))[0]
		execute(t, testStore, 0, "memory", "update", "--revision", "1", id, "Current choice")
		execute(t, testStore, 0, "memory", "push", id)
		prefs, err := config.ReadSettings("")
		if err != nil {
			t.Fatal(err)
		}
		h, err := cli.ReadMemoryHistory(t.Context(), prefs, testStore, id)
		if err != nil {
			t.Fatal(err)
		}
		plan, err := h.Review(t.Context(), testStore, 1)
		if err != nil {
			t.Fatal(err)
		}
		t.Run("retire", func(t *testing.T) {
			privateHome(t)
			t.Setenv("CAIRN_ROOT", filepath.Join(home, ".cairn"))
			execute(t, testStore, 0, "memory", "pull", id)
			approvedSource(t, "memory", "retire", id)
		})
		if err = plan.Apply(t.Context(), testStore); err == nil {
			t.Fatal("restored after another machine retired the memory")
		}
		execute(t, testStore, 1, "memory", "history", id, "--restore", "1")
		approvedSource(t, "memory", "history", id, "--clear")
		execute(t, testStore, 0, "sync")
		execute(t, testStore, 1, "memory", "show", id)
	})
}

func TestMemoryHistoryModule(t *testing.T) {
	historyDrivers(t, func(t *testing.T, home string) {
		dir := filepath.Join(home, "team")
		if err := os.CopyFS(dir, os.DirFS("../repository/modules/testdata/catalogue")); err != nil {
			t.Fatal(err)
		}
		execute(t, testStore, 0, "sync", "--to", "codex", "--apply")
		approvedSource(t, "source", "add", dir, "--module", "onboarding,go-standards", "--to", "codex")
		const id = "team/onboarding/decision"
		approvedSource(t, "module", "correct", id, "--text", "First correction")
		approvedSource(t, "module", "correct", id, "--text", "Second correction")
		got := execute(t, testStore, 0, "memory", "history", id)
		if !strings.Contains(got, "v3 · Private correction") || !strings.Contains(got, "v1 · Module source") ||
			strings.Contains(got, "First correction") {
			t.Fatal(got)
		}
		execute(t, testStore, 1, "memory", "history", "team/go-standards/decision", "--diff", "1,2")
		approvedSource(t, "memory", "history", id, "--restore", "2")
		got = startWithStore(t, "codex", testStore)
		if !strings.Contains(got, "First correction") || strings.Contains(got, "Second correction") ||
			!strings.Contains(got, "Add columns before removing old ones") {
			t.Fatal(got)
		}
		content, err := os.ReadFile(filepath.Join(dir, "modules/onboarding/memories/decision.md"))
		if err != nil || !strings.Contains(string(content), "Use a local database for onboarding.") {
			t.Fatal(err, string(content))
		}
		stale := reviewedSource(t, "memory", "history", id, "--restore", "1")
		approvedSource(t, "module", "disable", "team/onboarding")
		execute(t, testStore, 1, stale...)
	})
}

func TestMemoryHistoryPin(t *testing.T) {
	repo, first := pinnedCatalogue(t, "Original")
	sourceGit(t, repo, "commit", "--allow-empty", "-m", "second")
	second := sourceGit(t, repo, "rev-parse", "HEAD")
	sourceGit(t, repo, "commit", "--allow-empty", "-m", "third")
	third := sourceGit(t, repo, "rev-parse", "HEAD")
	other, ref := pinnedCatalogue(t, "Different source")

	privateHome(t)
	const id = "team/rules/shared"
	add := []string{"source", "add", repo, "--as", "team", "--module", "rules", "--ref"}
	approvedSource(t, append(add, first)...)
	approvedSource(t, "module", "correct", id, "--text", "First correction")
	approvedSource(t, "module", "correct", id, "--text", "Second correction")
	stale := reviewedSource(t, "memory", "history", id, "--restore", "2")
	approvedSource(t, append(add, second)...)
	execute(t, testStore, 1, stale...)
	approvedSource(t, append(add, third)...)
	diff := execute(t, testStore, 0, "memory", "history", id, "--diff", "1,3")
	if !strings.Contains(diff, "-Original") || !strings.Contains(diff, "+Second correction") {
		t.Fatal(diff)
	}
	approvedSource(t, "memory", "history", id, "--restore", "2")
	if got := execute(t, testStore, 0, "memory", "show", id); !strings.Contains(got, "First correction") {
		t.Fatal(got)
	}

	approvedSource(t, "module", "remove", "team/rules")
	approvedSource(t, "source", "add", other, "--as", "team", "--module", "rules", "--ref", ref)
	execute(t, testStore, 1, "memory", "history", id, "--restore", "2")
}

func TestMemoryHistoryUpgrade(t *testing.T) {
	historyDrivers(t, func(t *testing.T, home string) {
		id := save(t, "--file", noteFile(t, home, "note.md", "Forgotten"), "--from", "codex").IDs[0]
		execute(t, testStore, 0, "memory", "update", "--revision", "1", id, "Existing")
		ctx := t.Context()
		prefs, err := config.ReadSettings("")
		if err != nil {
			t.Fatal(err)
		}
		db, err := testStore(ctx, prefs.Config)
		if err != nil {
			t.Fatal(err)
		}
		defer db.DB.Close()
		identity, err := db.StoreID(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.DB.ExecContext(
			ctx,
			"DROP TABLE cairn_revisions; DELETE FROM cairn_schema WHERE version>=9",
		); err != nil {
			t.Fatal(err)
		}
		h, err := cli.ReadMemoryHistory(ctx, prefs, testStore, id)
		if err != nil || !h.Gap || len(h.Revisions) != 1 || h.Revisions[0].Recorded != "" {
			t.Fatal(h.Revisions, err)
		}
		var v int
		if err = db.DB.QueryRowContext(ctx, "SELECT MAX(version) FROM cairn_schema").
			Scan(&v); err != nil ||
			v != 8 {
			t.Fatal("history migrated on read")
		}
		execute(t, testStore, 0, "memory", "update", "--revision", "2", id, "After upgrade")
		if next, e := db.StoreID(ctx); e != nil || next != identity {
			t.Fatal("lost store identity")
		}
		got := execute(t, testStore, 0, "memory", "history", id, "--diff", "2,3")
		if !strings.Contains(got, "Existing") || !strings.Contains(got, "After upgrade") {
			t.Fatal(got)
		}
		execute(t, testStore, 1, "memory", "history", id, "--diff", "1,2")
	})
}

func TestMemoryHistorySource(t *testing.T) {
	historyDrivers(t, func(t *testing.T, home string) {
		dir := filepath.Join(home, "team")
		file := noteFile(t, home, "build.md", "Use cedar")
		publish := []string{"source", "init", dir, "--module", "tools", "--file", "build=" + file}
		approvedSource(t, publish...)
		execute(t, testStore, 0, "sync", "--to", "codex", "--apply")
		approvedSource(t, "source", "add", dir, "--module", "tools", "--to", "codex")
		write(t, home, "build.md", "Use pine")
		approvedSource(t, publish...)
		execute(t, testStore, 0, "sync")
		const id = "team/tools/build"
		got := execute(t, testStore, 0, "memory", "history", id, "--diff", "1,2")
		if !strings.Contains(got, "-Use cedar") || !strings.Contains(got, "+Use pine") {
			t.Fatal(got)
		}
		if got = startWithStore(
			t,
			"codex",
			unavailable,
		); !strings.Contains(got, "Use pine") ||
			strings.Contains(got, "Use cedar") {
			t.Fatal(got)
		}
		approvedSource(t, "memory", "history", id, "--restore", "1")
		checkFile(t, filepath.Join(dir, "modules/tools/memories/build.md"), "Use pine")
		approvedSource(t, "memory", "history", id, "--clear")
		execute(t, testStore, 1, "memory", "history", id, "--diff", "1,3")
	})
}

func TestRevisionPlan(t *testing.T) {
	home := privateHome(t)
	id := save(t, "--file", noteFile(t, home, "original.md", "Private past"), "--from", "codex").IDs[0]
	execute(t, testStore, 0, "memory", "update", "--revision", "1", id, "Keep current")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	h, err := cli.ReadMemoryHistory(t.Context(), prefs, testStore, id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = h.Diff(t.Context(), testStore, 1, 3); err == nil {
		t.Fatal("accepted a missing version")
	}
	plan, err := h.Review(t.Context(), testStore, 1)
	if err != nil || plan.Portable || len(plan.Recipients) != 0 {
		t.Fatal(err)
	}
	execute(t, testStore, 0, "sync", "--to", "claude", "--apply")
	if err = plan.Apply(t.Context(), testStore); err == nil {
		t.Fatal("restore gained new recipients")
	}
	plan, err = h.Review(t.Context(), testStore, 1)
	if err != nil {
		t.Fatal(err)
	}
	execute(t, testStore, 0, "memory", "update", "--revision", "2", id, "Concurrent choice")
	if err = plan.Apply(t.Context(), testStore); err == nil {
		t.Fatal("overwrote concurrent edit")
	}
	if got := execute(t, testStore, 0, "memory", "search", "Private past"); got != "" {
		t.Fatal(got)
	}
	backup := filepath.Join(home, "backup")
	execute(t, testStore, 0, "memory", "backup", backup)
	checkFile(t, filepath.Join(backup, h.Revisions[0].Note.Path), "Concurrent choice")
}

func TestRevisionPlanCommandRecall(t *testing.T) {
	home, _ := switchHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Maple"))[0]
	runProject(t, 0, "sync", "--to", "codex,claude", "--apply")
	for _, tool := range []string{"codex", "claude"} {
		runProject(t, 0, "skill", "enable", tool, "--apply")
	}
	runProject(t, 0, "filters", "claude", "--only-project", "garden", "--apply")
	runProject(t, 0, "memory", "update", "--revision", "1", id, "Elm")
	write(t, home, ".codex/hooks.json", "{}")
	restore := []string{"memory", "history", id, "--restore", "1"}
	if got := runProject(t, 0, restore...); !strings.Contains(got, "Explicit command recall · codex") ||
		strings.Contains(got, "claude") {
		t.Fatal(got)
	}
	var p struct {
		Recipients []string `json:"eligible"`
		Commands   []string `json:"command_recipients"`
	}
	raw := runProject(t, 0, append(restore, "--json")...)
	if json.Unmarshal([]byte(raw), &p) != nil || len(p.Recipients) != 0 || strings.Join(p.Commands, ",") != "codex" {
		t.Fatal(raw)
	}
	stale := reviewedSource(t, restore...)
	bundle := filepath.Join(home, ".codex/skills/cairn")
	if err := os.Rename(bundle, bundle+".away"); err != nil {
		t.Fatal(err)
	}
	runProject(t, 1, stale...)
	if err := os.Rename(bundle+".away", bundle); err != nil {
		t.Fatal(err)
	}
	approvedSource(t, restore...)
	if got := runProject(t, 0, "skill", "recall", "codex", "Maple"); !strings.Contains(got, "Maple") {
		t.Fatal(got)
	}
}
